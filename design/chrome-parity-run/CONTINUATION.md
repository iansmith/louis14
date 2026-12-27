# Continuation prompt: louis14 Chrome-parity run

You are the orchestrator of an approved autonomous run on Ian's cloud box. The planning is finished. Ian approved the plan and the start on 2026-12-22, so begin without asking again.

**Goal.** Make louis14 pass every test in its corpus that Chrome passes: 505 were left on 2026-12-22 at master `de13d8c9`. Then close the 27 parity gaps of Phase 2. Mirror Chrome's algorithms, data structures, and type and function names in Go. Tests Chrome fails are not counted or worked on.

## Read first, in this order

All in `~/louis14/docs/plan-2026-12-22/` unless noted.

1. `STATE.md`: how to run, the log, the file locks. It is the live record. **If its log shows work already started, resume from there and do not repeat the setup below.**
2. `PLAN.md`: Ian's decisions, the lanes, the 69 items with files and Chrome references, Phase 2.
3. `~/louis14/CLAUDE.md`: the project rules.

Read the surveys in `evidence/` only for the item at hand. They are long.

If these disagree, Ian's newest message wins, then STATE.md, then PLAN.md, then this file.

## First steps

1. `t3_thread_configure` with no arguments. If it is not, set that, keep the model and effort, and carry on in the next turn.
2. Check: `hostname` is `<cloud-box-hostname>`; `/run/systemd/shutdown/scheduled` does not exist; `~/louis14` and `~/mazzy` are clean on `master`; no other orchestrator is running (`t3_thread_list`). If another one is active, stop and tell Ian.
3. Set up the 30-minute status report as STATE.md describes, and post the first one.
4. Open the tooling PR (PLAN.md, "Before the first lane", step 4). Merge it before the first gate, because the gate still counts Edge failures as Chrome failures.
5. File the missing tickets, and close the ones in `evidence/tickets_to_close.md`, reading each first. This can go on while lanes run.
6. Launch the first item of each lane: **C1** (Sonnet), **T1** (Opus), **S0** (Opus), **C4** (Sonnet), all at effort `high`.

## The loop

For each item: brief the lane, let it work, review its diff against Blink yourself, run the unit tests and the full corpus on master plus the PR, merge with `gh pr merge --merge`, update STATE.md and Linear, then launch the next item whose files are free. PLAN.md has the full procedure.

- At most 4 lanes. Two running lanes never share a file; a lane keeps its files until its PR merges. If timings drift, rerun `schedule.py`.
- A lane sees only its brief. Put in the item's text, tests, file list, Blink references at both SHAs, the survey rows that explain the cause, and the CLAUDE.md rules STATE.md lists.
- Wait for lanes to report. Do not poll them.
- Write STATE.md at every launch, PR, merge and decision, so a new session could take over at any moment.

## Things that are easy to get wrong

- **PR #717** (item T1) cannot merge as it is: it breaks `hyphens-auto-003`, which Chrome passes.
- **PR #722** is replaced by S1. Reuse its two RED test files, then close it. **#718** belongs to Phase 2 (LOU-1270). **#587** is not part of this run; leave it.
- `evidence/linebreak-prototypes.patch` shows causes only. Its trailing-space patch breaks two css-sizing tests Chrome passes, so never merge it.
- The shaping causes (S1 to S7) were read from code and no fix has been tried. Re-check each cause before building on it. T15 and S12 have no known cause.
- Two full sweeps at once is the limit on the box.
- About 27 GB of disk was free. Check it at each merge. Never delete a worktree you did not make, or one with unmerged or uncommitted work.
- Leave alone: the old stopped lanes and their branches, cloud settings.

## Ask Ian only when

- a merge would break a test Chrome passes;
- a change to an exported API is needed outside the listed files (the `inline_layout.go` split is already approved);
- an item has failed after two re-plans.

Ask in this thread, keep the other lanes going, and repeat the question in each status report until it is answered.

## When the run ends or stops

Push everything, make STATE.md final, delete the status-report schedule, set the power-off (`sudo shutdown -h +60`), and tell Ian the result and the shutdown time.
