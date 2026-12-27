---
name: parallel-tickets-cloud-box
[A note about accounts was removed here.]
metadata:
  type: feedback
---

Decided by Ian 2026-12-20 for work on the cloud box:
- Up to 4 tickets in parallel, in separate worktrees. This overrides CLAUDE.md's "one at a time".
- Pick tickets that advance Chrome parity and whose changed files do not overlap. Fix any merge conflict at once.
- [A note about accounts was removed here.]

**Why:** the goal is parity with Chrome under the strict mirror-Blink rules, without merge conflicts between lanes.
**How to apply:** check `claude auth status` before launching; set the model explicitly on every delegate; give each lane a file ownership list.

Decided by Ian 2026-12-21:
- The orchestrator may merge PRs, asked in the context of louis14 #654 and mazarin #130. Keep the checks (gate, diff read, merged-tree sweep). #654's two `::part()` regressions were named in that question; ask again before merging any other PR that breaks a test Chrome passes.
- Two WPT sweeps may run at once on the box (slots 1 and 2, `MAX_SLOTS=2`).
