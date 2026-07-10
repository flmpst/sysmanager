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
go run ./cmd/sysmgr
```

## Test

```bash
go test ./...
```

## Lint

```bash
go vet ./...
```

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
- **Backends are pluggable** — fmpm, config, service each implement `transaction.Backend` interface
- **State model is central** — `libsyscore/state` defines the system state; diff/merge/conflict detection lives there

## API stability

- DBus interface, SQLite schema, C ABI are **Public API**
- Prefer appending over modifying existing interfaces
- Pre-1.0: refactoring allowed with migration path
- Post-1.0: backward compatibility enforced

## Design principle (scope filter)

When considering a new feature, ask:
> Does it make the system more **understandable**, more **reversible**, or more **recoverable**?

If no to all three, it's not the current priority.
