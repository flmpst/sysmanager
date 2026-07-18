#!/bin/sh
# dracut cmdline hook: if rd.sre=1 (or the image is the dedicated SRE
# image), exec the SRE TUI instead of continuing the normal boot.

if getargbool 0 rd.sre || [ -e /bin/sre-only ]; then
    modprobe btrfs 2>/dev/null
    gpm -m /dev/input/mice -t imps2 2>/dev/null &
    export TERM=linux
    export SHELL=/bin/sh
    exec /bin/sre
fi
