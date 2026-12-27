MERGE-BASE NOW 778e4ee88 (rebased 2026-12-27; #835, #837 merged). Baseline: /home/ubuntu/louis14/scratch/baseline-778e4ee8. Master moved on to 7048718e8 (#833: pkg/js, go.mod; baseline-7048718e), no rebase needed while the old baseline exists; at the next branch update look for an overlap with pkg/js/dom_highlight.go and static_range.go. cmp.sh NAME compares louis14 with Chrome.
# LOU-1582 (lane 4) text-fit decorations, emphasis, partial highlights
Branch feat/LOU-1582-text-fit-decorations, base cfbe5e12e. Scratch ~/lane-scratch/lou1582 (gen.py + pN.py cases, run.sh NAME = Chrome 159 png, cells.bin a.png N | a.png b.png N).
## Chrome 159 facts (measured)
- underline-offset: px stay, bare % x scaled size, calc() with % x UNSCALED size. thickness: px stay, % and calc() x scaled size, rounded.
- decorating inline box with its own box fragment (needsBoxFragment): factor 1 for %, auto, ascent; line hangs from the box's top (= scaled ascent above baseline).
- block and culled inline: fragment's/line's factor, also in the reshape path (px letter-spacing).
Asked orchestrator (2026-12-27) for inline_box_state.go, inline_decorating_box.go, a few lines of inline_layout.go to stamp the second fact.
APPROVED by orchestrator with conditions: inline_layout.go part LAST, after #837 merges (they tell me); commit first, then rebase onto origin/master before the gate, baseline for the new merge-base; record what shouldCreateBoxFragment decides, never recompute; RED tests with Chrome numbers for plain u, u with background / position:relative / padding / margin / opacity / other-size child, block, nested plain-in-boxed and reverse; no effect at factor 1 and say in the PR how checked; if it grows, stop at the four tests and report as follow-up.

## Chrome 159 facts p5-p7 (added 2026-12-27)
- p5 vertical (x2.5, text box x60-110 y10-110): vertical-rl/-lr underline 2px/4px x53-55; 20%/25% x37-47; overline 20% x110-120; line-through 10% x81-86; left 2px x57-59; right overline 2px x57-59. sideways-rl 64-66, 47-57, 110-120, 81-86, left 67-69. sideways-lr 104-106, 113-123, 50-60, 84-89, left 101-103. Own-box <u> same as plain in vertical modes.
- p6 emphasis: marks take part in the line height with their SCALED size (layout: ruby_utils.go, asked the orchestrator). Ahem x2 over: text y60-100 marks y40-60 x20-120; under text y40-80 marks y80-100.
- p7: spaces not skipped by Chrome 159 (check), skip-ink gaps scaled/dilation unscaled, `under` 2px/4px Ahem y65-67, from-font Ahem 1px y56-57, Liberation 4px y75-79.

## 2026-12-27, second session
- Rebased base: 59a7823c5 (origin/master), baseline folder /home/ubuntu/louis14/scratch/baseline-59a7823c.
- RED tests: pkg/render/text_fit_decorations_test.go (all wanted rects verified in Chrome 159 with ~/lane-scratch/lou1582/chromecheck.sh, which runs the same test against Chrome screenshots; only ::target-text cannot be triggered there), pkg/js/static_range_test.go + testdata/chrome159/static_range.{js,txt}.
- pkg/layout/ruby_utils.go is allowed for emphasisMarkOutsetsFromLine, textEmphasisAnnotationMetrics and what only they use (scale ascent, descent, em-height adjustment, mark height: multiply then one LayoutUnit). Also inline_box_state.go, inline_decorating_box.go, one field on AppliedTextDecoration, lineBaselineShifts and the end of computeLineMetricsEx.
- Partly highlighted text under a scale: STANDING DECISION B, COPY CHROME (orchestrator; Ian told, may still choose otherwise): port HighlightPainter::ClipToPartRect (core/paint/highlight_painter.cc:1120-1141 @ feb46ee80) with unscaled part edges for decorations. The lost pieces must come from that clip, not a special case. One line in PR and report. p12 has Chrome's numbers; tests: TestTextFitPartialHighlightCutsDecorations.
- Blink line-scale defect (text_fit_utils.cc FitLine total_scale=paint_scale): block decorations under `consistent` with px spacing AND an extra paint scale hang unscaled in Chrome (p8).


## 2026-12-27, third session (implementation under way)
- Auto underline gap: DECIDED A (no gap under text-fit here; it is LOU-1021 for all text). RED case "auto offset" becomes a comparison with unscaled text of the same size, comment gives Chrome's y53-55 and LOU-1021; must still be red without the fix; PR says the committed value was changed and why.
- Held by LOU-1586, ask first: pkg/text/{shaping_line_breaker,shape_result,harfbuzz_shaper,han_kerning}.go, pkg/layout/{line_breaker,line_breaker_ruby,line_break_candidate,inline_item_result,text_fit_utils}.go.
- Order: css getters + DecoratingBoxScale, textDecorationInfo/resolveDecoration (render.go, text_decoration_info.go), skip-ink, skip-spaces [written]; then highlight edges + ClipToPartRect, StaticRange, own-box and line scale in inline_decorating_box.go / inline_box_state.go / inline_layout.go, emphasis (paint + ruby_utils.go).

## 2026-12-27, fourth session: STATE NOW
- Commits: d62d2eab7 RED, 6a5f5a94c RED, 9ae0daa5c implementation, a3c68be34 RED highlight offsets, af2065172 highlight offsets fix. All pushed. master is 314577d17, merges without conflict; NOT rebased (merge-base stays 778e4ee88).
- Layout stamps line scale / own-box decorations (pkg/layout/text_fit_decorations.go, inline_decorating_box.go, inline_layout.go); emphasis metrics scaled in ruby_utils.go; StaticRange in pkg/js/static_range.go; ClipToPartRect ported (decision B); cut glyph end and selected forced break width copied from Chrome.
- Own-box font height with text-fit off: decision A, left out, its own ticket (box-fragment-font-height/).
- Highlight offsets outside text-fit: orchestrator decided A, in this PR: pkg/render/highlight_offset_mapping.go. Comparison with Chrome in ~/lane-scratch/lou1582/hl (hlrun.sh; reports.py): text as written 0 regressions; parser-collapsed text 12 cells (LOU-974), accepted by the orchestrator for THESE 12 ONLY (highlight-offset-after-line-break/coincidences/); any other = stop and tell.
- Checks on af2065172: text-fit 21/21; 1194 pages byte-compared, only selection-highlight-painting and its -ref differ; cost of 5,000 lines equal to master, no map built without highlights.
- Gate: ~/lane-scratch/lou1582/gate-af206517/{1..4}.{log,rc}. Then PR (text in ~/lane-scratch/lou1582/pr.md), link, /code-review high, at most 3 rounds, do not merge.

## 2026-12-27, fifth session: STATE NOW (supersedes the above)
- PR #841 open, head f08b29f00 (after af2065172: 32c24bab2 RED + e4fe31686 fix of review round 1, 6938ef49a RED + f08b29f00 fix of round 2). Worktree clean. Not merged, not rebased, merges cleanly with b5b5417eb.
- Gate on f08b29f00: exit 0 on all ten sections (~/lane-scratch/lou1582/gate-f08b29f0), 4 fixed, no new failures.
- Review round 3 (last allowed): 1 important, 1 pre-existing. STOPPED, asked the orchestrator:
  1. mapToShownText's `endsBeforeFullWidth` loop can stop inside a 3-byte U+3000 when the parser collapsed the text. Ready fix (one condition, not committed): `&& (at == len(after) || utf8.RuneStart(after[at]))`, ~/lane-scratch/lou1582/ovl/r3/f1.go. On collapsed text: newly wrong 80 -> 72, fixed 359 -> 341. As-written text: no difference.
  2. Soft hyphen between white space (wrong on master too). The proposed fix (U+00AD in spaceAndControls) makes 10 as-written and 9 collapsed cells newly wrong: do NOT take it as it is.
- Wider parsed sets show 82 newly wrong cells beyond the accepted 12, all LOU-974: newly-wrong-parsed-wide.txt here. The orchestrator must accept them or decide otherwise.
- Repeat: in ~/lane-scratch/lou1582/hl: NEW=<binary> xargs -P3 -L1 bash one.sh < listw0 (or listw, listy0, listy1); python3 reportx.py idxw0.json <name>.

## 2026-12-27, after the orchestrator's decision A: STATE NOW (supersedes the above)
- Head 8947cb36b (14328e96d RED, 8947cb36b one condition). Pushed, worktree clean, not merged, not rebased.
- Gate on 8947cb36b: exit 0 on css-pseudo, css-values, css-text, css-ui, css-color, selectors, css-lists, css-transitions, css-text-decor, css-inline, css-overflow, compositing (~/lane-scratch/lou1582/gate-8947cb36).
- /code-review f08b29f00..8947cb36b: no findings.
- Generated sets: as written 0 newly wrong in all; collapsed: old sets the 12, wide sets 74, all among the 82 (newly-wrong-parsed-final.{txt,html}). A further tab set, prompted by the review: 87 collapsed cells (newly-wrong-parsed-tabs.{txt,html}), none caused by 8947cb36b.
- Soft hyphen follow-up: soft-hyphen.html, soft-hyphen-wrong.txt, soft-hyphen-reviewers-fix.patch, soft-hyphen-fix-newly-wrong-{as-written,parsed}.txt.
