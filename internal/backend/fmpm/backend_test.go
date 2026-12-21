package fmpm

import (
	"testing"

	"github.com/flmpst/sysmanager/libsyscore/state"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
)

func newBackend(t *testing.T) *Backend {
	t.Helper()
	return NewSimulated()
}

func TestBackendName(t *testing.T) {
	b := newBackend(t)
	if b.Name() != "fmpm" {
		t.Fatalf("expected fmpm, got %s", b.Name())
	}
}

func TestBackendValidateInstall(t *testing.T) {
	b := newBackend(t)
	handler, err := b.NewAction(transaction.Action{Type: transaction.ActionInstall, Target: "firefox"})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	err = handler.Validate(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBackendValidateRemove(t *testing.T) {
	b := newBackend(t)
	handler, err := b.NewAction(transaction.Action{Type: transaction.ActionRemove, Target: "firefox"})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	err = handler.Validate(nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBackendValidateEmptyTarget(t *testing.T) {
	b := newBackend(t)
	handler, err := b.NewAction(transaction.Action{Type: transaction.ActionInstall, Target: ""})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	err = handler.Validate(nil)
	if err == nil {
		t.Fatal("expected error for empty target")
	}
}

func TestBackendValidateUnsupportedType(t *testing.T) {
	b := newBackend(t)
	_, err := b.NewAction(transaction.Action{Type: transaction.ActionEnable, Target: "sshd"})
	if err == nil {
		t.Fatal("expected error for enable action")
	}
}

func TestBackendApplyInstall(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	handler, err := b.NewAction(transaction.Action{Type: transaction.ActionInstall, Target: "firefox"})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}

	after, err := handler.Apply(before)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	pkg, ok := after.Packages["firefox:x86_64"]
	if !ok {
		t.Fatal("expected firefox in state")
	}
	if pkg.Version != "1.0" {
		t.Fatalf("expected version 1.0, got %s", pkg.Version)
	}
	if pkg.Source != state.SourceOfficial {
		t.Fatalf("expected official source, got %s", pkg.Source)
	}
}

func TestBackendApplyInstallWithParams(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	handler, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionInstall,
		Target: "python",
		Params: map[string]string{"version": "3.12", "arch": "arm64", "source": "community"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}

	after, err := handler.Apply(before)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	pkg := after.Packages["python:aarch64"]
	if pkg.Version != "3.12" {
		t.Fatalf("expected version 3.12, got %s", pkg.Version)
	}
	if pkg.Arch != "aarch64" {
		t.Fatalf("expected arch arm64, got %s", pkg.Arch)
	}
	if pkg.Source != state.SourceCommunity {
		t.Fatalf("expected community source, got %s", pkg.Source)
	}
}

func TestBackendApplyRemove(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	before.Packages["firefox"] = state.PackageState{Name: "firefox", Version: "1.0", Source: state.SourceOfficial}
	handler, err := b.NewAction(transaction.Action{Type: transaction.ActionRemove, Target: "firefox"})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}

	after, err := handler.Apply(before)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if _, ok := after.Packages["firefox"]; ok {
		t.Fatal("expected firefox to be removed")
	}
}

func TestBackendApplyRemoveNonExistent(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	handler, err := b.NewAction(transaction.Action{Type: transaction.ActionRemove, Target: "nonexistent"})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}

	// idempotent: removing a package that is not installed is a no-op
	next, err := handler.Apply(before)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if _, ok := next.Packages["nonexistent"]; ok {
		t.Fatal("unexpected package entry after no-op remove")
	}
}

func TestBackendRevertInstall(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	handler, err := b.NewAction(transaction.Action{Type: transaction.ActionInstall, Target: "curl"})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}

	afterApply, _ := handler.Apply(before)
	afterRevert, err := handler.Revert(afterApply)
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if _, ok := afterRevert.Packages["curl"]; ok {
		t.Fatal("expected curl to be removed after revert")
	}
}

func TestBackendRevertRemove(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	before.Packages["git"] = state.PackageState{Name: "git", Version: "2.0", Source: state.SourceOfficial}
	handler, err := b.NewAction(transaction.Action{Type: transaction.ActionRemove, Target: "git"})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}

	afterRemove, _ := handler.Apply(before)
	afterRevert, err := handler.Revert(afterRemove)
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}
	pkg, ok := afterRevert.Packages["git:x86_64"]
	if !ok {
		t.Fatal("expected git to be restored after revert")
	}
	if pkg.Version != "2.0" {
		t.Fatalf("expected version 2.0, got %s", pkg.Version)
	}
}

func TestBackendApplyPreservesExistingState(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	before.Services["sshd"] = state.ServiceState{Name: "sshd", Enabled: true, Running: true}
	handler, err := b.NewAction(transaction.Action{Type: transaction.ActionInstall, Target: "nginx"})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}

	after, _ := handler.Apply(before)
	if _, ok := after.Services["sshd"]; !ok {
		t.Fatal("sshd should still exist after package install")
	}
}

func TestBackendApplyMultipleInstall(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	handlerA, _ := b.NewAction(transaction.Action{Type: transaction.ActionInstall, Target: "a"})
	handlerB, _ := b.NewAction(transaction.Action{Type: transaction.ActionInstall, Target: "b"})

	after, _ := handlerA.Apply(before)
	after, _ = handlerB.Apply(after)

	if len(after.Packages) != 2 {
		t.Fatalf("expected 2 packages, got %d", len(after.Packages))
	}
}
