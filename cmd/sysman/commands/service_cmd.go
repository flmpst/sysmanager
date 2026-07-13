package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/godbus/dbus/v5"
)

type svcEntry struct {
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	Running     bool   `json:"running"`
	Masked      bool   `json:"masked,omitempty"`
	Description string `json:"description,omitempty"`
}

func handleServiceList(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	err := obj.Call(Iface+".ListServices", 0).Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	var services []svcEntry
	if err := json.Unmarshal([]byte(raw), &services); err != nil {
		Fatal("error: %v", err)
	}
	if len(services) == 0 {
		fmt.Println("  (no services found)")
		return
	}
	for _, s := range services {
		status := "● "
		if !s.Running {
			status = "○ "
		}
		enabled := "disabled"
		if s.Enabled {
			enabled = "enabled"
		}
		if s.Masked {
			enabled = "masked"
		}
		desc := s.Description
		if desc == "" {
			desc = "—"
		}
		fmt.Fprintf(os.Stdout, "  %s %-30s %-10s %s\n", status, s.Name, enabled, desc)
	}
	fmt.Fprintf(os.Stderr, "\n  %d services\n", len(services))
}

func handleServiceStatus(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 {
		Fatal("usage: sysman service status <name>")
	}
	name := args[0]

	var raw string
	err := obj.Call(Iface+".ListServices", 0).Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	var services []svcEntry
	if err := json.Unmarshal([]byte(raw), &services); err != nil {
		Fatal("error: %v", err)
	}
	for _, s := range services {
		if s.Name != name {
			continue
		}
		fmt.Printf("  %s\n", s.Name)
		fmt.Printf("    enabled: %s\n", boolOnOff(s.Enabled))
		fmt.Printf("    running: %s\n", boolOnOff(s.Running))
		if s.Masked {
			fmt.Printf("    masked: on\n")
		}
		desc := strings.TrimSpace(s.Description)
		if desc != "" {
			fmt.Printf("    description: %s\n", desc)
		}
		return
	}
	fmt.Fprintf(os.Stderr, "service %q not found\n", name)
	os.Exit(1)
}
