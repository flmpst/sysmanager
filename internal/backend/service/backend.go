package service

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/twlfo/sysmanager/libsyscore/log"
	"github.com/twlfo/sysmanager/libsyscore/state"
	"github.com/twlfo/sysmanager/libsyscore/transaction"
)

const backendName = "service"

type Backend struct {
	simulate bool
}

func New() *Backend {
	return &Backend{simulate: os.Getenv("SYSMGR_SIMULATE_SERVICE") == "1"}
}

// NewSimulated returns a backend that simulates all operations (for testing).
func NewSimulated() *Backend {
	return &Backend{simulate: true}
}

func (b *Backend) Name() string {
	return backendName
}

func (b *Backend) Validate(act transaction.Action, current *state.SystemState) error {
	switch act.Type {
	case transaction.ActionEnable, transaction.ActionDisable:
		if act.Target == "" {
			return fmt.Errorf("service: target name is empty")
		}
		return nil
	default:
		return fmt.Errorf("service: unsupported action type %s", act.Type)
	}
}

func (b *Backend) Apply(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	if act.Type != transaction.ActionEnable && act.Type != transaction.ActionDisable {
		return nil, fmt.Errorf("service: unsupported action type %s", act.Type)
	}

	enabled := act.Type == transaction.ActionEnable
	svcName := act.Target

	if err := b.systemctl(act.Target, enabled); err != nil {
		return nil, fmt.Errorf("service: %w", err)
	}

	next := copyState(current)
	if next.Services == nil {
		next.Services = make(map[string]state.ServiceState)
	}
	existing := next.Services[svcName]
	next.Services[svcName] = state.ServiceState{
		Name:    svcName,
		Enabled: enabled,
		Running: existing.Running, // unchanged by enable/disable
	}
	return next, nil
}

func (b *Backend) Revert(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	if act.Type != transaction.ActionEnable && act.Type != transaction.ActionDisable {
		return nil, fmt.Errorf("service: unsupported action type %s", act.Type)
	}
	enable := act.Type == transaction.ActionDisable
	svcName := act.Target
	if err := b.systemctl(svcName, enable); err != nil {
		return nil, fmt.Errorf("service revert: %w", err)
	}

	next := copyState(current)
	if next.Services == nil {
		next.Services = make(map[string]state.ServiceState)
	}
	existing := next.Services[svcName]
	next.Services[svcName] = state.ServiceState{
		Name:    svcName,
		Enabled: enable,
		Running: existing.Running,
	}
	return next, nil
}

func (b *Backend) systemctl(unit string, enable bool) error {
	if b.simulate || runtime.GOOS != "linux" {
		action := "disable"
		if enable {
			action = "enable"
		}
		log.Info("service "+action, "unit", unit, "mode", "simulate")
		return nil
	}

	action := "disable"
	if enable {
		action = "enable"
	}
	cmd := exec.Command("systemctl", action, unit)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s %s: %s: %w", action, unit, strings.TrimSpace(string(out)), err)
	}
	log.Info("service "+action, "unit", unit)
	return nil
}

func copyState(s *state.SystemState) *state.SystemState {
	next := state.NewSystemState()
	if s == nil {
		return next
	}
	for k, v := range s.Packages {
		next.Packages[k] = v
	}
	for k, v := range s.Configs {
		next.Configs[k] = v
	}
	for k, v := range s.Services {
		next.Services[k] = v
	}
	next.Boot = s.Boot
	next.Hardware = s.Hardware
	next.CapturedAt = s.CapturedAt
	return next
}
