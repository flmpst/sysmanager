# sysman CLI — Command Specification

## Design

`sysman` is a layered CLI:

- **High-level commands** hide the transaction model from the user
- **`transaction` subcommands** expose the low-level plumbing for debugging

Every system modification goes through: `Begin → AddAction → Preview → Commit`.

## Commands (MVP)

### `sysman install <package>`

Install a package.

- Backend: `fmpm` (real) / simulated (`SYSMGR_SIMULATE_FMPM=1`)
- Transaction: begin → add (install) → preview → confirm → commit
- State: adds package to `SystemState.Packages`

### `sysman remove <package>`

Remove a package.

- Backend: `fmpm`
- Transaction: begin → add (remove) → preview → confirm → commit
- State: removes package from `SystemState.Packages`

### `sysman enable <service>`

Enable a systemd service.

- Backend: `service` (real: `systemctl enable`) / simulated (`SYSMGR_SIMULATE_SERVICE=1`)
- Transaction: begin → add (enable) → preview → confirm → commit
- State: sets `ServiceState.Enabled = true`

### `sysman disable <service>`

Disable a systemd service.

- Backend: `service` (real: `systemctl disable`) / simulated
- Transaction: begin → add (disable) → preview → confirm → commit
- State: sets `ServiceState.Enabled = false`

### `sysman config file replace <path> <content>`

Replace an entire configuration file with new content (atomic write).

- Backend: `config` (real: atomic write + backup) / simulated (`SYSMGR_SIMULATE_CONFIG=1`)
- Guarantees: write is atomic (temp → fsync → rename); never produces half-written files
- Transaction: begin → add (modify_config) → preview → confirm → commit
- State: adds/updates `SystemState.Configs[path]`
- Note: this is a **low-level file operation** — prefer higher-level config commands when available

### `sysman snapshot create`

Create a Btrfs snapshot. (stub — library exists but not wired to DBus)

### `sysman snapshot list`

List snapshots. (stub)

### `sysman snapshot restore <id>`

Rollback to a snapshot. (stub)

### `sysman history`

Show all committed transactions as JSON.

- DBus: `History()`
- Data: transactions from SQLite journal, newest first

### `sysman transaction begin`

Start a new transaction. Returns a transaction ID.

- DBus: `BeginTransaction()`
- State: inherits `StateBefore` from last committed transaction's `StateAfter`

### `sysman transaction add <tx> <type> <target> [params_json]`

Add an action to a pending transaction.

- DBus: `AddActionWithParams(tx, type, target, params)`
- Types: `install`, `remove`, `enable`, `disable`, `modify_config`

### `sysman transaction preview <tx>`

Preview what a transaction would change. Returns JSON diff.

- DBus: `Preview(tx)`
- Output: `Diff` with added/removed/changed entries

### `sysman transaction commit <tx>`

Commit (execute) a pending transaction.

- DBus: `Commit(tx)`
- Side effects: calls backend.Apply() for each action

### `sysman transaction rollback <tx>`

Rollback a committed transaction.

- DBus: `Rollback(tx)`
- Side effects: calls backend.Revert() for each action (reverse order)

### `sysman transaction history`

Alias for `sysman history`.

### `sysman help [command]`

Show help.

---

## Future Commands (not yet implemented)

| Command | Status |
|---------|--------|
| `sysman repo list/add/remove/refresh` | Coming soon |
| `sysman system status/doctor/repair` | Coming soon |
| `sysman config get/show/unset` | Coming soon |
| `sysman config set` | Replaced by `config file replace` |
| `sysman package search/info/list` | Coming soon |
| `sysman service list` | Coming soon |

---

## Backend Coverage

| Action type | fmpm | config | service | restore |
|-------------|------|--------|---------|---------|
| install     | ✅   | ❌     | ❌      | ❌      |
| remove      | ✅   | ❌     | ❌      | ❌      |
| modify_config | ❌ | ✅    | ❌      | ❌      |
| enable      | ❌   | ❌     | ✅      | ❌      |
| disable     | ❌   | ❌     | ✅      | ❌      |
| snapshot    | ❌   | ❌     | ❌      | ✅*     |

*\* restore library exists but not wired to DBus yet*

## Daemon

```
sysmgr [--system-bus] [--simulate]
```

- `--system-bus`: connect to system bus (requires root)
- `--simulate`: enable all simulation backends for testing
