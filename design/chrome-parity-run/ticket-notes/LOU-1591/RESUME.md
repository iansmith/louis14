# LOU-1591 justification: state (2026-12-27, finished; waiting for the orchestrator's check and merge)

Worktree /home/ubuntu/.t3/worktrees/louis14/t3-6a489af3-533cd7e18f441b3b, branch feat/LOU-1591-justification, pushed,
head 6a994a3d2, merge-base b7dffe4e8. PR https://github.com/iansmith/louis14/pull/843 (never merged by this lane).

## Design
- As Blink: ShapeResultSpacing + ExpansionSetup count the opportunities, ShapeResult.ApplyExpansion puts the space in the
  glyphs of an own copy (shared results are never changed). layout/justification_utils.go is justification_utils.cc.
  Runs in logical order, before the bidi reorder. One fragment per item, no cut pieces.
- Tabs have a shape result (CreateForTabulationCharacters); TabStopInterval removed.
- Ruby: insets are in the texts (ApplyLeftAndRightExpansion). Lines with only empty boxes: placeholder result beside the
  first/last empty box, measured in Chrome 159 (ruby_empty_base_test.go).
- render/spaced_text.go: a cluster has `before` and `after` space. Emphasis marks are centred over advance + expansion.

## Results
- Suites on 6a994a3d2: render 811, layout 1411, text 380, css 959 ok.
- Gate on 6a994a3d2 (~/lane-scratch/lou1591/gate3): 7 sections, exit 0, no new failures, css-text 247 -> 240.
- /code-review high round 1: 5 findings, no code change (see the PR, section Review).
- Khmer font row: can be added (~/lane-scratch/lou1591/khmer/khmer-row.diff); css-text has the same 240 failures with it.

## Other tickets (not filed)
- Static position of an out-of-flow box in a ruby: Chrome the column's end, louis14 its start (rev/k.html).
- Static position after an inline-block ignores its margins (inline_layout.go:1402).
- The rest is in the final report of the thread.
