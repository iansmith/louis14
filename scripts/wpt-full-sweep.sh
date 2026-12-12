#!/bin/bash
# wpt-full-sweep.sh — the full WPT corpus: every wpt-css3 section and the CSS2 suite.
#
# usage: wpt-full-sweep.sh <tree> <label> <outdir>
#   Runs two chains at once, each through wpt-sweep-gate.sh: the wide sections
#   (wpt-wide-sweep.sh) and every other section. Waits for both, then prints the counts.
D="$(cd "$(dirname "$0")" && pwd)"
T="$1"; L="$2"; O="$3"; mkdir -p "$O"
G="$D/wpt-sweep-gate.sh"
WIDE="$(bash "$D/wpt-wide-sweep.sh" --list)"
"$G" bash "$D/wpt-wide-sweep.sh" "$T" "$L" "$O" > "$O/chainA.log" 2>&1 &
A=$!
for s in $(ls "$T/pkg/visualtest/testdata/wpt-css3/" | grep -v -x -e fonts -e images -e media -e reference -e support -e resources -e common -e CSS2 -e dom); do
  case " $WIDE " in *" $s "*) continue;; esac
  "$G" bash "$D/wpt-sweep.sh" "$T" "$s" "$L" "$O" 2>&1 | grep -e 'pass=' -e 'FAILED'
done > "$O/chainB.log"
wait $A
cat "$O/chainA.log" "$O/chainB.log" | grep -e 'pass=' -e 'FAILED'
