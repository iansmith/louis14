# LOU-1545 (lane 4) — resume
Branch to cut from origin/master: fix/LOU-1545-inline-box-font-height (after LOU-1571's PR is open).
Finding: every inline box (and the ::first-line band) on a line taller than its font is painted line-high. 54 cases vs Chrome 159:
~/lane-scratch/lou1545 (gen.py cases, run.sh compares chrome/old/new; apply.py makes the createLineBoxEx change).
Fix: createLineBoxEx: always font box at maxAscent - ascent + baselineShift; ::first-line band likewise; firstLineStyleResolver.open must
block background-* (not inherited) or a larger span in ::first-line paints a second band.
inline_layout_ruby.go emitInlineBox has the same band: lane 3's file, permission asked in the orchestrator thread.
- 2026-12-27: branch pushed with the RED commit. Next: apply.py on inline_layout.go + ruby band removal, tidy comments, fix commit. Paused for LOU-1571's round-1 fix.

- 2026-12-27: fix committed and pushed on the branch (see git log). Gate: `bash ~/lane-scratch/lou1545/gate.sh ~/lane-scratch/lou1545/gate`. css-pseudo/first-letter-001 fails newly: Chrome fails it on wpt.fyi, and Chrome 159 with LiberationSerif paints the same 26 red pixels (line gap). Next: PR, link, /code-review high (max 3), report to c2821784-...
- PR #832 open, head 9eb8520d9. Review round 1 (of 3): (1) override fonts: solved by #831, merge #831 first (45/45 cases with both, ~/lane-scratch/lou1545/mrg); (2) `background: inherit` under ::first-line: fix ready in ~/lane-scratch/lou1545/inh (inline_layout.go, style.go, cascade.go; 18/18 cases), needs the orchestrator's yes for pkg/css (asked). Then RED test, fix, gate (gate.sh) on the final head, pr.md (GATEPLACE), round 2.
- Follow-ups: border/padding of an inline box in a ruby base not painted; box in <rt> is as wide as its text, Chrome as the column.
- 2026-12-27, later: the orchestrator allowed the pkg/css edits; round 1's finding 2 is fixed and pushed: cc639945d RED, b9f5391b4 fix (17+9 unit cases ok, pkg/css, layout, render ok). Early check on b9f5391b4 of css-pseudo css-transitions css-inline css-text: ~/lane-scratch/lou1545/early.log.
  NEXT: wait for the orchestrator's message that #831 is on master (with the new baseline name). Then: fetch, rebase onto origin/master, targeted tests, `git push --force-with-lease=fix/LOU-1545-inline-box-font-height:<SHA of origin/branch>`, gate.sh (css-transitions added) on the final head, /code-review high 832 round 2 of 3, pr.md (GATEPLACE) -> gh pr edit 832, report.

## 2026-12-27, after #831 (read this first)
- Early css-pseudo check on b9f5391b4: 7 target-text tests Chrome passes failed newly. Cause: ::target-text / ::highlight() backgrounds were as high as the line; Blink does that for ::selection only. Orchestrator approved the fix in this PR.
- Rebased onto 7e7d0ed43, pushed. Commits 5 and 6 are new since b9f5391b4: 6faaea256 (RED), 7910b0691 (fix; render.go backgroundRect, selection_paint.go comments). Commits 1-4 unchanged (git range-diff all "=").
- Gate: `bash ~/lane-scratch/lou1545/gate.sh ~/lane-scratch/lou1545/gate1` on 7910b0691, running; then /code-review high 832 round 2 of 3, pr.md (GATEPLACE), final report.
- Only first-letter-001 may fail newly in css-pseudo (Chrome fails it with the same 26 pixels).
- No css-highlight-api section in our testdata.
- Follow-up noticed: selectionRectCrossAxis unites with the line box only when the text's direct parent is the line box; Blink always does.

### Gate 1 on 7910b0691 and review round 2 (done, waiting for the orchestrator)
- b, c, d exit 0. a exit 1: 14 css-ui/caret-shape-block-* tests Chrome passes fail newly (4 CSS2 tests too, Chrome fails those).
- Cause of the 14: `caretBlockExtent` (pkg/render/frame_caret.go) makes the caret as high as the line at line-height normal; Blink uses the text fragment's own block size (caret_rect.cc:85-98 @ a9f50e52). That is LOU-960. Tried through an overlay (~/lane-scratch/lou1545/car): both calls -> crossAxisOriginExtent; css-ui back to the 2 baseline failures, pkg/render green. Needs a go: removes caretBlockExtent and its TestCaretBlockExtent_ tests.
- Review round 2: (1) confirmed in Chrome, animated background + inherit + ::first-line (hl/anim2.html), proposed as follow-up; (2),(3) pre-existing, follow-ups; (4) true: the selection_paint.go comment edits (highlightPainter.crossOrigin, selectionRectCrossAxis, crossAxisOriginExtent) are NOT in 7910b0691, still to do.
- Sent to the orchestrator 2026-12-27: go for the caret fix (and removal of the 5 TestCaretBlockExtent_ tests)? finding 1 as follow-up? WAITING; nothing committed or pushed.
- Prepared outside the tree: ~/lane-scratch/lou1545/car/frame_caret_block_size_test.go (RED test, 9 cases = Chrome 159; 6 red with the old rule, all green with the fix), car/frame_caret.go.txt (fix; still to do on top: delete caretBlockExtent, fix the comment at :171-175), car/red.json / green.json overlays, car/gen.py makes the Chrome pages.
- After the go: commit RED, then the fix + selection_paint.go comments + drop TestCaretBlockExtent_*; push; gate.sh into gate2; review round 3 (last); pr.md; report.
- New follow-ups seen: (a) before a text in an inline box with a box of its own (padding), Chrome's block caret is 1ch of the caret's own text (MoveToNext lands on the box, not text), louis14 takes the next text's character; (b) a contenteditable that is itself display:inline paints no caret in louis14, Chrome does.

### After the go (2026-12-27)
- Go for the caret fix here; finding 1 etc. are follow-ups. Do NOT rebase (merge-base stays 7e7d0ed43). Pushed: d8e0246cf (RED), 6f80e1184 (fix + comment fixes + TestCaretBlockExtent_ converted). Gate 2 in ~/lane-scratch/lou1545/gate2.
- LOU-960: nothing of its Fix list remains but its "measure the full corpus" (gate sections only here). Blink's ComputeLocalCaretRectByBoxSide (caret beside an atomic inline, line height) has no counterpart in louis14.
- Review round 3 on 6f80e1184 (last): no blocker, 10 findings, all also at the merge-base; follow-ups:
  1. underscore caret on the wrong side in vertical-rl/sideways-rl/sideways-lr (frame_caret.go:233)
  2. font box 1px off at fractional sizes: Ahem 13.3px 14 (Chrome)/13, 15.5px 15/16, 16.6px 16/17; Liberation Serif 12.5px 14/15 (reviewer's guess: ascent/descent rounding)
  3. ::first-line gradient painted again by an inline box with background: inherit; Chrome does not (colours, url() match)
  4. ::first-line background on a text-fit line uses the scaled font (Chrome the unscaled): 20 vs 70px
  5. ::first-line background includes hanging preserved spaces: 40 vs 140px
  6. block caret in RTL text: next item should be the previous one (inline_caret_position.go:50)
  7. block caret before raised text in vertical-rl/sideways-rl: Chrome mirrors the offset
  8. block caret in text-combine-upright: Chrome (180,0)-(191,20), louis (190,0)-(210,20)
  9. text-box: trim-both does not trim an inline box's background: 16 vs 20px
  10. bar caret in sideways-lr 1px high: y 80 vs 79
- Also seen: the `hidden` attribute does not hide (text gets a box); a caret in text inside display:none paints nothing, Chrome paints an empty block's caret.
- Gate 2 on 6f80e1184: a, b, c, d exit 0 (gate2/ here). PR text updated. Waiting for the orchestrator's merge. Scratch directories lou1571 and lou1545 deleted; needed files are in this directory. FOLLOW-UPS.md has the pages.
