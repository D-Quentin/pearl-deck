package wallet

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// OysterInfo describes the local Pearl/Oyster CLI installation and discovered addresses.
type OysterInfo struct {
	Installed      bool     `json:"installed"`
	BinDir         string   `json:"binDir"`
	WalletDBExists bool     `json:"walletDbExists"`
	DaemonRunning  bool     `json:"daemonRunning"`
	Addresses      []string `json:"addresses"`
	BalancePRL     float64  `json:"balancePrl"`
	HasBalance     bool     `json:"hasBalance"`
	Message        string   `json:"message"`
}

// FindPearlBinDir locates prlctl/oyster either on PATH or in %LOCALAPPDATA%\Pearl\bin.
func FindPearlBinDir() string {
	if p, err := exec.LookPath("prlctl.exe"); err == nil {
		return filepath.Dir(p)
	}
	if p, err := exec.LookPath("prlctl"); err == nil {
		return filepath.Dir(p)
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		cand := filepath.Join(local, "Pearl", "bin")
		if _, err := os.Stat(filepath.Join(cand, "prlctl.exe")); err == nil {
			return cand
		}
	}
	return ""
}

// Detect checks whether Oyster/prlctl binaries and wallet.db are present locally.
func Detect() OysterInfo {
	info := OysterInfo{}
	binDir := FindPearlBinDir()
	if binDir != "" {
		info.Installed = true
		info.BinDir = binDir
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		dbPath := filepath.Join(local, "Oyster", "mainnet", "wallet.db")
		if _, err := os.Stat(dbPath); err == nil {
			info.WalletDBExists = true
		}
	}
	return info
}

// QueryLocalOyster reads existing public receiving addresses and balance from the local Oyster wallet.
// If oyster.exe is not currently running, it briefly starts it hidden, reads public data, and stops it cleanly.
// Never requests or handles the wallet passphrase.
func QueryLocalOyster(ctx context.Context) (OysterInfo, error) {
	info := Detect()
	if !info.Installed {
		return info, fmt.Errorf("Pearl CLI tools (oyster/prlctl) not found")
	}

	prlctl := filepath.Join(info.BinDir, "prlctl.exe")
	oysterExe := filepath.Join(info.BinDir, "oyster.exe")

	// Try querying an already-running oyster daemon first.
	addrs, bal, hasBal, err := queryRPC(ctx, prlctl)
	if err == nil {
		info.DaemonRunning = true
		info.Addresses = addrs
		info.BalancePRL = bal
		info.HasBalance = hasBal
		info.Message = "Connected to running Oyster daemon."
		return info, nil
	}

	if !info.WalletDBExists {
		return info, fmt.Errorf("Oyster wallet.db not found — create a wallet with oystercli first")
	}

	// Start oyster temporarily to read public receiving addresses.
	cmd := exec.Command(oysterExe)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	if err := cmd.Start(); err != nil {
		return info, fmt.Errorf("start oyster: %w", err)
	}
	defer func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		stopCmd := exec.CommandContext(stopCtx, prlctl, "--wallet", "stop")
		stopCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
		_ = stopCmd.Run()
		time.Sleep(800 * time.Millisecond)
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}()

	var lastErr error
	for i := 0; i < 16; i++ {
		select {
		case <-ctx.Done():
			return info, ctx.Err()
		case <-time.After(400 * time.Millisecond):
		}
		addrs, bal, hasBal, lastErr = queryRPC(ctx, prlctl)
		if lastErr == nil {
			info.Addresses = addrs
			info.BalancePRL = bal
			info.HasBalance = hasBal
			info.Message = fmt.Sprintf("Loaded %d receiving address(es) from local Oyster wallet.", len(addrs))
			return info, nil
		}
	}
	return info, fmt.Errorf("oyster RPC did not respond: %v", lastErr)
}

func queryRPC(ctx context.Context, prlctl string) ([]string, float64, bool, error) {
	qctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	out, err := runHidden(qctx, prlctl, "--wallet", "getaddressesbyaccount", "default")
	if err != nil {
		return nil, 0, false, err
	}
	var addrs []string
	if err := json.Unmarshal([]byte(out), &addrs); err != nil {
		return nil, 0, false, err
	}

	var bal float64
	var hasBal bool
	if balOut, err := runHidden(qctx, prlctl, "--wallet", "getbalance"); err == nil {
		if f, perr := strconv.ParseFloat(strings.TrimSpace(balOut), 64); perr == nil {
			bal = f
			hasBal = true
		}
	}
	return addrs, bal, hasBal, nil
}

func runHidden(ctx context.Context, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: 0x08000000,
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("%s", msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// LaunchOysterCLI opens oystercli in a visible PowerShell window.
func LaunchOysterCLI() error {
	binDir := FindPearlBinDir()
	if binDir == "" {
		return fmt.Errorf("oystercli.exe not found")
	}
	cliExe := filepath.Join(binDir, "oystercli.exe")
	if _, err := os.Stat(cliExe); err != nil {
		return fmt.Errorf("oystercli.exe not found in %s", binDir)
	}
	cmd := exec.Command("cmd.exe", "/c", "start", "Oyster Wallet CLI", "powershell.exe", "-NoExit", "-Command",
		fmt.Sprintf(`$env:PATH = "%s;$env:PATH"; & "%s"`, binDir, cliExe))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}
