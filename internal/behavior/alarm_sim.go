package behavior

import (
	"context"
	"math/rand"
	"time"

	"github.com/device-sim/internal/device"
	"github.com/sirupsen/logrus"
)

type AlarmSim struct {
	device    *device.Device
	logger    *logrus.Logger
	running   bool
	alarmRate float64 // Probability of alarm per check
}

func NewAlarmSimulator(dev *device.Device) *AlarmSim {
	return &AlarmSim{
		device:    dev,
		logger:    logrus.New(),
		alarmRate: 0.001, // 0.1% chance per check
	}
}

func (as *AlarmSim) SetAlarmRate(rate float64) {
	as.alarmRate = rate
}

func (as *AlarmSim) Start(ctx context.Context) {
	as.running = true
	go as.run(ctx)
}

// Stop stops alarm simulation
func (as *AlarmSim) Stop() {
	as.running = false
}

func (as *AlarmSim) run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !as.running {
				return
			}
			as.checkAndGenerateAlarms()
		}
	}
}

func (as *AlarmSim) checkAndGenerateAlarms() {
	// Check telemetry thresholds
	if as.device.CPUUsage > 90 {
		as.raiseAlarm("critical", "resource", "High CPU utilization")
	} else if as.device.CPUUsage > 80 {
		as.raiseAlarm("major", "resource", "Elevated CPU utilization")
	}

	if as.device.Temperature > 70 {
		as.raiseAlarm("critical", "environmental", "High temperature")
	} else if as.device.Temperature > 60 {
		as.raiseAlarm("warning", "environmental", "Elevated temperature")
	}

	memUsage := float64(as.device.MemoryUsage) / float64(as.device.MemoryTotal) * 100
	if memUsage > 95 {
		as.raiseAlarm("critical", "resource", "Memory nearly exhausted")
	} else if memUsage > 85 {
		as.raiseAlarm("major", "resource", "High memory utilization")
	}

	// Random interface down alarm
	if rand.Float64() < as.alarmRate {
		interfaces := as.device.GetAllInterfaces()
		for name := range interfaces {
			if rand.Float64() < 0.1 {
				as.raiseAlarm("major", "link", "Interface "+name+" flapping")
				break
			}
		}
	}

	// Auto-clear old alarms
	as.autoClearAlarms()
}

func (as *AlarmSim) raiseAlarm(severity, alarmType, description string) {
	// Check if similar alarm already exists
	for _, alarm := range as.device.GetActiveAlarms() {
		if alarm.Type == alarmType && alarm.Description == description {
			return // Alarm already exists
		}
	}

	alarm := &device.Alarm{
		ID:          time.Now().Format("20060102150405") + "-" + alarmType,
		Severity:    severity,
		Type:        alarmType,
		Source:      as.device.Hostname,
		Description: description,
		RaisedAt:    time.Now(),
		Active:      true,
	}

	as.device.AddAlarm(alarm)
	as.logger.Warnf("Alarm raised on %s: [%s] %s - %s",
		as.device.Hostname, severity, alarmType, description)
}

func (as *AlarmSim) autoClearAlarms() {
	// Auto-clear alarms older than 5 minutes if condition cleared
	for _, alarm := range as.device.GetActiveAlarms() {
		if time.Since(alarm.RaisedAt) > 5*time.Minute {
			shouldClear := false

			switch alarm.Type {
			case "resource":
				if as.device.CPUUsage < 70 {
					shouldClear = true
				}
			case "environmental":
				if as.device.Temperature < 50 {
					shouldClear = true
				}
			case "link":
				shouldClear = rand.Float64() < 0.5 // 50% chance to clear
			}

			if shouldClear {
				as.device.ClearAlarm(alarm.ID)
				as.logger.Infof("Alarm auto-cleared on %s: %s", as.device.Hostname, alarm.ID)
			}
		}
	}
}
