package packagekit

import (
	"fmt"

	"github.com/flmpst/sysmanager/libsyscore/state"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
)

type installAction struct {
	transaction.BaseAction
	b *Backend
}

func (a *installAction) Description() string {
	return fmt.Sprintf("install %s", a.Target())
}

func (a *installAction) Validate(current *state.SystemState) error {
	if a.Target() == "" {
		return fmt.Errorf("packagekit: install target is empty")
	}
	return nil
}

func (a *installAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()
	version := a.Params["version"]
	if version == "" {
		version = ""
	}
	arch := a.Params["arch"]
	if arch == "" {
		arch = ""
	}
	source := state.SourceOfficial

	next := copyState(current)
	next.Packages[name] = state.PackageState{
		Name:    name,
		Version: version,
		Arch:    arch,
		Source:  source,
	}
	return next, nil
}

func (a *installAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()
	version := a.Params["version"]
	arch := a.Params["arch"]

	// idempotent: skip when the package is already recorded in the desired state
	if existing, ok := current.Packages[name]; ok &&
		existing.Version == version && existing.Arch == arch {
		next := copyState(current)
		next.Packages[name] = existing
		return next, nil
	}

	if err := a.b.pkInstall(name); err != nil {
		return nil, fmt.Errorf("packagekit install %s: %w", name, err)
	}
	next := copyState(current)
	next.Packages[name] = state.PackageState{
		Name:    name,
		Version: version,
		Arch:    arch,
		Source:  state.SourceOfficial,
	}
	return next, nil
}

func (a *installAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()
	if err := a.b.pkRemove(name); err != nil {
		return nil, fmt.Errorf("packagekit revert install (remove) %s: %w", name, err)
	}
	next := copyState(current)
	delete(next.Packages, name)
	return next, nil
}

type removeAction struct {
	transaction.BaseAction
	b *Backend
}

func (a *removeAction) Description() string {
	return fmt.Sprintf("remove %s", a.Target())
}

func (a *removeAction) Validate(current *state.SystemState) error {
	if a.Target() == "" {
		return fmt.Errorf("packagekit: remove target is empty")
	}
	return nil
}

func (a *removeAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()
	next := copyState(current)
	delete(next.Packages, name)
	return next, nil
}

func (a *removeAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()
	if ps, ok := current.Packages[name]; ok {
		a.b.backup[name] = ps
	} else {
		// idempotent: removing a package that is not installed is a no-op
		next := copyState(current)
		delete(next.Packages, name)
		return next, nil
	}
	if err := a.b.pkRemove(name); err != nil {
		return nil, fmt.Errorf("packagekit remove %s: %w", name, err)
	}
	next := copyState(current)
	delete(next.Packages, name)
	return next, nil
}

func (a *removeAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()
	backup := a.b.backup[name]
	if err := a.b.pkInstall(name); err != nil {
		return nil, fmt.Errorf("packagekit revert remove (install) %s: %w", name, err)
	}
	next := copyState(current)
	next.Packages[name] = backup
	return next, nil
}
