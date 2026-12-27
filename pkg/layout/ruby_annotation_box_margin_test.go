package layout

import "testing"

// TestRubyAnnotationBoxMargins: the margins of a ruby text box move its
// annotation and are part of its ruby line. In the inline direction they
// are part of the annotation line, as an inline box's are of any line. In
// the block direction, the metrics of the ruby line of an annotation whose
// box has block-axis margins, borders or padding are that box with its
// margins, not the em height of its items (RubyBlockPositionCalculator::
// RubyLine::UpdateMetrics, third_party/blink/renderer/core/layout/inline/
// ruby_utils.cc:1385-1404; InlineLayoutStateStack::
// AnnotationBoxBlockAxisMargins, inline_box_state.cc:629-642, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	metrics_.Unite({-item.BlockOffset() + margins->first,
//	                item.BlockEndOffset() + margins->second});
//
// 16px/1 Ahem: the line box and the base's em height are 13 above and 3
// below the baseline; the annotation box is 8px Ahem, 6 above and 2 below
// its baseline. With `margin: 10px` its ruby line is 16 above and 12 below
// that baseline, so the line is 13 + 28 above the base's baseline and 44
// tall, the box is 10px from the top, and 10px into a column as wide as the
// annotation line, 10 + 8 + 10, in which the base is centered (without
// inline margins the 8px box is centered over the 16px base). In vertical
// text the baseline is central (the base 8 and the box 4 on each side) and
// the line-under margin is the left one.
func TestRubyAnnotationBoxMargins(t *testing.T) {
	column := func(rubyStyle, rtStyle string) string {
		return `<ruby style="` + rubyStyle + `"><span id="b">X</span><rt id="t" style="` + rtStyle + `">X</rt></ruby>`
	}
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		{"over", column("", "margin:10px"), map[string]fragRect{
			"c": {0, 0, 400, 44}, "t": {10, 10, 8, 8}, "b": {0, 28, 28, 16},
		}},
		{"over, line-over margin", column("", "margin-top:10px"), map[string]fragRect{
			"c": {0, 0, 400, 34}, "t": {0, 10, 16, 8}, "b": {0, 18, 16, 16},
		}},
		{"over, line-under margin", column("", "margin-bottom:10px"), map[string]fragRect{
			"c": {0, 0, 400, 34}, "t": {0, 0, 16, 8}, "b": {0, 18, 16, 16},
		}},
		// Padding alone also makes the box the ruby line's metrics, with
		// margins of zero. The box's own rect is not pinned: louis14's
		// sub-line boxes carry their font box, without border and padding.
		{"over, padding", column("", "padding-bottom:10px"), map[string]fragRect{
			"c": {0, 0, 400, 34}, "b": {0, 18, 16, 16},
		}},
		{"under", column("ruby-position:under", "margin:10px"), map[string]fragRect{
			"c": {0, 0, 400, 44}, "b": {0, 0, 28, 16}, "t": {10, 26, 8, 8},
		}},
		{"vertical-lr", `<div id="v" style="writing-mode:vertical-lr;height:100px">` + column("", "margin:10px") + `</div>`, map[string]fragRect{
			"v": {0, 0, 44, 100}, "b": {0, 0, 16, 28}, "t": {26, 10, 8, 8},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}

// A 5px annotation on the central baseline has 3px of its em height on the
// line-over side and 2px on the line-under side (ComputeEmHeight moves the
// height by the fragment's offset, whose central ascent is an integer:
// third_party/blink/renderer/core/layout/inline/ruby_utils.cc:101-104 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In vertical-lr line-under is
// the block-start, so the annotation sits its 2px, not its 3px, past the
// base's em box: it starts where the 10px base ends, as it does when its box
// has margins (WPT css-ruby/ruby-annotation-with-margin.html compares the
// two).
func TestRubyAnnotationEmHeight_VerticalLROddSize(t *testing.T) {
	expectRubyRects(t, `<div id="v" style="writing-mode:vertical-lr;height:100px;font:10px Ahem">`+
		`<ruby><span id="b">X</span><rt id="t">X</rt></ruby></div>`, map[string]fragRect{
		"v": {0, 0, 15, 100}, "b": {0, 0, 10, 10}, "t": {10, 0, 5, 10},
	})
}
