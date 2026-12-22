package layout

import "testing"

// TestRubyBaseLine_JoinsLineMetrics: the inline boxes and text of a ruby
// base are items of the line the ruby is on, and size its line box like any
// other. Blink places a ruby column by re-entering the line's own
// HandleItemResults for the base line's results, with the inline box state
// the line has where the column starts
// (blink::LogicalLineBuilder::PlaceRubyColumn,
// third_party/blink/renderer/core/layout/inline/logical_line_builder.cc:598-600
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an inline box in the base
// computes its text metrics (HandleOpenTag, :355-370) and they are united
// into the line box when it closes.
//
// Each case is a line in a 400px `font: 16px/1 Ahem` block (ascent 13,
// descent 3) holding a ruby and then #m, a 10px inline-block whose bottom is
// on the baseline. Rects were measured in Chrome 157.0.8103.52. A 32px Ahem
// box is 26 above the baseline and 6 below; the 8px annotation sits on the
// base's em box, above the line box.
//
// css-ruby/ruby-base-different-size.html is the first case.
func TestRubyBaseLine_JoinsLineMetrics(t *testing.T) {
	m := rubyIB("m", 10, 10, "")
	big := `<span id="a" style="font-size:32px">X</span>`
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		// The larger base box's descent (6) is under the baseline: line 32,
		// plus the annotation's 8.
		{"larger rb beside a smaller one", `<ruby style="ruby-align:center"><rb id="a" style="font-size:32px">X</rb><rb id="b">X</rb><rt>x</rt><rt>x</rt></ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 40}, "a": {0, 8, 32, 32}, "b": {32, 21, 16, 16}, "m": {56, 24, 10, 10}}},
		{"larger span", `<ruby>` + big + `<rt>x</rt></ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 40}, "a": {0, 8, 32, 32}, "m": {32, 24, 10, 10}}},
		{"larger span, no annotation", `<ruby>` + big + `</ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 32}, "a": {0, 0, 32, 32}, "m": {32, 16, 10, 10}}},
		// The base box's leading counts: 40px line, baseline 12 + 13 down,
		// and the annotation fits inside the line box.
		{"span with a taller line-height", `<ruby><span id="a" style="line-height:40px">X</span><rt>x</rt></ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 40}, "a": {0, 12, 16, 16}, "m": {16, 15, 10, 10}}},
		{"rb with a taller line-height", `<ruby><rb id="a" style="line-height:2">X</rb><rt>x</rt></ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 32}, "a": {0, 8, 16, 16}, "m": {16, 11, 10, 10}}},
		// An empty inline box in the base counts as an empty one does
		// anywhere.
		{"empty larger span", `<ruby>X<span style="font-size:32px"></span><rt>x</rt></ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 32}, "m": {16, 16, 10, 10}}},
		// The box an atomic inline sits in counts, not only the atomic.
		{"larger span around an atomic inline", `<ruby><span style="font-size:32px">` + rubyIB("i", 10, 10, "") + `</span><rt>x</rt></ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 32}, "i": {0, 16, 10, 10}, "m": {10, 16, 10, 10}}},
		{"line-height: normal", `<div style="line-height:normal"><ruby>` + big + `<rt>x</rt></ruby>` + m + `</div>`,
			map[string]fragRect{"c": {0, 0, 400, 40}, "a": {0, 8, 32, 32}, "m": {32, 24, 10, 10}}},
		// The line after the ruby's starts below its full line box.
		{"followed by a line", `<ruby>` + big + `<rt>x</rt></ruby>` + m + `<br>X`,
			map[string]fragRect{"c": {0, 0, 400, 56}, "a": {0, 8, 32, 32}, "m": {32, 24, 10, 10}}},
		{"wrapped to a second line", `<div style="width:60px"><ruby>` + big + `<rt>x</rt></ruby> <ruby>X<rt>x</rt></ruby> X` + m + `</div>`,
			map[string]fragRect{"c": {0, 0, 400, 64}, "a": {0, 8, 32, 32}, "m": {48, 51, 10, 10}}},
		// Vertical lines: the block is 40 wide (32 + the annotation), the
		// base at its line-under side.
		{"vertical-rl", `<div style="writing-mode:vertical-rl;height:200px"><ruby>` + big + `<rt>x</rt></ruby>` + m + `</div>`,
			map[string]fragRect{"a": {0, 0, 32, 32}, "m": {11, 32, 10, 10}}},
		{"vertical-lr", `<div style="writing-mode:vertical-lr;height:200px"><ruby>` + big + `<rt>x</rt></ruby>` + m + `</div>`,
			map[string]fragRect{"a": {0, 0, 32, 32}, "m": {11, 32, 10, 10}}},
		// Already right: a base smaller than the ruby, and a ruby whose own
		// font is the larger one.
		{"smaller span", `<ruby><span id="a" style="font-size:8px">X</span><rt>x</rt></ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 17}, "a": {0, 8, 8, 8}, "m": {8, 4, 10, 10}}},
		{"larger ruby", `<ruby id="a" style="font-size:32px">X<rt>x</rt></ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 48}, "a": {0, 16, 32, 32}, "m": {32, 32, 10, 10}}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}

// TestRubyBaseLine_TopBottomAlignedIsNotCountedTwice pins a stand-in, not
// Blink's result (css-ruby decision log S25): text in a ruby base that is
// `vertical-align: top` or `bottom`, or inside a box that is, is still put on
// the line's baseline by the ruby sub-line emitter, and the base's em height
// is measured from that baseline to place the annotation. So such items must
// not also grow the line box as line-box-aligned content (handleRubyBase in
// computeLineMetricsEx): the line would hold both the baseline-aligned box
// and room for an aligned one. Until the emitter and
// RubyBlockPositionCalculator.PlaceLines place them against the line box
// edge, they add nothing to the line's metrics, as before base-line results
// joined them.
//
// Chrome 157 aligns them: each annotated case is 40px tall with #a at y 8 and
// #m at y 11 (top) or 27 (bottom); the one without an annotation is 32px tall
// with #m at y 3, which louis14 gives too. An atomic inline with its own vertical-align: top is
// already placed that way, and so is a whole ruby in a top- or bottom-aligned
// inline box: the box's vertical-align moves the column
// (InlineLayoutStateStack::ApplyBaselineShift), and the annotation goes on
// the em height of the base where it then is (ComputeEmHeight,
// ruby_utils.cc:82-108 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Those
// cases have Chrome's rects.
func TestRubyBaseLine_TopBottomAlignedIsNotCountedTwice(t *testing.T) {
	m := rubyIB("m", 10, 10, "")
	big := `<span id="a" style="font-size:32px">X</span>`
	standIn := map[string]fragRect{"c": {0, 0, 400, 37}, "a": {0, 8, 32, 32}, "m": {32, 24, 10, 10}}
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		{"top-aligned span in the base", `<ruby><span id="a" style="font-size:32px;vertical-align:top">X</span><rt>x</rt></ruby>` + m, standIn},
		{"bottom-aligned span in the base", `<ruby><span id="a" style="font-size:32px;vertical-align:bottom">X</span><rt>x</rt></ruby>` + m, standIn},
		{"ruby in a top-aligned span", `<span style="vertical-align:top"><ruby>` + big + `<rt>x</rt></ruby></span>` + m,
			map[string]fragRect{"c": {0, 0, 400, 40}, "a": {0, 8, 32, 32}, "m": {32, 11, 10, 10}}},
		{"ruby in a bottom-aligned span", `<span style="vertical-align:bottom"><ruby>` + big + `<rt>x</rt></ruby></span>` + m,
			map[string]fragRect{"c": {0, 0, 400, 40}, "a": {0, 8, 32, 32}, "m": {32, 27, 10, 10}}},
		// Chrome's rects: a column without ruby-text is items of the line,
		// not a ruby sub-line (LineBreaker::HandleRuby, line_breaker.cc
		// :3328-3331 @ a9f50e52), so the span is top-aligned as anywhere.
		{"top-aligned span, no annotation", `<ruby><span id="a" style="font-size:32px;vertical-align:top">X</span></ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 32}, "a": {0, 0, 32, 32}, "m": {32, 3, 10, 10}}},
		{"top-aligned atomic inline", `<ruby>` + rubyIB("a", 10, 32, "vertical-align:top") + `<rt>x</rt></ruby>` + m,
			map[string]fragRect{"c": {0, 0, 400, 40}, "a": {0, 8, 10, 32}, "m": {10, 11, 10, 10}}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}
