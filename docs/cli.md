# sysman CLI — Command Specification

`sysman` is the command-line client for the SysManager daemon
(`org.flmp.SysManager`). Every system modification goes through a
transaction: `Begin → AddAction → Preview → confirm → Commit`.

- High-level commands hide the transaction model
- `transaction` subcommands expose the plumbing for debugging
- Global flag: `--reason "text"` attaches an audit reason to the transaction
- Global flag (config commands): `--force` / `-f` overwrites external changes
- Simulation env: `SYSMGR_SIMULATE_SERVICE/CONFIG/FMPM/PACKAGEKIT/NETWORK=1`
- Rollback boundary: root-filesystem snapshot rollback belongs to the SRE

## Packages

### `sysman install <name>... [--no-suggest]`

Install packages in one transaction. Suggests corrections for typos
("did you mean"). Already-installed packages are no-ops (idempotent).

### `sysman remove <name>... [--purge] [--no-suggest]`

Remove packages. `--purge` also deletes `/etc/<name>.conf` and
`/etc/default/<name>` (transactional, backed up, rollback-able).
Removing an absent package is a no-op.

### `sysman update [--security-only]`

Apply pending updates from PackageKit `GetUpdates`, grouped as
security/kernel/normal. One transaction; the automatic pre-commit
snapshot covers rollback. `--security-only` applies just the security set.

### `sysman package search <query>` / `info <name>` / `show <name>` / `list`

- `search` — repository search
- `info` — basic metadata
- `show` — full details: license, group, url, size, owned files (PackageKit)
- `list` — installed packages from the last committed state

### `sysman profile list` / `show <name>` / `enable <name> [--with a,b]`

Software collections: `developer`, `gaming` builtins plus
`/usr/share/sysmanager/profiles/*.yaml`. `enable` installs the bundle in
one transaction; `--with` adds optional components.

### `sysman channel list` / `switch <name>`

Repository channels (stable/testing/nightly). `switch` removes other
channels' repos, adds the target's, syncs. (Not yet rollbackable.)

### `sysman migrate export <file> [--with-configs]` / `import <file>`

Export installed packages (+ modified config contents, 0600) to JSON;
import installs everything and restores configs in one transaction.

## Services

### `sysman service list` / `status <name>`

List/show systemd units (merged with committed state).

### `sysman service enable|disable|start|stop|mask|unmask <name>`

State-changing operations via transactions; repeated operations are
no-ops. Top-level `enable`/`disable` are aliases.

### `sysman service create <name>`

Create a unit file interactively (editor or prompts) and commit it.

## Configuration

### `sysman config get <path>`

Print file content (read as root via the daemon).

### `sysman config set hostname|timezone|locale|keymap|ntp <value>`

Semantic config with validation (hostname RFC 1123, timezone Area/City,
locale/keymap whitelists, ntp true/false). Backed up and rollback-able.

### `sysman config set file <path> <content>` / `file replace|append|remove-line <path> <content> [--force]`

Low-level file operations (atomic write, backup). The CLI first records
the current content's checksum; if the file was modified externally
(vim), commit fails with a conflict and offers
**overwrite / edit ($EDITOR) / cancel**. `--force` overwrites directly.

### `sysman config add|remove dns <ip>` / `add|remove hosts <ip> [hostname]`

`/etc/resolv.conf` and `/etc/hosts` entries with exact-line matching
(no duplicates, no substring mistakes).

## Snapshots (btrfs)

### `sysman snapshot create <description>` / `list` / `info <id>` / `rollback <id>` / `delete <id>`

Automatic snapshots are created before every commit (disable with
`SYSMGR_AUTO_SNAPSHOT=0`); retention keeps the newest 3 (1 on tiny
filesystems). Manual snapshots are never auto-pruned.

Rolling back `/` is refused in normal mode — use the recovery
environment (SRE).

## Transactions

### `sysman transaction begin|add|preview|commit|rollback|show|diff|history|purge`

- `begin` → prints tx id
- `add <tx> <type> <target> [params_json]`
- `preview <tx>` — diff of pending changes
- `commit <tx>` — commits are serialized globally; if the system state
  changed since `begin` (optimistic concurrency), commit fails with
  *state changed* and the CLI re-previews automatically once
- `rollback <tx>` — revert a committed transaction (top-level
  `sysman rollback <tx>` alias)
- `show <tx>` — full transaction JSON
- `diff <tx>` — file-level unified diff of any transaction
- `history [--json]` — all transactions, with reasons (alias:
  top-level `sysman history`)
- `purge <days>` — delete history older than N days (failed kept)

## System

### `sysman system status` / `overview` / `doctor` / `repair` / `report` / `boot-time` / `digest`

- `status` — hardware summary
- `overview` — dashboard (incl. services/snapshots counts)
- `doctor` — module diagnostics with severities and fix hints
- `repair` — repo sync (offline repair is an SRE capability)
- `report` — diagnostic bundle zip for bug reports
- `boot-time` — systemd-analyze summary/critical-chain/blame
- `digest` — weekly activity summary with anomalies

### `sysman network list` / `wifi on|off` / `scan`

NetworkManager wrapper (CLI only; GUI stays with the desktop applet).

### `sysman container list`

podman (preferred) or docker containers.

### `sysman repo list|add|remove|refresh`

Repository management via fmpm.

### `sysman display` / `user` / `boot`

Deep-links into the DE's native settings modules (`LaunchModule`).

## Boot

### `sysman boot list` / `default <id>` / `once <id>` / `settings`

systemd-boot entries: list (current marked `*`), set default, one-shot
next boot. `settings` deep-links to the DE's bootloader module.

## Exit behavior

- Ctrl-C cancels the pending transaction (SIGINT handler)
- Previews show field-level diffs; nothing is applied without confirm
