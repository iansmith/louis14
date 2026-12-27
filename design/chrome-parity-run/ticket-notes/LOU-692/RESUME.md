# LOU-692 subgrids (PR 2): resume note, 2026-12-26 (latest state first)

## State, 2026-12-26 about 09:45 UTC

- PR #784, head `387061c3`, merge-base `89275b5d`. Gates PASS (exit 0). Review rounds 1-3 used up. Report sent to the orchestrator.
- Round 3 left two real subgrid bugs and a citation nit. Draft fix, NOT committed: `round3-fixes.patch` (applies to 387061c3 with `git apply`; +45 lines in grid_subtree.go only). Checked: pages v3.txt and v4.txt, unit tests pass, 1,355 random pages: 33 changed, 25 better, 0 worse (`tools/sg/r3cmp.py`).
  1. aspect-ratio: Blink measures a subgrid with an intrinsic geometry (is_intrinsic: no inline size, so no ratio height). Left over: `row-gap:10%` with a ratio height (Chrome mixes two gutters; a 16 high, ours 10).
  2. percentage height + last baseline: height and baseline from one layout.
- Waits for: permission for a fix round, and Ian on the 2^25 px baseline question. The four clamp tests for after #784 and LOU-1480 merge: `clamp-tests.go.txt`.
- Old SHA `60152de8` is now `53852ac0`.
- Next ticket: LOU-1480 (notes in `~/.claude/ticket-LOU-1480/`).

## Findings for other tickets, continued (numbers go on from the list of 18 below)

19. `splitComponentValues` (css_parsing_utils.go:99) and `isIdentPrefix` reject line-name lists without spaces: `subgrid[a]`, `[a]20px[b]`.
20. `calc()` as a repeat count and an unbounded count in `expandRepeatTracks` (style.go about :10052).
21. `container` shorthand not expanded; `content-visibility` unsupported; cascade.go about :4300 compares the raw container-type.
22. Percentage `max-width` on a grid item contributes 0 (Chrome 40/5/2.5).
23. calc() with a percentage on a 0 base: LOU-1461.
24. Contain-intrinsic sizes: LOU-641; merge the block rule with `overrideIntrinsicContentBlockSize` (length_utils.go about :583).
25. Chrome's subgrid min/max cache outlives the min-content pass: LOU-1462.
26. Overflowing content of a nested fixed-size grid is broken over columns; Chrome doesn't break it.
27. Orthogonal item with `aspect-ratio:2` in an auto grid: 0 high, Chrome 400.
28. Stretched orthogonal item over rows that overflow `height:60px`: 60, Chrome 80.
29. `space-evenly` item spanning tracks: 62, Chrome 63.25.
30. Grid row broken over two columns (17 + 17), Chrome keeps it whole (23).
31. slow-seed-10022.html: 110 s on master. hang-seed-51428.html: hangs on master.
32. Sparse auto-placement of an item with a definite column before the cursor: ours same row, Chrome next row (tools/sg/tx.txt).
33. Nested stretched or justify-*:baseline ordinary grids: layouts double per level (50/770/12,290/196,610 at 4/8/12/16).
34. `grid-template-rows:10% minmax(0,50%)`, 100x150 grid: item 0 high, Chrome 75.
35. Column flex container of 10px broken over columns: its 60px item stays whole, Chrome 28/30/2.
36. `orthogonalContributions` has no guard against scrollbars that settle between two measures (read in the code; no page).
37. Round 3, on master too (tools/sg/v3.txt): `max-height:50%` item 26, Chrome 13.5; `min-height:80px;max-height:30px` grid 30, Chrome 80; canvas with `height:50%` in `height:100%` item 20 wide, Chrome 40; quirks `<body style="display:grid">` 24 high, Chrome 584 (the last one measured by the reviewer only).

---

# Older notes

# LOU-692 subgrids (PR 2): resume note, 2026-12-26

Paused at the orchestrator's request (thread <id>; Ian asked to pause).
The older note, with the design and the Blink pass order, is `RESUME-2026-12-24.md`; its "Not written" part is all written now.

## State (updated 2026-12-26, about 06:15 UTC)

- PR #784 open, head `67b2f3df`, merge-base `1902243f`. Both gates PASS, exit 0 on that head.
- `/code-review high` round 1 done: 10 findings. In progress: 1 contain-intrinsic-size on a row subgrid with contain:size (grid_layout.go computeIntrinsicBlockSizeIgnoringChildren); 2 `subgrid[a]` loses names; 3 container-type multi-keyword/`container` shorthand/content-visibility; 4 item in a 0px area keeps its height (grid_layout.go itemAreaSpaceBuilder); 5 calc() repeat count; 6 clamp the repeat count; 7 min/max sizes with % columns in a row subgrid; 10 SHAs missing in grid_item.go, grid_line_resolver.go. Older, only report: 8 = finding 3; 9 = finding 18.
- Next: RED tests, fixes, /simplify, commit, re-gate (6 sections), round 2 (max 3 rounds).

## To say in the PR

- An auto-placed subgrid spans 1 track, as Chrome 159; css-grid-2 differs.
- Three of my own test pages were changed so they don't depend on ordinary-grid bugs: "lines: a parent line name is inherited", "lines: names in a right-to-left subgrid" (now explicit rows), "baselines: a subgrid's item and the subgrid's sibling" (width 210px).
- Chrome quirks kept: `subgrid` on a grid that is no subgrid is a fit-content limit of zero; a subgrid's block contribution has no baseline shim; untranslated auto behaviours and fixed axes for items of an orthogonal subgrid (`hasUntranslatedAutoBehaviors`); under `contain:size` a subgrid's items still count in its block contribution.
- Differs from Blink: the min/max cache lives as long as the sizing tree. Left out: grid lanes, gap decorations, `foo 2`/named spans/implicit tracks before the explicit grid for ordinary grids (LOU-791, LOU-1435), telling subgrids about track changes in fragmentation (Blink doesn't either).
- Known difference, not in my files: an RTL subgrid narrower than its padding puts items too far right (x 58, Chrome 54): `fragment_builder.go` about :1677 clamps the content width at 0 before the RTL conversion. Also P8: 2px against 0 with `justify-items:last baseline`.

- Pages where Chrome saturates: a subgrid's item that asks for baseline alignment and has no shared baseline (its percentage size made it fall back) is 2^25 px off the page in Chrome; ours uses the fallback alignment, as Chrome does in an ordinary grid. For Ian to confirm. Those items were left out of the comparisons.
- Benchmark medians, base vs head: parallel 14.80 / 14.99 ms (51,703 / 51,772 allocs), orthogonal 83.64 / 84.40 ms (295,184 / 295,272).

## Findings for other tickets (ordinary grids, checked against Chrome 159; 6-13 not checked at the merge-base)

1. Auto-placement: items locked to the major axis aren't placed first; items with a definite minor line ignore the sparse cursor.
2. Sub-pixel: thirds of 200/800px are 66.671875/266.671875, Chrome floors to 66.65625/266.65625 (multicol columns too).
3. A grid item's inline margins aren't taken off its stretched width (30px column, margin 3px: 30, Chrome 24) nor its fit-content width (60, Chrome 54).
4. An item spanning tracks spread by justify-/align-content gets an area without the distributed space (60, Chrome 800).
5. `grid-auto-columns: 30px 40px 50px` uses only the first size.
6. A stretched item in a 0px row keeps its content height (10, Chrome 0).
7. A non-stretched orthogonal item in a definite row isn't limited to the row (20, Chrome 10).
8. `align-self:baseline` on an orthogonal item: 20 tall, Chrome 10.
9. Percentages inside `minmax()`/`fit-content()` are dropped by the parser (30, Chrome 34).
10. `grid-template-rows:1fr 71px;height:120px` with an implicit third row: orthogonal item spanning all rows 120, Chrome 122.
11. `columns:3;height:60px;column-fill:auto`, rows `50px min-content 30px`, gap 20px: item in row 3 with 44px content goes to column 3, Chrome keeps it in column 2 at y 20.
12. Last fragment of a 1px-bordered item is 1px tall, Chrome 0.67.
13. `display:grid;height:24px`, stretched orthogonal item with `margin:-3px 0`: 24, Chrome 30.
14. A grid item with an orthogonal child, in a fixed 71px row and an auto column: its column contribution is measured without the row's size (402.5 wide, Chrome 405).
15. Multicol, `columns:3;column-fill:auto;height:60px`, rows gap 20px: beside a monolithic item (overflow:hidden) spanning rows 2-3, an item in row 3 gets no fragment (Chrome also reports it at 0,0 with its size).
16. A percentage height on an item with block margins takes the margins off its basis: `margin:3px 0 5px;border:1px solid;height:50%` in a 40px auto row is 18 tall, Chrome 22.
17. Layout hangs on master too: `hang-seed-11444.html` (grid in `columns:3` of auto height, nested inline-grid with break-inside/break-after items); the stack is in the multicol column loop (multicol_layout.go:1195, :1727).
18. `grid-auto-flow: dense column` is laid out as row flow (`GetGridAutoFlow`, style.go, checks only the prefix).
/simplify items left for tickets: one pipeline for all grids; one line-name resolver for ordinary grids; `calculateSetSpanSize` and distributed space (LOU-1412); `columnContribution` for nested grids is 2^depth.

## Files

Held: as in the start message of PR 2 (in `RESUME-2026-12-24.md`, end). Not mine: `min_max_sizing.go`, `inline_layout.go`, `bidi.go`, `line_*.go`, `fragment_builder.go`, `pkg/render`, `pkg/text`, `pkg/css/{transition,animation,cascade,style_cascade}.go`; in style.go only the three subgrid conditions.
The merge-base binary is `tools/sg/base.test`; its tree is in the session scratchpad (`cmp/mb`), which a reboot may clear.

## 2026-12-26, measure cache on LayoutContext (uncommitted until the next two commits)
Code + tests done: ctx.subgridMeasures scope = one computeSizingBaselines, dropped around layoutItemAtColumns with side effects; min/max memo on the root node (columnContributions). Then: /simplify, RED commit (tests only), implementation commit, rebase onto 664dcd7d, checks, push with lease 60152de8, gates, review round 2, PR body, report.
Numbers (16/28/32/40 levels, subgrid with 20px 20px rows / ordinary in turn): 313e8d54 1790/114686/-/- layouts, 12.2 s at 28; now 425/1832/2637/4895, 0.38 s at 40. Auto rows (min/max doubling): 24.0 s at 40 -> 13 ms.
New ordinary findings: sparse auto-placement of a fixed-column item before the cursor column goes in the same row (Chrome: next row), tools/sg/tx.txt; nested stretched grids with content double per level on master (12 levels 0.3-0.9 s); justify-*:baseline nesting too; hang-seed-51428.html (multicol, hangs on master without subgrid).

## 2026-12-26, final state of #784 (head 87245758, merge-base 89275b5d)
Pushed, gate exit 0 (6 sections), PR body sent (`pr784-body.md` is the current text). Waits only for Ian's answer on the baseline fallback (2^25 px). Round-4 fixes not reviewed again.
Tools: nesting counts `tools/zz_nest_test.go.txt` through `go test -overlay tmp/ov4/o.json -run TestZZNest`; case files v26-v30 in tools/sg.
calc() gap: master defect, `Style.ResolveGap` style.go:10255, `base < 0` should be `base <= 0` (checked with an overlay: v28 calc gap, v29 81/81, v30 grid/flex right). Needs a ticket; then the removed test page "calc gap" can come back.
Next: LOU-1480 on `fix/LOU-1480-fragment-smaller-than-decorations`.
