# LOU-1434 (PR 1 of LOU-692, subgrid): resume note, 2026-12-24

- PR: https://github.com/iansmith/louis14/pull/776 (open, mergeable, not merged; the implementing agent never merges)
- Branch: `refactor/LOU-1434-grid-sizing-tree`, pushed
- Head: `0fd28266d6260e8e5b582ed1220a3f01cab93d94`
- Merge-base: `51e28a52d2148bba0b8f00484b9c7945a788fca3` (= origin/master when written)
- Worktree: `/home/ubuntu/.t3/worktrees/louis14/t3-bc1fff3f-b0fbd1b9a5299c91` (clean)
- Plan: `~/.claude/ticket-LOU-692/PLAN.md`

## Done
All of PR 1. Commits: `aede35ab` pinned geometry, `1b455eaa` restructuring, `9b128e3a` RED for the
review finding, `0fd28266` its fix. `/simplify` was run before the restructuring and before the fix.

## Red
Nothing. `go build ./...`, `go vet ./pkg/layout` and all of `go test ./pkg/layout` pass at the head.

## Results
- Gate at the head, exit 0 (two gates): failures merge-base/branch css-grid 7/7, css-align 0/0,
  css-sizing 6/6, css-multicol 5/5, css-break 0/0, css-contain 2/2. Per-test log lines, diff numbers
  included, identical to `scratch/baseline-51e28a52` apart from times.
- No test newly passes: `subgrid/item-percentage-height-001.html` stays failing until PR 2.
- Differential sweeps, merge-base against fixed code: 3,840 fragmented grids and 12,000 random grids, 0 differ.
- Benchmark (6 deep, medians, before -> after, at `1b455eaa`; not repeated after the fix, which adds
  two subtractions): parallel 16.91 -> 16.96 ms, 53,493 -> 53,790 allocs;
  orthogonal 90.5 -> 91.1 ms, 300,417 -> 300,969 allocs.
- `/code-review high`: round 1 one real finding (stored gutter moved rows of fragmented grids), fixed;
  round 2 at the head: no findings. CodeRabbit had posted nothing; no CI checks on the PR.

## Next steps
1. Orchestrator: look once for a CodeRabbit review, then merge #776 with `gh pr merge --merge`.
   If master has moved in grid or shared layout files, rebase and re-gate the six sections first.
2. PR 2 (LOU-692): cut `feat/LOU-692-subgrid` from master after the merge and follow PLAN.md.
   `pkg/css/style.go` is reserved for it (three conditions), plus the new
   `pkg/css/computed_grid_track_list.go`. Span for auto/auto is 1 (Chrome 159), not css-grid-2's; say
   so in the test comment.

## For other tickets (not filed by this agent)
1. `placeMainGaps` (pkg/layout/grid_layout.go) compares a gap's start with the fragmentainer's end
   exactly in float64, so rounding decides whether the gap is dropped. Repro: columns of 100px
   (column-fill:auto), grid height 410px, align-content:space-between, rows repeat(4,100px).
   Chrome 159 starts the rows in columns 1,2,3,4; louis14 in 1,3,5,6. Fixing it changes the two
   "inexact distributed gutter" cases in grid_sizing_tree_test.go.
2. Collapsed auto-fit tracks keep their gutter in track offsets and span sizes; Blink makes no set for them.
3. A grid with `contain:size; contain-intrinsic-size:150px 120px` got height 0 (width 150 applied). Not investigated.
4. The column-stretch loop in pkg/layout/multicol_layout.go (about :1948) never ends for
   `<div style="columns:3"><div style="position:relative"><div style="height:22px"></div><div style="break-before:column;height:22px"></div><div style="position:absolute;inset:0;overflow:auto"></div></div></div>`.
   Same at the merge-base. The review reports Chrome 159 did not finish it in 40 s either.

## Differences from PLAN.md
- A tree node does not hold its algorithm (it would be unused until PR 2).
- Baselines stay in the layout data, as in Blink 159's GridLayoutData.
- `gridTrackGeometry` keeps its name: it is in an exported signature. PR 2 can rename it to `gridLayoutData`.

## Open questions
- `link_issue` for LOU-1434 failed (T3 looked for it on GitHub), so the ticket is not linked to the thread.
