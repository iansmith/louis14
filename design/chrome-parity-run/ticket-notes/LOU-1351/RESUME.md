# LOU-1351 resume (lane 3) - STOPPED 2026-12-27, review round 1 not fixed

**Stopped by the orchestrator (T3 thread <id>), passing on Ian's instruction to stop the run at a clean point: no gate, sweep or review round, no merge.**

## State
- Worktree /home/ubuntu/.t3/worktrees/louis14/t3-c2fd5b16-c9c02b47a1376b4e, branch `feat/LOU-1351-stretch-length`, head `f10cccd6a5f9b3058d76d4f4272ac16234349a2e`, pushed, tree clean. Commits: d5d3c5edf RED, f10cccd6a implementation. Merge-base = origin/master = c603e16455b591b1922efa2d5f96cd6c4cf37fbe.
- PR #874 (https://github.com/iansmith/louis14/pull/874) is OPEN and GitHub calls it mergeable, but **head f10cccd6a has 5 confirmed regressions** (findings 1, 2, 3, 5 and the r1e case below; finding 4 is wrong on master too, only differently). Its body predates the review and does not name them (it says 0 broken, true only of the 36 older pages). Body copy: /tmp/l1351-body.md.
- PR #873 (lane 2, table files) is still open, head 870b1c8f.
- No fix for the review has been written: only case pages and tracing, all in scratch.

## Review round 1 (`/code-review high 874`): 10 findings. Regressions against master:
1. `max-width:stretch` on an aspect-ratio box with a definite height (`aspect-ratio:2;height:20px;max-width:stretch` in 20px): Chrome 20, ours 30. Cause: `applyMinMaxInlineSizes` (pkg/layout/min_max_sizing.go:452) always makes the available inline size indefinite, but `ratioAutomaticMinInlineSize` also serves real layout (fragment_geometry.go:1103, out_of_flow_layout.go:915). Fix intended: remove `limitSpace` there; make the size indefinite only in the contribution callers. computeMinMaxSizesOfGeometry (:118, :130, :141) already does; computeContentMinMaxSizes (:1037) and the flex intrinsic pass (:1302) still need it. Table cells depend on that (table_layout.go:1982 calls computeContentMinMaxSizes).
2. Column flex item with `aspect-ratio:2;min-height:50px;overflow:scroll` (visible scrollbars): Chrome and master 100x50, ours 115x57.5. The scrollbar is counted twice around fragment_geometry.go:1065 (the `clampToRatioTransferredLimits` step); exact place NOT traced.
3. `if()` and author functions `--f()` in sizing longhands, flex-basis and `flex`: Chrome takes them at parse time and unsets the property at computed-value time; ours drops the declaration, so the earlier one stays. Code: parseSizingLonghand (pkg/css/longhands_custom.go:158), validateDeclaredLonghand, isDeferredOrCSSWideValue, expandFlexProperty; `substitutionFunctionArguments` (stylesheet.go:1010) already knows if() and --f(). With `flex` the whole shorthand is unset.
4. (Master is wrong too, by another amount: r1d has 0 broken.) Orthogonal item in an auto-height row flexbox, percentage height or limit (`writing-mode:vertical-rl;height:90px;max-height:5%`, viewport 600): Chrome 30, master 4.5, ours 90. flex_layout.go buildItemConstraintSpace.
5. Unknown units (`flex:0 0 4foo`, `100xp`, `1fr`) accepted; Chrome and master (in `flex`) drop them. In width/height/flex-basis master accepted them too. Fix: drop `isUntypedDimension` in parseSizingLonghand; all Blink length units are typed now. It is also used by consumeLengthOrPercentText (style.go), not checked there.
- Also a regression, found while measuring: vertical child `height:90px;max-height:stretch` in `float:left;min-height:50px`: Chrome and master 90, ours 50 (3 cases on r1e). Same root as finding 9.

Wrong on master too:
6. flex_layout.go:1659 and :3576 pass 0 as the orthogonal fallback (`min-height:stretch` on a vertical item in an auto-height column: Chrome 600, ours 10).
7. Grid ratio item with height limits (`grid:60px/80px`, `aspect-ratio:2;min-height:stretch`: Chrome 120x60, master 80x40, ours 80x60).
8. gridItemDependsOnRows (grid_track_sizing_algorithm.go:1309) leaves out ratio items.
9. Vertical child `height:stretch` in an auto-height block with `min-height:100px`: Chrome 600, master 10, ours 100. computeOrthogonalAvailableBlock (block_layout.go:3603) uses min-height alone as the size; Blink's SetOrthogonalFallbackInlineSize (space_utils.cc:32-80 @ feb46ee808abee961e9321277b70b55697d3f8ad) starts from LayoutUnit::Max, so min-height alone leaves the viewport size.
10. Unitless quirk for sizes in quirks mode.

Idea for 4 and 6, untried: Blink's SetPercentageResolutionSize applies the orthogonal fallback as SetAvailableSize does (constraint_space_builder.h:113-126 @ feb46ee8...); ours (constraint_space.go:501) does not. Two things to mind: grid_subtree.go:409 undoes the fallback for the available size only, and table_layout.go (lane 2's file) uses the same builder. Blink's fallback is also limited by the parent's height and max-height; `orthogonalFallbackSize` is the plain viewport.

## Left, in order
1. RED tests with Chrome's numbers (stretch_length_test.go, sizing_keywords_test.go), then the fixes for 1-5, the r1e case and 6. 7, 8, 10: fix or list as follow-ups in the PR.
2. Compare all pages again (36 older, w-*, sb, r1a r1c r1d r1e r1f r1g sb2), unit tests of pkg/css, layout, geometry, js, build, vet.
3. Fetch; rebase if master moved; if #873 is in, check `<col style="width:stretch"><col style="width:120px">` in a 200px table again (first column 80).
4. Gate the 25 sections on the new head, update the PR body (counts, follow-ups), review round 2, report. The orchestrator's task said this lane does not merge.

## Checked / not checked
- On f10cccd6a: gate on 25 sections exit 0 (~/lane-scratch/lou1351/gate1/{a,b,c,d}); only new failures fit-content-length-percentage-001..016, which Chrome fails too. Unit tests of layout, css, geometry, js, vet and build passed. 36 older pages: 93748 same, 10540 fixed, 0 broken, 41882 wrong on both.
- New pages on f10cccd6a against Chrome (same/fixed/BROKEN/wrong on both), r1a r1e r1c r1g after correcting the generator: r1a 3647/317/20/96, r1d 700/164/0/480, r1e 898/178/3/601, r1f 512/50/0/58, r1c 335/204/53/188, r1g 245/42/37/66, sb2 1853/0/20/437.
- Not checked: any fix; `--f(,)`, `if(`, `if(foo)` as syntax errors; flexboxes with max-height around orthogonal items.

## Scratch (nothing of value elsewhere)
- ~/lane-scratch/lou1351/cmp: pages, Chrome results, runners (master.test, mine.test and r0.test = f10cccd6a). ~/lane-scratch/lou1351/r1/gen4.py and gen5.py make the new pages; gen/gen.py the older ones; wptsub/sub.py the per-subtest check; b159 the Blink sources (length_utils.cc is in ~/lane-scratch/plan-2026-12-22/b159/third_party/blink/renderer/core/layout/).
- Kit: `C=~/.claude/ticket-LOU-1568/compare; O=~/lane-scratch/lou1351/cmp`; `$C/build.sh $PWD . $O mine`; `JOBS=6 $C/run.sh $PWD $O "master mine" "PAGE..."`; `python3 -I $C/cmp.py $O master mine PAGE...`; Chrome: `CHROME=/home/ubuntu/lane-scratch/plan-2026-12-22/chrome159.sh $C/chrome.sh $O PAGE...` (sb and sb2: leave CHROME unset, visible scrollbars).
- `link_issue` for LOU-1351 fails (project not tracked in T3).

---
# Earlier notes

- Worktree /home/ubuntu/.t3/worktrees/louis14/t3-c2fd5b16-c9c02b47a1376b4e, branch feat/LOU-1351-stretch-length, base c603e16455b591b1922efa2d5f96cd6c4cf37fbe
- Brief: ~/lane-scratch/plan-2026-12-22/drafts/LOU-1351.md. Blink 159 sources: ~/lane-scratch/lou1351/b159
- Plan of type sent to c2821784 on 2026-12-27; question open: field ConstraintSpace.IgnoreMarginsForStretch + removal of css.IsFitContentFunction, ParseFitContentArg, FitContentArgHasPercent, layout.ResolveFitContentInlineSize
- Design: style text `stretch`; -moz-*, -webkit-stretch, fit-content(fn) dropped at parse time
- Compare: ~/lane-scratch/lou1351/cmp (master runner built)

## Orchestrator's answer (2026-12-27): YES to both exported-name questions
Add ConstraintSpace.IgnoreMarginsForStretch; remove css.IsFitContentFunction, css.ParseFitContentArg, css.FitContentArgHasPercent, layout.ResolveFitContentInlineSize. Conditions:
1. Field mirrors Blink LogicalBoxSides (4 bools: inline-start/end, block-start/end); type placed where Blink's source location maps; part of whatever compares spaces for layout reuse.
2. Rewritten tests keep inputs, assert Chrome's measured result (fit-content(...) size dropped, earlier valid declaration stays). Truncation to 1/64: keep an assertion if any path still resolves such a length, else say so in the commit.
3. Grid track fit-content() unchanged; a test shows it.
4. PR lists WPT tests that pass here and fail in Chrome and may stop passing: css-sizing/fit-content-length-percentage-001..016, -abspos-001, -box-sizing-001, -contribution-margins-001, -margins-001 (use the gate's real list).
5. By hand: css-sizing/border-box-and-max-content-003 (Chrome PASSES, must keep passing); css-tables/fixed-layout-2 (Chrome passes 18 of 20 subtests; none of the 18 may be lost). Any Chrome-passing test lost = STOP, tell orchestrator.
6. Read and cite FlexBasis::ParseSingleValue (longhands_custom.cc @ feb46ee8).
7. Specified and computed text of -webkit-fill-available, -webkit-fit-content etc. as Chrome gives them (measure).
8. PR lists WPT corpus tests using -moz-available, -moz-*-content, -webkit-stretch with their Chrome results.

## Design decided (2026-12-27, before RED)
- css: sizing longhands go in longhandValueParsers (parse = Chrome's keyword list, text kept incl. -webkit- prefix; computed = unprefixed); remove normalizeVendorPrefixedValue; fix longhandGrammars width-row keywords + function rule. Computed text: -webkit-fill-available->stretch, -webkit-*-content->plain.
- layout: one stretch resolver per axis; one field IgnoreMarginsForStretch used both for Blink's rule and by parents that already took margins off available size.
- 6 extra compare pages s-block s-table s-repl s-quirk s-kw s-basis (gen/gen.py); master right/wrong total 4606/6138.
- RED cases: ~/lane-scratch/lou1351/red/ (cases.txt -> chrome numbers -> Go table)
- Follow-up (existing, not mine): grid track fit-content(<percentage>) is not supported (style.go:10309, GridTrack.FitContentMax px only); Chrome 66.65625 for 66.67% of 100
- RED committed d5d3c5edf (2026-12-27); next: implementation
- Orchestrator (2026-12-27) YES: remove exactly the 7 rows (flex-basis,width,height,min/max-*) of mixedKeywordTypes in pkg/js/computed_style_property_map_test.go, in the implementation commit; test only; all 7 must still be asserted CSSKeywordValue incl. stretch/-webkit-fill-available; name in PR as removed known difference; if one still gives CSSStyleValue find out why + tell orchestrator
- CSS part written (longhands_custom.go parseSizingLonghand etc.); layout next

## 2026-12-27 state
- Implementation f10cccd6a. Gate on it (25 sections, 4 parts): all exit 0, output ~/lane-scratch/lou1351/gate1; only new failures fit-content-length-percentage-001..016 (Chrome fails them)
- 36-page comparison: same 93748, fixed 10540, broken 0, still bad 41882. WPT keyword tests as static pages (wptsub/): none lost. fixed-layout-2: none lost
- PR #874 opened 2026-12-27, head f10cccd6a. Next, /code-review high (max 3 rounds), final report to the orchestrator. NO merge
