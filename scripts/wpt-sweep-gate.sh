#!/bin/bash
# wpt-sweep-gate.sh — machine-wide gate for WPT reftest sweeps.
#
# usage: wpt-sweep-gate.sh <command...>
#   Runs <command> only when (a) one of MAX_SLOTS machine-wide slots is free
#   and (b) the 1- and 5-minute load averages are below MAX_LOAD. Waits
#   (blocking, no output spam) otherwise. Slots are flock(1)-held files, so a
#   crashed sweep releases its slot automatically — no pgrep, no stale locks.
#
#   MAX_SLOTS (default 2) and MAX_LOAD (default 25) can be overridden by env.
#   Example:
#     scripts/wpt-sweep-gate.sh bash scripts/wpt-sweep.sh <tree> css-display lane <outdir>
#
# Never kill other sweeps; never pkill visualtest.test.
set -u
MAX_SLOTS="${MAX_SLOTS:-2}"
MAX_LOAD="${MAX_LOAD:-25}"
# A fixed path, not $TMPDIR: shells with different TMPDIRs must share the slots.
LOCKDIR=/tmp/louis14-sweep-slots
mkdir -p "$LOCKDIR"

# Linux has /proc/loadavg; macOS has sysctl vm.loadavg ("{ 1.2 1.1 1.0 }").
# Both are the whole machine's load (in a container, the host's).
if [ -r /proc/loadavg ]; then
  loadavg() { cat /proc/loadavg; }
else
  loadavg() { /usr/sbin/sysctl -n vm.loadavg | tr -d '{}'; }
fi

# Fails closed: an unreadable load average counts as too high.
load_ok() {
  read -r l1 l5 _ < <(loadavg)
  case "$l1$l5" in ''|*[!0-9.]*) echo "sweep-gate: cannot read load average" >&2; return 1 ;; esac
  awk -v a="$l1" -v b="$l5" -v m="$MAX_LOAD" 'BEGIN { exit !(a < m && b < m) }'
}

FLOCK="$(command -v flock || true)"
[ -n "$FLOCK" ] || FLOCK=/opt/homebrew/bin/flock
if [ ! -x "$FLOCK" ]; then
  echo "sweep-gate: flock not found (brew install flock)" >&2
  exit 2
fi
flock() { "$FLOCK" "$@"; }

# macOS /bin/bash is 3.2 (no {fd} redirection), so slots use fixed fd 9.
while true; do
  for i in $(seq 1 "$MAX_SLOTS"); do
    exec 9>"$LOCKDIR/slot-$i"
    if flock -n 9; then
      until load_ok; do sleep 60; done
      echo "sweep-gate: slot $i, load $(loadavg)" >&2
      "$@"
      rc=$?
      flock -u 9
      exit $rc
    fi
    exec 9>&-
  done
  sleep 30
done
