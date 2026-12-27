# Chrome-parity run: how to continue

Paused on Ian's instruction, 2026-12-27 about 22:50 UTC. Nothing of the run is building, testing or reviewing. Start again only when Ian says so.

The project rules are in `CLAUDE.md`; this note adds only what is particular to the run. `docs/`, `scratch/`, `~/.claude` and `~/lane-scratch` paths below are on the cloud box; they are not in this repository (see "Private notes" at the end).

## Where things stand

- `master` is `c603e16455b591b1922efa2d5f96cd6c4cf37fbe`.
- **496 of 505** tests that Chrome 159 passes (scope list: `docs/plan-2026-12-22/scope.json`).
- Baseline: `scratch/baseline-c603e164`. Queue: `scratch/inventory-c603e164.json`. Rebuild the queue (`scripts/wpt-inventory.py`) after 10 more engine merges (count so far: 0).

Still failing:

| Test | Waits for |
|---|---|
| css-fonts/small-caps-001, -002 | #872 (ready) |
| css-text-decor/text-decoration-inset-011, text-underline-offset-calc | #868 |
| css-text/text-wrap-balance-005, text-wrap-balance-line-clamp-005 | #868, or LOU-1274 |
| css-fonts alternates-order | LOU-1220 (start after #872) |
| css-backgrounds/background-image-shared-stylesheet | LOU-1628 part 2 (after #869) |
| selectors/remove-hovered-element | hover part 2 (after #821) |

## Open pull requests

Order: if the answer to decision 1 is A, merge #869 first (its saved merge check holds only while master is `c603e1645`), then #872. If #872 applies cleanly on the new master it needs only the merge check, not a new gate or review. If #868 is approved, merge it before gating #874, because it changes how the reftest runner draws text.

| PR | Branch and head | State | Next step |
|---|---|---|---|
| [#872](https://github.com/iansmith/louis14/pull/872) LOU-1313 small caps | `feat/LOU-1313-small-caps-switchover` `06e362a83` | **Ready.** Gate passed on 46 sections; review round 3 found nothing blocking. PR text on GitHub is old. | `gh pr edit 872 --body-file ~/.claude/ticket-LOU-1313/pr2-body.md`, read the diff since `0c7e26830`, run the merge check, merge. Gives 498. Close LOU-1313, file its follow-ups. |
| [#869](https://github.com/iansmith/louis14/pull/869) LOU-1628 frames, part 1 | `feat/LOU-1628-frame-navigation` `c648808fb` | Ready, waits for decision 1. Merge check passed against `c603e1645`. | A: merge (rerun the check if master has moved), file follow-ups, start part 2. B: one more round for the wildcard-suffix fault, gate, limited review. |
| [#873](https://github.com/iansmith/louis14/pull/873) LOU-1520 + LOU-1521 table columns | `fix/LOU-1520-column-width-is-a-maximum` `870b1c8f0` | Gate passed; three review rounds done. Four older faults found and not fixed. Merge-base `438e369a1`. | Decision 5, read the diff, merge check, merge. Then LOU-1523. |
| [#874](https://github.com/iansmith/louis14/pull/874) LOU-1351 `stretch` | `feat/LOU-1351-stretch-length` `f10cccd6a` | **Draft. Do not merge: five regressions** (below). | Fix them (RED tests first), gate, review round 2. |
| [#866](https://github.com/iansmith/louis14/pull/866) LOU-1608 stray table tags | `fix/LOU-1608-stray-table-tags` `9299049a4` | Waits for decision 2. | Patches in `~/.claude/ticket-LOU-1608/`. |
| [#868](https://github.com/iansmith/louis14/pull/868) LOU-662 whole-pixel text in the reftest runner, with [mazarin #164](https://github.com/iansmith/mazarin/pull/164) | `feat/LOU-662-aliased-text-runner` `215d5f116`; mazarin `97b042da4` | Waits for decision 3. Both diffs read, no findings. | After yes: check and merge mazarin #164, `git -C ~/mazzy pull --ff-only`, merge check of #868, merge, close LOU-662. |
| [#821](https://github.com/iansmith/louis14/pull/821) LOU-1319 hit testing | `feat/LOU-1319-hover-hit-testing` `79971f9a6` | Ian approved "fix, then merge". Not started. | Where to run it: decision 4. Instructions: `~/.claude/ticket-LOU-1319/CONTINUE-821-839.md`. |

#718 (draft, conflicting) and #587 are not part of the run.

### The five regressions in #874

| Case | Chrome and master | #874 |
|---|---|---|
| `max-width:stretch`, aspect ratio and set height, 20px container | 20 wide | 30 |
| Column flex item, aspect ratio, `min-height:50px`, forced scrollbars | 100x50 | 115x57.5 |
| `if()` and `--f()` in `flex-basis` and `flex` | property unset | earlier declaration stays |
| Unknown unit in `flex`, such as `4foo` | dropped | accepted |
| Vertical child, `height:90px; max-height:stretch`, in a float with `min-height:50px` | 90 high | 50 |

Causes found so far and intended fixes: `~/.claude/ticket-LOU-1351/RESUME.md`. Test pages: `~/lane-scratch/lou1351`.

## Decisions Ian has not made yet

1. **#869:** two thrown SecurityErrors are still missing (wildcard public-suffix hosts; the suffix list in `golang.org/x/net` is from 2023). master throws none. **A** = merge now, one follow-up ticket (recommended). **B** = fix the first in this PR.
2. **#866:** three kinds of broken HTML are worse than on master (`<table/><tr><td>a<tr><td>b</table>`; `<li><table><td><li>a<td>b</table>`; `<pre><tr>`, line break, `a`). **1** = one more round for those three (recommended). **2** = fix them on master first. **3** = merge as is.
3. **#868:** may the switch lose `css-overflow/line-clamp-ellipsis-001` (Chrome passes it) to gain the four tests in the table above, `small-caps-001` (which #872 also fixes) and `display-inline-001`? Recommended: yes. With no, the two `balance` tests fall to LOU-1274 and the two `text-decor` tests need another fix.
4. **#821:** run its fixes here or in a separate session?
5. **#873:** merge and ticket the four older faults (recommended), or fix the first three in the PR. They are: a cell's `calc(10px + 5%)` padding is ignored when the column is measured; `max-width:-10px` counts as 0; `calc(min(20%,30%) + 0px)` is read as a percentage (Chrome columns 150/150, ours 60/240); `colspan` has no upper limit.

## Next work

Lanes need not wait for the decisions: the #874 fixes can start at once, LOU-1220 as soon as #872 is merged, and free lanes take the list below.

- LOU-1220 after #872; LOU-1628 part 2 after #869; LOU-1523 after #873 (it also gets: border spacing next to a mergeable column, `border-spacing:5px` + `<td colspan=2 style="width:10%">` is 30 in Chrome and 28 on #873; a spanning cell's own width leaves out the spacing between its columns, 290 against 285).
- LOU-1351 then flex/grid item sizing (LOU-1348, LOU-833).
- Then, as slots are free: LOU-1240, 1633, 1607, 1611, 1612, 1635 (after #872), 1636, 1637, 1638, 1621, 1622, 1624, 1626, 1630, 1631, 1593, 1598, 1437, 1446, 1570 (after #821), 1526, 1495, 1516-1518, 1575, 1580, 1581, 1585, 1589, 1590, 1592, 1603-1605, 1615, 1618, 1619.
- Phase 2 is listed in `docs/plan-2026-12-22/PLAN.md` (about line 219); continue into it without asking.
- LOU-1629, LOU-1625 and LOU-1632 belong to another session, which has paused; no code is written. LOU-1629 shows In Progress in Linear although it has not started.

## How the run works

- Up to 4 lanes in separate worktrees with no file overlap. Models: Opus 5.6 for complex work, Sonnet 5.6 otherwise, no Fable. Other launch settings are in the session's memory notes.
- The orchestrator reads each PR's diff against Blink, runs the merge check, merges, keeps the run log, and posts a status report every 30 minutes (schedule "Parity run status", now switched off).
- After three review rounds with real findings the lane stops and the item is re-planned; after two failed re-plans, ask Ian. Also ask before a merge that would break a test Chrome passes, or an exported API change outside the listed files.

## Tools and notes

- Merge check, one PR at a time, about 3 to 8 minutes. It sweeps every section and judges with `scripts/wpt-gate.py`'s rules; in this run it comes on top of the lane's section gate. Give the background command a 2-hour timeout:
  `JOBS=8 bash ~/lane-scratch/plan-2026-12-22/check_pr.sh <PR> <branch> > ~/lane-scratch/plan-2026-12-22/merge-<PR>.out 2>&1`
- Merge after `RESULT: PASS`: `bash ~/lane-scratch/plan-2026-12-22/merge_pr.sh <PR> <full head sha>`. mazarin: `check_maz.sh` in the same directory.
- Chrome 159: `~/lane-scratch/plan-2026-12-22/chrome159.sh`.
- Run log and plan: `docs/plan-2026-12-22/{STATE.md,PLAN.md,briefs/}` (gitignored).
- Lane handovers: `~/.claude/ticket-LOU-{1313,1351,1520,1628,1608,662}/RESUME.md`.
- `handoff/zz_probe_test.go.txt` is a scratch probe that was left uncommitted in an old worktree; it is kept here as text and can be deleted.

## Private notes

A copy of the plans, run log, ticket notes, project memory, tools and test pages is on branch `handoff/cloud-box-2026-12-27` of the private repository `iansmith/louis14-fonts` (its README maps each folder to the path above). To read it on another machine:

```
git clone --single-branch -b handoff/cloud-box-2026-12-27 https://github.com/iansmith/louis14-fonts.git louis14-handoff-private
```

The copy was taken 2026-12-27 about 23:00 UTC and is not kept up to date. Scripts in it contain paths under `/home/ubuntu`.

To run the tools on a new machine:

- Put the folders back at the "Was at" paths in that README. The scripts expect the main tree at `~/louis14` under `/home/ubuntu`, with `mazzy` beside it.
- Fonts and WPT support files: check out `main` of `louis14-fonts` and run `./install.sh ~/louis14`.
- Chrome 159 was not copied. `chrome159.sh` needs a `chrome-headless-shell` 159 binary and, if the system lacks them, its shared libraries; set both paths in the script.
