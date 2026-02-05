package device

import (
	"time"
)

type VLAN struct {
	ID         int      `json:"id" xml:"id"`
	Name       string   `json:"name" xml:"name"`
	Status     string   `json:"status" xml:"status"`
	Interfaces []string `json:"interfaces" xml:"interfaces>interface"`
}

func (d *Device) GetVLAN(id int) *VLAN {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.VLANs[id]
}

func (d *Device) AddVLAN(vlan *VLAN) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.VLANs[vlan.ID] = vlan
	d.LastUpdated = time.Now()
}