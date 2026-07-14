package daemon

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/godbus/dbus/v5"
	_ "codeberg.org/flmp/sysmanager/internal/backend/config"   // init() registers module
	_ "codeberg.org/flmp/sysmanager/internal/backend/fmpm"      // init() registers module
	_ "codeberg.org/flmp/sysmanager/internal/backend/service"   // init() registers module
	"codeberg.org/flmp/sysmanager/libsyscore/auth"
	"codeberg.org/flmp/sysmanager/libsyscore/extension"
	"codeberg.org/flmp/sysmanager/libsyscore/hardware"
	"codeberg.org/flmp/sysmanager/libsyscore/log"
	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/restore"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

const (
	BusName    = "org.flmp.SysManager"
	ObjectPath = "/org/flmp/SysManager"
	Interface  = "org.flmp.SysManager"
)

type BusMode int

const (
	BusModeSession BusMode = iota
	BusModeSystem
)

type Daemon struct {
	busMode      BusMode
	conn         *dbus.Conn
	manager      *transaction.Manager
	journal      *transaction.Journal
	authorizer   auth.Authorizer
	simulate     bool
	backends     map[string]transaction.Backend
	snapMgr      *restore.Manager
	hwBackend    *hardware.LinuxBackend
	modules      []extension.Module
}

func New(mode BusMode) (*Daemon, error) {
	return NewWithOptions(mode, false)
}

func NewWithOptions(mode BusMode, simulate bool) (*Daemon, error) {
	var conn *dbus.Conn
	var err error

	if simulate {
		os.Setenv("SYSMGR_SIMULATE_SERVICE", "1")
		os.Setenv("SYSMGR_SIMULATE_CONFIG", "1")
		os.Setenv("SYSMGR_SIMULATE_FMPM", "1")
	}

	switch mode {
	case BusModeSystem:
		conn, err = dbus.ConnectSystemBus()
	default:
		conn, err = dbus.ConnectSessionBus()
	}
	if err != nil {
		return nil, fmt.Errorf("dbus connect: %w", err)
	}

	dbPath := resolveJournalPath(mode)

	j, err := transaction.NewJournal(dbPath)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("journal: %w", err)
	}

	backends := make(map[string]transaction.Backend)
	for _, mod := range extension.GetAll() {
		b, bErr := mod.NewBackend()
		if bErr != nil {
			log.Warn("module backend failed", "module", mod.Metadata().ID, "err", bErr)
			continue
		}
		backends[mod.Metadata().ID] = b
	}

	mgr := transaction.NewManager(j)
	for _, b := range backends {
		mgr.RegisterBackend(b)
	}

	authorizer := &auth.AllowAll{}

	snapDir := "/.snapshots"
	if simulate {
		snapDir = filepath.Join(os.TempDir(), "sysmanager-snapshots")
	}
	snapMgr := restore.NewManager(snapDir, simulate)
	hwBackend := hardware.New()

	return &Daemon{
		busMode:    mode,
		conn:       conn,
		manager:    mgr,
		journal:    j,
		authorizer: authorizer,
		simulate:   simulate,
		backends:   backends,
		snapMgr:    snapMgr,
		hwBackend:  hwBackend,
		modules:    extension.GetAll(),
	}, nil
}

func resolveJournalPath(mode BusMode) string {
	candidates := []string{}
	if mode == BusModeSystem {
		candidates = append(candidates, "/var/lib/sysmanager")
	}
	home, _ := os.UserHomeDir()
	candidates = append(candidates, filepath.Join(home, ".local", "share", "sysmanager"))

	for _, dir := range candidates {
		if err := os.MkdirAll(dir, 0755); err != nil {
			continue
		}
		testFile := filepath.Join(dir, ".write_test")
		if err := os.WriteFile(testFile, []byte{}, 0644); err != nil {
			continue
		}
		os.Remove(testFile)
		return filepath.Join(dir, "journal.db")
	}

	fallback := filepath.Join(home, ".local", "share", "sysmanager")
	os.MkdirAll(fallback, 0755)
	return filepath.Join(fallback, "journal.db")
}

func (d *Daemon) Start() error {
	reply, err := d.conn.RequestName(BusName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return fmt.Errorf("request name: %w", err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return fmt.Errorf("name %s already taken", BusName)
	}

	d.conn.Export(d, ObjectPath, Interface)

	busMode := "session"
	if d.busMode == BusModeSystem {
		busMode = "system"
	}

	log.Info("daemon started", "bus", busMode, "name", BusName, "path", ObjectPath, "sim", d.simulate)
	return nil
}

func (d *Daemon) Stop() {
	log.Info("daemon shutting down")
	if d.journal != nil {
		d.journal.Close()
	}
	if d.conn != nil {
		d.conn.Close()
	}
}

func (d *Daemon) Manager() *transaction.Manager {
	return d.manager
}

func (d *Daemon) logEvent(txID, eventType, payload string) {
	if d.journal == nil {
		return
	}
	if err := d.journal.LogEvent(txID, eventType, payload); err != nil {
		log.Warn("failed to log event", "tx_id", txID, "event", eventType, "err", err)
	}
}

// checkAuth wraps the authorizer and returns a DBus error if forbidden.
func (d *Daemon) checkAuth(method, target string) *dbus.Error {
	result := d.authorizer.Authorize(0, auth.Action{Method: method, Target: target})
	if !result.Allowed {
		log.Warn("authorization denied", "method", method, "target", target, "reason", result.Reason)
		return dbus.MakeFailedError(fmt.Errorf("authorization denied: %s", result.Reason))
	}
	return nil
}

// svcBackendFor returns the service backend with concrete type.
func (d *Daemon) svcBackendFor() interface {
	ListServices() ([]state.ServiceState, error)
} {
	if b, ok := d.backends["service"]; ok {
		return b.(interface {
			ListServices() ([]state.ServiceState, error)
		})
	}
	return nil
}

// configBackendFor returns the config backend with concrete type.
func (d *Daemon) configBackendFor() interface {
	ReadConfig(path string) (string, error)
} {
	if b, ok := d.backends["config"]; ok {
		return b.(interface {
			ReadConfig(path string) (string, error)
		})
	}
	return nil
}

// fmpmBackendFor returns the fmpm backend with concrete type.
func (d *Daemon) fmpmBackendFor() interface {
	SearchPackages(query string) ([]state.PackageState, error)
	SuggestPackages(name string) []string
	IsKnown(name string) bool
	PackageInfo(name string) (state.PackageState, error)
	RepoList() (string, error)
	RepoAdd(name, url string, priority int) error
	RepoRemove(name string) error
	RepoSync() error
} {
	if b, ok := d.backends["package"]; ok {
		return b.(interface {
			SearchPackages(query string) ([]state.PackageState, error)
			SuggestPackages(name string) []string
			IsKnown(name string) bool
			PackageInfo(name string) (state.PackageState, error)
			RepoList() (string, error)
			RepoAdd(name, url string, priority int) error
			RepoRemove(name string) error
			RepoSync() error
		})
	}
	return nil
}
