package device

import (
	// "encoding/json"
	// "encoding/xml"
	// "fmt"
	"sync"
	"time"

	"github.com/docker/docker/libnetwork/drivers/host"
	"github.com/google/uuid"
)

type DeviceType string

const (
	DeviceTypeRouter   DeviceType = "router"
	DeviceTypeSwitch   DeviceType = "switch"
	DeviceTypeFirewall DeviceType = "firewall"
	DeviceTypeOLT      DeviceType = "olt"
	DeviceTypeONU      DeviceType = "onu"
)

type Device struct {
	mu sync.RWMutex

	// Identity
	ID              string     `json:"id" xml:"id"`
	Name            string     `json:"name" xml:"name"`
	Type            DeviceType `json:"type" xml:"type"`
	Vendor          string     `json:"vendor" xml:"vendor"`
	Model           string     `json:"model" xml:"model"`
	SerialNumber    string     `json:"serial_number" xml:"serial-number"`
	SoftwareVersion string     `json:"software_version" xml:"software-version"`
	HardwareVersion string     `json:"hardware_version" xml:"hardware-version"`

	// State
	AdminState AdminState `json:"admin_state" xml:"admin-state"`
	OperState  OperState  `json:"oper_state" xml:"oper-state"`

	// Network Config
	Hostname     string                `json:"hostname" xml:"hostname"`
	DomainName   string                `json:"domain_name" xml:"domain-name"`
	Interfaces   map[string]*Interface `json:"interfaces" xml:"interfaces>interface"`
	RoutingTable []*Route              `json:"routing_table" xml:"routing-table>route"`
	ACLs         map[string]*ACL       `json:"acls" xml:"acls>acl"`
	VLANs        map[int]*VLAN         `json:"vlans" xml:"vlans>vlan"`

	// Resources
	CPUUsage    float64 `json:"cpu_usage" xml:"cpu-usage"`
	MemoryUsage uint64  `json:"memory_usage" xml:"memory-usage"`
	MemoryTotal uint64  `json:"memory_total" xml:"memory-total"`
	Temperature float64 `json:"temperature" xml:"temperature"`
	Uptime      int     `json:"uptime" xml:"uptime"`

	// Alarms and Events
	Alarms []*Alarm `json:"alarms" xml:"alarms>alarm"`

	// Configuration datastores
	RunningConfig   *DataStore `json:"-" xml:"-"`
	CandidateConfig *DataStore `json:"-" xml:"-"`
	StartupConfig   *DataStore `json:"-" xml:"-"`

	// Timestamp
	CreatedAt   time.Time `json:"created_at" xml:"created-at"`
	LastUpdated time.Time `json:"last_updated" xml:"last-updated"`
	BootTime    time.Time `json:"boot_time" xml:"boot-time"`

	// Capabilities
	Capabilities *Capabilities `json:"capabilities" xml:"capabilities"`

	// YANG models
	YangModels []string `json:"yang_models" xml:"yang-models>model"`
}

func NewDevice(deviceType DeviceType, name string) *Device {
	id := uuid.New().String()
	now := time.Now()

	return &Device{
		ID:              id,
		Name:            name,
		Type:            deviceType,
		AdminState:      AdminStateEnable,
		OperState:       OperStateUp,
		Hostname:        name,
		Interfaces:      make(map[string]*Interface),
		RoutingTable:    make([]*Route, 0),
		ACLs:            make(map[string]*ACL),
		VLANs:           make(map[int]*VLAN),
		Alarms:          make([]*Alarm, 0),
		YangModels:      make([]string, 0),
		RunningConfig:   NewDataStore("running"),
		CandidateConfig: NewDataStore("candidate"),
		StartupConfig:   NewDataStore("startup"),
		CreatedAt:       now,
		LastUpdated:     now,
		BootTime:        now,
		Capabilities:    NewCapabilities(deviceType),
	}
}

func (d *Device) GetID() string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.ID
}

func (d *Device) GetName() string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.Name
}

func (d *Device) SetHostname(hostname string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Hostname = hostname
	d.LastUpdated = time.Now()
}

func (d *Device) UpdateTelemetry(cpu, memory, temp float64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.CPUUsage = cpu
	d.MemoryUsage = uint64(memory * float64(d.MemoryTotal) / 100)
	d.Temperature = temp
	d.Uptime = int64(time.Since(d.BootTime).Seconds())
	d.LastUpdated = time.Now()
}

func (d *Device) Reboot() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.OperState = OperStateDown
	d.BootTime = time.Now()
	d.Uptime = 0
	// Clear interface statistics
	for _, iface := range d.Interfaces {
		if iface.Stats != nil {
			iface.Stats = &InterfaceStatistics{LastClear: time.Now()}
		}
	}
	d.LastUpdated = time.Now()
}

func (d *Device) BringUp() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.OperState = OperStateUp
	d.LastUpdated = time.Now()
}

func (d *Device) ToJSON() ([]byte, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return json.MarshalIndent(d, "", "  ")
}

func (d *Device) ToXML() ([]byte, error) {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return xml.MarshalIndent(d, "", "  ")
}

func (d *Device) GetRunningConfig() string {
	d.mu.RLock()
	defer d.mu.RUnlock()

	configXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<data xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
  <system xmlns="urn:ietf:params:xml:ns:yang:ietf-system">
    <hostname>%s</hostname>
    <clock>
      <timezone-utc-offset>0</timezone-utc-offset>
    </clock>
  </system>
  <interfaces xmlns="urn:ietf:params:xml:ns:yang:ietf-interfaces">`, d.Hostname)

	for _, iface := range d.Interfaces {
		configXML += fmt.Sprintf(`
    <interface>
      <name>%s</name>
      <description>%s</description>
      <type xmlns:ianaift="urn:ietf:params:xml:ns:yang:iana-if-type">ianaift:%s</type>
      <enabled>%t</enabled>
    </interface>`, iface.Name, iface.Description, iface.Type, iface.Enabled)
	}

	configXML += `
  </interfaces>
</data>`

	return configXML
}

func (d *Device) LoadYangModel(modelName string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, m := range d.YangModels {
		if m == modelName {
			return
		}
	}
	d.YangModels = append(d.YangModels, modelName)
}
