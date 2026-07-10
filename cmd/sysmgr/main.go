package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/twlfo/sysmanager/internal/daemon"
)

func main() {
	d, err := daemon.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "sysmgr: %v\n", err)
		os.Exit(1)
	}

	if err := d.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "sysmgr: %v\n", err)
		os.Exit(1)
	}
	defer d.Stop()

	fmt.Println("sysmgr: running (Ctrl+C to stop)")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	fmt.Println("\nsysmgr: shutting down")
}
