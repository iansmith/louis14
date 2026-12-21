package text

import "testing"

// A text-emphasis mark is drawn in the first of the Font's fonts that has
// its glyph, as the mark's shape result says (ShapeResult::
// EmphasisMarkGlyphData, platform/fonts/shaping/shape_result.cc:957-969 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): Ahem has X and no U+25CF,
// which falls back to serif.
func TestEmphasisMarkFontPath(t *testing.T) {
	fc := DefaultFontConfig()
	ahem := fc.NewFontForPath(fc.Ahem)
	serif := bundled("LiberationSerif-Regular.ttf")
	if GlyphForCharacter(fc.Ahem, 16, '\u25CF') != 0 || GlyphForCharacter(serif, 16, '\u25CF') == 0 {
		t.Fatal("test premise: U+25CF is in Liberation Serif and not in Ahem")
	}
	for _, tc := range []struct{ mark, want string }{
		{"X", fc.Ahem},
		{"\u25CF", serif},
		{"", ""},
	} {
		if got := ahem.EmphasisMarkFontPath(tc.mark, 16); got != tc.want {
			t.Errorf("EmphasisMarkFontPath(%q) = %q, want %q", tc.mark, got, tc.want)
		}
	}
}
