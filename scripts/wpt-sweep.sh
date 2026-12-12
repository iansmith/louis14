#!/bin/bash
# wpt-sweep.sh — run one WPT reftest section and record which tests fail.
#
# usage: wpt-sweep.sh <tree> <section> <label> <outdir> [<only>]
#   <tree>     a checkout prepared with .claude/setup-worktree.sh
#   <section>  a directory under pkg/visualtest/testdata/wpt-css3, or css2 for the CSS2 suite
#   <outdir>   absolute path (the script changes into <tree>)
#   Writes <outdir>/<section>-<label>-{out,fails}.txt and prints the counts. A label other
#   than "base" is also compared with <outdir>/<section>-base-fails.txt.
#   <only>     run just the tests this `go test -run` suffix selects inside the section, e.g.
#              '^alignment$/^grid-baseline-001\.html$' (wpt-gate.py reruns a test alone this way)
#   Run a whole section through wpt-sweep-gate.sh so sweeps do not pile up on the machine.
set -u
WT="$1"; SEC="$2"; LABEL="$3"; OUTDIR="$4"; ONLY="${5:-}"
mkdir -p "$OUTDIR"
cd "$WT" || exit 2
OUT="$OUTDIR/$SEC-$LABEL-out.txt"; FAILS="$OUTDIR/$SEC-$LABEL-fails.txt"
# A fail-list line is the test's path inside the section; a CSS2 line is the full subtest name.
if [ "$SEC" = css2 ]; then
  RUN='TestWPTReftests$'; STRIP='s/.*--- FAIL: //; s/ (.*//'; TIMEOUT=3600s
else
  RUN="TestWPTCSS3Reftests/^$SEC\$"; STRIP="s/.*$SEC\///; s/ (.*//"; TIMEOUT=1800s
fi
RUN="$RUN${ONLY:+/$ONLY}"
GOTOOLCHAIN=go1.26.2 /opt/homebrew/bin/go test ./pkg/visualtest -run "$RUN" -v -count=1 -timeout "$TIMEOUT" > "$OUT" 2>&1
echo "EXIT=$? HEAD=$(git rev-parse --short HEAD)"
if grep -q "\[setup failed\]\|\[build failed\]" "$OUT"; then
  echo "$SEC $LABEL: SETUP/BUILD FAILED — results invalid (see $OUT)"
  echo "SETUP-FAILED" > "$FAILS"
  exit 4
fi
grep -- "    --- FAIL" "$OUT" | sed "$STRIP" | sort > "$FAILS"
PASSN=$(grep -c -- "    --- PASS" "$OUT"); FAILN=$(wc -l < "$FAILS" | tr -d ' ')
echo "$SEC $LABEL: pass=$PASSN fail=$FAILN"
BASE="$OUTDIR/$SEC-base-fails.txt"
if [ "$LABEL" != base ]; then
  if [ ! -f "$BASE" ]; then echo "NO BASELINE at $BASE — run with label base on origin/master first"; exit 3; fi
  # The baseline is sorted again here because derived baselines are edited by hand.
  echo "NEW FAILURES (PASS->FAIL):"; comm -13 <(sort "$BASE") "$FAILS"
  echo "FLIPS (FAIL->PASS):"; comm -23 <(sort "$BASE") "$FAILS"
fi
