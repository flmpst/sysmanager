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

func newHandler(t *testing.T, b *Backend, act transaction.Action) transaction.ActionHandler {
	t.Helper()
	h, err := b.NewAction(act)
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	return h
}

func mkState(services ...string) *state.SystemState {
	s := state.NewSystemState()
	s.Services = make(map[string]state.ServiceState)
	for _, name := range services {
		s.Services[name] = state.ServiceState{Name: name}
	}
	return s
}

func TestBackendValidateEnable(t *testing.T) {
	b := newBackend(t)
	h := newHandler(t, b, transaction.Action{Type: transaction.ActionEnable, Target: "sshd"})
	err := h.Validate(mkState("sshd"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBackendValidateEmptyTarget(t *testing.T) {
	b := newBackend(t)
	h := newHandler(t, b, transaction.Action{Type: transaction.ActionEnable, Target: ""})
	err := h.Validate(mkState("sshd"))
	if err == nil {
		t.Fatal("expected error for empty target")
	}
}

func TestBackendValidateUnsupportedType(t *testing.T) {
	b := newBackend(t)
	_, err := b.NewAction(transaction.Action{Type: transaction.ActionInstall, Target: "sshd"})
	if err == nil {
		t.Fatal("expected error for install action")
	}
}

func TestBackendValidateDisable(t *testing.T) {
	b := newBackend(t)
	h := newHandler(t, b, transaction.Action{Type: transaction.ActionDisable, Target: "bluetooth"})
	err := h.Validate(mkState("bluetooth"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBackendApplyEnableCreatesState(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	h := newHandler(t, b, transaction.Action{Type: transaction.ActionEnable, Target: "docker"})

	after, err := h.Apply(before)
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
	h := newHandler(t, b, transaction.Action{Type: transaction.ActionDisable, Target: "docker"})

	after, err := h.Apply(before)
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
	h := newHandler(t, b, transaction.Action{Type: transaction.ActionEnable, Target: "cups"})

	afterApply, _ := h.Apply(before)
	afterRevert, err := h.Revert(afterApply)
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
	h := newHandler(t, b, transaction.Action{Type: transaction.ActionDisable, Target: "ftp"})

	afterDisable, _ := h.Apply(before)
	afterRevert, err := h.Revert(afterDisable)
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
	h := newHandler(t, b, transaction.Action{Type: transaction.ActionEnable, Target: "nginx"})

	after, _ := h.Apply(before)
	if _, ok := after.Services["sshd"]; !ok {
		t.Fatal("sshd should still exist after adding nginx")
	}
	if !after.Services["sshd"].Enabled {
		t.Fatal("sshd should still be enabled")
	}
}
