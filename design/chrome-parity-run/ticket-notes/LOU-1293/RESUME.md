# LOU-1293 / 1227 / 1071 (S4 PR 2)
PR #823, head f13478c7e, merge-base ffe76099f. Gate exit 0 on all 11 sections, the 10 targets fixed, 6 new failures that Chrome has too.
Three review rounds used; the two bugs round 3 left open are fixed (34665c86e RED, f13478c7e fix). No fourth round (orchestrator's decision). Ready to merge; the orchestrator merges.
Not touched, same rounding of negative halves away from zero: pixelSnap, underlineRectTop and the legacy underline, drawUprightClusters, drawTextStr (render.go, text_decoration_info.go).
Fonts: NotoSansBengali Regular and Bold plus two fonts.csv rows are in this worktree's fonts/ (details in the PR); keep them until the PR is merged.
