package fmpm

import (
	"fmt"
	"os"

	"github.com/flmpst/sysmanager/libsyscore/extension"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
)

func init() {
	extension.Register(fmpmModule{})
}

type fmpmModule struct{}

func (fmpmModule) Metadata() extension.ModuleMeta {
	return extension.ModuleMeta{
		ID:       "fmpm",
		Name:     "Package Manager (FMPM v2)",
		Category: "System",
		Tier:     1,
	}
}

func (fmpmModule) NewBackend() (transaction.Backend, error) {
	return New("/var/lib/fmpm", "/var/cache/fmpm")
}

func (fmpmModule) Diagnose() []extension.Problem {
	if os.Getenv("SYSMGR_SIMULATE_FMPM") == "1" {
		return []extension.Problem{{
			ModuleID: "fmpm", Severity: "info",
			Title: "fmpm v2 backend in simulation mode",
		}}
	}
	var problems []extension.Problem
	b, err := New("/var/lib/fmpm", "/var/cache/fmpm")
	if err != nil {
		problems = append(problems, extension.Problem{
			ModuleID: "fmpm", Severity: "error",
			Title:   "fmpm v2 database initialization failed",
			Detail:  err.Error(),
			FixHint: "check that /var/lib/fmpm is writable and fmpm v2 is installed",
		})
		return problems
	}
	defer b.Close()

	if b.HasInterruptedJournal() {
		problems = append(problems, extension.Problem{
			ModuleID: "fmpm", Severity: "warning",
			Title:   "interrupted fmpm transaction detected",
			Detail:  "/var/lib/fmpm/journal.json is present from an unfinished transaction",
			FixHint: "run 'fmpm recovery' to safely roll back or finalize",
		})
	}

	if plan, err := b.HasPendingOfflineUpdate(); err == nil && plan != nil {
		problems = append(problems, extension.Problem{
			ModuleID: "fmpm", Severity: "info",
			Title:   fmt.Sprintf("offline @sre update staged (%d package(s), impact=%s)", len(plan.Packages), plan.MaxImpact),
			Detail:  "a critical runtime update is ready in /var/lib/fmpm/offline-plan.json",
			FixHint: "reboot into @sre to apply safely with automatic Btrfs snapshot",
		})
	}

	if b.NeedsReboot() {
		problems = append(problems, extension.Problem{
			ModuleID: "fmpm", Severity: "info",
			Title:   "system reboot recommended after package update",
			Detail:  "/run/fmpm/reboot-required is set",
			FixHint: "reboot when convenient so updated kernel/system components take effect",
		})
	}

	if _, err := b.RepoList(); err != nil {
		problems = append(problems, extension.Problem{
			ModuleID: "fmpm", Severity: "warning",
			Title:   "fmpm repository list failed",
			Detail:  err.Error(),
			FixHint: "run 'fmpm update' to refresh repository metadata",
		})
	}
	return problems
}
