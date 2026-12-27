# CURRENT 2026-12-27: #842 at 708c2c57c, pushed, NOT merged; waiting for the orchestrator on the review round 2 findings
- Done: RED 48d0f2e23, fix 708c2c57c (min in the same space as the max), gate exit 0 in all 4 groups (~/lane-scratch/lou1568/gate-708c2c57c),
  comparison 134,994 cases 0 broken (review2/comparison-708c2c57.txt), unit tests css html js layout render resource pass, PR text updated.
- Review round 2 of 3: 5 findings, all confirmed in Chrome 159 (review2/, page made by compare/generators/mk9.py), no regression, NOTHING fixed yet
  (order: report first). 1 cross limits with calc(%) of a non-stretched column item; 2 auto cross margins of an oversized item; 3 slider-vertical;
  4 fixed part of calc(%) padding in contributions; 5 colour of an enabled range: linux.css:45 #9d968E, we have html.css:858 #101010.
- origin/master is 769782625 (#843); git merge-tree is clean; not rebased.

# EARLIER, done since: CURRENT 2026-12-27: STOPPED after review round 1 of #842, waiting for the orchestrator (nothing changed in the branch; head 1d89ea06e)
- REGRESSION, confirmed: `min-width:calc(50% + 5px)` on a flex item with automatic basis (r1-min: 65 broken, all plain boxes). Order: a regression = stop and tell.
- Measured fix: `review1-min-fix.patch` here (flexItemMinMain gets a space without IsInsideFlexibleBox, except an inline main axis with an
  indefinite percentage base). 134,988 cases: 0 broken against master and against 1d89ea06e, 1,222 more fixed. Without the exception 6 broken
  (orthogonal item in a column of automatic height). Needs RED test, a comment, /simplify, gate, review round 2.
- Not a bug: `overflow:scroll` on a range. Chrome with scrollbars shown gives 144x31 like us; the shared wrapper hides scrollbars.
- Older errors, same on master, for A/B: `width:stretch` + margins (A); orthogonal grid item in a definite-height grid; contain-intrinsic height of blocks (B).
- Nits to fix with the patch: comment of ResolveMaxInlineSize (fragment_geometry.go:649); SHA missing at min_max_sizing.go:622.
- origin/master is now b7dffe4e8 (#841; touches dom.go, style.go and text layout, no flex or grid file); the merge-base stays b5b5417eb.

# CURRENT (2026-12-27): part C on branch feat/LOU-1568-range-input
- Orchestrator approved C first: new branch `feat/LOU-1568-range-input` from origin/master b5b5417eb in the worktree
  `/home/ubuntu/.t3/worktrees/louis14/t3-f3acd857-abaee22ef77a5948`. The old branch feat/LOU-1568-range-input-size (28f1d17f4) stays untouched for part B.
- Tests and implementation are in the tree (staged); order: /simplify, RED commit (test files), implementation commit.
- Then: comparison with b5b5417eb + new page range-line, gate (4 groups, `~/lane-scratch/lou1568/gate.sh` lists the sections), push, PR, close #828 with a comment, /code-review high (max 3 rounds), report. Do not merge.
- DONE: commits dbdd03795 (RED) + 1d89ea06e (impl), pushed. Comparison vs b5b5417eb, 117,400 cases: 60,168 same / 13,577 fixed / 0 broken / 43,655 still wrong.
- PR #842 open, #828 closed with a comment. NEXT: /code-review high 842 (max 3 rounds), then report.
- DONE, all 4 exit 0, 1 fixed: gate, `~/lane-scratch/lou1568/gate-1d89ea06e/{1..4}.{log,rc}`. NEXT: PR (body: pr-body-C.md), close #828, review.
- Extra follow-up for B: a contained box by container-type:size / content-visibility:hidden keeps its content height (a range 16, Chrome 0): HasSizeContainment sees only `contain`.

# CURRENT STATE 2026-12-27: RE-PLAN 2 of 2, #828 is SPLIT; measured, waiting for the orchestrator (no repair, branch change or push without its order)
Parts: A Length::Stretch (LOU-1351, stretch-ticket.md); B flex/grid item sizing (2f5dc236c..28f1d17f4 + the flex hunks of dd4ad34a6 + review4's findings), after A; C the range input.
Measured against master 59a7823c and Chrome, 24 pages, 114,696 cases (tools: compare/README.md):
- 67adca635: 818 broken = 815 without a range input, 3 with one. All 815 come from two flex_layout.go hunks of dd4ad34a6 and are fixed by b1b3113b4:
  649 the one line of a wrapping row grows after the min/max clamp; 166 the contained size becomes the line's size before the items are sized.
  The 3: a contained range item (contain:size, container-type:size, content-visibility:hidden) in a narrow row keeps 129px; flexItemMinMain, ShouldApplyAutoMinSize.
- RANGE-ONLY VARIANT (67adca635 + compare/range-only.patch): 0 broken, 12,435 fixed; target WPT test passes; layout tests pass except TestFlexRowItemsInFinalBlockSize, which goes to part B.
Recommended for C: goes FIRST, independent of A and B. New branch from origin/master: 96d06827c, 262b88e4a, b37b60925, 51ef8e931 and dd4ad34a6 without the flex row part, 3c534192d, 67adca635, then RED + fix for the 3 cases. Then gate and /code-review.
Scratch ~/lane-scratch/lou1568 is kept until the orchestrator says so.

# BEFORE THAT 2026-12-27: STOPPED on blockers, waiting for the orchestrator (no further repair without its order)
Head 28f1d17f4 pushed. Comparison 22 pages: 0 broken. Gate 28f1d17f4: 4 groups exit 0. Review of 830e560e9..28f1d17f4: 4 blockers from b1b3113b4 and 1 older one, all confirmed by me: review4.html / .chrome159.html / .compare.txt here (columns: Chrome | master | 830e560e9 | head).
Ticket text for Length::Stretch: stretch-ticket.md, test page stretch-grid.*. PR text on GitHub says "not ready to merge". Scratch in ~/lane-scratch/lou1568 is kept for the repair.

# BEFORE THAT 2026-12-27, RE-PLAN 1 of 2 (older notes below)
PR #828, branch pushed, head 28f1d17f4, merge-base 59a7823c. No rebase needed (merge-tree with origin/master 314577d1 has no conflict).
Since the rebase: contained flex items (587847164), math percentages + content-distribution (166b5b16e), ratio + keyword cross limits (830e560e9),
flex lines final before their items (b1b3113b4), keyword block limits of contained items (28f1d17f4); each with its RED commit before it.
Orchestrator's order: (1) fix, (2) three-tree comparison with ZERO broken, (3) gate final head, (4) ONE /code-review on 830e560e9..head, (5) report with counts. A blocker in the review: stop and report, no further repair.
Comparison: ~/lane-scratch/lou1568/r4/w, `bash full9.sh` (tag x9), log full9.log. Gate: ~/lane-scratch/lou1568/gate-28f1d17f4 (.rc and .log per group).
Then: PR body, report to thread c2821784, delete scratch (lou1568, lou1492, /tmp/lou1568-*).

# STATE BEFORE 2026-12-27 evening (older notes below)
LOU-1492 and LOU-1572 are merged. Branch rebased locally on origin/master 59a7823c5, head 587847164, NOT pushed yet
(origin holds cd55bdf49ecdf7067075c66523be69d5f7544ca8; push with --force-with-lease=<branch>:<that sha> after the gate).
New since the rebase: 2f5dc236c RED + 587847164 (size-contained flex items have no auto minimum; percentage block sizes of grid items resolve against the whole area).
Gate running: ~/lane-scratch/lou1568/gate-587847164 (4 groups, .rc files). Then: push, `gh pr edit 828 --body-file pr-body.md` (fill in Gate and Review), /code-review high 828 (max 3 rounds), report to thread c2821784, clean up.
Extra follow-ups: ratio + keyword max-width + max-height with a keyword min-height in a flex column (max-height not transferred; min-content joins max-content there); ShouldApplySizeContainment does not see container-type:size / content-visibility:hidden; contained block/grid boxes ignore contain-intrinsic block size (contain_utils.go); ratio grid items with a percentage max-height keep their stretched width.

# LOU-1568 (lane 1) - state 2026-12-27
Worktree /home/ubuntu/.t3/worktrees/louis14/t3-f3acd857-abaee22ef77a5948, branch feat/LOU-1568-range-input-size, merge-base 753e0cf0a.
Commits (pushed): ed73f2a4e RED, f8f30291c RED 2, baacda21b implementation.

## Orchestrator's rulings (T3 thread <id>)
- Two TestRangeInputBox cases stay red AS WRITTEN: `height:40px;aspect-ratio:1` and horizontal-tb range in a vertical-lr container. State them in the PR body. No merge while red.
- Granted: pkg/html/base_button_input_type.go, pkg/layout/grid_track_sizing_algorithm.go.
- After the PR is up: LOU-1492 (mine, + pkg/layout/fragment_geometry.go), branch fix/LOU-1492-aspect-ratio-min-size from current origin/master; RED test, PR, review; gate css-sizing css-flexbox css-grid css-position css-images css-contain css-ui + others using aspect-ratio.
- Vertical margin cause (inline_layout.go:92,142,3839; lane 4's file) SENT to the orchestrator; it assigns the fix.
- When both fixes are on master: rebase LOU-1568, re-run tests + gate, review again.

## State
PR #828 https://github.com/iansmith/louis14/pull/828, head cd55bdf49, gate on that head: 4 groups exit 0. Three review rounds done, nothing left to fix. NOT to be merged until LOU-1492 and LOU-1572 are on master.
## Next
LOU-1492: branch fix/LOU-1492-aspect-ratio-min-size in the same worktree; notes ~/.claude/ticket-LOU-1492/RESUME.md, scratch ~/lane-scratch/lou1492.
Cleanup at the end: ~/lane-scratch/lou1568, ~/lane-scratch/lou1492, /tmp/lou1568-*, /tmp/png.py.

Numbers: page a 244 of 259 range cases match Chrome (0 before); page e 670 plain-box cases: 206 fixed, 0 broken.

## LOU-1572 (orchestrator, 2026-12-27): the vertical margin fix is mine, AFTER LOU-1492 and only after lane 4's #826 is on master (orchestrator will say when)
- Branch fix/LOU-1572-atomic-inline-margins-central-baseline from origin/master at that time.
- inline_layout.go: ONLY synthesizedInlineBaseline, atomicInlineAscent, atomicInlineMetrics and the code placing an atomic inline from that ascent.
- Fix all three edges (margin/border/content box lose margins on a central baseline), line-over/line-under sides, LayoutUnit division for size/2. logical_box_fragment.cc:52-83 is citable @ a9f50e52 and @ feb46ee8.
- Tests with Chrome numbers: unequal margins in vertical-lr and vertical-rl, negative margins, odd size, <button> (content box), text beside the box.
- Gate at least css-writing-modes css-inline css-ruby css-text-decor css-text css-ui css-flexbox.
Order: LOU-1568 PR+review (no merge) -> LOU-1492 -> LOU-1572 -> rebase LOU-1568, re-gate, re-review.
