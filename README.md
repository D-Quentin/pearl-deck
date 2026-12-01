# PearlDeck

A native Windows desktop control center built in **Go + Wails v2 (WebView2)** for managing **Pearl (`pearlhash`)** GPU mining with **SRBMiner-MULTI**, live NVIDIA telemetry, mining pool statistics, and local **Oyster** wallet integration.

## Features

- **One-Click Miner Lifecycle Control** — Start, stop, and restart `SRBMiner-MULTI` cleanly inside the app. Binds the child process to a Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) so no orphan GPU process ever remains if the app closes.
- **Live Telemetry & Session Charts** — Streams live `TH/s` hashrate (1m / 15m avg), accepted/rejected/compute-error shares, GPU temperature, fan speed, power draw, and `TH/W` efficiency from SRBMiner's local HTTP API alongside continuous `nvidia-smi` telemetry (even when idle).
- **PearlHash GPU Tuning Profiles** — Built-in presets for stock operation, **Efficient 810 MHz VRAM**, **Ultra-Eco 405 MHz VRAM** (ideal for core-heavy `pearlhash` on RTX 2000–5000 GPUs), and custom clocks/power/fan/thermal limits, plus a 1-click **Relaunch as Administrator** UAC helper when NVML clock locking is enabled.
- **Pool & Profitability Dashboard** — Presets for **HeroMiners** (FR / DE / US) and **Kryptex Pool** (EU / Global) with TLS encryption and automatic failover, live PRL price, network height, pending/paid balance, payout progress bar, and net daily profit estimates.
- **Local Oyster Wallet Integration** — Auto-discovers your public `prl1p...` receiving address from local Pearl CLI tools (`oyster` / `prlctl`) without ever touching or prompting for your wallet passphrase, plus a shortcut to open `oystercli`.
- **Live Colorized Console & `.bat` Sync** — Filterable live miner console, generated CLI command preview, and 1-click export to `start-pearl-mining.bat`.

## Prerequisites (Windows)

- Windows 10 / 11 (x64) with Microsoft Edge WebView2 Runtime (built into Windows 10/11)
- [Go](https://go.dev/) 1.24+ (no C compiler / CGO required)
- [SRBMiner-MULTI](https://github.com/doktor83/SRBMiner-Multi/releases) (with `pearlhash` support)
- NVIDIA GPU + drivers (`nvidia-smi` on `PATH`)
- Optional: [Pearl CLI tools](https://github.com/pearl-research-labs/pearl) (`oyster`, `oystercli`, `prlctl`) for automatic local address discovery

## Build from Source

```powershell
git clone https://github.com/D-Quentin/pearl-deck.git
cd pearl-deck
go build -tags production -ldflags="-s -w -H windowsgui" -o PearlDeck.exe .
```

Run `.\PearlDeck.exe` to launch. Configuration is stored locally at `%LOCALAPPDATA%\PearlDeck\config.json` (never inside the repository).

## Run Tests

```powershell
go test -v ./...
```

## License

MIT
