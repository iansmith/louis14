# LOU-1491 — calc() gap at an available size of 0 (lane 4, PR B)

- Not branched yet (waits for LOU-1316's gate/review). Branch: fix/LOU-1491-calc-gap-zero-base from origin/master.
- Cause: css/style.go ResolveGap passes percentResolvesToZero = base < 0, so at base 0 a % term does not
  evaluate (calc fails → 0; max()/min() fall back to viewport width, parseMathArgCtx).
- Blink: GridTrackSizingAlgorithm::CalculateGutterSize (grid_track_sizing_algorithm.cc:156-176) and
  ResolveColumnGapLength (length_utils.cc ~:1348) @ a9f50e52: MinimumValueForLength(gap,
  available.ClampIndefiniteToZero()) — the percent base is ALWAYS known, so pass true.
- Chrome 159 measurements: probe/cases.html, probe/chrome.txt.

## State (branch cut, fixed, pushed)
- RED 83c34ceb0, fix e61fb4cdc (pushed), merge-base c940c85e. Gate css-grid/css-flexbox/css-align running
  (scratch/gate-e61fb4cd-* in the worktree). Next: PR with pr-body.md (fill GATE_LINE), link, /code-review high.
- Follow-ups (report, don't file): isValidGapValue drops bare min()/max()/clamp() with %; top/left calc() % against 0.

## Final state
- PR https://github.com/iansmith/louis14/pull/816, head e61fb4cdc, merge-base c940c85e, gate exit 0.
- /code-review high round 1: nothing new from this PR; 2 pre-existing (in PR body, both measured). No CodeRabbit review.
