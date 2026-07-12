package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"codeberg.org/flmp/sysmanager/internal/daemon"
	"codeberg.org/flmp/sysmanager/libsyscore/log"
)

func main() {
	systemBus := flag.Bool("system-bus", false, "Connect to system bus instead of session bus")
	simulate := flag.Bool("simulate", false, "Enable simulation mode for all backends (for testing)")
	logLevel := flag.String("log-level", "info", "Log level: error, warn, info, debug, trace")
	flag.Parse()

	log.Init(log.LevelFromName(*logLevel))

	mode := daemon.BusModeSession
	if *systemBus || os.Geteuid() == 0 {
		mode = daemon.BusModeSystem
	}

	if os.Geteuid() == 0 && !*systemBus {
		log.Info("running as root; using system bus (override with --system-bus=false)")
	}

	d, err := daemon.NewWithOptions(mode, *simulate)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sysmgr: %v\n", err)
		os.Exit(1)
	}

	if err := d.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "sysmgr: %v\n", err)
		os.Exit(1)
	}
	defer d.Stop()

	log.Info("sysmgr running", "pid", os.Getpid())
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	log.Info("sysmgr shutting down")
}
