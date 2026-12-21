package packagekit

import (
	"fmt"
	"strings"
	"time"

	"github.com/flmpst/sysmanager/libsyscore/log"
	"github.com/godbus/dbus/v5"
)

const (
	pkBusName = "org.freedesktop.PackageKit"
	pkPath    = "/org/freedesktop/PackageKit"
	pkIface   = "org.freedesktop.PackageKit"
	pkTxIface = "org.freedesktop.PackageKit.Transaction"
	pkFilter  = "org.freedesktop.PackageKit.Filter"
)

func connect() (*dbus.Conn, error) {
	return dbus.ConnectSystemBus()
}

func startTx(method string, args ...any) error {
	conn, err := connect()
	if err != nil {
		return fmt.Errorf("packagekit dbus: %w", err)
	}
	defer conn.Close()

	obj := conn.Object(pkBusName, pkPath)
	var txPath dbus.ObjectPath
	call := obj.Call(pkIface+"."+method, 0, args...)
	if call.Err != nil {
		return fmt.Errorf("packagekit call %s: %w", method, call.Err)
	}
	if err := call.Store(&txPath); err != nil {
		return fmt.Errorf("packagekit store %s: %w", method, err)
	}
	return waitForTx(conn, txPath)
}

type pkPackage struct {
	PackageID string
	Summary   string
	Info      uint32
}

func resolveTx(method string, args ...any) ([]pkPackage, error) {
	conn, err := connect()
	if err != nil {
		return nil, fmt.Errorf("packagekit dbus: %w", err)
	}
	defer conn.Close()

	obj := conn.Object(pkBusName, pkPath)
	var txPath dbus.ObjectPath
	call := obj.Call(pkIface+"."+method, 0, args...)
	if call.Err != nil {
		return nil, fmt.Errorf("packagekit call %s: %w", method, call.Err)
	}
	if err := call.Store(&txPath); err != nil {
		return nil, fmt.Errorf("packagekit store %s: %w", method, err)
	}

	var pkgs []pkPackage
	ch := make(chan *dbus.Signal, 100)
	conn.Signal(ch)
	defer conn.RemoveSignal(ch)

	match := fmt.Sprintf("type='signal',interface='%s',path='%s'", pkTxIface, txPath)
	conn.BusObject().Call("org.freedesktop.DBus.AddMatch", 0, match)
	defer conn.BusObject().Call("org.freedesktop.DBus.RemoveMatch", 0, match)

	timeout := time.After(30 * time.Second)
	for {
		select {
		case signal := <-ch:
			switch signal.Name {
			case pkTxIface + ".Package":
				if len(signal.Body) >= 3 {
					pkgID, _ := signal.Body[0].(string)
					summary, _ := signal.Body[1].(string)
					info, _ := signal.Body[2].(uint32)
					pkgs = append(pkgs, pkPackage{PackageID: pkgID, Summary: summary, Info: info})
				}
			case pkTxIface + ".Finished":
				if len(signal.Body) >= 1 {
					exit, _ := signal.Body[0].(uint32)
					if exit == 1 {
						return pkgs, nil
					}
					return pkgs, fmt.Errorf("packagekit transaction failed (exit %d)", exit)
				}
				return pkgs, nil
			case pkTxIface + ".Error":
				if len(signal.Body) >= 2 {
					code, _ := signal.Body[0].(uint32)
					details, _ := signal.Body[1].(string)
					return pkgs, fmt.Errorf("packagekit error %d: %s", code, details)
				}
			}
		case <-timeout:
			return pkgs, fmt.Errorf("packagekit transaction timed out")
		}
	}
}

type PkDetails struct {
	License string
	Group   string
	Detail  string
	URL     string
	Size    uint64
}

// getDetails fetches package metadata via GetDetails.
func getDetails(packageID string) (*PkDetails, error) {
	conn, err := connect()
	if err != nil {
		return nil, fmt.Errorf("packagekit dbus: %w", err)
	}
	defer conn.Close()

	obj := conn.Object(pkBusName, pkPath)
	var txPath dbus.ObjectPath
	call := obj.Call(pkIface+".GetDetails", 0, []string{packageID})
	if call.Err != nil {
		return nil, fmt.Errorf("packagekit GetDetails: %w", call.Err)
	}
	if err := call.Store(&txPath); err != nil {
		return nil, fmt.Errorf("packagekit store GetDetails: %w", err)
	}

	ch := make(chan *dbus.Signal, 100)
	conn.Signal(ch)
	defer conn.RemoveSignal(ch)
	match := fmt.Sprintf("type='signal',interface='%s',path='%s'", pkTxIface, txPath)
	conn.BusObject().Call("org.freedesktop.DBus.AddMatch", 0, match)
	defer conn.BusObject().Call("org.freedesktop.DBus.RemoveMatch", 0, match)

	timeout := time.After(30 * time.Second)
	for {
		select {
		case signal := <-ch:
			switch signal.Name {
			case pkTxIface + ".Details":
				if len(signal.Body) >= 6 {
					d := &PkDetails{}
					d.License, _ = signal.Body[1].(string)
					d.Detail, _ = signal.Body[3].(string)
					d.URL, _ = signal.Body[4].(string)
					d.Size, _ = signal.Body[5].(uint64)
					if g, ok := signal.Body[2].(uint32); ok {
						d.Group = pkGroupName(g)
					}
					return d, nil
				}
			case pkTxIface + ".Finished":
				return nil, fmt.Errorf("packagekit: no details for %s", packageID)
			case pkTxIface + ".Error":
				if len(signal.Body) >= 2 {
					details, _ := signal.Body[1].(string)
					return nil, fmt.Errorf("packagekit: %s", details)
				}
			}
		case <-timeout:
			return nil, fmt.Errorf("packagekit GetDetails timed out")
		}
	}
}

func pkGroupName(g uint32) string {
	names := map[uint32]string{
		1: "accessibility", 2: "accessories", 3: "admin-tools", 4: "communication",
		5: "desktop-gnome", 6: "desktop-kde", 7: "desktop-other", 8: "desktop-xfce",
		9: "education", 10: "fonts", 11: "games", 12: "graphics", 13: "internet",
		14: "legacy", 15: "localization", 16: "maps", 17: "multimedia", 18: "network",
		19: "office", 20: "other", 21: "power-management", 22: "programming",
		23: "publishing", 24: "repos", 25: "security", 26: "servers",
		27: "system", 28: "virtualization", 29: "science", 30: "documentation",
		31: "electronics", 32: "collections", 33: "vendor", 34: "newest",
	}
	if n, ok := names[g]; ok {
		return n
	}
	return "other"
}

// getFiles lists files owned by an installed package via GetFiles.
func getFiles(packageID string) ([]string, error) {
	conn, err := connect()
	if err != nil {
		return nil, fmt.Errorf("packagekit dbus: %w", err)
	}
	defer conn.Close()

	obj := conn.Object(pkBusName, pkPath)
	var txPath dbus.ObjectPath
	call := obj.Call(pkIface+".GetFiles", 0, []string{packageID})
	if call.Err != nil {
		return nil, fmt.Errorf("packagekit GetFiles: %w", call.Err)
	}
	if err := call.Store(&txPath); err != nil {
		return nil, fmt.Errorf("packagekit store GetFiles: %w", err)
	}

	ch := make(chan *dbus.Signal, 100)
	conn.Signal(ch)
	defer conn.RemoveSignal(ch)
	match := fmt.Sprintf("type='signal',interface='%s',path='%s'", pkTxIface, txPath)
	conn.BusObject().Call("org.freedesktop.DBus.AddMatch", 0, match)
	defer conn.BusObject().Call("org.freedesktop.DBus.RemoveMatch", 0, match)

	timeout := time.After(30 * time.Second)
	for {
		select {
		case signal := <-ch:
			switch signal.Name {
			case pkTxIface + ".Files":
				if len(signal.Body) >= 2 {
					files, _ := signal.Body[1].([]string)
					return files, nil
				}
			case pkTxIface + ".Finished":
				return nil, fmt.Errorf("packagekit: no file list for %s", packageID)
			case pkTxIface + ".Error":
				if len(signal.Body) >= 2 {
					details, _ := signal.Body[1].(string)
					return nil, fmt.Errorf("packagekit: %s", details)
				}
			}
		case <-timeout:
			return nil, fmt.Errorf("packagekit GetFiles timed out")
		}
	}
}

func waitForTx(conn *dbus.Conn, txPath dbus.ObjectPath) error {	ch := make(chan *dbus.Signal, 100)
	conn.Signal(ch)
	defer conn.RemoveSignal(ch)

	match := fmt.Sprintf("type='signal',interface='%s',path='%s'", pkTxIface, txPath)
	conn.BusObject().Call("org.freedesktop.DBus.AddMatch", 0, match)
	defer conn.BusObject().Call("org.freedesktop.DBus.RemoveMatch", 0, match)

	timeout := time.After(10 * time.Minute)
	for {
		select {
		case signal := <-ch:
			switch signal.Name {
			case pkTxIface + ".Finished":
				if len(signal.Body) >= 1 {
					exit, _ := signal.Body[0].(uint32)
					if exit == 1 {
						return nil
					}
					return fmt.Errorf("packagekit: exit code %d", exit)
				}
				return nil
			case pkTxIface + ".Error":
				if len(signal.Body) >= 2 {
					code, _ := signal.Body[0].(uint32)
					details, _ := signal.Body[1].(string)
					return fmt.Errorf("packagekit: error %d: %s", code, details)
				}
			}
		case <-timeout:
			return fmt.Errorf("packagekit: transaction timed out")
		}
	}
}

func installPackage(name string) error {
	log.Info("packagekit install", "name", name)
	return startTx("InstallPackageNames", "", []string{name})
}

func removePackage(name string) error {
	log.Info("packagekit remove", "name", name)
	return startTx("RemovePackageNames", "", []string{name}, true, false)
}

func searchPackages(query string) ([]RepoPkgInfo, error) {
	pkgs, err := resolveTx("SearchNames", "", []string{query})
	if err != nil {
		return nil, err
	}
	result := make([]RepoPkgInfo, 0, len(pkgs))
	for _, p := range pkgs {
		parts := strings.SplitN(p.PackageID, ";", 4)
		info := RepoPkgInfo{Name: p.PackageID, Description: p.Summary}
		if len(parts) >= 1 {
			info.Name = parts[0]
		}
		if len(parts) >= 2 {
			info.Version = parts[1]
		}
		if len(parts) >= 3 {
			info.Architecture = parts[2]
		}
		if len(parts) >= 4 {
			info.Repository = parts[3]
		}
		result = append(result, info)
	}
	return result, nil
}

func packageInfo(name string) (*RepoPkgInfo, error) {
	pkgs, err := resolveTx("Resolve", "", []string{name}, uint32(0))
	if err != nil {
		return nil, err
	}
	if len(pkgs) == 0 {
		return nil, fmt.Errorf("package %s not found", name)
	}
	p := pkgs[0]
	parts := strings.SplitN(p.PackageID, ";", 4)
	info := &RepoPkgInfo{Description: p.Summary}
	if len(parts) >= 1 {
		info.Name = parts[0]
	}
	if len(parts) >= 2 {
		info.Version = parts[1]
	}
	if len(parts) >= 3 {
		info.Architecture = parts[2]
	}
	if len(parts) >= 4 {
		info.Repository = parts[3]
	}
	return info, nil
}

// pkInfo severities from PackageKit's PkInfoEnum.
const (
	pkInfoLow          = 1
	pkInfoEnhancement  = 2
	pkInfoNormal       = 3
	pkInfoBugfix       = 4
	pkInfoImportant    = 5
	pkInfoSecurity     = 6
)

type updateEntry struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Arch     string `json:"arch,omitempty"`
	Severity string `json:"severity"` // security | important | bugfix | normal | enhancement | low
	Category string `json:"category"` // kernel | security | normal
	Summary  string `json:"summary,omitempty"`
}

func pkSeverity(info uint32) string {
	switch info {
	case pkInfoSecurity:
		return "security"
	case pkInfoImportant:
		return "important"
	case pkInfoBugfix:
		return "bugfix"
	case pkInfoEnhancement:
		return "enhancement"
	case pkInfoLow:
		return "low"
	default:
		return "normal"
	}
}

func getUpdates() ([]updateEntry, error) {
	pkgs, err := resolveTx("GetUpdates", uint64(0))
	if err != nil {
		return nil, err
	}
	var result []updateEntry
	for _, p := range pkgs {
		parts := strings.SplitN(p.PackageID, ";", 4)
		if len(parts) < 2 {
			continue
		}
		sev := pkSeverity(p.Info)
		cat := "normal"
		if sev == "security" {
			cat = "security"
		}
		name := parts[0]
		if name == "linux" || strings.HasPrefix(name, "linux-") || strings.Contains(name, "kernel") {
			cat = "kernel"
		}
		e := updateEntry{Name: name, Version: parts[1], Severity: sev, Category: cat, Summary: p.Summary}
		if len(parts) >= 3 {
			e.Arch = parts[2]
		}
		result = append(result, e)
	}
	if result == nil {
		result = []updateEntry{}
	}
	return result, nil
}

func syncRepos() error {	log.Info("packagekit sync", "mode", "refresh-cache")
	conn, err := connect()
	if err != nil {
		return err
	}
	defer conn.Close()

	obj := conn.Object(pkBusName, pkPath)
	var txPath dbus.ObjectPath
	if err := obj.Call(pkIface+".RefreshCache", 0, false).Store(&txPath); err != nil {
		return fmt.Errorf("packagekit refresh-cache: %w", err)
	}
	return waitForTx(conn, txPath)
}
