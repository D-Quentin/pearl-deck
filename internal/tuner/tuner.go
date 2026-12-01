package tuner

import (
	"context"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/D-Quentin/pearl-deck/internal/config"
	"github.com/D-Quentin/pearl-deck/internal/gpu"
	"github.com/D-Quentin/pearl-deck/internal/miner"
)

// Candidate defines a single GPU OC/undervolt combination to benchmark live.
type Candidate struct {
	Label      string `json:"label"`
	CoreClock  int    `json:"coreClock"`
	CoreOffset int    `json:"coreOffset"`
	MemClock   int    `json:"memClock"`
	VddcOffset int    `json:"vddcOffset"`
}

// StepResult records measured live stability, power, and hashrate for one candidate.
type StepResult struct {
	Step           int       `json:"step"`
	Candidate      Candidate `json:"candidate"`
	HashrateTH     float64   `json:"hashrateTh"`
	AvgPowerW      float64   `json:"avgPowerW"`
	P90PowerW      float64   `json:"p90PowerW"`
	PeakPowerW     float64   `json:"peakPowerW"`
	EfficiencyTHW  float64   `json:"efficiencyThW"`
	TempC          int       `json:"tempC"`
	ActualCoreMHz  int       `json:"actualCoreMhz"`
	ActualMemMHz   int       `json:"actualMemMhz"`
	ComputeErrors  int       `json:"computeErrors"`
	WithinBudget   bool      `json:"withinBudget"`
	Status         string    `json:"status"` // "pass", "over-power", "unstable", "winner"
	Note           string    `json:"note"`
}

// ProgressSnapshot is pushed live to the frontend during auto-tuning.
type ProgressSnapshot struct {
	Running        bool         `json:"running"`
	TargetPowerW   float64      `json:"targetPowerW"`
	Phase          string       `json:"phase"`
	Message        string       `json:"message"`
	CurrentStep    int          `json:"currentStep"`
	EstimatedSteps int          `json:"estimatedSteps"`
	Current        *Candidate   `json:"current,omitempty"`
	Results        []StepResult `json:"results"`
	Winner         *StepResult  `json:"winner,omitempty"`
	Completed      bool         `json:"completed"`
	Error          string       `json:"error"`
}

// Engine orchestrates live adaptive GPU power-target tuning using SRBMiner + nvidia-smi.
type Engine struct {
	mu       sync.Mutex
	running  bool
	cancel   context.CancelFunc
	progress ProgressSnapshot
	onUpdate func(ProgressSnapshot)
}

// NewEngine creates a new auto-tuner engine.
func NewEngine(onUpdate func(ProgressSnapshot)) *Engine {
	return &Engine{
		onUpdate: onUpdate,
		progress: ProgressSnapshot{
			TargetPowerW: 68,
			Results:      []StepResult{},
		},
	}
}

// Progress returns a copy of the latest tuning status.
func (e *Engine) Progress() ProgressSnapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.copyProgressLocked()
}

func (e *Engine) copyProgressLocked() ProgressSnapshot {
	snap := e.progress
	snap.Results = make([]StepResult, len(e.progress.Results))
	copy(snap.Results, e.progress.Results)
	if e.progress.Current != nil {
		c := *e.progress.Current
		snap.Current = &c
	}
	if e.progress.Winner != nil {
		w := *e.progress.Winner
		snap.Winner = &w
	}
	return snap
}

func (e *Engine) emit() {
	e.mu.Lock()
	snap := e.copyProgressLocked()
	cb := e.onUpdate
	e.mu.Unlock()
	if cb != nil {
		cb(snap)
	}
}

// IsRunning reports whether an auto-tune sweep is currently active.
func (e *Engine) IsRunning() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// Stop cancels an active auto-tune run.
func (e *Engine) Stop() {
	e.mu.Lock()
	cancel := e.cancel
	e.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Run executes the 3-phase adaptive power-target sweep synchronously (caller runs in a goroutine).
// onWinner is invoked with the updated Config when a winning profile is found.
func (e *Engine) Run(
	parentCtx context.Context,
	baseCfg config.Config,
	mgr *miner.Manager,
	targetPowerW float64,
	onWinner func(winnerCfg config.Config, win StepResult),
) error {
	if targetPowerW < 45 {
		targetPowerW = 45
	}
	if targetPowerW > 300 {
		targetPowerW = 300
	}

	e.mu.Lock()
	if e.running {
		e.mu.Unlock()
		return fmt.Errorf("auto-tuner is already running")
	}
	ctx, cancel := context.WithCancel(parentCtx)
	e.running = true
	e.cancel = cancel
	e.progress = ProgressSnapshot{
		Running:        true,
		TargetPowerW:   targetPowerW,
		Phase:          "Preparing",
		Message:        fmt.Sprintf("Starting live auto-tune for ≤ %.0f W total board power...", targetPowerW),
		CurrentStep:    0,
		EstimatedSteps: 9,
		Results:        make([]StepResult, 0, 12),
	}
	e.mu.Unlock()
	e.emit()

	defer func() {
		cancel()
		e.mu.Lock()
		e.running = false
		e.cancel = nil
		e.progress.Running = false
		e.progress.Current = nil
		e.mu.Unlock()
		e.emit()
	}()

	// Tolerance: keep average <= targetPowerW and 90th-percentile board power <= targetPowerW + 2W.
	// When target is 68W, this holds average <= 68W and steady peaks <= 70W (below coil whine threshold).
	p90Limit := targetPowerW + 2.0
	stepNum := 0

	eval := func(phase string, c Candidate) (StepResult, bool) {
		stepNum++
		c.CoreClock = snapClock15(c.CoreClock)

		e.mu.Lock()
		e.progress.Phase = phase
		e.progress.CurrentStep = stepNum
		if stepNum > e.progress.EstimatedSteps {
			e.progress.EstimatedSteps = stepNum
		}
		cc := c
		e.progress.Current = &cc
		e.progress.Message = fmt.Sprintf(
			"Testing %s (Core %d MHz, Offset %+d, VRAM %d MHz, Vddc %d mV) — warming up & sampling...",
			c.Label, c.CoreClock, c.CoreOffset, c.MemClock, c.VddcOffset,
		)
		e.mu.Unlock()
		e.emit()

		res := benchmarkCandidate(ctx, baseCfg, mgr, stepNum, c, targetPowerW, p90Limit)
		if ctx.Err() != nil {
			return res, false
		}

		e.mu.Lock()
		e.progress.Results = append(e.progress.Results, res)
		e.progress.Message = fmt.Sprintf(
			"Step %d complete: %.2f TH/s @ %.1f W avg (%.1f W p90) — %s",
			stepNum, res.HashrateTH, res.AvgPowerW, res.P90PowerW, res.Status,
		)
		e.mu.Unlock()
		e.emit()
		return res, true
	}

	// --- Phase 1: VRAM Clock Shootout (405 MHz vs 810 MHz) ---
	// Start at a safe mid-low core clock (1200 MHz + 150 offset) that stays out of P5 collapse.
	refCore := 1200
	refOffset := 150
	r405, ok := eval("Phase 1/3 · VRAM Comparison", Candidate{
		Label: "VRAM 405 baseline", CoreClock: refCore, CoreOffset: refOffset, MemClock: 405, VddcOffset: 0,
	})
	if !ok {
		return e.finishCancelled(mgr)
	}

	r810, ok := eval("Phase 1/3 · VRAM Comparison", Candidate{
		Label: "VRAM 810 baseline", CoreClock: refCore, CoreOffset: refOffset, MemClock: 810, VddcOffset: 0,
	})
	if !ok {
		return e.finishCancelled(mgr)
	}

	bestMem := 405
	// Prefer 810 MHz only if 405 failed or 810 delivers >= 10% better TH/W efficiency.
	if r405.Status == "unstable" || r405.HashrateTH <= 0 {
		bestMem = 810
	} else if r810.HashrateTH > 0 && r810.EfficiencyTHW > r405.EfficiencyTHW*1.10 {
		bestMem = 810
	}

	// Seed binary search bounds around the winning VRAM baseline result.
	refRes := r405
	if bestMem == 810 {
		refRes = r810
	}

	// --- Phase 2: Binary Search for Exact Max Core Clock Under Target Power ---
	lowCore := 900
	highCore := 1800
	if refRes.WithinBudget && refRes.HashrateTH > 0 {
		lowCore = refCore
	} else if refRes.AvgPowerW > 0 {
		highCore = refCore
	}

	// Run 4 binary search probes (~45-60 MHz resolution across full clock range).
	for i := 0; i < 4; i++ {
		if highCore-lowCore < 30 {
			break
		}
		mid := snapClock15((lowCore + highCore) / 2)
		if mid == refCore || mid == lowCore || mid == highCore {
			break
		}
		res, ok := eval("Phase 2/3 · Core Clock Search", Candidate{
			Label:      fmt.Sprintf("Core %d MHz", mid),
			CoreClock:  mid,
			CoreOffset: refOffset,
			MemClock:   bestMem,
			VddcOffset: 0,
		})
		if !ok {
			return e.finishCancelled(mgr)
		}
		if res.WithinBudget && res.HashrateTH > 0 {
			lowCore = mid
		} else {
			highCore = mid
		}
	}

	// Pick best passing core so far from Phases 1–2.
	bestSoFar := selectBest(e.Progress().Results)
	anchorCore := lowCore
	if bestSoFar != nil {
		anchorCore = bestSoFar.Candidate.CoreClock
	}

	// --- Phase 3: Undervolt + Higher Core Offset Efficiency Push ---
	// Adding positive core offset and negative voltage offset lowers wattage at the same clock,
	// letting us push core clock higher while remaining strictly under targetPowerW.
	pushSteps := []Candidate{
		{
			Label:      "Undervolt +45 MHz",
			CoreClock:  snapClock15(anchorCore + 45),
			CoreOffset: 180,
			MemClock:   bestMem,
			VddcOffset: -50,
		},
		{
			Label:      "Undervolt +90 MHz",
			CoreClock:  snapClock15(anchorCore + 90),
			CoreOffset: 210,
			MemClock:   bestMem,
			VddcOffset: -80,
		},
		{
			Label:      "Deep Eco Undervolt",
			CoreClock:  snapClock15(anchorCore + 15),
			CoreOffset: 210,
			MemClock:   bestMem,
			VddcOffset: -90,
		},
	}

	for idx, cand := range pushSteps {
		if cand.CoreClock > 1950 {
			cand.CoreClock = 1950
		}
		res, ok := eval("Phase 3/3 · Undervolt & Offset Push", cand)
		if !ok {
			return e.finishCancelled(mgr)
		}
		// If step 1 already went over budget or became unstable, skip the even more aggressive step 2
		// and jump straight to the conservative "Deep Eco Undervolt" step.
		if idx == 0 && (!res.WithinBudget || res.Status == "unstable") {
			continue
		}
		// If step 2 succeeded cleanly within budget, try one bonus step (+135 MHz)!
		if idx == 1 && res.WithinBudget && res.Status == "pass" && res.HashrateTH > 0 {
			_, ok := eval("Phase 3/3 · Bonus Push", Candidate{
				Label:      "Undervolt +135 MHz",
				CoreClock:  snapClock15(anchorCore + 135),
				CoreOffset: 210,
				MemClock:   bestMem,
				VddcOffset: -100,
			})
			if !ok {
				return e.finishCancelled(mgr)
			}
			break
		}
	}

	// Select final winner across all tested steps.
	_ = mgr.Stop()
	gpu.ResetClocks(context.Background())

	e.mu.Lock()
	winner := selectBest(e.progress.Results)
	if winner == nil {
		winner = selectLowestPowerValid(e.progress.Results)
	}
	if winner != nil {
		for i := range e.progress.Results {
			if e.progress.Results[i].Step == winner.Step {
				e.progress.Results[i].Status = "winner"
			}
		}
		wCopy := *winner
		wCopy.Status = "winner"
		e.progress.Winner = &wCopy
		e.progress.Completed = true
		e.progress.Phase = "Completed"
		if winner.WithinBudget {
			e.progress.Message = fmt.Sprintf(
				"Optimal profile locked: %.2f TH/s @ %.1f W avg (%.1f W p90) — Core %d MHz, Offset %+d, VRAM %d MHz, Vddc %d mV",
				winner.HashrateTH, winner.AvgPowerW, winner.P90PowerW,
				winner.Candidate.CoreClock, winner.Candidate.CoreOffset, winner.Candidate.MemClock, winner.Candidate.VddcOffset,
			)
		} else {
			e.progress.Message = fmt.Sprintf(
				"Closest stable profile (lowest power found): %.2f TH/s @ %.1f W avg — Core %d MHz, VRAM %d MHz",
				winner.HashrateTH, winner.AvgPowerW, winner.Candidate.CoreClock, winner.Candidate.MemClock,
			)
		}
	} else {
		e.progress.Completed = true
		e.progress.Phase = "Failed"
		e.progress.Error = "No valid stable profile produced a hashrate. Check SRBMiner logs and Administrator privileges."
		e.progress.Message = e.progress.Error
	}
	e.mu.Unlock()
	e.emit()

	if winner != nil && onWinner != nil {
		winCfg := baseCfg
		winCfg.TuningPresetID = "custom"
		winCfg.CoreClock = winner.Candidate.CoreClock
		winCfg.CoreOffset = winner.Candidate.CoreOffset
		winCfg.MemClock = winner.Candidate.MemClock
		winCfg.VddcOffset = winner.Candidate.VddcOffset
		winCfg.PowerLimit = 0 // Do not clamp against VBIOS min power limit; clocks+vddc control power directly.
		winCfg.ResetOC = true
		onWinner(winCfg, *winner)
	}

	return nil
}

func (e *Engine) finishCancelled(mgr *miner.Manager) error {
	_ = mgr.Stop()
	gpu.ResetClocks(context.Background())
	e.mu.Lock()
	e.progress.Phase = "Cancelled"
	e.progress.Message = "Auto-tuner stopped by user. GPU clocks reset to defaults."
	e.mu.Unlock()
	e.emit()
	return context.Canceled
}

func benchmarkCandidate(
	ctx context.Context,
	baseCfg config.Config,
	mgr *miner.Manager,
	step int,
	c Candidate,
	targetPowerW float64,
	p90Limit float64,
) StepResult {
	res := StepResult{
		Step:      step,
		Candidate: c,
		Status:    "unstable",
	}

	_ = mgr.Stop()
	gpu.ResetClocks(ctx)
	if !sleepCtx(ctx, 1200*time.Millisecond) {
		return res
	}

	testCfg := baseCfg
	testCfg.CoreClock = c.CoreClock
	testCfg.CoreOffset = c.CoreOffset
	testCfg.MemClock = c.MemClock
	testCfg.VddcOffset = c.VddcOffset
	testCfg.PowerLimit = 0
	testCfg.ResetOC = true

	if err := mgr.Start(testCfg); err != nil {
		res.Note = "start failed: " + err.Error()
		return res
	}

	// Warmup phase: wait 14s so kernel compiles/loads, pool connects, and GPU clocks settle.
	for i := 0; i < 14; i++ {
		if !sleepCtx(ctx, time.Second) {
			return res
		}
		st := mgr.Status().State
		if st == miner.StateError || st == miner.StateStopped {
			res.Note = "miner crashed during warmup (unstable undervolt/offset)"
			return res
		}
	}

	// Sampling phase: 14 seconds of 1s nvidia-smi board power + SRBMiner API telemetry.
	powerSamples := make([]float64, 0, 14)
	var lastHashTH float64
	var maxTemp int
	var totalHW int
	var actCore, actMem int

	for i := 0; i < 14; i++ {
		if !sleepCtx(ctx, time.Second) {
			return res
		}
		st := mgr.Status().State
		if st == miner.StateError || st == miner.StateStopped {
			res.Note = "miner crashed during sampling"
			return res
		}
		if devs, err := gpu.QueryNVIDIA(ctx); err == nil && len(devs) > 0 {
			d := devs[0]
			if d.PowerDrawW > 0 {
				powerSamples = append(powerSamples, d.PowerDrawW)
			}
			if d.TemperatureC > maxTemp {
				maxTemp = d.TemperatureC
			}
			actCore = d.CoreClockMHz
			actMem = d.MemClockMHz
		}
		if stats, err := miner.FetchSRBStats(ctx, testCfg.APIPort); err == nil && stats != nil {
			if len(stats.Algorithms) > 0 {
				alg := stats.Algorithms[0]
				hr := alg.Hashrate.GPU["total"] / 1e12
				if hr == 0 {
					hr = alg.Hashrate.OneMin / 1e12
				}
				if hr > 0 {
					lastHashTH = hr
				}
				hw := 0
				for _, ce := range alg.GPUComputeErrors {
					hw += ce
				}
				totalHW = hw
			}
			if len(stats.GPUDevices) > 0 {
				g := stats.GPUDevices[0]
				if g.Temperature > maxTemp {
					maxTemp = g.Temperature
				}
				if len(powerSamples) == 0 && g.AsicPower > 0 {
					powerSamples = append(powerSamples, g.AsicPower)
				}
			}
		}
	}

	res.HashrateTH = math.Round(lastHashTH*100) / 100
	res.TempC = maxTemp
	res.ActualCoreMHz = actCore
	res.ActualMemMHz = actMem
	res.ComputeErrors = totalHW

	if len(powerSamples) > 0 {
		avg, p90, peak := summarizePower(powerSamples)
		res.AvgPowerW = math.Round(avg*10) / 10
		res.P90PowerW = math.Round(p90*10) / 10
		res.PeakPowerW = math.Round(peak*10) / 10
		if avg > 0 && res.HashrateTH > 0 {
			res.EfficiencyTHW = math.Round((res.HashrateTH/avg)*1000) / 1000
		}
	}

	if totalHW > 0 {
		res.Status = "unstable"
		res.Note = fmt.Sprintf("%d compute errors detected", totalHW)
		return res
	}
	if res.HashrateTH <= 0.5 {
		res.Status = "unstable"
		res.Note = "no hashrate reported (check pool or clock floor)"
		return res
	}

	if res.AvgPowerW > 0 && res.AvgPowerW <= targetPowerW && res.P90PowerW <= p90Limit {
		res.WithinBudget = true
		res.Status = "pass"
		res.Note = "within power budget"
	} else {
		res.WithinBudget = false
		res.Status = "over-power"
		res.Note = fmt.Sprintf("exceeded %.0f W target (avg %.1f W / p90 %.1f W)", targetPowerW, res.AvgPowerW, res.P90PowerW)
	}
	return res
}

func summarizePower(samples []float64) (avg, p90, peak float64) {
	if len(samples) == 0 {
		return 0, 0, 0
	}
	sorted := make([]float64, len(samples))
	copy(sorted, samples)
	sort.Float64s(sorted)

	sum := 0.0
	for _, v := range sorted {
		sum += v
	}
	avg = sum / float64(len(sorted))
	peak = sorted[len(sorted)-1]
	p90Idx := int(math.Ceil(0.90*float64(len(sorted)))) - 1
	if p90Idx < 0 {
		p90Idx = 0
	}
	if p90Idx >= len(sorted) {
		p90Idx = len(sorted) - 1
	}
	p90 = sorted[p90Idx]
	return avg, p90, peak
}

func snapClock15(mhz int) int {
	if mhz <= 0 {
		return 0
	}
	return int(math.Round(float64(mhz)/15.0)) * 15
}

func selectBest(results []StepResult) *StepResult {
	var best *StepResult
	for i := range results {
		r := results[i]
		if !r.WithinBudget || r.ComputeErrors > 0 || r.HashrateTH <= 0 {
			continue
		}
		if best == nil || r.HashrateTH > best.HashrateTH ||
			(math.Abs(r.HashrateTH-best.HashrateTH) < 0.25 && r.AvgPowerW < best.AvgPowerW) {
			cp := r
			best = &cp
		}
	}
	return best
}

func selectLowestPowerValid(results []StepResult) *StepResult {
	var best *StepResult
	for i := range results {
		r := results[i]
		if r.ComputeErrors > 0 || r.HashrateTH <= 0 || r.AvgPowerW <= 0 {
			continue
		}
		if best == nil || r.AvgPowerW < best.AvgPowerW {
			cp := r
			best = &cp
		}
	}
	return best
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
