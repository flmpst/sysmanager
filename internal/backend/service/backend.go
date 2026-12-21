package service

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/flmpst/sysmanager/libsyscore/log"
	"github.com/flmpst/sysmanager/libsyscore/state"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
)

func checksum(content string) string {
	h := sha256.Sum256([]byte(content))
	return fmt.Sprintf("%x", h)
}

func validateUnitName(name string) error {
	if name == "" {
		return fmt.Errorf("service: unit name is empty")
	}
	if strings.Contains(name, "/") || strings.Contains(name, "\\") {
		return fmt.Errorf("service: unit name contains invalid path separator: %q", name)
	}
	if strings.Contains(name, "..") {
		return fmt.Errorf("service: unit name contains parent directory reference: %q", name)
	}
	for _, r := range name {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') ||
			r == '_' || r == '-' || r == '.' || r == '@' || r == ':') {
			return fmt.Errorf("service: unit name contains invalid character %q: %q", r, name)
		}
	}
	return nil
}

const backendName = "service"

type Backend struct {
	simulate bool
}

func New() *Backend {
	return &Backend{simulate: os.Getenv("SYSMGR_SIMULATE_SERVICE") == "1"}
}

func NewSimulated() *Backend {
	return &Backend{simulate: true}
}

func (b *Backend) Name() string { return backendName }

func (b *Backend) CanHandle(act transaction.Action) bool {
	switch act.Type {
	case transaction.ActionEnable, transaction.ActionDisable,
		transaction.ActionStart, transaction.ActionStop,
		transaction.ActionMask, transaction.ActionUnmask,
		transaction.ActionCreateService:
		return true
	}
	return false
}

func (b *Backend) NewAction(act transaction.Action) (transaction.ActionHandler, error) {
	switch act.Type {
	case transaction.ActionCreateService:
		return &createAction{serviceAction{BaseAction: base(act), b: b}}, nil
	case transaction.ActionEnable:
		return &enableAction{serviceAction{BaseAction: base(act), b: b}}, nil
	case transaction.ActionDisable:
		return &disableAction{serviceAction{BaseAction: base(act), b: b}}, nil
	case transaction.ActionStart:
		return &startAction{serviceAction{BaseAction: base(act), b: b}}, nil
	case transaction.ActionStop:
		return &stopAction{serviceAction{BaseAction: base(act), b: b}}, nil
	case transaction.ActionMask:
		return &maskAction{serviceAction{BaseAction: base(act), b: b}}, nil
	case transaction.ActionUnmask:
		return &unmaskAction{serviceAction{BaseAction: base(act), b: b}}, nil
	}
	return nil, fmt.Errorf("service: unsupported action type %s", act.Type)
}

// --- action structs ---

type serviceAction struct {
	transaction.BaseAction
	b *Backend
}

type createAction struct{ serviceAction }
type enableAction struct{ serviceAction }
type disableAction struct{ serviceAction }
type startAction struct{ serviceAction }
type stopAction struct{ serviceAction }
type maskAction struct{ serviceAction }
type unmaskAction struct{ serviceAction }

func (a *createAction) Description() string  { return "create " + a.Target() }
func (a *enableAction) Description() string  { return "enable " + a.Target() }
func (a *disableAction) Description() string { return "disable " + a.Target() }
func (a *startAction) Description() string   { return "start " + a.Target() }
func (a *stopAction) Description() string    { return "stop " + a.Target() }
func (a *maskAction) Description() string    { return "mask " + a.Target() }
func (a *unmaskAction) Description() string  { return "unmask " + a.Target() }

func validateSvcExists(a transaction.ActionHandler, current *state.SystemState) error {
	if a.Target() == "" {
		return fmt.Errorf("service: target name is empty")
	}
	if current == nil || current.Services == nil {
		return fmt.Errorf("service %q not found — use 'sysman service create' first", a.Target())
	}
	if _, exists := current.Services[a.Target()]; !exists {
		return fmt.Errorf("service %q not found — use 'sysman service create' first", a.Target())
	}
	return nil
}

func (a *enableAction) Validate(current *state.SystemState) error {
	return validateSvcExists(a, current)
}
func (a *disableAction) Validate(current *state.SystemState) error {
	return validateSvcExists(a, current)
}
func (a *startAction) Validate(current *state.SystemState) error {
	return validateSvcExists(a, current)
}
func (a *stopAction) Validate(current *state.SystemState) error { return validateSvcExists(a, current) }
func (a *maskAction) Validate(current *state.SystemState) error { return validateSvcExists(a, current) }
func (a *unmaskAction) Validate(current *state.SystemState) error {
	return validateSvcExists(a, current)
}

func (a *enableAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	return planSet(a.Target(), current, func(s *state.ServiceState) { s.Enabled = true })
}
func (a *disableAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	return planSet(a.Target(), current, func(s *state.ServiceState) { s.Enabled = false })
}
func (a *startAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	return planSet(a.Target(), current, func(s *state.ServiceState) { s.Running = true })
}
func (a *stopAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	return planSet(a.Target(), current, func(s *state.ServiceState) { s.Running = false })
}
func (a *maskAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	return planSet(a.Target(), current, func(s *state.ServiceState) { s.Masked = true })
}
func (a *unmaskAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	return planSet(a.Target(), current, func(s *state.ServiceState) { s.Masked = false })
}

func planSet(name string, current *state.SystemState, fn func(*state.ServiceState)) (*state.SystemState, error) {
	next := copyState(current)
	if next.Services == nil {
		next.Services = make(map[string]state.ServiceState)
	}
	existing := next.Services[name]
	s := state.ServiceState{
		Name:    name,
		Enabled: existing.Enabled,
		Running: existing.Running,
		Masked:  existing.Masked,
	}
	fn(&s)
	next.Services[name] = s
	return next, nil
}

func applyWithPlan(a transaction.ActionHandler, b *Backend, current *state.SystemState, sysAction string) (*state.SystemState, error) {
	planned, err := a.Plan(current)
	if err != nil {
		return nil, fmt.Errorf("plan: %w", err)
	}
	// idempotent: skip systemctl when the service state is already as desired
	if current != nil {
		before, hasBefore := current.Services[a.Target()]
		after := planned.Services[a.Target()]
		if hasBefore && before == after {
			log.Info("service "+sysAction+" (no-op)", "unit", a.Target())
			return planned, nil
		}
	}
	if err := b.systemctl(a.Target(), sysAction); err != nil {
		return nil, err
	}
	if !b.simulate && (sysAction == "start" || sysAction == "stop") {
		if running, err := isRunning(a.Target()); err == nil {
			s := planned.Services[a.Target()]
			s.Running = running
			planned.Services[a.Target()] = s
		}
	}
	return planned, nil
}

func (a *enableAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(a, a.b, current, "enable")
}
func (a *disableAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(a, a.b, current, "disable")
}
func (a *startAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(a, a.b, current, "start")
}
func (a *stopAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(a, a.b, current, "stop")
}
func (a *maskAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(a, a.b, current, "mask")
}
func (a *unmaskAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(a, a.b, current, "unmask")
}

func (a *enableAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(&disableAction{serviceAction{BaseAction: a.BaseAction, b: a.b}}, a.b, current, "disable")
}
func (a *disableAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(&enableAction{serviceAction{BaseAction: a.BaseAction, b: a.b}}, a.b, current, "enable")
}
func (a *startAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(&stopAction{serviceAction{BaseAction: a.BaseAction, b: a.b}}, a.b, current, "stop")
}
func (a *stopAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(&startAction{serviceAction{BaseAction: a.BaseAction, b: a.b}}, a.b, current, "start")
}
func (a *maskAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(&unmaskAction{serviceAction{BaseAction: a.BaseAction, b: a.b}}, a.b, current, "unmask")
}
func (a *unmaskAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	return applyWithPlan(&maskAction{serviceAction{BaseAction: a.BaseAction, b: a.b}}, a.b, current, "mask")
}

func unitPath(name string) (string, error) {
	if err := validateUnitName(name); err != nil {
		return "", err
	}
	return "/etc/systemd/system/" + name + ".service", nil
}

func (a *createAction) Validate(current *state.SystemState) error {
	if err := validateUnitName(a.Target()); err != nil {
		return err
	}
	if a.Params["content"] == "" {
		return fmt.Errorf("service: unit content is empty")
	}
	return nil
}

func (a *createAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	next := copyState(current)
	if next.Services == nil {
		next.Services = make(map[string]state.ServiceState)
	}
	if next.Configs == nil {
		next.Configs = make(map[string]state.ConfigFileState)
	}
	path, err := unitPath(a.Target())
	if err != nil {
		return nil, err
	}
	next.Services[a.Target()] = state.ServiceState{
		Name:    a.Target(),
		Enabled: false,
		Running: false,
	}
	next.Configs[path] = state.ConfigFileState{
		Path:     path,
		Content:  []byte(a.Params["content"]),
		Checksum: checksum(a.Params["content"]),
	}
	return next, nil
}

func (a *createAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	content := a.Params["content"]
	if content == "" {
		return nil, fmt.Errorf("service: unit content is empty")
	}
	path, err := unitPath(a.Target())
	if err != nil {
		return nil, err
	}
	if !a.b.simulate {
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			return nil, fmt.Errorf("write unit %s: %w", path, err)
		}
		cmd := exec.Command("systemctl", "daemon-reload")
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("systemctl daemon-reload: %s: %w", strings.TrimSpace(string(out)), err)
		}
	} else {
		log.Info("service create (simulated)", "name", a.Target(), "path", path)
	}
	next := copyState(current)
	if next.Services == nil {
		next.Services = make(map[string]state.ServiceState)
	}
	if next.Configs == nil {
		next.Configs = make(map[string]state.ConfigFileState)
	}
	next.Services[a.Target()] = state.ServiceState{
		Name:    a.Target(),
		Enabled: false,
		Running: false,
	}
	next.Configs[path] = state.ConfigFileState{
		Path:     path,
		Content:  []byte(content),
		Checksum: checksum(content),
	}
	return next, nil
}

func (a *createAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	path, err := unitPath(a.Target())
	if err != nil {
		return nil, err
	}
	if !a.b.simulate {
		os.Remove(path)
		exec.Command("systemctl", "daemon-reload").CombinedOutput()
	} else {
		log.Info("service remove (simulated)", "path", path)
	}
	next := copyState(current)
	delete(next.Services, a.Target())
	delete(next.Configs, path)
	return next, nil
}

// --- backend helpers (unchanged) ---

func isRunning(unit string) (bool, error) {
	if runtime.GOOS != "linux" {
		return false, nil
	}
	cmd := exec.Command("systemctl", "is-active", unit)
	out, err := cmd.Output()
	if err != nil {
		return false, nil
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

// --- service listing (unchanged) ---

func (b *Backend) CreateService(name, content string) error {
	path, err := unitPath(name)
	if err != nil {
		return err
	}
	if b.simulate {
		log.Info("service create (simulated)", "name", name, "path", path)
		return nil
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		return fmt.Errorf("write unit %s: %w", path, err)
	}
	cmd := exec.Command("systemctl", "daemon-reload")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl daemon-reload: %s: %w", strings.TrimSpace(string(out)), err)
	}
	log.Info("service created", "name", name, "path", path)
	return nil
}

func (b *Backend) DaemonReload() {
	if b.simulate {
		return
	}
	exec.Command("systemctl", "daemon-reload").Run()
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

// --- copyState (unchanged) ---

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

func base(act transaction.Action) transaction.BaseAction {
	return transaction.BaseAction{ActType: act.Type, ActTarget: act.Target, Params: act.Params}
}
