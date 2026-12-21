# SysManager Recovery Environment (SRE)

The SRE comes in **three tiers**, tried in this order of severity:

| Tier | When | What boots | Contents |
|------|------|-----------|----------|
| rescue.target | desktop/driver/config broken, base system OK | normal initramfs, `systemd.unit=rescue.target` | main system itself |
| **Recovery rootfs** | main userland broken (bad update, initramfs fine) | `@sre` btrfs subvolume | **sre-gui (Qt5, mouse)**, sysman-sre TUI, busybox, btrfs, journalctl, fonts |
| SRE initramfs | even the root device won't mount cleanly | dedicated `initramfs-sre.img` | static sysman-sre TUI + busybox + btrfs |

## Recovery rootfs (GUI)

The recovery rootfs is a small self-contained userland in a btrfs subvolume
named `@sre`. The GUI uses **Qt5 linuxfb with software rendering** — it works
on basic display drivers (efifb/simpledrm, no GPU), with evdev
mouse/keyboard input. The static TUI is the automatic fallback when no
framebuffer exists.

Build and install:

```bash
# 1. build the GUI (Qt5) and the static TUI
cmake -B build && cmake --build build --target sre-gui
CGO_ENABLED=0 go build -ldflags='-s -w' -o sysman-sre ./cmd/sysman-sre
sudo install -Dm755 build/sre-gui/sre-gui /usr/lib/sysmanager/sre-gui
sudo install -Dm755 sysman-sre /usr/lib/sysmanager/sysman-sre

# 2. build the @sre subvolume (mounts the btrfs toplevel temporarily)
sudo tools/mksre-rootfs
# → ~100 MiB at @sre (Qt5 + ICU dominate; busybox/btrfs/journalctl/DejaVu)

# 3. boot entries (all three tiers)
sudo sysmgr --install-rescue
```

GUI capabilities mirror the TUI's fixed scope: partition select & mount,
snapshot rollback (btrfs, with .old safety), read-only transaction viewer
(SQLite journal via QSQLITE), boot repair, essential-package repair,
previous-boot logs, reboot. A console shell is one TUI fallback away.

Size note: the rootfs lives on disk, not in RAM, so ~100 MiB is acceptable;
the initramfs TUI stays the minimal last resort.

## SRE initramfs (TUI, minimal)

## What it does (fixed scope, all tiers)

1. **Roll back to a snapshot** — btrfs snapshot restore of the system root
   (this is the only place where rolling back `/` is allowed).
2. **View transactions** — read-only view of the journal: what changed,
   when, why (reason), and status.
3. **Repair boot** — `bootctl install` + `mkinitcpio -P` (or `dracut
   --regenerate-all`) via chroot into the real system.
4. **Repair packages** — reinstall the essential set (glibc, systemd, dbus)
   via the system's own package manager, best effort.
5. **View logs** — previous boot errors (`journalctl --root` when present,
   else text logs).
6. **Shell** — busybox root shell. Reboot when done.

Mouse works on the Linux console when `gpm` is included in the image;
keyboard (arrows/Enter/letter shortcuts) always works.

## Build the static binary

```bash
CGO_ENABLED=0 go build -ldflags='-s -w' -o sysman-sre ./cmd/sysman-sre
# statically linked, ~8 MiB, no runtime deps
```

The binary must stay free of daemon/dbus/auth/fmpm imports (pure Go only):
journal access is read-only via `libsyscore/transaction`, snapshots via
`libsyscore/restore.NewRecoveryManager` (allows root rollback and remaps
recorded paths onto the mountpoint).

## Build the initramfs image

### mkinitrd (FLMP, recommended)

FLMP's own initramfs generator has a dedicated `sre` profile:

```bash
# 1. install the static binary
install -Dm755 sysman-sre /usr/lib/sysmanager/sysman-sre

# 2. build the SRE image (uses init-sre + the 50-sre build hook)
mkinitrd -p sre -y
# → /boot/initramfs-<kver>-sre.img with the TUI, busybox, btrfs,
#   and optional journalctl/gpm (mouse)
```

See https://github.com/flmpst/mkinitrd for details.

### mkinitcpio / dracut (reference for other distros)

```bash
install -Dm755 sysman-sre /usr/lib/sysmanager/sysman-sre
install -Dm644 dist/sre/mkinitcpio/install/sre /usr/lib/initcpio/install/sre
install -Dm644 dist/sre/mkinitcpio/hooks/sre   /usr/lib/initcpio/hooks/sre

# dedicated preset /etc/mkinitcpio.d/linux-sre.preset:
#   ALL_kver="/boot/vmlinuz-linux"
#   PRESETS=('default')
#   default_image="/boot/initramfs-sre.img"
#   HOOKS=(base udev sre)
mkinitcpio -p linux-sre
```

### dracut

```bash
install -Dm755 sysman-sre /usr/lib/sysmanager/sysman-sre
cp -r dist/sre/dracut/99sre /usr/lib/dracut/modules.d/
dracut --add sre --no-hostonly /boot/initramfs-sre.img
# or boot any dracut image with rd.sre=1 on the kernel command line
```

## Boot entry

```bash
sysmgr --install-rescue
```

writes up to two systemd-boot entries by cloning the newest existing one:

- `SysManager Rescue (rescue.target)` — boots the *normal* initramfs into
  rescue.target (fast path when the base system still works)
- `SysManager Recovery Environment (SRE)` — boots `initramfs-sre.img`
  (independent image; written only when that file exists on the ESP)

## Layout assumptions

- btrfs system volume; snapshots live at `/.snapshots` with
  `snapshots.json` metadata (flat layout, as created by the daemon).
- The SRE mounts the selected partition at `/mnt` and looks for
  `<mnt>/.snapshots/snapshots.json` (then one level deeper, e.g.
  `<mnt>/@/.snapshots`, as a fallback).
- Nested subvolume layouts (e.g. Ubuntu-style `@`+`@home`) are detected
  for snapshots, but rollback assumes the flat layout the daemon writes.
