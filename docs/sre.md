# SysManager Recovery Environment (SRE)

The SRE is an **independent initramfs** that boots into a mouse-capable TUI
when the main system is too broken to reach `rescue.target` (broken desktop,
GPU driver blackscreen, bad boot config, failed update).

Design: it is a *natural product of the transaction model* — it reuses the
same journal (`journal.db`), the same btrfs snapshots, and the same package
manager, without sharing the main system's userspace.

## What it does (fixed scope)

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

See https://codeberg.org/flmp/mkinitrd for details.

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
