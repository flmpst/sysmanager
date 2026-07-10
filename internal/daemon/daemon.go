package daemon

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/godbus/dbus/v5"
	cfgbackend "github.com/twlfo/sysmanager/internal/backend/config"
	svcbackend "github.com/twlfo/sysmanager/internal/backend/service"
	"github.com/twlfo/sysmanager/libsyscore/auth"
	"github.com/twlfo/sysmanager/libsyscore/transaction"
)

const (
	BusName    = "org.flmp.SysManager"
	ObjectPath = "/org/flmp/SysManager"
	Interface  = "org.flmp.SysManager"
)

type Daemon struct {
	conn       *dbus.Conn
	manager    *transaction.Manager
	journal    *transaction.Journal
	authorizer auth.Authorizer
}

func New() (*Daemon, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("dbus connect: %w", err)
	}

	home, _ := os.UserHomeDir()
	dbDir := filepath.Join(home, ".local", "share", "sysmanager")
	os.MkdirAll(dbDir, 0755)
	dbPath := filepath.Join(dbDir, "journal.db")

	j, err := transaction.NewJournal(dbPath)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("journal: %w", err)
	}

	mgr := transaction.NewManager(j)
	mgr.RegisterBackend(cfgbackend.New())
	mgr.RegisterBackend(svcbackend.New())

	// Development: AllowAll. Production: swap with PolkitAuthorizer.
	authorizer := &auth.AllowAll{}

	return &Daemon{
		conn:       conn,
		manager:    mgr,
		journal:    j,
		authorizer: authorizer,
	}, nil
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

	fmt.Printf("sysmanagerd: bus %s, path %s\n", BusName, ObjectPath)
	return nil
}

func (d *Daemon) Stop() {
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

// checkAuth wraps the authorizer and returns a DBus error if forbidden.
// callerUID will be wired to real D-Bus caller identity in production.
func (d *Daemon) checkAuth(method, target string) *dbus.Error {
	result := d.authorizer.Authorize(0, auth.Action{Method: method, Target: target})
	if !result.Allowed {
		return dbus.MakeFailedError(fmt.Errorf("authorization denied: %s", result.Reason))
	}
	return nil
}
