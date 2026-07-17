// Package network wraps org.freedesktop.NetworkManager (Tier 2 module).
// No transaction support — reads and simple toggles go straight to NM.
package network

import (
	"fmt"
	"os"

	"github.com/godbus/dbus/v5"
)

const (
	nmBusName = "org.freedesktop.NetworkManager"
	nmPath    = "/org/freedesktop/NetworkManager"
	nmIface   = "org.freedesktop.NetworkManager"
	devIface  = "org.freedesktop.NetworkManager.Device"
	propIface = "org.freedesktop.DBus.Properties"
)

type Device struct {
	Interface string `json:"interface"`
	Type      string `json:"type"`
	State     string `json:"state"`
	Driver    string `json:"driver,omitempty"`
}

type Status struct {
	WirelessEnabled bool     `json:"wireless_enabled"`
	Devices         []Device `json:"devices"`
}

type Client struct {
	simulate bool
}

func New() *Client {
	return &Client{simulate: os.Getenv("SYSMGR_SIMULATE_NETWORK") == "1"}
}

func connect() (*dbus.Conn, error) {
	return dbus.ConnectSystemBus()
}

var deviceTypes = map[uint32]string{
	1:  "ethernet",
	2:  "wifi",
	5:  "bluetooth",
	14: "generic",
	29: "wireguard",
	30: "tun",
}

var deviceStates = map[uint32]string{
	10:  "unmanaged",
	20:  "unavailable",
	30:  "disconnected",
	50:  "connecting",
	70:  "connected-local",
	90:  "connected-site",
	100: "connected",
}

func prop(conn *dbus.Conn, path dbus.ObjectPath, iface, name string, dest any) error {
	obj := conn.Object(nmBusName, path)
	return obj.Call(propIface+".Get", 0, iface, name).Store(dest)
}

func (c *Client) Status() (*Status, error) {
	if c.simulate {
		return &Status{
			WirelessEnabled: true,
			Devices: []Device{
				{Interface: "wlan0", Type: "wifi", State: "connected", Driver: "iwlwifi"},
				{Interface: "eth0", Type: "ethernet", State: "disconnected", Driver: "e1000e"},
			},
		}, nil
	}
	conn, err := connect()
	if err != nil {
		return nil, fmt.Errorf("network: system bus: %w", err)
	}
	defer conn.Close()

	st := &Status{}
	var wifiEnabled bool
	if err := prop(conn, nmPath, nmIface, "WirelessEnabled", &wifiEnabled); err == nil {
		st.WirelessEnabled = wifiEnabled
	}

	var devPaths []dbus.ObjectPath
	obj := conn.Object(nmBusName, nmPath)
	if err := obj.Call(nmIface+".GetDevices", 0).Store(&devPaths); err != nil {
		return nil, fmt.Errorf("network: GetDevices: %w", err)
	}

	for _, dp := range devPaths {
		var d Device
		var dtype, dstate uint32
		prop(conn, dp, devIface, "Interface", &d.Interface)
		prop(conn, dp, devIface, "Driver", &d.Driver)
		prop(conn, dp, devIface, "DeviceType", &dtype)
		prop(conn, dp, devIface, "State", &dstate)
		if t, ok := deviceTypes[dtype]; ok {
			d.Type = t
		} else {
			d.Type = fmt.Sprintf("type-%d", dtype)
		}
		if s, ok := deviceStates[dstate]; ok {
			d.State = s
		} else {
			d.State = fmt.Sprintf("state-%d", dstate)
		}
		if d.Interface != "" {
			st.Devices = append(st.Devices, d)
		}
	}
	if st.Devices == nil {
		st.Devices = []Device{}
	}
	return st, nil
}

func (c *Client) SetWifiPower(enable bool) error {
	if c.simulate {
		return nil
	}
	conn, err := connect()
	if err != nil {
		return fmt.Errorf("network: system bus: %w", err)
	}
	defer conn.Close()
	obj := conn.Object(nmBusName, nmPath)
	call := obj.Call(propIface+".Set", 0, nmIface, "WirelessEnabled", dbus.MakeVariant(enable))
	if call.Err != nil {
		return fmt.Errorf("network: set WirelessEnabled: %w", call.Err)
	}
	return nil
}

func (c *Client) Scan() error {
	if c.simulate {
		return nil
	}
	conn, err := connect()
	if err != nil {
		return fmt.Errorf("network: system bus: %w", err)
	}
	defer conn.Close()

	var devPaths []dbus.ObjectPath
	obj := conn.Object(nmBusName, nmPath)
	if err := obj.Call(nmIface+".GetDevices", 0).Store(&devPaths); err != nil {
		return fmt.Errorf("network: GetDevices: %w", err)
	}
	for _, dp := range devPaths {
		var dtype uint32
		prop(conn, dp, devIface, "DeviceType", &dtype)
		if dtype != 2 {
			continue
		}
		dev := conn.Object(nmBusName, dp)
		call := dev.Call(devIface+".RequestScan", 0, map[string]dbus.Variant{})
		if call.Err != nil {
			return fmt.Errorf("network: RequestScan: %w", call.Err)
		}
		return nil
	}
	return fmt.Errorf("network: no wifi device found")
}
