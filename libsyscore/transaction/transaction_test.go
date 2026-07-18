package transaction

import (
	"errors"
	"testing"

	"codeberg.org/flmp/sysmanager/libsyscore/state"
)

type mockHandler struct {
	action Action
}

func (h *mockHandler) Type() ActionType    { return h.action.Type }
func (h *mockHandler) Target() string      { return h.action.Target }
func (h *mockHandler) Description() string { return string(h.action.Type) + ":" + h.action.Target }

func (h *mockHandler) Validate(current *state.SystemState) error {
	return nil
}

func (h *mockHandler) Rollbackable() bool { return true }

func (h *mockHandler) Plan(current *state.SystemState) (*state.SystemState, error) {
	return h.Apply(current)
}

func (h *mockHandler) Apply(current *state.SystemState) (*state.SystemState, error) {
	next := copyStateForTest(current)
	if h.action.Type == ActionInstall {
		if next.Packages == nil {
			next.Packages = make(map[string]state.PackageState)
		}
		next.Packages[h.action.Target] = state.PackageState{Name: h.action.Target, Version: "1.0", Source: state.SourceOfficial}
	}
	if h.action.Type == ActionRemove {
		delete(next.Packages, h.action.Target)
	}
	return next, nil
}

func (h *mockHandler) Revert(current *state.SystemState) (*state.SystemState, error) {
	if h.action.Type == ActionInstall {
		next := copyStateForTest(current)
		delete(next.Packages, h.action.Target)
		return next, nil
	}
	if h.action.Type == ActionRemove {
		next := copyStateForTest(current)
		if next.Packages == nil {
			next.Packages = make(map[string]state.PackageState)
		}
		next.Packages[h.action.Target] = state.PackageState{Name: h.action.Target, Version: "1.0", Source: state.SourceOfficial}
		return next, nil
	}
	return current, nil
}

type mockBackend struct{}

func (m *mockBackend) Name() string { return "mock" }

func (m *mockBackend) CanHandle(act Action) bool {
	return act.Type == ActionInstall || act.Type == ActionRemove || act.Type == ActionEnable || act.Type == ActionDisable ||
		act.Type == ActionStart || act.Type == ActionStop || act.Type == ActionMask || act.Type == ActionUnmask ||
		act.Type == ActionModifyConfig
}

func (m *mockBackend) NewAction(action Action) (ActionHandler, error) {
	return &mockHandler{action: action}, nil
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

func TestCommitRejectsStaleStateVersion(t *testing.T) {
	mgr := newTestManager(t)

	tx1, err := mgr.Begin()
	if err != nil {
		t.Fatalf("Begin tx1: %v", err)
	}
	tx2, err := mgr.Begin()
	if err != nil {
		t.Fatalf("Begin tx2: %v", err)
	}
	if tx1.StateVersion != tx2.StateVersion {
		t.Fatalf("expected same version, got %d and %d", tx1.StateVersion, tx2.StateVersion)
	}

	// tx2 commits first — bumps the global state version
	if err := mgr.AddAction(tx2, Action{Type: ActionInstall, Target: "firefox"}); err != nil {
		t.Fatalf("AddAction: %v", err)
	}
	if err := mgr.Commit(tx2); err != nil {
		t.Fatalf("Commit tx2: %v", err)
	}

	// tx1 is now stale: its preview was computed against the old state
	if err := mgr.AddAction(tx1, Action{Type: ActionInstall, Target: "vim"}); err != nil {
		t.Fatalf("AddAction tx1: %v", err)
	}
	err = mgr.Commit(tx1)
	if !errors.Is(err, ErrStateChanged) {
		t.Fatalf("expected ErrStateChanged, got %v", err)
	}
	if tx1.Status != StatusFailed {
		t.Fatalf("expected failed, got %s", tx1.Status)
	}

	// a fresh transaction sees the new version and commits fine
	tx3, err := mgr.Begin()
	if err != nil {
		t.Fatalf("Begin tx3: %v", err)
	}
	if tx3.StateVersion != tx2.StateVersion+1 {
		t.Fatalf("expected version %d, got %d", tx2.StateVersion+1, tx3.StateVersion)
	}
	if err := mgr.AddAction(tx3, Action{Type: ActionInstall, Target: "vim"}); err != nil {
		t.Fatalf("AddAction tx3: %v", err)
	}
	if err := mgr.Commit(tx3); err != nil {
		t.Fatalf("Commit tx3: %v", err)
	}
}

func TestRollbackBumpsStateVersion(t *testing.T) {
	mgr := newTestManager(t)
	tx1, _ := mgr.Begin()
	mgr.AddAction(tx1, Action{Type: ActionInstall, Target: "firefox"})
	if err := mgr.Commit(tx1); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	if err := mgr.Rollback(tx1); err != nil {
		t.Fatalf("Rollback: %v", err)
	}

	tx2, err := mgr.Begin()
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	if tx2.StateVersion != tx1.StateVersion+2 {
		t.Fatalf("expected version %d after commit+rollback, got %d", tx1.StateVersion+2, tx2.StateVersion)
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
