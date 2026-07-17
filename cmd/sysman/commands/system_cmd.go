package commands

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/godbus/dbus/v5"
)

type systemCheck struct {
	name   string
	status string
	detail string
}

type sysInfo struct {
	Hostname  string `json:"hostname,omitempty"`
	Kernel    string `json:"kernel,omitempty"`
	OS        string `json:"os,omitempty"`
	OSVersion string `json:"os_version,omitempty"`
	Arch      string `json:"arch,omitempty"`
}

type hwEntry struct {
	System         sysInfo    `json:"system,omitempty"`
	GPU            []hwDevice `json:"gpu,omitempty"`
	Network        []hwDevice `json:"network,omitempty"`
	Audio          []hwDevice `json:"audio,omitempty"`
	CPU            *cpuEntry  `json:"cpu,omitempty"`
	Memory         *memEntry  `json:"memory,omitempty"`
	Filesystems    []fsEntry  `json:"filesystems,omitempty"`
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

type fsEntry struct {
	MountPoint string `json:"mount_point"`
	Device     string `json:"device,omitempty"`
	FSType     string `json:"fs_type,omitempty"`
	TotalBytes int64  `json:"total_bytes,omitempty"`
	AvailBytes int64  `json:"avail_bytes,omitempty"`
}

func handleSystemOverview(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	err := dbusCall(obj, "SystemStatus").Store(&raw)
	if err != nil {
		Fatal("error: %v", err)
	}
	var hw hwEntry
	if err := json.Unmarshal([]byte(raw), &hw); err != nil {
		Fatal("error: %v", err)
	}

	fmt.Println(strings.Repeat("─", 50))
	fmt.Printf("  %-16s %s\n", "Hostname", hw.System.Hostname)
	if hw.System.OS != "" {
		fmt.Printf("  %-16s %s %s\n", "OS", hw.System.OS, hw.System.OSVersion)
	}
	fmt.Printf("  %-16s %s\n", "Kernel", hw.System.Kernel)
	fmt.Printf("  %-16s %s\n", "Architecture", hw.System.Arch)
	if hw.VirtualMachine {
		fmt.Printf("  %-16s yes\n", "VM")
	}

	if hw.CPU != nil {
		fmt.Printf("  %-16s %s\n", "CPU", hw.CPU.Model)
		fmt.Printf("  %-16s %d cores / %d threads\n", "Cores", hw.CPU.Cores, hw.CPU.Threads)
	}

	if hw.Memory != nil {
		totalMB := float64(hw.Memory.TotalKB) / 1024
		availMB := float64(hw.Memory.AvailKB) / 1024
		fmt.Printf("  %-16s %.0f MB total / %.0f MB free\n", "Memory", totalMB, availMB)
	}

	for _, dev := range hw.GPU {
		fmt.Printf("  %-16s %s\n", "GPU", dev.Model)
	}

	for _, fs := range hw.Filesystems {
		total := bytesHuman(fs.TotalBytes)
		avail := bytesHuman(fs.AvailBytes)
		fmt.Printf("  %-16s %s  %s  %s\n", "FS", fs.MountPoint, fs.FSType, total+" / "+avail+" free")
	}

	for _, dev := range hw.Network {
		fmt.Printf("  %-16s %s\n", "Network", dev.Model)
	}

	// services count from last state
	var svcRaw string
	if err := dbusCall(obj, "ListServices").Store(&svcRaw); err == nil {
		var svcs []struct{ Name string }
		json.Unmarshal([]byte(svcRaw), &svcs)
		fmt.Printf("  %-16s %d tracked\n", "Services", len(svcs))
	}

	// snapshot count
	var snapRaw string
	if err := dbusCall(obj, "ListSnapshots").Store(&snapRaw); err == nil {
		var snaps []struct{ ID string }
		json.Unmarshal([]byte(snapRaw), &snaps)
		fmt.Printf("  %-16s %d\n", "Snapshots", len(snaps))
	}

	fmt.Println(strings.Repeat("─", 50))
}

func bytesHuman(b int64) string {
	if b < 1024 {
		return fmt.Sprintf("%dB", b)
	}
	if b < 1024*1024 {
		return fmt.Sprintf("%.0fKB", float64(b)/1024)
	}
	if b < 1024*1024*1024 {
		return fmt.Sprintf("%.0fMB", float64(b)/(1024*1024))
	}
	return fmt.Sprintf("%.1fGB", float64(b)/(1024*1024*1024))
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

	fmt.Fprintf(os.Stderr, "  run 'sysman system overview' for the full dashboard\n\n")

	if hw.VirtualMachine {
		fmt.Printf("  VM:         yes\n")
	}
	if hw.System.Kernel != "" {
		fmt.Printf("  Kernel:     %s\n", hw.System.Kernel)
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

	// module-level diagnostics from the daemon
	var diagRaw string
	if err := dbusCall(obj, "Diagnose").Store(&diagRaw); err == nil {
		var problems []struct {
			ModuleID string `json:"module_id"`
			Severity string `json:"severity"`
			Title    string `json:"title"`
			Detail   string `json:"detail,omitempty"`
			FixHint  string `json:"fix_hint,omitempty"`
		}
		if json.Unmarshal([]byte(diagRaw), &problems) == nil {
			for _, p := range problems {
				status := "OK"
				switch p.Severity {
				case "error":
					status = "FAIL"
				case "warning":
					status = "WARN"
				case "info":
					status = "INFO"
				}
				detail := p.Title
				if p.Detail != "" {
					detail += " — " + p.Detail
				}
				if p.FixHint != "" {
					detail += " (fix: " + p.FixHint + ")"
				}
				checks = append(checks, systemCheck{name: "module " + p.ModuleID, status: status, detail: detail})
			}
		}
	}

	fmt.Println("  System Diagnostics:")
	allOK := true
	for _, c := range checks {
		sym := "✓"
		switch c.status {
		case "FAIL":
			sym = "✗"
			allOK = false
		case "WARN":
			sym = "!"
		case "INFO":
			sym = "i"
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

func handleSystemReport(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var path string
	if err := dbusCall(obj, "CreateDiagnosticBundle").Store(&path); err != nil {
		Fatal("error: %v", err)
	}
	fmt.Printf("  diagnostic bundle: %s\n", path)
}

func handleSystemBootTime(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	if err := dbusCall(obj, "BootTime").Store(&raw); err != nil {
		Fatal("error: %v", err)
	}
	var info struct {
		Summary       string `json:"summary"`
		CriticalChain string `json:"critical_chain"`
		Blame         string `json:"blame"`
	}
	if err := json.Unmarshal([]byte(raw), &info); err != nil {
		Fatal("error: %v", err)
	}
	if info.Summary != "" {
		fmt.Println("  " + info.Summary)
	}
	if info.CriticalChain != "" {
		fmt.Println("\n  critical chain:")
		for _, line := range strings.Split(info.CriticalChain, "\n") {
			fmt.Println("   ", line)
		}
	}
	if info.Blame != "" {
		fmt.Println("\n  slowest units:")
		for _, line := range strings.Split(info.Blame, "\n") {
			fmt.Println("   ", line)
		}
	}
}

func handleSystemDigest(conn *dbus.Conn, obj dbus.BusObject, args []string) {
	var raw string
	if err := dbusCall(obj, "SystemDigest").Store(&raw); err != nil {
		Fatal("error: %v", err)
	}
	var dg struct {
		PeriodDays    int      `json:"period_days"`
		UptimeHours   float64  `json:"uptime_hours"`
		Committed     int      `json:"committed"`
		RolledBack    int      `json:"rolled_back"`
		Failed        int      `json:"failed"`
		Cancelled     int      `json:"cancelled"`
		Installs      int      `json:"installs"`
		Removals      int      `json:"removals"`
		Snapshots     int      `json:"snapshots"`
		AutoSnapshots int      `json:"auto_snapshots"`
		SnapFreeBytes int64    `json:"snap_free_bytes,omitempty"`
		Anomalies     []string `json:"anomalies,omitempty"`
	}
	if err := json.Unmarshal([]byte(raw), &dg); err != nil {
		Fatal("error: %v", err)
	}

	fmt.Printf("  System digest (last %d days):\n\n", dg.PeriodDays)
	if dg.UptimeHours > 0 {
		fmt.Printf("    uptime:      %.1f hours\n", dg.UptimeHours)
	}
	fmt.Printf("    committed:   %d transactions\n", dg.Committed)
	fmt.Printf("    packages:    %d installed, %d removed\n", dg.Installs, dg.Removals)
	if dg.RolledBack > 0 {
		fmt.Printf("    rolled back: %d\n", dg.RolledBack)
	}
	if dg.Failed > 0 {
		fmt.Printf("    failed:      %d\n", dg.Failed)
	}
	if dg.Cancelled > 0 {
		fmt.Printf("    cancelled:   %d\n", dg.Cancelled)
	}
	fmt.Printf("    snapshots:   %d (%d automatic)\n", dg.Snapshots, dg.AutoSnapshots)
	if dg.SnapFreeBytes > 0 {
		fmt.Printf("    snap free:   %s\n", bytesHuman(dg.SnapFreeBytes))
	}
	if len(dg.Anomalies) > 0 {
		fmt.Println("\n  anomalies:")
		for _, a := range dg.Anomalies {
			fmt.Printf("    ! %s\n", a)
		}
	} else {
		fmt.Println("\n  no anomalies detected.")
	}
}
