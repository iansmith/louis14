# LOU-1571 (lane 4) — resume
Worktree /home/ubuntu/.t3/worktrees/louis14/t3-12a050a9-49e73361166a9897, branch fix/LOU-1571-rounded-text-ascent.
Commits: d5f448ba6 RED, c6eef9c3d fix. Pushed. Base c1a2a722c.
Gate: `bash ~/lane-scratch/lou1571/gate.sh ~/lane-scratch/lou1571/gate` (results in that dir, `exits`). Don't edit the tree while it runs.
Next: PR (link in T3), /code-review high (max 3 rounds), report to thread c2821784-..., then LOU-1545.
Left, to list in PR: verticalBaselineXOffset + FixedAscentAndDescent (no override; lane 3), svg_text_painter.go:75 (unrounded),
glyph_blur_context.go:64 (ink bound only), render.go emphasis fallback (LOU-1554/PR 2), drawTextSmallCaps smallShift (small caps
sit below Chrome's: rows 17-24 vs 13-21 at 12px), decoration formulas (auto underline gap, under, line-through 0.65*ascent).

## 2026-12-27, after review round 1 (supersedes any "Next" above)
- PR #831 open, head c6eef9c3d, wide gate passed. Review round 1: 2 findings, both confirmed in Chrome 159 as regressions of this PR in fonts with ascent/descent-override (upright vertical text, horizontal emphasis marks). DO NOT MERGE before fixed.
- Fix: registry parameter through EmHeight*/FixedAscentAndDescent/verticalBaselineXOffset. Vertical emphasis marks use nil (Chrome places them independently of overrides). Generator ~/lane-scratch/lou1571/mkfix.py, results fix/, comparison gen3.py + run3.sh.
- Waiting for the orchestrator's yes for layout/ruby_utils.go and render/shape_result_bloberizer.go (lane 3's files). Then: RED commit, fix commit, gate.sh, review round 2 (of 3), remove the regression note from the PR text (pr.md).

## 2026-12-27, later (supersedes)
- Permission given for ruby_utils.go, shape_result_bloberizer.go, measure.go. Commits 83dbc091c + e73da11d1 RED, f52137c52 fix, pushed. Also fixed emphasisMarkOutsetsFromLine's nil registry (needed: tight lines got worse without it).
- Gate 2 on f52137c52: `gate.sh ~/lane-scratch/lou1571/gate2` (see `exits`). Then: fill GATEPLACE in ~/lane-scratch/lou1571/pr.md, `gh pr edit 831 --body-file`, review round 2 of 3, report to c2821784-..., go on with LOU-1545.
- Comparisons: r75.txt, r80.txt, r4.txt (96 cases): none worse than master.

## 2026-12-27, after review round 2 (supersedes)
- Round 2 found 3 regressions (glyph ink outside the box: filters, 0/0 sideways text, skip-ink). RED 851eba7a8, fix f7c6fb43a, pushed (final head unless round 3 finds a blocker).
- Gate 3 on f7c6fb43a: `gate.sh ~/lane-scratch/lou1571/gate3` (see `exits`). Then: put head in pr.md (GATEHEAD), `gh pr edit 831 --body-file`, report to c2821784-..., LOU-1545.
- Review round 3 (last) runs during the gate. Glyph-ink comparison: r2/run2.sh, 120 cases, all exact.

- Gate 3 passed at f7c6fb43a, round 3 no blocker, PR text updated. A is done; waiting for the orchestrator's merge. Now LOU-1545.
