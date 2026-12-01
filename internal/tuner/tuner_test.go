package tuner

import "testing"

func TestSnapClock15(t *testing.T) {
	if got := snapClock15(1120); got != 1125 {
		t.Errorf("snapClock15(1120) = %d, want 1125", got)
	}
	if got := snapClock15(1200); got != 1200 {
		t.Errorf("snapClock15(1200) = %d, want 1200", got)
	}
}

func TestSummarizePower(t *testing.T) {
	samples := []float64{60, 62, 64, 65, 66, 66, 67, 67, 68, 72}
	avg, p90, peak := summarizePower(samples)
	if avg < 65.6 || avg > 65.8 {
		t.Errorf("unexpected avg: %.2f", avg)
	}
	if p90 != 68 {
		t.Errorf("expected p90=68, got %.1f", p90)
	}
	if peak != 72 {
		t.Errorf("expected peak=72, got %.1f", peak)
	}
}

func TestSelectBestPrefersHighestHashrateWithinBudget(t *testing.T) {
	results := []StepResult{
		{Step: 1, HashrateTH: 42.0, AvgPowerW: 65.0, P90PowerW: 67.0, WithinBudget: true},
		{Step: 2, HashrateTH: 61.0, AvgPowerW: 79.0, P90PowerW: 81.0, WithinBudget: false},
		{Step: 3, HashrateTH: 49.5, AvgPowerW: 67.2, P90PowerW: 69.1, WithinBudget: true},
		{Step: 4, HashrateTH: 52.0, AvgPowerW: 66.0, P90PowerW: 68.0, WithinBudget: true, ComputeErrors: 1},
	}
	best := selectBest(results)
	if best == nil || best.Step != 3 {
		t.Fatalf("expected step 3 to win, got %+v", best)
	}
}
