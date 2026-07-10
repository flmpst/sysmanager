package fmpm

import (
	"fmt"
	"os"
	"runtime"

	fmpmapi "fmpm-core/api"
	"github.com/twlfo/sysmanager/libsyscore/log"
	"github.com/twlfo/sysmanager/libsyscore/state"
	"github.com/twlfo/sysmanager/libsyscore/transaction"
)

const backendName = "fmpm"

type Backend struct {
	simulate bool
	backup   map[string]state.PackageState
	fmpm     *fmpmapi.Manager
}

func New() *Backend {
	b := &Backend{
		simulate: os.Getenv("SYSMGR_SIMULATE_FMPM") == "1",
		backup:   make(map[string]state.PackageState),
	}
	if !b.simulate {
		mgr, err := fmpmapi.Open("")
		if err == nil {
			b.fmpm = mgr
		}
	}
	return b
}

func NewSimulated() *Backend {
	return &Backend{
		simulate: true,
		backup:   make(map[string]state.PackageState),
	}
}

func (b *Backend) Name() string {
	return backendName
}

func (b *Backend) Validate(act transaction.Action, current *state.SystemState) error {
	switch act.Type {
	case transaction.ActionInstall, transaction.ActionRemove:
		if act.Target == "" {
			return fmt.Errorf("fmpm: package name is empty")
		}
		return nil
	default:
		return fmt.Errorf("fmpm: unsupported action type %s", act.Type)
	}
}

func (b *Backend) Apply(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	switch act.Type {
	case transaction.ActionInstall:
		return b.install(current, act)
	case transaction.ActionRemove:
		return b.remove(current, act)
	default:
		return nil, fmt.Errorf("fmpm: unsupported action type %s", act.Type)
	}
}

func (b *Backend) Revert(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	switch act.Type {
	case transaction.ActionInstall:
		return b.remove(current, act)
	case transaction.ActionRemove:
		return b.install(current, act)
	default:
		return nil, fmt.Errorf("fmpm: unsupported action type %s", act.Type)
	}
}

func (b *Backend) install(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	name := act.Target

	if orig, ok := b.backup[name]; ok {
		delete(b.backup, name)

		if b.fmpm != nil && !b.simulate && runtime.GOOS == "linux" {
			if err := b.fmpm.Install(name); err != nil {
				return nil, fmt.Errorf("fmpm install: %w", err)
			}
		}

		next := copyState(current)
		if next.Packages == nil {
			next.Packages = make(map[string]state.PackageState)
		}
		next.Packages[name] = orig

		log.Info("package reinstalled", "name", name, "version", orig.Version, "arch", orig.Arch, "source", orig.Source, "mode", map[bool]string{true: "simulate", false: "real"}[b.simulate])
		return next, nil
	}

	version := act.Params["version"]
	if version == "" {
		version = "1.0"
	}
	arch := act.Params["arch"]
	if arch == "" {
		arch = "amd64"
	}
	source := state.PackageSource(act.Params["source"])
	if source == "" {
		source = state.SourceOfficial
	}

	if b.fmpm != nil && !b.simulate && runtime.GOOS == "linux" {
		if err := b.fmpm.Install(name); err != nil {
			return nil, fmt.Errorf("fmpm install: %w", err)
		}
	}

	next := copyState(current)
	if next.Packages == nil {
		next.Packages = make(map[string]state.PackageState)
	}
	next.Packages[name] = state.PackageState{
		Name:    name,
		Version: version,
		Arch:    arch,
		Source:  source,
	}

	log.Info("package installed", "name", name, "version", version, "arch", arch, "source", source, "mode", map[bool]string{true: "simulate", false: "real"}[b.simulate])

	return next, nil
}

func (b *Backend) remove(current *state.SystemState, act transaction.Action) (*state.SystemState, error) {
	name := act.Target

	pkg, exists := current.Packages[name]
	if !exists {
		return nil, fmt.Errorf("fmpm: package %s is not installed", name)
	}

		b.backup[name] = pkg

		if b.fmpm != nil && !b.simulate && runtime.GOOS == "linux" {
			if err := b.fmpm.Remove(name); err != nil {
				delete(b.backup, name)
				return nil, fmt.Errorf("fmpm remove: %w", err)
			}
		}

		log.Info("package removed", "name", name, "version", pkg.Version, "mode", map[bool]string{true: "simulate", false: "real"}[b.simulate])

		next := copyState(current)
		delete(next.Packages, name)
		return next, nil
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
