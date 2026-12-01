package gpu

import (
	"bytes"
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// DeviceInfo represents real-time telemetry for an NVIDIA GPU from nvidia-smi.
type DeviceInfo struct {
	Index           int     `json:"index"`
	Name            string  `json:"name"`
	DriverVersion   string  `json:"driverVersion"`
	TemperatureC    int     `json:"temperatureC"`
	FanPercent      int     `json:"fanPercent"`
	PowerDrawW      float64 `json:"powerDrawW"`
	PowerLimitW     float64 `json:"powerLimitW"`
	CoreClockMHz    int     `json:"coreClockMHz"`
	MemClockMHz     int     `json:"memClockMHz"`
	UtilizationPct  int     `json:"utilizationPct"`
	MemUsedMiB      int     `json:"memUsedMiB"`
	MemTotalMiB     int     `json:"memTotalMiB"`
	PCIBusID        string  `json:"pciBusId"`
}

// QueryNVIDIA polls nvidia-smi for live GPU metrics without spawning a console window.
func QueryNVIDIA(ctx context.Context) ([]DeviceInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	query := "index,name,driver_version,temperature.gpu,fan.speed,power.draw,power.limit,clocks.current.graphics,clocks.current.memory,utilization.gpu,memory.used,memory.total,pci.bus_id"
	cmd := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu="+query, "--format=csv,noheader,nounits")
	hideWindow(cmd)

	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}

	var devices []DeviceInfo
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 13 {
			continue
		}
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		dev := DeviceInfo{
			Index:          parseInt(parts[0]),
			Name:           parts[1],
			DriverVersion:  parts[2],
			TemperatureC:   parseInt(parts[3]),
			FanPercent:     parseInt(parts[4]),
			PowerDrawW:     parseFloat(parts[5]),
			PowerLimitW:    parseFloat(parts[6]),
			CoreClockMHz:   parseInt(parts[7]),
			MemClockMHz:    parseInt(parts[8]),
			UtilizationPct: parseInt(parts[9]),
			MemUsedMiB:     parseInt(parts[10]),
			MemTotalMiB:    parseInt(parts[11]),
			PCIBusID:       parts[12],
		}
		devices = append(devices, dev)
	}
	return devices, nil
}

func parseInt(s string) int {
	v, err := strconv.Atoi(s)
	if err != nil {
		f, ferr := strconv.ParseFloat(s, 64)
		if ferr != nil {
			return 0
		}
		return int(f)
	}
	return v
}

func parseFloat(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	return v
}

// ResetClocks clears any locked graphics and memory clocks via nvidia-smi (requires Admin).
func ResetClocks(ctx context.Context) {
	c1, cancel1 := context.WithTimeout(ctx, 3*time.Second)
	defer cancel1()
	cmd1 := exec.CommandContext(c1, "nvidia-smi", "-rgc")
	hideWindow(cmd1)
	_ = cmd1.Run()

	c2, cancel2 := context.WithTimeout(ctx, 3*time.Second)
	defer cancel2()
	cmd2 := exec.CommandContext(c2, "nvidia-smi", "-rmc")
	hideWindow(cmd2)
	_ = cmd2.Run()
}

