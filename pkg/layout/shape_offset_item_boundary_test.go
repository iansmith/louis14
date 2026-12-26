package layout

import (
	"testing"

	"louis14/pkg/text"
)

// glyphAdvancesBefore is the sum of the advances of the glyphs of result whose
// characters come before the byte offset end.
func glyphAdvancesBefore(result *text.ShapeResult, end int) (w float64) {
	for _, run := range result.Runs {
		for _, g := range run.Glyphs {
			if g.CharacterIndex < end {
				w += g.Advance
			}
		}
	}
	return w
}

// A glyph is drawn at the same place whatever other script or fallback font
// is in the text before it: Blink shapes each script by itself
// (HarfBuzzShaper::Shape with the ranges of a RunSegmenter, harfbuzz_shaper.cc:1091 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so the kerning of a Latin word
// is that of the font for Latin, and not the half advance, half x offset
// HarfBuzz gives when it takes the text for Han.
func TestGlyphOriginIndependentOfFallbackRun(t *testing.T) {
	const word, size = "AVAVA", 32
	font := resolveFont(makeStyle("display", "block", "font-size", "32px"), text.DefaultFontConfig())
	alone := font.Shape(word, nil, size, nil)
	for _, before := range []string{"\u6C34 ", "\u6C34", "\u05D0 "} {
		result := font.Shape(before+word, nil, size, nil)
		x := glyphAdvancesBefore(font.Shape(before, nil, size, nil), len(before))
		for i := range word {
			if got, want := originOf(result, len(before)+i), x+originOf(alone, i); got != want {
				t.Errorf("%q: glyph %d of the word is drawn at %v, want %v", before+word, i, got, want)
			}
		}
		if got, want := result.Width, x+alone.Width; got != want {
			t.Errorf("%q: width %v, want %v", before+word, got, want)
		}
	}
}

// originOf is where the glyph of the character at offset is drawn in result,
// left-to-right text: after the advances before it, and its own x offset.
func originOf(result *text.ShapeResult, offset int) float64 {
	x := glyphAdvancesBefore(result, offset)
	for _, run := range result.Runs {
		for _, g := range run.Glyphs {
			if g.CharacterIndex == offset {
				return x + g.OffsetX
			}
		}
	}
	return x
}

// A glyph a feature places by itself keeps its advances: palt gives "（" a
// shorter advance and an x offset, the same wherever the glyph stands.
func TestSinglePositioningOffsetIsNotFolded(t *testing.T) {
	style := makeStyle("display", "block", "font-family", "Noto Sans CJK SC", "font-size", "32px", "font-feature-settings", `"palt"`)
	font := resolveFont(style, text.DefaultFontConfig())
	features := text.GetFontFeatures(style)

	const first, second = "あ", "（"
	plain := font.Shape(second, nil, 32, nil).Width
	alone := font.Shape(second, nil, 32, features).Width
	if alone >= plain {
		t.Fatalf("palt does not shorten %q: %v with it, %v without", second, alone, plain)
	}
	want := font.Shape(first, nil, 32, features).Width
	both := font.Shape(first+second, nil, 32, features)
	if got := glyphAdvancesBefore(both, len(first)); got != want {
		t.Errorf("%q advances %v before %q, %v alone", first, got, second, want)
	}
	if got := both.Width; got != want+alone {
		t.Errorf("width %v, want %v", got, want+alone)
	}
}
