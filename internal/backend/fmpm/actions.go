package fmpm

import (
	"fmt"
	"runtime"

	"codeberg.org/flmp/sysmanager/libsyscore/log"
	"codeberg.org/flmp/sysmanager/libsyscore/state"
	"codeberg.org/flmp/sysmanager/libsyscore/transaction"
)

type installAction struct {
	transaction.BaseAction
	b *Backend
}

func (a *installAction) Description() string {
	return "install " + a.Target()
}

func (a *installAction) Validate(current *state.SystemState) error {
	if a.Target() == "" {
		return fmt.Errorf("fmpm: package name is empty")
	}
	return nil
}

func (a *installAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()
	next := copyState(current)
	if next.Packages == nil {
		next.Packages = make(map[string]state.PackageState)
	}

	version := a.Params["version"]
	if version == "" {
		version = "1.0"
	}
	arch := a.Params["arch"]
	if arch == "" {
		arch = "amd64"
	}
	source := state.PackageSource(a.Params["source"])
	if source == "" {
		source = state.SourceOfficial
	}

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

	if !a.b.simulate && runtime.GOOS == "linux" {
		if err := a.b.cgoInstall(name); err != nil {
			return nil, fmt.Errorf("fmpm install: %w", err)
		}
	}

	next := copyState(current)
	if next.Packages == nil {
		next.Packages = make(map[string]state.PackageState)
	}

	version := a.Params["version"]
	if version == "" {
		version = "1.0"
	}
	arch := a.Params["arch"]
	if arch == "" {
		arch = "amd64"
	}
	source := state.PackageSource(a.Params["source"])
	if source == "" {
		source = state.SourceOfficial
	}

	next.Packages[name] = state.PackageState{
		Name:    name,
		Version: version,
		Arch:    arch,
		Source:  source,
	}

	log.Info("package installed", "name", name, "version", version, "arch", arch, "source", source, "mode", map[bool]string{true: "simulate", false: "real"}[a.b.simulate])
	return next, nil
}

func (a *installAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()

	next := copyState(current)
	delete(next.Packages, name)

	if !a.b.simulate && runtime.GOOS == "linux" {
		if err := a.b.cgoRemove(name); err != nil {
			return nil, fmt.Errorf("fmpm remove: %w", err)
		}
	}

	log.Info("package removed (revert)", "name", name, "mode", map[bool]string{true: "simulate", false: "real"}[a.b.simulate])
	return next, nil
}

type removeAction struct {
	transaction.BaseAction
	b *Backend
}

func (a *removeAction) Description() string {
	return "remove " + a.Target()
}

func (a *removeAction) Validate(current *state.SystemState) error {
	if a.Target() == "" {
		return fmt.Errorf("fmpm: package name is empty")
	}
	return nil
}

func (a *removeAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()
	if _, exists := current.Packages[name]; !exists {
		return nil, fmt.Errorf("fmpm: package %s is not installed", name)
	}
	next := copyState(current)
	delete(next.Packages, name)
	return next, nil
}

func (a *removeAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()

	pkg, exists := current.Packages[name]
	if !exists {
		return nil, fmt.Errorf("fmpm: package %s is not installed", name)
	}

	a.b.backup[name] = pkg

	if !a.b.simulate && runtime.GOOS == "linux" {
		if err := a.b.cgoRemove(name); err != nil {
			delete(a.b.backup, name)
			return nil, fmt.Errorf("fmpm remove: %w", err)
		}
	}

	next := copyState(current)
	delete(next.Packages, name)

	log.Info("package removed", "name", name, "version", pkg.Version, "mode", map[bool]string{true: "simulate", false: "real"}[a.b.simulate])
	return next, nil
}

func (a *removeAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	name := a.Target()

	orig, ok := a.b.backup[name]
	if !ok {
		return nil, fmt.Errorf("fmpm: no backup for package %s", name)
	}
	delete(a.b.backup, name)

	next := copyState(current)
	if next.Packages == nil {
		next.Packages = make(map[string]state.PackageState)
	}
	next.Packages[name] = orig

	if !a.b.simulate && runtime.GOOS == "linux" {
		if err := a.b.cgoInstall(name); err != nil {
			return nil, fmt.Errorf("fmpm install: %w", err)
		}
	}

	log.Info("package reinstalled (revert)", "name", name, "version", orig.Version, "mode", map[bool]string{true: "simulate", false: "real"}[a.b.simulate])
	return next, nil
}
