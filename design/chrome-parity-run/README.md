# Chrome-parity run: record of where it stands (2026-12-27)

The run is **paused** on Ian's instruction. Start it again only when Ian says so.

## Goal

Make louis14 pass what Chrome passes, by mirroring Chrome's implementation, down to type and function names where possible.

1. **Scope.** 505 tests that Chrome 159 passed and louis14 failed on 2026-12-22 (master `de13d8c9`), listed in [scope.json](scope.json). Only Chrome counts: a test Chrome fails is not counted or worked on, and Edge does not matter.
2. **Phase 2.** Once those pass, go on without asking to the parity gaps that no failing test shows: 27 items in the "Phase 2" table of [PLAN.md](PLAN.md). The other medium and low parity tickets stay in the Linear backlog.

## Where it stands

496 of the 505 pass on master `c603e16455b591b1922efa2d5f96cd6c4cf37fbe`. The nine that still fail are in [REMAINING.md](REMAINING.md).

**To continue, read `handoff/HANDOFF.md` first**, on branch [`chore/parity-run-handoff`](https://github.com/iansmith/louis14/blob/chore/parity-run-handoff/handoff/HANDOFF.md). It has the open pull requests, the decisions Ian has not made, the next work and how the run works. It is not repeated here. The project rules are in `CLAUDE.md`.

An unredacted copy of the notes, with more scripts and test pages, is on branch `handoff/cloud-box-2026-12-27` of the private repository `iansmith/louis14-fonts`. To put a working set-up back together, use that copy.

## What is in this folder

A snapshot for reading. It is not kept up to date.

| Here | What |
|---|---|
| [PLAN.md](PLAN.md) | Decisions, scope, work items, Phase 2 |
| [CONTINUATION.md](CONTINUATION.md) | The instructions the orchestrator was started from |
| [STATE.md](STATE.md) | The run log, newest entries at the end |
| [scope.json](scope.json), [schedule.py](schedule.py) | The in-scope tests and the work items |
| [briefs/](briefs) | The instructions each lane was given |
| [evidence/](evidence) | Surveys, prototype patches, tickets closed |
| [ticket-notes/](ticket-notes) | Each ticket's notes, including how to resume unfinished ones |
| [memory/](memory) | Orchestrator's notes of standing decisions |
| [tools/](tools) | Merge check, merge and Chrome scripts, as they ran on the cloud box |
| [unpushed/](unpushed) | Three LOU-1201 commits that were on no branch (an earlier form of PR #684) |

Account, host and network details are removed. `<cloud-box-hostname>`, `<mac-environment>`, `<mac>`, `<id>`, `<thread-id>` and `author@example.invalid` stand in for real values. Paths such as `~/louis14/docs/`, `~/lane-scratch/` and `~/.claude/` are on the cloud box.
