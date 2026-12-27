# LOU-1520 + LOU-1521 (lane 2) - STOPPED at a clean point 2026-12-27 on Ian's instruction (via orchestrator thread <id>)

## State
- Branch `fix/LOU-1520-column-width-is-a-maximum`, worktree /home/ubuntu/.t3/worktrees/louis14/t3-e772f9ca-352d948c3d453742 (clean).
- Head `870b1c8f0ca47b0bff154c172c12727424dcab81`, pushed. Merge-base with origin/master `438e369a1ac0bead16aa7890f1d99fc381f9065e` (not rebased; master has since gained PR #871 at c603e1645, no shared files).
- PR https://github.com/iansmith/louis14/pull/873, open, mergeable. DO NOT MERGE without the orchestrator's or Ian's word. Body source: ~/lane-scratch/lou1520/pr.md (in sync with GitHub).
- 7 commits, all this ticket's: 5f5fb25f5, e5907fc31 (RED), 1f2426df7 (impl), 0b7886a00 (RED), d9dbf345d (impl: mergeable columns, scrollbars), c3fe49833 (RED), 870b1c8f0 (impl: negative calc(), percentage-only math).

## Done
Port of Blink's CreateColumn / CreateCellInlineConstraint / InlineSizesFromStyle / Encompass, mergeable columns, orthogonal-cell cache field, scrollbars inside a cell's sizes. What changed and why: PR text.

## Checks, by SHA
- 870b1c8f0: gate 3 PASS, exit 0 (css-tables 2->3, css2 5->5, css-sizing 3->3, css-writing-modes 2->4; the 3 new failures are ones Chrome fails, explained in the PR). Build + `go vet ./pkg/layout` + table tests before the commit. /code-review high round 3 finished (findings below).
- The same code just before the commit (only a test comment changed after): unit tests of the touched packages (tools/ut.sh) rc=0; all five comparison sets, numbers as in the PR.
- d9dbf345d: gate 2 PASS, review round 2. 1f2426df7: gate 1 PASS, review round 1.
- NOT run: css-flexbox, css-grid, css-overflow (the scrollbar fix touches only table files), full corpus, anything on a rebased head.

## Review round 3 (the last round the brief allows; NOTHING of it is fixed)
The review marks 1-4 as wrong on the merge-base too, so not regressions.
1. table_layout.go:1804, :1865: cell padding `calc(10px + 5%)` is dropped when a column is measured (review: column 16px, cell drawn 21.6px). Proposed: percentage base 0. Not checked by me, no Chrome number.
2. table_layout.go:1775 cellFixedLength: a literal negative (`max-width:-10px`, `width:-10px`) counts as 0; Chrome drops it as invalid. Proposed: not-ok for a negative that is not a math function, or drop it in the CSS parser (another lane's files). Not checked in Chrome by me.
3. table_layout_utils.go:146 calcPercentWithZeroPixels: a non-linear calc() such as `calc(min(20%,30%) + 0px)` is read as a percentage. Checked by me: Chrome 159 150/150, ours 60/240 in a 300px table. Proposed: reject min()/max()/clamp()/abs()/sign() inside.
4. table_layout.go:1501 buildRow: colspan is not limited to 1000; a huge one exhausts memory. Known since round 2, left out as another ticket's work.
5. Nit: DistributeColspanCellToColumnsFixed loses its `hasSize` parameter. The orchestrator approved it beforehand.

## Left, in order
1. Orchestrator / Ian decides: merge as is with 1-4 as follow-up tickets, or fix 1-3 here first (RED test first, Chrome 159's numbers, /simplify, then gate again).
2. If LOU-1351 merged before #873: rebase on origin/master, add a test for `<col style="width:stretch">` expecting 80, gate again, /code-review again.
3. Clean up (see Scratch).

## Two points for LOU-1523
1. One comparison case is worse than master: a 300px table, 5px border spacing, spanning cell `width:10%` over a mergeable column: Chrome 30, master 30, branch 28. Blink skips the border spacing beside a mergeable column (DistributeColspanCellToColumnsAuto, table_layout_utils.cc:1024-1034 @ feb46ee8) and also takes it off the table. Port both parts together.
2. A spanning cell's own width leaves out the inner border spacing: Chrome 290, ours 285 (Layout sums colWidths only).
(Also there: tables with no columns or no cells, percentage tables.)

## Other follow-ups (no tickets filed)
- LOU-1351: `stretch` / `-webkit-fill-available` on a <col> (Chrome 80, master 80, branch 184); `-moz-fit-content` (31 cases).
- Heights of rows and cells: `calc(50%)` not read as a percentage, min()/max() with a percentage read as a length (table_layout.go specifiedBlockSize ~:1602, computeRows ~:2285, :471).
- `max-width: calc(10% * sign(1em))` ignored (Chrome reads 10%); `CALC(...)` in capitals not recognised by css.IsMathFunction.
- `<col width="-10">` in a fixed table (Chrome ignores it); quirks `nowrap`; cell laid out at its own min/max-width; orthogonal cell with its own width; visibility:collapse on columns; block_layout.go's limit on a horizontal box in a vertical cell.

## Scratch (~/lane-scratch/lou1520, 610 MB, all regenerable; nothing in it is unfinished work)
- tools/ut.sh (run from the worktree root), tools/all.sh, tools/mrg.sh (comparisons, table.tsv per set); red/m.py + red/run.sh <worktree> (cases measured in Chrome 159, then run on our tree); headsrc/ov.json (overlay with the sources of d9dbf345d, for RED checks); b159/ Blink sources @ feb46ee8; gate1..3 and their logs.
- base/ is a detached git worktree at 438e369a1 that the comparisons use. At the end: `git worktree remove --force ~/lane-scratch/lou1520/base`, then delete the folder.
