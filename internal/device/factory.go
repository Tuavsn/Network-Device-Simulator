package device

import (
	"fmt"
	"math/rand"
	"time"
)

type DeviceFactory struct {
	vendors map[DeviceType][]VendorModel
}

type VendorModel struct {
	Vendor          string
	Model           string
	SoftwareVersion string
	HardwareVersion string
}

func NewDeviceFactory() *DeviceFactory {
	factory := &DeviceFactory{
		vendors: make(map[DeviceType][]VendorModel),
	}

	factory.vendors[DeviceTypeRouter] = []VendorModel{
		{Vendor: "Cisco", Model: "ISR 4451-X", SoftwareVersion: "17.3.4", HardwareVersion: "V01"},
		{Vendor: "Juniper", Model: "MX204", SoftwareVersion: "21.4R3", HardwareVersion: "REV 01"},
		{Vendor: "Nokia", Model: "7750 SR-1", SoftwareVersion: "22.10.R2", HardwareVersion: "A"},
		{Vendor: "Huawei", Model: "NE40E-X3", SoftwareVersion: "V800R021", HardwareVersion: "V1"},
	}

	factory.vendors[DeviceTypeSwitch] = []VendorModel{
		{Vendor: "Cisco", Model: "Nexus 9336C-FX2", SoftwareVersion: "10.2(3)", HardwareVersion: "V02"},
		{Vendor: "Arista", Model: "7280R3", SoftwareVersion: "4.28.3M", HardwareVersion: "11.01"},
		{Vendor: "Juniper", Model: "QFX5120-48Y", SoftwareVersion: "21.4R3", HardwareVersion: "REV 02"},
	}

	factory.vendors[DeviceTypeFirewall] = []VendorModel{
		{Vendor: "Palo Alto", Model: "PA-3260", SoftwareVersion: "10.2.4", HardwareVersion: "A"},
		{Vendor: "Fortinet", Model: "FortiGate 400F", SoftwareVersion: "7.2.3", HardwareVersion: "R1"},
		{Vendor: "Cisco", Model: "ASA 5555-X", SoftwareVersion: "9.18.2", HardwareVersion: "V03"},
	}

	factory.vendors[DeviceTypeOLT] = []VendorModel{
		{Vendor: "Huawei", Model: "MA5800-X17", SoftwareVersion: "V800R021", HardwareVersion: "V1"},
		{Vendor: "Nokia", Model: "ISAM FX-16", SoftwareVersion: "R6.2", HardwareVersion: "REV A"},
		{Vendor: "ZTE", Model: "ZXA10 C600", SoftwareVersion: "V6.0", HardwareVersion: "A"},
	}

	factory.vendors[DeviceTypeONU] = []VendorModel{
		{Vendor: "Huawei", Model: "HG8245H5", SoftwareVersion: "V3R019", HardwareVersion: "V1"},
		{Vendor: "Nokia", Model: "G-010G-P", SoftwareVersion: "3FE49717AOCK89", HardwareVersion: "3FE49717AOCK"},
		{Vendor: "ZTE", Model: "F670L", SoftwareVersion: "V9.0", HardwareVersion: "A"},
	}

	return factory
}

func (f *DeviceFactory) CreateDevice(deviceType DeviceType, name string, vendorIndex int) (*Device, error) {
	vendorModels, exists := f.vendors[deviceType]
	if !exists || len(vendorModels) == 0 {
		return nil, fmt.Errorf("no vendor models available for device type: %s", deviceType)
	}

	var vendorModel VendorModel
	if vendorIndex >= 0 && vendorIndex < len(vendorModels) {
		vendorModel = vendorModels[vendorIndex]
	} else {
		vendorModel = vendorModels[rand.Intn(len(vendorModels))]
	}

	dev := NewDevice(deviceType, name)
	dev.Vendor = vendorModel.Vendor
	dev.Model = vendorModel.Model
	dev.SoftwareVersion = vendorModel.SoftwareVersion
	dev.HardwareVersion = vendorModel.HardwareVersion
	dev.SerialNumber = generateSerialNumber(vendorModel.Vendor)

	switch deviceType {
	case DeviceTypeRouter:
		f.configureRouter(dev)
	case DeviceTypeSwitch:
		f.configureSwitch(dev)
	case DeviceTypeFirewall:
		f.configureFirewall(dev)
	case DeviceTypeOLT:
		f.configureOLT(dev)
	case DeviceTypeONU:
		f.configureONU(dev)
	}

	f.loadDefaultYangModels(dev)

	return dev, nil
}

func (f *DeviceFactory) configureRouter(dev *Device) {
	dev.MemoryTotal = 16 * 1024 * 1024 * 1024 // 16 GB

	// Add management interface
	dev.AddInterface(&Interface{
		Name:        "GigabitEthernet0/0/0",
		Description: "Management Interface",
		Type:        "ethernetCsmacd",
		Enabled:     true,
		AdminState:  "up",
		OperState:   "up",
		MacAddress:  generateMacAddress(),
		MTU:         1500,
		Speed:       1000000000,
		Duplex:      "full",
		IPv4Address: "192.168.1.1",
		IPv4Mask:    "255.255.255.0",
		Stats:       &InterfaceStats{LastClear: time.Now()},
	})

	// Add WAN interfaces
	for i := 1; i <= 4; i++ {
		dev.AddInterface(&Interface{
			Name:        fmt.Sprintf("GigabitEthernet0/0/%d", i),
			Description: fmt.Sprintf("WAN Interface %d", i),
			Type:        "ethernetCsmacd",
			Enabled:     true,
			AdminState:  "up",
			OperState:   "up",
			MacAddress:  generateMacAddress(),
			MTU:         9000,
			Speed:       10000000000,
			Duplex:      "full",
			Stats:       &InterfaceStats{LastClear: time.Now()},
		})
	}

	// Add loopback interface
	dev.AddInterface(&Interface{
		Name:        "Loopback0",
		Description: "Router ID",
		Type:        "softwareLoopback",
		Enabled:     true,
		AdminState:  "up",
		OperState:   "up",
		IPv4Address: "10.0.0.1",
		IPv4Mask:    "255.255.255.255",
		Stats:       &InterfaceStats{LastClear: time.Now()},
	})

	// Add default routes
	dev.AddRoute(&Route{
		Prefix:     "0.0.0.0/0",
		NextHop:    "192.168.1.254",
		Interface:  "GigabitEthernet0/0/0",
		Metric:     1,
		Protocol:   "static",
		Preference: 1,
		Active:     true,
	})
}

func (f *DeviceFactory) configureSwitch(dev *Device) {
	dev.MemoryTotal = 8 * 1024 * 1024 * 1024 // 8 GB

	// Add management interface
	dev.AddInterface(&Interface{
		Name:        "Vlan1",
		Description: "Management VLAN",
		Type:        "l3ipvlan",
		Enabled:     true,
		AdminState:  "up",
		OperState:   "up",
		IPv4Address: "192.168.1.2",
		IPv4Mask:    "255.255.255.0",
		Stats:       &InterfaceStats{LastClear: time.Now()},
	})

	// Add 48 access ports
	for i := 1; i <= 48; i++ {
		dev.AddInterface(&Interface{
			Name:        fmt.Sprintf("Ethernet1/%d", i),
			Description: fmt.Sprintf("Access Port %d", i),
			Type:        "ethernetCsmacd",
			Enabled:     true,
			AdminState:  "up",
			OperState:   "up",
			MacAddress:  generateMacAddress(),
			MTU:         1500,
			Speed:       1000000000,
			Duplex:      "full",
			VLANMode:    "access",
			AccessVLAN:  1,
			Stats:       &InterfaceStats{LastClear: time.Now()},
		})
	}

	// Add 4 uplink ports
	for i := 49; i <= 52; i++ {
		dev.AddInterface(&Interface{
			Name:        fmt.Sprintf("Ethernet1/%d", i),
			Description: fmt.Sprintf("Uplink Port %d", i-48),
			Type:        "ethernetCsmacd",
			Enabled:     true,
			AdminState:  "up",
			OperState:   "up",
			MacAddress:  generateMacAddress(),
			MTU:         9216,
			Speed:       100000000000,
			Duplex:      "full",
			VLANMode:    "trunk",
			TrunkVLANs:  []int{1, 10, 20, 30, 100},
			Stats:       &InterfaceStats{LastClear: time.Now()},
		})
	}

	// Add default VLANs
	dev.AddVLAN(&VLAN{ID: 1, Name: "default", Status: "active"})
	dev.AddVLAN(&VLAN{ID: 10, Name: "Management", Status: "active"})
	dev.AddVLAN(&VLAN{ID: 20, Name: "Users", Status: "active"})
	dev.AddVLAN(&VLAN{ID: 30, Name: "Servers", Status: "active"})
	dev.AddVLAN(&VLAN{ID: 100, Name: "Native", Status: "active"})
}

func (f *DeviceFactory) configureFirewall(dev *Device) {
	dev.MemoryTotal = 32 * 1024 * 1024 * 1024 // 32 GB

	// Add management interface
	dev.AddInterface(&Interface{
		Name:        "management",
		Description: "Management Interface",
		Type:        "ethernetCsmacd",
		Enabled:     true,
		AdminState:  "up",
		OperState:   "up",
		MacAddress:  generateMacAddress(),
		MTU:         1500,
		Speed:       1000000000,
		IPv4Address: "192.168.1.3",
		IPv4Mask:    "255.255.255.0",
		Stats:       &InterfaceStats{LastClear: time.Now()},
	})

	// Add zone interfaces
	zones := []string{"trust", "untrust", "dmz"}
	for i, zone := range zones {
		dev.AddInterface(&Interface{
			Name:        fmt.Sprintf("ethernet1/%d", i+1),
			Description: fmt.Sprintf("%s zone interface", zone),
			Type:        "ethernetCsmacd",
			Enabled:     true,
			AdminState:  "up",
			OperState:   "up",
			MacAddress:  generateMacAddress(),
			MTU:         1500,
			Speed:       10000000000,
			Stats:       &InterfaceStats{LastClear: time.Now()},
		})
	}

	// Add default ACLs
	dev.AddACL(&ACL{
		Name: "default-deny",
		Type: "extended",
		Rules: []*ACLRule{
			{Sequence: 100, Action: "deny", Protocol: "ip", Source: "any", Destination: "any"},
		},
	})
}

func (f *DeviceFactory) configureOLT(dev *Device) {
	dev.MemoryTotal = 8 * 1024 * 1024 * 1024 // 8 GB

	// Add management interface
	dev.AddInterface(&Interface{
		Name:        "mgmt0",
		Description: "Management Interface",
		Type:        "ethernetCsmacd",
		Enabled:     true,
		AdminState:  "up",
		OperState:   "up",
		MacAddress:  generateMacAddress(),
		MTU:         1500,
		Speed:       1000000000,
		IPv4Address: "192.168.1.10",
		IPv4Mask:    "255.255.255.0",
		Stats:       &InterfaceStats{LastClear: time.Now()},
	})

	// Add PON ports
	for i := 0; i < 16; i++ {
		dev.AddInterface(&Interface{
			Name:        fmt.Sprintf("gpon0/%d", i),
			Description: fmt.Sprintf("GPON Port %d", i),
			Type:        "gpon",
			Enabled:     true,
			AdminState:  "up",
			OperState:   "up",
			MacAddress:  generateMacAddress(),
			MTU:         1500,
			Speed:       2500000000,
			Stats:       &InterfaceStats{LastClear: time.Now()},
		})
	}

	// Add uplink ports
	for i := 1; i <= 4; i++ {
		dev.AddInterface(&Interface{
			Name:        fmt.Sprintf("xge0/%d", i),
			Description: fmt.Sprintf("10G Uplink %d", i),
			Type:        "ethernetCsmacd",
			Enabled:     true,
			AdminState:  "up",
			OperState:   "up",
			MacAddress:  generateMacAddress(),
			MTU:         9000,
			Speed:       10000000000,
			Stats:       &InterfaceStats{LastClear: time.Now()},
		})
	}
}

func (f *DeviceFactory) configureONU(dev *Device) {
	dev.MemoryTotal = 512 * 1024 * 1024 // 512 MB

	// Add PON interface
	dev.AddInterface(&Interface{
		Name:        "gpon0",
		Description: "GPON Uplink",
		Type:        "gpon",
		Enabled:     true,
		AdminState:  "up",
		OperState:   "up",
		MacAddress:  generateMacAddress(),
		MTU:         1500,
		Speed:       2500000000,
		Stats:       &InterfaceStats{LastClear: time.Now()},
	})

	// Add LAN ports
	for i := 1; i <= 4; i++ {
		dev.AddInterface(&Interface{
			Name:        fmt.Sprintf("eth%d", i),
			Description: fmt.Sprintf("LAN Port %d", i),
			Type:        "ethernetCsmacd",
			Enabled:     true,
			AdminState:  "up",
			OperState:   "up",
			MacAddress:  generateMacAddress(),
			MTU:         1500,
			Speed:       1000000000,
			Duplex:      "full",
			Stats:       &InterfaceStats{LastClear: time.Now()},
		})
	}
}

func (f *DeviceFactory) CreateRouter(name string) (*Device, error) {
	return f.CreateDevice(DeviceTypeRouter, name, -1)
}

func (f *DeviceFactory) CreateSwitch(name string) (*Device, error) {
	return f.CreateDevice(DeviceTypeSwitch, name, -1)
}

func (f *DeviceFactory) CreateFirewall(name string) (*Device, error) {
	return f.CreateDevice(DeviceTypeFirewall, name, -1)
}

func (f *DeviceFactory) CreateOLT(name string) (*Device, error) {
	return f.CreateDevice(DeviceTypeOLT, name, -1)
}

func (f *DeviceFactory) CreateONU(name string) (*Device, error) {
	return f.CreateDevice(DeviceTypeONU, name, -1)
}

func (f *DeviceFactory) loadDefaultYangModels(dev *Device) {
	yangModels := []string{
		"ietf-interfaces",
		"ietf-ip",
		"ietf-system",
		"ietf-yang-types",
		"ietf-inet-types",
		"ietf-routing",
		"openconfig-interfaces",
		"openconfig-if-ip",
		"openconfig-platform",
		"openconfig-system",
	}

	for _, model := range yangModels {
		dev.LoadYangModel(model)
	}
}

func generateSerialNumber(vendor string) string {
	prefix := "SIM"

	switch vendor {
	case "Cisco":
		prefix = "FCW"
	case "Juniper":
		prefix = "JN"
	case "Nokia":
		prefix = "ALU"
	case "Huawei":
		prefix = "HW"
	case "Arista":
		prefix = "ARI"
	case "Palo Alto":
		prefix = "PA"
	case "Fortinet":
		prefix = "FGT"
	case "ZTE":
		prefix = "ZTE"
	}

	return fmt.Sprintf("%s%08d", prefix, rand.Intn(100000000))
}

func generateMacAddress() string {
	return fmt.Sprintf("%02x:%02x:%02x:%02x:%02x:%02x",
		0x02, // locally administered
		rand.Intn(256),
		rand.Intn(256),
		rand.Intn(256),
		rand.Intn(256),
		rand.Intn(256))
}
