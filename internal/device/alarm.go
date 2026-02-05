package device

import (
	"time"
)

type Alarm struct {
	ID          string     `json:"id" xml:"id"`
	Severity    string     `json:"severity" xml:"severity"` // critical, major, minor, warning, info
	Type        string     `json:"type" xml:"type"`
	Source      string     `json:"source" xml:"source"`
	Description string     `json:"description" xml:"description"`
	RaisedAt    time.Time  `json:"raised_at" xml:"raised-at"`
	ClearedAt   *time.Time `json:"cleared_at,omitempty" xml:"cleared-at,omitempty"`
	Active      bool       `json:"active" xml:"active"`
}

func (d *Device) GetActiveAlarms() []*Alarm {
	d.mu.RLock()
	defer d.mu.RUnlock()
	alarms := make([]*Alarm, 0)
	for _, alarm := range d.Alarms {
		if alarm.Active {
			alarms = append(alarms, alarm)
		}
	}
	return alarms
}

func (d *Device) AddAlarm(alarm *Alarm) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Alarms = append(d.Alarms, alarm)
	d.LastUpdated = time.Now()
}

func (d *Device) ClearAlarm(alarmID string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	for _, alarm := range d.Alarms {
		if alarm.ID == alarmID && alarm.Active {
			alarm.Active = false
			alarm.ClearedAt = &now
			break
		}
	}
	d.LastUpdated = time.Now()
}
