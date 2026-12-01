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
		MemClock:     810,
		TempLimit:    80,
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
		"--gpu-mclock 810",
		"--gpu-temperature-limit 80",
		"--gpu-reset-oc",
		"--api-enable --api-port 21550",
	}
	for _, tok := range expectedTokens {
		if !strings.Contains(joined, tok) {
			t.Errorf("expected %q in args: %s", tok, joined)
		}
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
}
