#!/bin/bash
# dracut module: SysManager Recovery Environment.

check() {
    return 0
}

depends() {
    echo base
    return 0
}

installkernel() {
    instmods btrfs
}

install() {
    inst /usr/lib/sysmanager/sysman-sre /bin/sre
    inst_multiple busybox blkid btrfs journalctl gpm
    for app in sh mount umount cat tail chroot sync reboot; do
        ln_r busybox "/usr/bin/$app"
    done
    inst_hook cmdline 99 "$moddir/sre-init.sh"
}
