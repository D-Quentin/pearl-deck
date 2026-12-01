package pool

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// WorkerStat represents a single worker reported by the pool.
type WorkerStat struct {
	Name       string  `json:"name"`
	Hashrate   float64 `json:"hashrate"`   // H/s
	Hashrate1h float64 `json:"hashrate1h"` // H/s
	LastShare  int64   `json:"lastShare"`
	Online     bool    `json:"online"`
}

// Snapshot holds aggregated live network, pool, and wallet-address mining metrics.
type Snapshot struct {
	Provider           string       `json:"provider"`
	FetchedAt          int64        `json:"fetchedAt"`
	PriceUSD           float64      `json:"priceUsd"`
	NetworkHeight      int64        `json:"networkHeight"`
	NetworkHashrate    float64      `json:"networkHashrate"` // H/s
	BlockRewardPRL     float64      `json:"blockRewardPrl"`
	BlockTimeSec       float64      `json:"blockTimeSec"`
	PoolHashrate       float64      `json:"poolHashrate"` // H/s
	PoolMiners         int          `json:"poolMiners"`
	PoolWorkers        int          `json:"poolWorkers"`
	PoolFeePercent     float64      `json:"poolFeePercent"`
	MinPayoutPRL       float64      `json:"minPayoutPrl"`
	EstPRLPerTHDay     float64      `json:"estPrlPerThDay"`
	PendingBalancePRL  float64      `json:"pendingBalancePrl"`
	PaidTotalPRL       float64      `json:"paidTotalPrl"`
	AddressHashrate    float64      `json:"addressHashrate"` // H/s
	AddressFound       bool         `json:"addressFound"`
	Workers            []WorkerStat `json:"workers"`
	DashboardURL       string       `json:"dashboardUrl"`
	Error              string       `json:"error"`
}

var httpClient = &http.Client{Timeout: 8 * time.Second}

// Fetch retrieves live network, pool, and address stats for the selected provider.
func Fetch(ctx context.Context, provider, walletAddr string) Snapshot {
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider == "" {
		provider = "herominers"
	}

	snap := Snapshot{
		Provider:     provider,
		FetchedAt:    time.Now().Unix(),
		MinPayoutPRL: 1.0,
		BlockTimeSec: 194,
	}

	// Always try Kryptex public pool endpoint as a secondary source for network block reward & est PRL/TH/day
	// because HeroMiners sometimes omits network.reward.
	kryptexPool, kErr := fetchKryptexPool(ctx)
	if kErr == nil {
		snap.NetworkHashrate = kryptexPool.NetHashrate
		snap.BlockRewardPRL = kryptexPool.BlockReward
		if kryptexPool.BlockTime > 0 {
			snap.BlockTimeSec = kryptexPool.BlockTime
		}
		if kryptexPool.Height > 0 {
			snap.NetworkHeight = kryptexPool.Height
		}
		if kryptexPool.EstProfitDay > 0 {
			// Kryptex estimated_profit_day is PRL per H/s per day -> multiply by 1e12 for PRL per TH/s/day.
			snap.EstPRLPerTHDay = kryptexPool.EstProfitDay * 1e12
		}
	}

	switch provider {
	case "kryptex":
		if kErr != nil {
			snap.Error = "Kryptex pool API: " + kErr.Error()
		} else {
			snap.PoolHashrate = kryptexPool.Hashrate
			snap.PoolMiners = kryptexPool.Miners
			snap.PoolWorkers = kryptexPool.Workers
			snap.PoolFeePercent = kryptexPool.Fee * 100
			if kryptexPool.MinPay > 0 {
				snap.MinPayoutPRL = kryptexPool.MinPay
			}
		}
		if walletAddr != "" {
			snap.DashboardURL = "https://pool.kryptex.com/prl/miner/stats/" + url.PathEscape(walletAddr)
		} else {
			snap.DashboardURL = "https://pool.kryptex.com/prl"
		}
		// Grab live PRL/USD price from HeroMiners chart if available.
		if hm, err := fetchHeroMinersPool(ctx); err == nil && hm.PriceUSD > 0 {
			snap.PriceUSD = hm.PriceUSD
		}
		return snap

	default: // "herominers" or "custom"
		hm, err := fetchHeroMinersPool(ctx)
		if err != nil {
			snap.Error = "HeroMiners pool API: " + err.Error()
		} else {
			snap.PriceUSD = hm.PriceUSD
			if hm.Height > 0 {
				snap.NetworkHeight = hm.Height
			}
			snap.PoolHashrate = hm.PoolHashrate
			snap.PoolMiners = hm.PoolMiners
			snap.PoolWorkers = hm.PoolWorkers
			snap.PoolFeePercent = hm.Fee
			if hm.MinPayoutPRL > 0 {
				snap.MinPayoutPRL = hm.MinPayoutPRL
			}
			// Adjust est PRL/TH/day for HeroMiners 1% fee vs Kryptex 3% fee if available.
			if snap.EstPRLPerTHDay > 0 && hm.Fee > 0 && hm.Fee < 100 {
				// Kryptex estimate already deducts its 3% fee; normalize back and apply HeroMiners fee.
				gross := snap.EstPRLPerTHDay / 0.97
				snap.EstPRLPerTHDay = gross * (1.0 - hm.Fee/100.0)
			}
		}

		if walletAddr != "" {
			snap.DashboardURL = "https://pearl.herominers.com/?address=" + url.QueryEscape(walletAddr)
			if addrStats, err := fetchHeroMinersAddress(ctx, walletAddr, hm.CoinUnits); err == nil {
				snap.AddressFound = addrStats.Found
				snap.PendingBalancePRL = addrStats.BalancePRL
				snap.PaidTotalPRL = addrStats.PaidPRL
				snap.AddressHashrate = addrStats.Hashrate
				snap.Workers = addrStats.Workers
			}
		} else {
			snap.DashboardURL = "https://pearl.herominers.com/"
		}
		return snap
	}
}

type kryptexPoolResp struct {
	Miners       int     `json:"miners"`
	Workers      int     `json:"workers"`
	Hashrate     float64 `json:"hashrate"`
	NetHashrate  float64 `json:"net_hashrate"`
	Fee          float64 `json:"fee"`
	MinPay       float64 `json:"minpay"`
	Height       int64   `json:"height"`
	BlockTime    float64 `json:"block_time"`
	BlockReward  float64 `json:"block_reward"`
	EstProfitDay float64 `json:"estimated_profit_day"`
}

func fetchKryptexPool(ctx context.Context) (kryptexPoolResp, error) {
	var out kryptexPoolResp
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://pool.kryptex.com/prl/api/v1/pool/stats", nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("User-Agent", "PearlDeck/1.0")
	resp, err := httpClient.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	err = json.NewDecoder(resp.Body).Decode(&out)
	return out, err
}

type heroPoolParsed struct {
	CoinUnits    float64
	MinPayoutPRL float64
	Fee          float64
	Height       int64
	PoolHashrate float64
	PoolMiners   int
	PoolWorkers  int
	PriceUSD     float64
}

func fetchHeroMinersPool(ctx context.Context) (heroPoolParsed, error) {
	out := heroPoolParsed{CoinUnits: 1e8, MinPayoutPRL: 1.0, Fee: 1.0}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://pearl.herominers.com/api/stats", nil)
	if err != nil {
		return out, err
	}
	req.Header.Set("User-Agent", "PearlDeck/1.0")
	resp, err := httpClient.Do(req)
	if err != nil {
		return out, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var raw struct {
		Config struct {
			CoinUnits           float64     `json:"coinUnits"`
			MinPaymentThreshold interface{} `json:"minPaymentThreshold"`
			Fee                 float64     `json:"fee"`
		} `json:"config"`
		Network struct {
			Height int64 `json:"height"`
		} `json:"network"`
		Pool struct {
			Hashrate float64 `json:"hashrate"`
			Miners   int     `json:"miners"`
			Workers  int     `json:"workers"`
		} `json:"pool"`
		Charts struct {
			Price [][]float64 `json:"price"`
		} `json:"charts"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return out, err
	}
	if raw.Config.CoinUnits > 0 {
		out.CoinUnits = raw.Config.CoinUnits
	}
	if minRaw := toFloat(raw.Config.MinPaymentThreshold); minRaw > 0 {
		out.MinPayoutPRL = minRaw / out.CoinUnits
	}
	if raw.Config.Fee > 0 {
		out.Fee = raw.Config.Fee
	}
	out.Height = raw.Network.Height
	out.PoolHashrate = raw.Pool.Hashrate
	out.PoolMiners = raw.Pool.Miners
	out.PoolWorkers = raw.Pool.Workers
	if n := len(raw.Charts.Price); n > 0 && len(raw.Charts.Price[n-1]) >= 2 {
		out.PriceUSD = raw.Charts.Price[n-1][1]
	}
	return out, nil
}

type heroAddrParsed struct {
	Found      bool
	BalancePRL float64
	PaidPRL    float64
	Hashrate   float64
	Workers    []WorkerStat
}

func fetchHeroMinersAddress(ctx context.Context, addr string, coinUnits float64) (heroAddrParsed, error) {
	if coinUnits <= 0 {
		coinUnits = 1e8
	}
	endpoint := "https://pearl.herominers.com/api/stats_address?address=" + url.QueryEscape(addr)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return heroAddrParsed{}, err
	}
	req.Header.Set("User-Agent", "PearlDeck/1.0")
	resp, err := httpClient.Do(req)
	if err != nil {
		return heroAddrParsed{}, err
	}
	defer resp.Body.Close()

	var raw map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return heroAddrParsed{}, err
	}
	if _, hasErr := raw["error"]; hasErr {
		return heroAddrParsed{Found: false}, nil
	}

	res := heroAddrParsed{Found: true}
	if statsBytes, ok := raw["stats"]; ok {
		var stats map[string]interface{}
		if err := json.Unmarshal(statsBytes, &stats); err == nil {
			res.BalancePRL = toFloat(stats["balance"]) / coinUnits
			res.PaidPRL = toFloat(stats["paid"]) / coinUnits
			res.Hashrate = toFloat(stats["hashrate"])
		}
	}

	if workersBytes, ok := raw["workers"]; ok {
		var workerList []map[string]interface{}
		if err := json.Unmarshal(workersBytes, &workerList); err == nil {
			for _, w := range workerList {
				hr := toFloat(w["hashrate"])
				ws := WorkerStat{
					Name:       toString(w["name"]),
					Hashrate:   hr,
					Hashrate1h: toFloat(w["hashrate_1h"]),
					LastShare:  int64(toFloat(w["lastShare"])),
					Online:     hr > 0,
				}
				if ws.Name == "" {
					ws.Name = "default"
				}
				res.Workers = append(res.Workers, ws)
			}
		}
	}
	return res, nil
}

func toFloat(v interface{}) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int64:
		return float64(t)
	case int:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f
	default:
		return 0
	}
}

func toString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
