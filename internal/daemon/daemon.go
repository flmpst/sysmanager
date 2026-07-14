package daemon

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/godbus/dbus/v5"
	cfgbackend "codeberg.org/flmp/sysmanager/internal/backend/config"
	fmpmbackend "codeberg.org/flmp/sysmanager/internal/backend/fmpm"
	svcbackend "codeberg.org/flmp/sysmanager/internal/backend/service"
	"codeberg.org/flmp/sysmanager/libsyscore/auth"
	"codeberg.org/flmp/sysmanager/libsyscore/hardware"
	"codeberg.org/flmp/sysmanager/libsyscore/log"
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
	fmpmBackend  *fmpmbackend.Backend
	configBackend *cfgbackend.Backend
	svcBackend  *svcbackend.Backend
	snapMgr     *restore.Manager
	hwBackend   *hardware.LinuxBackend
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

	mgr := transaction.NewManager(j)
	cfgB := cfgbackend.New()
	svcB := svcbackend.New()
	fmpmB := fmpmbackend.New("/var/lib/fmpm", "/var/cache/fmpm")
	mgr.RegisterBackend(cfgB)
	mgr.RegisterBackend(svcB)
	mgr.RegisterBackend(fmpmB)

	authorizer := &auth.AllowAll{}

	snapDir := "/.snapshots"
	if simulate {
		snapDir = filepath.Join(os.TempDir(), "sysmanager-snapshots")
	}
	snapMgr := restore.NewManager(snapDir, simulate)
	hwBackend := hardware.New()

	return &Daemon{
		busMode:       mode,
		conn:          conn,
		manager:       mgr,
		journal:       j,
		authorizer:    authorizer,
		simulate:      simulate,
		fmpmBackend:   fmpmB,
		configBackend: cfgB,
		svcBackend:    svcB,
		snapMgr:       snapMgr,
		hwBackend:     hwBackend,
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
