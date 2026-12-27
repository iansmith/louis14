# Ticket closing results (master de13d8c9)

| Ticket | Result | Checked / why |
|---|---|---|
| LOU-1089 | closed | PR #615 merged, body covers ticket |
| LOU-1087 | closed | PR #613 merged; scrollbar-color-dynamic-8 passes |
| LOU-1086 | closed | PR #612 merged; test passes |
| LOU-1085 | closed | PR #611 merged; test passes |
| LOU-1084 | closed | PR #609 merged, all four items |
| LOU-1083 | closed | PR #610 merged; 3 tests pass |
| LOU-1082 | closed | PR #607 merged, body covers ticket |
| LOU-1081 | closed | PR #600 merged, items a-c |
| LOU-1080 | closed | PR #596 merged; 3 tests pass |
| LOU-1079 | closed | PR #590 merged; 3 tests pass |
| LOU-1065 | closed | PR #715 merged; covers dir-less bdi |
| LOU-1056 | closed | PRs #710, #723; matcher_test row; recorded probe |
| LOU-1019 | closed | ruby_utils.go uses used fonts at all three sites (LOU-1179, #697/#698) |
| LOU-1008 | left open | Only the dilation (LOU-1053) is done. Ticket also asks real glyph-outline intercepts and clip-out for every style; code still uses advance widths (glyphExtent) and splits the line into segments |
| LOU-966 | closed | LOU-1126/1127/1203 PRs merged; system fallback and mark font in code |
| LOU-886 | closed | recorded probe: scrollWidth 3000 |
| LOU-881 | closed | PR #594 merged; test passes |
| LOU-875 | closed | PR #597 merged; test passes |
| LOU-867 | closed | PR #610; test passes |
| LOU-842 | left open | #721 made initial work for inherited properties, but font-variant-emoji, font-variation-settings and font-language-override still have no cssProperties entry, and nonDefaultInitialValues is not derived from that table, both asked by the ticket |
| LOU-812 | closed | after-pass gone, rules sorted in cascade, unit test; recorded probe |
| LOU-803 | closed | PR #418 merged; test passes |
| LOU-797 | closed | PR #415 merged; test passes |
| LOU-789 | closed | PR #416 merged |
| LOU-745 | closed | test passes; RowBaselineTabulator on master |
| LOU-741 | closed | test passes (LOU-1222) |
| LOU-737 | closed | PR #586 merged; listed tests pass |
| LOU-723 | closed | both tests pass |
| LOU-722 | closed | three tests pass |
| LOU-721 | left open | Behaviour is done (#708), but the ticket's comments ask to delete the forEachLineItemResult stand-in and it is still in pkg/layout/inline_layout.go |
| LOU-707 | closed | five listed tests pass |
| LOU-693 | closed | support files present; both tests pass |
| LOU-659 | closed | PR #670 merged; XMLSerializer on master; test passes |
| LOU-636 | left open | element listeners done (LOU-887; rest in LOU-896), but the single attributeChanged funnel is not: pkg/js still writes node.Attributes directly at many sites, and LOU-896 does not cover it |
| LOU-608 | left open | test passes in the sweep, but the ticket asks to identify and remove the leaked state; not shown (LOU-716 is about another test) |
| LOU-580 | closed | both tests pass |
| LOU-576 | left open | fragment keeps its shape result (#650), but paint uses it only for font runs, has the rasterizer shape again, and reshapes partial/transformed text |
| LOU-557 | closed | test passes |
| LOU-553 | closed | test passes; rest tracked in LOU-1206 |
| LOU-523 | left open | style features done (LOU-565); the per-face features the ticket asks for in layout are still missing (LOU-1220, open) |
| LOU-518 | closed | fallback iterator on master; PR #650 |
| LOU-464 | closed | USE_TYPO_METRICS honoured in mazarin; recorded probe 18px |
| LOU-459 | closed | style_adjuster.go blockifies; LOU-566; recorded probe |
| LOU-445 | closed | PR #264 merged |
| LOU-442 | closed | recorded run passes |
| LOU-420 | closed | 204be109 on master; unit test present |
| LOU-419 | closed | 1eab64c0, f465f17b on master; unit tests present |
| LOU-413 | left open | bug is fixed (recorded probe; replaced-content-spanner-auto-width passes and covers it), but the "Done" list asks for a canvas unit test and none is in pkg/layout |
| LOU-407 | closed | recorded probe (inline-block = column width, 92px in a different setup from the ticket's 10px repro); 009/010 pass |
| LOU-399 | closed | PR #237 merged (plus #205 half); named tests pass |
| LOU-398 | closed | guard and its test gone; column-height-022 passes |
| LOU-397 | closed | defer gate gone; listed nested tests pass |
| LOU-380 | closed | twelve listed tests pass |
| LOU-371 | left open | recorded "no inline copies left" is wrong: `previous != nil && !previous.IsBreakBefore` (fragmentation_utils.go:930) and the same test at :338 and multicol_layout.go:426 are still inline |
| LOU-366 | closed | PR #164 merged; named tests pass, including multicol-rule-stacking-001 |
| LOU-362 | closed | LOU-565; test passes |
| LOU-361 | closed | recorded probe |
| LOU-360 | closed | three tests pass |
| LOU-357 | closed | recorded run passes |
| LOU-355 | closed | PR #155 merged; three tests pass |
| LOU-350 | closed | three target-text tests pass |
| LOU-348 | closed | PR #154 merged; test passes; CSSTest italic font present |
| LOU-343 | closed | mask-opacity-1d passes |
| LOU-342 | closed | inset-018/-021/-023 pass |
| LOU-341 | closed | four tests pass in the full sweep; font registry is built per document (comment's isolation concern) |
| LOU-339 | closed | seven box-shadow tests pass |
| LOU-336 | closed | backdrop-filter-clip-rect-2 passes |
| LOU-334 | closed | test asserts premultiplied result; recorded run passes |
| LOU-331 | closed | height-006 passes |
| LOU-324 | closed | flexbox-align-self-vert-004 passes |
| LOU-321 | closed | height-002/-003 pass |
| LOU-319 | closed | four marker tests pass |
| LOU-318 | closed | content-012 and -008 pass |
| LOU-315 | closed | PRs #125-#129 merged; listed tests pass; content-007/-009/-011 tentative not in corpus (Chrome fails them, per LOU-318) |
