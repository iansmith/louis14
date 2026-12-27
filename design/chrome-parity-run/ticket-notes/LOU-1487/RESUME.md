# LOU-1487 textarea scroll container (lane T15)
Worktree: /home/ubuntu/.t3/worktrees/louis14/t3-90c847b4-2df2045ba79aca34
Branch: fix/LOU-1487-textarea-scroll-container, merge-base e4ee6add
Scratch: /home/ubuntu/lane-scratch/lou-1487 (chrome159-sb.sh; probe/ = replaced-size matrix; ocm/ = clip-margin and scroll-into-view pages)

## Done (all pushed), head cb3ffcf3
- c7743751 RED, 52ded5d4 fix; 862c0e45 RED (short textarea), cb3ffcf3 fix + replaced-box floor guard test
- Coordinator approved block_layout.go replaced branch + length_utils.go comment. 182 replaced-size rows unchanged vs master.
- overflow-clip-margin: Chrome agrees (scroll/auto/hidden/clip); line 568 left. Say so in PR.
- scrollIntoView(textarea) matches Chrome (by hand, no test: pkg/js held). focus() not scrolling is same on master.

## Now
- Gate on cb3ffcf3 running: logs $SCRATCH/gate-{a,b,c}.log. DO NOT touch the tree until it ends.
## Next
- PR (name LOU-527, Chrome 210x140 original row, textarea 210 vs div 220), link_pull_request, /code-review high (max 3), report to coordinator. Never merge.

## PR #789 open (head cb3ffcf3, gate exit 0). /code-review high round 1 done.
- 1 new finding: default-size textarea with overflow scroll/auto loses room (Blink adds scrollbar thickness to the default size). Needs css/cascade.go (drop UA width/height) + layout/intrinsic_sizing.go: NOT HELD. Waiting on coordinator.
- Prototype: /home/ubuntu/lane-scratch/lou-1487/probe/proto/ (overlay def-proto.json); layout, css, render, js tests ok; WPT not run.
- 5 findings predate the PR (list in the report). PR body updated.

## Coordinator: FIX default size in this PR (2026-12-26)
- Also held: cascade.go case "textarea" width/height lines + comment; intrinsic_sizing.go textarea case + helper.
- Port TextAreaIntrinsic{Inline,Block}Size scrollbar part (layout_box.cc ~167-181, ~227-260 @ a9f50e52, cite feb46ee8 too); base 167x48; RED tests first; list every context that moves (master/branch/Chrome); gComputedStyle must not become auto.
- Gate 12 + css-grid css-align css-tables css-writing-modes css-backgrounds; /code-review rounds 2-3 max; no merge.
- Probe done (197 contexts, ~/lane-scratch/lou-1487/probe: gen.py, ctx-*.txt, cmp3.py, proto/ = held-file fix, proto2/min_max_sizing.go). Shrink-to-fit parent double counts the textarea scrollbar (master too); fix = subtract geom.Scrollbar.InlineSum() in computeMinMaxSizesImpl (min_max_sizing.go, NOT held). REPORTED to coordinator, waiting. Tree unchanged since cb3ffcf3.
- min_max_sizing.go (computeMinMaxSizesImpl, computeMinMaxSizesOfGeometry) granted; min/max probe mm-*.txt: subtract on both replaced paths. RED tests in pkg/layout/textarea_default_size_test.go; next fix.
- Fix committed and pushed: 6cc5759e. Gate (17 sections, 3 parts) running: scratch/gate-6cc5759e-{a,b,c}.log.
- PR body drafted: /home/ubuntu/lane-scratch/lou-1487/pr-body.tmpl.md (@@CTX@@/@@MM@@ from probe/*-table.md, @@GATE@@ after gate). Then /code-review high (rounds 2-3), report.

## Review round 2 (at 6cc5759e): 1 important, waiting for a file grant
- contain:size/inline-size/strict textarea collapses to 6px (confirmed). Also found: object-view-box shrinks a textarea (153x34).
- Prototype (overlay only, tree untouched): ~/lane-scratch/lou-1487/probe/contain/proto.diff; probes contain/ (161 rows), ovb/.
- Needs grant: length_utils.go replacedIntrinsicSize + overrideIntrinsicContentBlockSize, natural_sizing_info.go field,
  intrinsic_sizing.go GetNaturalSizingInfo (one condition). Then RED, fix, /simplify, push, gate, PR body, round 3 (last).

## After round 3 (the last review round) - head 520275f5, pushed
- 9c112801 containment fix; 7dae6f78 grid keeps textarea min/max (round 3 finding 1); gate on 7dae6f78 passed (4 parts).
- c4cad648 RED + 520275f5: clamp before ComputeReplacedSize so aspect-ratio follows the limited side. Not reviewed (3-round limit).
- Gate on 520275f5 vs e4ee6add running: scratch/gate-520275f5-{a,b,c,d}.log. DO NOT touch the tree until it ends.
## Next
- Put the gate line into ~/lane-scratch/lou-1487/pr-body.md (still says 6cc5759e), update PR 789 body, report to coordinator. Never merge.
- Not fixed, report: flex keyword min/max double count (regression; computeContentMinMaxSizes); grid aspect-ratio stretch and
  vertical-rl + aspect-ratio collapse in auto rows (grid_layout.go, div same on master); canvas etc. ignore max sizes when
  grid-stretched; white-space pre-wrap (cascade.go UA); flex-basis + scroll 15px; link_issue fails for this tracker.

- PR 789 body updated to the final version (gate on 520275f5 passed). Only the final report remains.
