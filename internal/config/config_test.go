package config

import (
	"strings"
	"testing"
)

func TestBuildMinerArgs_DefaultAndTuning(t *testing.T) {
	cfg := Config{
		MinerPath:    `C:\Miners\SRBMiner-MULTI.exe`,
		APIPort:      21550,
		PrimaryPool:  "fr.pearl.herominers.com:1200",
		FailoverPool: "de.pearl.herominers.com:1200",
		UseTLS:       true,
		WalletAddr:   "prl1pexampleaddress0000000000000000000000000000000000000000",
		WorkerName:   "rtx2080",
		CoreClock:    1170,
		CoreOffset:   180,
		MemClock:     405,
		VddcOffset:   -60,
		TempLimit:    78,
		ResetOC:      true,
	}

	args, err := cfg.BuildMinerArgs(true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	joined := strings.Join(args, " ")

	expectedTokens := []string{
		"--disable-cpu",
		"--algorithm-gpu pearlhash",
		"--pool fr.pearl.herominers.com:1200,de.pearl.herominers.com:1200",
		"--tls true,true",
		"--wallet prl1pexampleaddress0000000000000000000000000000000000000000",
		"--worker rtx2080",
		"--gpu-cclock 1170",
		"--gpu-coffset 180",
		"--gpu-mclock 405",
		"--gpu-vddc-offset -60",
		"--gpu-off-temperature 78",
		"--gpu-reset-oc",
		"--api-enable --api-port 21550",
	}
	for _, tok := range expectedTokens {
		if !strings.Contains(joined, tok) {
			t.Errorf("expected %q in args: %s", tok, joined)
		}
	}
}

func TestBuildMinerArgs_VddcRequiresCoreClock(t *testing.T) {
	cfg := Config{
		PrimaryPool: "fr.pearl.herominers.com:1200",
		WalletAddr:  "prl1pexample",
		CoreClock:   0,
		VddcOffset:  -50,
	}
	args, err := cfg.BuildMinerArgs(false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(strings.Join(args, " "), "--gpu-vddc-offset") {
		t.Errorf("vddc-offset must not be passed when coreClock is unlocked")
	}
}

func TestBuildMinerArgs_MissingWalletFails(t *testing.T) {
	cfg := Config{
		PrimaryPool: "fr.pearl.herominers.com:1200",
		WalletAddr:  "",
	}
	if _, err := cfg.BuildMinerArgs(true); err == nil {
		t.Fatalf("expected error when wallet address is missing")
	}
}

func TestNeedsAdminForOC(t *testing.T) {
	stock := Config{TempLimit: 83}
	if stock.NeedsAdminForOC() {
		t.Errorf("stock config should not require admin")
	}
	tuned := Config{MemClock: 810}
	if !tuned.NeedsAdminForOC() {
		t.Errorf("memclock config should require admin")
	}
	undervolt := Config{VddcOffset: -50}
	if !undervolt.NeedsAdminForOC() {
		t.Errorf("vddc offset should require admin")
	}
}

func TestNormalizePresetsKeepsBuiltInPreset(t *testing.T) {
	cfg := DefaultConfig()
	cfg.TuningPresetID = "custom" // simulate stale custom tag on stock values
	cfg.NormalizePresets()
	if cfg.TuningPresetID != "stock" {
		t.Errorf("expected stock, got %q", cfg.TuningPresetID)
	}

	// Applying Quiet <70W Starter values should resolve to silent-70w even if caller passed custom.
	cfg.CoreClock = 1110
	cfg.CoreOffset = 150
	cfg.MemClock = 405
	cfg.VddcOffset = -50
	cfg.TempLimit = 75
	cfg.ResetOC = true
	cfg.TuningPresetID = "custom"
	cfg.NormalizePresets()
	if cfg.TuningPresetID != "silent-70w" {
		t.Errorf("expected silent-70w, got %q", cfg.TuningPresetID)
	}

	// Tweaking one clock away from presets should resolve to custom.
	cfg.CoreClock = 1155
	cfg.NormalizePresets()
	if cfg.TuningPresetID != "custom" {
		t.Errorf("expected custom after tweak, got %q", cfg.TuningPresetID)
	}
}
