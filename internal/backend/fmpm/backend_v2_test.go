package fmpm

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

func TestBackendV2ViaPublicPkgFMPM(t *testing.T) {
	tmpRoot := t.TempDir()
	b, err := New(tmpRoot, filepath.Join(tmpRoot, "var", "cache", "fmpm"))
	if err != nil {
		t.Fatalf("New via pkg/fmpm failed: %v", err)
	}
	defer b.Close()

	// RepoAdd writes /etc/fmpm/repos.d/core.toml via pkg/fmpm (never touching fmpm.db directly)
	if err := b.RepoAdd("core", "https://repo.flmp.uk", 100); err != nil {
		t.Fatalf("RepoAdd: %v", err)
	}
	raw, err := b.RepoList()
	if err != nil {
		t.Fatalf("RepoList: %v", err)
	}
	var repos []simRepo
	if err := json.Unmarshal([]byte(raw), &repos); err != nil || len(repos) != 1 || repos[0].Priority != 100 {
		t.Fatalf("unexpected repos: %s", raw)
	}

	// Offline plan detection through pkg/fmpm
	plan, err := b.HasPendingOfflineUpdate()
	if err != nil || plan != nil {
		t.Fatalf("expected no offline plan initially, got %+v (err=%v)", plan, err)
	}
	fmpmVar := filepath.Join(tmpRoot, "var", "lib", "fmpm")
	_ = os.MkdirAll(fmpmVar, 0755)
	samplePlan := `{"created_at":1765020000,"max_impact":"critical_runtime","packages":[{"name":"glibc","arch":"x86_64","version":"2.44"}]}`
	if err := os.WriteFile(filepath.Join(fmpmVar, "offline-plan.json"), []byte(samplePlan), 0644); err != nil {
		t.Fatal(err)
	}
	plan, err = b.HasPendingOfflineUpdate()
	if err != nil || plan == nil || plan.MaxImpact != "critical_runtime" || len(plan.Packages) != 1 {
		t.Fatalf("unexpected parsed offline plan: %+v (err=%v)", plan, err)
	}

	// Interrupted journal detection through pkg/fmpm
	if b.HasInterruptedJournal() {
		t.Fatal("expected no journal initially")
	}
	_ = os.WriteFile(filepath.Join(fmpmVar, "journal.json"), []byte(`{"tx_id":"tx-1"}`), 0644)
	if !b.HasInterruptedJournal() {
		t.Fatal("expected HasInterruptedJournal() == true")
	}
}

func TestMultilibEssentialUpgradeAndStagedOffline(t *testing.T) {
	b := NewSimulated()
	st := state.NewSystemState()

	// 1. Multilib coexistence: mesa:x86_64 and mesa:i386 must NOT overwrite each other
	h64, err := b.NewAction(transaction.Action{Type: transaction.ActionInstall, Target: "mesa:x86_64", Params: map[string]string{"version": "26.2.7"}})
	if err != nil {
		t.Fatal(err)
	}
	st, err = h64.Apply(st)
	if err != nil {
		t.Fatal(err)
	}
	h32, err := b.NewAction(transaction.Action{Type: transaction.ActionInstall, Target: "mesa:i386", Params: map[string]string{"version": "26.2.7"}})
	if err != nil {
		t.Fatal(err)
	}
	st, err = h32.Apply(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Packages) != 2 {
		t.Fatalf("expected 2 multilib entries (mesa:x86_64 and mesa:i386), got %d: %+v", len(st.Packages), st.Packages)
	}

	// 2. Essential package removal must be rejected in Validate()
	st.Packages["glibc:x86_64"] = state.PackageState{Name: "glibc", Arch: "x86_64", Version: "2.44-1", Essential: true}
	rmGlibc, err := b.NewAction(transaction.Action{Type: transaction.ActionRemove, Target: "glibc:x86_64"})
	if err != nil {
		t.Fatal(err)
	}
	if err := rmGlibc.Validate(st); err == nil {
		t.Fatalf("expected Validate to reject removing essential glibc:x86_64")
	}

	// 3. ActionUpgrade with offline=1 marks stagedOffline and preserves current state until @sre
	up, err := b.NewAction(transaction.Action{Type: transaction.ActionUpgrade, Target: "glibc:x86_64", Params: map[string]string{"version": "2.45-1", "offline": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	stAfter, err := up.Apply(st)
	if err != nil {
		t.Fatal(err)
	}
	if !b.ConsumeStagedOffline() {
		t.Fatalf("expected ConsumeStagedOffline() == true")
	}
	if stAfter.Packages["glibc:x86_64"].Version != "2.44-1" {
		t.Fatalf("expected glibc version unchanged until @sre applies offline update, got %s", stAfter.Packages["glibc:x86_64"].Version)
	}
	if up.Rollbackable() {
		t.Fatalf("expected upgradeAction.Rollbackable() == false (requires Btrfs snapshot)")
	}
}
