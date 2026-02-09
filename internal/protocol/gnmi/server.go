package gnmi

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/device-sim/internal/device"
	"github.com/sirupsen/logrus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

type Server struct {
	port          int
	grpcServer    *grpc.Server
	device        *device.Device
	logger        *logrus.Logger
	running       bool
	subscriptions map[string]*Subscription
	subMu         sync.RWMutex
	tlsEnabled    bool
	certFile      string
	keyFile       string
}

type Subscription struct {
	ID             string
	Paths          []string
	Mode           string // STREAM, ONCE, POLL
	SampleInterval time.Duration
	Device         *device.Device
	Updates        chan *Update
	Done           chan struct{}
}

type Update struct {
	Timestamp int64
	Path      string
	Value     interface{}
}

type Path struct {
	Origin string
	Elem   []PathElem
	Target string
}

type PathElem struct {
	Name string
	Key  map[string]string
}

func NewServer(port int, dev *device.Device) *Server {
	return &Server{
		port:          port,
		device:        dev,
		logger:        logrus.New(),
		subscriptions: make(map[string]*Subscription),
	}
}

func (s *Server) SetTLS(certFile, keyFile string) {
	s.tlsEnabled = true
	s.certFile = certFile
	s.keyFile = keyFile
}

func (s *Server) Start(ctx context.Context) error {
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", s.port))
	if err != nil {
		return fmt.Errorf("failed to start gNMI server: %v", err)
	}

	var opts []grpc.ServerOption

	if s.tlsEnabled {
		creds, err := credentials.NewServerTLSFromFile(s.certFile, s.keyFile)
		if err != nil {
			return fmt.Errorf("failed to load TLS credentials: %v", err)
		}
		opts = append(opts, grpc.Creds(creds))
	}

	s.grpcServer = grpc.NewServer(opts...)
	s.running = true

	// Register gNMI service
	RegisterGNMIServer(s.grpcServer, s)

	s.logger.Infof("gNMI server started on port %d (TLS: %v)", s.port, s.tlsEnabled)

	go func() {
		if err := s.grpcServer.Serve(listener); err != nil {
			if s.running {
				s.logger.Errorf("gNMI server error: %v", err)
			}
		}
	}()

	return nil
}

func (s *Server) Stop() error {
	s.running = false

	// Cancel all subscriptions
	s.subMu.Lock()
	for _, sub := range s.subscriptions {
		close(sub.Done)
	}
	s.subscriptions = make(map[string]*Subscription)
	s.subMu.Unlock()

	if s.grpcServer != nil {
		s.grpcServer.GracefulStop()
	}

	return nil
}

func (s *Server) Capabilities(ctx context.Context, req *CapabilityRequest) (*CapabilityResponse, error) {
	s.logger.Debug("gNMI Capabilities request received")

	return &CapabilityResponse{
		SupportedModels: []*ModelData{
			{Name: "openconfig-interfaces", Organization: "OpenConfig", Version: "2.4.3"},
			{Name: "openconfig-if-ip", Organization: "OpenConfig", Version: "3.0.0"},
			{Name: "openconfig-platform", Organization: "OpenConfig", Version: "0.12.2"},
			{Name: "openconfig-system", Organization: "OpenConfig", Version: "0.10.1"},
			{Name: "ietf-interfaces", Organization: "IETF", Version: "2018-02-20"},
			{Name: "ietf-ip", Organization: "IETF", Version: "2018-02-22"},
			{Name: "ietf-system", Organization: "IETF", Version: "2014-08-06"},
		},
		SupportedEncodings: []Encoding{EncodingJSON, EncodingJSONIETF, EncodingPROTO},
		GNMIVersion:        "0.8.0",
	}, nil
}

func (s *Server) Get(ctx context.Context, req *GetRequest) (*GetResponse, error) {
	s.logger.Debugf("gNMI Get request: %d paths", len(req.Path))

	// Use the single device for this container
	if s.device == nil {
		return nil, status.Error(codes.NotFound, "no device available")
	}
	dev := s.device

	notifications := make([]*Notification, 0)
	timestamp := time.Now().UnixNano()

	for _, path := range req.Path {
		pathStr := pathToString(path)
		s.logger.Debugf("Getting path: %s", pathStr)

		updates := s.getPathValue(dev, path, req.Type)

		notifications = append(notifications, &Notification{
			Timestamp: timestamp,
			Prefix:    path,
			Update:    updates,
		})
	}

	return &GetResponse{
		Notification: notifications,
	}, nil
}

func (s *Server) Set(ctx context.Context, req *SetRequest) (*SetResponse, error) {
	s.logger.Debugf("gNMI Set request: %d deletes, %d replaces, %d updates",
		len(req.Delete), len(req.Replace), len(req.Update))

	// Use the single device for this container
	if s.device == nil {
		return nil, status.Error(codes.NotFound, "no device available")
	}
	dev := s.device

	results := make([]*UpdateResult, 0)
	timestamp := time.Now().UnixNano()

	// Handle deletes
	for _, path := range req.Delete {
		pathStr := pathToString(path)
		s.logger.Infof("gNMI Delete: %s", pathStr)
		results = append(results, &UpdateResult{
			Path: path,
			Op:   UpdateResultOpDelete,
		})
	}

	// Handle replaces
	for _, update := range req.Replace {
		pathStr := pathToString(update.Path)
		s.setPathValue(dev, update.Path, update.Val)
		s.logger.Infof("gNMI Replace: %s", pathStr)
		results = append(results, &UpdateResult{
			Path: update.Path,
			Op:   UpdateResultOpReplace,
		})
	}

	// Handle updates
	for _, update := range req.Update {
		pathStr := pathToString(update.Path)
		s.setPathValue(dev, update.Path, update.Val)
		s.logger.Infof("gNMI Update: %s", pathStr)
		results = append(results, &UpdateResult{
			Path: update.Path,
			Op:   UpdateResultOpUpdate,
		})
	}

	return &SetResponse{
		Prefix:    req.Prefix,
		Response:  results,
		Timestamp: timestamp,
	}, nil
}

func (s *Server) Subscribe(stream GNMISubscribeServer) error {
	s.logger.Debug("gNMI Subscribe stream started")

	// Use the single device for this container
	if s.device == nil {
		return status.Error(codes.NotFound, "no device available")
	}
	dev := s.device

	// Receive subscribe request
	req, err := stream.Recv()
	if err != nil {
		return err
	}

	subReq := req.GetSubscribe()
	if subReq == nil {
		return status.Error(codes.InvalidArgument, "expected SubscribeRequest")
	}

	// Create subscription
	subID := fmt.Sprintf("sub-%d", time.Now().UnixNano())
	sub := &Subscription{
		ID:      subID,
		Paths:   make([]string, 0),
		Mode:    subReq.Mode.String(),
		Device:  dev,
		Updates: make(chan *Update, 100),
		Done:    make(chan struct{}),
	}

	for _, subPath := range subReq.Subscription {
		sub.Paths = append(sub.Paths, pathToString(subPath.Path))
		if subPath.SampleInterval > 0 {
			sub.SampleInterval = time.Duration(subPath.SampleInterval)
		} else {
			sub.SampleInterval = 10 * time.Second
		}
	}

	s.subMu.Lock()
	s.subscriptions[subID] = sub
	s.subMu.Unlock()

	defer func() {
		s.subMu.Lock()
		delete(s.subscriptions, subID)
		s.subMu.Unlock()
		close(sub.Done)
	}()

	s.logger.Infof("gNMI Subscription %s created: mode=%s, paths=%v", subID, sub.Mode, sub.Paths)

	// Send initial sync response
	if err := s.sendSyncResponse(stream, dev, subReq); err != nil {
		return err
	}

	// Start streaming updates based on mode
	switch sub.Mode {
	case "STREAM":
		return s.streamUpdates(stream, sub, subReq)
	case "ONCE":
		return nil // Already sent sync response
	case "POLL":
		return s.handlePoll(stream, sub, subReq)
	default:
		return s.streamUpdates(stream, sub, subReq)
	}
}

func (s *Server) sendSyncResponse(stream GNMISubscribeServer, dev *device.Device, subReq *SubscriptionList) error {
	timestamp := time.Now().UnixNano()

	for _, sub := range subReq.Subscription {
		updates := s.getPathValue(dev, sub.Path, GetRequestDataType_ALL)

		response := &SubscribeResponse{
			Response: &SubscribeResponseUpdate{
				Update: &Notification{
					Timestamp: timestamp,
					Prefix:    subReq.Prefix,
					Update:    updates,
				},
			},
		}

		if err := stream.Send(response); err != nil {
			return err
		}
	}

	// Send sync response
	syncResponse := &SubscribeResponse{
		Response: &SubscribeResponseSyncResponse{
			SyncResponse: true,
		},
	}
	return stream.Send(syncResponse)
}

func (s *Server) streamUpdates(stream GNMISubscribeServer, sub *Subscription, subReq *SubscriptionList) error {
	ticker := time.NewTicker(sub.SampleInterval)
	defer ticker.Stop()

	for {
		select {
		case <-sub.Done:
			return nil
		case <-ticker.C:
			timestamp := time.Now().UnixNano()

			for _, subPath := range subReq.Subscription {
				updates := s.getPathValue(sub.Device, subPath.Path, GetRequestDataType_ALL)

				response := &SubscribeResponse{
					Response: &SubscribeResponseUpdate{
						Update: &Notification{
							Timestamp: timestamp,
							Prefix:    subReq.Prefix,
							Update:    updates,
						},
					},
				}

				if err := stream.Send(response); err != nil {
					return err
				}
			}
		}
	}
}

func (s *Server) handlePoll(stream GNMISubscribeServer, sub *Subscription, subReq *SubscriptionList) error {
	for {
		select {
		case <-sub.Done:
			return nil
		default:
			req, err := stream.Recv()
			if err != nil {
				return err
			}

			if req.GetPoll() != nil {
				if err := s.sendSyncResponse(stream, sub.Device, subReq); err != nil {
					return err
				}
			}
		}
	}
}

func (s *Server) getPathValue(dev *device.Device, path *GNMIPath, dataType GetRequestDataType) []*GNMIUpdate {
	updates := make([]*GNMIUpdate, 0)
	pathStr := pathToString(path)

	// Route to appropriate handler based on path
	switch {
	case strings.HasPrefix(pathStr, "/interfaces") || strings.HasPrefix(pathStr, "/openconfig-interfaces"):
		updates = append(updates, s.getInterfacesData(dev, path)...)
	case strings.HasPrefix(pathStr, "/system") || strings.HasPrefix(pathStr, "/openconfig-system"):
		updates = append(updates, s.getSystemData(dev, path)...)
	case strings.HasPrefix(pathStr, "/platform") || strings.HasPrefix(pathStr, "/openconfig-platform"):
		updates = append(updates, s.getPlatformData(dev, path)...)
	default:
		// Return all data
		updates = append(updates, s.getInterfacesData(dev, path)...)
		updates = append(updates, s.getSystemData(dev, path)...)
		updates = append(updates, s.getPlatformData(dev, path)...)
	}

	return updates
}

func (s *Server) getInterfacesData(dev *device.Device, basePath *GNMIPath) []*GNMIUpdate {
	updates := make([]*GNMIUpdate, 0)
	interfaces := dev.GetAllInterfaces()

	for name, iface := range interfaces {
		ifaceData := map[string]interface{}{
			"name": name,
			"config": map[string]interface{}{
				"name":        iface.Name,
				"description": iface.Description,
				"enabled":     iface.Enabled,
				"type":        iface.Type,
				"mtu":         iface.MTU,
			},
			"state": map[string]interface{}{
				"name":        iface.Name,
				"description": iface.Description,
				"enabled":     iface.Enabled,
				"admin-state": iface.AdminState,
				"oper-state":  iface.OperState,
				"ifindex":     1,
				"counters": map[string]interface{}{
					"in-octets":          0,
					"in-unicast-pkts":    0,
					"in-broadcast-pkts":  0,
					"in-multicast-pkts":  0,
					"in-errors":          0,
					"in-discards":        0,
					"out-octets":         0,
					"out-unicast-pkts":   0,
					"out-broadcast-pkts": 0,
					"out-multicast-pkts": 0,
					"out-errors":         0,
					"out-discards":       0,
				},
			},
		}

		if iface.Stats != nil {
			ifaceData["state"].(map[string]interface{})["counters"] = map[string]interface{}{
				"in-octets":          iface.Stats.InOctets,
				"in-unicast-pkts":    iface.Stats.InUnicastPkts,
				"in-broadcast-pkts":  iface.Stats.InBroadcastPkts,
				"in-multicast-pkts":  iface.Stats.InMulticastPkts,
				"in-errors":          iface.Stats.InErrors,
				"in-discards":        iface.Stats.InDiscards,
				"out-octets":         iface.Stats.OutOctets,
				"out-unicast-pkts":   iface.Stats.OutUnicastPkts,
				"out-broadcast-pkts": iface.Stats.OutBroadcastPkts,
				"out-multicast-pkts": iface.Stats.OutMulticastPkts,
				"out-errors":         iface.Stats.OutErrors,
				"out-discards":       iface.Stats.OutDiscards,
			}
		}

		jsonBytes, _ := json.Marshal(ifaceData)

		updates = append(updates, &GNMIUpdate{
			Path: &GNMIPath{
				Elem: []*PathElem{
					{Name: "interfaces"},
					{Name: "interface", Key: map[string]string{"name": name}},
				},
			},
			Val: &TypedValue{
				Value: &TypedValueJsonIetfVal{JsonIetfVal: jsonBytes},
			},
		})
	}

	return updates
}

func (s *Server) getSystemData(dev *device.Device, basePath *GNMIPath) []*GNMIUpdate {
	updates := make([]*GNMIUpdate, 0)

	systemData := map[string]interface{}{
		"config": map[string]interface{}{
			"hostname":    dev.Hostname,
			"domain-name": dev.DomainName,
		},
		"state": map[string]interface{}{
			"hostname":         dev.Hostname,
			"domain-name":      dev.DomainName,
			"boot-time":        dev.BootTime.Format(time.RFC3339),
			"current-datetime": time.Now().Format(time.RFC3339),
		},
	}

	jsonBytes, _ := json.Marshal(systemData)

	updates = append(updates, &GNMIUpdate{
		Path: &GNMIPath{
			Elem: []*PathElem{{Name: "system"}},
		},
		Val: &TypedValue{
			Value: &TypedValueJsonIetfVal{JsonIetfVal: jsonBytes},
		},
	})

	return updates
}

func (s *Server) getPlatformData(dev *device.Device, basePath *GNMIPath) []*GNMIUpdate {
	updates := make([]*GNMIUpdate, 0)

	platformData := map[string]interface{}{
		"component": []map[string]interface{}{
			{
				"name": "chassis",
				"state": map[string]interface{}{
					"type":             "CHASSIS",
					"id":               dev.ID,
					"name":             dev.Name,
					"description":      fmt.Sprintf("%s %s", dev.Vendor, dev.Model),
					"mfg-name":         dev.Vendor,
					"hardware-version": dev.HardwareVersion,
					"software-version": dev.SoftwareVersion,
					"serial-no":        dev.SerialNumber,
					"temperature": map[string]interface{}{
						"instant": dev.Temperature,
					},
					"memory": map[string]interface{}{
						"available": dev.MemoryTotal - dev.MemoryUsage,
						"utilized":  dev.MemoryUsage,
					},
				},
			},
			{
				"name": "cpu0",
				"state": map[string]interface{}{
					"type": "CPU",
					"cpu": map[string]interface{}{
						"utilization": map[string]interface{}{
							"instant": dev.CPUUsage,
						},
					},
				},
			},
		},
	}

	jsonBytes, _ := json.Marshal(platformData)

	updates = append(updates, &GNMIUpdate{
		Path: &GNMIPath{
			Elem: []*PathElem{{Name: "platform"}},
		},
		Val: &TypedValue{
			Value: &TypedValueJsonIetfVal{JsonIetfVal: jsonBytes},
		},
	})

	return updates
}

func (s *Server) setPathValue(dev *device.Device, path *GNMIPath, val *TypedValue) {
	pathStr := pathToString(path)

	// Handle different paths
	switch {
	case strings.Contains(pathStr, "hostname"):
		if jsonVal := val.GetJsonIetfVal(); jsonVal != nil {
			var hostname string
			json.Unmarshal(jsonVal, &hostname)
			dev.SetHostname(hostname)
		}
	case strings.Contains(pathStr, "interface"):
		// Handle interface configuration
		s.handleInterfaceSet(dev, path, val)
	}
}

func (s *Server) handleInterfaceSet(dev *device.Device, path *GNMIPath, val *TypedValue) {
	// Extract interface name from path
	var ifName string
	for _, elem := range path.Elem {
		if elem.Name == "interface" {
			if name, ok := elem.Key["name"]; ok {
				ifName = name
				break
			}
		}
	}

	if ifName == "" {
		return
	}

	iface := dev.GetInterface(ifName)
	if iface == nil {
		return
	}

	// Apply configuration from value
	if jsonVal := val.GetJsonIetfVal(); jsonVal != nil {
		var config map[string]interface{}
		if err := json.Unmarshal(jsonVal, &config); err != nil {
			return
		}

		if enabled, ok := config["enabled"].(bool); ok {
			iface.Enabled = enabled
			if enabled {
				iface.AdminState = "up"
			} else {
				iface.AdminState = "down"
			}
		}

		if desc, ok := config["description"].(string); ok {
			iface.Description = desc
		}

		if mtu, ok := config["mtu"].(float64); ok {
			iface.MTU = int(mtu)
		}
	}
}

func pathToString(path *GNMIPath) string {
	if path == nil {
		return "/"
	}

	parts := make([]string, 0)
	for _, elem := range path.Elem {
		part := elem.Name
		if len(elem.Key) > 0 {
			keys := make([]string, 0)
			for k, v := range elem.Key {
				keys = append(keys, fmt.Sprintf("%s=%s", k, v))
			}
			part += "[" + strings.Join(keys, ",") + "]"
		}
		parts = append(parts, part)
	}

	return "/" + strings.Join(parts, "/")
}

func (s *Server) GetPort() int {
	return s.port
}

func (s *Server) GetSubscriptionCount() int {
	s.subMu.RLock()
	defer s.subMu.RUnlock()
	return len(s.subscriptions)
}
