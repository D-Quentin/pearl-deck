# PearlDeck

A native Windows desktop control center built in **Go + Wails v2 (WebView2)** for managing **Pearl (`pearlhash`)** GPU mining with **SRBMiner-MULTI**, live NVIDIA telemetry, mining pool statistics, and local **Oyster** wallet integration.

## Features

- **One-Click Miner Lifecycle Control** — Start, stop, and restart `SRBMiner-MULTI` cleanly inside the app. Binds the child process to a Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) so no orphan GPU process ever remains if the app closes.
- **Live Telemetry & Session Charts** — Streams live `TH/s` hashrate (1m / 15m avg), accepted/rejected/compute-error shares, GPU temperature, fan speed, power draw, and `TH/W` efficiency from SRBMiner's local HTTP API alongside continuous `nvidia-smi` telemetry (even when idle).
- **Live Power-Target Auto-Tuner** — Set a target board wattage (e.g., `68 W` to eliminate GPU coil whine below `70 W`) and let PearlDeck run a live 3-phase adaptive sweep (VRAM `405`/`810 MHz` comparison, binary core-clock search, and positive core-offset + `--gpu-vddc-offset` undervolting) measured with 1-second `nvidia-smi` board power sampling, automatically locking and saving the fastest stable profile within your wattage budget.
- **PearlHash GPU Tuning Profiles** — Built-in presets for stock operation, **Quiet <70W Starter**, **Efficient 810 MHz VRAM**, **Ultra-Eco 405 MHz VRAM**, and custom clocks/offset/voltage/power/fan/thermal cutoff (`--gpu-off-temperature`), plus clean clock resets and a 1-click **Relaunch as Administrator** UAC helper.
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
