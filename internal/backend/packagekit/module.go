package packagekit

import (
	"os"

	"github.com/flmpst/sysmanager/libsyscore/extension"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
	"github.com/godbus/dbus/v5"
)

func init() {
	extension.Register(packagekitModule{})
}

type packagekitModule struct{}

func (packagekitModule) Metadata() extension.ModuleMeta {
	return extension.ModuleMeta{
		ID:       "package",
		Name:     "Package Management (PackageKit)",
		Category: "System",
		Tier:     1,
	}
}

func (packagekitModule) NewBackend() (transaction.Backend, error) {
	return New(), nil
}

func (packagekitModule) Diagnose() []extension.Problem {
	if os.Getenv("SYSMGR_SIMULATE_PACKAGEKIT") == "1" {
		return []extension.Problem{{
			ModuleID: "package", Severity: "info",
			Title: "packagekit backend in simulation mode",
		}}
	}
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return []extension.Problem{{
			ModuleID: "package", Severity: "error",
			Title:   "cannot connect to system bus",
			Detail:  err.Error(),
			FixHint: "check that dbus-daemon is running",
		}}
	}
	defer conn.Close()
	obj := conn.Object(pkBusName, pkPath)
	call := obj.Call("org.freedesktop.DBus.Peer.Ping", 0)
	if call.Err != nil {
		return []extension.Problem{{
			ModuleID: "package", Severity: "warning",
			Title:   "PackageKit is not reachable on the system bus",
			Detail:  call.Err.Error(),
			FixHint: "install and start packagekitd, or use the fmpm backend",
		}}
	}
	return nil
}
