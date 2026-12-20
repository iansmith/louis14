#!/bin/bash
# wpt-sweep.sh — run one WPT reftest section and record which tests fail.
#
# usage: wpt-sweep.sh <tree> <section> <label> <outdir> [<only>]
#   <tree>     a checkout prepared with scripts/setup-worktree.sh
#   <section>  a directory under pkg/visualtest/testdata/wpt-css3, or css2 for the CSS2 suite
#   Writes <outdir>/<section>-<label>-{out,fails}.txt and prints the counts. A label other
#   than "base" is also compared with <outdir>/<section>-base-fails.txt. A sweep that could
#   not give a result (missing fonts, build failure, a crash, no test run) writes SETUP-FAILED
#   as its fail list and exits 4; scripts/wptsweep.py reads these files.
#   <only>     run just the tests this `go test -run` suffix selects inside the section, e.g.
#              '^alignment$/^grid-baseline-001\.html$' (wpt-gate.py reruns a test alone this way)
#   Run a whole section through wpt-sweep-gate.sh so sweeps do not pile up on the machine.
set -u
WT="$1"; SEC="$2"; LABEL="$3"; OUTDIR="$4"; ONLY="${5:-}"
mkdir -p "$OUTDIR" && OUTDIR="$(cd "$OUTDIR" && pwd)" || exit 2
OUT="$OUTDIR/$SEC-$LABEL-out.txt"; FAILS="$OUTDIR/$SEC-$LABEL-fails.txt"
# Until the run gives a result the fail list says there is none, so a sweep that is
# interrupted or cannot start does not leave an earlier run's list looking current.
echo "SETUP-FAILED" > "$FAILS"; : > "$OUT"
invalid() { echo "$SEC $LABEL: SWEEP FAILED: $1 — results invalid (see $OUT)" | tee -a "$OUT"; exit 4; }
cd "$WT" || invalid "no tree at $WT"
# Without the gitignored fonts about half the text-bearing tests fail (the same check as
# scripts/setup-worktree.sh).
FONTS=$(find -L fonts -maxdepth 1 -type f 2>/dev/null | wc -l | tr -d ' ')
if [ "$FONTS" -lt 150 ]; then invalid "only $FONTS fonts in $WT/fonts; run scripts/setup-worktree.sh"; fi
# A fail-list line is the test's path inside the section; a CSS2 line is the full subtest name.
if [ "$SEC" = css2 ]; then
  DIR=pkg/visualtest/testdata/wpt-css2
  RUN='TestWPTReftests$'; STRIP='s/.*--- FAIL: //; s/ (.*//'; TIMEOUT=3600s
else
  DIR="pkg/visualtest/testdata/wpt-css3/$SEC"
  RUN="TestWPTCSS3Reftests/^$SEC\$"; STRIP="s/.*$SEC\///; s/ (.*//"; TIMEOUT=1800s
fi
RUN="$RUN${ONLY:+/$ONLY}"
# Homebrew's Go on the Mac, the go.dev tarball's on Linux. WPT_SWEEP_GO overrides it
# (this script's own tests use it to substitute a fake go).
GO="${WPT_SWEEP_GO:-}"
[ -n "$GO" ] || for g in /opt/homebrew/bin/go /usr/local/go/bin/go; do [ -x "$g" ] && GO="$g" && break; done
[ -n "$GO" ] || invalid "no Go found (set WPT_SWEEP_GO)"
GOTOOLCHAIN=go1.26.2 "$GO" test ./pkg/visualtest -run "$RUN" -v -count=1 -timeout "$TIMEOUT" > "$OUT" 2>&1
echo "EXIT=$? HEAD=$(git rev-parse --short HEAD)"
if grep -q "\[setup failed\]\|\[build failed\]" "$OUT"; then invalid "setup or build failed"; fi
# go test prints the suite's own result line only when the test binary ran to the end; a
# timeout or a crash prints none, and must not read as a sweep with no failures.
if ! grep -q "^--- \(PASS\|FAIL\): TestWPT" "$OUT"; then invalid "the test run did not finish"; fi
grep -- "    --- FAIL" "$OUT" | sed "$STRIP" | sort > "$FAILS.new"
PASSN=$(grep -c -- "    --- PASS" "$OUT"); FAILN=$(wc -l < "$FAILS.new" | tr -d ' ')
# A section may hold no reftest at all; a selector that matches nothing, a section that is
# not in the corpus, or a suite that failed before its first test, is not a result.
if [ $((PASSN + FAILN)) -eq 0 ] && { [ -n "$ONLY" ] || [ ! -d "$DIR" ] || grep -q "^--- FAIL: TestWPT" "$OUT"; }; then
  rm "$FAILS.new"; invalid "no test ran"
fi
mv "$FAILS.new" "$FAILS"
echo "$SEC $LABEL: pass=$PASSN fail=$FAILN"
BASE="$OUTDIR/$SEC-base-fails.txt"
if [ "$LABEL" != base ]; then
  if [ ! -f "$BASE" ]; then echo "NO BASELINE at $BASE — run with label base on origin/master first"; exit 3; fi
  # The baseline is sorted again here because derived baselines are edited by hand.
  echo "NEW FAILURES (PASS->FAIL):"; comm -13 <(sort "$BASE") "$FAILS"
  echo "FLIPS (FAIL->PASS):"; comm -23 <(sort "$BASE") "$FAILS"
fi
