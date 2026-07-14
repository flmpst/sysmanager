package commands

import (
	"encoding/json"
	"fmt"

	"github.com/godbus/dbus/v5"
)

type hwEntry struct {
	GPU            []hwDevice `json:"gpu,omitempty"`
	Network        []hwDevice `json:"network,omitempty"`
	Audio          []hwDevice `json:"audio,omitempty"`
	CPU            *cpuEntry  `json:"cpu,omitempty"`
	Memory         *memEntry  `json:"memory,omitempty"`
	VirtualMachine bool       `json:"virtual_machine,omitempty"`
}

type hwDevice struct {
	Model  string `json:"model"`
	Driver string `json:"driver,omitempty"`
	Vendor string `json:"vendor,omitempty"`
}

type cpuEntry struct {
	Model   string `json:"model,omitempty"`
	Cores   int    `json:"cores,omitempty"`
	Threads int    `json:"threads,omitempty"`
	MaxMHz  string `json:"max_mhz,omitempty"`
}

type memEntry struct {
	TotalKB int64 `json:"total_kb,omitempty"`
	AvailKB int64 `json:"avail_kb,omitempty"`
}

func handleSystemStatus(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	err := dbusCall(obj, "SystemStatus").Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	var hw hwEntry
	if err := json.Unmarshal([]byte(raw), &hw); err != nil {
		Fatal("error: %v", err)
	}

	if hw.VirtualMachine {
		fmt.Printf("  VM:         yes\n")
	}

	if hw.CPU != nil {
		fmt.Printf("  CPU:        %s\n", hw.CPU.Model)
		fmt.Printf("  Cores:      %d\n", hw.CPU.Cores)
		fmt.Printf("  Threads:    %d\n", hw.CPU.Threads)
		if hw.CPU.MaxMHz != "" {
			fmt.Printf("  Max MHz:    %s\n", hw.CPU.MaxMHz)
		}
	}

	if hw.Memory != nil {
		totalMB := float64(hw.Memory.TotalKB) / 1024
		availMB := float64(hw.Memory.AvailKB) / 1024
		fmt.Printf("  Memory:     %.0f MB total, %.0f MB available\n", totalMB, availMB)
	}

	for _, dev := range hw.GPU {
		fmt.Printf("  GPU:        %s\n", dev.Model)
	}
	for _, dev := range hw.Network {
		fmt.Printf("  Network:    %s\n", dev.Model)
	}
	for _, dev := range hw.Audio {
		fmt.Printf("  Audio:      %s\n", dev.Model)
	}
}
