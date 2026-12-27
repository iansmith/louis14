# S1b: HarfBuzzShaper on RunSegmenter, ShapeResult and ShapeResultView (second of S1's two PRs)
Ticket LOU-1303 (replaces #722). **Not before T1 (#717) and S1a (LOU-1353) have merged.** Baseline: see your task text.

Files: `pkg/text/{font,harfbuzz_shaper,shape_result}.go`, new `shape_result_view.go`, tests. pkg/layout only for the reused test below. Callers' exported signatures stay; if one must change, stop and report.

Read `evidence/survey_shaping.md` sections 2 and W1, S1a's notes in ~/.claude/ticket-LOU-1353/, T1's notes in ~/lane-scratch/plan-2026-12-22/handoff/T1/NOTES.md.

Blink (platform/fonts/shaping, pin a9f50e52 with 159 lines where known; port the 159 form, cite both):
- harfbuzz_shaper.cc: Shape :1146-1247 (159 :1091), ShapeSegment :965-1144 (:893), ShapeRange :308-358 (:312), CommitGlyphs :509, ExtractShapeResults :627, SplitUntilNextCaseChange :849
- shape_result.cc: CopyRange :1690, SubRange :1819, position data :2232, safe-to-break :2375, :2401
- shape_result_view.cc: :185, Create :289-326 (:303), :343

Tests first: take only `pkg/layout/shape_offset_item_boundary_test.go` and `pkg/text/harfbuzz_shaper_offset_test.go` from branch fix/LOU-1303 (#722); drop its other changes, the folding of offsets is not Blink's. The orchestrator closes #722 after the merge. Port the cases of harfbuzz_shaper_test.cc and shape_result_test.cc that cover what you port.

Watch for (from S0, mazarin #131):
- DrawGlyphs y = baseline - YOffset.
- HasFeature needs the run's script and OpenType language (script 0 for vert).
- Each variation setting is a font open (22-35 ms, 256 slots).
- About 5 characters of context on each side of a range.
- ShapedRun.Direction is the direction asked for, not the one HarfBuzz used.
- UTF-8 byte offsets throughout.
- Shaping is hot: compare wall time on the perf pages in ~/lane-scratch/plan-2026-12-22/handoff/T1/perf-pages before and after (skip r_master).

Out of scope: shaping across items and lines (S2), spacing (S3), painting offsets (W3).
Gate: css-fonts, css-writing-modes, css-text, css-text-decor, css-inline, css-ruby.
