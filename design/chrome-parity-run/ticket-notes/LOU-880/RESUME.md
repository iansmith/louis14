# LOU-880 scroll snap — resume notes
Worktree: /home/ubuntu/.t3/worktrees/louis14/t3-fc0a62b6-dca535bb8080222f
Scratch: /home/ubuntu/lane-scratch/lou880 (b159/ = Chrome 159 sources; m/rec.sh NAME re-records a scenario; check.sh = build, vet, tests; gate4.sh NAME = the gate in 4 parallel groups).

PR 1 (#820, element scrollers): merged.

PR 2 (#822, ::column snap areas): open, finished, waits for the orchestrator's merge check. Never merge it yourself.
- Branch feat/LOU-880-column-snap-areas, base ffe76099f, head 0fd5ec0e4 (pushed, tree clean).
- check.sh green, target reftest passes, gate exit 0 on 21 sections, two /code-review high rounds.
- Round 2's two important findings are gaps of the shared @container evaluator (ordinary elements have them too, measured against Chrome 159). Not fixed; listed as a follow-up.

PR 3 (proposed, not started): viewport snapping with window.scrollBy (needs js/engine.go: ask the orchestrator first), then scrollIntoView snapping with scroll-margin / scroll-padding (LOU-1406).

Open decision: Chrome keeps a stale ::column style after a custom property or matching rule changes; louis14 follows the spec (the `missing` pairs in TestScrollSnapColumns).
