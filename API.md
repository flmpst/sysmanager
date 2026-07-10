# SysManager DBus Interface — Public API

> **Version**: 0.1 (pre-1.0)
> **Bus name**: `org.flmp.SysManager`
> **Object path**: `/org/flmp/SysManager`
> **Interface**: `org.flmp.SysManager`

## Stability

This interface is **Public API**. Pre-1.0: refactoring allowed with migration path.
Post-1.0: backward compatibility enforced. Prefer appending methods over modifying.

---

## Methods

### `BeginTransaction() → String`

Creates a new pending transaction and returns its ID.

**Returns**: transaction ID (e.g. `"tx-1741698000000-1"`)

**Errors**:
- journal write failure

---

### `AddAction(tx_id: String, action_type: String, target: String) → void`

Adds an action to a pending transaction (without extra params).
Equivalent to `AddActionWithParams(tx_id, action_type, target, "{}")`.

### `AddActionWithParams(tx_id: String, action_type: String, target: String, params_json: String) → void`

Adds an action to a pending transaction with typed parameters.
Actions are validated against registered backends before being accepted.

**Params**:

| Param        | Type   | Description                         |
|-------------|--------|-------------------------------------|
| tx_id       | String | Transaction ID from BeginTransaction |
| action_type | String | One of: `install`, `remove`, `enable`, `disable`, `modify_config` |
| target      | String | Package name, service name, or config path |
| params_json | String | JSON object with action-specific params |

**Action-specific params** (`params_json`):

| Action Type    | Param              | Description                                    |
|---------------|-------------------|------------------------------------------------|
| `modify_config` | `content`         | New file content (required)                    |
| `modify_config` | `mode`            | File mode as octal string, e.g. `"0644"` (optional) |
| `modify_config` | `expected_checksum` | SHA256 of expected current content (conflict detection) |

**Errors**:
- transaction not found
- transaction is not pending
- backend validation failed
- invalid params JSON

---

### `Preview(tx_id: String) → String`

Computes the state diff that would result from committing the transaction.
Does not modify system state.

**Returns**: JSON-encoded `Diff` object (see schema below).

**Errors**:
- transaction not found
- transaction is not pending

---

### `Commit(tx_id: String) → void`

Applies all actions in the transaction through their respective backends,
captures the resulting system state, and records the transaction as committed.

**Errors**:
- transaction not found
- transaction is not pending
- a backend could not handle an action

---

### `Rollback(tx_id: String) → void`

Reverses all actions in reverse order through their respective backends.
Only applicable to committed transactions.

**Errors**:
- transaction not found
- transaction is not committed
- a backend rollback failed

---

### `History() → String`

Returns all transactions ordered by creation time (newest first).

**Returns**: JSON array of `Transaction` objects (see schema below).
Returns `[]` if no transactions exist.

---

## JSON Schemas

### Transaction (as stored in journal)

```json
{
  "id": "tx-1741698000000-1",
  "status": "committed",
  "actions": [
    {
      "type": "install",
      "target": "firefox",
      "params": {}
    }
  ],
  "state_before": { "packages": {}, "configs": {}, "services": {}, "boot": {}, "hardware": {} },
  "state_after":  { "packages": {}, "configs": {}, "services": {}, "boot": {}, "hardware": {} },
  "created_at": "2026-07-10T14:00:00+08:00",
  "committed_at": "2026-07-10T14:00:18+08:00"
}
```

Status values: `pending` | `committed` | `rolled_back` | `failed`

### Diff (returned by Preview)

```json
{
  "entries": [
    {
      "type": "added",
      "component": "packages",
      "key": "firefox",
      "after": {
        "name": "firefox",
        "version": "130.0",
        "arch": "x86_64",
        "source": "official",
        "essential": false
      }
    },
    {
      "type": "changed",
      "component": "configs",
      "key": "/etc/ssh/sshd_config",
      "before": { "path": "/etc/ssh/sshd_config", "checksum": "abc123" },
      "after":  { "path": "/etc/ssh/sshd_config", "checksum": "def456" }
    },
    {
      "type": "removed",
      "component": "packages",
      "key": "qt5",
      "before": { "name": "qt5", "version": "5.15", "arch": "x86_64", "source": "official" }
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

2. AddAction("tx-1741698000000-1", "install", "firefox")
   → (ok)

3. Preview("tx-1741698000000-1")
   → {"entries":[{"type":"added","component":"packages","key":"firefox",...}]}

4. Commit("tx-1741698000000-1")
   → (ok)

5. History()
   → [{"id":"tx-1741698000000-1","status":"committed",...}]
```

---

## Error convention

All methods return a DBus error on failure. The error message is a human-readable
string prefixed with context, e.g.:

- `"get tx: transaction tx-xxx not found"`
- `"commit: no backend could handle action install:firefox"`

Callers should inspect error messages for diagnosis.

---

## Future additions (planned, not stable)

The following methods are under consideration and **not yet part of the public API**:

- `DescribeTransaction(tx_id)` — human-readable summary
- `PurgeHistory(before_timestamp)` — journal cleanup
