# LOU-1295 (#786), re-plan 2: text fragments know their text range

You are right that `holdsCaret` guesses, and `fix-round3.patch` is one more guess: **do not use the patch as code.** Keep its test rows. Port what Blink stores instead.

## Why Blink needs no soft-hyphen rule
(read by the orchestrator at `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`; confirm the lines at `feb46ee808abee961e9321277b70b55697d3f8ad` before you cite them)
- Every text fragment has its range in the inline formatting context's text (`FragmentItem::TextOffset`, `StartOffset`, `EndOffset`, `core/layout/inline/fragment_item.h:448-450`). The soft hyphen is in that range though it shows nothing.
- The hyphen is generated text and never holds the caret (`TryResolveInlineCaretPositionInTextFragment`, `inline_caret_position.cc:92-98`).
- An offset inside a fragment's range resolves at once. At its start it resolves unless the fragment is the line's first logical leaf after a soft wrap; at its end unless it is the line's **last logical leaf** before a soft wrap (`CanResolveInlineCaretPositionBeforeFragment` :49, `...AfterFragment` :70). Otherwise it is only a candidate, and a later fragment may be better.
- So after a soft hyphen the line broke at, the visible hyphen is the last leaf, not the text: the caret stays on that line. After a soft hyphen that shows no hyphen, the next line's start wins. This is my reading of the source; check it against your measured rows first, on paper, before you write code. If a row contradicts it, find out why in the source.

## The work
1. **Layout**: a text fragment and its box carry their text range (Blink's names), set where the fragment is emitted (`inline_layout.go`, the `pieces(r)` loop and the ruby one; `piece.start`/`piece.end` are already there), copied in `fragmentToBox`. Split segments (`segmentFontOrientation`, justification, bidi) each carry their own part of the range: together they cover the piece with no gap or overlap, soft hyphens included.
2. **A text result that shows nothing** (only soft hyphens, which the loop skips today) still gives a fragment with its range, no text and no size. It must paint nothing and change no line height, decoration, overflow, hit test, selection or ruby result. This covers the hyphen alone on its line, `hyphenate-character: ''`, and the soft hyphen that ends one text node and starts a line.
3. **Caret**: replace `holdsCaret` with a port of the functions above under their Blink names. Map the DOM offset to the text range through the transform's offset map with soft hyphens kept. Keep to what the caret does today otherwise: downstream affinity, bar and block shapes, the line-break and collapsed-space cases as on `master` unless the port corrects them and Chrome 159 agrees.
4. Delete `holdsCaret`, the source-text search, and `holdsHyphenOf` if nothing else uses it.

The bidi adjustment (`NeedsBidiAdjustment`, `AdjustInlineCaretPositionForBidiText`) stays out, as does moving selection painting to the ranges: both are follow-ups. Leave the selection code's behaviour as it is.

## Files
Those of your original brief, plus `render/frame_caret.go` (whole file now) and `collectTextBoxesForNode` wherever it is used. Nobody else holds them. Grid files, `js/` and new files in `pkg/text` belong to other lanes.

## Order
1. Merge `origin/master` (now `e4ee6add`, #787 changed `bidi.go`); baseline `/home/ubuntu/louis14/scratch/baseline-e4ee6add`.
2. RED commit: your 8 new rows, the empty-hyphen case, a hyphen-only line in `vertical-rl` and in a right-to-left block, and layout tests of the ranges (cover without gap; a text of only soft hyphens). Expected values measured in Chrome 159.
3. Implementation. All 169 earlier rows must hold. Where one changes, Chrome decides.
4. **Compare at random before the review**: generate small `contenteditable` pages (Ahem; soft hyphens, spaces, newlines, `white-space` normal/pre/pre-wrap, `hyphens` manual/none, two text nodes, narrow widths) and compare the caret at every offset in Chrome 159, at `master` and at your head. Target: no page right at `master` and wrong at your head. Report the counts. This is meant to find what three review rounds found one at a time.
5. `/simplify`, gate on the same nine sections, `/code-review high`, at most 3 rounds, PR body (remove the "open regressions" part once they are gone).

This is the last re-plan before the question goes to Ian. If the review still finds a regression against `master` in the caret after two rounds, stop there and report, and say whether the rest of the PR could merge without the caret part.
