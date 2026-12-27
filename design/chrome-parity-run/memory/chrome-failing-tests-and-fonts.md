---
name: chrome-failing-tests-and-fonts
description: "Ian's rules of 2026-12-21 — a test Chrome fails need not pass; fonts may be downloaded to pass more tests"
metadata:
  node_type: memory
  type: feedback
  originSessionId: <id>
  modified: 2026-12-22T00:25:29.302Z
---

Decided by Ian on 2026-12-21:
- "We do not need to pass any test that chrome fails." A test Chrome (or Edge) fails is never a reason to hold a PR or to keep an approximation that differs from Blink. A test Chrome passes still is.
- Fonts may be downloaded from the internet and added to the gitignored font collections so more tests pass.

**Why:** the goal is parity with Chrome, not a pass count; five text-emphasis tests and five ruby tests were being kept green against Blink's behaviour.

**How to apply:** when porting Blink behaviour makes a Chrome-failing test fail, accept it and say so in the PR. For fonts, prefer openly licensed ones or the files WPT itself ships at the corpus pin (hash-checked); they go in the main tree's gitignored `fonts/` or `pkg/visualtest/testdata/wpt-css3/fonts/`, never in a commit, and `scripts/setup-worktree.sh` links them into worktrees. List what was added in the PR, since another machine needs them too. Related: [[parallel-tickets-cloud-box]].
