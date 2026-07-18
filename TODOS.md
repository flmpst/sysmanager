# System Platform Layer - TODO List

## System Configuration Center (similar to YaST)

- [x] Design unified DBus API/session for system configuration without direct /etc edits (org.flmp.SysManager)
- [x] Implement config daemon with transaction support (sysmgr daemon: org.flmp.SysManager, transaction-backed /etc config via config backend + semantic verbs; the "myconfigd" role is folded into sysmgr)

## Transaction System

- [x] Implement transaction manager (libtransaction) for config/package/service changes with rollback

## Service Management Layer

- [x] Develop service management framework (libservice) with ServiceList/Enable/Disable API (libsyscore/service interface + internal/backend/service implementation, incl. start/stop/mask/unmask)

## Hardware Detection Layer

- [x] Build hardware detection module (libhardware) for GPU/CPU/WiFi/audio detection (libsyscore/hardware; camera detection open)

## Update System

- [x] Create Update Manager with security/normal/kernel update categorization and snapshot support (PackageKit GetUpdates + sysman update; auto pre-commit snapshot)

## Snapshot/Restore

- [x] Implement snapshot/restore system using Btrfs with Rollback API (libsyscore/restore: create/list/info/rollback/delete, auto pre-commit snapshots with retention, metadata in snapshots.json; root-fs rollback gated on SRE)

## Container Integration

- [x] Develop container platform (libcontainer): sysman container list via podman/docker (Tier 2 read-only; distrobox/enter integration open)

## Developer Environment Management

- [ ] Create Developer Center with GCC/Clang/Rust/Java/Python/Qt/Android SDK setup

## Log Diagnostics

- [x] Develop system diagnostics tool (libdiagnose): Module.Diagnose + daemon Diagnose + diagnostic bundle (journal/dmesg/systemd/GPU/network via SystemStatus)

## Software Center

- [ ] Redesign Software Center with source verification, permissions, dependencies, rollback support

## Unified Integration

- [ ] Implement unified GUI/backend integration for all system operations (configs, services, updates)

## Package & App Distribution Strategy

- [ ] Define distribution philosophy: native packages as PRIMARY (system, dev tools, desktop apps); Flatpak only as fallback when repo lacks app or version too old (NOT Flatpak-by-default)
- [ ] Keep CLI/dev tools (git, gcc, python, ffmpeg, cmake, qt, rust, go) as native packages
- [ ] Keep system components (kernel, systemd, NetworkManager, PipeWire, Mesa, glibc) native only
- [ ] Keep integration-heavy apps (IDE, Docker Desktop, Wireshark, VirtualBox) native, avoid Flatpak friction
- [ ] Treat containers (Distrobox/Podman/Docker) as optional advanced compatibility layer, not promoted by default
- [ ] Distinguish Flatpak (app sandbox) from containers (full distro); do NOT ship Distrobox by default

## Software Center UX

- [ ] Prefer native repo for desktop apps; offer Flatpak only when not in repo or needs newer version
- [ ] Source picker: ● 官方仓库（推荐） / ○ Flatpak / ○ AppImage, shown only to advanced users
- [ ] Show app metadata: source, permissions, dependencies, size, rollback support

## Software Collections / Profiles

- [x] Implement "profile"/software-collection concept (e.g., Developer Mode bundles gcc/clang/cmake/qt/python) — enable profile instead of installing many packages (sysman profile list/show/enable, builtin developer+gaming, /usr/share/sysmanager/profiles/*.yaml)
- [x] Allow optional components within profiles (e.g., docker optional) (--with opt1,opt2)

## Multi-version Coexistence (no containers)

- [ ] Support multi-version/slot installs without containers (gcc-13/14, python@3.12/3.13 under /opt/toolchains)
- [ ] Package manager understands version-qualified names (python@3.12); model after Gentoo slot / Nix

## Solver Policy Layer (libfmpm)

- [ ] Add fmpm_solver_set_policy(): prefer stable, forbid removing essential, prefer official repo, allow downgrade, auto-select arch
- [ ] Hide low-level complexity (libssl.so.3, glibc version, libicu) from users; complex decisions live in policy layer

## Path Transparency / Sandbox Experience

- [ ] Solve "where did my file go?" problem: never expose ~/.var/app paths to users; show Photos/Downloads/Documents
- [ ] App page: "App data: open / clean / export", "Save location: Pictures/Downloads/Documents" with one-click open real directory
- [ ] Advanced: collapsible "show real path" revealing actual ~/.var/app path
- [ ] Philosophy: minimize terminal & Linux-internal exposure; system manages complexity for the user

## SysManager Core Architecture & Security Pitfalls

- [x] GUI must NOT run as root: GUI → DBus → sysmanagerd (root) which checks permissions itself (org.flmp.SysManager: InstallPackage/SetHostname/EnableService/CreateUser) — daemon skeleton built
- [x] Define a "system state model" FIRST — everything else (KCM/CLI/installer) follows from it (libsyscore/state)
- [x] All operations are transactions: group related changes + Preview + Commit (libsyscore/transaction)
- [x] Guarantee idempotency: APIs use enable()/set(), never append_config(); repeated clicks are no-ops
- [x] Handle config conflicts: detect external edits (vim), diff/merge/backup, prompt overwrite/merge/cancel (expected_checksum + CLI overwrite/cancel prompt, --force; merge UI still open)
- [ ] Build a plugin system: loadable modules (package.so/network.so or module.yaml: name/icon/backend/qml); do NOT hardcode pages
- [x] Logging & audit: every transaction records id/time/operation/result/reason + viewable log (SQLite journal in libsyscore/transaction)
- [x] Define rollback boundaries: distinguish System Snapshot vs Configuration Transaction; know what's hard to roll back (user files, db, firmware, external devices) — ActionHandler.Rollbackable + Manager refuses non-rollbackable; documented in API.md
- [x] Keep core (daemon + API) independent of KDE: KCM → API → daemon; allow GTK/GNOME frontends later
- [x] Provide Rescue Mode boot entry: sysmgr --install-rescue clones the newest systemd-boot entry with systemd.unit=rescue.target (in-entry actions menu belongs to full SRE)
- [ ] Scope control: manage only things affecting system state (packages, services, users, network, drivers, updates, recovery); NOT wallpaper/Dolphin/Kate/browser settings (leave to KDE)

## SysManager Three Core Principles

- [x] Principle 1 — Any modification has a record (SQLite journal: transactions + events)
- [x] Principle 2 — Any dangerous modification is previewable (Preview → diff → confirm, CLI + KCM)
- [x] Principle 3 — Any failed modification has a recovery path (per-action Revert, btrfs snapshots, auto pre-commit snapshots with retention)

## System Recovery Environment (SRE)

- [x] Build an independent SRE as sysmanager's safety net: dedicated initramfs image with statically-linked mouse-capable TUI (cmd/sysman-sre, tview + gpm), mkinitcpio + dracut hooks in dist/sre/
- [x] boot entry: systemd-boot → Normal / Rescue (rescue.target) / SRE (independent initramfs); sysmgr --install-rescue writes both
- [x] Keep SRE minimal: static Go binary (~8MiB) + busybox + btrfs (+ optional journalctl/gpm); no desktop, no dbus, no cgo; plus a separate recovery rootfs tier (@sre subvolume) carrying the Qt5 linuxfb GUI (sre-gui) for systems with a working framebuffer — software rendering, no GPU needed
- [x] SRE reuses the same core components: reads journal.db read-only, restore.NewRecoveryManager on the same snapshots (root rollback allowed only here, path remap onto /mnt)
- [x] Pair with Btrfs: auto snapshot before update (e.g., @ #100 → #101); failed transaction offers rollback to previous snapshot (openSUSE Snapper style) — auto pre-commit snapshots in daemon.Commit, keep 3 (1 on <1GiB), manual snapshots never pruned; root-fs rollback refused until SRE exists
- [x] Fix scope creep: SRE only does fixed capabilities — (1) rollback to snapshot + read-only transaction viewer, (2) repair packages (chroot essential-set reinstall), (3) repair boot (bootctl + mkinitcpio/dracut), (4) view logs (journalctl --root / text logs), (5) busybox shell
- [x] Same UI language as normal System Manager: tview menu with mouse support and confirmations, not a bare shell
- [ ] Priority order: (1) fmpm transaction model → (2) snapshot/rollback → (3) sysmanager daemon → (4) normal GUI → (5) SRE; SRE is a natural product of the transaction model, not an add-on

## System State Framework & Productization

- [x] Define "System State" model FIRST: Packages / Configuration(/etc) / Services / Boot(kernel,initramfs) / Hardware(driver). State A → Transaction → State B gives unified rollback concept (libsyscore/state)
- [x] Build System State Framework as the foundation everything (rollback, YaST modules, Recovery, GUI, CLI, auto-repair) sits on — don't let each feature implement its own transaction (libsyscore/transaction)
- [x] Permission model via polkit + DBus actions (org.flmp.SysManager.<Method>); capability-based, not just root/non-root — polkit CheckAuthorization with sender→UID resolution, 28 action entries (read-only=allow local, mutating=auth_admin_keep); per-action granularity (install=allowed, firewall=auth, remove system component=denied) needs custom .rules, future
- [x] Network: build an abstraction layer over NetworkManager (WiFi/VPN/VLAN/enterprise/mobile); do NOT reinvent NM — Tier 2 wrapper (network status/wifi power/scan via CLI; VPN/VLAN/enterprise open); GUI left to the desktop's own applet
- [ ] Driver management: detect & auto-configure GPU (Intel/AMD/NVIDIA), WiFi (Broadcom/Realtek), printers (CUPS); aim for plug-and-play
- [ ] User data migration: Migration Assistant for major upgrades (keep desktop settings, software list, SSH keys, browser config)
- [ ] Crash feedback: opt-in report (version/hardware/log/stack) with privacy safeguards
- [ ] Doc integration: show "why?" explanations in UI (source/license/permissions/size context)
- [x] App lifecycle: uninstall distinguishes keep config / delete config (sysman remove vs remove --purge; full clean incl. home data open)
- [ ] Backup: separate System Restore (rollback) from User Backup (Home, browser, game saves)
- [ ] Software trust chain: display signature verified + build date in UI; never expose raw GPG keys to users
- [x] Developer Mode toggle: sysman profile enable developer (bundles gcc/clang/cmake/gdb/git/go/rust; docker/podman/strace/valgrind optional via --with)
- [x] System self-check: System Health dashboard (disk/SMART/memory/pkgdb/boot/recent errors) — Module.Diagnose() for service/config/packagekit/fmpm + daemon-level checks, Diagnose DBus method, sysman system doctor (SMART/pkgdb-verify still open)
- [x] Test channels: stable/testing/nightly channel defs + sysman channel list/switch (switch removes other-channel repos, adds target, syncs; not yet a rollbackable transaction — repo backend is not transactional)
- [x] Define sane defaults up front: docs/defaults.md (btrfs+snapshots, native-first, stable channel, polkit model, auto-snapshot on, NM wrapping, scope control)

## AI Explanation Layer (not decision layer)

- [ ] AI is explanation only: never do dependency solving, permission judgment, install decisions, or system modifications — those stay in deterministic code
- [ ] AI use case 1 — Error explanation: explain failures (e.g., NVIDIA driver vs kernel mismatch) and suggest fixes; suggestions come from rule system, AI only translates
- [ ] AI use case 2 — Transaction interpreter: turn Transaction struct (install/remove/change) into plain-language summaries for newbies
- [ ] AI use case 3 — Diagnostic assistant: consume collected state (PipeWire/ALSA/journal/modules) and explain; "Fix" button triggers a system transaction, NOT AI shell
- [ ] AI use case 4 — Tutorial mode: contextual explanations (e.g., what a firewall does) like smarter Windows help
- [ ] Architecture: UI → sysmanagerd → Deterministic Core (fmpm/config/service/snapshot) + separate AI Explanation Service
- [ ] AI has read-only access: Transaction / Logs / Hardware info / Config diff; NEVER write /etc, install packages, or run commands
- [ ] Optional AI toggle: None / Local (llama.cpp/OpenVINO/Intel NPU on Meteor Lake) / Cloud (opt-in, upload log summary + hardware only, never full logs by default)
- [ ] "Explain this change" feature (Windows "why restart?" style): show reason/impact/rollbackable for transactions
- [ ] Never make AI the sole docs source: official explanation + AI supplement, because models hallucinate / go stale

## Documentation System

- [ ] Layer user docs: 入门 / 日常使用 / 系统管理 / 高级; each aimed at a clear audience, separate explanation from procedure
- [ ] Feed AI from official docs (not from its own invention): pass transaction + relevant doc references for higher-quality answers
- [ ] Double layer: official explanation (concise) + AI explanation (contextual detail)
- [ ] Respect ArchWiki license: CC BY-SA — reference/link/rewrite, do not copy verbatim
- [ ] Ship docs as package companions (e.g., firefox-doc); System Center shows per-app docs (setup/permissions/troubleshooting)
- [ ] Packages carry explanation metadata (yaml: short description, user_visible, common_problems) so sysmanager knows why a component exists
- [ ] Start docs coverage with the high-frequency cases: install, software install, update failure, network, GPU, audio, rollback/recovery; fill advanced (kernel/SELinux/toolchain) later
- [ ] Write "why the system works this way + how to operate it" (distro docs), not a second generic Wiki

## Mandatory Access Control (MAC)

- [ ] Do NOT default to distro-wide SELinux enforcing (too complex for desktop/newbie goal); revisit only if enterprise targeting
- [ ] Build an Application Permission Layer over a Security Backend (AppArmor / Landlock / seccomp / Flatpak portal) — user sees only file/network/camera/mic
- [ ] Prefer AppArmor + your permission abstraction + optional Flatpak for the desktop; keep backend swappable
- [ ] Do NOT sandbox the entire desktop; default-protect network services, system services, third-party apps — not GCC/Steam/KDE internals
- [ ] Use package source trust (official=trusted, community=semi, user-downloaded=untrusted) to auto-assign permissions, Android-style
- [ ] Distro maintains security policy, not the user; replace raw "denied" with Android-like prompt: "Firefox tried SSH key — allow once / permanent / deny"
- [ ] Keep permission UI consistent across Flatpak and native apps (ties back to Unified Permission Model)

## API Stability & Compatibility

- [x] Treat DBus interface, SQLite schema, and C ABI as **Public API** — version them with the project
- [x] Prefer appending over modifying interfaces (add new methods/columns/fields rather than changing existing ones)
- [ ] Pre-1.0: refactoring allowed but must provide migration path
- [ ] Post-1.0: backward compatibility by default; breaking changes require major version bump + deprecation window
- [x] Document the DBus interface spec (`API.md`) as the source of truth — keep it in sync with code (rewritten 2026-07: all 28 methods, action types, semantic verbs, schemas)

## Design Principle (scope filter)

- [x] Adopt the guiding principle: **Every system change is understandable, reversible, and recoverable** (每一次系统变更，都应可理解、可回滚、可恢复)
- [ ] For any new feature, ask: does it make the system more understandable / more reversible / more recoverable? If no, it's not the current priority — use this to control scope creep

## Experience / Polishing Features (post-core)

- [ ] System Timeline: friendly Git-Log style (icons, not raw uid/dbus) view of transactions (install/enable/firewall/update/driver/recover) with drill-down + "restore to here"
- [ ] Git-like transaction chain: HEAD → Transaction #N → #N-1; "restore to here" = checkout snapshot, user needn't know Git
- [x] Per-transaction metadata: Reason field on Transaction (+ journal migration, SetReason DBus, sysman --reason flag, shown in history); Title/Author/CommitMessage/snapshot-ref open
- [ ] Causality chain: draw cross-transaction "why system became this way" timeline (e.g., NVIDIA driver → initramfs → grub → reboot → kernel upgrade → broken), more useful than journalctl for users
- [ ] Reason Tree: visualize SAT-solver result as dependency tree (OBS → ffmpeg→libx264, Qt6→..., PipeWire); click node → "why installed?" recursion — shows decisions, not just actions
- [x] System Digest: sysman system digest shows weekly summary (transactions/packages/snapshots/space/anomalies); GUI surface + on-boot trigger open
- [x] Weekly summary from real data: sysman system digest (transactions/packages/snapshots/uptime/space); unused-app suggestions open
- [x] Anomaly digest: SystemDigest anomalies (failed tx, rollbacks, snapshot space); NVIDIA/SMART-specific detectors open
- [ ] Optional email digest (NAS / parents' PC / enterprise admin) — opt-in only; "Welcome back" greeting summarizing what happened during absence
- [x] Configuration Diff viewer: DiffTransaction DBus method + KCM History details render unified diffs + sysman transaction diff
- [x] Health Check dashboard: KCM Dashboard Health card (Diagnose results with fix hints) + sysman system doctor; SMART/one-click-fix open
- [ ] Dependency Graph: visualize SAT-resolved dependency tree (Steam → SDL → libdrm) expandable in GUI
- [x] Boot Analyzer: sysman system boot-time (systemd-analyze summary/critical-chain/blame); GUI breakdown open
- [x] Package Explorer: sysman package show (PK GetDetails: license/group/url/size + GetFiles file list); maintainer/deps view open
- [ ] Offline Repair (Recovery): repair package DB / boot / initramfs without network
- [x] Diagnostic Bundle: generate report.zip (journal/dmesg/transaction/hardware/pkglist) for bug reports / issue upload (CreateDiagnosticBundle + sysman system report)
- [x] One-click migration: sysman migrate export/import (packages.json + configs; user settings/desktop prefs open)
- [ ] Feature Profiles: Gaming (Steam/Gamemode/MangoHud/GPU driver), Developer (Go/Rust/Qt/Docker) — one-click enabling, distinct from software groups
- [ ] Explain Mode: make every operation transparent (analyze deps → snapshot → install → update menu), with expandable "why" explanations

## Unified Permission Model (key differentiator)

- [ ] Build unified permission management UI (System Center > Applications > App > Permissions)
- [ ] Support Flatpak sandbox permissions (network, camera, mic, downloads, home, notifications)
- [ ] Runtime permission prompts (Android-style): allow once / always / deny on first camera/mic use
- [ ] Expose fine-grained permissions in Software Center before install (what the app will get)
- [ ] [Ambitious] Add permission declarations to native packages (permissions: network/camera/mic/home) and enforce via launcher using user namespaces / seccomp / Landlock
- [ ] Goal: one consistent permission UI for both Flatpak and native apps; treat Flatpak as current best tool, not the only distribution method

## Next Actions (priority order)

- [x] **SRE (System Recovery Environment)** — independent initramfs + static mouse-capable TUI (cmd/sysman-sre); root-fs rollback unlocked via NewRecoveryManager + SetRootPrefix; mkinitcpio/dracut hooks + docs/sre.md; boot entries via --install-rescue
- [ ] **WSL/Linux integration test** — run sysmgr daemon on real DBus session bus, walk through begin→add→preview→commit→rollback→history with sysman CLI, verify service backend calls systemctl on real units

### Completed (kept for reference)

- [x] **Implement Config Backend** — `/etc` file transactions with checksum diff, backup, conflict detection, atomic writes
- [x] **System bus mode** — `--system-bus` flag + auto system-bus when root; DBus policy + polkit policy installed via `--install`
- [x] **Daemon integration tests** — daemon_test.go covers full begin→commit→rollback→history flow over session bus
- [x] **fmpm Backend** — install/remove actions routed through transaction manager, CGo executor with error propagation and Close()
- [x] **Snapshot/Restore library** — libsyscore/restore with Btrfs create/list/rollback/delete + auto pre-commit snapshots in Commit path
- [x] **Polkit authorization** — all 28 DBus methods check org.flmp.SysManager.<Method> via sender→UID + CheckAuthorization
- [x] **Idempotency** — repeated actions are no-ops across service/fmpm/packagekit/semantic-config backends
- [x] **Config conflict interaction** — expected_checksum + CLI overwrite/cancel prompt
- [x] **Auto snapshots** — pre-commit btrfs snapshots, retention 3 (1 on tiny partitions), manual snapshots untouched
- [x] **Diagnostics** — Module.Diagnose for all modules + daemon Diagnose DBus method + sysman system doctor
- [x] **Polkit granularity** — 50-sysmanager.rules: install免密 for active local sessions, removal of essential packages denied outright, ReadConfig path grading; action_type/target passed as CheckAuthorization details
- [x] **Config merge on conflict** — conflict flow offers overwrite / edit ($EDITOR on external content) / cancel; --force still short-circuits
- [x] **Network module (Tier 2)** — NM wrapper: NetworkStatus/NetworkWifiPower/NetworkScan + sysman network list/wifi/scan (CLI only, GUI stays with desktop applet)
- [x] **Transaction metadata** — Reason field + journal migration + SetReason + --reason flag
- [x] **Diagnostic bundle** — CreateDiagnosticBundle zip + sysman system report
- [x] **Software profiles** — sysman profile list/show/enable with builtin developer/gaming + YAML dir
- [x] **Update Manager** — GetUpdates (security/kernel/normal) + sysman update [--security-only], auto-snapshot covers it
- [x] **Extension provider abstraction** — ExtensionProvider interface; BuiltinProvider auto-registered; GetAll aggregates all providers (phase 1.1 done, RPC provider is phase 2.0)
- [x] **System digest** — SystemDigest + sysman system digest with anomalies
- [x] **Migrate export/import** — sysman migrate export [--with-configs] / import, single transaction
- [x] **Test channels** — sysman channel list/switch with YAML defs; repo switch not yet rollbackable (noted)
- [x] **remove --purge** — config delete operation (backup+rollback) + purge of /etc/<name>.conf, /etc/default/<name>
- [x] **Transaction diff viewer** — sysman transaction diff <id>
- [x] **Boot analyzer** — BootTime + sysman system boot-time