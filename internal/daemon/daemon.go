package daemon

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/flmpst/sysmanager/internal/backend/boot"
	"github.com/flmpst/sysmanager/internal/backend/config"
	"github.com/flmpst/sysmanager/internal/backend/container"
	"github.com/flmpst/sysmanager/internal/backend/fmpm"
	"github.com/flmpst/sysmanager/internal/backend/network"
	"github.com/flmpst/sysmanager/internal/backend/packagekit"
	"github.com/flmpst/sysmanager/internal/backend/service"
	"github.com/flmpst/sysmanager/libsyscore/auth"
	"github.com/flmpst/sysmanager/libsyscore/extension"
	"github.com/flmpst/sysmanager/libsyscore/hardware"
	"github.com/flmpst/sysmanager/libsyscore/log"
	"github.com/flmpst/sysmanager/libsyscore/restore"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
	"github.com/godbus/dbus/v5"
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
	busMode    BusMode
	conn       *dbus.Conn
	manager    *transaction.Manager
	journal    *transaction.Journal
	authorizer auth.Authorizer
	simulate   bool
	backends   map[string]transaction.Backend
	fmpmB      *fmpm.Backend
	pkB        *packagekit.Backend
	configB    *config.Backend
	svcB       *service.Backend
	snapMgr    *restore.Manager
	hwBackend  *hardware.LinuxBackend
	netClient  *network.Client
	ctClient   *container.Client
	bootClient *boot.Client
	modules    []extension.Module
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
		os.Setenv("SYSMGR_SIMULATE_PACKAGEKIT", "1")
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

	authorizer := selectAuthorizer(mode, simulate)

	snapDir := "/.snapshots"
	if simulate {
		snapDir = filepath.Join(os.TempDir(), "sysmanager-snapshots")
	}
	snapMgr := restore.NewManager(snapDir, simulate)
	hwBackend := hardware.New()
	netClient := network.New()
	ctClient := container.New()
	bootClient := boot.New()

	fmpmB, _ := backends["fmpm"].(*fmpm.Backend)
	pkB, _ := backends["package"].(*packagekit.Backend)
	configB, _ := backends["config"].(*config.Backend)
	svcB, _ := backends["service"].(*service.Backend)

	return &Daemon{
		busMode:    mode,
		conn:       conn,
		manager:    mgr,
		journal:    j,
		authorizer: authorizer,
		simulate:   simulate,
		backends:   backends,
		fmpmB:      fmpmB,
		pkB:        pkB,
		configB:    configB,
		svcB:       svcB,
		snapMgr:    snapMgr,
		hwBackend:  hwBackend,
		netClient:  netClient,
		ctClient:   ctClient,
		bootClient: bootClient,
		modules:    extension.GetAll(),
	}, nil
}

// selectAuthorizer picks the authorization backend. Simulation mode always
// allows everything. On the system bus we use polkit; when the polkit
// authority is unreachable the authorizer itself fails open with a warning
// (so minimal/dev systems stay usable). Session-bus development mode and
// non-Linux platforms allow everything.
func selectAuthorizer(mode BusMode, simulate bool) auth.Authorizer {
	if simulate || os.Getenv("SYSMGR_NO_POLKIT") == "1" {
		return &auth.AllowAll{}
	}
	if mode == BusModeSystem {
		if pk := auth.NewPolkit(); pk != nil {
			log.Info("authorization via polkit")
			return pk
		}
		log.Warn("polkit/system bus unavailable for authorization — allowing all callers")
	}
	return &auth.AllowAll{}
}

func resolveJournalPath(mode BusMode) string {	candidates := []string{}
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
	if pk, ok := d.authorizer.(*auth.PolkitAuthorizer); ok {
		pk.Close()
	}
	if d.fmpmB != nil {
		d.fmpmB.Close()
	}
	if d.journal != nil {
		d.journal.Close()
	}
	if d.conn != nil {
		d.conn.Close()
	}
}

// autoSnapshot creates a pre-commit snapshot when enabled and prunes old
// automatic snapshots. Retention: keep the 3 most recent auto snapshots,
// or only 1 when the snapshots filesystem is critically small (<1 GiB free).
// Failures are logged but never abort the commit.
func (d *Daemon) autoSnapshot(txID string) {
	if os.Getenv("SYSMGR_AUTO_SNAPSHOT") == "0" {
		return
	}
	if d.snapMgr == nil {
		return
	}
	snap, err := d.snapMgr.CreateAuto("/", "auto: pre-commit "+txID)
	if err != nil {
		log.Warn("auto snapshot failed", "tx_id", txID, "err", err)
		return
	}
	log.Info("auto snapshot created", "id", snap.ID, "tx_id", txID)

	keep := 3
	if free := d.snapMgr.FreeSpace(); free >= 0 && free < 1<<30 {
		keep = 1
	}
	if err := d.snapMgr.PruneAuto(keep); err != nil {
		log.Warn("auto snapshot prune failed", "err", err)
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
func (d *Daemon) checkAuth(sender dbus.Sender, method, target string) *dbus.Error {
	return d.checkAuthDetails(sender, method, target, nil)
}

// checkAuthDetails is checkAuth with extra context forwarded to polkit.
func (d *Daemon) checkAuthDetails(sender dbus.Sender, method, target string, extra map[string]string) *dbus.Error {
	result := d.authorizer.Authorize(sender, auth.Action{Method: method, Target: target, Extra: extra})
	if !result.Allowed {
		log.Warn("authorization denied", "sender", sender, "method", method, "target", target, "reason", result.Reason)
		return dbus.MakeFailedError(fmt.Errorf("authorization denied: %s", result.Reason))
	}
	return nil
}
