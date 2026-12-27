# LOU-1586 text-spacing-trim, line edges (S7 PR 3)
Branch feat/LOU-1586-text-spacing-trim-line-edges from origin/master 778e4ee88. Worktree: ~/.t3/worktrees/louis14/t3-3637d122-a4bddfe3aab9676b. Scratch: ~/lane-scratch/lou1586 (delete at the end).
## State
- [x] RED commit 1767b7cce
- [x] implementation commit 69845f87c (/simplify done, targeted tests green, 3 WPT tests pass)
- [x] 9,000 generated cases against Chrome 159; benchmark against 778e4ee88
- [x] gate on 69845f87c: 7 sections, all exit 0 (logs here); PR https://github.com/iansmith/louis14/pull/838; /code-review high round 1: no findings. Scratch deleted. Only the merge is left (orchestrator).
## Benchmark (100 paragraphs, best of 15 runs of 5, ms, 778e4ee88 -> 69845f87c; same binary twice differs by up to 1.3%)
Latin 73.36 -> 73.27; curly quotes 80.53 -> 81.08; CJK with punctuation 71.92 -> 72.14 (median +1.5%, allocs 189940 -> 193752); CJK without 63.93 -> 63.63; CJK punctuation trim-start 74.95 -> 76.89 (+2.6%); Latin trim-start 72.02 -> 72.24. Allocations of Latin and plain CJK are unchanged.
## Decisions / facts from Chrome 159
- The breaker reads font.TextSpacingTrim(); no setter.
- Paragraph-start halving is lost when a line end is reshaped from the paragraph start, as Blink. Ported.
- A line with both a halved start and end shaped as one can be too wide (quirk, ported).
- A full stop or comma is not halved at a line end (MaybeHanKerningClose false).
## Rows of the RED tests that were replaced (say so in the PR)
justify (no CJK justification), text-wrap: pretty (greedy here), bdo rtl (no bidi controls in the text content), two render pages.
## Follow-ups (report only)
CJK justification opportunities; text-wrap: pretty; bidi control characters in the inline text content.
