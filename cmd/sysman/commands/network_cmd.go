package commands

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/godbus/dbus/v5"
)

type netStatus struct {
	WirelessEnabled bool `json:"wireless_enabled"`
	Devices         []struct {
		Interface string `json:"interface"`
		Type      string `json:"type"`
		State     string `json:"state"`
		Driver    string `json:"driver,omitempty"`
	} `json:"devices"`
}

func handleNetworkList(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	if err := dbusCall(obj, "NetworkStatus").Store(&raw); err != nil {
		Fatal("error: %v", err)
	}
	var st netStatus
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		Fatal("error: %v", err)
	}
	fmt.Printf("  wifi: %s\n\n", map[bool]string{true: "enabled", false: "disabled"}[st.WirelessEnabled])
	fmt.Printf("  %-12s %-10s %-18s %s\n", "INTERFACE", "TYPE", "STATE", "DRIVER")
	fmt.Println("  " + strings.Repeat("─", 50))
	for _, d := range st.Devices {
		fmt.Printf("  %-12s %-10s %-18s %s\n", d.Interface, d.Type, d.State, d.Driver)
	}
}

func handleNetworkWifi(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if len(args) < 1 || (args[0] != "on" && args[0] != "off") {
		Fatal("usage: sysman network wifi <on|off>")
	}
	enable := args[0] == "on"
	if err := dbusCall(obj, "NetworkWifiPower", enable).Store(); err != nil {
		Fatal("error: %v", err)
	}
	fmt.Printf("  wifi %s\n", map[bool]string{true: "enabled", false: "disabled"}[enable])
}

func handleNetworkScan(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	if err := dbusCall(obj, "NetworkScan").Store(); err != nil {
		Fatal("error: %v", err)
	}
	fmt.Println("  scan requested — results appear in your desktop's network applet")
}
