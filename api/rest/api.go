package rest

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/device-sim/internal/device"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

type API struct {
	device *device.Device
	logger *logrus.Logger
}

func NewAPI(device *device.Device) *API {
	return &API{
		device: device,
		logger: logrus.New(),
	}
}

func (api *API) RegisterRoutes(router *mux.Router) {
	// Health check
	router.HandleFunc("/health", api.HealthCheck).Methods("GET")
	router.HandleFunc("/api/v1/health", api.HealthCheck).Methods("GET")
	// Device info and configuration
	router.HandleFunc("/api/v1/device", api.GetDevice).Methods("GET")
	// Device state and telemetry
	router.HandleFunc("/api/v1/device/state", api.GetDeviceState).Methods("GET")
	router.HandleFunc("/api/v1/device/state", api.UpdateDeviceState).Methods("PATCH")
	router.HandleFunc("/api/v1/device/telemetry", api.GetDeviceTelemetry).Methods("GET")
	// Interfaces
	router.HandleFunc("/api/v1/device/interfaces", api.GetInterfaces).Methods("GET")
	router.HandleFunc("/api/v1/device/interfaces/{name}", api.GetInterface).Methods("GET")
	router.HandleFunc("/api/v1/device/interfaces/{name}", api.UpdateInterface).Methods("PATCH")
	// Routing
	router.HandleFunc("/api/v1/device/routes", api.GetRoutes).Methods("GET")
	router.HandleFunc("/api/v1/device/routes", api.AddRoute).Methods("POST")
	router.HandleFunc("/api/v1/device/routes/{prefix}", api.DeleteRoute).Methods("DELETE")
	// VLANs
	router.HandleFunc("/api/v1/device/vlans", api.GetVLANs).Methods("GET")
	router.HandleFunc("/api/v1/device/vlans", api.AddVLAN).Methods("POST")
	router.HandleFunc("/api/v1/device/vlans/{id}", api.GetVLAN).Methods("GET")
	// Alarms
	router.HandleFunc("/api/v1/device/alarms", api.GetAlarms).Methods("GET")
	router.HandleFunc("/api/v1/device/alarms/{id}", api.CreateAlarm).Methods("POST")
	router.HandleFunc("/api/v1/device/alarms/{id}/clear", api.ClearAlarm).Methods("DELETE")
	// Actions
	router.HandleFunc("/api/v1/device/reboot", api.RebootDevice).Methods("POST")
	router.HandleFunc("/api/v1/device/config/save", api.SaveDeviceConfig).Methods("POST")
	// Configuration datastores
	router.HandleFunc("/api/v1/device/config/running", api.GetRunningConfig).Methods("GET")
	router.HandleFunc("/api/v1/device/config/startup", api.GetStartupConfig).Methods("GET")
}

func (api *API) HealthCheck(w http.ResponseWriter, r *http.Request) {
	status := "healthy"
	if api.device == nil {
		status = "no device"
	}
	api.writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":    status,
		"timestamp": time.Now().Format(time.RFC3339),
	})
}

func (api *API) GetDevice(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "No device in this container")
		return
	}

	jsonData, _ := dev.ToJSON()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(jsonData)
}

func (api *API) GetVLANs(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	vlans := make([]map[string]interface{}, 0)
	for id, vlan := range dev.VLANs {
		vlans = append(vlans, map[string]interface{}{
			"id":     id,
			"name":   vlan.Name,
			"status": vlan.Status,
		})
	}

	api.writeJSON(w, http.StatusOK, vlans)
}

func (api *API) GetDeviceState(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	api.writeJSON(w, http.StatusOK, map[string]interface{}{
		"id":          dev.ID,
		"hostname":    dev.Hostname,
		"admin_state": dev.AdminState,
		"oper_state":  dev.OperState,
		"uptime":      dev.Uptime,
		"boot_time":   dev.BootTime.Format(time.RFC3339),
	})
}

func (api *API) UpdateDeviceState(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	var req struct {
		AdminState string `json:"admin_state"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		api.writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.AdminState != "" {
		dev.AdminState = device.AdminState(req.AdminState)
		if dev.AdminState == device.AdminStateDisable {
			dev.OperState = device.OperStateDown
		} else {
			dev.OperState = device.OperStateUp
		}
	}

	api.writeJSON(w, http.StatusOK, map[string]interface{}{
		"admin_state": dev.AdminState,
		"oper_state":  dev.OperState,
	})
}

func (api *API) GetDeviceTelemetry(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	memoryUsage := float64(0)
	if dev.MemoryTotal > 0 {
		memoryUsage = float64(dev.MemoryUsage) / float64(dev.MemoryTotal) * 100
	}

	api.writeJSON(w, http.StatusOK, map[string]interface{}{
		"cpu_usage":    dev.CPUUsage,
		"memory_total": dev.MemoryTotal,
		"memory_used":  dev.MemoryUsage,
		"memory_usage": memoryUsage,
		"temperature":  dev.Temperature,
		"uptime":       dev.Uptime,
		"timestamp":    time.Now().Format(time.RFC3339),
	})
}

func (api *API) GetInterfaces(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	interfaces := make([]map[string]interface{}, 0)
	for _, iface := range dev.GetAllInterfaces() {
		interfaces = append(interfaces, api.interfaceToMap(iface))
	}

	api.writeJSON(w, http.StatusOK, interfaces)
}

func (api *API) GetInterface(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	vars := mux.Vars(r)
	ifname := vars["ifname"]

	iface := dev.GetInterface(ifname)
	if iface == nil {
		api.writeError(w, http.StatusNotFound, "Interface not found")
		return
	}

	api.writeJSON(w, http.StatusOK, api.interfaceToMap(iface))
}

func (api *API) UpdateInterface(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	vars := mux.Vars(r)
	ifname := vars["ifname"]

	iface := dev.GetInterface(ifname)
	if iface == nil {
		api.writeError(w, http.StatusNotFound, "Interface not found")
		return
	}

	var req struct {
		Description string `json:"description"`
		Enabled     *bool  `json:"enabled"`
		IPv4Address string `json:"ipv4_address"`
		IPv4Mask    string `json:"ipv4_mask"`
		MTU         int    `json:"mtu"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		api.writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Description != "" {
		iface.Description = req.Description
	}
	if req.Enabled != nil {
		iface.Enabled = *req.Enabled
		if iface.Enabled {
			iface.AdminState = "up"
			iface.OperState = "up"
		} else {
			iface.AdminState = "down"
			iface.OperState = "down"
		}
	}
	if req.IPv4Address != "" {
		iface.IPv4Address = req.IPv4Address
	}
	if req.IPv4Mask != "" {
		iface.IPv4Mask = req.IPv4Mask
	}
	if req.MTU > 0 {
		iface.MTU = req.MTU
	}

	api.logger.Infof("Updated interface %s", ifname)
	api.writeJSON(w, http.StatusOK, api.interfaceToMap(iface))
}

func (api *API) GetRoutes(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	routes := make([]map[string]interface{}, 0)
	for _, route := range dev.GetAllRoutes() {
		routes = append(routes, map[string]interface{}{
			"prefix":     route.Prefix,
			"next_hop":   route.NextHop,
			"interface":  route.Interface,
			"metric":     route.Metric,
			"protocol":   route.Protocol,
			"preference": route.Preference,
			"active":     route.Active,
		})
	}

	api.writeJSON(w, http.StatusOK, routes)
}

func (api *API) AddRoute(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	var req struct {
		Prefix    string `json:"prefix"`
		NextHop   string `json:"next_hop"`
		Interface string `json:"interface"`
		Metric    int    `json:"metric"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		api.writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Prefix == "" || req.NextHop == "" {
		api.writeError(w, http.StatusBadRequest, "Prefix and next_hop are required")
		return
	}

	route := &device.Route{
		Prefix:    req.Prefix,
		NextHop:   req.NextHop,
		Interface: req.Interface,
		Metric:    req.Metric,
		Protocol:  "static",
		Active:    true,
	}

	dev.AddRoute(route)
	api.logger.Infof("Added route %s via %s", route.Prefix, route.NextHop)

	api.writeJSON(w, http.StatusCreated, route)
}

func (api *API) DeleteRoute(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	vars := mux.Vars(r)
	prefix := vars["prefix"]

	dev.RemoveRoute(prefix)
	api.logger.Infof("Deleted route %s", prefix)

	w.WriteHeader(http.StatusNoContent)
}

func (api *API) AddVLAN(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	var vlan device.VLAN
	if err := json.NewDecoder(r.Body).Decode(&vlan); err != nil {
		api.writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if vlan.ID == 0 {
		api.writeError(w, http.StatusBadRequest, "VLAN ID is required")
		return
	}

	if vlan.Status == "" {
		vlan.Status = "active"
	}

	dev.AddVLAN(&vlan)
	api.logger.Infof("Added VLAN %d", vlan.ID)

	api.writeJSON(w, http.StatusCreated, vlan)
}

func (api *API) GetVLAN(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	vars := mux.Vars(r)
	vlanIDStr := vars["vlanid"]

	vlanID, _ := strconv.Atoi(vlanIDStr)
	vlan := dev.GetVLAN(vlanID)
	if vlan == nil {
		api.writeError(w, http.StatusNotFound, "VLAN not found")
		return
	}

	api.writeJSON(w, http.StatusOK, vlan)
}

func (api *API) GetAlarms(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	activeOnly := r.URL.Query().Get("active") == "true"

	alarms := make([]map[string]interface{}, 0)
	for _, alarm := range dev.Alarms {
		if !activeOnly || alarm.Active {
			alarms = append(alarms, map[string]interface{}{
				"id":          alarm.ID,
				"type":        alarm.Type,
				"severity":    alarm.Severity,
				"source":      alarm.Source,
				"description": alarm.Description,
				"raised_at":   alarm.RaisedAt.Format(time.RFC3339),
				"active":      alarm.Active,
			})
		}
	}

	api.writeJSON(w, http.StatusOK, alarms)
}

func (api *API) CreateAlarm(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	var alarm device.Alarm
	if err := json.NewDecoder(r.Body).Decode(&alarm); err != nil {
		api.writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	alarm.ID = time.Now().Format("20060102150405") + "-" + alarm.Type
	alarm.RaisedAt = time.Now()
	alarm.Active = true

	dev.AddAlarm(&alarm)
	api.logger.Infof("Created alarm %s", alarm.ID)

	api.writeJSON(w, http.StatusCreated, alarm)
}

func (api *API) ClearAlarm(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	vars := mux.Vars(r)
	alarmID := vars["alarmid"]

	dev.ClearAlarm(alarmID)
	api.logger.Infof("Cleared alarm %s", alarmID)

	w.WriteHeader(http.StatusNoContent)
}

func (api *API) RebootDevice(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	api.logger.Infof("Rebooting device %s", dev.Hostname)

	go func() {
		dev.Reboot()
		time.Sleep(3 * time.Second) // Simulate reboot delay
		dev.BringUp()
	}()

	api.writeJSON(w, http.StatusAccepted, map[string]string{
		"message": "Device reboot initiated",
	})
}

func (api *API) SaveDeviceConfig(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	dev.StartupConfig.CopyFrom(dev.RunningConfig)
	api.logger.Infof("Saved running config to startup")

	api.writeJSON(w, http.StatusOK, map[string]string{
		"message": "Configuration saved",
	})
}

func (api *API) GetRunningConfig(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(dev.GetRunningConfig()))
}

// GetStartupConfig returns startup configuration
func (api *API) GetStartupConfig(w http.ResponseWriter, r *http.Request) {
	dev := api.device
	if dev == nil {
		api.writeError(w, http.StatusNotFound, "Device not found")
		return
	}

	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(dev.GetRunningConfig()))
}

// Helper
func (api *API) interfaceToMap(iface *device.Interface) map[string]interface{} {
	ifData := map[string]interface{}{
		"name":         iface.Name,
		"description":  iface.Description,
		"type":         iface.Type,
		"enabled":      iface.Enabled,
		"admin_status": iface.AdminState,
		"oper_status":  iface.OperState,
		"mac_address":  iface.MacAddress,
		"mtu":          iface.MTU,
		"speed":        iface.Speed,
	}

	if iface.IPv4Address != "" {
		ifData["ipv4_address"] = iface.IPv4Address
		ifData["ipv4_mask"] = iface.IPv4Mask
	}

	if iface.Stats != nil {
		ifData["statistics"] = map[string]interface{}{
			"in_octets":   iface.Stats.InOctets,
			"out_octets":  iface.Stats.OutOctets,
			"in_packets":  iface.Stats.InPackets,
			"out_packets": iface.Stats.OutPackets,
			"in_errors":   iface.Stats.InErrors,
			"out_errors":  iface.Stats.OutErrors,
		}
	}

	return ifData
}

func (api *API) writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (api *API) writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": message})
}
