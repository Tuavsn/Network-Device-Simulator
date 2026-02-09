package netconf

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/device-sim/internal/device"
	"github.com/sirupsen/logrus"
)

const (
	NetconfFramingMarker10 = "]]>]]>"
	NetconfFramingMarker11 = "\n##\n"
)

type Server struct {
	port          int
	listener      net.Listener
	sessions      map[int]*Session
	sessionsMu    sync.RWMutex
	nextSessionID int
	device        *device.Device
	yangManager   *YangManager
	logger        *logrus.Logger
	running       bool
	ctx           context.Context
	cancel        context.CancelFunc
}

type Session struct {
	ID           int
	Conn         net.Conn
	Device       *device.Device
	Username     string
	Capabilities []string
	SessionStart time.Time
	LastActivity time.Time
	UseFraming11 bool
	Locked       bool
	LockedStore  string
}

type RPCMessage struct {
	XMLName   xml.Name `xml:"rpc"`
	MessageID string   `xml:"message-id,attr"`
	Xmlns     string   `xml:"xmlns,attr"`
	Body      []byte   `xml:",innerxml"`
}

type RPCReply struct {
	XMLName   xml.Name `xml:"rpc-reply"`
	MessageID string   `xml:"message-id,attr"`
	Xmlns     string   `xml:"xmlns,attr"`
	Data      string   `xml:",innerxml"`
}

type RPCError struct {
	XMLName   xml.Name `xml:"rpc-error"`
	ErrorType string   `xml:"error-type"`
	ErrorTag  string   `xml:"error-tag"`
	ErrorSev  string   `xml:"error-severity"`
	ErrorMsg  string   `xml:"error-message"`
}

func NewServer(port int, dev *device.Device) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	return &Server{
		port:          port,
		sessions:      make(map[int]*Session),
		nextSessionID: 1,
		device:        dev,
		yangManager:   NewYangManager(),
		logger:        logrus.New(),
		ctx:           ctx,
		cancel:        cancel,
	}
}

func (s *Server) Start(ctx context.Context) error {
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", s.port))
	if err != nil {
		return fmt.Errorf("failed to start NETCONF server: %v", err)
	}

	s.listener = listener
	s.running = true
	s.logger.Infof("NETCONF server started on port %d", s.port)

	go s.acceptConnections(ctx)

	return nil
}

func (s *Server) Stop() error {
	s.running = false
	s.cancel()

	// Close all sessions
	s.sessionsMu.Lock()
	for _, session := range s.sessions {
		session.Conn.Close()
	}
	s.sessionsMu.Unlock()

	if s.listener != nil {
		return s.listener.Close()
	}

	return nil
}

func (s *Server) acceptConnections(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			s.logger.Info("Shutting down NETCONF server...")
			return
		default:
			if !s.running {
				return
			}

			conn, err := s.listener.Accept()
			if err != nil {
				if s.running {
					s.logger.Errorf("Failed to accept connection: %v", err)
				}
				continue
			}
			go s.handleConnection(conn)
		}
	}
}

func (s *Server) handleConnection(conn net.Conn) {
	defer conn.Close()

	// Register new session
	s.sessionsMu.Lock()
	sessionID := s.nextSessionID
	s.nextSessionID++

	session := &Session{
		ID:           sessionID,
		Conn:         conn,
		Device:       s.device,
		SessionStart: time.Now(),
		LastActivity: time.Now(),
		Capabilities: s.getServerCapabilities(),
	}
	s.sessions[sessionID] = session
	s.sessionsMu.Unlock()

	defer func() {
		s.sessionsMu.Lock()
		delete(s.sessions, sessionID)
		s.sessionsMu.Unlock()
		s.logger.Infof("NETCONF session %d closed", sessionID)
	}()

	s.logger.Infof("New NETCONF session %d established from %s", sessionID, conn.RemoteAddr())

	// Send server hello
	if err := s.sendHello(session); err != nil {
		s.logger.Errorf("Failed to send hello: %v", err)
		return
	}

	// Read client hello
	if err := s.readClientHello(session); err != nil {
		s.logger.Errorf("Failed to read client hello: %v", err)
		return
	}

	// Handle RPC messages
	s.handleRPCLoop(session)
}

func (s *Server) getServerCapabilities() []string {
	return []string{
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
		"urn:ietf:params:netconf:capability:with-defaults:1.0",
		"urn:ietf:params:xml:ns:yang:ietf-interfaces?module=ietf-interfaces&revision=2018-02-20",
		"urn:ietf:params:xml:ns:yang:ietf-ip?module=ietf-ip&revision=2018-02-22",
		"urn:ietf:params:xml:ns:yang:ietf-system?module=ietf-system&revision=2014-08-06",
		"urn:ietf:params:xml:ns:yang:ietf-routing?module=ietf-routing&revision=2018-03-13",
	}
}

func (s *Server) sendHello(session *Session) error {
	hello := `<?xml version="1.0" encoding="UTF-8"?>
<hello xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">
  <capabilities>`

	for _, cap := range session.Capabilities {
		hello += fmt.Sprintf("\n    <capability>%s</capability>", cap)
	}

	hello += fmt.Sprintf(`
  </capabilities>
  <session-id>%d</session-id>
</hello>%s`, session.ID, NetconfFramingMarker10)

	_, err := session.Conn.Write([]byte(hello))
	return err
}

func (s *Server) readClientHello(session *Session) error {
	buf := make([]byte, 65536)
	n, err := session.Conn.Read(buf)
	if err != nil {
		return err
	}

	message := string(buf[:n])
	s.logger.Debugf("Received client hello: %s", message)

	// Check if client supports NETCONF 1.1
	if strings.Contains(message, "urn:ietf:params:netconf:base:1.1") {
		session.UseFraming11 = true
	}

	return nil
}

func (s *Server) handleRPCLoop(session *Session) {
	buf := make([]byte, 1048576) // 1MB buffer

	for {
		n, err := session.Conn.Read(buf)
		if err != nil {
			if err != io.EOF {
				s.logger.Errorf("Session %d read error: %v", session.ID, err)
			}
			return
		}

		message := string(buf[:n])
		session.LastActivity = time.Now()

		// Handle chunked framing (1.1)
		if session.UseFraming11 {
			message = s.parseChunkedMessage(message)
		} else {
			message = strings.TrimSuffix(message, NetconfFramingMarker10)
		}

		// Parse and handle RPC
		response := s.handleRPC(session, message)

		// Send response with appropriate framing
		if session.UseFraming11 {
			response = s.frameChunked(response)
		} else {
			response = response + NetconfFramingMarker10
		}

		if _, err := session.Conn.Write([]byte(response)); err != nil {
			s.logger.Errorf("Session %d write error: %v", session.ID, err)
			return
		}
	}
}

func (s *Server) parseChunkedMessage(message string) string {
	// Simple chunked parsing - in production would need full implementation
	re := regexp.MustCompile(`\n#\d+\n`)
	message = re.ReplaceAllString(message, "")
	message = strings.TrimSuffix(message, "\n##\n")
	return message
}

func (s *Server) frameChunked(message string) string {
	return fmt.Sprintf("\n#%d\n%s\n##\n", len(message), message)
}

func (s *Server) handleRPC(session *Session, message string) string {
	var rpc RPCMessage
	if err := xml.Unmarshal([]byte(message), &rpc); err != nil {
		s.logger.Errorf("Failed to parse RPC: %v", err)
		return s.buildErrorReply("", "protocol", "malformed-message", "error", "Failed to parse RPC message")
	}

	s.logger.Debugf("Session %d received RPC message-id=%s", session.ID, rpc.MessageID)

	body := string(rpc.Body)

	var replyData string

	switch {
	case strings.Contains(body, "<get>"):
		replyData = s.handleGet(session, body)
	case strings.Contains(body, "<get-config>"):
		replyData = s.handleGetConfig(session, body)
	case strings.Contains(body, "<edit-config>"):
		replyData = s.handleEditConfig(session, body)
	case strings.Contains(body, "<copy-config>"):
		replyData = s.handleCopyConfig(session, body)
	case strings.Contains(body, "<delete-config>"):
		replyData = s.handleDeleteConfig(session, body)
	case strings.Contains(body, "<lock>"):
		replyData = s.handleLock(session, body)
	case strings.Contains(body, "<unlock>"):
		replyData = s.handleUnlock(session, body)
	case strings.Contains(body, "<commit>"):
		replyData = s.handleCommit(session, body)
	case strings.Contains(body, "<discard-changes>"):
		replyData = s.handleDiscardChanges(session, body)
	case strings.Contains(body, "<validate>"):
		replyData = s.handleValidate(session, body)
	case strings.Contains(body, "<close-session>"):
		replyData = "<ok/>"
		defer session.Conn.Close()
	case strings.Contains(body, "<kill-session>"):
		replyData = s.handleKillSession(session, body)
	case strings.Contains(body, "<create-subscription>"):
		replyData = s.handleCreateSubscription(session, body)
	default:
		replyData = "<ok/>"
	}

	return s.buildReply(rpc.MessageID, replyData)
}

func (s *Server) buildReply(messageID, data string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="%s">
%s
</rpc-reply>`, messageID, data)
}

func (s *Server) buildErrorReply(messageID, errType, errTag, severity, errMsg string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<rpc-reply xmlns="urn:ietf:params:xml:ns:netconf:base:1.0" message-id="%s">
  <rpc-error>
    <error-type>%s</error-type>
    <error-tag>%s</error-tag>
    <error-severity>%s</error-severity>
    <error-message>%s</error-message>
  </rpc-error>
</rpc-reply>`, messageID, errType, errTag, severity, errMsg)
}

// handleGet implements the <get> operation
func (s *Server) handleGet(session *Session, body string) string {
	if session.Device == nil {
		return "<data/>"
	}

	// Check for filter
	filter := s.extractFilter(body)

	return s.buildStateData(session.Device, filter)
}

// handleGetConfig implements the <get-config> operation
func (s *Server) handleGetConfig(session *Session, body string) string {
	if session.Device == nil {
		return "<data/>"
	}

	// Determine source datastore
	source := "running"
	if strings.Contains(body, "<candidate/>") {
		source = "candidate"
	} else if strings.Contains(body, "<startup/>") {
		source = "startup"
	}

	filter := s.extractFilter(body)

	return s.buildConfigData(session.Device, source, filter)
}

// handleEditConfig implements the <edit-config> operation
func (s *Server) handleEditConfig(session *Session, body string) string {
	if session.Device == nil {
		return `<rpc-error>
    <error-type>application</error-type>
    <error-tag>operation-failed</error-tag>
    <error-severity>error</error-severity>
    <error-message>No device associated with session</error-message>
  </rpc-error>`
	}

	// Parse edit-config operation
	if strings.Contains(body, "<hostname>") {
		// Extract hostname
		re := regexp.MustCompile(`<hostname>([^<]+)</hostname>`)
		matches := re.FindStringSubmatch(body)
		if len(matches) > 1 {
			session.Device.SetHostname(matches[1])
			s.logger.Infof("Session %d changed hostname to %s", session.ID, matches[1])
		}
	}

	// Handle interface configuration
	if strings.Contains(body, "<interface>") {
		s.handleInterfaceConfig(session, body)
	}

	// Handle routing configuration
	if strings.Contains(body, "<routing>") || strings.Contains(body, "<static>") {
		s.handleRoutingConfig(session, body)
	}

	return "<ok/>"
}

// handleCopyConfig implements the <copy-config> operation
func (s *Server) handleCopyConfig(session *Session, body string) string {
	if session.Device == nil {
		return `<rpc-error>
    <error-type>application</error-type>
    <error-tag>operation-failed</error-tag>
    <error-severity>error</error-severity>
    <error-message>No device associated with session</error-message>
  </rpc-error>`
	}

	// Determine source and target
	if strings.Contains(body, "<source><running/>") && strings.Contains(body, "<target><startup/>") {
		session.Device.StartupConfig.CopyFrom(session.Device.RunningConfig)
		s.logger.Infof("Session %d copied running to startup", session.ID)
	} else if strings.Contains(body, "<source><candidate/>") && strings.Contains(body, "<target><running/>") {
		session.Device.RunningConfig.CopyFrom(session.Device.CandidateConfig)
		s.logger.Infof("Session %d copied candidate to running", session.ID)
	}

	return "<ok/>"
}

// handleDeleteConfig implements the <delete-config> operation
func (s *Server) handleDeleteConfig(session *Session, body string) string {
	if strings.Contains(body, "<startup/>") {
		if session.Device != nil {
			session.Device.StartupConfig = device.NewDataStore("startup")
			s.logger.Infof("Session %d deleted startup config", session.ID)
		}
		return "<ok/>"
	}

	return `<rpc-error>
    <error-type>protocol</error-type>
    <error-tag>operation-failed</error-tag>
    <error-severity>error</error-severity>
    <error-message>Cannot delete running or candidate configuration</error-message>
  </rpc-error>`
}

// handleLock implements the <lock> operation
func (s *Server) handleLock(session *Session, body string) string {
	target := "running"
	if strings.Contains(body, "<candidate/>") {
		target = "candidate"
	}

	s.sessionsMu.Lock()
	defer s.sessionsMu.Unlock()

	// Check if already locked by another session
	for _, sess := range s.sessions {
		if sess.ID != session.ID && sess.Locked && sess.LockedStore == target {
			return fmt.Sprintf(`<rpc-error>
    <error-type>protocol</error-type>
    <error-tag>lock-denied</error-tag>
    <error-severity>error</error-severity>
    <error-message>Lock failed: %s datastore is locked by session %d</error-message>
  </rpc-error>`, target, sess.ID)
		}
	}

	session.Locked = true
	session.LockedStore = target
	s.logger.Infof("Session %d locked %s datastore", session.ID, target)

	return "<ok/>"
}

// handleUnlock implements the <unlock> operation
func (s *Server) handleUnlock(session *Session, body string) string {
	target := "running"
	if strings.Contains(body, "<candidate/>") {
		target = "candidate"
	}

	if !session.Locked || session.LockedStore != target {
		return `<rpc-error>
    <error-type>protocol</error-type>
    <error-tag>operation-failed</error-tag>
    <error-severity>error</error-severity>
    <error-message>Unlock failed: datastore is not locked by this session</error-message>
  </rpc-error>`
	}

	session.Locked = false
	session.LockedStore = ""
	s.logger.Infof("Session %d unlocked %s datastore", session.ID, target)

	return "<ok/>"
}

// handleCommit implements the <commit> operation
func (s *Server) handleCommit(session *Session, body string) string {
	if session.Device == nil {
		return "<ok/>"
	}

	session.Device.RunningConfig.CopyFrom(session.Device.CandidateConfig)
	s.logger.Infof("Session %d committed candidate to running", session.ID)

	return "<ok/>"
}

// handleDiscardChanges implements the <discard-changes> operation
func (s *Server) handleDiscardChanges(session *Session, body string) string {
	if session.Device == nil {
		return "<ok/>"
	}

	session.Device.CandidateConfig.CopyFrom(session.Device.RunningConfig)
	s.logger.Infof("Session %d discarded candidate changes", session.ID)

	return "<ok/>"
}

// handleValidate implements the <validate> operation
func (s *Server) handleValidate(session *Session, body string) string {
	// In a real implementation, this would validate against YANG models
	return "<ok/>"
}

// handleKillSession implements the <kill-session> operation
func (s *Server) handleKillSession(session *Session, body string) string {
	re := regexp.MustCompile(`<session-id>(\d+)</session-id>`)
	matches := re.FindStringSubmatch(body)
	if len(matches) < 2 {
		return `<rpc-error>
    <error-type>protocol</error-type>
    <error-tag>missing-element</error-tag>
    <error-severity>error</error-severity>
    <error-message>Missing session-id</error-message>
  </rpc-error>`
	}

	// Kill the specified session
	var targetID int
	fmt.Sscanf(matches[1], "%d", &targetID)

	s.sessionsMu.Lock()
	if targetSession, ok := s.sessions[targetID]; ok {
		targetSession.Conn.Close()
		delete(s.sessions, targetID)
		s.logger.Infof("Session %d killed session %d", session.ID, targetID)
	}
	s.sessionsMu.Unlock()

	return "<ok/>"
}

// handleCreateSubscription implements notification subscription
func (s *Server) handleCreateSubscription(session *Session, body string) string {
	s.logger.Infof("Session %d created notification subscription", session.ID)
	return "<ok/>"
}

func (s *Server) extractFilter(body string) string {
	re := regexp.MustCompile(`<filter[^>]*>(.*?)</filter>`)
	matches := re.FindStringSubmatch(body)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

func (s *Server) buildStateData(dev *device.Device, filter string) string {
	data := `<data xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">`

	// System state
	data += fmt.Sprintf(`
  <system-state xmlns="urn:ietf:params:xml:ns:yang:ietf-system">
    <platform>
      <os-name>NetworkOS</os-name>
      <os-release>%s</os-release>
      <machine>%s</machine>
    </platform>
    <clock>
      <current-datetime>%s</current-datetime>
      <boot-datetime>%s</boot-datetime>
    </clock>
  </system-state>`, dev.SoftwareVersion, dev.Model,
		time.Now().Format(time.RFC3339), dev.BootTime.Format(time.RFC3339))

	// Interfaces state
	data += `
  <interfaces-state xmlns="urn:ietf:params:xml:ns:yang:ietf-interfaces">`

	for _, iface := range dev.GetAllInterfaces() {
		data += fmt.Sprintf(`
    <interface>
      <name>%s</name>
      <type xmlns:ianaift="urn:ietf:params:xml:ns:yang:iana-if-type">ianaift:%s</type>
      <admin-status>%s</admin-status>
      <oper-status>%s</oper-status>
      <if-index>%d</if-index>
      <phys-address>%s</phys-address>
      <speed>%d</speed>`, iface.Name, iface.Type, iface.AdminState, iface.OperState,
			1, iface.MacAddress, iface.Speed)

		if iface.Stats != nil {
			data += fmt.Sprintf(`
      <statistics>
        <discontinuity-time>%s</discontinuity-time>
        <in-octets>%d</in-octets>
        <in-unicast-pkts>%d</in-unicast-pkts>
        <in-broadcast-pkts>%d</in-broadcast-pkts>
        <in-multicast-pkts>%d</in-multicast-pkts>
        <in-discards>%d</in-discards>
        <in-errors>%d</in-errors>
        <out-octets>%d</out-octets>
        <out-unicast-pkts>%d</out-unicast-pkts>
        <out-broadcast-pkts>%d</out-broadcast-pkts>
        <out-multicast-pkts>%d</out-multicast-pkts>
        <out-discards>%d</out-discards>
        <out-errors>%d</out-errors>
      </statistics>`, iface.Stats.LastClear.Format(time.RFC3339),
				iface.Stats.InOctets, iface.Stats.InUnicastPkts,
				iface.Stats.InBroadcastPkts, iface.Stats.InMulticastPkts,
				iface.Stats.InDiscards, iface.Stats.InErrors,
				iface.Stats.OutOctets, iface.Stats.OutUnicastPkts,
				iface.Stats.OutBroadcastPkts, iface.Stats.OutMulticastPkts,
				iface.Stats.OutDiscards, iface.Stats.OutErrors)
		}

		data += `
    </interface>`
	}

	data += `
  </interfaces-state>`
	data += `
</data>`

	return data
}

func (s *Server) buildConfigData(dev *device.Device, source string, filter string) string {
	data := `<data xmlns="urn:ietf:params:xml:ns:netconf:base:1.0">`

	// System configuration
	data += fmt.Sprintf(`
  <system xmlns="urn:ietf:params:xml:ns:yang:ietf-system">
    <hostname>%s</hostname>
    <clock>
      <timezone-utc-offset>0</timezone-utc-offset>
    </clock>
  </system>`, dev.Hostname)

	// Interfaces configuration
	data += `
  <interfaces xmlns="urn:ietf:params:xml:ns:yang:ietf-interfaces">`

	for _, iface := range dev.GetAllInterfaces() {
		data += fmt.Sprintf(`
    <interface>
      <name>%s</name>
      <description>%s</description>
      <type xmlns:ianaift="urn:ietf:params:xml:ns:yang:iana-if-type">ianaift:%s</type>
      <enabled>%t</enabled>`, iface.Name, iface.Description, iface.Type, iface.Enabled)

		if iface.IPv4Address != "" {
			data += fmt.Sprintf(`
      <ipv4 xmlns="urn:ietf:params:xml:ns:yang:ietf-ip">
        <address>
          <ip>%s</ip>
          <netmask>%s</netmask>
        </address>
      </ipv4>`, iface.IPv4Address, iface.IPv4Mask)
		}

		data += `
    </interface>`
	}

	data += `
  </interfaces>`

	// Routing configuration
	if len(dev.GetAllRoutes()) > 0 {
		data += `
  <routing xmlns="urn:ietf:params:xml:ns:yang:ietf-routing">
    <routing-instance>
      <name>default</name>
      <routing-protocols>
        <routing-protocol>
          <name>static</name>
          <static-routes>`

		for _, route := range dev.GetAllRoutes() {
			if route.Protocol == "static" {
				data += fmt.Sprintf(`
            <ipv4 xmlns="urn:ietf:params:xml:ns:yang:ietf-ipv4-unicast-routing">
              <route>
                <destination-prefix>%s</destination-prefix>
                <next-hop>
                  <next-hop-address>%s</next-hop-address>
                </next-hop>
              </route>
            </ipv4>`, route.Prefix, route.NextHop)
			}
		}

		data += `
          </static-routes>
        </routing-protocol>
      </routing-protocols>
    </routing-instance>
  </routing>`
	}

	data += `
</data>`

	return data
}

func (s *Server) handleInterfaceConfig(session *Session, body string) {
	// Extract interface name
	reIfName := regexp.MustCompile(`<name>([^<]+)</name>`)
	matches := reIfName.FindStringSubmatch(body)
	if len(matches) < 2 {
		return
	}
	ifName := matches[1]

	iface := session.Device.GetInterface(ifName)
	if iface == nil {
		// Create new interface
		iface = &device.Interface{
			Name:    ifName,
			Type:    "ethernetCsmacd",
			Enabled: true,
			Stats:   &device.InterfaceStats{LastClear: time.Now()},
		}
		session.Device.AddInterface(iface)
	}

	// Update description
	reDesc := regexp.MustCompile(`<description>([^<]+)</description>`)
	if descMatches := reDesc.FindStringSubmatch(body); len(descMatches) > 1 {
		iface.Description = descMatches[1]
	}

	// Update enabled state
	if strings.Contains(body, "<enabled>true</enabled>") {
		iface.Enabled = true
		iface.AdminState = "up"
	} else if strings.Contains(body, "<enabled>false</enabled>") {
		iface.Enabled = false
		iface.AdminState = "down"
	}

	// Update IP address
	reIP := regexp.MustCompile(`<ip>([^<]+)</ip>`)
	if ipMatches := reIP.FindStringSubmatch(body); len(ipMatches) > 1 {
		iface.IPv4Address = ipMatches[1]
	}

	reMask := regexp.MustCompile(`<netmask>([^<]+)</netmask>`)
	if maskMatches := reMask.FindStringSubmatch(body); len(maskMatches) > 1 {
		iface.IPv4Mask = maskMatches[1]
	}

	s.logger.Infof("Session %d configured interface %s", session.ID, ifName)
}

func (s *Server) handleRoutingConfig(session *Session, body string) {
	// Extract route information
	rePrefix := regexp.MustCompile(`<destination-prefix>([^<]+)</destination-prefix>`)
	reNextHop := regexp.MustCompile(`<next-hop-address>([^<]+)</next-hop-address>`)

	prefixMatches := rePrefix.FindStringSubmatch(body)
	nextHopMatches := reNextHop.FindStringSubmatch(body)

	if len(prefixMatches) > 1 && len(nextHopMatches) > 1 {
		route := &device.Route{
			Prefix:     prefixMatches[1],
			NextHop:    nextHopMatches[1],
			Protocol:   "static",
			Metric:     1,
			Preference: 1,
			Active:     true,
		}
		session.Device.AddRoute(route)
		s.logger.Infof("Session %d added route %s via %s", session.ID, route.Prefix, route.NextHop)
	}
}

func (s *Server) GetSessionCount() int {
	s.sessionsMu.RLock()
	defer s.sessionsMu.RUnlock()
	return len(s.sessions)
}

func (s *Server) GetPort() int {
	return s.port
}
