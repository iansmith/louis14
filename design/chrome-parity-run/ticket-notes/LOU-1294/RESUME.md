# LOU-1294 PR 2 — START HERE (written 2026-12-27 by the lane 4 agent of PR 1; older notes of PR 1 are below)
PR 1 (#826) is merged (c1a2a722c). LOU-1571 (#831, text painted from the rounded ascent) and LOU-1545 (#832, inline boxes as high as the font) touch the same render code: cut the branch from origin/master only when BOTH are merged.

## Task: 4 tests in css-text/text-fit/
text-decoration-thickness, text-underline-offset, text-emphasis, selection-highlight-painting. The brief is ~/lane-scratch/plan-2026-12-22/drafts/X2.md ("PRs", item 2; the Blink table with lines for both pins). text-decoration-skip-ink, background-image and vertical-align are not part of it (they pass with PR 1, #832 and #831). grow-dynamic and shrink-dynamic must keep passing.

## What exists (line numbers of f7c6fb43a, the head of #831; they drift)
- layout.TextFitScale (pkg/layout/text_fit_utils.go), nil when text-fit does nothing: `Scale` is applied at paint time, `FontScale` is the font size of reshaped text (px letter-spacing). `Factor()`, `ScalePosition()`, `IsHyphen()`. On PhysicalFragment and layout.Box as `TextFitScale`. The used font size is computed size x FontScale x Scale.
- Glyphs: Renderer.drawFragmentText (render.go:5968) scales the canvas about the text origin; Renderer.textFitAscent (:6028) is the scaled ascent. The 1/128px shift there is about how the rasterizer cuts x to a pixel; keep it.
- Since #831 every ascent comes from Renderer.fontAscentAndDescent (render.go:5609): rounded, with ascent-override and descent-override. Use only that one. textDecorationInfo.inkOver/inkUnder come from Renderer.glyphInkOutsets (:5622) and say where the glyphs really are, for skip-ink.

## What is missing, by test
- Decorations: drawTextDecoration (render.go:6715) and textDecorationInfo.computeThickness (text_decoration_info.go:131) use the unscaled size. Blink draws the lines WITHOUT the transform, with the scaled ascent and the used font size; px values stay, `auto` and percentages follow the used size.
  The percentages of text-decoration-thickness and text-underline-offset are resolved in pkg/css against the unscaled size (GetTextDecorationThicknessResolved style.go:14424, GetTextUnderlineOffset :7595), too early: keep the percentage. pkg/css needs the orchestrator's permission.
- text-emphasis: drawTextEmphasis (render.go:6197) and drawVerticalEmphasisMarks (:6270) draw marks unscaled. Blink draws them under the text's transform.
- selection-highlight-painting: the whole-fragment case is right, the edges of partial selections and highlights are not: highlightPainter in selection_paint.go (~:870-920, CaretPositionsForOffsets) uses unscaled positions. Send them through TextFitScale.ScalePosition, as frame_caret.go:198-201 does. The test also needs `new StaticRange({...})`, which does not exist in pkg/js (dom_highlight.go, dom_selection.go).

## Found on the way
- Skip-ink measures text-fit text with the unscaled font (render.go ~7056): belongs to PR 2.
- The doc of `visualOverflowRect` (paint_layer.go ~3204) says that glyph ink is left out; not true since #831. Correct it in PR 2.
- Not PR 2, no tickets yet: filter bounds leave out emphasis marks; emphasis marks at line-height normal in fonts with overrides; skip-ink only works for the family Ahem; synthesized small caps sit too low; `auto` gap, `under` and line-through formulas with overrides; initial letters ignore overrides; svg_text_painter.go uses unrounded ascents without overrides; `line-height: calc(1.5)` is laid out as 1.5px.

## Tools
- Chrome 159: `bash ~/lane-scratch/plan-2026-12-22/chrome159.sh shot|dump FILE.html [OUT.png] [WxH]`. The default font there is not louis14's: use @font-face with a file:// URL into /home/ubuntu/louis14/fonts/ and wait for document.fonts.load. It hides scrollbars. ::highlight with StaticRange works in it.
- One test: `bash scripts/wpt-sweep.sh $PWD css-text <label> <outdir> '<-run suffix>'`. Unit tests: pkg/layout/text_fit_utils_test.go (37 cases from Chrome), pkg/render has text-fit paint tests.
- `go test -overlay x.json` tries a changed file without touching a tree that a gate compiles.
- No PIL on the box; compare PNGs with a few lines of Go.
- Gate per the brief: css-text css-text-decor css-pseudo css-writing-modes; add css-ui (caret and selection).

## Files
render.go, paint_layer.go, text_decoration_info.go, selection_paint.go, frame_caret.go were lane 4's. Ask before touching pkg/css, pkg/js, shape_result_bloberizer.go (lane 3), inline_layout_ruby.go (lane 3), block_layout.go (lane 1).

---
# LOU-1294 PR 1 (text-fit) resume notes
Worktree /home/ubuntu/.t3/worktrees/louis14/t3-12a050a9-49e73361166a9897, branch feat/LOU-1294-text-fit, merge-base da4e5cbb.
State: all reading done, no code yet. Next: RED unit tests (pkg/layout/text_fit_utils_test.go, brief X2.md table), then pkg/layout/text_fit_utils.go.
Plan: LineInfo + InlineItemResult.textFitScale carry the scale; FitLine goes after the overflow retry in layoutInlineChildren;
consistent = measuring copy of the BlockLayoutAlgorithm (CloneWithoutFragmentation, isMeasuringTextFit), scale passed through InlineChildLayoutContext;
paint: scale transform about the text origin.
RED commit done (text_fit_utils_test.go, 37 cases, all checked against Chrome with ~/lane-scratch/lou1294/chrome_cases.py).
Orchestrator approved: one line in engine.go fragmentToBox + one field TextFitScale on PhysicalFragment (layout_result.go), nothing else in those.
2026-12-27: layout done (uncommitted at first; 37/37 TestTextFit green), paint = drawFragmentText scales about the text origin (render.go). Next: the 14 WPT tests, /simplify, commit, gate, push, PR, /code-review.

## Next item after PR 1 merges: inline backgrounds are always the font box (own ticket, own branch, wide gate)
- Symptom: css-text/text-fit/background-image.html fails because of its reference: `font:40px/2` with a span background is painted 80px high by louis14, 40px in Blink.
- Probe (made the test pass at 0%, then reverted), pkg/layout/inline_layout.go createLineBoxEx: `spanFontBox := true || spanTextHeight >= lineHeight || ...`. The real fix drops spanFontBox/spanContentBlock and always uses spanTextHeight and `maxAscent - spanAscent + span.baselineShift`; the same for the ::first-line band (flBlockSize/flBlockOffset, same function). Not probed on css2/css-inline: effect there unknown.
- Blink: InlineLayoutStateStack::AddBoxFragmentPlaceholder, core/layout/inline/inline_box_state.cc:503-544 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b (height = font metrics + padding + borders, without line-height); from :506 @ feb46ee808abee961e9321277b70b55697d3f8ad.
- Why max(font box, line box): commit fa7ddb5ea (2026-06-12, LOU-243, a CodeRabbit round): see `git show fa7ddb5ea`; the comment names the t32-opacity-offscreen tests (they need the font box when line-height is 0) and "how a ::first-line or sibling-span background covered it" for the line-box half. Earlier code: 4ad85bee4, bc7be6107 (spanBlockSize). Look first at the t32-opacity-offscreen tests and the ::first-line background tests.
- Its message says: the band was "em box only" for a moment (for t32) and that broke css-pseudo first-letter-001 and four first-line tests, so the line-box half was put back. Those 5 tests are the first thing to look at (the ::first-line band and ::first-letter, against Chrome 159).
- Ticket of that item: LOU-1545 (name it in PR 1 as what background-image waits for).
Milestone d9d569dff (11 tests). Then: 1/128 px shift under the scale in drawFragmentText fixed spacing (12 tests).
vertical-align blocked by its reference: paintTextFragment's ascent is unrounded (render.go `ascent := float64(metrics.Ascent) / 64.0`); Blink's Ascent() is an integer. Probe math.Round(...) makes it pass; asked the orchestrator (needs a ticket).
Orchestrator: vertical-align is out of PR 1 (12 tests); ticket "Text is painted from the font's unrounded ascent"; name it by that title in the PR.
ORDER AFTER PR 1 MERGES: (1) the ascent ticket (small; layout already rounds with ascent-override in pkg/text/measure.go:738-741, paint should use that one source), (2) LOU-1545. Separate PRs, each RED test + wide gate.
Head cb54d7095 (unit tests + 1/128 shift). Gate started 06:13 in ~/lane-scratch/lou1294/gate/{a,b,c,d}.log (12 sections). Then: push, PR, link, /code-review high <PR>.
PR #826 open (head cb54d7095, gate exit 0 on 12 sections, 13 fixed). Next: /code-review high 826 (max 3 rounds), then final report to the orchestrator.
Review round 1: 6 findings (caret, truncator, text-bottom, scale 0, tab+fixed spacing under consistent, px closure). Orchestrator allows edits in line_truncator.go TruncateText, frame_caret.go, layout_tree_builder.go:3312 for them; RED tests first; add css-ui to the gate. Leave inline_layout.go ~1105 alone. Probe: ~/lane-scratch/lou1294/probe.sh with pkg/layout/zz_probe_test.go (temporary, delete).

## 2026-12-27
Review round 1's six findings are fixed: RED commit ece34b7f0 plus the commit after it (not pushed until the gate is green).
Next: gate (12 sections + css-ui), push, PR body, /code-review round 2 of max 3, report.

## 2026-12-27, after review round 3 (STOPPED here, waiting for the orchestrator)
Pushed head a755261ab (round 1 fixes 3bc51725f, round 2 fixes a755261ab). Gate on it: 13 sections, exit 0 x4, 13 fixed. PR body is current.
Round 3 = last allowed, 3 real findings + 1 nit, so "stop and report". Nothing of it is committed. Patches in this directory (git apply, on a755261ab):
- round3-1-red-tests.patch: 3 tests, all proven red on a755261ab
- round3-2-fix.patch: scrollbar state kept with the cached scale; isTableCell in the key; DisableLayoutSideEffects while measuring; line numbers in 4 citations
Both applied: build, vet, all of pkg/layout and pkg/render ok. NOT gated.
If told to go on: apply 1, commit RED; apply 2, commit; push; `bash ~/lane-scratch/lou1294/gate3.sh` (~10 min); update the PR body (remove "Open findings", new gate head).
#827 is merged (4214b05c6); #826 has no conflict with it, no rebase.
render/shape_result_bloberizer.go is ours until #826 merges (lane 3 wants glyph OffsetX there for LOU-1573).
Chrome with scrollbars: ~/lane-scratch/lou1294/r3/chrome_sb.sh (chrome159.sh passes --hide-scrollbars).
After the merge: the ascent ticket, then LOU-1545 (see above).

## 2026-12-27, RE-PLAN 1 done: READY FOR THE ORCHESTRATOR'S MERGE CHECK
Head 1caab5c78 (94be7ab32 RED, 1caab5c78 fix), pushed. Gate on it: 13 sections, exit 0 x4, 13 fixed, none new. Review of the two commits: no blocker, stopped after that round. The round3-*.patch files are committed, so obsolete. PR body current.
Leave finishFragmentation in block_layout.go alone (lane 1, LOU-1492).
After the merge: LOU-1571 (unrounded ascent), then LOU-1545. Own branches from origin/master.
PR 2 of LOU-1294 = 4 tests: text-decoration-thickness, text-underline-offset, text-emphasis, selection-highlight-painting.
