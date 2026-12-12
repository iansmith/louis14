#!/bin/bash
# wpt-wide-sweep.sh — sweep the sections that engine-wide changes reach, plus the CSS2 suite.
#
# usage: wpt-wide-sweep.sh <tree> <label> <outdir>   one fail list per section (see wpt-sweep.sh)
#        wpt-wide-sweep.sh --list                    print the section names
D="$(cd "$(dirname "$0")" && pwd)"
WIDE="css-multicol css-position css-overflow css-transforms css-align css-box css-backgrounds css-sizing css-writing-modes css-break css2"
if [ "${1:-}" = --list ]; then echo "$WIDE"; exit 0; fi
T="$1"; L="$2"; O="$3"; mkdir -p "$O"
for s in $WIDE; do
  bash "$D/wpt-sweep.sh" "$T" "$s" "$L" "$O" | grep -e 'pass=' -e 'FAILED'
done
