package layout

import "testing"

// A relatively positioned inline box in a ruby base or annotation line moves
// its text, its own box and the atomic inlines in it by its offset, as it
// does on any line, and so does a box the ruby is in: Blink builds a ruby
// column's lines with the line's own box states (LogicalLineBuilder::
// PlaceRubyColumn and PlaceRubyAnnotation, third_party/blink/renderer/core/
// layout/inline/logical_line_builder.cc:550-680 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and applies the boxes' relative
// offsets to their children afterwards (InlineLayoutStateStack::
// ApplyRelativePositioning, inline_box_state.cc:940-985, same SHA).
//
// An annotation line starts from the offset accumulated at the column's
// first base item (`&accumulated_offsets[logical_column->start_index]`,
// :979-983; start_index is the line box's size before the base's items,
// logical_line_builder.cc:589), so it follows a relative box that holds the
// start of the base, and no other box of the base.
//
// WPT css-contain/contain-paint-008.html moves the ::after of an rt this
// way. Without the offsets the base text is at (0,8) and the 8px annotation
// text, centred over the 32px base, at (0,0): it has the insets with it
// (applyLeftAndRightExpansion).
func TestRubyRelativeOffset(t *testing.T) {
	const rel = "position:relative;left:10px;top:3px"
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		{"box in the annotation", `<ruby><span id="b">XX</span><rt><span id="s" style="` + rel + `">Y</span></rt></ruby>`, map[string]fragRect{
			"b": {0, 8, 32, 16}, "s": {10, 3, 32, 8},
		}},
		{"the ruby text box", `<ruby><span id="b">XX</span><rt id="t" style="` + rel + `"><span id="s">Y</span></rt></ruby>`, map[string]fragRect{
			"b": {0, 8, 32, 16}, "t": {10, 3, 32, 8}, "s": {10, 3, 32, 8},
		}},
		{"box in the base", `<ruby><span id="b" style="` + rel + `">XX</span><rt><span id="s">Y</span></rt></ruby>`, map[string]fragRect{
			"b": {10, 11, 32, 16}, "s": {10, 3, 32, 8},
		}},
		{"box in the base, not at its start", `<ruby>X<span id="b" style="` + rel + `">X</span><rt><span id="s">Y</span></rt></ruby>`, map[string]fragRect{
			"b": {26, 11, 16, 16}, "s": {0, 0, 32, 8},
		}},
		{"nested boxes", `<ruby><span id="b">XX</span><rt style="` + rel + `"><span id="s" style="` + rel + `">Y</span></rt></ruby>`, map[string]fragRect{
			"s": {20, 6, 32, 8},
		}},
		{"the ruby box", `<ruby style="` + rel + `"><span id="b">XX</span><rt><span id="s">Y</span></rt></ruby>`, map[string]fragRect{
			"b": {10, 11, 32, 16}, "s": {10, 3, 32, 8},
		}},
		// Collapsed white space before the box is not an item, so the box
		// still holds the base's start.
		{"box in the base, after collapsed white space", `<ruby> <span id="b" style="` + rel + `">XX</span><rt><span id="s">Y</span></rt></ruby>`, map[string]fragRect{
			"b": {10, 11, 32, 16}, "s": {10, 3, 32, 8},
		}},
		// With no base item the annotation starts with the offset of the
		// boxes the column is in (louis14's choice, see
		// emitSubLineTextFragments).
		{"empty base", `<span style="` + rel + `"><ruby><rt><span id="s">Y</span></rt></ruby></span>`, map[string]fragRect{
			"s": {10, 3, 8, 8},
		}},
		// Flipped lines: the offsets are physical, the annotation is on the
		// right of the base. Without them the base is at (0,0) and the
		// annotation at (16,0).
		{"vertical-lr, box in the annotation", `<div style="writing-mode:vertical-lr"><ruby><span id="b">XX</span><rt><span id="s" style="` + rel + `">Y</span></rt></ruby></div>`, map[string]fragRect{
			"b": {0, 0, 16, 32}, "s": {26, 3, 8, 32},
		}},
		{"vertical-lr, box in the base", `<div style="writing-mode:vertical-lr"><ruby><span id="b" style="` + rel + `">XX</span><rt><span id="s">Y</span></rt></ruby></div>`, map[string]fragRect{
			"b": {10, 3, 16, 32}, "s": {26, 3, 8, 32},
		}},
		{"atomic inline in a box", `<ruby><span id="b">XX</span><rt><span style="` + rel + `">` + rubyIB("i", 4, 4, "") + `</span></rt></ruby>`, map[string]fragRect{
			"b": {0, 4, 32, 16}, "i": {24, 3, 4, 4},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}
