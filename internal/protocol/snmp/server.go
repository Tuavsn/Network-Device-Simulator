package snmp

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/device-sim/internal/device"
	"github.com/sirupsen/logrus"
)

// OID constants for standard MIBs
const (
	OIDSysDescr       = "1.3.6.1.2.1.1.1.0"
	OIDSysObjectID    = "1.3.6.1.2.1.1.2.0"
	OIDSysUptime      = "1.3.6.1.2.1.1.3.0"
	OIDSysContact     = "1.3.6.1.2.1.1.4.0"
	OIDSysName        = "1.3.6.1.2.1.1.5.0"
	OIDSysLocation    = "1.3.6.1.2.1.1.6.0"
	OIDSysServices    = "1.3.6.1.2.1.1.7.0"
	OIDIfNumber       = "1.3.6.1.2.1.2.1.0"
	OIDIfTable        = "1.3.6.1.2.1.2.2"
	OIDIfEntry        = "1.3.6.1.2.1.2.2.1"
	OIDIfIndex        = "1.3.6.1.2.1.2.2.1.1"
	OIDIfDescr        = "1.3.6.1.2.1.2.2.1.2"
	OIDIfType         = "1.3.6.1.2.1.2.2.1.3"
	OIDIfMtu          = "1.3.6.1.2.1.2.2.1.4"
	OIDIfSpeed        = "1.3.6.1.2.1.2.2.1.5"
	OIDIfPhysAddr     = "1.3.6.1.2.1.2.2.1.6"
	OIDIfAdminState   = "1.3.6.1.2.1.2.2.1.7"
	OIDIfOperState    = "1.3.6.1.2.1.2.2.1.8"
	OIDIfInOctets     = "1.3.6.1.2.1.2.2.1.10"
	OIDIfInUcastPkts  = "1.3.6.1.2.1.2.2.1.11"
	OIDIfInErrors     = "1.3.6.1.2.1.2.2.1.14"
	OIDIfOutOctets    = "1.3.6.1.2.1.2.2.1.16"
	OIDIfOutUcastPkts = "1.3.6.1.2.1.2.2.1.17"
	OIDIfOutErrors    = "1.3.6.1.2.1.2.2.1.20"
)

// SNMP PDU types
const (
	PDUGetRequest     byte = 0xA0
	PDUGetNextRequest byte = 0xA1
	PDUGetResponse    byte = 0xA2
	PDUSetRequest     byte = 0xA3
	PDUTrapV1         byte = 0xA4
	PDUGetBulkRequest byte = 0xA5
	PDUInformRequest  byte = 0xA6
	PDUTrapV2         byte = 0xA7
)

// SNMP error status
const (
	ErrorNoError             = 0
	ErrorTooBig              = 1
	ErrorNoSuchName          = 2
	ErrorBadValue            = 3
	ErrorReadOnly            = 4
	ErrorGenErr              = 5
	ErrorNoAccess            = 6
	ErrorWrongType           = 7
	ErrorWrongLength         = 8
	ErrorWrongEncoding       = 9
	ErrorWrongValue          = 10
	ErrorNoCreation          = 11
	ErrorInconsistentValue   = 12
	ErrorResourceUnavailable = 13
	ErrorCommitFailed        = 14
	ErrorUndoFailed          = 15
	ErrorAuthorizationError  = 16
	ErrorNotWritable         = 17
	ErrorInconsistentName    = 18
)

type Server struct {
	port          int
	conn          *net.UDPConn
	device        *device.Device
	community     string
	v3Users       map[string]*V3User
	trapReceivers []string
	logger        *logrus.Logger
	running       bool
	mu            sync.RWMutex
	mibData       map[string]*MIBEntry
}

type V3User struct {
	Username      string
	AuthProtocol  string // MD5, SHA
	AuthKey       string
	PrivProtocol  string // DES, AES
	PrivKey       string
	SecurityLevel string // noAuthNoPriv, authNoPriv, authPriv
}

type MIBEntry struct {
	OID         string
	Name        string
	Type        string
	Access      string
	Status      string
	Description string
	Value       interface{}
	Handler     func(*device.Device, int) interface{}
}

func NewServer(port int, dev *device.Device) *Server {
	server := &Server{
		port:          port,
		device:        dev,
		community:     "public",
		v3Users:       make(map[string]*V3User),
		trapReceivers: make([]string, 0),
		logger:        logrus.New(),
		mibData:       make(map[string]*MIBEntry),
	}

	// Initialize MIB entries
	server.initMIB()

	// Add default SNMPv3 user
	server.AddV3User(&V3User{
		Username:      "admin",
		AuthProtocol:  "SHA",
		AuthKey:       "authpassword123",
		PrivProtocol:  "AES",
		PrivKey:       "privpassword123",
		SecurityLevel: "authPriv",
	})

	return server
}

func (s *Server) SetCommunity(community string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.community = community
}

func (s *Server) AddV3User(user *V3User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.v3Users[user.Username] = user
}

func (s *Server) AddTrapReceiver(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trapReceivers = append(s.trapReceivers, address)
}

func (s *Server) Start(ctx context.Context) error {
	addr := net.UDPAddr{
		Port: s.port,
		IP:   net.ParseIP("0.0.0.0"),
	}

	conn, err := net.ListenUDP("udp", &addr)
	if err != nil {
		return fmt.Errorf("failed to start SNMP server: %v", err)
	}

	s.conn = conn
	s.running = true
	s.logger.Infof("SNMP server started on port %d", s.port)

	go s.handleRequests(ctx)

	return nil
}

func (s *Server) Stop() error {
	s.running = false
	if s.conn != nil {
		return s.conn.Close()
	}
	return nil
}

func (s *Server) handleRequests(ctx context.Context) {
	buf := make([]byte, 65535)

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("Shutting down SNMP server...")
			return
		default:
			if !s.running {
				return
			}

			s.conn.SetReadDeadline(time.Now().Add(1 * time.Second))
			n, addr, err := s.conn.ReadFromUDP(buf)
			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					continue
				}
				if s.running {
					s.logger.Errorf("SNMP read error: %v", err)
				}
				continue
			}

			go s.handlePacket(buf[:n], addr)
		}
	}
}

func (s *Server) handlePacket(data []byte, addr *net.UDPAddr) {
	// Parse SNMP message
	msg, err := s.parseSNMPMessage(data)
	if err != nil {
		s.logger.Errorf("Failed to parse SNMP message from %s: %v", addr, err)
		return
	}

	s.logger.Debugf("Received SNMP %s from %s", msg.PDUType, addr)

	// Validate community string for v1/v2c
	if msg.Version < 3 {
		s.mu.RLock()
		validCommunity := msg.Community == s.community
		s.mu.RUnlock()
		if !validCommunity {
			s.logger.Warnf("Invalid community string from %s", addr)
			return
		}
	}

	// Handle request
	response := s.processRequest(msg)

	// Send response
	responseData := s.encodeSNMPMessage(response)
	s.conn.WriteToUDP(responseData, addr)
}

type SNMPMessage struct {
	Version   int
	Community string
	PDUType   string
	RequestID int32
	Error     int
	ErrorIdx  int
	VarBinds  []VarBind
}

type VarBind struct {
	OID   string
	Type  byte
	Value interface{}
}

func (s *Server) parseSNMPMessage(data []byte) (*SNMPMessage, error) {
	// Simplified parsing - in production would use proper BER decoding
	msg := &SNMPMessage{
		Version:   1, // Default to v2c
		Community: s.community,
		VarBinds:  make([]VarBind, 0),
	}

	if len(data) < 10 {
		return nil, fmt.Errorf("message too short")
	}

	// Parse version (simplified)
	if data[4] == 0x00 {
		msg.Version = 1
	} else if data[4] == 0x01 {
		msg.Version = 2
	} else {
		msg.Version = 3
	}

	// Detect PDU type
	for i := 0; i < len(data)-1; i++ {
		switch data[i] {
		case PDUGetRequest:
			msg.PDUType = "GetRequest"
		case PDUGetNextRequest:
			msg.PDUType = "GetNextRequest"
		case PDUSetRequest:
			msg.PDUType = "SetRequest"
		case PDUGetBulkRequest:
			msg.PDUType = "GetBulkRequest"
		}
	}

	if msg.PDUType == "" {
		msg.PDUType = "GetRequest"
	}

	// Extract OIDs from the packet (simplified)
	msg.VarBinds = s.extractOIDs(data)

	return msg, nil
}

func (s *Server) extractOIDs(data []byte) []VarBind {
	varBinds := make([]VarBind, 0)

	// Simplified OID extraction - look for OID patterns
	// In production, would use proper ASN.1 BER decoding
	// Default to sysDescr if no OID found
	varBinds = append(varBinds, VarBind{OID: OIDSysDescr})

	return varBinds
}

func (s *Server) processRequest(msg *SNMPMessage) *SNMPMessage {
	response := &SNMPMessage{
		Version:   msg.Version,
		Community: msg.Community,
		PDUType:   "GetResponse",
		RequestID: msg.RequestID,
		VarBinds:  make([]VarBind, 0),
	}

	// Use the single device for this container
	dev := s.device

	for _, vb := range msg.VarBinds {
		switch msg.PDUType {
		case "GetRequest":
			response.VarBinds = append(response.VarBinds, s.getOIDValue(vb.OID, dev))
		case "GetNextRequest":
			response.VarBinds = append(response.VarBinds, s.getNextOIDValue(vb.OID, dev))
		case "SetRequest":
			response.VarBinds = append(response.VarBinds, s.setOIDValue(vb.OID, vb.Value, dev))
		case "GetBulkRequest":
			response.VarBinds = append(response.VarBinds, s.getBulkOIDValues(vb.OID, dev, 10)...)
		}
	}

	return response
}

func (s *Server) getOIDValue(oid string, dev *device.Device) VarBind {
	vb := VarBind{OID: oid, Type: 0x04} // OctetString default

	if dev == nil {
		vb.Value = "No device"
		return vb
	}

	// Check MIB entries
	if entry, ok := s.mibData[oid]; ok && entry.Handler != nil {
		vb.Value = entry.Handler(dev, 0)
		return vb
	}

	// Standard OIDs
	switch oid {
	case OIDSysDescr:
		vb.Value = fmt.Sprintf("%s %s, %s, Software Version %s",
			dev.Vendor, dev.Model, dev.Type, dev.SoftwareVersion)
	case OIDSysObjectID:
		vb.Type = 0x06                     // OID
		vb.Value = "1.3.6.1.4.1.99999.1.1" // Enterprise OID
	case OIDSysUptime:
		vb.Type = 0x43              // TimeTicks
		vb.Value = dev.Uptime * 100 // centiseconds
	case OIDSysContact:
		vb.Value = "admin@network.local"
	case OIDSysName:
		vb.Value = dev.Hostname
	case OIDSysLocation:
		vb.Value = "Data Center"
	case OIDSysServices:
		vb.Type = 0x02 // Integer
		vb.Value = 72  // Layer 3+4 services
	case OIDIfNumber:
		vb.Type = 0x02 // Integer
		vb.Value = len(dev.GetAllInterfaces())
	default:
		// Check if it's an interface table OID
		if len(oid) > len(OIDIfEntry) && oid[:len(OIDIfEntry)] == OIDIfEntry {
			return s.getIfTableValue(oid, dev)
		}
		vb.Value = nil
		vb.Type = 0x80 // noSuchObject
	}

	return vb
}

func (s *Server) getIfTableValue(oid string, dev *device.Device) VarBind {
	vb := VarBind{OID: oid}

	// Parse index from OID
	interfaces := dev.GetAllInterfaces()
	ifList := make([]*device.Interface, 0, len(interfaces))
	for _, iface := range interfaces {
		ifList = append(ifList, iface)
	}

	// Extract column and index
	// Format: 1.3.6.1.2.1.2.2.1.{column}.{index}
	parts := make([]int, 0)
	remaining := oid[len(OIDIfEntry)+1:]
	var col, idx int
	fmt.Sscanf(remaining, "%d.%d", &col, &idx)

	if idx < 1 || idx > len(ifList) {
		vb.Type = 0x80 // noSuchObject
		return vb
	}

	iface := ifList[idx-1]
	parts = append(parts, col, idx)

	switch col {
	case 1: // ifIndex
		vb.Type = 0x02
		vb.Value = idx
	case 2: // ifDescr
		vb.Type = 0x04
		vb.Value = iface.Name
	case 3: // ifType
		vb.Type = 0x02
		vb.Value = 6 // ethernetCsmacd
	case 4: // ifMtu
		vb.Type = 0x02
		vb.Value = iface.MTU
	case 5: // ifSpeed
		vb.Type = 0x42 // Gauge32
		vb.Value = iface.Speed
	case 6: // ifPhysAddress
		vb.Type = 0x04
		vb.Value = iface.MacAddress
	case 7: // ifAdminState
		vb.Type = 0x02
		if iface.AdminState == "up" {
			vb.Value = 1
		} else {
			vb.Value = 2
		}
	case 8: // ifOperState
		vb.Type = 0x02
		if iface.OperState == "up" {
			vb.Value = 1
		} else {
			vb.Value = 2
		}
	case 10: // ifInOctets
		vb.Type = 0x41 // Counter32
		if iface.Stats != nil {
			vb.Value = uint32(iface.Stats.InOctets)
		} else {
			vb.Value = 0
		}
	case 11: // ifInUcastPkts
		vb.Type = 0x41
		if iface.Stats != nil {
			vb.Value = uint32(iface.Stats.InUnicastPkts)
		} else {
			vb.Value = 0
		}
	case 14: // ifInErrors
		vb.Type = 0x41
		if iface.Stats != nil {
			vb.Value = uint32(iface.Stats.InErrors)
		} else {
			vb.Value = 0
		}
	case 16: // ifOutOctets
		vb.Type = 0x41
		if iface.Stats != nil {
			vb.Value = uint32(iface.Stats.OutOctets)
		} else {
			vb.Value = 0
		}
	case 17: // ifOutUcastPkts
		vb.Type = 0x41
		if iface.Stats != nil {
			vb.Value = uint32(iface.Stats.OutUnicastPkts)
		} else {
			vb.Value = 0
		}
	case 20: // ifOutErrors
		vb.Type = 0x41
		if iface.Stats != nil {
			vb.Value = uint32(iface.Stats.OutErrors)
		} else {
			vb.Value = 0
		}
	default:
		vb.Type = 0x80
	}

	return vb
}

func (s *Server) getNextOIDValue(oid string, dev *device.Device) VarBind {
	// Get next OID in lexicographical order
	nextOID := s.getNextOID(oid)
	return s.getOIDValue(nextOID, dev)
}

func (s *Server) getNextOID(oid string) string {
	// Ordered list of supported OIDs
	oids := []string{
		OIDSysDescr, OIDSysObjectID, OIDSysUptime, OIDSysContact,
		OIDSysName, OIDSysLocation, OIDSysServices, OIDIfNumber,
	}

	for i, o := range oids {
		if oid < o {
			return o
		}
		if oid == o && i < len(oids)-1 {
			return oids[i+1]
		}
	}

	return OIDSysDescr // Wrap around
}

func (s *Server) setOIDValue(oid string, value interface{}, dev *device.Device) VarBind {
	vb := VarBind{OID: oid}

	if dev == nil {
		vb.Type = 0x80
		return vb
	}

	switch oid {
	case OIDSysName:
		if strVal, ok := value.(string); ok {
			dev.SetHostname(strVal)
			vb.Type = 0x04
			vb.Value = strVal
			s.logger.Infof("SNMP SET sysName = %s", strVal)
		}
	case OIDSysContact, OIDSysLocation:
		vb.Type = 0x04
		vb.Value = value
	default:
		vb.Type = 0x80 // noSuchObject
	}

	return vb
}

func (s *Server) getBulkOIDValues(oid string, dev *device.Device, maxRepetitions int) []VarBind {
	varBinds := make([]VarBind, 0)

	currentOID := oid
	for i := 0; i < maxRepetitions; i++ {
		nextOID := s.getNextOID(currentOID)
		if nextOID == currentOID {
			break
		}
		varBinds = append(varBinds, s.getOIDValue(nextOID, dev))
		currentOID = nextOID
	}

	return varBinds
}

func (s *Server) encodeSNMPMessage(msg *SNMPMessage) []byte {
	// Simplified SNMP response encoding
	// In production, would use proper BER encoding

	response := []byte{
		0x30, 0x00, // SEQUENCE
		0x02, 0x01, byte(msg.Version), // Version
		0x04, byte(len(msg.Community)), // Community
	}
	response = append(response, []byte(msg.Community)...)

	// PDU
	pdu := []byte{
		0xA2, 0x00, // GetResponse PDU
		0x02, 0x04, // RequestID
		byte(msg.RequestID >> 24),
		byte(msg.RequestID >> 16),
		byte(msg.RequestID >> 8),
		byte(msg.RequestID),
		0x02, 0x01, byte(msg.Error), // Error status
		0x02, 0x01, byte(msg.ErrorIdx), // Error index
		0x30, 0x00, // VarBind list
	}

	// Add variable bindings
	varBindData := s.encodeVarBinds(msg.VarBinds)
	pdu = append(pdu, varBindData...)

	// Update lengths
	pdu[1] = byte(len(pdu) - 2)
	pdu[len(pdu)-len(varBindData)-1] = byte(len(varBindData))

	response = append(response, pdu...)
	response[1] = byte(len(response) - 2)

	return response
}

func (s *Server) encodeVarBinds(varBinds []VarBind) []byte {
	data := make([]byte, 0)

	for _, vb := range varBinds {
		varBind := []byte{0x30, 0x00} // SEQUENCE

		// OID
		oidBytes := s.encodeOID(vb.OID)
		varBind = append(varBind, 0x06, byte(len(oidBytes)))
		varBind = append(varBind, oidBytes...)

		// Value
		valueBytes := s.encodeValue(vb.Type, vb.Value)
		varBind = append(varBind, valueBytes...)

		varBind[1] = byte(len(varBind) - 2)
		data = append(data, varBind...)
	}

	return data
}

func (s *Server) encodeOID(oid string) []byte {
	// Simplified OID encoding
	// Format: 1.3.6.1.2.1.1.1.0 -> bytes
	parts := make([]int, 0)
	current := 0
	for _, c := range oid {
		if c == '.' {
			parts = append(parts, current)
			current = 0
		} else if c >= '0' && c <= '9' {
			current = current*10 + int(c-'0')
		}
	}
	parts = append(parts, current)

	if len(parts) < 2 {
		return []byte{0x2B} // Default: 1.3
	}

	bytes := []byte{byte(parts[0]*40 + parts[1])}
	for i := 2; i < len(parts); i++ {
		bytes = append(bytes, s.encodeSubOID(parts[i])...)
	}

	return bytes
}

func (s *Server) encodeSubOID(value int) []byte {
	if value < 128 {
		return []byte{byte(value)}
	}

	bytes := make([]byte, 0)
	for value > 0 {
		b := byte(value & 0x7F)
		value >>= 7
		if len(bytes) > 0 {
			b |= 0x80
		}
		bytes = append([]byte{b}, bytes...)
	}
	return bytes
}

func (s *Server) encodeValue(valueType byte, value interface{}) []byte {
	switch valueType {
	case 0x02: // Integer
		switch v := value.(type) {
		case int:
			return []byte{0x02, 0x04, byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
		case int64:
			return []byte{0x02, 0x04, byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
		}
	case 0x04: // OctetString
		if str, ok := value.(string); ok {
			data := []byte{0x04, byte(len(str))}
			return append(data, []byte(str)...)
		}
	case 0x41, 0x42, 0x43: // Counter32, Gauge32, TimeTicks
		switch v := value.(type) {
		case int64:
			return []byte{valueType, 0x04, byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
		case uint32:
			return []byte{valueType, 0x04, byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
		case int:
			return []byte{valueType, 0x04, byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)}
		}
	case 0x06: // OID
		if str, ok := value.(string); ok {
			oidBytes := s.encodeOID(str)
			data := []byte{0x06, byte(len(oidBytes))}
			return append(data, oidBytes...)
		}
	case 0x80: // noSuchObject
		return []byte{0x80, 0x00}
	}

	return []byte{0x05, 0x00} // NULL
}

// SendTrap sends an SNMP trap to configured receivers
func (s *Server) SendTrap(trapOID string, varBinds []VarBind) error {
	s.mu.RLock()
	receivers := s.trapReceivers
	s.mu.RUnlock()

	for _, receiver := range receivers {
		addr, err := net.ResolveUDPAddr("udp", receiver)
		if err != nil {
			s.logger.Errorf("Failed to resolve trap receiver %s: %v", receiver, err)
			continue
		}

		trapMsg := &SNMPMessage{
			Version:   2,
			Community: s.community,
			PDUType:   "TrapV2",
			VarBinds:  varBinds,
		}

		trapData := s.encodeSNMPMessage(trapMsg)
		s.conn.WriteToUDP(trapData, addr)
		s.logger.Infof("Sent trap to %s: %s", receiver, trapOID)
	}

	return nil
}

func (s *Server) initMIB() {
	// Register standard MIB entries
	s.mibData[OIDSysDescr] = &MIBEntry{
		OID:         OIDSysDescr,
		Name:        "sysDescr",
		Type:        "OctetString",
		Access:      "read-only",
		Description: "A textual description of the entity",
		Handler: func(dev *device.Device, idx int) interface{} {
			return fmt.Sprintf("%s %s, %s, Software Version %s",
				dev.Vendor, dev.Model, dev.Type, dev.SoftwareVersion)
		},
	}

	s.mibData[OIDSysUptime] = &MIBEntry{
		OID:         OIDSysUptime,
		Name:        "sysUpTime",
		Type:        "TimeTicks",
		Access:      "read-only",
		Description: "Time since the network management portion was re-initialized",
		Handler: func(dev *device.Device, idx int) interface{} {
			return dev.Uptime * 100
		},
	}

	s.mibData[OIDSysName] = &MIBEntry{
		OID:         OIDSysName,
		Name:        "sysName",
		Type:        "OctetString",
		Access:      "read-write",
		Description: "An administratively-assigned name for this managed node",
		Handler: func(dev *device.Device, idx int) interface{} {
			return dev.Hostname
		},
	}
}

func (s *Server) GetPort() int {
	return s.port
}
