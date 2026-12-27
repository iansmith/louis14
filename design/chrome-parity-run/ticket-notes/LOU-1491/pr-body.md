## What was wrong

With an available size of exactly 0, a percentage inside a math function in `gap` had no base:

| gap, container size 0 | Chrome 159 | louis14 before |
|---|---|---|
| `calc(10% + 4px)` | 4px | 0 |
| `calc(max(10%, 4px))` | 4px | 10% of the viewport width (80px) |
| `calc(min(10%, 4px))` | 0 | 4px |
| `10%` | 0 | 0 |

It affected grid, subgrid, flex and multicol (multicol fell back to `1em`).

`Style.ResolveGap` told the length resolver the base was usable only when it was *indefinite* (`base < 0`), so a base of exactly 0 counted as "no base".

## Blink

`MinimumValueForLength(*gutter_size, available.ClampIndefiniteToZero())` in `GridTrackSizingAlgorithm::CalculateGutterSize` (`core/layout/grid/grid_track_sizing_algorithm.cc:156-176`), and the same clamp in `ResolveColumnGapLength` / `ResolveRowGapLength` (`core/layout/length_utils.cc:1348-1366`), @ `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`. The clamped size is always a percentage base.

The fix calls `ResolveLengthPercentage`, which already states that a zero base gives 0.

## Tests

- The `TestSubgridGeometry` case "sizing: percentage width and calc() gap", removed in 86bcdeef, is back.
- `TestGapAtZeroAvailableSize`: grid columns and rows, flex row and column, multicol. All expected positions measured in Chrome 159.

## Gate

Head `e61fb4cd`, merge-base `c940c85e`, exit 0: no new failures. `css-flexbox` 0 → 0, `css-align` 0 → 0, `css-grid` 6 → 6. No WPT test changes state: the fix is covered by the unit tests above.

## Found on the way, not fixed here

- `isValidGapValue` (`pkg/css/stylesheet.go`) accepts `calc()` but no other math function holding a percentage, so `gap: max(10%, 4px)`, `min()` and `clamp()` are dropped at **every** size. That is why the tests wrap `max()` / `min()` in `calc()`.
- The same zero-base problem exists outside `gap`. In a zero-size containing block, `top: calc(10% + 4px)` and `width: calc(10% + 4px)` are 4px in Chrome 159 and 0 in louis14, and `width: max(10%, 4px)` is 4px in Chrome 159 and 80px (of an 800px viewport) in louis14. `GetPositionOffsetResolved` and `EvalMathWithBase` pass the same flag as false.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
