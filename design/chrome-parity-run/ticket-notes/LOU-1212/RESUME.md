# LOU-1212 / PR #798: ready, not merged (2026-12-26)
Head a0a27461 (pushed), merge-base 01ac8423. Gate PASS (gate-a0a27461). Review: 1 round under the last plan.
Comparison: 15,456 cases, equal to Chrome 4,981 -> 11,964, 24 regressions (table-final.tsv; table-b66f51d8.tsv is the head before the max-width fix).
Interior columns no cell reaches: 6,480 cases, 1,862 -> 5,736, 6 regressions (cmp_gen_gap.py, table-gap-final.tsv).
trial-colspan-spacing.diff: adding the inner spacing to a spanning cell's width clears those 6 and gives 12,224 in the main set. Not in the PR.
To repeat (16 s): detached worktree of 01ac8423 at <scratch>/base + setup-worktree.sh, then cmp_run.sh <head tree> <scratch>.
cmp_gen_gap.py reads cmp_gen.py and writes <scratch>/gap/gen.py; run both with the current directory at <scratch>.
