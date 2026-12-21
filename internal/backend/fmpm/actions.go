package fmpm

import (
	"fmt"
	"runtime"
	"strings"

	"github.com/flmpst/sysmanager/libsyscore/log"
	"github.com/flmpst/sysmanager/libsyscore/state"
	"github.com/flmpst/sysmanager/libsyscore/transaction"
)

func normalizeArch(arch string) string {
	switch strings.TrimSpace(arch) {
	case "", "amd64":
		return "x86_64"
	case "386":
		return "i386"
	case "arm64":
		return "aarch64"
	default:
		return strings.TrimSpace(arch)
	}
}

func parseTargetSpec(target, paramArch string) (name, arch, key string) {
	name = strings.TrimSpace(target)
	arch = paramArch
	if idx := strings.IndexByte(name, ':'); idx >= 0 {
		arch = name[idx+1:]
		name = name[:idx]
	}
	arch = normalizeArch(arch)
	key = pkgKey(name, arch)
	return name, arch, key
}

func pkgKey(name, arch string) string {
	return name + ":" + normalizeArch(arch)
}

func lookupPkg(pkgs map[string]state.PackageState, name, arch string) (string, state.PackageState, bool) {
	if pkgs == nil {
		return "", state.PackageState{}, false
	}
	k := pkgKey(name, arch)
	if p, ok := pkgs[k]; ok {
		return k, p, true
	}
	// Fallback for legacy unkeyed entries in older journals
	if p, ok := pkgs[name]; ok && (p.Arch == "" || normalizeArch(p.Arch) == normalizeArch(arch)) {
		return name, p, true
	}
	return k, state.PackageState{}, false
}

// applySolverPlan projects a real libsolver OutputData plan onto SystemState.
func applySolverPlan(b *Backend, current *state.SystemState, action, target string) (*state.SystemState, bool, error) {
	if b.simulate || b.client == nil {
		return nil, false, nil
	}
	out, err := b.client.PlanAction(action, target)
	if err != nil {
		return nil, true, err
	}
	if out.Status != "SUCCESS" {
		msg := ""
		if out.ConflictReport != nil {
			msg = out.ConflictReport.Message
		}
		if msg == "" {
			msg = "dependency conflict"
		}
		return nil, true, fmt.Errorf("fmpm solver conflict: %s", msg)
	}
	next := copyState(current)
	if next.Packages == nil {
		next.Packages = make(map[string]state.PackageState)
	}
	for _, item := range out.TransactionPlan {
		arch := normalizeArch(item.Architecture)
		k := pkgKey(item.PackageName, arch)
		switch item.Action {
		case "REMOVE":
			delete(next.Packages, k)
			delete(next.Packages, item.PackageName)
		case "INSTALL", "UPGRADE", "DOWNGRADE":
			next.Packages[k] = state.PackageState{
				Name:    item.PackageName,
				Version: item.NewVersion,
				Arch:    arch,
				Source:  state.SourceOfficial,
			}
		}
	}
	return next, true, nil
}

type installAction struct {
	transaction.BaseAction
	b *Backend
}

func (a *installAction) Description() string {
	return "install " + a.Target()
}

func (a *installAction) Validate(current *state.SystemState) error {
	if strings.TrimSpace(a.Target()) == "" {
		return fmt.Errorf("fmpm: package name is empty")
	}
	return nil
}

func (a *installAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	if planned, usedSolver, err := applySolverPlan(a.b, current, "INSTALL", a.Target()); usedSolver {
		return planned, err
	}

	name, arch, key := parseTargetSpec(a.Target(), a.Params["arch"])
	next := copyState(current)
	if next.Packages == nil {
		next.Packages = make(map[string]state.PackageState)
	}

	version := a.Params["version"]
	if version == "" {
		version = "1.0"
	}
	source := state.PackageSource(a.Params["source"])
	if source == "" {
		source = state.SourceOfficial
	}

	next.Packages[key] = state.PackageState{
		Name:    name,
		Version: version,
		Arch:    arch,
		Source:  source,
	}
	return next, nil
}

func (a *installAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	name, arch, key := parseTargetSpec(a.Target(), a.Params["arch"])

	version := a.Params["version"]
	if version == "" {
		version = "1.0"
	}
	source := state.PackageSource(a.Params["source"])
	if source == "" {
		source = state.SourceOfficial
	}

	if _, existing, ok := lookupPkg(current.Packages, name, arch); ok &&
		existing.Version == version && normalizeArch(existing.Arch) == arch && existing.Source == source {
		log.Info("package install (no-op)", "pkg", key)
		return copyState(current), nil
	}

	if !a.b.simulate && runtime.GOOS == "linux" {
		if err := a.b.cgoInstall(a.Target()); err != nil {
			return nil, fmt.Errorf("fmpm install: %w", err)
		}
		if plan, _ := a.b.HasPendingOfflineUpdate(); plan != nil {
			a.b.stagedOffline = true
			log.Info("package install staged for @sre offline update", "pkg", key)
			return copyState(current), nil
		}
		next := copyState(current)
		if err := a.b.RefreshState(next); err == nil {
			return next, nil
		}
	}

	next := copyState(current)
	if next.Packages == nil {
		next.Packages = make(map[string]state.PackageState)
	}
	next.Packages[key] = state.PackageState{
		Name:    name,
		Version: version,
		Arch:    arch,
		Source:  source,
	}

	log.Info("package installed", "pkg", key, "version", version, "source", source, "mode", map[bool]string{true: "simulate", false: "real"}[a.b.simulate])
	return next, nil
}

func (a *installAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	name, _, key := parseTargetSpec(a.Target(), a.Params["arch"])

	next := copyState(current)
	delete(next.Packages, key)
	delete(next.Packages, name)

	if !a.b.simulate && runtime.GOOS == "linux" {
		if err := a.b.cgoRemove(a.Target()); err != nil {
			return nil, fmt.Errorf("fmpm remove: %w", err)
		}
	}

	log.Info("package removed (revert)", "pkg", key, "mode", map[bool]string{true: "simulate", false: "real"}[a.b.simulate])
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
	if strings.TrimSpace(a.Target()) == "" {
		return fmt.Errorf("fmpm: package name is empty")
	}
	name, arch, _ := parseTargetSpec(a.Target(), a.Params["arch"])
	if current != nil {
		if _, pkg, ok := lookupPkg(current.Packages, name, arch); ok && pkg.Essential {
			return fmt.Errorf("fmpm: refusing to remove essential package %s:%s", name, arch)
		}
	}
	return nil
}

func (a *removeAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	if planned, usedSolver, err := applySolverPlan(a.b, current, "REMOVE", a.Target()); usedSolver {
		return planned, err
	}
	name, _, key := parseTargetSpec(a.Target(), a.Params["arch"])
	next := copyState(current)
	delete(next.Packages, key)
	delete(next.Packages, name)
	return next, nil
}

func (a *removeAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	name, arch, key := parseTargetSpec(a.Target(), a.Params["arch"])

	actualKey, pkg, exists := lookupPkg(current.Packages, name, arch)
	if !exists {
		log.Info("package remove (no-op)", "pkg", key)
		return copyState(current), nil
	}
	if pkg.Essential {
		return nil, fmt.Errorf("fmpm: refusing to remove essential package %s", key)
	}

	a.b.backup[key] = pkg

	if !a.b.simulate && runtime.GOOS == "linux" {
		if err := a.b.cgoRemove(a.Target()); err != nil {
			delete(a.b.backup, key)
			return nil, fmt.Errorf("fmpm remove: %w", err)
		}
		next := copyState(current)
		if err := a.b.RefreshState(next); err == nil {
			return next, nil
		}
	}

	next := copyState(current)
	delete(next.Packages, actualKey)
	delete(next.Packages, key)

	log.Info("package removed", "pkg", key, "mode", map[bool]string{true: "simulate", false: "real"}[a.b.simulate])
	return next, nil
}

func (a *removeAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	name, arch, key := parseTargetSpec(a.Target(), a.Params["arch"])

	next := copyState(current)
	if next.Packages == nil {
		next.Packages = make(map[string]state.PackageState)
	}

	pkg, ok := a.b.backup[key]
	if !ok {
		pkg = state.PackageState{
			Name:    name,
			Version: "1.0",
			Arch:    arch,
			Source:  state.SourceOfficial,
		}
	}

	if !a.b.simulate && runtime.GOOS == "linux" {
		if err := a.b.cgoInstall(a.Target()); err != nil {
			return nil, fmt.Errorf("fmpm reinstall: %w", err)
		}
	}

	next.Packages[key] = pkg
	delete(a.b.backup, key)

	log.Info("package reinstalled (revert)", "pkg", key, "mode", map[bool]string{true: "simulate", false: "real"}[a.b.simulate])
	return next, nil
}

type upgradeAction struct {
	transaction.BaseAction
	b *Backend
}

func (a *upgradeAction) Description() string {
	if a.Target() == "" || a.Target() == "*" {
		return "upgrade all packages"
	}
	return "upgrade " + a.Target()
}

func (a *upgradeAction) Validate(current *state.SystemState) error {
	return nil
}

func (a *upgradeAction) Plan(current *state.SystemState) (*state.SystemState, error) {
	if planned, usedSolver, err := applySolverPlan(a.b, current, "UPGRADE", a.Target()); usedSolver {
		return planned, err
	}
	next := copyState(current)
	if a.Target() != "" && a.Target() != "*" {
		name, arch, key := parseTargetSpec(a.Target(), a.Params["arch"])
		if next.Packages == nil {
			next.Packages = make(map[string]state.PackageState)
		}
		ver := a.Params["version"]
		if ver == "" {
			ver = "2.0"
		}
		next.Packages[key] = state.PackageState{
			Name:    name,
			Version: ver,
			Arch:    arch,
			Source:  state.SourceOfficial,
		}
	}
	return next, nil
}

func (a *upgradeAction) Apply(current *state.SystemState) (*state.SystemState, error) {
	if !a.b.simulate && runtime.GOOS == "linux" {
		if err := a.b.cgoUpgrade(a.Target()); err != nil {
			return nil, fmt.Errorf("fmpm upgrade: %w", err)
		}
		if plan, _ := a.b.HasPendingOfflineUpdate(); plan != nil {
			a.b.stagedOffline = true
			log.Info("upgrade staged for @sre offline update", "target", a.Target())
			return copyState(current), nil
		}
		next := copyState(current)
		if err := a.b.RefreshState(next); err == nil {
			return next, nil
		}
	}
	if a.Params["offline"] == "1" {
		a.b.stagedOffline = true
		return copyState(current), nil
	}
	return a.Plan(current)
}

func (a *upgradeAction) Revert(current *state.SystemState) (*state.SystemState, error) {
	return nil, fmt.Errorf("fmpm: upgrade rollback requires Btrfs snapshot restore via sysmanager")
}

func (a *upgradeAction) Rollbackable() bool {
	return false
}
