package commands

import (
	"encoding/json"
	"fmt"

	"github.com/godbus/dbus/v5"
)

type systemCheck struct {
	name   string
	status string
	detail string
}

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

func handleSystemDoctor(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var checks []systemCheck

	var hwRaw string
	if err := dbusCall(obj, "SystemStatus").Store(&hwRaw); err != nil {
		checks = append(checks, systemCheck{name: "daemon", status: "FAIL", detail: err.Error()})
	} else {
		var hw hwEntry
		json.Unmarshal([]byte(hwRaw), &hw)
		if hw.CPU != nil && hw.Memory != nil {
			checks = append(checks, systemCheck{name: "hardware detection", status: "OK", detail: fmt.Sprintf("%s, %d cores, %.0f MB RAM", hw.CPU.Model, hw.CPU.Cores, float64(hw.Memory.TotalKB)/1024)})
		} else {
			checks = append(checks, systemCheck{name: "hardware detection", status: "WARN", detail: "incomplete hardware info"})
		}
	}

	var pkgRaw string
	if err := dbusCall(obj, "ListInstalledPackages").Store(&pkgRaw); err != nil {
		checks = append(checks, systemCheck{name: "package state", status: "FAIL", detail: err.Error()})
	} else {
		var pkgs []struct{ Name string }
		json.Unmarshal([]byte(pkgRaw), &pkgs)
		checks = append(checks, systemCheck{name: "package state", status: "OK", detail: fmt.Sprintf("%d packages installed", len(pkgs))})
	}

	var svcRaw string
	if err := dbusCall(obj, "ListServices").Store(&svcRaw); err != nil {
		checks = append(checks, systemCheck{name: "service state", status: "FAIL", detail: err.Error()})
	} else {
		var svcs []struct{ Name string }
		json.Unmarshal([]byte(svcRaw), &svcs)
		checks = append(checks, systemCheck{name: "service state", status: "OK", detail: fmt.Sprintf("%d services tracked", len(svcs))})
	}

	var snapRaw string
	if err := dbusCall(obj, "ListSnapshots").Store(&snapRaw); err != nil {
		checks = append(checks, systemCheck{name: "snapshots", status: "FAIL", detail: err.Error()})
	} else {
		var snaps []struct{ ID string }
		json.Unmarshal([]byte(snapRaw), &snaps)
		checks = append(checks, systemCheck{name: "snapshots", status: "OK", detail: fmt.Sprintf("%d snapshots", len(snaps))})
	}

	var histRaw string
	if err := dbusCall(obj, "History").Store(&histRaw); err != nil {
		checks = append(checks, systemCheck{name: "transaction journal", status: "FAIL", detail: err.Error()})
	} else {
		var txs []struct{ ID string }
		json.Unmarshal([]byte(histRaw), &txs)
		checks = append(checks, systemCheck{name: "transaction journal", status: "OK", detail: fmt.Sprintf("%d transactions logged", len(txs))})
	}

	fmt.Println("  System Diagnostics:")
	allOK := true
	for _, c := range checks {
		sym := "✓"
		if c.status == "FAIL" {
			sym = "✗"
			allOK = false
		} else if c.status == "WARN" {
			sym = "!"
		}
		fmt.Printf("    %s %s", sym, c.name)
		if c.detail != "" {
			fmt.Printf(" — %s", c.detail)
		}
		fmt.Println()
	}
	if allOK {
		fmt.Println("\n  All checks passed.")
	}
}

func handleSystemRepair(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	fmt.Println("  Running system repair...")
	fmt.Println("    syncing repositories...")
	if err := dbusCall(obj, "RepoSync").Store(); err != nil {
		fmt.Printf("    ✗ repo sync: %v\n", err)
	} else {
		fmt.Println("    ✓ repos synced")
	}
	fmt.Println("  Repair complete.")
}
