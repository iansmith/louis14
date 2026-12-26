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
func TestShapeUprightVertical_MarkOffset(t *testing.T) {
	const size = 40
	fontPath := bundled("LiberationSerif-Regular.ttf")
	shape := func(s glyphShaper, str string) (base, mark ShapeResultGlyph) {
		t.Helper()
		glyphs, ok := s.shapeItem(fontPath, textshape.ShapingParams{Text: str})
		if !ok || len(glyphs) != 2 || glyphs[1].Advance != 0 {
			t.Fatalf("%+q: glyphs %+v, want a base and a mark with no advance", str, glyphs)
		}
		return glyphs[0], glyphs[1]
	}
	for _, tc := range []struct {
		name, text string
		placed     bool
	}{
		{"placed", "x\u0323", true},
		// The base is the one glyph of U+1E8D, which has no anchor.
		{"not placed", "x\u0323\u0308", false},
		// The base is U+1EA1, and the mark is a part of U+00E4.
		{"not placed, from a composed letter", "\u00e4\u0323", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hBase, hMark := shape(horizontalGlyphShaper(size, nil), tc.text)
			if placed := hMark.OffsetX != 0 || hMark.OffsetY != 0; placed != tc.placed {
				t.Fatalf("test premise: in horizontal text the mark is %+v, want placed = %v", hMark, tc.placed)
			}
			base, mark := shape(uprightVerticalGlyphShaper(size, nil), tc.text)
			// From the base's origin, with the advance between them.
			wantX, wantY := hBase.Advance+hMark.OffsetX, hMark.OffsetY
			if !tc.placed {
				face := fontPlatformData{fontPath: fontPath, size: size}.GetHarfBuzzFace()
				vd := face.VerticalData()
				x, y := vd.GetVerticalTranslationsForGlyph(Glyph(mark.Glyph), face.glyphBoundsY(vd))
				wantX, wantY = x-base.OffsetX, base.Advance-y-base.OffsetY
			}
			gotX, gotY := mark.OffsetX-base.OffsetX, base.Advance+mark.OffsetY-base.OffsetY
			// HarfBuzz's positions are in 1/64ths of a pixel.
			if math.Abs(gotX-wantX) > 0.05 || math.Abs(gotY-wantY) > 0.05 {
				t.Errorf("the mark is at (%v, %v) from its base, want (%v, %v)", gotX, gotY, wantX, wantY)
			}
		})
	}
}
