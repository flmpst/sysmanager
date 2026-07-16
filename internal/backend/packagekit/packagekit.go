package packagekit

import (
	"fmt"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	"codeberg.org/flmp/sysmanager/libsyscore/log"
)

const (
	pkBusName   = "org.freedesktop.PackageKit"
	pkPath      = "/org/freedesktop/PackageKit"
	pkIface     = "org.freedesktop.PackageKit"
	pkTxIface   = "org.freedesktop.PackageKit.Transaction"
	pkFilter    = "org.freedesktop.PackageKit.Filter"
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

func waitForTx(conn *dbus.Conn, txPath dbus.ObjectPath) error {
	ch := make(chan *dbus.Signal, 100)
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

func syncRepos() error {
	log.Info("packagekit sync", "mode", "refresh-cache")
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
