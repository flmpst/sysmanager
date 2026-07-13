package service

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"codeberg.org/flmp/sysmanager/libsyscore/log"
	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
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

func (b *Backend) CanHandle(act transaction.Action) bool {
	switch act.Type {
	case transaction.ActionEnable, transaction.ActionDisable,
		transaction.ActionStart, transaction.ActionStop,
		transaction.ActionMask, transaction.ActionUnmask:
		return true
	}
	return false
}

func (b *Backend) Validate(act transaction.Action, current *state.SystemState) error {
	switch act.Type {
	case transaction.ActionEnable, transaction.ActionDisable,
		transaction.ActionStart, transaction.ActionStop,
		transaction.ActionMask, transaction.ActionUnmask:
		if act.Target == "" {
			return fmt.Errorf("service: target name is empty")
		}
		return nil
	default:
		return fmt.Errorf("service: unsupported action type %s", act.Type)
	}
}

func (b *Backend) Plan(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	svcName := act.Target
	next := copyState(current)
	if next.Services == nil {
		next.Services = make(map[string]state.ServiceState)
	}
	existing := next.Services[svcName]

	s := state.ServiceState{
		Name:    svcName,
		Enabled: existing.Enabled,
		Running: existing.Running,
		Masked:  existing.Masked,
	}

	switch act.Type {
	case transaction.ActionEnable:
		s.Enabled = true
	case transaction.ActionDisable:
		s.Enabled = false
	case transaction.ActionStart:
		s.Running = true
	case transaction.ActionStop:
		s.Running = false
	case transaction.ActionMask:
		s.Masked = true
	case transaction.ActionUnmask:
		s.Masked = false
	default:
		return nil, fmt.Errorf("service: unsupported action type %s", act.Type)
	}

	next.Services[svcName] = s
	return next, nil
}

func (b *Backend) Apply(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	next, err := b.Plan(current, act)
	if err != nil {
		return nil, err
	}

	switch act.Type {
	case transaction.ActionEnable:
		if err := b.systemctl(act.Target, "enable"); err != nil {
			return nil, err
		}
	case transaction.ActionDisable:
		if err := b.systemctl(act.Target, "disable"); err != nil {
			return nil, err
		}
	case transaction.ActionStart:
		if err := b.systemctl(act.Target, "start"); err != nil {
			return nil, err
		}
	case transaction.ActionStop:
		if err := b.systemctl(act.Target, "stop"); err != nil {
			return nil, err
		}
	case transaction.ActionMask:
		if err := b.systemctl(act.Target, "mask"); err != nil {
			return nil, err
		}
	case transaction.ActionUnmask:
		if err := b.systemctl(act.Target, "unmask"); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("service: unsupported action type %s", act.Type)
	}

	// refresh Running from systemctl so state matches reality
	if s, ok := next.Services[act.Target]; ok {
		if running, err := isRunning(act.Target); err == nil {
			s.Running = running
		}
		next.Services[act.Target] = s
	}

	return next, nil
}

func (b *Backend) Revert(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	// Determine inverse action
	inverse := act.Type
	switch act.Type {
	case transaction.ActionEnable:
		inverse = transaction.ActionDisable
	case transaction.ActionDisable:
		inverse = transaction.ActionEnable
	case transaction.ActionStart:
		inverse = transaction.ActionStop
	case transaction.ActionStop:
		inverse = transaction.ActionStart
	case transaction.ActionMask:
		inverse = transaction.ActionUnmask
	case transaction.ActionUnmask:
		inverse = transaction.ActionMask
	default:
		return nil, fmt.Errorf("service: unsupported action type %s", act.Type)
	}

	next, err := b.Plan(current, transaction.Action{Type: inverse, Target: act.Target})
	if err != nil {
		return nil, err
	}

	switch inverse {
	case transaction.ActionEnable:
		if err := b.systemctl(act.Target, "enable"); err != nil {
			return nil, err
		}
	case transaction.ActionDisable:
		if err := b.systemctl(act.Target, "disable"); err != nil {
			return nil, err
		}
	case transaction.ActionStart:
		if err := b.systemctl(act.Target, "start"); err != nil {
			return nil, err
		}
	case transaction.ActionStop:
		if err := b.systemctl(act.Target, "stop"); err != nil {
			return nil, err
		}
	case transaction.ActionMask:
		if err := b.systemctl(act.Target, "mask"); err != nil {
			return nil, err
		}
	case transaction.ActionUnmask:
		if err := b.systemctl(act.Target, "unmask"); err != nil {
			return nil, err
		}
	}

	// refresh Running from systemctl
	if s, ok := next.Services[act.Target]; ok {
		if running, err := isRunning(act.Target); err == nil {
			s.Running = running
		}
		next.Services[act.Target] = s
	}

	return next, nil
}

func isRunning(unit string) (bool, error) {
	if runtime.GOOS != "linux" {
		return false, nil
	}
	cmd := exec.Command("systemctl", "is-active", unit)
	out, err := cmd.Output()
	if err != nil {
		return false, nil // not running or error
	}
	return strings.TrimSpace(string(out)) == "active", nil
}

func (b *Backend) systemctl(unit, action string) error {
	if b.simulate || runtime.GOOS != "linux" {
		log.Info("service "+action, "unit", unit, "mode", "simulate")
		return nil
	}
	cmd := exec.Command("systemctl", action, unit)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s %s: %s: %w", action, unit, strings.TrimSpace(string(out)), err)
	}
	log.Info("service "+action, "unit", unit)
	return nil
}

func (b *Backend) ListServices() ([]state.ServiceState, error) {
	if runtime.GOOS == "linux" {
		return listSystemdUnits()
	}
	return nil, nil
}

func listSystemdUnits() ([]state.ServiceState, error) {
	cmd := exec.Command("systemctl", "list-units", "--type=service", "--all", "--no-legend", "--no-pager")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("systemctl list-units: %w", err)
	}
	var services []state.ServiceState
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		if !strings.HasSuffix(fields[0], ".service") {
			continue
		}
		name := strings.TrimSuffix(fields[0], ".service")

		// skip template instances (user sessions, etc.)
		if strings.Contains(name, "@") {
			continue
		}

		active := fields[2]
		sub := fields[3]

		desc := ""
		if len(fields) > 4 {
			desc = strings.Join(fields[4:], " ")
		}

		services = append(services, state.ServiceState{
			Name:        name,
			Enabled:     sub == "enabled",
			Running:     active == "active",
			Masked:      sub == "masked",
			Description: desc,
		})
	}
	return services, nil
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
