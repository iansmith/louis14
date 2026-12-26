package text

import (
	"math"
	"testing"

	"mazarin/textshape"
)

// A mark that the font places on its base is in the same place on it in
// upright text as in horizontal text: the offset HarfBuzz gives an attached
// mark holds the offset of its base, whose vertical origin the font callback
// returned (HarfBuzzGetGlyphVerticalOrigin, platform/fonts/shaping/
// harfbuzz_face.cc:271-291 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). One
// the font has no place for is at its own vertical origin, as every glyph is.
//
// HarfBuzz leaves the marks of Indic scripts and of Khmer their advances, so
// a mark is as far from its base as the glyphs between them advance.
func TestShapeUprightVertical_MarkOffset(t *testing.T) {
	const (
		size       = 40
		serif      = "LiberationSerif-Regular.ttf"
		devanagari = "NotoSansDevanagari-Regular.ttf"
		khmer      = "NotoSansKhmer-Regular.ttf"
	)
	for _, tc := range []struct {
		name, font, text string
		glyphs           int
		placed           bool
	}{
		{"placed", serif, "x\u0323", 2, true},
		// The base is the one glyph of U+1E8D, which has no anchor.
		{"not placed", serif, "x\u0323\u0308", 2, false},
		// The base is U+1EA1, and the mark is a part of U+00E4.
		{"not placed, from a composed letter", serif, "\u00e4\u0323", 2, false},
		{"placed, with an advance", devanagari, "\u0915\u0902", 2, true},
		// The base is the glyph of a conjunct, which has no anchor.
		{"not placed, with an advance", devanagari, "\u0915\u094d\u0937\u0902", 2, false},
		// HarfBuzz puts a dotted circle before a mark with no base.
		{"not placed, on a dotted circle", devanagari, "\u0902", 2, false},
		// The mark is a consonant's subscript form.
		{"placed, a subscript consonant", khmer, "\u1780\u17d2\u1781", 2, true},
		{"placed, after another mark", khmer, "\u1780\u17d2\u1781\u17b7", 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fontPath := bundled(tc.font)
			shape := func(s glyphShaper) (glyphs []ShapeResultGlyph, base, mark ShapeResultGlyph) {
				t.Helper()
				glyphs, ok := s.shapeItem(fontPath, textshape.ShapingParams{Text: tc.text})
				if !ok || len(glyphs) != tc.glyphs {
					t.Fatalf("%+q: glyphs %+v, want %d", tc.text, glyphs, tc.glyphs)
				}
				return glyphs, glyphs[0], glyphs[len(glyphs)-1]
			}
			horizontal, hBase, hMark := shape(horizontalGlyphShaper(size, nil))
			if placed := hMark.OffsetX != 0 || hMark.OffsetY != 0; placed != tc.placed {
				t.Fatalf("test premise: in horizontal text the mark is %+v, want placed = %v", hMark, tc.placed)
			}
			glyphs, base, mark := shape(uprightVerticalGlyphShaper(size, nil))
			between := sumAdvances(glyphs[:len(glyphs)-1])
			// From the base's origin, with the advances between them.
			wantX, wantY := sumAdvances(horizontal[:len(horizontal)-1])+hMark.OffsetX-hBase.OffsetX, hMark.OffsetY-hBase.OffsetY
			if !tc.placed {
				face := fontPlatformData{fontPath: fontPath, size: size}.GetHarfBuzzFace()
				vd := face.VerticalData()
				x, y := vd.GetVerticalTranslationsForGlyph(Glyph(mark.Glyph), face.glyphBoundsY(vd))
				wantX, wantY = x-base.OffsetX, between-y-base.OffsetY
			}
			gotX, gotY := mark.OffsetX-base.OffsetX, between+mark.OffsetY-base.OffsetY
			// HarfBuzz's positions are in 1/64ths of a pixel.
			if math.Abs(gotX-wantX) > 0.05 || math.Abs(gotY-wantY) > 0.05 {
				t.Errorf("the mark is at (%v, %v) from its base, want (%v, %v)", gotX, gotY, wantX, wantY)
			}
		})
	}
}
