# LOU-1476 line-height quirk (lane 3)
Worktree /home/ubuntu/.t3/worktrees/louis14/t3-60753e72-582b67ec42776e6c, branch feat/LOU-1476-line-height-quirk, rebased on 71d6dfe65 (baseline exists), 2 commits, head 97a62e8a7, not pushed until the gate is done.
State: gate PASS on 97a62e8a7 (all 15 sections), pushed, PR #854 open and linked. In /code-review high round 1.
Next: push -> PR (link, no merge) -> /code-review high, max 3 rounds -> report.
Scratch ~/lane-scratch/lou1476: build.sh, mut.py, cmp/rnd.py SEED N SHOW, cmp/cases.py master branch.
Follow-up found: `<!DOCTYPE html><div style="font:20px/40px Ahem;white-space:pre-wrap;width:60px">x<ruby>TAB x x</ruby></div>` never finishes layout, on master too (seed 43).
Worse random pages: only `<br>` in a ruby (seed 44, 21) and a trailing space in text-combine (seed 21).

## 2026-12-27, after review round 1
Head da1af87be (comments + 3 test rows over the gated 97a62e8a7). Round 1: marker and ruby findings refuted against Chrome 159 (rows added), line_widths.go same as Blink, scrollingElement a follow-up, citations fixed. Next: /code-review high 854 round 2, then rerun the gate on the final head (15 sections, 4 parts), update pr.md + PR, final report.

## 2026-12-27, final
Head d362c3d16 (pushed), merge-base 71d6dfe65. Gate PASS on it, 15 sections, +1 (intrinsic-percent-replaced-006), no new failures. Round 2's 3 findings fixed. Round 3: one real finding, reported and NOT fixed (brief: at most 3 rounds): textFitScale is only set in ComputeTextMetrics, so text-fit + sub/sup is off in quirks mode (cmp/r9.py; Chrome 77.66, branch 17.66, master 77.66). Fix: set the scale on the line box and every opened box, as inline_box_state.cc:338, :373 @ feb46ee8. PR #854 body is up to date. Not merged. Nothing running.

## Re-plan after round 3 (orchestrator)
Fix text-fit scale in this PR: RED rows (sup 77.66, sub 51 quirks; std keep master; entering box on a later line; atomic with vertical-align sub in such a box), set textFitScale where boxes start; ~600 random text-fit pages; /simplify, push; gate css-text css-sizing css-inline css-ruby css2 on final head; last /code-review high 854 limited to diff since d362c3d16; update PR; report.

## 2026-12-27, text-fit fix pushed, review found regressions, STOPPED
Head 346f8f48806821058b1f28c80d90bee6bc3cbe30 (pushed), merge-base 71d6dfe65. Gate f6 PASS (css-text css-sizing css-inline css-ruby css2 css-lists, +1). Last review: 4 text-fit pages worse than master in quirks (cmp/sp10.py), confirmed, NOT fixed: orchestrator said stop and report. Finding 1's cause: findTextScale starts at ItemIndex+1 and misses collapsedTextAfter on the box's own open tag. Others not diagnosed. PR body up to date. Not merged. Nothing running.

## 2026-12-27, STATE: done, waiting for the orchestrator's full check and merge
- PR #854 head = origin = 5c6f369635ed80ce8a6abfd12b255dbcc291fa09, merge-base 6d0f001a2348570ea0f538859f6bd41e54603128. Tree clean, nothing running. Not merged (not mine to merge).
- Ruby-base fix complete (RED 75dc98b56, fix 142a87781, comments 5c6f36963). Gate f19 PASS (css-ruby 10/10, css2 5/5). Limited review: no bug added by the change; two older ones listed in the PR.
- Known differences (a)-(e) and all follow-ups are in the PR body (`~/lane-scratch/lou1476/pr_filled.md`). No more random runs.

### Follow-up: line breaker and bidi control characters (every mode)
Blink @ feb46ee808abee961e9321277b70b55697d3f8ad: a control is ordinary text. HandleText (line_breaker.cc:1368 ff.) -> HandleTrailingSpaces (:2461 ff.) ends the line at the first non-space, the control; BreakLine stops before non-trailable items (:1117); HandleForcedLineBreak skips only close tags and empty text (:2948-2966). louis14 `StripBidiControls` removes them before; places in pkg/layout/line_breaker.go: handleText 1368-1391, handleTrailingSpaces 1835-1845, handleForcedLineBreak 2648-2655, isEmptyResult ~2968. Master looks right only through its extra strut. (R = U+2067, Chrome/branch/master, quirks, Ahem 20px/40px.)
- Wrap: `<span lh80>xxxx R<canvas 30x10></span>` 80px wide: height 160/90/160 (std equal); 100-109px 90/90/160 (branch right).
- A (space before a control is kept): `<span lh80><canvas 10> </span>R` 80/40/80.
- B (control sticks to the character before it): `<canvas 10>Rxx` 30px 80/50/80; 100px equal.
- C (control at a line's start, space, text that does not fit): `<b style="line-height:0">x</b><br>&#x2066; xxx` 30px 80/40/80 (std 120/80/80, master wrong there too).
