package transaction

import (
	"testing"

	"codeberg.org/flmp/sysmanager/libsyscore/state"
)

type mockBackend struct{}

func (m *mockBackend) Name() string { return "mock" }

func (m *mockBackend) CanHandle(act Action) bool {
	return act.Type == ActionInstall || act.Type == ActionRemove || act.Type == ActionEnable || act.Type == ActionDisable ||
		act.Type == ActionStart || act.Type == ActionStop || act.Type == ActionMask || act.Type == ActionUnmask ||
		act.Type == ActionModifyConfig
}

func (m *mockBackend) Validate(act Action, current *state.SystemState) error {
	return nil
}

func (m *mockBackend) Plan(current *state.SystemState, act Action) (*state.SystemState, error) {
	return m.Apply(current, act)
}

func (m *mockBackend) Apply(current *state.SystemState, act Action) (*state.SystemState, error) {
	next := copyStateForTest(current)
	if act.Type == ActionInstall {
		if next.Packages == nil {
			next.Packages = make(map[string]state.PackageState)
		}
		next.Packages[act.Target] = state.PackageState{Name: act.Target, Version: "1.0", Source: state.SourceOfficial}
	}
	if act.Type == ActionRemove {
		delete(next.Packages, act.Target)
	}
	return next, nil
}

func (m *mockBackend) Revert(current *state.SystemState, act Action) (*state.SystemState, error) {
	if act.Type == ActionInstall {
		next := copyStateForTest(current)
		delete(next.Packages, act.Target)
		return next, nil
	}
	if act.Type == ActionRemove {
		next := copyStateForTest(current)
		if next.Packages == nil {
			next.Packages = make(map[string]state.PackageState)
		}
		next.Packages[act.Target] = state.PackageState{Name: act.Target, Version: "1.0", Source: state.SourceOfficial}
		return next, nil
	}
	return current, nil
}

func copyStateForTest(s *state.SystemState) *state.SystemState {
	next := state.NewSystemState()
	if s == nil {
		return next
	}
	for k, v := range s.Packages {
		next.Packages[k] = v
	}
	for k, v := range s.Configs {
		next.Configs[k] = v
	}
	for k, v := range s.Services {
		next.Services[k] = v
	}
	next.Boot = s.Boot
	return next
}

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	j, err := NewJournal("file::memory:?cache=shared")
	if err != nil {
		t.Fatalf("journal: %v", err)
	}
	t.Cleanup(func() { j.Close() })
	mgr := NewManager(j)
	mgr.RegisterBackend(&mockBackend{})
	return mgr
}

func TestBeginTransaction(t *testing.T) {
	mgr := newTestManager(t)
	tx, err := mgr.Begin()
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if tx.ID == "" {
		t.Fatal("expected non-empty transaction ID")
	}
	if tx.Status != StatusPending {
		t.Fatalf("expected pending, got %s", tx.Status)
	}
}

func TestAddAction(t *testing.T) {
	mgr := newTestManager(t)
	tx, _ := mgr.Begin()
	err := mgr.AddAction(tx, Action{Type: ActionInstall, Target: "firefox"})
	if err != nil {
		t.Fatalf("AddAction: %v", err)
	}
	if len(tx.Actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(tx.Actions))
	}
	if tx.Actions[0].Target != "firefox" {
		t.Fatalf("expected firefox, got %s", tx.Actions[0].Target)
	}
}

func TestPreviewShowsChanges(t *testing.T) {
	mgr := newTestManager(t)
	tx, _ := mgr.Begin()
	mgr.AddAction(tx, Action{Type: ActionInstall, Target: "firefox"})
	diff, err := mgr.Preview(tx)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if !diff.HasChanges() {
		t.Fatal("expected changes in diff")
	}
	if diff.Entries[0].Key != "firefox" {
		t.Fatalf("expected firefox, got %s", diff.Entries[0].Key)
	}
}

func TestCommitChangesState(t *testing.T) {
	mgr := newTestManager(t)
	tx, _ := mgr.Begin()
	mgr.AddAction(tx, Action{Type: ActionInstall, Target: "firefox"})

	if err := mgr.Commit(tx); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if tx.Status != StatusCommitted {
		t.Fatalf("expected committed, got %s", tx.Status)
	}
	if tx.StateAfter == nil {
		t.Fatal("expected state_after")
	}
	if _, ok := tx.StateAfter.Packages["firefox"]; !ok {
		t.Fatal("expected firefox in state_after")
	}
}

func TestCommitFailsOnNonPending(t *testing.T) {
	mgr := newTestManager(t)
	tx, _ := mgr.Begin()
	mgr.AddAction(tx, Action{Type: ActionInstall, Target: "firefox"})
	mgr.Commit(tx)

	err := mgr.Commit(tx)
	if err == nil {
		t.Fatal("expected error committing already committed transaction")
	}
}

func TestRollbackRestoresState(t *testing.T) {
	mgr := newTestManager(t)
	tx, _ := mgr.Begin()
	mgr.AddAction(tx, Action{Type: ActionInstall, Target: "firefox"})
	mgr.Commit(tx)

	if err := mgr.Rollback(tx); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if tx.Status != StatusRolledBack {
		t.Fatalf("expected rolled_back, got %s", tx.Status)
	}
	if _, ok := tx.StateAfter.Packages["firefox"]; ok {
		t.Fatal("expected firefox to be removed after rollback")
	}
}

func TestHistory(t *testing.T) {
	mgr := newTestManager(t)

	tx1, _ := mgr.Begin()
	mgr.AddAction(tx1, Action{Type: ActionInstall, Target: "a"})
	mgr.Commit(tx1)

	tx2, _ := mgr.Begin()
	mgr.AddAction(tx2, Action{Type: ActionInstall, Target: "b"})
	mgr.Commit(tx2)

	history, err := mgr.History()
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(history) != 2 {
		t.Fatalf("expected 2, got %d", len(history))
	}
}

func TestPersistAndLoad(t *testing.T) {
	mgr := newTestManager(t)
	tx, _ := mgr.Begin()
	mgr.AddAction(tx, Action{Type: ActionInstall, Target: "vim"})
	mgr.Commit(tx)

	loaded, err := mgr.Get(tx.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if loaded.Status != StatusCommitted {
		t.Fatalf("expected committed, got %s", loaded.Status)
	}
	if len(loaded.Actions) != 1 {
		t.Fatalf("expected 1 action, got %d", len(loaded.Actions))
	}
}
