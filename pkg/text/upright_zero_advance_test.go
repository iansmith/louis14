package text

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// A character that HarfBuzz gives no advance has none in upright text
// either: a default-ignorable one, and a combining mark of GDEF or of its
// Unicode category. HarfBuzz asks the font for a glyph's vertical advance
// and then sets both advances of such a glyph to zero (go-text/typesetting
// v0.3.4 harfbuzz/ot_shape.go:635, :486, zeroMarkWidthsByGdef and
// zeroWidthDefaultIgnorables). Chrome 159, Noto Serif 200px upright:
// "a&shy;b", "xx", "x\u0301x", "x\u200Dx" and "x\u2060x" are all 546px;
// Noto Sans CJK, mixed: "日&shy;本", "日&shy;" + "本" and "日\u3099本" are all
// 400px.
func TestShape_UprightZeroAdvance(t *testing.T) {
	const size = 20
	width := func(s string, orientation css.FontOrientation) float64 {
		return NewHarfBuzzShaper(s).Shape(latinFont(), FontDescription{Size: size, Orientation: orientation},
			geometry.DirectionLTR, 0, len(s)).Width
	}
	for _, tc := range []struct {
		name, text, without string
		orientation         css.FontOrientation
	}{
		{"soft hyphen", "a\u00ADb", "ab", css.FontOrientationVerticalUpright},
		{"soft hyphen at the end", "日本\u00AD", "日本", css.FontOrientationVerticalUpright},
		{"soft hyphen between ideographs", "日\u00AD本", "日本", css.FontOrientationVerticalMixed},
		{"word joiner", "x\u2060x", "xx", css.FontOrientationVerticalUpright},
		{"zero-width joiner", "x\u200Dx", "xx", css.FontOrientationVerticalUpright},
		{"combining accent", "x\u0301x", "xx", css.FontOrientationVerticalUpright},
		{"combining voiced sound mark", "日\u3099本", "日本", css.FontOrientationVerticalMixed},
	} {
		if got, want := width(tc.text, tc.orientation), width(tc.without, tc.orientation); got != want || want == 0 {
			t.Errorf("%s: %q is %v long, want the %v of %q", tc.name, tc.text, got, want, tc.without)
		}
	}
}
