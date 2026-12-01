package miner

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/D-Quentin/pearl-deck/internal/config"
)

// State represents the current lifecycle state of the miner process.
type State string

const (
	StateStopped    State = "stopped"
	StateStarting   State = "starting"
	StateRunning    State = "running"
	StateStopping   State = "stopping"
	StateError      State = "error"
)

// LogEntry is a single structured line captured from SRBMiner output.
type LogEntry struct {
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"` // "info", "success", "warn", "error", "stat"
	Text      string `json:"text"`
}

// StatusSnapshot summarizes the miner process state.
type StatusSnapshot struct {
	State      State  `json:"state"`
	PID        int    `json:"pid"`
	StartedAt  int64  `json:"startedAt"`
	UptimeSecs int64  `json:"uptimeSecs"`
	LastError  string `json:"lastError"`
	Command    string `json:"command"`
}

const maxLogLines = 500

var ansiRegex = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// Manager owns the SRBMiner-MULTI child process and live console stream.
type Manager struct {
	mu        sync.Mutex
	state     State
	cmd       *exec.Cmd
	job       *processJob
	pid       int
	startedAt time.Time
	lastError string
	lastCmd   string

	logs       []LogEntry
	onLog      func(LogEntry)
	onState    func(StatusSnapshot)
	stoppingBy bool
}

// NewManager creates a new idle miner process manager.
func NewManager(onLog func(LogEntry), onState func(StatusSnapshot)) *Manager {
	return &Manager{
		state:   StateStopped,
		logs:    make([]LogEntry, 0, maxLogLines),
		onLog:   onLog,
		onState: onState,
	}
}

// Status returns a thread-safe snapshot of the miner state.
func (m *Manager) Status() StatusSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.statusLocked()
}

func (m *Manager) statusLocked() StatusSnapshot {
	var uptime int64
	var started int64
	if (m.state == StateRunning || m.state == StateStarting) && !m.startedAt.IsZero() {
		started = m.startedAt.Unix()
		uptime = int64(time.Since(m.startedAt).Seconds())
	}
	return StatusSnapshot{
		State:      m.state,
		PID:        m.pid,
		StartedAt:  started,
		UptimeSecs: uptime,
		LastError:  m.lastError,
		Command:    m.lastCmd,
	}
}

// Logs returns a copy of buffered console log lines.
func (m *Manager) Logs() []LogEntry {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]LogEntry, len(m.logs))
	copy(out, m.logs)
	return out
}

// ClearLogs empties the in-memory console buffer.
func (m *Manager) ClearLogs() {
	m.mu.Lock()
	m.logs = m.logs[:0]
	m.mu.Unlock()
}

func (m *Manager) appendLog(level, text string) {
	clean := strings.TrimRight(ansiRegex.ReplaceAllString(text, ""), "\r\n")
	if strings.TrimSpace(clean) == "" {
		return
	}
	if level == "" {
		level = classifyLogLine(clean)
	}
	entry := LogEntry{
		Timestamp: time.Now().Format("15:04:05"),
		Level:     level,
		Text:      clean,
	}
	m.mu.Lock()
	if len(m.logs) >= maxLogLines {
		copy(m.logs, m.logs[1:])
		m.logs[len(m.logs)-1] = entry
	} else {
		m.logs = append(m.logs, entry)
	}
	cb := m.onLog
	m.mu.Unlock()

	if cb != nil {
		cb(entry)
	}
}

func classifyLogLine(line string) string {
	l := strings.ToLower(line)
	switch {
	case strings.Contains(l, "accepted") || strings.Contains(l, "connection established") || strings.Contains(l, "connected to"):
		return "success"
	case strings.Contains(l, "error") || strings.Contains(l, "failed") || strings.Contains(l, "rejected") || strings.Contains(l, "disconnect"):
		return "error"
	case strings.Contains(l, "warn") || strings.Contains(l, "administrator") || strings.Contains(l, "retry"):
		return "warn"
	case strings.Contains(l, "th/s") || strings.Contains(l, "gh/s") || strings.Contains(l, "total:") || strings.Contains(l, "gpu0"):
		return "stat"
	default:
		return "info"
	}
}

// Start launches SRBMiner-MULTI.exe using cfg and begins streaming stdout/stderr.
func (m *Manager) Start(cfg config.Config) error {
	m.mu.Lock()
	if m.state == StateRunning || m.state == StateStarting {
		m.mu.Unlock()
		return fmt.Errorf("miner is already running")
	}

	exePath := strings.TrimSpace(cfg.MinerPath)
	if exePath == "" {
		m.mu.Unlock()
		return fmt.Errorf("SRBMiner-MULTI.exe path is not configured")
	}
	if info, err := os.Stat(exePath); err != nil || info.IsDir() {
		m.mu.Unlock()
		return fmt.Errorf("miner executable not found at %s", exePath)
	}

	args, err := cfg.BuildMinerArgs(true)
	if err != nil {
		m.mu.Unlock()
		return err
	}

	cmd := exec.Command(exePath, args...)
	cmd.Dir = filepath.Dir(exePath)
	configureHiddenProcess(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("stderr pipe: %w", err)
	}

	m.state = StateStarting
	m.lastError = ""
	m.stoppingBy = false
	m.lastCmd = cfg.FormatCommandLine(true)
	snap := m.statusLocked()
	stateCb := m.onState
	m.mu.Unlock()

	if stateCb != nil {
		stateCb(snap)
	}
	m.appendLog("info", "Launching: "+m.lastCmd)

	if err := cmd.Start(); err != nil {
		m.mu.Lock()
		m.state = StateError
		m.lastError = err.Error()
		snap = m.statusLocked()
		m.mu.Unlock()
		m.appendLog("error", "Failed to start miner: "+err.Error())
		if stateCb != nil {
			stateCb(snap)
		}
		return err
	}

	job, jobErr := attachToKillJob(cmd.Process.Pid)
	if jobErr != nil {
		m.appendLog("warn", "Could not attach Windows Job Object: "+jobErr.Error())
	}

	m.mu.Lock()
	m.cmd = cmd
	m.job = job
	m.pid = cmd.Process.Pid
	m.startedAt = time.Now()
	m.state = StateRunning
	snap = m.statusLocked()
	m.mu.Unlock()

	if stateCb != nil {
		stateCb(snap)
	}

	go m.pipeOutput(stdout, "")
	go m.pipeOutput(stderr, "warn")
	go m.waitProcess(cmd, job)

	return nil
}

func (m *Manager) pipeOutput(r io.Reader, forcedLevel string) {
	scanner := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 512*1024)
	for scanner.Scan() {
		m.appendLog(forcedLevel, scanner.Text())
	}
}

func (m *Manager) waitProcess(cmd *exec.Cmd, job *processJob) {
	err := cmd.Wait()

	m.mu.Lock()
	if m.cmd == cmd {
		if m.job != nil {
			m.job.Close()
			m.job = nil
		}
		m.cmd = nil
		m.pid = 0
		m.startedAt = time.Time{}

		if m.stoppingBy {
			m.state = StateStopped
			m.lastError = ""
			m.stoppingBy = false
		} else if err != nil {
			m.state = StateError
			m.lastError = fmt.Sprintf("miner exited unexpectedly: %v", err)
		} else {
			m.state = StateStopped
		}
	}
	snap := m.statusLocked()
	stateCb := m.onState
	m.mu.Unlock()

	if snap.State == StateError {
		m.appendLog("error", snap.LastError)
	} else {
		m.appendLog("info", "Miner process stopped.")
	}
	if stateCb != nil {
		stateCb(snap)
	}
}

// Stop cleanly terminates the running SRBMiner-MULTI process.
func (m *Manager) Stop() error {
	m.mu.Lock()
	if m.cmd == nil || m.cmd.Process == nil {
		m.state = StateStopped
		m.pid = 0
		snap := m.statusLocked()
		cb := m.onState
		m.mu.Unlock()
		if cb != nil {
			cb(snap)
		}
		return nil
	}

	m.stoppingBy = true
	m.state = StateStopping
	proc := m.cmd.Process
	job := m.job
	snap := m.statusLocked()
	cb := m.onState
	m.mu.Unlock()

	if cb != nil {
		cb(snap)
	}
	m.appendLog("info", "Stopping miner...")

	if job != nil {
		job.Close()
	} else {
		_ = proc.Kill()
	}

	// Wait briefly for waitProcess goroutine to transition to stopped.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if m.Status().State == StateStopped {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}

// Restart stops any running miner and starts a fresh session with cfg.
func (m *Manager) Restart(cfg config.Config) error {
	if err := m.Stop(); err != nil {
		return err
	}
	time.Sleep(350 * time.Millisecond)
	return m.Start(cfg)
}
