# LOU-1609 (T9 PR 2), lane 4
- Worktree: /home/ubuntu/.t3/worktrees/louis14/t3-13155cae-8867eef2b14fe633, branch fix/LOU-1609-out-of-flow-inline-context (tracks origin/master: push with explicit name), base 8d4aa534c
- Scratch: ~/lane-scratch/lou1609 (b159/ = Blink 159 sources)
- Finding (source): Blink does NOT make an out-of-flow-only block an IFC. All OOF items are block-level (inline_item.cc:147-148 @159), so BlockNode::FirstChild treats children as blocks; HandleOutOfFlowPositioned (block_layout_algorithm.cc:1671-1703 @159, :1656-1688 pin) adds CalculateOutOfFlowStaticInlineLevelOffset (block_layout_algorithm_utils.cc:121-162 @159, :126-167 pin): float opportunity + text-align + text-indent. Orchestrator told.
- Plan: port helper in block_layout.go block walk only; hasOnlyInlineChildren unchanged.

## 2026-12-27 state (after the wrapInlineRuns approval)
- Uncommitted: anonymous_block_out_of_flow_test.go (RED), takePrecedingFloatsAndOutOfFlow in layout_tree_builder.go, layout_text.go simplified, one test setup moved in layout_text_test.go. pkg/layout all green, target WPT passes at 0.
- Commit order: test files first (RED), then implementation. Next: /simplify, commit, gate 16 sections, PR, /code-review high.
- Chrome 159 comparison: 2282 cells: master 1226, branch 2134, 0 worse. List cells with a string marker 48/48. Shrink-to-fit/multicol 276: master 189, branch 256, 0 worse.
- Extra follow-up: MinMaxSizesInput float_left/right_inline_size is not passed to the anonymous block (block_layout_algorithm.cc ComputeMinMaxSizes @ feb46ee): `<block><float><float>text` in max-content.

## DONE 2026-12-27: ready for the orchestrator to merge
- PR #856, head 63ebce48a2d474d06e9e0448894f8ed01e6c97b5, merge-base 5d4c8c1431ac8008d886cd4191c2490e5218fb6b. 7 commits. The sections above are history.
- Gate on that head: exit 0 in all 18 sections, 1 fixed, 0 new failures. Review rounds: 1 regression (fixed), 2 regression (fixed), 3 clean (one finding, same on master).
- Follow-ups are in the PR body. Binaries and pictures deleted; rebuild with verify.sh (needs a new l14-master too).
