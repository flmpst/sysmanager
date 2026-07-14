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
- **Modules are the unit of extension** — each module implements `Module` interface, registered at compile time (future: JSON-RPC)
- **Core doesn't know about extension internals** — `Registry` is the only bridge; providers are swappable
- **Don't reinvent the wheel** — wrap NetworkManager, KScreen, systemd-logind etc. instead of replacing them
- **Extension isolation** — external extensions communicate over Unix Socket, not dlopen

## Extension architecture

Extensions will be supported via **providers**, not a single mechanism. Core only knows:

```go
type ExtensionProvider interface {
    List() []Extension
}
```

Built-in extensions (compile-time `init()`), RPC extensions (JSON-RPC over Unix Socket),
and future DBus-discovered extensions all implement the same `Extension` interface.

```text
CLI / GUI
    │
  DBus
    │
 sysmgr (core)
    │
 Registry
    │
 ┌────┴────┐
Builtin   RPC Provider
Provider     │
         /usr/lib/sysmanager/extensions/network/
         /usr/lib/sysmanager/extensions/boot/
         /usr/lib/sysmanager/extensions/podman/
```

**Extension = separate process** (not Go `plugin`). Communication is JSON-RPC 2.0 over Unix Socket.

Benefits:
- Crash isolation — extension panic doesn't kill sysmgr
- Language-agnostic — Go, Rust, Python, C++ all work
- Per-extension sandboxing via systemd (CAP_NET_ADMIN per socket, PrivateTmp, etc.)
- True hot-plug: `systemctl start sysmanager-network` → page appears

### JSON-RPC protocol (inspired by LSP)

```
sysmgr ↔ network-extension over /run/sysmanager/ext/network.sock
```

Handshake:
```json
{"jsonrpc":"2.0","id":1,"method":"Initialize","params":{}}
→ {"id":"network","version":"1.0","commands":["connect","disconnect"],"pages":["network"]}
```

Pages:
```json
{"jsonrpc":"2.0","id":2,"method":"GetPages","params":{}}
→ [{"id":"network","title":"Network"}]
```

Invoke:
```json
{"jsonrpc":"2.0","id":3,"method":"Invoke","params":{"page":"network","action":"connect","args":{}}}
```

## Module interface (compile-time builtin)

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
The same interface will later be served over JSON-RPC by external extensions.
SysManager core only orchestrates — it doesn't know how network works.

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

## Extension rollout plan

| Phase | What | How |
|-------|------|-----|
| **1.0** | Compile-time only | All extensions via `init()` registration |
| **1.1** | Provider abstraction | Pull `ExtensionProvider` out of Registry; built-in becomes one provider |
| **2.0** | External RPC | Load external extensions from `/usr/lib/sysmanager/extensions/*/` over Unix Socket |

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
