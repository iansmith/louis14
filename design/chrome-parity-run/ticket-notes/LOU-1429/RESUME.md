# LOU-1429 state (2026-12-27): DONE, waits for the orchestrator to merge
PR #811, head a79c8b28c3c84e3881d925727ec27b5f7fd1dba7 (pushed, tree clean), merge-base 6b29ea54, MERGEABLE; origin/master not merged in.
Re-plan 2 of 2: only properties Blink marks `interpolable` transition. RED 9b6ef18bb, fix a79c8b28c (interpolableProperties + isInterpolable in pkg/css/animation.go, asked in pkg/css/transition.go).
Gate on a79c8b28c: exit 0, 16 sections, no new failures (logs: ~/lane-scratch/lou1429/gate7).
Review: round 1 of 3 of this re-plan found no bug the PR causes; three older gaps (shorthands/logical names in transition-property, absent old value, baseline-shift/background-position-x keywords in keyframes).
CodeRabbit: silent.
Scratch: ~/lane-scratch/lou1429 (rec.sh = Chrome recording, cmp_probe.sh, targeted.sh, gate.sh, pr.md = published PR body).
