package restore

import (
	"os"
	"path/filepath"
	"testing"
)

func newTestManager(t *testing.T) *Manager {
	t.Helper()
	dir, err := os.MkdirTemp("", "restore-test-*")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	m := NewManager(filepath.Join(dir, "snapshots"), true)
	return m
}

func TestManagerCreate(t *testing.T) {
	m := newTestManager(t)
	snap, err := m.Create("/home", "test-snapshot")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if snap.ID == "" {
		t.Fatal("expected non-empty ID")
	}
	if snap.Subvol != "/home" {
		t.Fatalf("expected subvol /home, got %s", snap.Subvol)
	}
	if snap.Description != "test-snapshot" {
		t.Fatalf("expected description 'test-snapshot', got %s", snap.Description)
	}
	if !snap.ReadOnly {
		t.Fatal("expected read-only snapshot")
	}
}

func TestManagerCreateEmptySubvol(t *testing.T) {
	m := newTestManager(t)
	_, err := m.Create("", "empty")
	if err == nil {
		t.Fatal("expected error for empty subvol")
	}
}

func TestManagerList(t *testing.T) {
	m := newTestManager(t)

	snaps, err := m.List()
	if err != nil {
		t.Fatalf("List (empty): %v", err)
	}
	if len(snaps) != 0 {
		t.Fatalf("expected empty list, got %d", len(snaps))
	}

	m.Create("/home", "snap1")
	m.Create("/var", "snap2")

	snaps, err = m.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(snaps) != 2 {
		t.Fatalf("expected 2 snapshots, got %d", len(snaps))
	}
}

func TestManagerListOrder(t *testing.T) {
	m := newTestManager(t)

	m.Create("/a", "first")
	m.Create("/b", "second")

	snaps, _ := m.List()
	if len(snaps) < 2 {
		t.Fatal("expected at least 2 snapshots")
	}

	if snaps[0].CreatedAt.Before(snaps[1].CreatedAt) {
		t.Fatal("expected most recent first")
	}
}

func TestManagerRollback(t *testing.T) {
	m := newTestManager(t)
	snap, err := m.Create("/home", "pre-update")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := m.Rollback(snap.ID); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
}

func TestManagerRollbackNonExistent(t *testing.T) {
	m := newTestManager(t)
	err := m.Rollback("nonexistent")
	if err == nil {
		t.Fatal("expected error rolling back non-existent snapshot")
	}
}

func TestManagerDelete(t *testing.T) {
	m := newTestManager(t)
	snap, _ := m.Create("/home", "to-delete")

	if err := m.Delete(snap.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	snaps, _ := m.List()
	if len(snaps) != 0 {
		t.Fatalf("expected 0 snapshots after delete, got %d", len(snaps))
	}
}

func TestManagerDeleteNonExistent(t *testing.T) {
	m := newTestManager(t)
	err := m.Delete("nonexistent")
	if err == nil {
		t.Fatal("expected error deleting non-existent snapshot")
	}
}

func TestManagerFindSnapshot(t *testing.T) {
	m := newTestManager(t)
	snap, _ := m.Create("/opt", "find-me")

	found, err := m.findSnapshot(snap.ID)
	if err != nil {
		t.Fatalf("findSnapshot: %v", err)
	}
	if found.Description != "find-me" {
		t.Fatalf("expected 'find-me', got %s", found.Description)
	}
}

func TestManagerCreatePreservesMetadata(t *testing.T) {
	m := newTestManager(t)
	_, _ = m.Create("/home", "first")
	_, _ = m.Create("/var", "second")

	snaps, _ := m.List()
	if len(snaps) != 2 {
		t.Fatalf("expected 2 snapshots, got %d", len(snaps))
	}

	hasHome := false
	hasVar := false
	for _, s := range snaps {
		if s.Subvol == "/home" {
			hasHome = true
		}
		if s.Subvol == "/var" {
			hasVar = true
		}
	}
	if !hasHome {
		t.Fatal("expected /home in snapshots")
	}
	if !hasVar {
		t.Fatal("expected /var in snapshots")
	}
}

func TestManagerCreateMultipleSnapshotsSameSubvol(t *testing.T) {
	m := newTestManager(t)
	s1, _ := m.Create("/home", "backup-1")
	s2, _ := m.Create("/home", "backup-2")

	if s1.ID == s2.ID {
		t.Fatal("expected different IDs for different snapshots")
	}

	snaps, _ := m.List()
	count := 0
	for _, s := range snaps {
		if s.Subvol == "/home" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("expected 2 snapshots of /home, got %d", count)
	}
}

func TestManagerSimulatedOutput(t *testing.T) {
	m := newTestManager(t)

	capture := captureStdout(func() {
		m.Create("/boot", "sim-test")
		m.Rollback("does-not-exist")
	})

	if len(capture) == 0 {
		return
	}
}

func captureStdout(fn func()) []byte {
	r, w, _ := os.Pipe()
	stdout := os.Stdout
	os.Stdout = w

	fn()

	w.Close()
	os.Stdout = stdout
	out, _ := os.ReadFile(r.Name())
	r.Close()
	return out
}
