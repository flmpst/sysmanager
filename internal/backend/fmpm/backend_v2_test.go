package fmpm

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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
