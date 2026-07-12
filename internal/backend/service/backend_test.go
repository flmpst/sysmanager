package service

import (
	"testing"

	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

func newBackend(t *testing.T) *Backend {
	t.Helper()
	return NewSimulated()
}

func TestBackendName(t *testing.T) {
	b := newBackend(t)
	if b.Name() != "service" {
		t.Fatalf("expected service, got %s", b.Name())
	}
}

func TestBackendValidateEnable(t *testing.T) {
	b := newBackend(t)
	err := b.Validate(transaction.Action{Type: transaction.ActionEnable, Target: "sshd"}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBackendValidateEmptyTarget(t *testing.T) {
	b := newBackend(t)
	err := b.Validate(transaction.Action{Type: transaction.ActionEnable, Target: ""}, nil)
	if err == nil {
		t.Fatal("expected error for empty target")
	}
}

func TestBackendValidateUnsupportedType(t *testing.T) {
	b := newBackend(t)
	err := b.Validate(transaction.Action{Type: transaction.ActionInstall, Target: "sshd"}, nil)
	if err == nil {
		t.Fatal("expected error for install action")
	}
}

func TestBackendValidateDisable(t *testing.T) {
	b := newBackend(t)
	err := b.Validate(transaction.Action{Type: transaction.ActionDisable, Target: "bluetooth"}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBackendApplyEnableCreatesState(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()

	after, err := b.Apply(before, transaction.Action{Type: transaction.ActionEnable, Target: "docker"})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	svc, ok := after.Services["docker"]
	if !ok {
		t.Fatal("expected docker service in state")
	}
	if !svc.Enabled {
		t.Fatal("expected docker to be enabled")
	}
}

func TestBackendApplyDisableCreatesState(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	before.Services["docker"] = state.ServiceState{Name: "docker", Enabled: true, Running: true}

	after, err := b.Apply(before, transaction.Action{Type: transaction.ActionDisable, Target: "docker"})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	svc := after.Services["docker"]
	if svc.Enabled {
		t.Fatal("expected docker to be disabled")
	}
}

func TestBackendRevertEnable(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()

	afterApply, _ := b.Apply(before, transaction.Action{Type: transaction.ActionEnable, Target: "cups"})
	afterRevert, err := b.Revert(afterApply, transaction.Action{Type: transaction.ActionEnable, Target: "cups"})
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}
	svc := afterRevert.Services["cups"]
	if svc.Enabled {
		t.Fatal("expected cups to be disabled after revert")
	}
}

func TestBackendRevertDisable(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	before.Services["ftp"] = state.ServiceState{Name: "ftp", Enabled: true, Running: true}

	afterDisable, _ := b.Apply(before, transaction.Action{Type: transaction.ActionDisable, Target: "ftp"})
	afterRevert, err := b.Revert(afterDisable, transaction.Action{Type: transaction.ActionDisable, Target: "ftp"})
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}
	svc := afterRevert.Services["ftp"]
	if !svc.Enabled {
		t.Fatal("expected ftp to be enabled after revert")
	}
}

func TestBackendApplyPreservesExistingServices(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	before.Services["sshd"] = state.ServiceState{Name: "sshd", Enabled: true, Running: true}

	after, _ := b.Apply(before, transaction.Action{Type: transaction.ActionEnable, Target: "nginx"})
	if _, ok := after.Services["sshd"]; !ok {
		t.Fatal("sshd should still exist after adding nginx")
	}
	if !after.Services["sshd"].Enabled {
		t.Fatal("sshd should still be enabled")
	}
}
