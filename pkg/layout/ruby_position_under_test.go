package layout

import "testing"

// TestRubyPositionUnder: `ruby-position: under` puts a ruby annotation on
// the line-under side of its base, and the line grows on that side to hold
// it. Blink places the under ruby lines from the base's em height downward
// (RubyBlockPositionCalculator::PlaceLines, third_party/blink/renderer/core/
// layout/inline/ruby_utils.cc:1108-1130 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//	LayoutUnit offset = em_height.descent;
//	FontHeight metrics = ruby_line->UpdateMetrics();
//	offset += metrics.ascent;            // the ruby line's baseline
//	offset += metrics.descent;
//	annotation_metrics_.descent = offset;
//
// and the annotation's reach past the line box is the line's block-end
// annotation overflow (ComputeAnnotationOverflow, :818-826, :860-863;
// InlineLayoutAlgorithm::SetAnnotationOverflow, inline_layout_algorithm.cc:
// 981-992), block-start in flipped lines. The position is the ruby's
// (LineBreaker::AddRubyColumnResult, line_breaker.cc:3599-3603).
//
// 16px/1 Ahem: the line box and the base's em height are 13 above and 3
// below the baseline. The annotation is 8px Ahem, whose em height is 6
// above and 2 below. An under annotation is therefore 3..11 below the
// baseline (y 16..24 with the baseline at 13) and the line is 24 tall; an
// over one is 13..21 above it. In vertical text the baseline is central:
// the line box is 8 on each side and the annotation 4, so an under
// annotation is the 8px on the line-under side, the physical left, of a
// 24px line.
func TestRubyPositionUnder(t *testing.T) {
	column := func(style string) string {
		return `<ruby style="` + style + `"><span id="b">X</span><rt id="t">X</rt></ruby>`
	}
	under := column("ruby-position:under")
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		{"over", column(""), map[string]fragRect{
			"c": {0, 0, 400, 24}, "b": {0, 8, 16, 16}, "t": {0, 0, 16, 8},
		}},
		{"under", under, map[string]fragRect{
			"c": {0, 0, 400, 24}, "b": {0, 0, 16, 16}, "t": {0, 16, 16, 8},
		}},
		// The position inherits from the block.
		{"under, inherited", `<div style="ruby-position:under">` + column("") + `</div>`, map[string]fragRect{
			"b": {0, 0, 16, 16}, "t": {0, 16, 16, 8},
		}},
		// Over and under annotations of one line are separate ruby lines.
		{"over and under", `<ruby>X<rt id="o">X</rt></ruby>` + under, map[string]fragRect{
			"c": {0, 0, 400, 32}, "o": {0, 0, 16, 8}, "b": {16, 8, 16, 16}, "t": {16, 24, 16, 8},
		}},
		{"vertical-rl", `<div id="v" style="writing-mode:vertical-rl;height:100px">` + under + `</div>`, map[string]fragRect{
			"v": {0, 0, 24, 100}, "b": {8, 0, 16, 16}, "t": {0, 0, 8, 16},
		}},
		{"vertical-lr", `<div id="v" style="writing-mode:vertical-lr;height:100px">` + under + `</div>`, map[string]fragRect{
			"v": {0, 0, 24, 100}, "b": {8, 0, 16, 16}, "t": {0, 0, 8, 16},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}

// TestTextEmphasisPositionUnder: emphasis marks on the line-under side grow
// the line on that side, as an under ruby annotation does. Blink adds the
// mark's height past the item's under edge, moved by its annotation descent
// (ComputeAnnotationOverflow, ruby_utils.cc:777-781 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the descent is the em-height
// adjustment of the under edge, SetTextEmphasisAnnotationMetrics, :898-941,
// AdjustTextOverUnderOffsetsForEmHeight, :36-79).
//
// 16px/1 Ahem: the text is 13 above and 3 below the baseline, with no
// em-height adjustment (its normalized typo descent, 3.2, is not less than
// its descent). The mark is 8px Ahem, 6.4 + 1.6 = 8 tall (its normalized
// typo metrics, not rounded as an em height is), so the line is
// 3 + 8 = 11 below the baseline and 24 tall, and the text stays at its top.
// In vertical text (central baseline, 8 on each side, the mark 8) `left` is
// the line-under side.
func TestTextEmphasisPositionUnder(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		{"over", `<span id="e" style="text-emphasis:circle">X</span>`, map[string]fragRect{
			"c": {0, 0, 400, 24}, "e": {0, 8, 16, 16},
		}},
		{"under", `<span id="e" style="text-emphasis:circle;text-emphasis-position:under right">X</span>`, map[string]fragRect{
			"c": {0, 0, 400, 24}, "e": {0, 0, 16, 16},
		}},
		// `auto`, the initial value, is under in horizontal Chinese text
		// (ComputedStyle::GetTextEmphasisLineLogicalSide, core/style/
		// computed_style.cc:2091-2101, same SHA), whatever the tag's case.
		{"auto, zh", `<span id="e" lang="zH-Hant" style="text-emphasis:circle">X</span>`, map[string]fragRect{
			"c": {0, 0, 400, 24}, "e": {0, 0, 16, 16},
		}},
		{"auto, ja", `<span id="e" lang="ja" style="text-emphasis:circle">X</span>`, map[string]fragRect{
			"e": {0, 8, 16, 16},
		}},
		{"over, zh", `<span id="e" lang="zh" style="text-emphasis:circle;text-emphasis-position:over right">X</span>`, map[string]fragRect{
			"e": {0, 8, 16, 16},
		}},
		{"vertical-rl, auto, zh", `<div lang="zh" style="writing-mode:vertical-rl;height:100px"><span id="e" style="text-emphasis:circle">X</span></div>`, map[string]fragRect{
			"e": {0, 0, 16, 16},
		}},
		{"vertical-rl, left", `<div style="writing-mode:vertical-rl;height:100px"><span id="e" style="text-emphasis:circle;text-emphasis-position:over left">X</span></div>`, map[string]fragRect{
			"e": {8, 0, 16, 16},
		}},
		{"vertical-lr, left", `<div style="writing-mode:vertical-lr;height:100px"><span id="e" style="text-emphasis:circle;text-emphasis-position:over left">X</span></div>`, map[string]fragRect{
			"e": {8, 0, 16, 16},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}

// TestIsMacrolanguageChinese: the primary subtag decides, without regard to
// case (ComputeisMacrolanguageChinese, third_party/blink/renderer/platform/
// text/layout_locale.cc:33-53 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestIsMacrolanguageChinese(t *testing.T) {
	for locale, want := range map[string]bool{
		"zh": true, "ZH-tw": true, "yue": true, "cmn-Hans-CN": true,
		"": false, "ja": false, "zha": false, "en-zh": false,
	} {
		if got := isMacrolanguageChinese(locale); got != want {
			t.Errorf("isMacrolanguageChinese(%q) = %v, want %v", locale, got, want)
		}
	}
}
