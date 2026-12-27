---
name: chrome-parity-run-2026-12-22
description: Approved autonomous Chrome-parity run (505 tests, then Phase 2) on the cloud box; where its plan, state and decisions live; which models to launch agents on
metadata:
  type: project
---

Ian approved an autonomous 4-lane run on 2026-12-22. It runs on the cloud box, orchestrator included. Plan and decisions: `~/louis14/docs/plan-2026-12-22/PLAN.md`; live state: `STATE.md` beside it **on the box** (the Mac copy goes stale).

Rules decided for it: only tests Chrome passes count (Edge does not matter); the orchestrator merges PRs in louis14 and mazarin; after the 505 tests pass, continue to Phase 2, which replaces the 2026-12-12 "then stop" rule; the box's power-off is cancelled for the run and must be set again at its end.

**Why:** the goal is to mirror Chrome's implementation, down to type and function names where possible.
**How to apply:** don't start a second orchestrator on the Mac; read the box's STATE.md first. Network access notes are not recorded here.

New work launches on Fable 5.2 (`claude-fable-5-2`) if it is complex and on Sonnet 5.6 (`claude-sonnet-5-6`) if it is not.
- Effort stays High, as before; Ian did not mention effort.

The model rule (Fable 5.2 if complex, Sonnet 5.6 if not) stays.

**Model changed (Ian, 2026-12-26 about 13:20 UTC):** no lanes on Fable 5.2 any more; use **Opus 5.6** (`claude-opus-5-6`) wherever the rule above, a plan or a brief says Fable 5.2. Lanes then running on Fable were to be stopped cleanly and resumed on Opus 5.6.

[A note about accounts was removed here.]

**PAUSED (Ian, 2026-12-27 about 22:50 UTC), box to be shut down.** Do not restart lanes or merge until Ian says so. How to continue: `handoff/HANDOFF.md` on branch `chore/parity-run-handoff` of iansmith/louis14. Notes that were only on the box (docs/, ticket notes, memory, tools): branch `handoff/cloud-box-2026-12-27` of the private iansmith/louis14-fonts.
