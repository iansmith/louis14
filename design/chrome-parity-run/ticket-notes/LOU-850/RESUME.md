# LOU-850 PR 1 (#783): state on 2026-12-26, after re-plan 1

Stopped: review round 1 of re-plan 1 found two regressions whose fixes are in files this lane does not hold.

- Worktree: /home/ubuntu/.t3/worktrees/louis14/t3-26f09c9d-2c97ab54ae7a2f68, branch feat/LOU-850-quirks-mode
- Head cae0bcba (pushed, tree clean), merge-base 664dcd7d = origin/master. Builds; pkg/layout, pkg/html, pkg/css, pkg/render pass.
- Gate on cae0bcba: 18 sections in three parts, all exit 0 (scratch/gate5/{a,b,c}). Only three css-sizing tests change pixel count, none changes result.
- PR body is current (tools/pr-body.md; tools/upd_body.py made the last edits).

## Done in re-plan 1
1. RED 9fe5f6fe: quirksCaptionRows (9 rows).
2. Fix cae0bcba: layoutCaption percentage resolution block size Indefinite; SHA at block_layout.go childAvailableBlockSize.
3. Scan of 42 pages (probe/pagesV, V2, W, X with .chrome/.fix/.head/.master): no other regression found by it.
4. Gate, push.
5. /code-review high 783: two findings, both confirmed (probe/pagesY, pagesZ with .chrome/.fix/.head/.master).

## Open: needs a decision from the orchestrator
1. <img> without src and with height:50% in a caption: Chrome 20x0, head 20x20, master 20x0.
   Fix is the disposition of a src-less <img>: resetImageLayoutDispositions, pkg/layout/engine.go (not held).
2. A replaced element with display:table-caption and a percentage height: Chrome 10x10, head 100x100, master 100x0.
   Fix: isProperTableChild, pkg/layout/layout_tree_builder.go (not held); Blink LayoutTable::AddChild,
   table/layout_table.cc:239-241 @ a9f50e52.

Two review rounds of re-plan 1 are left. If either function is lent: RED row first, /simplify, fix, gate the
18 sections again on the new head, /code-review high 783 again, update the PR body.

Scratch worktree for reviewers: ~/.claude/ticket-LOU-850/scratch/wt-master (detached at cae0bcba, clean).
