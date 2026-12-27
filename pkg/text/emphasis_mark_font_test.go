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

// A mark of small-caps text is drawn without the size-adjust of its face, as
// Blink draws every mark (SimpleFontData::CreateScaledFontData,
// platform/fonts/simple_font_data.cc:311-319 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and a mark of other text still with
// it: each is measured with the font that it is drawn in.
func TestEmphasisMarkFontPath_SizeAdjust(t *testing.T) {
	fr := NewFontRegistry()
	path := sizeAdjustFace(t, fr, "size-adjust: 50%;")
	font := DefaultFontConfig().NewFontForPath(path)
	for caps, want := range map[FontVariantCaps]float64{FontVariantCapsNormal: 20, FontVariantCapsSmallCaps: 40} {
		markPath := font.withVariantCaps(caps, false).EmphasisMarkFontPath("1", 80)
		if got := EffectiveFontSize(markPath, 40); got != want {
			t.Errorf("caps %v: the font of a mark at 40px is %vpx large, want %v", caps, got, want)
		}
	}
}
