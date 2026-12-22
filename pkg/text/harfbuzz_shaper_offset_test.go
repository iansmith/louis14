package text

import (
	"slices"
	"testing"

	"mazarin/textshape"
)

// foldXOffsets moves a spacing glyph's x offset into the advances, keeping
// every glyph's place and the sum of the advances of the glyphs a font
// keeps.
func TestFoldXOffsets(t *testing.T) {
	g := func(gid uint32, advance, offset int32) textshape.ShapedGlyph {
		return textshape.ShapedGlyph{GID: gid, XAdvance: advance, XOffset: offset}
	}
	for _, tc := range []struct {
		name   string
		shaped []textshape.ShapedGlyph
		want   []float64
	}{
		// A kern-table pair: half the kern on each glyph, the second as an
		// offset. The first glyph takes the whole kern.
		{"pair", []textshape.ShapedGlyph{g(3, 455, 0), g(36, 1423, -56)}, []float64{399.0 / 64, 1479.0 / 64}},
		// A mark between the two: the offset goes to the spacing glyph
		// before the mark.
		{"mark between", []textshape.ShapedGlyph{g(3, 455, 0), g(700, 0, -20), g(36, 1423, -56)}, []float64{399.0 / 64, 0, 1479.0 / 64}},
		// The glyph before is .notdef, which font fallback replaces: its
		// advance is not this font's to change, and nothing is folded.
		{"after .notdef", []textshape.ShapedGlyph{g(0, 1593, 0), g(36, 1423, -56)}, []float64{1593.0 / 64, 1423.0 / 64}},
		{".notdef with an offset", []textshape.ShapedGlyph{g(3, 455, 0), g(0, 1593, -56)}, []float64{455.0 / 64, 1593.0 / 64}},
		{"after a mark on .notdef", []textshape.ShapedGlyph{g(0, 1593, 0), g(700, 0, 0), g(36, 1423, -56)}, []float64{1593.0 / 64, 0, 1423.0 / 64}},
		// A run's first glyph and a mark keep their advances.
		{"first glyph", []textshape.ShapedGlyph{g(36, 1423, -56), g(37, 1366, 0)}, []float64{1423.0 / 64, 1366.0 / 64}},
		{"mark", []textshape.ShapedGlyph{g(36, 1423, 0), g(700, 0, -300)}, []float64{1423.0 / 64, 0}},
	} {
		glyphs := make([]ShapeResultGlyph, len(tc.shaped))
		for i, sg := range tc.shaped {
			glyphs[i].Advance = float64(sg.XAdvance) / 64
		}
		foldXOffsets(glyphs, tc.shaped)
		got := make([]float64, len(glyphs))
		for i := range glyphs {
			got[i] = glyphs[i].Advance
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: advances %v, want %v", tc.name, got, tc.want)
		}
	}
}
