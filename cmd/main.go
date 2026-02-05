package main

import (
	// "os"
	"flag"
	// "os/signal"
	// "syscall"
	// "time"

	"github.com/sirupsen/logrus"
)

var (
	logLevel = flag.String("log-level", "info", "Log level (debug, info, warn, error)")
)

func main() {
	// Initialize logger
	logger := logrus.New()
	logger.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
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
}