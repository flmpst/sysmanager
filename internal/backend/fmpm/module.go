package fmpm

import (
	"os"

	"codeberg.org/flmp/sysmanager/libsyscore/extension"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

func init() {
	extension.Register(fmpmModule{})
}

type fmpmModule struct{}

func (fmpmModule) Metadata() extension.ModuleMeta {
	return extension.ModuleMeta{
		ID:       "fmpm",
		Name:     "Package Repository (fmpm)",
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
			Title: "fmpm backend in simulation mode",
		}}
	}
	var problems []extension.Problem
	b, err := New("/var/lib/fmpm", "/var/cache/fmpm")
	if err != nil {
		problems = append(problems, extension.Problem{
			ModuleID: "fmpm", Severity: "error",
			Title:   "fmpm executor initialization failed",
			Detail:  err.Error(),
			FixHint: "check that libfmpm.so is installed and /var/lib/fmpm is writable",
		})
		return problems
	}
	defer b.Close()
	if _, err := b.RepoList(); err != nil {
		problems = append(problems, extension.Problem{
			ModuleID: "fmpm", Severity: "warning",
			Title:   "fmpm repository list failed",
			Detail:  err.Error(),
			FixHint: "run 'sysman repo sync' to refresh repository metadata",
		})
	}
	return problems
}
