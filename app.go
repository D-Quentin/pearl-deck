package main

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/D-Quentin/pearl-deck/internal/config"
	"github.com/D-Quentin/pearl-deck/internal/gpu"
	"github.com/D-Quentin/pearl-deck/internal/miner"
	"github.com/D-Quentin/pearl-deck/internal/pool"
	"github.com/D-Quentin/pearl-deck/internal/sysutil"
	"github.com/D-Quentin/pearl-deck/internal/tuner"
	"github.com/D-Quentin/pearl-deck/internal/wallet"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const maxHistoryPoints = 180

// HistoryPoint stores a single time-series point for dashboard charts.
type HistoryPoint struct {
	Timestamp     int64   `json:"ts"`
	HashrateTH    float64 `json:"hashrateTh"`
	TempC         int     `json:"tempC"`
	PowerW        float64 `json:"powerW"`
	EfficiencyTHW float64 `json:"efficiencyThW"`
}

// TelemetrySnapshot combines live miner process state, SRBMiner API stats, and nvidia-smi metrics.
type TelemetrySnapshot struct {
	Timestamp      int64                `json:"timestamp"`
	MinerStatus    miner.StatusSnapshot `json:"minerStatus"`
	SRBStats       *miner.SRBStats      `json:"srbStats,omitempty"`
	GPUs           []gpu.DeviceInfo     `json:"gpus"`
	HashrateTH     float64              `json:"hashrateTh"`
	Hashrate1mTH   float64              `json:"hashrate1mTh"`
	Hashrate15mTH  float64              `json:"hashrate15mTh"`
	TempC          int                  `json:"tempC"`
	FanPercent     int                  `json:"fanPercent"`
	PowerW         float64              `json:"powerW"`
	CoreClockMHz   int                  `json:"coreClockMhz"`
	MemClockMHz    int                  `json:"memClockMhz"`
	EfficiencyTHW  float64              `json:"efficiencyThW"`
	AcceptedShares int                  `json:"acceptedShares"`
	RejectedShares int                  `json:"rejectedShares"`
	ComputeErrors  int                  `json:"computeErrors"`
	PoolConnected  string               `json:"poolConnected"`
	PoolDifficulty float64              `json:"poolDifficulty"`
	PoolLatencyMs  int                  `json:"poolLatencyMs"`
	MinerVersion   string               `json:"minerVersion"`
	History        []HistoryPoint       `json:"history"`
}

// BootstrapData is returned once when the frontend initializes.
type BootstrapData struct {
	AppVersion     string                `json:"appVersion"`
	IsAdmin        bool                  `json:"isAdmin"`
	Config         config.Config         `json:"config"`
	PoolPresets    []config.PoolPreset   `json:"poolPresets"`
	TuningPresets  []config.TuningPreset `json:"tuningPresets"`
	Oyster         wallet.OysterInfo     `json:"oyster"`
	Telemetry      TelemetrySnapshot      `json:"telemetry"`
	Pool           pool.Snapshot          `json:"pool"`
	Tuner          tuner.ProgressSnapshot `json:"tuner"`
	Logs           []miner.LogEntry       `json:"logs"`
	CommandPreview string                 `json:"commandPreview"`
}

const appVersion = "1.3.0"

// App is the main Wails-bound backend controller.
type App struct {
	ctx    context.Context
	cancel context.CancelFunc

	mu        sync.RWMutex
	cfg       config.Config
	manager   *miner.Manager
	tuner     *tuner.Engine
	telemetry TelemetrySnapshot
	history   []HistoryPoint
	poolSnap  pool.Snapshot
	oyster    wallet.OysterInfo
	isAdmin   bool
}

// NewApp constructs the PearlDeck application controller.
func NewApp() *App {
	cfg, _ := config.Load()
	a := &App{
		cfg:     cfg,
		history: make([]HistoryPoint, 0, maxHistoryPoints),
		oyster:  wallet.Detect(),
		isAdmin: sysutil.IsAdmin(),
	}
	a.manager = miner.NewManager(a.handleLog, a.handleState)
	a.tuner = tuner.NewEngine(a.handleTunerUpdate)
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx, a.cancel = context.WithCancel(ctx)

	// Initial GPU probe so the UI renders device info immediately.
	a.pollTelemetry()

	// Background loops for live telemetry (2s) and pool stats (60s).
	go a.telemetryLoop()
	go a.poolLoop()

	// Auto-discover local Oyster wallet address on first run if empty.
	go a.autoDiscoverWallet()

	a.mu.RLock()
	autoStart := a.cfg.AutoStartMining && a.cfg.MinerPath != "" && a.cfg.WalletAddr != ""
	cfg := a.cfg
	a.mu.RUnlock()

	if autoStart {
		go func() {
			time.Sleep(1500 * time.Millisecond)
			_ = a.manager.Start(cfg)
		}()
	}
}

func (a *App) shutdown(ctx context.Context) {
	if a.tuner != nil {
		a.tuner.Stop()
	}
	if a.cancel != nil {
		a.cancel()
	}
	_ = a.manager.Stop()
	a.mu.RLock()
	resetOC := a.isAdmin && a.cfg.ResetOC
	a.mu.RUnlock()
	if resetOC {
		gpu.ResetClocks(context.Background())
	}
}

func (a *App) handleTunerUpdate(snap tuner.ProgressSnapshot) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "tuner:update", snap)
	}
}

func (a *App) handleLog(entry miner.LogEntry) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "miner:log", entry)
	}
}

func (a *App) handleState(snap miner.StatusSnapshot) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "miner:state", snap)
	}
}

func (a *App) autoDiscoverWallet() {
	a.mu.RLock()
	needAddr := strings.TrimSpace(a.cfg.WalletAddr) == ""
	hasDB := a.oyster.WalletDBExists && a.oyster.Installed
	a.mu.RUnlock()

	if !needAddr || !hasDB {
		return
	}

	ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
	defer cancel()

	info, err := wallet.QueryLocalOyster(ctx)
	if err != nil || len(info.Addresses) == 0 {
		return
	}

	a.mu.Lock()
	a.oyster = info
	if strings.TrimSpace(a.cfg.WalletAddr) == "" {
		a.cfg.WalletAddr = info.Addresses[0]
		_ = config.Save(a.cfg)
	}
	cfg := a.cfg
	a.mu.Unlock()

	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "wallet:discovered", info)
		runtime.EventsEmit(a.ctx, "config:updated", cfg)
	}
	a.RefreshPoolStats()
}

func (a *App) telemetryLoop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			snap := a.pollTelemetry()
			if a.ctx != nil {
				runtime.EventsEmit(a.ctx, "telemetry:update", snap)
			}
		}
	}
}

func (a *App) poolLoop() {
	// Fetch immediately on startup.
	a.RefreshPoolStats()

	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-a.ctx.Done():
			return
		case <-ticker.C:
			a.RefreshPoolStats()
		}
	}
}

func (a *App) pollTelemetry() TelemetrySnapshot {
	baseCtx := a.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}

	status := a.manager.Status()
	a.mu.RLock()
	apiPort := a.cfg.APIPort
	a.mu.RUnlock()

	gpus, _ := gpu.QueryNVIDIA(baseCtx)

	var srb *miner.SRBStats
	if status.State == miner.StateRunning || status.State == miner.StateStarting {
		if fetched, err := miner.FetchSRBStats(baseCtx, apiPort); err == nil {
			srb = fetched
		}
	}

	snap := TelemetrySnapshot{
		Timestamp:   time.Now().Unix(),
		MinerStatus: status,
		SRBStats:    srb,
		GPUs:        gpus,
	}

	// Populate primary GPU baseline from nvidia-smi (available even when stopped).
	if len(gpus) > 0 {
		snap.TempC = gpus[0].TemperatureC
		snap.FanPercent = gpus[0].FanPercent
		snap.PowerW = gpus[0].PowerDrawW
		snap.CoreClockMHz = gpus[0].CoreClockMHz
		snap.MemClockMHz = gpus[0].MemClockMHz
	}

	// Overlay live mining telemetry from SRBMiner HTTP API when available.
	if srb != nil {
		snap.MinerVersion = srb.MinerVersion
		if len(srb.GPUDevices) > 0 {
			g := srb.GPUDevices[0]
			if g.Temperature > 0 {
				snap.TempC = g.Temperature
			}
			if g.FanSpeedPercent > 0 {
				snap.FanPercent = g.FanSpeedPercent
			}
			if snap.PowerW == 0 && g.AsicPower > 0 {
				snap.PowerW = g.AsicPower
			}
			if g.CoreClock > 0 {
				snap.CoreClockMHz = g.CoreClock
			}
			if g.MemoryClock > 0 {
				snap.MemClockMHz = g.MemoryClock
			}
		}
		if len(srb.Algorithms) > 0 {
			alg := srb.Algorithms[0]
			snap.HashrateTH = alg.Hashrate.GPU["total"] / 1e12
			snap.Hashrate1mTH = alg.Hashrate.OneMin / 1e12
			snap.Hashrate15mTH = alg.Hashrate.FifteenMin / 1e12
			if snap.HashrateTH == 0 && snap.Hashrate1mTH > 0 {
				snap.HashrateTH = snap.Hashrate1mTH
			}
			snap.AcceptedShares = alg.Shares.Accepted
			snap.RejectedShares = alg.Shares.Rejected
			for _, ce := range alg.GPUComputeErrors {
				snap.ComputeErrors += ce
			}
			snap.PoolConnected = alg.Pool.Pool
			snap.PoolDifficulty = alg.Pool.Difficulty
			snap.PoolLatencyMs = alg.Pool.Latency
		}
		if snap.PowerW > 0 && snap.HashrateTH > 0 {
			snap.EfficiencyTHW = snap.HashrateTH / snap.PowerW
		}
	}

	point := HistoryPoint{
		Timestamp:     snap.Timestamp,
		HashrateTH:    snap.HashrateTH,
		TempC:         snap.TempC,
		PowerW:        snap.PowerW,
		EfficiencyTHW: snap.EfficiencyTHW,
	}

	a.mu.Lock()
	if len(a.history) >= maxHistoryPoints {
		copy(a.history, a.history[1:])
		a.history[len(a.history)-1] = point
	} else {
		a.history = append(a.history, point)
	}
	histCopy := make([]HistoryPoint, len(a.history))
	copy(histCopy, a.history)
	snap.History = histCopy
	a.telemetry = snap
	a.mu.Unlock()

	return snap
}

// GetBootstrap returns initial application state to the frontend.
func (a *App) GetBootstrap() BootstrapData {
	a.mu.RLock()
	cfg := a.cfg
	tel := a.telemetry
	ps := a.poolSnap
	oy := a.oyster
	admin := a.isAdmin
	a.mu.RUnlock()

	return BootstrapData{
		AppVersion:     appVersion,
		IsAdmin:        admin,
		Config:         cfg,
		PoolPresets:    config.PoolPresets(),
		TuningPresets:  config.TuningPresets(),
		Oyster:         oy,
		Telemetry:      tel,
		Pool:           ps,
		Tuner:          a.tuner.Progress(),
		Logs:           a.manager.Logs(),
		CommandPreview: cfg.FormatCommandLine(true),
	}
}

// SaveConfig validates and persists configuration changes.
func (a *App) SaveConfig(cfg config.Config) (config.Config, error) {
	if cfg.APIPort <= 0 || cfg.APIPort > 65535 {
		cfg.APIPort = 21550
	}
	cfg.MinerPath = strings.TrimSpace(cfg.MinerPath)
	cfg.PrimaryPool = strings.TrimSpace(cfg.PrimaryPool)
	cfg.FailoverPool = strings.TrimSpace(cfg.FailoverPool)
	cfg.WalletAddr = strings.TrimSpace(cfg.WalletAddr)
	cfg.WorkerName = strings.TrimSpace(cfg.WorkerName)
	cfg.PoolPassword = strings.TrimSpace(cfg.PoolPassword)
	if cfg.TargetPowerW <= 0 {
		cfg.TargetPowerW = 68
	}
	cfg.NormalizePresets()

	if err := config.Save(cfg); err != nil {
		return cfg, err
	}

	a.mu.Lock()
	oldPool := a.cfg.PoolProvider
	oldWallet := a.cfg.WalletAddr
	a.cfg = cfg
	a.mu.Unlock()

	if oldPool != cfg.PoolProvider || oldWallet != cfg.WalletAddr {
		go a.RefreshPoolStats()
	}
	return cfg, nil
}

// ApplyPoolPreset updates the pool configuration fields from a built-in preset.
func (a *App) ApplyPoolPreset(presetID string) (config.Config, error) {
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()

	for _, p := range config.PoolPresets() {
		if p.ID == presetID {
			cfg.PoolPresetID = p.ID
			cfg.PoolProvider = p.Provider
			if p.ID != "custom" {
				cfg.PrimaryPool = p.PrimaryPool
				cfg.FailoverPool = p.FailoverPool
				cfg.UseTLS = p.UseTLS
			}
			return a.SaveConfig(cfg)
		}
	}
	return cfg, fmt.Errorf("unknown pool preset: %s", presetID)
}

// ApplyTuningPreset updates GPU tuning fields from a built-in preset.
func (a *App) ApplyTuningPreset(presetID string) (config.Config, error) {
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()

	for _, t := range config.TuningPresets() {
		if t.ID == presetID {
			cfg.TuningPresetID = t.ID
			if t.ID != "custom" {
				cfg.CoreClock = t.CoreClock
				cfg.CoreOffset = t.CoreOffset
				cfg.MemClock = t.MemClock
				cfg.VddcOffset = t.VddcOffset
				cfg.PowerLimit = t.PowerLimit
				cfg.FanSpeed = t.FanSpeed
				cfg.TempLimit = t.TempLimit
				cfg.ResetOC = t.ResetOC
			}
			return a.SaveConfig(cfg)
		}
	}
	return cfg, fmt.Errorf("unknown tuning preset: %s", presetID)
}

// StartMining launches SRBMiner-MULTI using the saved configuration.
func (a *App) StartMining() error {
	if a.tuner.IsRunning() {
		return fmt.Errorf("stop the Auto-Tuner before starting manual mining")
	}
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()
	return a.manager.Start(cfg)
}

// StopMining stops the running SRBMiner-MULTI process cleanly.
func (a *App) StopMining() error {
	if err := a.manager.Stop(); err != nil {
		return err
	}
	a.mu.RLock()
	resetOC := a.isAdmin && a.cfg.ResetOC
	a.mu.RUnlock()
	if resetOC {
		gpu.ResetClocks(context.Background())
	}
	return nil
}

// RestartMining restarts SRBMiner-MULTI with the current saved configuration.
func (a *App) RestartMining() error {
	if a.tuner.IsRunning() {
		return fmt.Errorf("stop the Auto-Tuner first")
	}
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()
	if a.isAdmin && cfg.ResetOC {
		gpu.ResetClocks(context.Background())
	}
	return a.manager.Restart(cfg)
}

// StartAutoTune runs the live 3-phase adaptive GPU power-target auto-tuner.
func (a *App) StartAutoTune(targetPowerW float64) error {
	if !a.isAdmin {
		return fmt.Errorf("Administrator privileges are required for live auto-tuning — click 'Relaunch as Admin' first")
	}
	if a.tuner.IsRunning() {
		return fmt.Errorf("auto-tuner is already running")
	}
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()

	if _, err := cfg.BuildMinerArgs(true); err != nil {
		return err
	}

	baseCtx := a.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}

	go func() {
		_ = a.tuner.Run(baseCtx, cfg, a.manager, targetPowerW, func(winCfg config.Config, win tuner.StepResult) {
			winCfg.TargetPowerW = targetPowerW
			saved, err := a.SaveConfig(winCfg)
			if err == nil {
				if a.ctx != nil {
					runtime.EventsEmit(a.ctx, "config:updated", saved)
				}
				_, _ = a.ExportBatchScript()
				_ = a.manager.Start(saved)
			}
		})
	}()
	return nil
}

// StopAutoTune cancels an in-progress live auto-tune sweep.
func (a *App) StopAutoTune() {
	a.tuner.Stop()
}

// GetAutoTuneProgress returns the latest live auto-tuner state and benchmark table.
func (a *App) GetAutoTuneProgress() tuner.ProgressSnapshot {
	return a.tuner.Progress()
}

// ResetGPUClocks clears locked GPU core and memory clocks back to NVIDIA factory defaults.
func (a *App) ResetGPUClocks() error {
	if !a.isAdmin {
		return fmt.Errorf("Administrator privileges are required to reset GPU clocks")
	}
	gpu.ResetClocks(context.Background())
	return nil
}

// GetTelemetry returns the latest cached telemetry snapshot.
func (a *App) GetTelemetry() TelemetrySnapshot {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.telemetry
}

// RefreshPoolStats fetches live pool, network, price, and wallet payout stats.
func (a *App) RefreshPoolStats() pool.Snapshot {
	a.mu.RLock()
	provider := a.cfg.PoolProvider
	walletAddr := a.cfg.WalletAddr
	a.mu.RUnlock()

	baseCtx := a.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	snap := pool.Fetch(baseCtx, provider, walletAddr)

	a.mu.Lock()
	a.poolSnap = snap
	a.mu.Unlock()

	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "pool:update", snap)
	}
	return snap
}

// FetchOysterWallet queries local Oyster CLI for public receiving addresses and balance.
func (a *App) FetchOysterWallet() (wallet.OysterInfo, error) {
	baseCtx := a.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(baseCtx, 15*time.Second)
	defer cancel()

	info, err := wallet.QueryLocalOyster(ctx)
	a.mu.Lock()
	a.oyster = info
	a.mu.Unlock()
	return info, err
}

// OpenOysterCLI launches oystercli in a dedicated terminal window.
func (a *App) OpenOysterCLI() error {
	return wallet.LaunchOysterCLI()
}

// BrowseMinerExecutable opens a native Windows file picker to locate SRBMiner-MULTI.exe.
func (a *App) BrowseMinerExecutable() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("application context not ready")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select SRBMiner-MULTI.exe",
		Filters: []runtime.FileFilter{
			{DisplayName: "Executable (*.exe)", Pattern: "*.exe"},
			{DisplayName: "All Files (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return "", err
	}
	return path, nil
}

// ExportBatchScript writes start-pearl-mining.bat next to the miner parent directory.
func (a *App) ExportBatchScript() (string, error) {
	a.mu.RLock()
	cfg := a.cfg
	a.mu.RUnlock()

	if cfg.MinerPath == "" {
		return "", fmt.Errorf("configure SRBMiner-MULTI.exe path first")
	}
	parentDir := filepath.Dir(filepath.Dir(cfg.MinerPath))
	if parentDir == "" || parentDir == "." {
		parentDir = filepath.Dir(cfg.MinerPath)
	}
	dest := filepath.Join(parentDir, "start-pearl-mining.bat")
	if err := cfg.ExportBatchFile(dest); err != nil {
		return "", err
	}
	return dest, nil
}

// OpenPoolDashboard opens the active pool's web dashboard in the user's browser.
func (a *App) OpenPoolDashboard() {
	if a.ctx == nil {
		return
	}
	a.mu.RLock()
	url := a.poolSnap.DashboardURL
	provider := a.cfg.PoolProvider
	addr := a.cfg.WalletAddr
	a.mu.RUnlock()

	if url == "" {
		if provider == "kryptex" {
			url = "https://pool.kryptex.com/prl/miner/stats/" + addr
		} else {
			url = "https://pearl.herominers.com/?address=" + addr
		}
	}
	runtime.BrowserOpenURL(a.ctx, url)
}

// OpenMinerFolder opens the miner installation folder in Windows Explorer.
func (a *App) OpenMinerFolder() error {
	a.mu.RLock()
	p := a.cfg.MinerPath
	a.mu.RUnlock()
	if p == "" {
		return fmt.Errorf("miner path is not configured")
	}
	return exec.Command("explorer.exe", filepath.Dir(p)).Start()
}

// RelaunchAsAdmin prompts Windows UAC to restart PearlDeck with Administrator privileges.
func (a *App) RelaunchAsAdmin() error {
	if a.isAdmin {
		return nil
	}
	_ = a.manager.Stop()
	if err := sysutil.RelaunchAsAdmin(); err != nil {
		return err
	}
	if a.ctx != nil {
		go func() {
			time.Sleep(250 * time.Millisecond)
			runtime.Quit(a.ctx)
		}()
	}
	return nil
}

// ClearLogs empties the live console log buffer.
func (a *App) ClearLogs() {
	a.manager.ClearLogs()
}

// GetCommandPreview builds a human-readable CLI preview for the supplied config.
func (a *App) GetCommandPreview(cfg config.Config) string {
	return cfg.FormatCommandLine(true)
}
