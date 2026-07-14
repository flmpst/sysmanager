package config

import (
	"os"
	"path/filepath"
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
	if b.Name() != "config" {
		t.Fatalf("expected config, got %s", b.Name())
	}
}

func TestBackendValidateModifyConfig(t *testing.T) {
	b := newBackend(t)
	handler, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "/etc/hostname",
		Params: map[string]string{"content": "myhost"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	if err := handler.Validate(nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestBackendValidateEmptyTarget(t *testing.T) {
	b := newBackend(t)
	handler, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "",
		Params: map[string]string{"content": "data"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	if err := handler.Validate(nil); err == nil {
		t.Fatal("expected error for empty target")
	}
}

func TestBackendValidateRelativePath(t *testing.T) {
	b := newBackend(t)
	handler, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "etc/hostname",
		Params: map[string]string{"content": "data"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	if err := handler.Validate(nil); err == nil {
		t.Fatal("expected error for relative path")
	}
}

func TestBackendValidateMissingContent(t *testing.T) {
	b := newBackend(t)
	handler, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "/etc/hostname",
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	if err := handler.Validate(nil); err == nil {
		t.Fatal("expected error for missing content")
	}
}

func TestBackendValidateUnsupportedType(t *testing.T) {
	b := newBackend(t)
	_, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionInstall,
		Target: "/etc/hostname",
		Params: map[string]string{"content": "data"},
	})
	if err == nil {
		t.Fatal("expected error for install action")
	}
}

func TestBackendApplyCreatesState(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()

	handler, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "/etc/hostname",
		Params: map[string]string{"content": "myhost\n"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	after, err := handler.Apply(before)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	cfg, ok := after.Configs["/etc/hostname"]
	if !ok {
		t.Fatal("expected /etc/hostname in state")
	}
	if string(cfg.Content) != "myhost\n" {
		t.Fatalf("expected content 'myhost\\n', got %q", string(cfg.Content))
	}
	if cfg.Checksum == "" {
		t.Fatal("expected non-empty checksum")
	}
}

func TestBackendApplyWithMode(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()

	handler, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "/etc/ssh/sshd_config",
		Params: map[string]string{"content": "Port 2222\n", "mode": "0600"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	after, err := handler.Apply(before)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	cfg, ok := after.Configs["/etc/ssh/sshd_config"]
	if !ok {
		t.Fatal("expected /etc/ssh/sshd_config in state")
	}
	if cfg.Mode != 0600 {
		t.Fatalf("expected mode 0600, got %o", cfg.Mode)
	}
}

func TestBackendRevertRestoresPreviousState(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	before.Configs["/etc/hostname"] = state.ConfigFileState{
		Path:    "/etc/hostname",
		Content: []byte("original\n"),
	}

	handlerApply, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "/etc/hostname",
		Params: map[string]string{"content": "newhost\n"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	afterApply, err := handlerApply.Apply(before)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if string(afterApply.Configs["/etc/hostname"].Content) != "newhost\n" {
		t.Fatalf("expected newhost, got %q", string(afterApply.Configs["/etc/hostname"].Content))
	}

	handlerRevert, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "/etc/hostname",
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	afterRevert, err := handlerRevert.Revert(afterApply)
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}

	cfg, ok := afterRevert.Configs["/etc/hostname"]
	if !ok {
		t.Fatal("expected /etc/hostname in state after revert")
	}
	if string(cfg.Content) != "original\n" {
		t.Fatalf("expected original content after revert, got %q", string(cfg.Content))
	}
}

func TestBackendApplyPreservesExistingState(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()
	before.Services["sshd"] = state.ServiceState{Name: "sshd", Enabled: true, Running: true}

	handler, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "/etc/hostname",
		Params: map[string]string{"content": "myhost\n"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	after, err := handler.Apply(before)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if _, ok := after.Services["sshd"]; !ok {
		t.Fatal("sshd should still exist after config change")
	}
}

func TestBackendRealWriteAndRevert(t *testing.T) {
	dir := t.TempDir()
	testFile := filepath.Join(dir, "test.conf")
	originalContent := "original\n"
	if err := os.WriteFile(testFile, []byte(originalContent), 0644); err != nil {
		t.Fatal(err)
	}

	b := &Backend{simulate: false, backupRoot: filepath.Join(dir, "backups"), backups: make(map[string][]byte)}

	before := state.NewSystemState()
	handlerApply, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: testFile,
		Params: map[string]string{"content": "modified\n"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	after, err := handlerApply.Apply(before)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	data, _ := os.ReadFile(testFile)
	if string(data) != "modified\n" {
		t.Fatalf("expected modified content, got %q", string(data))
	}

	handlerRevert, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: testFile,
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	reverted, err := handlerRevert.Revert(after)
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}

	data, _ = os.ReadFile(testFile)
	if string(data) != originalContent {
		t.Fatalf("expected original content %q after revert, got %q", originalContent, string(data))
	}

	cfg, ok := reverted.Configs[testFile]
	if !ok {
		t.Fatal("expected testFile in reverted state")
	}
	if string(cfg.Content) != originalContent {
		t.Fatalf("expected original content in state, got %q", string(cfg.Content))
	}
}

func TestBackendConflictDetection(t *testing.T) {
	dir := t.TempDir()
	testFile := filepath.Join(dir, "important.conf")
	if err := os.WriteFile(testFile, []byte("original\n"), 0644); err != nil {
		t.Fatal(err)
	}

	b := &Backend{simulate: false, backupRoot: filepath.Join(dir, "backups"), backups: make(map[string][]byte)}

	before := state.NewSystemState()

	if err := os.WriteFile(testFile, []byte("externally modified\n"), 0644); err != nil {
		t.Fatal(err)
	}

	handler, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: testFile,
		Params: map[string]string{
			"content":            "new content\n",
			"expected_checksum": "wrongchecksum",
		},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	_, err = handler.Apply(before)
	if err == nil {
		t.Fatal("expected conflict error due to checksum mismatch, but got nil")
	}
}

func TestBackendRevertToOriginalContent(t *testing.T) {
	b := newBackend(t)
	before := state.NewSystemState()

	handlerFirst, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "/etc/hostname",
		Params: map[string]string{"content": "first\n"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	afterFirst, err := handlerFirst.Apply(before)
	if err != nil {
		t.Fatalf("First Apply: %v", err)
	}

	handlerSecond, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "/etc/hostname",
		Params: map[string]string{"content": "second\n"},
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	afterSecond, err := handlerSecond.Apply(afterFirst)
	if err != nil {
		t.Fatalf("Second Apply: %v", err)
	}

	if string(afterSecond.Configs["/etc/hostname"].Content) != "second\n" {
		t.Fatalf("expected 'second\\n', got %q", string(afterSecond.Configs["/etc/hostname"].Content))
	}

	handlerRevert, err := b.NewAction(transaction.Action{
		Type:   transaction.ActionModifyConfig,
		Target: "/etc/hostname",
	})
	if err != nil {
		t.Fatalf("NewAction: %v", err)
	}
	afterRevert, err := handlerRevert.Revert(afterSecond)
	if err != nil {
		t.Fatalf("Revert: %v", err)
	}

	if string(afterRevert.Configs["/etc/hostname"].Content) != "first\n" {
		t.Fatalf("expected 'first\\n' (original content) after revert, got %q", string(afterRevert.Configs["/etc/hostname"].Content))
	}
}
