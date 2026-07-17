package service

import (
	"os"
	"os/exec"
	"runtime"

	"codeberg.org/flmp/sysmanager/libsyscore/extension"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

func init() {
	extension.Register(svcModule{})
}

type svcModule struct{}

func (svcModule) Metadata() extension.ModuleMeta {
	return extension.ModuleMeta{
		ID:       "service",
		Name:     "Service Management",
		Category: "System",
		Tier:     1,
	}
}

func (svcModule) NewBackend() (transaction.Backend, error) {
	return New(), nil
}

func (svcModule) Diagnose() []extension.Problem {
	if os.Getenv("SYSMGR_SIMULATE_SERVICE") == "1" {
		return []extension.Problem{{
			ModuleID: "service", Severity: "info",
			Title: "service backend in simulation mode",
		}}
	}
	if runtime.GOOS != "linux" {
		return []extension.Problem{{
			ModuleID: "service", Severity: "info",
			Title: "service backend inactive on non-Linux platform",
		}}
	}
	var problems []extension.Problem
	if _, err := exec.LookPath("systemctl"); err != nil {
		problems = append(problems, extension.Problem{
			ModuleID: "service", Severity: "error",
			Title: "systemctl not found in PATH",
			Detail: err.Error(),
			FixHint: "install systemd or run in simulation mode",
		})
		return problems
	}
	if err := exec.Command("systemctl", "list-units", "--type=service", "--no-legend", "--no-pager").Run(); err != nil {
		problems = append(problems, extension.Problem{
			ModuleID: "service", Severity: "error",
			Title: "systemd is not reachable",
			Detail: err.Error(),
			FixHint: "check whether systemd is running as init (PID 1)",
		})
	}
	return problems
}
