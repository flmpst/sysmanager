# SysManager DBus Interface — Public API

> **Version**: 0.6 (pre-1.0)
> **Bus name**: `org.flmp.SysManager`
> **Object path**: `/org/flmp/SysManager`
> **Interface**: `org.flmp.SysManager`

## Stability

This interface is **Public API**. Pre-1.0: refactoring allowed with migration path.
Post-1.0: backward compatibility enforced. Prefer appending methods over modifying.

## Access control

The daemon runs as root on the system bus. The DBus policy
(`dist/dbus-1/system.d/org.flmp.SysManager.conf`) restricts owning the name
to root but lets any local user call methods. **Per-action authorization is
enforced by polkit**: each method maps to a polkit action ID
`org.flmp.SysManager.<Method>` with defaults defined in
`dist/polkit-1/actions/org.flmp.SysManager.policy`:

- read-only queries (ListServices, History, SystemStatus, …) — allowed for
  local sessions
- `ReadConfig` and all mutating methods (Commit, Rollback, CreateService,
  RepoAdd, …) — `auth_admin_keep`

When the polkit authority is unreachable (minimal/dev systems), the
authorizer fails open with a logged warning. `SYSMGR_NO_POLKIT=1` forces
allow-all mode; `--simulate` also allows everything.

## Conventions

- Methods returning "String" return JSON-encoded payloads unless stated otherwise.
- All errors are DBus errors with human-readable, context-prefixed messages,
  e.g. `"commit: no backend can handle action install:firefox"`.
- All JSON field names are snake_case.

## Action types

Used by `AddAction`. Routed to backends via `transaction.Backend.CanHandle`.

| Type              | Target          | Handled by | Params |
|-------------------|-----------------|------------|--------|
| `install`         | package name    | packagekit/fmpm | `version`, `arch`, `source` (all optional) |
| `remove`          | package name    | packagekit/fmpm | — |
| `enable`/`disable`| unit name       | service    | — |
| `start`/`stop`    | unit name       | service    | — |
| `mask`/`unmask`   | unit name       | service    | — |
| `create_service`  | unit name       | service    | `content` (unit file, required) |
| `modify_config`   | absolute path   | config     | `content` (required unless `delete`), `operation` (`replace`/`append`/`remove`/`delete`, default `replace`), `mode` (octal string), `expected_checksum` (SHA256 of current content; conflict detection) |
| `semantic_config` | value           | config     | `verb` (required, see below) |

All mutating actions are **idempotent**: applying an action that would result
in no state change produces an empty diff and skips backend side effects.

### `semantic_config` verbs

| Verb           | Target    | Extra params | Notes |
|----------------|-----------|--------------|-------|
| `set_hostname` | hostname  | —            | RFC 1123 validated; writes `/etc/hostname` + `/etc/hosts` |
| `set_timezone` | Area/City | —            | via `timedatectl` |
| `set_locale`   | locale    | —            | via `update-locale` |
| `set_keymap`   | keymap    | —            | via `localectl` |
| `set_ntp`      | true/false/1/0 | —       | via `timedatectl` |
| `add_dns` / `remove_dns` | IP | —        | exact `nameserver` line match in `/etc/resolv.conf` |
| `add_hosts`    | IP        | `hostname`   | exact entry match in `/etc/hosts` |
| `remove_hosts` | IP        | —            | removes all lines with that IP |

Service unit names are validated: only `[a-zA-Z0-9_.@-]` and `:` are allowed;
`/`, `\`, `..` are rejected (unit files are written directly under
`/etc/systemd/system/`).

---

## Transaction methods

### `BeginTransaction() → String`

Creates a new pending transaction and returns its ID
(e.g. `"tx-1741698000000-1"`).

**Errors**: journal write failure.

### `AddAction(tx_id: String, action_type: String, target: String, params_json: String) → void`

Adds a validated action to a pending transaction. `params_json` is a JSON
object; pass `"{}"` or `""` for no params.

**Errors**: transaction not found / not pending, backend validation failed,
invalid params JSON.

### `Preview(tx_id: String) → String`

Computes the state diff of committing the transaction. Does not modify the
system. Returns a JSON `Diff` object (see schema).

**Errors**: transaction not found / not pending.

### `Commit(tx_id: String) → String`

Applies all actions through their backends, captures the resulting state, and
marks the transaction committed.

Before applying, an **automatic btrfs snapshot** of `/` is created
(description `auto: pre-commit <tx_id>`) unless `SYSMGR_AUTO_SNAPSHOT=0`.
Automatic snapshots are pruned to the newest 3, or the newest 1 when the
snapshots filesystem has less than 1 GiB free. Snapshot failures never abort
the commit.

**Returns**: `{"success": true, "transaction_id": "...", "duration_ms": 123}`

**Errors**: transaction not found / not pending, backend apply failure.
On config conflict (`expected_checksum` mismatch) the error message contains
`conflict:`; retry without the checksum to force.

### `Rollback(tx_id: String) → void`

Reverts all actions of a committed transaction in reverse order.

**Errors**: transaction not found / not committed, backend revert failure,
or any action in the transaction is marked not rollbackable.

**Rollback boundary**: every current action type (package install/remove,
service enable/disable/start/stop/mask/unmask, config modify, semantic
config, create_service) is fully rollbackable. The boundary explicitly
**excludes**: user home data, application databases, firmware, external
devices, and the root filesystem as a whole (snapshot rollback of `/` is
refused until the SRE exists). Action handlers declare `Rollbackable() =
false` for out-of-boundary operations; `Rollback` then refuses the whole
transaction instead of leaving the system in an unknown state.

### `CancelTransaction(tx_id: String) → void`

Cancels a pending transaction. Status becomes `cancelled`.

### `SetReason(tx_id: String, reason: String) → void`

Attaches a human-readable reason to a pending transaction (e.g. `"user
clicked Install firefox"`). Shown in `History` and used for audit trails.

### `GetTransaction(tx_id: String) → String`

Returns the full `Transaction` object (see schema).

### `DiffTransaction(tx_id: String) → String`

Returns the state diff a transaction produced (or would produce), in the
same schema as `Preview`. Works on transactions of any status.

### `History() → String`

Returns all transactions as a JSON array, newest first (`[]` when empty).

### `PurgeHistory(older_than_days: Int32) → Int64`

Deletes transactions older than N days (failed transactions are kept as
evidence), plus their events. Returns the number deleted.

### State versions & optimistic concurrency

Every transaction records the global `state_version` at `Begin`. Commits
are serialized globally; if another commit bumped the version in between,
`Commit` fails with *"state changed since transaction was created"* and the
caller must discard the transaction and re-preview. Rollback also bumps the
version. The CLI re-previews automatically once on this error.

---

## Service methods

### `ListServices() → String`

JSON array of `ServiceState` merged from systemd and committed transactions:
`[{"name","enabled","running","masked","description"}]`.

### `CreateService(name: String, content: String) → void`

Creates a systemd unit file transactionally (internally runs a
begin/add/commit cycle with action type `create_service`).

### `DaemonReload() → void`

Runs `systemctl daemon-reload`.

---

## Config methods

### `ReadConfig(path: String) → String`

Returns the raw content of a config file. The daemon reads as root; restrict
to root via the DBus policy.

---

## Package methods

Package install/remove inside transactions is handled by the packagekit or
fmpm backend. The following methods query repository state directly.

### `SearchPackages(query: String) → String`

JSON array: `[{"name","version","architecture","description","repository"}]`.
Empty query returns `[]`.

### `PackageInfo(name: String) → String`

Single package object (same shape as search entries).

### `PackageDetails(name: String) → String`

Enriched metadata: repo info plus PackageKit `GetDetails`
(`license`, `group`, `url`, `size`) and, for installed packages, the
owned `files` list.

### `ListInstalledPackages() → String`

JSON array of `[{"name","version"}]` from the last committed state, with
versions refreshed from the repository when available.

### `SuggestPackage(name: String) → (String, Bool)`

Returns (JSON array of `{"name","score"}`, whether the name or suggestions
are known). Used by the CLI for "did you mean" hints.

### `RepoList() → String`

JSON array of repositories: `[{"name","url","priority"}]`.

### `RepoAdd(name: String, url: String, priority: Int32) → void`

### `RepoRemove(name: String) → void`

### `RepoSync() → void`

Refreshes repository metadata.

---

## Snapshot methods

btrfs subvolume snapshots managed by `libsyscore/restore`. Metadata lives in
`<snapshots_dir>/snapshots.json` (default `/.snapshots/`).

### `CreateSnapshot(description: String) → String`

Creates a read-only snapshot of `/` and returns the snapshot ID
(e.g. `"snap-1741698000000000000"`).

### `ListSnapshots() → String`

JSON array: `[{"id","description","subvol","snapshot_dir","created_at","read_only","auto"}]`.
`auto` marks pre-commit automatic snapshots.

### `GetSnapshotInfo(id: String) → String`

Single snapshot object.

**Errors**: snapshot not found.

### `RollbackSnapshot(id: String) → void`

Replaces the snapshot's subvolume with the snapshot contents.

**Errors**: refuses to roll back `/` (root filesystem) until the recovery
environment (SRE) exists; use the recovery environment for OS rollback.

### `DeleteSnapshot(id: String) → void`

---

## System information & diagnostics

### `SystemStatus() → String`

JSON hardware/system overview: `{"system","cpu","memory","gpu","network","audio","filesystems","virtual_machine"}`.

### `Diagnose() → String`

Runs every module's `Diagnose()` plus daemon-level checks (journal
availability, snapshot filesystem space). Returns a JSON array:

```json
[{"module_id":"service","severity":"error","title":"systemd is not reachable","detail":"...","fix_hint":"..."}]
```

Severity: `error` | `warning` | `info`. Empty array means all checks passed.

### `CreateDiagnosticBundle() → String`

Collects system status, transaction history, package list, snapshots,
diagnostics, services, os-release, dmesg errors, journal errors, and the
sysmgr journal into a zip file. Returns the bundle path.

### `BootTime() → String`

Boot analysis from `systemd-analyze`: `{"summary","critical_chain","blame"}`
(blame limited to the 15 slowest units).

### `SystemDigest() → String`

Weekly activity summary from the journal plus live state:

```json
{
  "period_days": 7, "uptime_hours": 51.3,
  "committed": 12, "rolled_back": 1, "failed": 0, "cancelled": 2,
  "installs": 30, "removals": 4,
  "snapshots": 5, "auto_snapshots": 3, "snap_free_bytes": 53687091200,
  "anomalies": ["1 rollback(s) performed in the last 7 days"]
}
```

### `GetUpdates() → String`

Pending updates via PackageKit, categorized:

```json
[{"name":"openssl","version":"3.2.1-2","severity":"security","category":"security","summary":"..."}]
```

`category`: `security` | `kernel` | `normal`. `sysman update` applies them
in one transaction (`--security-only` for just the security subset); the
automatic pre-commit snapshot covers the update.

---

## Network (Tier 2, wraps NetworkManager)

Direct calls, no transaction. Read/write via `org.freedesktop.NetworkManager`.

### `NetworkStatus() → String`

```json
{
  "wireless_enabled": true,
  "devices": [
    {"interface": "wlan0", "type": "wifi", "state": "connected", "driver": "iwlwifi"},
    {"interface": "eth0", "type": "ethernet", "state": "disconnected", "driver": "e1000e"}
  ]
}
```

### `NetworkWifiPower(enable: Boolean) → void`

Sets NM `WirelessEnabled`.

### `NetworkScan() → void`

Requests a scan on the first WiFi device. Results are delivered through
NetworkManager to desktop applets; this method only triggers the scan.

---

## Boot (Tier 2, wraps systemd-boot)

### `BootList() → String`

```json
[{"id":"flmp-6.9.3.conf","title":"FLMP Linux","linux":"/vmlinuz-linux","default":true}]
```

### `BootSetDefault(id: String, once: Boolean) → void`

Sets the default boot entry via `bootctl` (or loader.conf fallback).
`once=true` boots the entry only on the next boot.

## Containers (Tier 2, wraps podman/docker)

### `ListContainers() → String`

```json
[{"id":"a1b2c3d4e5f6","name":"devbox","image":"localhost/dev:latest","status":"Up 2 hours","state":"running","runtime":"podman"}]
```

Prefers `podman`, falls back to `docker`. Read-only.

---

## Launcher

### `LaunchModule(name: String) → String`

Returns the shell command for the DE-native settings module
(e.g. `display` → `kcmshell6 kcm_kscreen`, falling back to
`<name>_fallback` for GNOME). The caller executes it.

**Errors**: unknown module.

---

## JSON Schemas

### Transaction

```json
{
  "id": "tx-1741698000000-1",
  "status": "committed",
  "reason": "enable profile developer",
  "actions": [
    { "type": "install", "target": "firefox", "params": {} }
  ],
  "state_before": { "packages": {}, "configs": {}, "services": {}, "boot": {}, "hardware": {} },
  "state_after":  { "packages": {}, "configs": {}, "services": {}, "boot": {}, "hardware": {} },
  "created_at": "2026-07-10T14:00:00+08:00",
  "committed_at": "2026-07-10T14:00:18+08:00"
}
```

Status values: `pending` | `committed` | `rolled_back` | `cancelled` | `failed`

### Diff (returned by Preview)

```json
{
  "entries": [
    {
      "type": "added",
      "component": "packages",
      "key": "firefox",
      "after": { "name": "firefox", "version": "130.0", "arch": "x86_64", "source": "official", "essential": false }
    },
    {
      "type": "changed",
      "component": "configs",
      "key": "/etc/ssh/sshd_config",
      "field": "content",
      "body": "@@ -1,3 +1,3 @@\n-Port 22\n+Port 2222"
    },
    {
      "type": "removed",
      "component": "packages",
      "key": "qt5",
      "before": { "name": "qt5", "version": "5.15" }
    }
  ]
}
```

Diff entry types: `added` | `removed` | `changed`
Components: `packages` | `configs` | `services`

---

## Example session

```
1. BeginTransaction()
   → "tx-1741698000000-1"

2. AddAction("tx-1741698000000-1", "install", "firefox", "{}")
   → (ok)

3. Preview("tx-1741698000000-1")
   → {"entries":[{"type":"added","component":"packages","key":"firefox",...}]}

4. Commit("tx-1741698000000-1")
   → {"success":true,"transaction_id":"tx-1741698000000-1","duration_ms":812}
   (auto snapshot "snap-..." created beforehand)

5. History()
   → [{"id":"tx-1741698000000-1","status":"committed",...}]
```

---

## Future additions (planned, not stable)

- Polkit authorization per method/action (replacing `AllowAll`)
- `DescribeTransaction(tx_id)` — human-readable summary
- `PurgeHistory(before_timestamp)` — journal cleanup
- Recovery environment (SRE) integration for root filesystem rollback
