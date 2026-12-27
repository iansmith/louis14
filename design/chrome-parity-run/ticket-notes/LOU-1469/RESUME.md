# LOU-1469 resume notes
Worktree: /home/ubuntu/.t3/worktrees/louis14/t3-3efe0216-eb66c72c12afce8b
Branch: fix/LOU-1469-unidirectional-rtl (from origin/master 664dcd7d; baseline scratch/baseline-664dcd7d exists)

## Settled (ICU ubidi.cpp/ubidiimp.h @ d3c612f4, Chrome 159; probes in work/probe.py, oof.html)
1. Direction is decided for the WHOLE text, not per paragraph (brief's try is wrong for multi-line).
2. Raw flags (getDirProps): every class, FSI also LRI/RLI, surrogate BN, L/R per paragraph level. If mixed and
   explicit/isolate codes: flags recomputed by X1-X8: codes->BN; LRI/RLI->ON|LR(level)|LRI/RLI; PDI->ON|LR; a char at a
   new level adds that level's embedding/override flag; override -> L/R except S, WS, ON; then paraLevel if MASK_EMBEDDING.
3. LTR result: all levels 0 (Blink disables bidi; decided on text WITHOUT out-of-flow ORCs, inline_node.cc:1347-1361).
4. One-direction: no L1 pass, every char (controls, trailing space) at paragraph level.

## Progress
- [ ] RED tests  - [ ] implement  - [ ] ICU differential  - [ ] gate  - [ ] PR  - [ ] review

Update: RED commit f9d53572 done. Implementation in pkg/layout/bidi.go done (uncommitted until next commit):
direction matches ICU 74 on ~600k fuzz strings (/tmp/lou1469-fuzz/). Next: /simplify, commit, gate
(MAX_SLOTS=2, baseline-664dcd7d exists), PR, /code-review high.
Out of scope, to report: computeEmbeddingLevels pops embeddings on an unmatched PDI (X6a says ignore);
line_truncator.go isMixedInLtrParagraph duplicates directionFromFlags (file not held).

Update 2: implementation committed 4d2441bc (after /simplify) and pushed. ICU fuzz: direction and one-direction levels
100% match; mixed-direction levels identical to the old code. Gate running (two halves, out /tmp/lou1469-gate/a|b,
a.txt/b.txt; a = css-text css-writing-modes css-text-decor, b = css2 css-ruby css-pseudo). Then: PR, /code-review high.

Update 3 (final): PR https://github.com/iansmith/louis14/pull/787, head 55a09f59. Gate PASS on that head.
3 review rounds done; round 3 left one real finding (plaintext + stray PDI inside an override; P2 scan should skip
unmatched PDIs in ResolveBidiLevelsPlaintext), so per COMMON.md: stopped, reported, no more code changes. Never merge.

Re-plan 1 (orchestrator: fix the round-3 finding in PR 787). Done: merged origin/master 89275b5d (7067a495), RED
ba6c1818, fix 4d3e9c3f (pushed). ICU compare over 2.4M strings (/tmp/lou1469-fuzz/: gen3.py, api_test.go, total.py):
plaintext 0 right->wrong; ltr 1 + rtl 1 right->wrong, both from the paragraph separator's level (orchestrator files it).
Chrome 159 compare in /tmp/lou1469-chrome/: matches within 1px. /code-review on 7067a495..4d3e9c3f: clean.
Running: gate on 4d3e9c3f, out /tmp/lou1469-gate/a|b (a.txt, b.txt). Then: update PR body, final report. Never merge.
Gate PASS on 4d3e9c3f (merge-base 89275b5d). PR 787 body updated. Re-plan 1 complete; reported. Never merge.
