# LOU-1572
- Worktree ~/lane-scratch/lou1572/wt, branch fix/LOU-1572-atomic-inline-margins-central-baseline, merge-base 7e7d0ed43 (baseline scratch/baseline-7e7d0ed4).
- Commits: 85c8bfb76 RED (59 of 75 fail), 632faa5b8 implementation. Pushed.
- Gate: ~/lane-scratch/lou1572/gate.sh (4 groups, logs + .rc in ../gate). Then: fill GATE in pr-body.md, open PR, link it, /code-review high (max 3 rounds), report to orchestrator thread c2821784. Never merge.
- Measured sets: ~/lane-scratch/lou1572/{.,b,r,r2,f}, test numbers: c/fill.py (run from wt).
- After LOU-1572 is merged and the orchestrator asks: rebase feat/LOU-1568-range-input-size (PR #828), re-gate, review again.
- Follow-ups not to fix here: `logicalRubyColumnBuilder.build` (ruby_utils.go:916) flips baselineShift by hand, could call lineShiftToBlock; `ApplyBaselineShift` (inline_box_state.go:592) could call verticalAlignLengthShift; lineShiftToBlock belongs beside lineToBlock (writing_mode.go); IsReplacedElement gate in atomicInlineBaselineMetrics (form controls should export baselines); SynthesizedBaseline (layout_result.go:952) halves without LayoutUnit; ruby annotation/base keyword vertical-align; select/text input baselines; radio border-box edge (layout_theme.cc:531,:543); img without src in vertical lines; overflow:scroll narrower than its scrollbar; appearance:none checkbox/progress display:inline; box-sizing of display:inline controls.
- 2026-12-27: PR #837 open, gate exit 0 on 632faa5b8, review round 1 clean of new defects (no code change). Waiting for the orchestrator to merge, then rebase #828.
