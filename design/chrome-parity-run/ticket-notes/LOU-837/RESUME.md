# LOU-837 -webkit-line-clamp as Blink does it (lane 4)
Worktree /home/ubuntu/.t3/worktrees/louis14/t3-50b36dc6-f1976d46ca1a9e55, branch feat/LOU-837-line-clamp (base 389ddd495).
Orchestrator thread <id>. Scratch ~/lane-scratch/lou837 (b159/ = Chrome 159 sources feb46ee8...).
Rules: never write in ~/louis14; do not merge; /simplify before every commit; gate per brief.

## Port map (Blink 159 file:line -> louis14)
- style_adjuster.cc:850-862 (display change) -> css/style_adjuster.go end of AdjustStyleForDisplay
- computed_style.h:646-651 HasLineClamp, IsSpecifiedDisplayWebkitBox flag -> css Style field + HasLineClamp()
- line_clamp_data.h LineClampData (kDisabled/kClampByLines/kDontClamp only) -> layout/line_clamp_data.go
- constraint_space GetLineClampData / builder SetLineClampData -> layout/constraint_space.go
- layout_result LinesUntilClamp -> layout/layout_result.go
- block_layout_algorithm.h:67-150 BlockLineClampData -> layout/line_clamp_data.go
- block_layout_algorithm.cc: SetupRelayoutData :320, Setup :836/:4170, FinishLayout :1176 (relayout), :1278 (intrinsic size),
  :1296 (no float enclosure), :1541 (lines in result), :2055/:2783 UpdateAfterLayout :4266, :3627 child space,
  :3774/:3817 baselines -> layout/block_layout.go, inline_layout.go (lines are laid out by the block algorithm here)
- inline_layout_algorithm.cc GetLineClampState :353, truncation :446-467, decrement :1517-1548 -> inline_layout.go layoutInlineChildren
- line_truncator.cc:82-107 clamp ellipsis ignores the text-overflow string -> line_truncator.go
- score_line_breaker.cc:90, paragraph_line_breaker.cc:159-186 -> lineBreakStrategy.prepare reads the space
Deleted: flex_layout.go height limit, inline_layout.go linesUntilClamp()/hasLineClamp().
Not ported (flags off in 159): clamp by height, block-ellipsis, continue, float kHide/kClip, IsHidden.

## State 2026-12-27
RED commits 77a2c79b2 (clamp, breakers, style adjuster) and f100cfc51 (columns, IsMonolithic). Third RED: TestLineClampListItems. Then the implementation commit; see `git log`.
Orchestrator's answers: IsMonolithic clause `Style().HasLineClamp()` (layout_box.cc:3576 @ feb46ee808abee961e9321277b70b55697d3f8ad) allowed, name it in the PR, gate css-break and css-multicol. text-wrap-balance-005 and -line-clamp-005 stay out: LOU-1274. Rebase onto origin/master (71d6dfe65 or later) before the final gate.

### Comparison with Chrome 159
Harness: `(cd ~/lane-scratch/lou837/cmp && bash build.sh TREE ../cmp.new)`, then from the worktree `bash ~/lane-scratch/lou837/cmp/run.sh cmp.new new g1` (cmp.base = master). Details: `cd ~/lane-scratch/lou837; ./cells.bin g1 new -v CASE...`. Control pages (same content, clamped box replaced by a flow-root of the height Chrome gives it): cmp/control.py.
| set | cases | master differs | now |
| g1 (text, nesting, margins, floats, flex, columns ...) | 226 | 184 | 24 |
| g3 (replaced boxes, controls, markers, fieldset, grid) | 120 | 114 | 20 (picture only) |
g1's 24: 23 also differ in control g2; the last (minc-height-hid) is scrollHeight only: no inflow bounds in the scrollable overflow. g3's 20: 16 also differ in control cg3 (outside marker, checkbox pictures); canvas/svg/iframe/textarea-after-vis: overflowing text painted over the block-level replaced box, the same on master with a plain `height:10px` block (g6).
Without the IsMonolithic clause: three clamped TestLineClampInColumns cases and the "line clamp" row fail (without-monolithic.txt).

## For LOU-1274
Cause: louis14 (mazarin, splitPenX, textshape/draw_impl.go:1538 @ mazzy fd747806f2044fd87a29a038611af311bd7f138f) FLOORS a glyph's x to a whole pixel; Skia rounds: adds 1/2 without subpixel positioning, 1/8 with it, then floors (SkGlyph.cpp:694-711, SkGlyphRunPainter.cpp:126-132 @ Skia 0426edc17189413179d678b2cb18ba27d97a364b, Chrome 159's DEPS). The words of a balanced line and of its reference start at different fractions, so they land on different pixels only where flooring.
Pixels that differ, text-wrap-balance-005 vs its 004-a-ref / line-clamp-005 vs its ref:
| | 005 | line-clamp-005 |
| Chrome 159, WPT mode (no hinting, no subpixel positioning; 1ch = 8) | 0 | 0 |
| same, `text-rendering:geometricPrecision` (1ch = 7.797) | 0 | 0 |
| Chrome 159, slight hinting + AA (1ch = 7.797) | 0 | 1 (pixel 18,78) |
| same + geometricPrecision, also with louis14's Liberation Mono | 0 | 1 |
| louis14 with the clamp, as is | 3 | 5 |
| louis14, prototype A (LOU662=A: whole-pixel advances and kerning) | 0 | 0 |
| louis14, prototype B (LOU662=B: own advance rounded, kerning not) | 0 | 0 |
| louis14, advances unchanged, glyph x to the nearest pixel (NEAR=1) | 0 | 0 |
In the WPT harness 005, line-clamp-005 and line-clamp-006 all pass with A and with NEAR=1 (wpt-LOU662=A.txt, wpt-NEAR=1.txt); without them only 006 does.
Smallest fix that works: NEAR alone, `x -= slantedPenOffset(dc)` for upright text in render.go drawTextRuns and in shape_result_bloberizer.go drawShapeResult. NOT checked: any other test with it, vertical text, letter-spacing.
Files (all in ~/lane-scratch/lou837): lou1274-prototypes.patch (render + text parts, against f100cfc51; NEAR and LOU662 environment switches) with lou1274-skia_text_metrics.go -> pkg/text/skia_text_metrics.go; ck/ = pages and pictures: w-* and g-* pages for Chrome (g = geometricPrecision), m-*/gm-* with louis14's font (mono.ttf); pictures a-/ag- WPT mode, b-/bg-/mb- slight hinting, o- ours, A-/B- prototypes, near1- nearest pixel; ck/chrome.sh CONF shot PAGE OUT with ck/wpt-mode.conf; pxdiff A.png B.png; render-file -o OUT PAGE (ck/rf-near, ck/rf-proto = the prototype builds).

## State 2026-12-27 (later)
- All committed and rebased onto 71d6dfe65: 178f73a05 (not pushed yet). Gate running: ~/lane-scratch/lou837/gate.sh OUT WORKTREE, results in ~/lane-scratch/lou837/gate1/{exits,a,b,c,d}.txt.
- Next: read the gate, push, PR from ~/lane-scratch/lou837/pr.md, link it, /code-review high, gate again if the head changes, remove trees/proto. No merge.

## DONE 2026-12-27: PR #852, head 01774ff36, base 71d6dfe65
- Gate on that head: exit 0 for all 13 sections (gate2/). Review round 1: one citation nit, fixed. References of css-overflow/line-clamp-{basic,ellipsis}-001 corrected with the orchestrator's yes. Not merged. trees/proto removed. Nothing running.
