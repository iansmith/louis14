# LOU-1303 (S1b) design
- HarfBuzzShaper(text): Shape(font, description, direction, start, end); segments the whole text with RunSegmenter, skips ranges outside the window. 8-bit text (all <= U+00FF, horizontal only) is one Latin range.
- rangeContext mirrors RangeContext; shapeRange seam takes font, range, direction, script.
- Font.shape inserts all DirectionRuns in one ShapeResult. RTL=false means "unknown": each segment takes its script's horizontal direction, as paint's DrawText does.
- Shaping gets 5 characters of context on both sides, script, direction and locale.
- ShapeResult.Runs stays in logical order, CharacterIndex absolute (engine.go visualShapeResult and render.go rely on it). Blink's visual order = walk backwards for RTL.
- ShapeResultView, CopyRange, SubRange, position data, safe-to-break ported.
- Not ported: han kerning (S3), variation-selector stages (W9), small caps caller (W10), IFT, position rounding, 32767 limits, compaction.
- Layout switches with the shaper: OrientationRuns loses the emoji ZWJ switch.

## State at hand-over (2026-12-23)
PR #750, head 10b73a19 (gate on 4475ab33), gate PASS (scratch/gate-LOU-1303-4475ab33-{a,b}). Known limits and notes for S2/S3/W3 are in the PR body.
