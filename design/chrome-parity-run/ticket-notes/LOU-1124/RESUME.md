# LOU-1124 resume notes (lane 1, orchestrator thread <id>)
PR #848, branch feat/LOU-1124-fallback-rows, head 8cb013f14, merge-base 7d2326611 (baseline-7d232661). Worktree /home/ubuntu/.t3/worktrees/louis14/t3-02a2604f-357f9dcee8c9f2d4. Do NOT merge.
State 2026-12-27: gate PASS on 18 sections; page sets 5,843 -> 8,928 of 14,491 (worse: mix1 20, 32 = LOU-1481).
Review rounds: 3 of 3 used. Round 3 found a real regression; order was: do not fix, report, orchestrator re-plans.
Regressions left (details in the PR body, "Known defects"):
1. bidi.go placeInlineBoxTags: min/max of the places of an empty box spans foreign text (since 0c976d667). round3/round3-proto1.diff fixes all 64 pages, 0 worse in every set (not reviewed, no unit test yet).
2. visualRuns misses the margin when an edge-less empty box stays outside its parent (on head since c5beeb03a; ruby only in my sets). round3/round3-proto2-unfinished.diff fixes all, but 3 ordinary pages get worse than master: hand92 #643, hand30 #267, #339. Not a solution yet.
Page sets: ~/lane-scratch/lou1124/fuzz (raw/*.json = Chrome 159; run7.sh <label> <tree> raw/<set>). New sets hand27, 30, 31, 33; sources also in round3/.
PR text: pr.md here = GitHub.

## 2026-12-27 16:50 - re-plan done, before review round 4
- Head f9a701a54 (1164c8fe2 RED, f9a701a54 impl), merge-base 71d6dfe65. Reorder works on Blink's items; placeInlineBoxEdges and its call in layoutInlineChildren deleted (approved).
- Gate, 18 sections: exit 0 (~/lane-scratch/lou1124/gate-f9a701a54). Page sets master/8cb013f14/head: 5843/8928/9126 of 14491; new 5044: 2342/4119/4755 (+ hand32 2/2). Worse than master: only mix1 #20, #32. Worse than 8cb013f14: none.
- Script pages 26,28,28,28,22 / Latin 30; decorations 84 of 112, none newly wrong; cost in the PR.
- PR text updated. Next: /code-review high 848 (round 4), then the final report. Do not merge.

## 2026-12-27 - round 4 done, work finished, NOT merged
- /code-review high 848 on f9a701a54: no defect in the new reorder, no new regression. Named: LOU-1481 brackets (excepted); two defects identical on master, checked against Chrome 159 (text-decoration-inset left end on rtl inline boxes, inline_decorating_box.go; unequal atomic margins in rtl ruby, inline_layout_ruby.go); one nit read only (bold fallback file missing). Last three are in the PR's follow-ups. No code change after the review.
- PR text updated. Render binaries of ~/lane-scratch/lou1124/m71 removed (rebuild to compare again); page sets and Chrome results kept in fuzz/.
- Next: the orchestrator decides on the merge.
