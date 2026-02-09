package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/device-sim/api/rest"
	"github.com/device-sim/internal/protocol/netconf"
	"github.com/device-sim/internal/protocol/gnmi"
	"github.com/device-sim/internal/protocol/snmp"
	"github.com/device-sim/internal/behavior"
	"github.com/device-sim/internal/device"
	"github.com/gorilla/mux"
	"github.com/sirupsen/logrus"
)

// Command-line Parameters
var (
	deviceType  = flag.String("type", "", "Device type (router, switch, firewall, olt, onu) - Required")
	deviceName  = flag.String("name", "", "Device name - Required")
	vendor      = flag.String("vendor", "generic", "Device vendor")
	model       = flag.String("model", "", "Device model")
	netconfPort = flag.Int("netconf-port", 830, "NETCONF server port")
	snmpPort    = flag.Int("snmp-port", 161, "SNMP server port")
	gnmiPort    = flag.Int("gnmi-port", 57400, "gNMI server port")
	restPort    = flag.Int("rest-port", 8080, "REST API server port")
	logLevel    = flag.String("log-level", "info", "Log level (debug, info, warn, error)")
)

func main() {
	// Parse command-line flags
	flag.Parse()

	// Initialize logger
	logger := logrus.New()
	logger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp:   true,
		TimestampFormat: "2006-01-02 15:04:05",
	})

	level, err := logrus.ParseLevel(*logLevel)
	if err != nil {
		level = logrus.InfoLevel
	}
	logger.SetLevel(level)

	logger.Info("===========================================")
	logger.Info("|    Network Device Simulator Starting    |")
	logger.Info("===========================================")

	// Create context for graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Create device factory
	factory := device.NewDeviceFactory()

	// Create device
	dev := createDevice(factory, logger)
	if dev == nil {
		logger.Fatal("Failed to create device")
	}
	logger.Infof("Created device: %s (Type: %s, Vendor: %s, Model: %s)", dev.Name, dev.Type, dev.Vendor, dev.Model)

	// Start telemetry and alarm simulations
	telemetrySim := behavior.NewTelemetrySim(dev)
	telemetrySim.Start(ctx)

	alarmSim := behavior.NewAlarmSimulator(dev)
	alarmSim.Start(ctx)

	// Start protocol servers
	// NETCONF Server
	netconfServer := netconf.NewServer(*netconfPort, dev)
	go func() {
		logger.Infof("Starting NETCONF server on port %d", *netconfPort)
		if err := netconfServer.Start(ctx); err != nil {
			logger.Errorf("NETCONF server error: %v", err)
		}
	}()

	// SNMP Server
	snmpServer := snmp.NewServer(*snmpPort, dev)
	go func() {
		logger.Infof("Starting SNMP server on port %d", *snmpPort)
		if err := snmpServer.Start(ctx); err != nil {
			logger.Errorf("SNMP server error: %v", err)
		}
	}()

	// gNMI Server
	gnmiServer := gnmi.NewServer(*gnmiPort, dev)
	go func() {
		logger.Infof("Starting gNMI server on port %d", *gnmiPort)
		if err := gnmiServer.Start(ctx); err != nil {
			logger.Errorf("gNMI server error: %v", err)
		}
	}()


	// REST API Server (for this single device)
	restAPI := rest.NewAPI(dev)
	router := mux.NewRouter()
	restAPI.RegisterRoutes(router)
	httpServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", *restPort),
		Handler: router,
	}
	go func() {
		logger.Infof("Starting REST API server on port %d", *restPort)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Errorf("REST API server error: %v", err)
		}
	}()

	// Wait for all servers to start
	time.Sleep(500 * time.Millisecond)

	// Print server status
	printServerStatus(logger, *netconfPort, *snmpPort, *gnmiPort, *restPort)

	// Wait for shutdown signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	<-sigChan
	logger.Info("Shutdown signal received, stopping servers...")

	// Stop simulators
	telemetrySim.Stop()
	alarmSim.Stop()

	// Stop servers
	netconfServer.Stop()
	snmpServer.Stop()
	gnmiServer.Stop()

	// Shutdown HTTP server
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	httpServer.Shutdown(shutdownCtx)

	logger.Info("All servers stopped. Goodbye!")
}

func createDevice(factory *device.DeviceFactory, logger *logrus.Logger) *device.Device {
	var dev *device.Device
	var err error

	switch *deviceType {
	case "router":
		dev, err = factory.CreateRouter(*deviceName)
	case "switch":
		dev, err = factory.CreateSwitch(*deviceName)
	case "firewall":
		dev, err = factory.CreateFirewall(*deviceName)
	case "olt":
		dev, err = factory.CreateOLT(*deviceName)
	case "onu":
		dev, err = factory.CreateONU(*deviceName)
	default:
		logger.Fatalf("Unknown device type: %s. Supported: router, switch, firewall, olt, onu", *deviceType)
	}

	if err != nil {
		logger.Fatalf("Failed to create device: %v", err)
	}

	if *vendor != "" && *vendor != "generic" {
		dev.Vendor = *vendor
	}

	if *model != "" {
		dev.Model = *model
	}

	return dev
}

func printServerStatus(logger *logrus.Logger, netconfPort, snmpPort, gnmiPort, restPort int) {
	hostname, _ := os.Hostname()

	// Get local IP
	localIP := getLocalIP()

	logger.Info("===========================================")
	logger.Info("    Network Device Simulator Running")
	logger.Info("===========================================")
	logger.Infof("Hostname: %s", hostname)
	logger.Infof("Local IP: %s", localIP)
	logger.Info("")
	logger.Info("Protocol Endpoints:")
	logger.Infof("  NETCONF:  ssh://%s:%d", localIP, netconfPort)
	logger.Infof("  SNMP:     udp://%s:%d", localIP, snmpPort)
	logger.Infof("  gNMI:     grpc://%s:%d", localIP, gnmiPort)
	logger.Infof("  REST API: http://%s:%d", localIP, restPort)
	logger.Info("")
	logger.Info("Example commands:")
	logger.Infof("  NETCONF:  ssh -p %d admin@%s", netconfPort, localIP)
	logger.Infof("  SNMP:     snmpwalk -v2c -c public %s:%d", localIP, snmpPort)
	logger.Infof("  REST:     curl http://%s:%d/api/v1/health", localIP, restPort)
	logger.Info("")
	logger.Info("Press Ctrl+C to shutdown")
	logger.Info("===========================================")
}

func getLocalIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "localhost"
	}

	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() {
			if ipnet.IP.To4() != nil {
				return ipnet.IP.String()
			}
		}
	}

	return "localhost"
}

func init() {
	// Set usage message
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Network Device Simulator (Container Mode)\n\n")
		fmt.Fprintf(os.Stderr, "Each container runs a single simulated network device.\n")
		fmt.Fprintf(os.Stderr, "Managed by Device Manager via Docker API.\n\n")
		fmt.Fprintf(os.Stderr, "Usage:\n")
		fmt.Fprintf(os.Stderr, "  %s -type <device_type> -name <device_name> [options]\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "Required:\n")
		fmt.Fprintf(os.Stderr, "  -type    Device type (router, switch, firewall, olt, onu)\n")
		fmt.Fprintf(os.Stderr, "  -name    Device name (unique identifier)\n\n")
		fmt.Fprintf(os.Stderr, "Options:\n")
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, "\nDevice Types:\n")
		fmt.Fprintf(os.Stderr, "  router    - L3 routing device (Cisco, Juniper, Nokia, Huawei)\n")
		fmt.Fprintf(os.Stderr, "  switch    - L2 switching device (Cisco, Arista, Juniper)\n")
		fmt.Fprintf(os.Stderr, "  firewall  - Security device (Palo Alto, Fortinet, Cisco)\n")
		fmt.Fprintf(os.Stderr, "  olt       - Optical Line Terminal (Nokia, Huawei, ZTE)\n")
		fmt.Fprintf(os.Stderr, "  onu       - Optical Network Unit (Nokia, Huawei, ZTE)\n")
		fmt.Fprintf(os.Stderr, "\nExamples:\n")
		fmt.Fprintf(os.Stderr, "  # Start a Cisco router\n")
		fmt.Fprintf(os.Stderr, "  %s -type router -name core-rtr-01 -vendor cisco -model ISR4451\n\n", os.Args[0])
		fmt.Fprintf(os.Stderr, "  # Start a Juniper switch with custom ports\n")
		fmt.Fprintf(os.Stderr, "  %s -type switch -name sw-01 -vendor juniper -netconf-port 2022\n\n", os.Args[0])
	}
}
