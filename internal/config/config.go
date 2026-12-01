package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// PoolPreset describes a built-in mining pool preset.
type PoolPreset struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Provider      string `json:"provider"` // "herominers", "kryptex", "custom"
	Region        string `json:"region"`
	PrimaryPool   string `json:"primaryPool"`
	FailoverPool  string `json:"failoverPool"`
	UseTLS        bool   `json:"useTls"`
	FeePercent    float64 `json:"feePercent"`
	PayoutScheme  string `json:"payoutScheme"`
	MinPayoutPRL  float64 `json:"minPayoutPrl"`
	DashboardBase string `json:"dashboardBase"`
}

// TuningPreset describes a GPU tuning profile for PearlHash.
type TuningPreset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	NeedsAdmin  bool   `json:"needsAdmin"`
	CoreClock   int    `json:"coreClock"`   // MHz, 0 = stock
	CoreOffset  int    `json:"coreOffset"`  // MHz, 0 = default
	MemClock    int    `json:"memClock"`    // MHz, 0 = stock (810 / 405 for RTX 20xx efficiency)
	VddcOffset  int    `json:"vddcOffset"`  // mV (-500..0), requires locked CoreClock
	PowerLimit  int    `json:"powerLimit"`  // Watts, 0 = stock
	FanSpeed    int    `json:"fanSpeed"`    // %, 0 = auto
	TempLimit   int    `json:"tempLimit"`   // C, 0 = miner default
	ResetOC     bool   `json:"resetOc"`
}

// Config is the persisted PearlDeck configuration.
type Config struct {
	// Miner binary & API
	MinerPath string `json:"minerPath"`
	APIPort   int    `json:"apiPort"`

	// Pool & Wallet
	PoolPresetID string `json:"poolPresetId"`
	PoolProvider string `json:"poolProvider"` // "herominers", "kryptex", "custom"
	PrimaryPool  string `json:"primaryPool"`
	FailoverPool string `json:"failoverPool"`
	UseTLS       bool   `json:"useTls"`
	WalletAddr   string `json:"walletAddress"`
	WorkerName   string `json:"workerName"`
	PoolPassword string `json:"poolPassword"` // optional, e.g. static diff

	// GPU Tuning
	TuningPresetID string `json:"tuningPresetId"`
	GPUIDs         string `json:"gpuIds"` // optional e.g. "0"
	CoreClock      int    `json:"coreClock"`
	CoreOffset     int    `json:"coreOffset"`
	MemClock       int    `json:"memClock"`
	VddcOffset     int    `json:"vddcOffset"`
	PowerLimit     int    `json:"powerLimit"`
	FanSpeed       int    `json:"fanSpeed"`
	TempLimit      int    `json:"tempLimit"`
	ResetOC        bool   `json:"resetOc"`
	ExtraArgs      string `json:"extraArgs"`

	// App preferences
	AutoStartMining bool    `json:"autoStartMining"`
	ElectricityCost float64 `json:"electricityCost"` // USD/kWh for net profit estimate
	TargetPowerW    float64 `json:"targetPowerW"`    // Optional power ceiling reference line (e.g. 68W)
}

// PoolPresets returns the curated Pearl mining pool presets.
func PoolPresets() []PoolPreset {
	return []PoolPreset{
		{
			ID:            "herominers-fr",
			Name:          "HeroMiners — France (EU)",
			Provider:      "herominers",
			Region:        "France",
			PrimaryPool:   "fr.pearl.herominers.com:1200",
			FailoverPool:  "de.pearl.herominers.com:1200",
			UseTLS:        true,
			FeePercent:    1.0,
			PayoutScheme:  "PPS+",
			MinPayoutPRL:  1.0,
			DashboardBase: "https://pearl.herominers.com/?address=",
		},
		{
			ID:            "herominers-de",
			Name:          "HeroMiners — Germany (EU)",
			Provider:      "herominers",
			Region:        "Germany",
			PrimaryPool:   "de.pearl.herominers.com:1200",
			FailoverPool:  "fr.pearl.herominers.com:1200",
			UseTLS:        true,
			FeePercent:    1.0,
			PayoutScheme:  "PPS+",
			MinPayoutPRL:  1.0,
			DashboardBase: "https://pearl.herominers.com/?address=",
		},
		{
			ID:            "herominers-us",
			Name:          "HeroMiners — US East",
			Provider:      "herominers",
			Region:        "North America",
			PrimaryPool:   "us.pearl.herominers.com:1200",
			FailoverPool:  "us2.pearl.herominers.com:1200",
			UseTLS:        true,
			FeePercent:    1.0,
			PayoutScheme:  "PPS+",
			MinPayoutPRL:  1.0,
			DashboardBase: "https://pearl.herominers.com/?address=",
		},
		{
			ID:            "kryptex-eu",
			Name:          "Kryptex Pool — Europe",
			Provider:      "kryptex",
			Region:        "Europe",
			PrimaryPool:   "prl-eu.kryptex.network:8048",
			FailoverPool:  "prl.kryptex.network:8048",
			UseTLS:        true,
			FeePercent:    3.0,
			PayoutScheme:  "PPS+",
			MinPayoutPRL:  1.0,
			DashboardBase: "https://pool.kryptex.com/prl/miner/stats/",
		},
		{
			ID:            "kryptex-global",
			Name:          "Kryptex Pool — Global",
			Provider:      "kryptex",
			Region:        "Global",
			PrimaryPool:   "prl.kryptex.network:8048",
			FailoverPool:  "prl-eu.kryptex.network:8048",
			UseTLS:        true,
			FeePercent:    3.0,
			PayoutScheme:  "PPS+",
			MinPayoutPRL:  1.0,
			DashboardBase: "https://pool.kryptex.com/prl/miner/stats/",
		},
		{
			ID:            "custom",
			Name:          "Custom Stratum Pool",
			Provider:      "custom",
			Region:        "Custom",
			PrimaryPool:   "",
			FailoverPool:  "",
			UseTLS:        true,
			FeePercent:    0,
			PayoutScheme:  "Custom",
			MinPayoutPRL:  1.0,
			DashboardBase: "",
		},
	}
}

// TuningPresets returns curated PearlHash GPU tuning profiles.
func TuningPresets() []TuningPreset {
	return []TuningPreset{
		{
			ID:          "stock",
			Name:        "Stock (Safe Default)",
			Description: "Factory GPU clocks and fan curve. Works without Administrator privileges.",
			NeedsAdmin:  false,
			TempLimit:   83,
			ResetOC:     false,
		},
		{
			ID:          "silent-70w",
			Name:        "Quiet <70W Starter",
			Description: "Low-wattage starting profile (405 MHz VRAM, locked core + positive offset + undervolt). Use Live Auto-Tuner below to optimize for your exact card.",
			NeedsAdmin:  true,
			CoreClock:   1110,
			CoreOffset:  150,
			MemClock:    405,
			VddcOffset:  -50,
			TempLimit:   75,
			ResetOC:     true,
		},
		{
			ID:          "balanced-810",
			Name:        "Efficient 810 MHz VRAM",
			Description: "Locks memory clock to 810 MHz (recommended for RTX 2000/3000/4000 PearlHash). Cuts power & heat with minimal hashrate loss.",
			NeedsAdmin:  true,
			MemClock:    810,
			TempLimit:   80,
			ResetOC:     true,
		},
		{
			ID:          "eco-405",
			Name:        "Ultra-Eco 405 MHz VRAM",
			Description: "Locks memory clock to 405 MHz for coolest, quietest operation on core-heavy PearlHash.",
			NeedsAdmin:  true,
			MemClock:    405,
			TempLimit:   78,
			ResetOC:     true,
		},
		{
			ID:          "custom",
			Name:        "Custom Manual Tuning",
			Description: "Fine-tune core clock, core offset, voltage offset, memory clock, power limit, fan speed, and thermal limit.",
			NeedsAdmin:  true,
			TempLimit:   82,
			ResetOC:     true,
		},
	}
}

// ConfigDir returns the OS-appropriate config directory for PearlDeck.
func ConfigDir() (string, error) {
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			var err error
			base, err = os.UserConfigDir()
			if err != nil {
				return "", err
			}
		}
		return filepath.Join(base, "PearlDeck"), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "pearldeck"), nil
}

// ConfigFilePath returns the full path to config.json.
func ConfigFilePath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// DetectMinerPath searches common install paths for SRBMiner-MULTI.exe.
func DetectMinerPath() string {
	home, _ := os.UserHomeDir()
	localApp := os.Getenv("LOCALAPPDATA")

	searchRoots := []string{}
	if home != "" {
		searchRoots = append(searchRoots,
			filepath.Join(home, "PearlMiner"),
			filepath.Join(home, "Downloads"),
		)
	}
	if localApp != "" {
		searchRoots = append(searchRoots, filepath.Join(localApp, "Pearl"))
	}
	searchRoots = append(searchRoots, `C:\PearlMiner`, `C:\Miners`)

	target := "SRBMiner-MULTI.exe"
	if runtime.GOOS != "windows" {
		target = "SRBMiner-MULTI"
	}

	for _, root := range searchRoots {
		direct := filepath.Join(root, target)
		if info, err := os.Stat(direct); err == nil && !info.IsDir() {
			return direct
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			cand := filepath.Join(root, e.Name(), target)
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				return cand
			}
		}
	}
	return ""
}

// DefaultConfig creates a sensible default configuration using runtime discovery.
func DefaultConfig() Config {
	host, _ := os.Hostname()
	worker := sanitizeWorkerName(host)
	if worker == "" {
		worker = "rig01"
	}
	return Config{
		MinerPath:       DetectMinerPath(),
		APIPort:         21550,
		PoolPresetID:    "herominers-fr",
		PoolProvider:    "herominers",
		PrimaryPool:     "fr.pearl.herominers.com:1200",
		FailoverPool:    "de.pearl.herominers.com:1200",
		UseTLS:          true,
		WalletAddr:      "",
		WorkerName:      worker,
		PoolPassword:    "",
		TuningPresetID:  "stock",
		TempLimit:       83,
		ResetOC:         false,
		AutoStartMining: false,
		ElectricityCost: 0.20,
		TargetPowerW:    68,
	}
}

func sanitizeWorkerName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) > 24 {
		out = out[:24]
	}
	return out
}

// Load reads config.json, or returns DefaultConfig if it does not exist yet.
func Load() (Config, error) {
	cfg := DefaultConfig()
	path, err := ConfigFilePath()
	if err != nil {
		return cfg, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultConfig(), fmt.Errorf("parse config: %w", err)
	}
	if cfg.APIPort <= 0 || cfg.APIPort > 65535 {
		cfg.APIPort = 21550
	}
	if cfg.TargetPowerW <= 0 {
		cfg.TargetPowerW = 68
	}
	if cfg.MinerPath == "" {
		cfg.MinerPath = DetectMinerPath()
	}
	cfg.NormalizePresets()
	return cfg, nil
}

// NormalizePresets keeps TuningPresetID and PoolPresetID consistent with actual values.
func (c *Config) NormalizePresets() {
	matchedTuning := "custom"
	if strings.TrimSpace(c.ExtraArgs) == "" && strings.TrimSpace(c.GPUIDs) == "" {
		for _, p := range TuningPresets() {
			if p.ID == "custom" {
				continue
			}
			if c.CoreClock == p.CoreClock &&
				c.CoreOffset == p.CoreOffset &&
				c.MemClock == p.MemClock &&
				c.VddcOffset == p.VddcOffset &&
				c.PowerLimit == p.PowerLimit &&
				c.FanSpeed == p.FanSpeed &&
				c.TempLimit == p.TempLimit &&
				c.ResetOC == p.ResetOC {
				matchedTuning = p.ID
				break
			}
		}
	}
	c.TuningPresetID = matchedTuning

	matchedPool := "custom"
	primary := strings.ToLower(strings.TrimSpace(c.PrimaryPool))
	failover := strings.ToLower(strings.TrimSpace(c.FailoverPool))
	for _, p := range PoolPresets() {
		if p.ID == "custom" {
			continue
		}
		if primary == strings.ToLower(p.PrimaryPool) &&
			failover == strings.ToLower(p.FailoverPool) &&
			c.UseTLS == p.UseTLS {
			matchedPool = p.ID
			c.PoolProvider = p.Provider
			break
		}
	}
	c.PoolPresetID = matchedPool
	if matchedPool == "custom" {
		switch {
		case strings.Contains(primary, "herominers"):
			c.PoolProvider = "herominers"
		case strings.Contains(primary, "kryptex"):
			c.PoolProvider = "kryptex"
		default:
			c.PoolProvider = "custom"
		}
	}
}

// Save writes cfg atomically to config.json.
func Save(cfg Config) error {
	path, err := ConfigFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// NeedsAdminForOC returns true if any configured tuning option requires NVML admin privileges.
func (c Config) NeedsAdminForOC() bool {
	return c.CoreClock > 0 || c.CoreOffset != 0 || c.MemClock > 0 || c.VddcOffset < 0 || c.PowerLimit > 0 || c.FanSpeed > 0
}

// BuildMinerArgs builds the exact SRBMiner-MULTI command-line arguments.
func (c Config) BuildMinerArgs(includeAPI bool) ([]string, error) {
	primary := strings.TrimSpace(c.PrimaryPool)
	if primary == "" {
		return nil, fmt.Errorf("primary pool address is required")
	}
	wallet := strings.TrimSpace(c.WalletAddr)
	if wallet == "" {
		return nil, fmt.Errorf("Pearl wallet address (prl1p...) is required")
	}

	poolArg := primary
	tlsArg := "false"
	if c.UseTLS {
		tlsArg = "true"
	}
	if failover := strings.TrimSpace(c.FailoverPool); failover != "" {
		poolArg = primary + "," + failover
		if c.UseTLS {
			tlsArg = "true,true"
		} else {
			tlsArg = "false,false"
		}
	}

	args := []string{
		"--disable-cpu",
		"--algorithm-gpu", "pearlhash",
		"--pool", poolArg,
		"--tls", tlsArg,
		"--wallet", wallet,
	}

	if worker := strings.TrimSpace(c.WorkerName); worker != "" {
		args = append(args, "--worker", worker)
	}
	if pw := strings.TrimSpace(c.PoolPassword); pw != "" {
		args = append(args, "--password", pw)
	}
	if ids := strings.TrimSpace(c.GPUIDs); ids != "" {
		args = append(args, "--gpu-id", ids)
	}
	if c.CoreClock > 0 {
		args = append(args, "--gpu-cclock", fmt.Sprintf("%d", c.CoreClock))
	}
	if c.CoreOffset != 0 {
		args = append(args, "--gpu-coffset", fmt.Sprintf("%d", c.CoreOffset))
	}
	if c.MemClock > 0 {
		args = append(args, "--gpu-mclock", fmt.Sprintf("%d", c.MemClock))
	}
	// SRBMiner requires a fixed --gpu-cclock lock before applying --gpu-vddc-offset (-500..0 mV).
	if c.VddcOffset < 0 && c.CoreClock > 0 {
		v := c.VddcOffset
		if v < -500 {
			v = -500
		}
		args = append(args, "--gpu-vddc-offset", fmt.Sprintf("%d", v))
	}
	if c.PowerLimit > 0 {
		args = append(args, "--gpu-plimit", fmt.Sprintf("%d", c.PowerLimit))
	}
	if c.FanSpeed > 0 {
		args = append(args, "--gpu-fan", fmt.Sprintf("%d", c.FanSpeed))
	}
	if c.TempLimit > 0 {
		args = append(args, "--gpu-off-temperature", fmt.Sprintf("%d", c.TempLimit))
	}
	if c.ResetOC && c.NeedsAdminForOC() {
		args = append(args, "--gpu-reset-oc")
	}
	if includeAPI {
		port := c.APIPort
		if port <= 0 {
			port = 21550
		}
		args = append(args, "--api-enable", "--api-port", fmt.Sprintf("%d", port))
	}
	if extra := strings.TrimSpace(c.ExtraArgs); extra != "" {
		args = append(args, strings.Fields(extra)...)
	}

	return args, nil
}

// FormatCommandLine formats a readable command line preview.
func (c Config) FormatCommandLine(includeAPI bool) string {
	args, err := c.BuildMinerArgs(includeAPI)
	if err != nil {
		return ""
	}
	exe := filepath.Base(c.MinerPath)
	if exe == "" || exe == "." {
		exe = "SRBMiner-MULTI.exe"
	}
	quoted := make([]string, 0, len(args)+1)
	quoted = append(quoted, exe)
	for _, a := range args {
		if strings.ContainsAny(a, " \t") {
			quoted = append(quoted, `"`+a+`"`)
		} else {
			quoted = append(quoted, a)
		}
	}
	return strings.Join(quoted, " ")
}

// ExportBatchFile writes a standalone start-pearl-mining.bat next to the miner folder.
func (c Config) ExportBatchFile(destPath string) error {
	args, err := c.BuildMinerArgs(true)
	if err != nil {
		return err
	}
	minerDir := filepath.Dir(c.MinerPath)
	exeName := filepath.Base(c.MinerPath)
	if exeName == "" || exeName == "." {
		exeName = "SRBMiner-MULTI.exe"
	}

	var b strings.Builder
	b.WriteString("@echo off\r\n")
	if minerDir != "" && minerDir != "." {
		b.WriteString(fmt.Sprintf("cd /d \"%s\"\r\n", minerDir))
	}
	b.WriteString("title PearlDeck — PearlHash Miner\r\n\r\n")
	b.WriteString(exeName)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.ContainsAny(arg, " \t") {
			arg = `"` + arg + `"`
		}
		b.WriteString(" " + arg)
	}
	b.WriteString("\r\n\r\npause\r\n")

	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(destPath, []byte(b.String()), 0o644)
}
