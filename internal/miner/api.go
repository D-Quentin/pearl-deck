package miner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// SRBStats mirrors the JSON response returned by SRBMiner-MULTI --api-enable.
type SRBStats struct {
	RigName         string         `json:"rig_name"`
	MinerVersion    string         `json:"miner_version"`
	MiningTime      int64          `json:"mining_time"`
	TotalCPUWorkers int            `json:"total_cpu_workers"`
	TotalGPUWorkers int            `json:"total_gpu_workers"`
	TotalWorkers    int            `json:"total_workers"`
	GPUDevices      []SRBGPUDevice `json:"gpu_devices"`
	Algorithms      []SRBAlgorithm `json:"algorithms"`
}

type SRBGPUDevice struct {
	ID              int     `json:"id"`
	TopologyID      string  `json:"topology_id"`
	BusID           int     `json:"bus_id"`
	Device          string  `json:"device"`
	Vendor          string  `json:"vendor"`
	Model           string  `json:"model"`
	FanSpeedPercent int     `json:"fan_speed_percent"`
	CoreClock       int     `json:"core_clock"`
	MemoryClock     int     `json:"memory_clock"`
	Temperature     int     `json:"temperature"`
	AsicPower       float64 `json:"asic_power"`
	OffTemperature  int     `json:"off_temperature"`
}

type SRBAlgorithm struct {
	ID                 int                `json:"id"`
	Name               string             `json:"name"`
	Pool               SRBPool            `json:"pool"`
	Shares             SRBShares          `json:"shares"`
	Hashrate           SRBHashrate        `json:"hashrate"`
	GPUAcceptedShares  map[string]int     `json:"gpu_accepted_shares"`
	GPURejectedShares  map[string]int     `json:"gpu_rejected_shares"`
	GPUComputeErrors   map[string]int     `json:"gpu_compute_errors"`
	GPUEfficiency      map[string]float64 `json:"gpu_efficiency"`
}

type SRBPool struct {
	Pool            string  `json:"pool"`
	Wallet          string  `json:"wallet"`
	TimeConnected   string  `json:"time_connected"`
	Uptime          int64   `json:"uptime"`
	Difficulty      float64 `json:"difficulty"`
	LastJobReceived int64   `json:"last_job_received"`
	Latency         int     `json:"latency"`
}

type SRBShares struct {
	Total       int   `json:"total"`
	Accepted    int   `json:"accepted"`
	Rejected    int   `json:"rejected"`
	AvgFindTime int64 `json:"avg_find_time"`
}

type SRBHashrate struct {
	OneMin     float64            `json:"1min"`
	FifteenMin float64            `json:"15min"`
	OneHr      float64            `json:"1hr"`
	SixHr      float64            `json:"6hr"`
	GPU        map[string]float64 `json:"gpu"`
}

// FetchSRBStats retrieves live metrics from the local SRBMiner HTTP API.
func FetchSRBStats(ctx context.Context, port int) (*SRBStats, error) {
	if port <= 0 {
		port = 21550
	}
	client := &http.Client{Timeout: 2 * time.Second}
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("miner API returned status %d", resp.StatusCode)
	}
	var stats SRBStats
	if err := json.NewDecoder(resp.Body).Decode(&stats); err != nil {
		return nil, err
	}
	return &stats, nil
}
