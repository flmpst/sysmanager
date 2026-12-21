package daemon

import (
	"encoding/json"
	"os"
	"testing"

	cfgbackend "github.com/flmpst/sysmanager/internal/backend/config"
	svcbackend "github.com/flmpst/sysmanager/internal/backend/service"
	"github.com/flmpst/sysmanager/libsyscore/auth"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
	"github.com/godbus/dbus/v5"
)

func newTestDaemon(t *testing.T) *Daemon {
	t.Helper()

	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatalf("dbus connect: %v", err)
	}

	j, err := transaction.NewJournal("file::memory:?cache=shared")
	if err != nil {
		conn.Close()
		t.Fatalf("journal: %v", err)
	}

	svcBackend := svcbackend.NewSimulated()
	cfgBackend := cfgbackend.NewSimulated()

	mgr := transaction.NewManager(j)
	mgr.RegisterBackend(cfgBackend)
	mgr.RegisterBackend(svcBackend)

	d := &Daemon{
		conn:       conn,
		manager:    mgr,
		journal:    j,
		authorizer: &auth.AllowAll{},
		svcB:       svcBackend,
		configB:    cfgBackend,
	}

	if err := d.Start(); err != nil {
		conn.Close()
		j.Close()
		t.Fatalf("start: %v", err)
	}

	t.Cleanup(func() {
		d.Stop()
	})

	return d
}

func addService(t *testing.T, d *Daemon, name string) {
	t.Helper()
	if err := d.CreateService("", name, "[Unit]\nDescription="+name+"\n[Service]\nExecStart=/usr/bin/"+name); err != nil {
		t.Fatalf("CreateService(%s): %v", name, err)
	}
}

func TestDaemonBeginTransaction(t *testing.T) {
	d := newTestDaemon(t)
	txID, err := d.BeginTransaction("", )
	if err != nil {
		t.Fatalf("BeginTransaction: %v", err)
	}
	if txID == "" {
		t.Fatal("expected non-empty transaction ID")
	}
}

func TestDaemonAddAction(t *testing.T) {
	d := newTestDaemon(t)
	addService(t, d, "sshd")
	txID, _ := d.BeginTransaction("", )

	err := d.AddAction("", txID, "enable", "sshd", "{}")
	if err != nil {
		t.Fatalf("AddAction: %v", err)
	}

	tx, _ := d.manager.Get(txID)
	if len(tx.Actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(tx.Actions))
	}
}

func TestDaemonAddActionWithParams(t *testing.T) {
	d := newTestDaemon(t)
	txID, _ := d.BeginTransaction("", )

	err := d.AddAction("", txID, "modify_config", "/etc/hostname", `{"content":"myhost"}`)
	if err != nil {
		t.Fatalf("AddAction: %v", err)
	}

	tx, _ := d.manager.Get(txID)
	if len(tx.Actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(tx.Actions))
	}
	if tx.Actions[0].Params["content"] != "myhost" {
		t.Fatalf("expected content param 'myhost', got %q", tx.Actions[0].Params["content"])
	}
}

func TestDaemonPreview(t *testing.T) {
	d := newTestDaemon(t)
	txID, _ := d.BeginTransaction("", )
	d.AddAction("", txID, "modify_config", "/etc/hostname", `{"content":"myhost"}`)

	result, err := d.Preview("", txID)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}

	var parsed struct {
		Entries []any `json:"entries"`
	}
	if err := json.Unmarshal([]byte(result), &parsed); err != nil {
		t.Fatalf("unmarshal preview: %v", err)
	}
	if len(parsed.Entries) == 0 {
		t.Fatal("expected entries in preview")
	}
}

func TestDaemonCommit(t *testing.T) {
	d := newTestDaemon(t)
	addService(t, d, "sshd")
	txID, _ := d.BeginTransaction("", )
	d.AddAction("", txID, "enable", "sshd", "{}")

	_, err := d.Commit("", txID)
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}

	tx, _ := d.manager.Get(txID)
	if tx.Status != transaction.StatusCommitted {
		t.Fatalf("expected committed, got %s", tx.Status)
	}
}

func TestDaemonRollback(t *testing.T) {
	d := newTestDaemon(t)
	txID, _ := d.BeginTransaction("", )
	d.AddAction("", txID, "modify_config", "/etc/test.conf", `{"content":"v2"}`)
	_, _ = d.Commit("", txID)

	err := d.Rollback("", txID)
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}

	tx, _ := d.manager.Get(txID)
	if tx.Status != transaction.StatusRolledBack {
		t.Fatalf("expected rolled_back, got %s", tx.Status)
	}
}

func TestDaemonHistory(t *testing.T) {
	d := newTestDaemon(t)
	addService(t, d, "sshd")
	txID, _ := d.BeginTransaction("", )
	d.AddAction("", txID, "enable", "sshd", "{}")
	d.Commit("", txID)

	result, err := d.History("", )
	if err != nil {
		t.Fatalf("History: %v", err)
	}

	var txs []any
	if err := json.Unmarshal([]byte(result), &txs); err != nil {
		t.Fatalf("unmarshal history: %v", err)
	}
	if len(txs) == 0 {
		t.Fatal("expected at least one transaction")
	}
}

func TestDaemonFullFlow(t *testing.T) {
	d := newTestDaemon(t)
	addService(t, d, "sshd")

	txID, err := d.BeginTransaction("", )
	if err != nil {
		t.Fatalf("begin: %v", err)
	}

	if err := d.AddAction("", txID, "modify_config", "/etc/hostname", `{"content":"testhost"}`); err != nil {
		t.Fatalf("add config: %v", err)
	}
	if err := d.AddAction("", txID, "enable", "sshd", "{}"); err != nil {
		t.Fatalf("add service: %v", err)
	}

	preview, err := d.Preview("", txID)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if len(preview) == 0 {
		t.Fatal("expected non-empty preview")
	}

	if _, err := d.Commit("", txID); err != nil {
		t.Fatalf("commit: %v", err)
	}

	tx, _ := d.manager.Get(txID)
	if tx.StateAfter == nil {
		t.Fatal("expected state_after after commit")
	}
	if _, ok := tx.StateAfter.Configs["/etc/hostname"]; !ok {
		t.Fatal("expected /etc/hostname in state_after")
	}
	if _, ok := tx.StateAfter.Services["sshd"]; !ok {
		t.Fatal("expected sshd in state_after")
	}

	if err := d.Rollback("", txID); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	history, err := d.History("", )
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	var txs []any
	json.Unmarshal([]byte(history), &txs)
	if len(txs) == 0 {
		t.Fatal("expected history entries")
	}
}

func TestDaemonAddActionNonPendingFails(t *testing.T) {
	d := newTestDaemon(t)
	addService(t, d, "sshd")
	txID, _ := d.BeginTransaction("", )
	d.AddAction("", txID, "enable", "sshd", "{}")
	d.Commit("", txID)

	err := d.AddAction("", txID, "enable", "ftp", "{}")
	if err == nil {
		t.Fatal("expected error adding action to committed transaction")
	}
}

func TestDaemonCommitNonPendingFails(t *testing.T) {
	d := newTestDaemon(t)
	txID, _ := d.BeginTransaction("", )

	_, err := d.Commit("", txID)
	if err != nil {
		t.Fatalf("first commit: %v", err)
	}

	_, err = d.Commit("", txID)
	if err == nil {
		t.Fatal("expected error committing already committed transaction")
	}
}

func TestDaemonBeginMultipleTransactions(t *testing.T) {
	d := newTestDaemon(t)
	tx1, _ := d.BeginTransaction("", )
	tx2, _ := d.BeginTransaction("", )

	if tx1 == tx2 {
		t.Fatal("expected different transaction IDs")
	}
}

func TestDaemonHistoryReturnsEmptyArray(t *testing.T) {
	d := newTestDaemon(t)
	result, err := d.History("", )
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if result != "[]" {
		t.Fatalf("expected empty array, got %s", result)
	}
}

func TestDaemonEnvironmentVariables(t *testing.T) {
	os.Setenv("SYSMGR_SIMULATE_SERVICE", "1")
	os.Setenv("SYSMGR_SIMULATE_CONFIG", "1")
	defer os.Unsetenv("SYSMGR_SIMULATE_SERVICE")
	defer os.Unsetenv("SYSMGR_SIMULATE_CONFIG")

	d := newTestDaemon(t)
	txID, _ := d.BeginTransaction("", )
	err := d.AddAction("", txID, "modify_config", "/etc/test.conf", `{"content":"data"}`)
	if err != nil {
		t.Fatalf("AddAction: %v", err)
	}
}
