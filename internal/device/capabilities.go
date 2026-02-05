package device

type Capabilities struct {
	// NETCONF capabilities
	NetconfCapabilities []string `json:"netconf_capabilities" xml:"netconf-capabilities>capability"`

	// Supported protocols
	SupportsNETCONF  bool `json:"supports_netconf" xml:"supports-netconf"`
	SupportsSNMP     bool `json:"supports_snmp" xml:"supports-snmp"`
	SupportsGNMI     bool `json:"supports_gnmi" xml:"supports-gnmi"`
	SupportsRESTCONF bool `json:"supports_restconf" xml:"supports-restconf"`

	// Features
	MaxInterfaces int  `json:"max_interfaces" xml:"max-interfaces"`
	MaxVLANs      int  `json:"max_vlans" xml:"max-vlans"`
	MaxRoutes     int  `json:"max_routes" xml:"max-routes"`
	MaxACLs       int  `json:"max_acls" xml:"max-acls"`
	SupportsIPv6  bool `json:"supports_ipv6" xml:"supports-ipv6"`
	SupportsMPLS  bool `json:"supports_mpls" xml:"supports-mpls"`
	SupportsVxLAN bool `json:"supports_vxlan" xml:"supports-vxlan"`
	SupportsBGP   bool `json:"supports_bgp" xml:"supports-bgp"`
	SupportsOSPF  bool `json:"supports_ospf" xml:"supports-ospf"`
	SupportsISIS  bool `json:"supports_isis" xml:"supports-isis"`
}

func NewCapabilities(deviceType DeviceType) *Capabilities {
	caps := &Capabilities{
		NetconfCapabilities: []string{
			"urn:ietf:params:netconf:base:1.0",
			"urn:ietf:params:netconf:base:1.1",
			"urn:ietf:params:netconf:capability:writable-running:1.0",
			"urn:ietf:params:netconf:capability:candidate:1.0",
			"urn:ietf:params:netconf:capability:confirmed-commit:1.1",
			"urn:ietf:params:netconf:capability:rollback-on-error:1.0",
			"urn:ietf:params:netconf:capability:startup:1.0",
			"urn:ietf:params:netconf:capability:xpath:1.0",
			"urn:ietf:params:netconf:capability:validate:1.1",
			"urn:ietf:params:netconf:capability:notification:1.0",
		},
		SupportsNETCONF:  true,
		SupportsSNMP:     true,
		SupportsGNMI:     true,
		SupportsRESTCONF: true,
		SupportsIPv6:     true,
	}

	switch deviceType {
	case DeviceTypeRouter:
		caps.MaxInterfaces = 48
		caps.MaxVLANs = 4096
		caps.MaxRoutes = 1000000
		caps.MaxACLs = 10000
		caps.SupportsMPLS = true
		caps.SupportsBGP = true
		caps.SupportsOSPF = true
		caps.SupportsISIS = true
	case DeviceTypeSwitch:
		caps.MaxInterfaces = 52
		caps.MaxVLANs = 4096
		caps.MaxRoutes = 32000
		caps.MaxACLs = 5000
		caps.SupportsVxLAN = true
	case DeviceTypeFirewall:
		caps.MaxInterfaces = 24
		caps.MaxVLANs = 1024
		caps.MaxRoutes = 10000
		caps.MaxACLs = 100000
	case DeviceTypeOLT:
		caps.MaxInterfaces = 64
		caps.MaxVLANs = 4096
		caps.MaxRoutes = 10000
		caps.MaxACLs = 5000
	case DeviceTypeONU:
		caps.MaxInterfaces = 8
		caps.MaxVLANs = 16
		caps.MaxRoutes = 100
		caps.MaxACLs = 100
	}

	return caps
}
