---
name: no-nested-git-repo-in-louis14
description: Never put a git repository inside ~/louis14 (even in gitignored scratch/ or docs/); T3 worktree lanes copy it with all submodules
metadata:
  type: feedback
---

Never create or clone a git repository anywhere inside `~/louis14`, including the gitignored `scratch/` and `docs/`.
Keep reference checkouts (e.g. the pinned Blink sources) beside it, such as `~/blink-a9f50e52`.

**Why:** on 2026-12-21 a sparse Chromium checkout in `~/louis14/scratch/` made T3's `delegate_task` worktree
preparation add a worktree of it per lane and run `git submodule update --init --recursive`: every Chromium
submodule started cloning (48 GB, load 22 in 8 minutes) and no lane could start. Cancelling the delegates cleaned it up.

**How to apply:** before launching worktree delegates, `find ~/louis14 -mindepth 2 -name .git -not -path '*/.claude/worktrees/*'`
must print nothing. Related: [[parallel-tickets-cloud-box]].
