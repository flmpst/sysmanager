package commands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"
)

func handleContainerList(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	if err := dbusCall(obj, "ListContainers").Store(&raw); err != nil {
		Fatal("error: %v", err)
	}
	var cts []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Image   string `json:"image"`
		Status  string `json:"status"`
		State   string `json:"state"`
		Runtime string `json:"runtime"`
	}
	if err := json.Unmarshal([]byte(raw), &cts); err != nil {
		Fatal("error: %v", err)
	}
	if len(cts) == 0 {
		fmt.Println("  no containers")
		return
	}
	fmt.Printf("  %-14s %-20s %-32s %-10s %s\n", "ID", "NAME", "IMAGE", "STATE", "RUNTIME")
	fmt.Println("  " + strings.Repeat("─", 84))
	for _, c := range cts {
		fmt.Printf("  %-14s %-20s %-32s %-10s %s\n", c.ID, c.Name, c.Image, c.State, c.Runtime)
	}
}
