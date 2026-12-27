# LOU-874, review round 3 (head 5adf464f): what is open

Probe: `round3_probe_test.go.txt` here; copy to `pkg/js/zz_probe_test.go`, run
`go test ./pkg/js -run TestZZ`, remove. Each case prints the scroll offset it gets.
All in `pkg/js/scroll_into_view.go`; none fails a WPT test in the 22 gated sections.

Confirmed by the probe:
1. `caretAtEdge`: an image or other atomic box before the first text in a block is ignored
   (2000px image then text: 3710, the text's place; should be the image's).
   The finding's empty `<p></p>` example is wrong: it has no height, so Blink puts no caret in it.
   Fix: go down to the first/last leaf that can hold a caret.
2. `caretAtEdge`: selection at (textarea or pre, child index) beside a text that starts or ends
   in line breaks: first line (1710), should be line 101 (3710).
   Fix: `caretInText` with offset 0 or len(Text) for a text child. `lineFrom` must also clamp
   to the last line: the last break in a <pre> makes no line (caret at (text, 101) gives 1710).
3. `selectionBounds` applied when the selection starts outside the control (select all, then
   textarea.focus()): 3200, should be 1710. Fix: only when the selection is inside element.
4. `caretInEmptyBlock` in vertical-rl: left end (0), should be the right end (2200).
   Fix: start at Right() - line height for vertical-rl and sideways-rl.
5. `inlinePart` beside an image in a vertical line: measured along x (0, should be about 1700),
   because IsVerticalText is set on text boxes only. sideways-lr: known follow-up.
7. `lineFrom`: a blank line in a later column than the nearest text: 2690, should be about 2310.

Refuted:
6. One character to several by text-transform: louis14 does not expand "ß"; the probe is right (5030).
9. Rounding with no scroll needed: Blink rounds the target offset whatever the delta
   (paint_layer_scrollable_area.cc:2567 @ feb46ee808abee961e9321277b70b55697d3f8ad).

Outside the file list:
8. `SelectTextControl` ignores a disabled fieldset (`pkg/html/text_control_element.go`), on master too.
10. `HTMLSpaces` literals in `pkg/html/parser.go:1505,1509` and `pkg/render/selection_paint.go:722`.
