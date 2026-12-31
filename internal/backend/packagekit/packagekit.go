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

	// PackageKit 1.x bitfield filter flags (PkFilterEnum).
	pkFilterNone      uint64 = 0
	pkFilterInstalled uint64 = 1 << 2
)

func connect() (*dbus.Conn, error) {
	return dbus.ConnectSystemBus()
}

// createTransaction opens a new PackageKit 1.x Transaction object via
// org.freedesktop.PackageKit.CreateTransaction.
func createTransaction(conn *dbus.Conn) (dbus.ObjectPath, error) {
	var txPath dbus.ObjectPath
	call := conn.Object(pkBusName, pkPath).Call(pkIface+".CreateTransaction", 0)
	if call.Err != nil {
		return "", fmt.Errorf("packagekit CreateTransaction: %w", call.Err)
	}
	if err := call.Store(&txPath); err != nil {
		return "", fmt.Errorf("packagekit store CreateTransaction: %w", err)
	}
	return txPath, nil
}

// subscribeTx registers a D-Bus signal match on txPath BEFORE invoking the
// transaction method so short-lived transactions cannot race past signal setup.
func subscribeTx(conn *dbus.Conn, txPath dbus.ObjectPath) (chan *dbus.Signal, func()) {
	ch := make(chan *dbus.Signal, 128)
	conn.Signal(ch)
	match := fmt.Sprintf("type='signal',interface='%s',path='%s'", pkTxIface, txPath)
	_ = conn.BusObject().Call("org.freedesktop.DBus.AddMatch", 0, match).Err
	cleanup := func() {
		_ = conn.BusObject().Call("org.freedesktop.DBus.RemoveMatch", 0, match).Err
		conn.RemoveSignal(ch)
	}
	return ch, cleanup
}

// startTx creates a PackageKit 1.x Transaction, subscribes to its signals,
// invokes method on org.freedesktop.PackageKit.Transaction, and waits until Finished.
func startTx(method string, args ...any) error {
	conn, err := connect()
	if err != nil {
		return fmt.Errorf("packagekit dbus: %w", err)
	}
	defer conn.Close()

	txPath, err := createTransaction(conn)
	if err != nil {
		return err
	}
	ch, cleanup := subscribeTx(conn, txPath)
	defer cleanup()

	call := conn.Object(pkBusName, txPath).Call(pkTxIface+"."+method, 0, args...)
	if call.Err != nil {
		return fmt.Errorf("packagekit call %s: %w", method, call.Err)
	}

	return waitForTxSignals(ch, 10*time.Minute)
}

func waitForTxSignals(ch <-chan *dbus.Signal, dur time.Duration) error {
	timeout := time.After(dur)
	var lastErr error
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
					if lastErr != nil {
						return lastErr
					}
					return fmt.Errorf("packagekit: exit code %d", exit)
				}
				return lastErr
			case pkTxIface + ".ErrorCode":
				if len(signal.Body) >= 2 {
					code, _ := signal.Body[0].(uint32)
					details, _ := signal.Body[1].(string)
					lastErr = fmt.Errorf("packagekit: error %d: %s", code, details)
				}
			}
		case <-timeout:
			return fmt.Errorf("packagekit: transaction timed out")
		}
	}
}

type pkPackage struct {
	PackageID string
	Summary   string
	Info      uint32
}

// resolveTx creates a PackageKit 1.x Transaction, invokes a Package-emitting
// method on org.freedesktop.PackageKit.Transaction, and collects all Package signals.
func resolveTx(method string, args ...any) ([]pkPackage, error) {
	conn, err := connect()
	if err != nil {
		return nil, fmt.Errorf("packagekit dbus: %w", err)
	}
	defer conn.Close()

	txPath, err := createTransaction(conn)
	if err != nil {
		return nil, err
	}
	ch, cleanup := subscribeTx(conn, txPath)
	defer cleanup()

	call := conn.Object(pkBusName, txPath).Call(pkTxIface+"."+method, 0, args...)
	if call.Err != nil {
		return nil, fmt.Errorf("packagekit call %s: %w", method, call.Err)
	}

	var pkgs []pkPackage
	var lastErr error
	timeout := time.After(30 * time.Second)
	for {
		select {
		case signal := <-ch:
			switch signal.Name {
			case pkTxIface + ".Package":
				// PackageKit 1.x signature: (u info, s package_id, s summary)
				if len(signal.Body) >= 3 {
					info, _ := signal.Body[0].(uint32)
					pkgID, _ := signal.Body[1].(string)
					summary, _ := signal.Body[2].(string)
					pkgs = append(pkgs, pkPackage{PackageID: pkgID, Summary: summary, Info: info})
				}
			case pkTxIface + ".Finished":
				if len(signal.Body) >= 1 {
					exit, _ := signal.Body[0].(uint32)
					if exit == 1 {
						return pkgs, nil
					}
					if lastErr != nil {
						return pkgs, lastErr
					}
					return pkgs, fmt.Errorf("packagekit transaction failed (exit %d)", exit)
				}
				return pkgs, lastErr
			case pkTxIface + ".ErrorCode":
				if len(signal.Body) >= 2 {
					code, _ := signal.Body[0].(uint32)
					details, _ := signal.Body[1].(string)
					lastErr = fmt.Errorf("packagekit error %d: %s", code, details)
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

// getDetails fetches package metadata via Transaction.GetDetails.
func getDetails(packageID string) (*PkDetails, error) {
	conn, err := connect()
	if err != nil {
		return nil, fmt.Errorf("packagekit dbus: %w", err)
	}
	defer conn.Close()

	txPath, err := createTransaction(conn)
	if err != nil {
		return nil, err
	}
	ch, cleanup := subscribeTx(conn, txPath)
	defer cleanup()

	call := conn.Object(pkBusName, txPath).Call(pkTxIface+".GetDetails", 0, []string{packageID})
	if call.Err != nil {
		return nil, fmt.Errorf("packagekit GetDetails: %w", call.Err)
	}

	var details *PkDetails
	var lastErr error
	timeout := time.After(30 * time.Second)
	for {
		select {
		case signal := <-ch:
			switch signal.Name {
			case pkTxIface + ".Details":
				// PackageKit 1.x signature: (a{sv} data)
				if len(signal.Body) >= 1 {
					if m, ok := signal.Body[0].(map[string]dbus.Variant); ok {
						d := &PkDetails{}
						if v, ok := m["license"]; ok {
							d.License, _ = v.Value().(string)
						}
						if v, ok := m["description"]; ok {
							d.Detail, _ = v.Value().(string)
						}
						if v, ok := m["url"]; ok {
							d.URL, _ = v.Value().(string)
						}
						if v, ok := m["size"]; ok {
							d.Size, _ = v.Value().(uint64)
						}
						if v, ok := m["group"]; ok {
							if g, ok := v.Value().(uint32); ok {
								d.Group = pkGroupName(g)
							}
						}
						details = d
					}
				}
			case pkTxIface + ".Finished":
				if details != nil {
					return details, nil
				}
				if lastErr != nil {
					return nil, lastErr
				}
				return nil, fmt.Errorf("packagekit: no details for %s", packageID)
			case pkTxIface + ".ErrorCode":
				if len(signal.Body) >= 2 {
					msg, _ := signal.Body[1].(string)
					lastErr = fmt.Errorf("packagekit: %s", msg)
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

// getFiles lists files owned by an installed package via Transaction.GetFiles.
func getFiles(packageID string) ([]string, error) {
	conn, err := connect()
	if err != nil {
		return nil, fmt.Errorf("packagekit dbus: %w", err)
	}
	defer conn.Close()

	txPath, err := createTransaction(conn)
	if err != nil {
		return nil, err
	}
	ch, cleanup := subscribeTx(conn, txPath)
	defer cleanup()

	call := conn.Object(pkBusName, txPath).Call(pkTxIface+".GetFiles", 0, []string{packageID})
	if call.Err != nil {
		return nil, fmt.Errorf("packagekit GetFiles: %w", call.Err)
	}

	var files []string
	var lastErr error
	timeout := time.After(30 * time.Second)
	for {
		select {
		case signal := <-ch:
			switch signal.Name {
			case pkTxIface + ".Files":
				if len(signal.Body) >= 2 {
					if list, ok := signal.Body[1].([]string); ok {
						files = append(files, list...)
					}
				}
			case pkTxIface + ".Finished":
				if len(files) > 0 {
					return files, nil
				}
				if lastErr != nil {
					return nil, lastErr
				}
				return nil, fmt.Errorf("packagekit: no file list for %s", packageID)
			case pkTxIface + ".ErrorCode":
				if len(signal.Body) >= 2 {
					msg, _ := signal.Body[1].(string)
					lastErr = fmt.Errorf("packagekit: %s", msg)
				}
			}
		case <-timeout:
			return nil, fmt.Errorf("packagekit GetFiles timed out")
		}
	}
}

func installPackage(name string) error {
	log.Info("packagekit install", "name", name)
	pkgs, err := resolveTx("Resolve", pkFilterNone, []string{name})
	if err != nil {
		return err
	}
	if len(pkgs) == 0 {
		return fmt.Errorf("packagekit: package %s not found", name)
	}
	return startTx("InstallPackages", uint64(0), []string{pkgs[0].PackageID})
}

func removePackage(name string) error {
	log.Info("packagekit remove", "name", name)
	pkgs, err := resolveTx("Resolve", pkFilterInstalled, []string{name})
	if err != nil {
		return err
	}
	if len(pkgs) == 0 {
		return fmt.Errorf("packagekit: installed package %s not found", name)
	}
	return startTx("RemovePackages", uint64(0), []string{pkgs[0].PackageID}, true, false)
}

func searchPackages(query string) ([]RepoPkgInfo, error) {
	var pkgs []pkPackage
	var err error
	if query == "" {
		pkgs, err = resolveTx("GetPackages", pkFilterNone)
	} else {
		pkgs, err = resolveTx("SearchNames", pkFilterNone, []string{query})
	}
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
	pkgs, err := resolveTx("Resolve", pkFilterNone, []string{name})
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
	pkInfoLow         = 1
	pkInfoEnhancement = 2
	pkInfoNormal      = 3
	pkInfoBugfix      = 4
	pkInfoImportant   = 5
	pkInfoSecurity    = 6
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
	pkgs, err := resolveTx("GetUpdates", pkFilterNone)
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

func syncRepos() error {
	log.Info("packagekit sync", "mode", "refresh-cache")
	return startTx("RefreshCache", false)
}
