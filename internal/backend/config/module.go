package config

import (
	"os"

	"github.com/flmpst/sysmanager/libsyscore/extension"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
)

func init() {
	extension.Register(configModule{})
}

type configModule struct{}

func (configModule) Metadata() extension.ModuleMeta {
	return extension.ModuleMeta{
		ID:       "config",
		Name:     "Configuration Files",
		Category: "System",
		Tier:     1,
	}
}

func (configModule) NewBackend() (transaction.Backend, error) {
	return New(), nil
}

func (configModule) Diagnose() []extension.Problem {
	if os.Getenv("SYSMGR_SIMULATE_CONFIG") == "1" {
		return []extension.Problem{{
			ModuleID: "config", Severity: "info",
			Title: "config backend in simulation mode",
		}}
	}
	var problems []extension.Problem
	if os.Geteuid() != 0 {
		problems = append(problems, extension.Problem{
			ModuleID: "config", Severity: "warning",
			Title:   "daemon is not running as root",
			Detail:  "writing files under /etc will fail",
			FixHint: "run sysmgr as root or via the systemd unit",
		})
	}
	backupRoot := defaultBackupRoot()
	if err := os.MkdirAll(backupRoot, 0755); err != nil {
		problems = append(problems, extension.Problem{
			ModuleID: "config", Severity: "error",
			Title:   "backup directory is not writable",
			Detail:  backupRoot + ": " + err.Error(),
			FixHint: "check permissions on the backup root",
		})
	}
	return problems
}
