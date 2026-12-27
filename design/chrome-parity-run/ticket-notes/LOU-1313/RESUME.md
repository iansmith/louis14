# LOU-1313 (S9) PR 1 of 2: notes to resume from

Branch feat/LOU-1313-small-caps-shaper, worktree /home/ubuntu/.t3/worktrees/louis14/t3-7e7d8d22-e45fb3960e239cc0, scratch ~/lane-scratch/lou1313.
Order: RED tests -> implementation -> wait for #853 to merge -> rebase -> gate -> PR -> review.

## Design (PR 1)
- pkg/text/open_type_caps_support.go: port of OpenTypeCapsSupport. GSUB lookup through mazarin's TextLayout.HasFeature(GSUB, tag, script, default langsys), same script fallback as Blink's.
- pkg/text/case_mapping_harfbuzz_buffer_filler.go: uses pkg/wtf CaseMap, byte offsets traced back.
- FontDescription: VariantCaps and a font-synthesis-small-caps flag; the zero value is today's behaviour.
- ShapeResultRun.FontSize: the size to open FontPath at.
- Small font: lroundf(computed size * 0.7), without font-size-adjust and without @font-face size-adjust.

## For PR 2: readers of a run that assume one font size per result
Must change:
- pkg/render/shape_result_bloberizer.go: add (compares path and isHorizontal only), blobRun (no size), drawShapeResult (opens each run at layer.FontSize; verticalBaselineXOffset too).
- pkg/render/render.go: shapeResultToDraw (synthesizesSmallCaps exclusion; openFont(run.FontPath, layer.FontSize)); fontRun/fontRuns (runs opened at key.size, Font.Shape without caps, shortcuts on FontPath==key.path); uprightCluster/uprightVerticalClusters (cluster has no size; ShapeUprightVertical without caps). Delete synthesizesSmallCaps, drawTextSmallCaps, smallCapsScale, familyDeclaredViaFontFace.
- pkg/text/shape_result.go ShapeResultCluster (size, for upright text); pkg/text/font.go Shape/ShapeUprightVertical/MeasureText (caps input and cache keys cacheKeyID, cachedWidth); pkg/text/font_features.go GetFontFeatures (drop the caps block).
- pkg/layout/inline_node.go newStyleFont: the one place in layout to set caps and synthesis. The style comparison near :545-561 relies on GetFontFeatures to compare caps: compare GetFontVariantCaps once the block is gone. paint_layer.go:1335 uses GetFontFeatures.
- pkg/layout/inline_box_state.go AccumulateUsedFonts / textMetricsWithUsedFonts, line_widths.go:85-90: UsedFonts() gives paths, read at the style's size. Blink's UsedFonts gives the small font as its own font.
- pkg/layout/inline_item_result.go coverText builds a ShapeResultRun by hand: give it a size.
No change needed: line_truncator.go, spaced_text.go, selection_paint.go, auto_spacing.go, the advance functions of simple_font_data.go, font_fallback_iterator.go. (An earlier note here said Blink shapes emphasis marks without caps. Wrong: see PR 2.)
Today: layout shapes items with ShapeSegments(f.font, f.description, ...); paint draws box.TextShapeResult.View() with drawShapeResult unless shapeResultToDraw returns nil (small caps is one of the exclusions), else as strings.


## State 2026-12-27 (18:00)
- Commits on 9c39fcf1a: 6a0aa4c9c RED, 7688cf108 implementation, dd52e04a0 size-adjust path in fontcache.go. /simplify done for each.
- Gates running into ~/lane-scratch/lou1313/gate-{a,b,c} (logs gate-?.log). Then: push, PR (body in ~/lane-scratch/lou1313/pr-body.md), link, /code-review high, at most 3 rounds.
- fontcache.go: sizeAdjustByPath now holds {ratio, unadjustedPath}; withoutSizeAdjust(path) is a plain function.
- Plain text cost, 4 function layouts each, new vs old: 110 characters +0.3%, 275 +0.4%, 550 +0.5%, 825 +1.9%, 1100 +1.9%, 3300 +1.8%; allocations equal. The long texts: not GC, not the run's field order, not the closures, not the caps branch (each undone alone). computeGlyphPositions takes longer with the same instructions, on loads of the glyphs (56 bytes each, L1 64 KB): looks like a cache effect, not proven.

## Compared with Chrome 159 (3024 cases, WPT mode, 0.1 px per grapheme)
No difference comes from the caps code. Found, all with font-variant-caps: normal as well:
1. A web font with morx and GSUB (Exo-DemiBold): louis14 shapes with morx, Chrome with GSUB.
2. Exo2: pairs such as To, AV, LT are not kerned as in Chrome. Cause not looked for.
3. A combining mark outside the unicode-range of the letter's font: Chrome shapes letter and mark in the next font, louis14 keeps the letter.
4. font-size-adjust 0.7 on Liberation Serif: 152.96 px, Chrome 152.54.

## For PR 2, more
- Move smallCapsFontData and kSmallCapsFontSizeMultiplier to simple_font_data.go (Blink's place; LOU-662 held it).
- css enums live in pkg/css: consider FontVariantCaps there, returned by Style.GetFontVariantCaps().
- font_features.go GetFontFeatures :76-103 emits the caps features itself: drop it when VariantCaps is set, else they are sent twice.
- measure.go:1051 builds a run by hand without FontSize (only positions are read).
- metric overrides of @font-face do not apply to the small font (UsedFonts).
- Before or with PR 2: drop morx/mort/feat (what OTS drops, src/ots.cc:115-165 and :553-571 @ 46bea9879127d0ff1c6601b078e2ce98e83fcd33) when a web font is decoded; else all-small-caps with Exo leaves capitals full size. Then remove the aatFeatures line in newRegisteredTypeface.

## DONE 2026-12-27
PR #858, head 5bbb4219db3a358574eb4fe078ecc7b4e42f2b8c, merge-base 9c39fcf1a. Gate on that head: six sections exit 0, fail lists equal. /code-review: 3 rounds, the third clean. Waits for the orchestrator's merge. If lane 2 (LOU-662) merges first: rebase (shapeItem in harfbuzz_shaper.go), retest, regate.


# PR 2 of 2: layout and paint use the shaper's caps

Branch feat/LOU-1313-small-caps-switchover, worktree /home/ubuntu/.t3/worktrees/louis14/t3-b2ffdd6b-c6424988786728de, scratch ~/lane-scratch/lou1313/pr2. Merge-base c603e1645.
Commits: RED web font tables, implementation, RED small caps, implementation, Font field order (keeps Font at 48 bytes).

## Design
- text.Font holds variantCaps and noSynthesisSmallCaps (unexported, set by WithStyle, in cacheKeyID only when not normal). Shape, ShapeUprightVertical and MeasureText all get caps from there.
- UsedFonts gives text.UsedFont{FontPath, FontSize}: the small font counts as its own font for line heights.
- Paint draws each run at its own size. Text drawn as strings goes through shapeVariantCaps in render.go, which goes away with LOU-1292.
- Emphasis marks DO get caps in Blink (font_fallback_list.cc:286-300, shape_result.cc:1081-1093, harfbuzz_shaper.cc:905-906 @ feb46ee808abee961e9321277b70b55697d3f8ad): e as a mark is drawn as a small E. Test TestSmallCaps_EmphasisMark, Chrome numbers, on Ahem (Liberation Serif's edges differ by a pixel without caps too).
- A web font loses the tables Chrome's decoder drops (web_font_decoder.go), so morx no longer wins over GSUB.

## Compared with Chrome 159
Tools in pr2/cmp (gen.py, run.sh MODE FIRST N, rep.py, rep2.py; N=1 in the environment is the same text without caps). 1320 cells in two width modes. Numbers are in the PR body, pr2/pr-body.md. No cell known that the caps code makes worse.

## Cost
pr2/bench: text.go, page.go, build.sh, run.sh. Compare with the same relative font path on both sides: the path is part of the cache key.

## State (stopped 2026-12-27 on the orchestrator's message, which passes on Ian's instruction to stop the run)
- Branch feat/LOU-1313-small-caps-switchover, worktree /home/ubuntu/.t3/worktrees/louis14/t3-b2ffdd6b-c6424988786728de, merge-base c603e16455b591b1922efa2d5f96cd6c4cf37fbe (= origin/master when stopped).
- Head 06e362a83351154f16b0b5fd62eb7985962d7ed3, 14 commits, pushed, worktree clean. PR https://github.com/iansmith/louis14/pull/872, open, mergeable, linked. NOT merged: the orchestrator merges.
- The code is done. Nothing of it is uncommitted.

### Done, and on which head
On 06e362a83 (final):
- go build, go vet; unit tests of pkg/text, render, layout, css: pass.
- wpt-gate, all 46 sections in two halves, both exit 0: fixed css-fonts/small-caps-001 and -002, no new failures (pr2/gate/a3.log, b3.log; the gate finished before the stop message).
- Chrome 159 comparison, 1680 cells x 2 width modes (pr2/cmp/final.py prints the numbers from pr2/cmp/*.tsv).
- /code-review high, round 3 of 3: nothing that blocks; 1 older issue, 5 nits, no code changed after it. All are named in the new PR text.
- Cost of small-caps pages.
On 0c7e26830 only (9 commits earlier): cost of plain text, against master 2d1ce1374 (not the merge-base). The re-run on the final head was stopped by the stop message; no result.
Round 2 of the review ran on b802eafee; its real finding is fixed in 06e362a83.

### Left, in this order
1. Put the new PR text on GitHub: gh pr edit 872 --body-file ~/.claude/ticket-LOU-1313/pr2-body.md. The text on GitHub is OLD: it names gate head 0c7e26830, lists ShapeResultCluster.FontSize as an exported name (it is gone), and has the wrong sentence "I found no cell where the caps code is the cause".
2. Optional: plain-text cost on the final head: in pr2/bench, build.sh WORKTREE new 1 2 3 4, then run.sh text 0.4s 5 and run.sh visualtest 10x 3; correct the table in the text.
3. If origin/master has moved: rebase, re-run the four unit-test packages and the gate, and /code-review again before the merge (CLAUDE.md, Git).
4. The orchestrator decides on the three nits left in the code (cacheKeyID without the computed size; no FontSize in shapeAdvancesMixedFloat's run; comment on shapeFeatures), then merges with gh pr merge --merge.
5. Follow-ups: listed at the end of pr2-body.md, no tickets filed. widenForSoftLineBreak was checked and is not affected by this PR.
6. Clean up ~/lane-scratch/lou1313/pr2 (935 MB: bench/*.test, bench/caps, base/, r-base, r-new, cmp/, gate/, pictures). Nothing in it is needed once the PR is merged. It has only tools, results and pictures, no code that belongs in the repo.
