package miner

import (
	"encoding/json"
	"testing"
)

func TestParseSRBStatsJSON(t *testing.T) {
	sample := `{
		"rig_name": "SRBMiner-Multi-Rig",
		"miner_version": "3.9.2",
		"mining_time": 120,
		"total_gpu_workers": 1,
		"gpu_devices": [
			{
				"id": 0,
				"device": "gpu0",
				"vendor": "nvidia",
				"model": "nvidia_geforce_rtx_2080",
				"fan_speed_percent": 48,
				"core_clock": 1905,
				"memory_clock": 810,
				"temperature": 58,
				"asic_power": 182.5,
				"off_temperature": 80
			}
		],
		"algorithms": [
			{
				"id": 0,
				"name": "pearlhash",
				"pool": {
					"pool": "fr.pearl.herominers.com:1200",
					"difficulty": 0.987,
					"latency": 18
				},
				"shares": {
					"total": 12,
					"accepted": 12,
					"rejected": 0
				},
				"hashrate": {
					"1min": 79156321269127.67,
					"15min": 78900000000000.0,
					"gpu": {
						"gpu0": 79156321269127.67,
						"total": 79156321269127.67
					}
				},
				"gpu_compute_errors": {
					"gpu0": 0
				}
			}
		]
	}`

	var stats SRBStats
	if err := json.Unmarshal([]byte(sample), &stats); err != nil {
		t.Fatalf("failed to parse SRBStats: %v", err)
	}
	if stats.MinerVersion != "3.9.2" {
		t.Errorf("expected version 3.9.2, got %q", stats.MinerVersion)
	}
	if len(stats.GPUDevices) != 1 || stats.GPUDevices[0].Temperature != 58 {
		t.Errorf("unexpected GPU device parsed: %+v", stats.GPUDevices)
	}
	if len(stats.Algorithms) != 1 || stats.Algorithms[0].Shares.Accepted != 12 {
		t.Errorf("unexpected algorithm parsed: %+v", stats.Algorithms)
	}
	th := stats.Algorithms[0].Hashrate.GPU["total"] / 1e12
	if th < 79.0 || th > 79.2 {
		t.Errorf("expected ~79.15 TH/s, got %.2f", th)
	}
}

func TestClassifyLogLine(t *testing.T) {
	if got := classifyLogLine("Share accepted (12ms)"); got != "success" {
		t.Errorf("expected success, got %s", got)
	}
	if got := classifyLogLine("Connection error: timeout"); got != "error" {
		t.Errorf("expected error, got %s", got)
	}
	if got := classifyLogLine("GPU0 RTX 2080: 79.12 TH/s"); got != "stat" {
		t.Errorf("expected stat, got %s", got)
	}
}
