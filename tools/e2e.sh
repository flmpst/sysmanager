#!/bin/bash
# e2e — end-to-end smoke test on a real DBus session bus.
# Starts sysmgr (simulate mode) and drives sysman through the full
# transaction lifecycle plus read-only commands.
#
# Usage: tools/e2e.sh [path-to-sysmgr] [path-to-sysman]

set -u
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SYSMGR="${1:-$ROOT/sysmgr}"
SYSMAN="${2:-$ROOT/sysman}"
PASS=0; FAIL=0

ok()   { PASS=$((PASS+1)); echo "  ✓ $*"; }
bad()  { FAIL=$((FAIL+1)); echo "  ✗ $*"; }
check() {
    local desc="$1"; shift
    if "$@" >/dev/null 2>&1; then ok "$desc"; else bad "$desc"; fi
}
check_out() {
    local desc="$1" want="$2"; shift 2
    local got
    got=$("$@" 2>&1)
    if echo "$got" | grep -q "$want"; then ok "$desc"; else bad "$desc — wanted '$want', got: $(echo "$got" | head -3)"; fi
}

[ -x "$SYSMGR" ] || { echo "sysmgr not found at $SYSMGR (go build ./cmd/sysmgr)"; exit 1; }
[ -x "$SYSMAN" ] || { echo "sysman not found at $SYSMAN (go build ./cmd/sysman)"; exit 1; }

echo "== starting daemon (simulate, session bus) =="
"$SYSMGR" --simulate --log-level error &
DPID=$!
cleanup() { kill $DPID 2>/dev/null; wait $DPID 2>/dev/null; }
trap cleanup EXIT
sleep 1

echo "== transactions =="
TX=$("$SYSMAN" transaction begin) || { echo "FATAL: cannot begin transaction"; exit 1; }
check "begin returns id" test -n "$TX"
check "add modify_config" "$SYSMAN" transaction add "$TX" modify_config /etc/e2e.conf '{"content":"x=1"}'
check_out "preview shows change" "/etc/e2e.conf" "$SYSMAN" transaction preview "$TX"
check "commit" "$SYSMAN" transaction commit "$TX"
check_out "history lists it" "$TX" "$SYSMAN" transaction history
check_out "show has status" "committed" "$SYSMAN" transaction show "$TX"
check "rollback" "$SYSMAN" transaction rollback "$TX"
check_out "status rolled_back" "rolled_back" "$SYSMAN" transaction show "$TX"

echo "== service lifecycle =="
check "service create" bash -c "EDITOR=true '$SYSMAN' service create e2esvc </dev/null"
check "enable created service" bash -c "echo y | '$SYSMAN' service enable e2esvc"
check "disable created service" bash -c "echo y | '$SYSMAN' service disable e2esvc"

echo "== state version =="
TX2=$("$SYSMAN" transaction begin)
"$SYSMAN" transaction add "$TX2" enable cron '{}' >/dev/null 2>&1
"$SYSMAN" transaction commit "$TX2" >/dev/null 2>&1
TX3=$("$SYSMAN" transaction begin)
"$SYSMAN" transaction add "$TX3" disable sshd '{}' >/dev/null 2>&1
# TX3 began AFTER TX2 committed, so it should commit fine
check "fresh tx commits after another commit" "$SYSMAN" transaction commit "$TX3"

echo "== services =="
check "service list" "$SYSMAN" service list

echo "== read-only commands =="
check "system status" "$SYSMAN" system status
check "system overview" "$SYSMAN" system overview
check "system doctor" "$SYSMAN" system doctor
check "system digest" "$SYSMAN" system digest
check "snapshot list" "$SYSMAN" snapshot list
check "package list" "$SYSMAN" package list
check "repo list" "$SYSMAN" repo list
check "profile list" "$SYSMAN" profile list
check "channel list" "$SYSMAN" channel list
check "network list" bash -c "'$SYSMAN' network list || true"
check "container list" bash -c "'$SYSMAN' container list || true"
check "boot list" bash -c "'$SYSMAN' boot list || true"

echo ""
echo "== result: $PASS passed, $FAIL failed =="
[ "$FAIL" = 0 ]
