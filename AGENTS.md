# AGENTS.md — sysmanager project conventions

## Project overview

sysmanager is a YaST-like system management platform for a new Linux distribution.
Core philosophy: **Every system change is understandable, reversible, and recoverable.**

- Binary: `sysmgr`
- DBus interface: `org.flmp.SysManager`
- Journal storage: SQLite
- Core library: `libsyscore/`
- Daemon: `internal/daemon/`

## Build & run

```bash
go build -o sysmgr ./cmd/sysmgr
go build -o sysman ./cmd/sysman

# Run daemon (session bus)
./sysmgr

# Install as systemd service (root)
sudo ./sysmgr --install

# Run in simulation mode (no real system calls)
./sysmgr --simulate
```

## Test

```bash
go test ./...
```

## Lint

```bash
go vet ./...
```

## Committing

- Commit regularly — no need to ask permission
- Use descriptive commit messages explaining what and why
- Keep libfmpm.so out of version control (already in .gitignore)
- Run `go test ./... && go vet ./...` before each commit

## Code conventions

- Go standard formatting (`gofmt`)
- Errors are wrapped with context: `fmt.Errorf("context: %w", err)`
- DBus method names are PascalCase (exported Go methods)
- All JSON fields use snake_case
- Prefer `modernc.org/sqlite` (pure Go) for SQLite

## Architecture rules

- **GUI never runs as root** — GUI → DBus → sysmanagerd (root)
- **Daemon has no desktop dependencies** — KCM/CLI are separate consumers of the same DBus API
- **All system changes are transactions** — use `libsyscore/transaction` with preview + commit + rollback
- **Modules are the unit of extension** — each module implements `Module` interface, registered at compile time (future: `.so` plugins)
- **State model is central** — `libsyscore/state` defines the system state; diff/merge/conflict detection lives there
- **Don't reinvent the wheel** — wrap NetworkManager, KScreen, systemd-logind etc. instead of replacing them

## Module interface (long-term target)

```go
type Module interface {
    Metadata() ModuleMeta           // id, name, icon, category, tier
    RegisterCLI(reg *CLIRegistry)   // inject CLI commands
    RegisterDBus(reg *DBusRegistry) // inject DBus methods
    Diagnose() []Problem            // for system doctor
    CreatePage() Page               // GUI page (future)
}
```

Modules live in `modules/<name>/` and register themselves at compile time via `init()`.
Long-term goal: load from `/usr/lib/sysmanager/modules/*.so` at daemon startup.
This architecture means network, display, user, storage, docker — all are just modules.
SysManager core only orchestrates.

## Module tiers

**Tier 1 — Self-managed (core):** Full transaction support (preview/commit/rollback).
  - `package` (fmpm), `service` (systemd), `config` (files), `snapshot` (btrfs), `transaction`

**Tier 2 — Wrapped:** SysManager reads/writes via existing DBus APIs. No transaction, but unified entry.
  - `network` → `org.freedesktop.NetworkManager`
  - `storage` → `org.freedesktop.UDisks2`
  - `boot` → `grubby` / `efibootmgr`

**Tier 3 — Pure entry:** Just launches the DE-native tool (KCM, gnome-control-center, etc.).
  - `display` → `kcmshell6 kcm_kscreen` / `gnome-control-center display`
  - `user` → `systemsettings kcm_users` / `gnome-control-center user-accounts`

`LaunchModule` is a new action type: the daemon returns which KCM/GNOME module to open; the GUI calls `Open()`, the CLI prints a hint.

## System Overview

A dashboard aggregating:
  Hostname | Kernel | CPU | Memory | GPU | Bootloader | FS | Network | Updates | Services | Last Snapshot

Each item links to the relevant module. This is the YaST-style landing page.

## API stability

- DBus interface, SQLite schema, C ABI are **Public API**
- Prefer appending over modifying existing interfaces
- Pre-1.0: refactoring allowed with migration path
- Post-1.0: backward compatibility enforced

## Design principle (scope filter)

When considering a new feature, ask:
> Does it make the system more **understandable**, more **reversible**, or more **recoverable**?

If no to all three, it's not the current priority.

## Relevant Files

- `cmd/sysman/main.go`: CLI entry with session→system bus auto-fallback
- `cmd/sysman/commands/common.go`: `RunTx`/`RunMultiTx`, `PrettyJSON`, `Confirm`, `Fatal`, suggestion logic, SIGINT cancellation
- `cmd/sysman/commands/registry.go`: Command tree — `install`, `remove`, `enable`, `disable`, `config`, `package`, `snapshot`, `service`, `transaction`, `history`, `rollback`
- `cmd/sysman/commands/stubs.go`: `service {enable,disable,start,stop,mask,unmask,status,list}`
- `cmd/sysman/commands/service_cmd.go`: `handleServiceList`, `handleServiceStatus`
- `cmd/sysman/commands/package_cmd.go`: `handlePackageSearch`, `handlePackageInfo`, `handlePackageList`
- `cmd/sysman/commands/config_cmd.go`: `handleConfigGet`, `handleFileReplace/Append/RemoveLine`
- `cmd/sysman/commands/transaction_cmd.go`: `txBegin/Add/Preview/Commit/Rollback/History`, `FormatHistory`, `handleTopRollback`
- `cmd/sysman/commands/snapshot_cmd.go`: `handleSnapCreate/List/Rollback/Delete`
- `cmd/sysman/commands/system_cmd.go`: `handleSystemStatus`
- `cmd/sysmgr/main.go`: Daemon entry with `--system-bus`, `--simulate`, `--log-level`, `--install`; auto-system-bus when root
- `cmd/sysmgr/sysmgr.service`: systemd unit template
- `internal/daemon/daemon.go`: Daemon struct with all backends + snapMgr
- `internal/daemon/interface.go`: DBus methods — all transaction ops, `ListServices`, `ReadConfig`, `SearchPackages`, `SuggestPackage`, `CreateSnapshot`, `ListSnapshots`, `RollbackSnapshot`, `DeleteSnapshot`, `PackageInfo`, `ListInstalledPackages`, `SystemStatus`
- `internal/backend/service/backend.go`: 6 action types, `CanHandle`, `Plan`/`Apply`/`Revert`, `ListServices`
- `internal/backend/config/backend.go`: `Plan`/`Apply`/`Revert`, `ReadConfig`, `CanHandle`
- `internal/backend/fmpm/backend.go`: `Plan`/`Apply`/`Revert`, `SuggestPackages`, `SearchPackages`, `PackageInfo`, `CanHandle`
- `libsyscore/transaction/backend.go`: Backend interface with `CanHandle`, `handlerFor`
- `libsyscore/transaction/action.go`: ActionHandler interface, BaseAction struct
- `libsyscore/transaction/transaction.go`: `StatusCancelled`, `Cancel()`, `LastState()`, field-level diff via `handlerFor` routing
- `libsyscore/state/diff.go`: Field-level diff engine
- `libsyscore/state/types.go`: `ServiceState` with `Masked` and `Description`
- `libsyscore/hardware/linux.go`: Linux hardware detection (CPU, memory, GPU, network, audio)
- `libsyscore/restore/restore.go`: btrfs snapshot manager (Create/List/Rollback/Delete)
- `docs/cli.md`: CLI command specification
