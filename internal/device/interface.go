package device

import (
	"time"
)

type Interface struct {
	Name        string `json:"name" xml:"name"`
	Description string `json:"description" xml:"description"`
	Type        string `json:"type" xml:"type"`
	Enabled     bool   `json:"enabled" xml:"enabled"`
	AdminState  string `json:"admin_state" xml:"admin-state"`
	OperState   string `json:"oper_state" xml:"oper-state"`

	// Layer 2
	MacAddress string `json:"mac_address" xml:"mac-address"`
	MTU        int    `json:"mtu" xml:"mtu"`
	Speed      uint64 `json:"speed" xml:"speed"`
	Duplex     string `json:"duplex" xml:"duplex"`

	// Layer 3
	IPv4Address string `json:"ipv4_address" xml:"ipv4-address"`
	IPv4Mask    string `json:"ipv4_mask" xml:"ipv4-mask"`
	IPv6Address string `json:"ipv6_address" xml:"ipv6-address"`
	IPv6Prefix  int    `json:"ipv6_prefix" xml:"ipv6-prefix"`

	// VLAN
	VLANMode   string `json:"vlan_mode" xml:"vlan-mode"`
	AccessVLAN int    `json:"access_vlan" xml:"access-vlan"`
	TrunkVLANs []int  `json:"trunk_vlans" xml:"trunk-vlans>vlan-id"`

	// Stats
	Stats *InterfaceStats `json:"stats" xml:"stats"`

	// QoS
	IngressQoS string `json:"ingress_qos" xml:"ingress-qos"`
	EgressQoS  string `json:"egress_qos" xml:"egress-qos"`
}

type InterfaceStats struct {
	InOctets         uint64    `json:"in_octets" xml:"in-octets"`
	OutOctets        uint64    `json:"out_octets" xml:"out-octets"`
	InPackets        uint64    `json:"in_packets" xml:"in-packets"`
	OutPackets       uint64    `json:"out_packets" xml:"out-packets"`
	InUnicastPkts    uint64    `json:"in_unicast_pkts" xml:"in-unicast-pkts"`
	OutUnicastPkts   uint64    `json:"out_unicast_pkts" xml:"out-unicast-pkts"`
	InMulticastPkts  uint64    `json:"in_multicast_pkts" xml:"in-multicast-pkts"`
	OutMulticastPkts uint64    `json:"out_multicast_pkts" xml:"out-multicast-pkts"`
	InBroadcastPkts  uint64    `json:"in_broadcast_pkts" xml:"in-broadcast-pkts"`
	OutBroadcastPkts uint64    `json:"out_broadcast_pkts" xml:"out-broadcast-pkts"`
	InErrors         uint64    `json:"in_errors" xml:"in-errors"`
	OutErrors        uint64    `json:"out_errors" xml:"out-errors"`
	InDiscards       uint64    `json:"in_discards" xml:"in-discards"`
	OutDiscards      uint64    `json:"out_discards" xml:"out-discards"`
	LastClear        time.Time `json:"last_clear" xml:"last-clear"`
}

func (d *Device) GetAllInterfaces() map[string]*Interface {
	d.mu.RLock()
	defer d.mu.RUnlock()
	result := make(map[string]*Interface)
	for k, v := range d.Interfaces {
		result[k] = v
	}
	return result
}

func (d *Device) GetInterface(name string) *Interface {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.Interfaces[name]
}

func (d *Device) AddInterface(iface *Interface) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.Interfaces[iface.Name] = iface
	d.LastUpdated = time.Now()
}

func (d *Device) RemoveInterface(name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.Interfaces, name)
	d.LastUpdated = time.Now()
}

func (d *Device) UpdateInterfaceStats(ifaceName string, rxBytes, txBytes, rxPkts, txPkts uint64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if iface, ok := d.Interfaces[ifaceName]; ok && iface.Stats != nil {
		iface.Stats.InOctets += rxBytes
		iface.Stats.OutOctets += txBytes
		iface.Stats.InPackets += rxPkts
		iface.Stats.OutPackets += txPkts
	}
}
