# Distribution Defaults

> These defaults drive 80% of the user experience. They are decisions, not
> suggestions — deviate only with a documented reason. Status: ✅ implemented /
> 🔲 pending.

## Filesystem

- **Btrfs for the system volume**, with a dedicated `/.snapshots` area. ✅
  - Required by `libsyscore/restore` (snapshots are btrfs subvolume snapshots).
- Snapshot metadata at `/.snapshots/snapshots.json` (mode 0640). ✅
- **Automatic pre-commit snapshots**: enabled (`SYSMGR_AUTO_SNAPSHOT` unset);
  disable only on space-constrained appliances. ✅
  - Retention: newest **3** automatic snapshots; **1** when the snapshots
    filesystem has < 1 GiB free. Manual snapshots are never auto-pruned. ✅

## Update policy

- Updates are **transactions**: `sysman update` previews, confirms, commits —
  and the automatic snapshot covers rollback. ✅
- Categorization: **security / kernel / normal** via PackageKit `GetUpdates`. ✅
  - `sysman update --security-only` for security-only application. ✅
- Channel: **stable** by default; `testing`/`nightly` opt-in via
  `sysman channel switch`. ✅ (repo switching not yet rollbackable 🔲)

## Package source philosophy

- **Native repo first.** Flatpak only when the repo lacks the app or the
  version is too old. AppImage tolerated, never promoted. 🔲 (packaging policy)
- CLI/dev tools (git, gcc, python, ffmpeg, cmake, qt, rust, go): native only. 🔲
- System components (kernel, systemd, NetworkManager, PipeWire, Mesa, glibc):
  native only, removal denied by polkit rule. ✅
- Containers (podman/docker) are an **optional advanced layer**, visible via
  `sysman container list`, never required. ✅

## Firewall & network

- NetworkManager is the single source of truth for network state; sysmanager
  wraps it (Tier 2), never replaces it. ✅
- Desktop keeps its own network applet; sysmanager GUI does not duplicate
  WiFi/VPN UX. ✅ (CLI only)

## Permissions & security

- **polkit** for per-action authorization on every DBus method. ✅
  - Read-only queries: allowed for local sessions.
  - Mutations and `ReadConfig`: `auth_admin_keep`.
  - Package install: no password for active local sessions (`.rules`).
  - Removing essential packages (glibc, systemd, kernel, …): always denied.
- GUI never runs as root; GUI → DBus → sysmgrd. ✅
- No SELinux enforcing by default (desktop/newbie target); AppArmor-based
  application permission layer is the future path. 🔲

## Recovery

- Rescue boot entry via `sysmgr --install-rescue` (systemd-boot,
  `rescue.target`). 🔲 → implemented by `--install-rescue` flag.
- Full SRE (initramfs + busybox + sysman) is the remaining core pillar. 🔲
- Root filesystem snapshot rollback is **refused** in normal mode; it belongs
  to the recovery environment. ✅

## Scope control (what sysmanager manages)

- **In scope**: packages, services, system config (/etc), users, network
  (via NM), drivers, updates, snapshots/recovery.
- **Out of scope**: wallpaper, Dolphin/Kate/browser settings, desktop panel
  applets — left to the DE's own tools (systemsettings, GNOME Control).
  `LaunchModule` deep-links to those instead of reimplementing. ✅

## Observability

- Every change is a journaled transaction (SQLite) with optional `--reason`. ✅
- `sysman system digest` weekly summary; `sysman system report` diagnostic
  bundle for bug reports. ✅
- Log level default `info`; `SYSMGR_LOG`/`--log-level debug` for development.
