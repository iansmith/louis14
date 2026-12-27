# Follow-ups noticed during LOU-1492 (none fixed in PR #829; Chrome = 159)

## From the review rounds, with pages
1. Ratio multicol with a spanner (multicol_layout.go). `aspect-ratio:1;width:10px;columns:2;column-gap:0`, child `height:40px;column-span:all`: louis14 10x10, Chrome 10x40.
2. Cloned edges of a broken border-box ratio child. Parent `columns:8;column-gap:0;column-fill:auto;height:20px;width:400px`, child `aspect-ratio:1;width:40px;padding:2px;box-sizing:border-box;box-decoration-break:clone`: louis14 20,20,8, Chrome 20,20. width 30: 20,14 / Chrome 20,10. width 50: 20,20,18 / Chrome 20,20,10. `height:40px` without a ratio does the same.
3. overflow-x:hidden with overflow-y:clip (css/style.go GetOverflowY). `aspect-ratio:1;width:5px;overflow-x:hidden;overflow-y:clip` around 20x30: louis14 5x5, Chrome 5x30. Mirrored `height:5px;overflow-x:clip;overflow-y:hidden`: Chrome 20x5.
4. EffectiveContainment (css/style.go, css/contain.go, contain_utils.go:23 sizeContainedIntrinsicBlockSize): container-type and content-visibility:hidden apply no size containment in general. Goes with it: `automaticMinContainedSize` duplicates `css.isEligibleForSizeContainment` and the contain-intrinsic lookup of length_utils.go (review round 3, finding 7).
5. Border-box max-height of a broken box without a ratio. `width:5px;box-sizing:border-box;padding:2px 1px;max-height:30px`, 50px content, 3 columns 20px high: louis14 20|12|0, Chrome 20|10|0; with `box-decoration-break:clone` 20|14|0, Chrome 20|10|0. Also `max-height:min-content` there.

## Measured, wrong before too
6. Orthogonal flex items: `flex:0 0 10%` vertical-lr item in a column with `max-height:100px`: louis14 60, Chrome 10. `flex:0 0 auto;height:10%`: louis14 0 or 150, Chrome 60. `flex:none;height:50%` in an indefinite column: louis14 0, Chrome 30. Root: SetPercentageResolutionSize (constraint_space.go; Blink constraint_space_builder.h:85-126 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
7. Grid item `aspect-ratio:auto 1;margin:3px` in `grid-template:12px/60px`: louis14 60x60, Chrome 54x54. Not looked into.
8. Ratio grid item with `max-width:max-content` in a 50px/100px area: Chrome 50x50 (transfers from the implicitly stretched block size).
9. Ratio grid item `width:min-content` around `<i style="width:50%">` in an auto grid: louis14 0x30, Chrome 30x30.
10. `width:fit-content(<length>)` is accepted by louis14, invalid in Chrome 159.
11. Row flex item with a width and `max-height:min-content`: louis14 5x100, Chrome 5x5.
12. Column flex item: `min-height:min-content` in the main axis is not the ratio's.
13. max-height not transferred to a stretching inline size (LOU-827).
14. Flex and table boxes never break inside: Chrome 20|20|10, louis14 50 in one.
15. Sparse grid placement puts an auto item after a column-locked one on row 1; auto-repeat with an indefinite height ignores min/max; percentages inside minmax() are not parsed.
16. Ratio tables (table_layout.go), vertical border-box multicol with padding (multicol_layout.go): see the PR's table.
17. The 43 of the 1,764 pages without a ratio (floats, end margins).

## Read, not measured
18. `justify-items:start;aspect-ratio:1;max-width:20px` in a 100x50 area: traced as 20x50, Blink's code gives 20x20.
19. ComputeBlockSizeForFragment (length_utils.go:30) could return a parent-fixed size itself; block_layout.go:506 and :2271, table_layout.go:1054 could drop their checks.
20. The keyword max-block workaround in resolveInitialBorderBoxBlockSize is probably removable.
21. Three copies of the contain-intrinsic axis mapping (length_utils.go:704, :719, grid_layout.go:543).
