# LOU-874 re-plan 1: the caret's place by Blink's chain

Replaces `caretRect`, `caretAtEdge`, `caretBeside`, `inlinePart`,
`caretInEmptyBlock`, `caretInText` and `lineFrom` in
`pkg/js/scroll_into_view.go`. Also `pkg/layout/layout_view.go`:
`PrimaryFontHeight` for the caret's height.

## Blink vetting log

Read 2026-12-23 at the pin `a9f50e522efa9005e6ec765a9a785c74f5c2c86b` and at
Chrome 159 `feb46ee808abee961e9321277b70b55697d3f8ad`. Line numbers below are
`pin / 159`, one number when equal. Paths are under
`third_party/blink/renderer/core/`. The 159 form is ported.

Names that differ from the re-plan request:

- The caret rect code is `layout/inline/caret_rect.cc`.
- Between steps 1 and 2 Blink has `ComputeInlineAdjustedPosition`
  (`editing/inline_box_position.cc`) and `AdjustForInlineCaretPosition`
  (`editing/local_caret_rect.cc`).
- The empty block's rect is `LayoutBlock::LocalCaretRect`, which calls
  `LayoutBoxModelObject::LocalCaretRectForEmptyElement`.
- Finding 3 is not in `FocusController`: the control's own
  `UpdateSelectionOnFocus` override calls
  `TextControlElement::RestoreCachedSelection`.

## Steps

1. **Position and iterator.** `PositionTemplate` (`editing/position.cc` 159:
   EditingPositionOf :71, ComputeEditingOffset :268) and
   `PositionIteratorAlgorithm` (`editing/position_iterator.cc`:
   DeprecatedComputePosition :89, ComputePosition :115, Increment :155,
   Decrement :232).
2. **Canonical position** (findings 1, 2, 5). `editing/visible_units.cc`:
   CanonicalPosition :138, MostBackwardCaretPosition :696 / :693,
   MostForwardCaretPosition :883 / :880, IsVisuallyEquivalentCandidate
   :1074 / :1071, AtEditingBoundary :1055 / :1052,
   EndsOfNodeAreVisuallyDistinctPositions :564 / :561,
   HasRenderedNonAnonymousDescendantsWithHeight :442 / :439. Next and previous
   candidate: `editing/editing_utilities.cc` :397 / :398, :492 / :491.
3. **The selection.** ComputeVisibleSelection (`editing/visible_selection.cc`
   :68 / :67) makes both ends canonical, and an end without a place takes the
   other's. FrameSelection::ComputeRectToScroll (`editing/frame_selection.cc`
   :1328 / :1426): a caret gives AbsoluteCaretBounds, a range
   LayoutSelection::AbsoluteSelectionBounds (`editing/layout_selection.cc`
   :1004 / :1002), clipped by each ancestor's overflow clip. RevealSelection
   (:1343 / :1441) does nothing for an empty rect and starts at the start
   node's EnclosingBox.
4. **To an inline position.** ComputeInlineAdjustedPosition
   (`editing/inline_box_position.cc` :133), AdjustBlockFlowPositionToInline
   (:94), AdjustForInlineCaretPosition (`editing/local_caret_rect.cc` :53).
5. **To a place in the fragments** (findings 1, 2, 7).
   ComputeInlineCaretPosition (`layout/inline/inline_caret_position.cc` :384,
   :422), with BeforeBox, AfterBox and AtTextOffset; it walks the items of all
   the fragments, columns included. TryResolveInlineCaretPositionInTextFragment
   :92, ...ByBoxFragmentSide :173, BetterCandidateBetween :270.
6. **To a rect** (finding 5). ComputeLocalCaretRect
   (`layout/inline/caret_rect.cc` :413): at a text offset :221 (clamped, :69),
   by a box's side :290 (block size of the line). The writing mode is applied
   once, here. `LocalCaretRectOfPosition` (`local_caret_rect.cc` :87).
7. **No inline position** (finding 4). LayoutBlock::LocalCaretRect
   (`layout/layout_block.cc` :508 / :424), LayoutBox::LocalCaretRect
   (`layout/layout_box.cc` :3123 / :3044), LocalCaretRectForEmptyElement
   (`layout/layout_box_model_object.cc` :842 / :849).
8. **Finding 3.** A selection that starts outside a text control is replaced
   before the reveal by the control's cached one:
   `html/forms/html_text_area_element.cc` :399 / :402,
   `html/forms/text_control_element.cc` :870 / :923. louis14 keeps no cached
   selection: the caret then is at the control's start.

## Not represented in louis14 (for a follow-up ticket)

- **Source offsets of text boxes** (`OffsetMapping`). Boxes are matched to the
  node's text by character. Wrong when `text-transform` changes the length, and
  the place of a collapsed space at a soft wrap is inferred.
- `<br>` has no box: its place is inferred from the lines of its block.
- A control's cached selection; `<input>`'s inner editor and the text in it (a
  centred line stands for it).
- `BidiAdjustment` is ported, but not for a caret beside an atomic box or an
  inline with edges (no level there), and the boxes of one text node are mapped
  in visual order.
- `user-select` (`IsSelectable`) and grapheme clusters (characters are used).
- `::first-letter`; `text-combine-upright`; SVG text scaling.
- The flat tree: the DOM tree is walked, so a slot's order is not followed.
- `display: marquee` objects, display locking, `caret-shape`.
- The StartOfLine branch of `VisiblePosition::Create`
  (`visible_position.cc:93` @ 159), for an upstream affinity: selections made
  by script are downstream.
- `pkg/render/frame_caret.go` places the painted caret by its own simpler
  rule. One chain should serve both.

## Expected values of the tests

Every expected offset in `TestFocusRevealsCaretPlace` and in the new cases of
`TestFocusScrollsIntoView` was read from Chrome 159.0.8154.59 headless with the
repo's fonts; the same test file passes there. None comes only from reading
Blink. Existing cases Chrome contradicted were corrected: "after an image"
4750 to 4709; a range with no character and one entirely clipped away do not
scroll.

## Outcome

Head `bafac7d3`. Review round 1 after the re-plan: six findings, fixed. Round 2:
seven findings outside those six and three also wrong on master, all confirmed in
Chrome 159, not fixed (the orchestrator closed the search for differences).
Reproducing forms and values: PR #745, "Open after review" and "Follow-ups".
Script that measures them in both engines: `/home/ubuntu/lane-scratch/c15/verify2/`
(`run.py TestZZVerify` for Chrome, `go test -overlay ov.json` for louis14).

## Outcome, second round (2026-12-23)

Head `e3fe3caa` (pushed). The seven findings of round 2 are fixed: every form
gives Chrome 159's offsets. Gate over the same 22 sections: 2 fixed, 1 new
failure, `css-inline/empty-span-scroll` (LOU-1205).

Review round 3 of 3, on `bafac7d3..e3fe3caa`: three blocking findings, all
reproduced, not fixed (the orchestrator's rule: stop and report).

1. `addBidi` panics on a byte that is not valid UTF-8: it counts
   `utf8.RuneLen` of the decoded U+FFFD (3) for 1 byte. Count the bytes read.
2. `selectionVisualRect` takes the first line of the block from the floating
   `::first-letter`'s own box. Take the first line in the same parent box as
   the item's line.
3. `emptyInlineRect`, "alone in its line": uses the block's content box, not
   the space beside a float.

Not blocking: quadratic time for thousands of nested empty inlines; empty
`<rt>`; `<tbody>`, `<colgroup>` and `<col>` without a box.
Forms: `/home/ubuntu/lane-scratch/c15/m/r3blk.txt` (run `m.py r3blk.txt -a`
there) and `/home/ubuntu/lane-scratch/c15/r3/bad.html` (the crash).
