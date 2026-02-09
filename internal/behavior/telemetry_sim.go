package behavior

import (
	"context"
	"math/rand"
	"time"

	"github.com/device-sim/internal/device"
	"github.com/sirupsen/logrus"
)

type TelemetrySim struct {
	device         *device.Device
	updateInterval time.Duration
	cpuMin         float64
	cpuMax         float64
	memoryMin      float64
	memoryMax      float64
	tempMin        float64
	tempMax        float64
	logger         *logrus.Logger
	running        bool
}

func NewTelemetrySim(dev *device.Device) *TelemetrySim {
	return &TelemetrySim{
		device:         dev,
		updateInterval: 5 * time.Second,
		cpuMin:         10.0,
		cpuMax:         50.0,
		memoryMin:      40.0,
		memoryMax:      70.0,
		tempMin:        25.0,
		tempMax:        45.0,
		logger:         logrus.New(),
	}
}

func (ts *TelemetrySim) Configure(interval time.Duration, cpuMin, cpuMax, memMin, memMax, tempMin, tempMax float64) {
	ts.updateInterval = interval
	ts.cpuMin = cpuMin
	ts.cpuMax = cpuMax
	ts.memoryMin = memMin
	ts.memoryMax = memMax
	ts.tempMin = tempMin
	ts.tempMax = tempMax
}

func (ts *TelemetrySim) Start(ctx context.Context) {
	ts.running = true
	go ts.run(ctx)
}

func (ts *TelemetrySim) Stop() {
	ts.running = false
}

func (ts *TelemetrySim) run(ctx context.Context) {
	ticker := time.NewTicker(ts.updateInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !ts.running {
				return
			}
			ts.updateTelemetry()
		}
	}
}

func (ts *TelemetrySim) updateTelemetry() {
	// Generate realistic telemetry values with some randomness
	cpu := ts.cpuMin + rand.Float64()*(ts.cpuMax-ts.cpuMin)
	memory := ts.memoryMin + rand.Float64()*(ts.memoryMax-ts.memoryMin)
	temp := ts.tempMin + rand.Float64()*(ts.tempMax-ts.tempMin)

	// Add some jitter to simulate real-world fluctuations
	cpu += (rand.Float64() - 0.5) * 5
	memory += (rand.Float64() - 0.5) * 3
	temp += (rand.Float64() - 0.5) * 2

	// Clamp values
	cpu = clamp(cpu, 0, 100)
	memory = clamp(memory, 0, 100)
	temp = clamp(temp, 0, 100)

	ts.device.UpdateTelemetry(cpu, memory, temp)

	// Update interface statistics
	ts.updateInterfaceStats()
}

func (ts *TelemetrySim) updateInterfaceStats() {
	interfaces := ts.device.GetAllInterfaces()

	for name, iface := range interfaces {
		if iface.OperState != "up" {
			continue
		}

		// Simulate traffic based on interface speed
		speedFactor := float64(iface.Speed) / 1000000000.0 // Normalize to Gbps
		if speedFactor < 1 {
			speedFactor = 1
		}

		// Generate random traffic
		rxBytes := uint64(rand.Int63n(int64(speedFactor * 1000000)))
		txBytes := uint64(rand.Int63n(int64(speedFactor * 1000000)))
		rxPkts := rxBytes / 1500 // Approximate packet count
		txPkts := txBytes / 1500

		ts.device.UpdateInterfaceStats(name, rxBytes, txBytes, rxPkts, txPkts)

		// Occasional errors (0.01% chance)
		if rand.Float64() < 0.0001 && iface.Stats != nil {
			iface.Stats.InErrors++
		}
		if rand.Float64() < 0.0001 && iface.Stats != nil {
			iface.Stats.OutErrors++
		}
	}
}

func clamp(value, min, max float64) float64 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}
