# Take over louis14 PR #821

You are taking one open pull request of louis14 (a browser engine in Go modeled on Blink's LayoutNG) to the point where it can be merged.

- **#821** (LOU-1319, part 1 of 2): hit testing of the paint tree and `document.elementFromPoint`. https://github.com/iansmith/louis14/pull/821

(This file used to cover #839 too. Since 2026-12-27 13:28 UTC the orchestrator thread reviews and merges #839 and #844 itself: leave both alone.)

Work on the cloud box (repo `/home/ubuntu/louis14`): the worktree, notes and measurements below are only there.

The state below is from 2026-12-27 13:28 UTC; master is `769782625`. Check it again before you rely on it: `git fetch origin`, `gh pr view 821`.

## Ian's decision: A (2026-12-27, about 15:26 UTC)

Rebase, fix the four blockers below with RED tests first, run a new gate, then one last review limited to those fixes. Anything else the review finds goes on the PR's known-differences list, unless it is a crash or a regression. Don't ask A or B again.

## Read before you change anything

1. `/home/ubuntu/louis14/CLAUDE.md`: applies in full.
2. `/home/ubuntu/louis14/docs/plan-2026-12-22/briefs/COMMON.md`: the rules of the parity run, where Blink's sources are, and `chrome159.sh`, which runs Chrome 159 here.
3. `~/.claude/ticket-LOU-1319/RESUME.md` and `/home/ubuntu/louis14/docs/plan-2026-12-22/briefs/LOU-1319.md`.
4. The text of the PR.

## #821

- Branch `feat/LOU-1319-hover-hit-testing`, head `79971f9a644ae54bc7e21648a7c7db33639de9ae`, merge-base `a9f02912c`. Yours to push to: its agent has finished.
- Worktree `/home/ubuntu/.t3/worktrees/louis14/t3-44affbd6-f964095d9a7c5531`, clean at that head. Use it.
- 8 files, +2280, almost all in `pkg/render/hit_testing.go`. Master has no `elementFromPoint` at all.
- The gate passed on `79971f9a6` for nine sections: selectors, css-pseudo, css-overflow, css-display, css-transforms, css-position, css-ui, css-cascade and css-multicol (see `~/.claude/ticket-LOU-1319/gate-79971f9a/`). A rebase makes that result void.
- Both re-plans of this item are used up, and review round 3 left four blockers. Ian's choice of A allows this one more round of fixing.

**The rebase.** It merges with master `b5b5417eb` without a text conflict (check again: #841 and #843 have merged since, and #839 and #844, which touch `pkg/js/{engine,event_loop,event_target}.go`, may merge while you work). After it `TestElementFromPoint` fails on two pages that #832 made right. Delete their two entries from `elementFromPointGaps` in `pkg/js/element_from_point_test.go`: "inline with a background in a high line" and "positioned inline with a line height". Then correct the PR text: 74 differing pages become 72, and "inline boxes in a line higher than their text (2 pages)" goes. If more pages change, find out why before you touch an entry.

**The four blockers**, all in `pkg/render/hit_testing.go`, all reproduced against Chrome 159, no fix written. Blink lines are @ `feb46ee808abee961e9321277b70b55697d3f8ad`.

1. `hitTestCulledInlineAncestors`: a float between an inline's texts must not stop the walk up the inlines (`box_fragment_painter.cc:202-272`, `!previous_sibling.Item()->IsFloating()`).
2. `hitsFloatOfLine`: a float that comes before the first line it overlaps counts as part of that first line; `containingLineBox` is nil for it.
3. `hitTestLayer`: a transformed box with `overflow-x: clip` or `overflow-y: clip` is hit outside the clip. Skip the layer when the point is outside its background rect (`HitTestTransformedLayerInFragments`, `paint_layer.cc`, near :1772).
4. `hitTestLineBox`: percentage `border-radius` must be resolved for the line's rect (`box_fragment_painter.cc:2733-2740`).

Pages and answers are in `~/.claude/ticket-LOU-1319/round3-79971f9a/`: `cases.py` has the pages, `all.json` Chrome's answers, `f5` ours on the head, and `f5m` ours merged with master `314577d17`. The scripts in `tools/` have paths to a deleted scratch folder; adjust them.

**Not blocking, already named in the PR:** tables with one-axis overflow, `float` on flex and grid items, overlapping flex items with negative margins, margins through an `overflow: clip` box (gone on current master), equal-depth points in 3D.

**Not part of this job:** PR 2 of LOU-1319 (`:hover`, `:active`, mouse actions). The orchestrator starts it after #821 merges.

## Rules that are easy to miss

- `~/louis14` stays on `master`. Never check out or edit there. Pass this to every review: "read via git show/diff or a scratch worktree; never checkout in ~/louis14".
- Go is `GOTOOLCHAIN=go1.26.2 /usr/local/go/bin/go`. Never change PATH. There is no `gofmt`; use `go fmt`.
- RED test first, then the fix. `/simplify` before every commit. Chain build, vet, test and commit with `&&`. Never delete a test, narrow an assertion or `Skip()`.
- After rebasing a branch you own: `git push --force-with-lease=<branch>:<old origin sha> origin <branch>`. No other force push, no `reset --hard`, no `--no-verify`. A rebased PR needs a new gate and a new `/code-review`.
- Gate: `MAX_SLOTS=4 python3 scripts/wpt-gate.py --out <own dir> <worktree> <sections>`. Baselines are in `/home/ubuntu/louis14/scratch/baseline-<first 8 of the merge-base>`; `76978262` exists. Never edit a tree while its gate runs. Never run the full corpus.
- During development run only the 1 to 4 tests you need, never `go test ./pkg/visualtest` without a filter.
- A new failure on a test Chrome passes blocks the merge. Only Chrome 159 is the reference.
- Every Blink citation carries `file:line @ <SHA>`.
- Change only the files this PR already touches, plus tests. The parity lanes are editing others right now, among them `css/style.go`, `css/cascade.go`, `html/shadow_root.go`, most of `layout/`, `text/`, and `render/render.go`. Ask the orchestrator if you need one.
- Keep scratch work in `~/lane-scratch/lou1319` (create it) and delete what you no longer need: disk space is short. Notes go in `~/.claude/ticket-LOU-1319/RESUME.md`.

## Merging

**Do not merge.** The orchestrator thread "Finish the WPT" (`<id>`) merges into louis14 one PR at a time, each after a check of the whole corpus. A merge in between would make its running check worthless.

When the PR is ready, send that thread a message with `t3_thread_send`: PR, head SHA, merge-base, gate result, review rounds and outcome and known differences. If you cannot reach it, tell Ian.

## Done when

- **#821:** Ian's choice is carried out, the branch is rebased, `TestElementFromPoint` passes, the gate exits 0, the last review is clean or its leftovers are listed as agreed, the PR text is right, and the orchestrator has the handoff message.
