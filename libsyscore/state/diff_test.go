package state

import (
	"testing"
)

func TestDiffEmptyStates(t *testing.T) {
	a := NewSystemState()
	b := NewSystemState()
	d := a.Diff(b)
	if d.HasChanges() {
		t.Fatal("expected no changes between empty states")
	}
}

func TestDiffAddedPackage(t *testing.T) {
	a := NewSystemState()
	b := NewSystemState()
	b.Packages["firefox"] = PackageState{Name: "firefox", Version: "130.0", Source: SourceOfficial}

	d := a.Diff(b)
	if !d.HasChanges() {
		t.Fatal("expected changes")
	}
	if len(d.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(d.Entries))
	}
	if d.Entries[0].Type != DiffAdded {
		t.Fatalf("expected added, got %s", d.Entries[0].Type)
	}
	if d.Entries[0].Key != "firefox" {
		t.Fatalf("expected firefox, got %s", d.Entries[0].Key)
	}
}

func TestDiffRemovedPackage(t *testing.T) {
	a := NewSystemState()
	a.Packages["firefox"] = PackageState{Name: "firefox", Version: "130.0", Source: SourceOfficial}
	b := NewSystemState()

	d := a.Diff(b)
	if len(d.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(d.Entries))
	}
	if d.Entries[0].Type != DiffRemoved {
		t.Fatalf("expected removed, got %s", d.Entries[0].Type)
	}
}

func TestDiffChangedVersion(t *testing.T) {
	a := NewSystemState()
	a.Packages["firefox"] = PackageState{Name: "firefox", Version: "130.0", Source: SourceOfficial}
	b := NewSystemState()
	b.Packages["firefox"] = PackageState{Name: "firefox", Version: "131.0", Source: SourceOfficial}

	d := a.Diff(b)
	if len(d.Entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(d.Entries))
	}
	if d.Entries[0].Type != DiffChanged {
		t.Fatalf("expected changed, got %s", d.Entries[0].Type)
	}
	if d.Entries[0].Field != "version" {
		t.Fatalf("expected version field, got %s", d.Entries[0].Field)
	}
}

func TestDiffServiceChange(t *testing.T) {
	a := NewSystemState()
	a.Services["sshd"] = ServiceState{Name: "sshd", Enabled: false, Running: false}
	b := NewSystemState()
	b.Services["sshd"] = ServiceState{Name: "sshd", Enabled: true, Running: true}

	d := a.Diff(b)
	if len(d.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(d.Entries))
	}
	if d.Entries[0].Component != "services" {
		t.Fatalf("expected services component, got %s", d.Entries[0].Component)
	}
	if d.Entries[0].Field != "enabled" {
		t.Fatalf("expected enabled field, got %s", d.Entries[0].Field)
	}
	if d.Entries[1].Field != "running" {
		t.Fatalf("expected running field, got %s", d.Entries[1].Field)
	}
}

func TestDiffJSON(t *testing.T) {
	a := NewSystemState()
	b := NewSystemState()
	b.Packages["vim"] = PackageState{Name: "vim", Version: "9.1", Source: SourceOfficial}

	d := a.Diff(b)
	j := d.JSON()
	if j == "" {
		t.Fatal("expected non-empty JSON")
	}
}
