package render_test

import (
	"testing"

	"louis14/pkg/render"
)

// inkRows renders body black on white and returns its first and last row
// with ink.
func inkRows(t *testing.T, body string) (top, bottom int) {
	t.Helper()
	ink := inkBounds(render.RenderPage(t, `<!DOCTYPE html><html><body style="margin:0;background:white;color:black">`+body+`</body></html>`, 200, 200))
	if ink.Empty() {
		t.Fatal("nothing painted")
	}
	return ink.Min.Y, ink.Max.Y - 1
}

// An emphasis mark sits on the descent of the font that has its glyph, not
// on the primary font's (Font::EmphasisMarkDescent reading
// GetEmphasisMarkGlyphData's font, platform/fonts/font.cc:251-281;
// ShapeResult::EmphasisMarkGlyphData, platform/fonts/shaping/
// shape_result.cc:957-969; TextPainter::SetEmphasisMark,
// core/paint/text_painter.cc:543-545; all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Ahem has no U+25CF, so the mark of a 40px Ahem text is set in the serif
// fallback at 20px, whose normalized typo descent is 4.77 where Ahem's is
// 4. The text's top is at 120 (the line grows 20px for the mark) and its
// em-height adjustment is 0, so the mark's baseline is at
// 120 + floor(-4.77) = 115, where the reference puts a 20px serif U+25CF:
// its line is 22px high with the baseline 18px down.
func TestEmphasisMarkSitsOnMarkFontDescent(t *testing.T) {
	top, bottom := inkRows(t, `<div style="position:absolute;top:100px;font:40px/40px Ahem;color:white;text-emphasis:filled circle black">X</div>`)
	wantTop, wantBottom := inkRows(t, `<div style="position:absolute;top:97px;font:20px/22px serif">&#x25CF;</div>`)
	if top != wantTop || bottom != wantBottom {
		t.Errorf("mark ink rows %d-%d, want %d-%d: those of a serif mark with its baseline at 115", top, bottom, wantTop, wantBottom)
	}
}

// An upright emphasis mark in vertical text has the ink of its glyph, in
// the font that has it, centered on the middle of its character along the
// line, in whatever font that is and wherever the glyph sits on that font's
// baseline (ShapeResultBloberizer::AddEmphasisMark adds the glyph of
// Font::GetEmphasisMarkGlyphData's font, when the font and the mark's
// rotation are upright, at mid_glyph_offset - glyph_center.y(), glyph_center
// being the center of that font's BoundsForGlyph:
// platform/fonts/shaping/shape_result_bloberizer.cc:237-264,
// :563-580; platform/fonts/font.cc:112-127, :251-257;
// ShapeResult::EmphasisMarkGlyphData, platform/fonts/shaping/
// shape_result.cc:957-969; all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// The 40px Ahem character is rows 100-139, so its middle is row 120. Ahem's
// p is the descent box below the baseline; Ahem has neither U+FE45, the
// sesame, nor U+56FD, which a CJK fallback font with vertical origins
// draws, nor U+25CF, which the serif fallback draws. Skia draws the glyph
// at whole pixels and its bounds are whole pixels, so the ink's center is
// within half a pixel of the middle.
//
// The mark is not set in a cell as the ruby text of its character would
// be: a 20px U+56FD as ruby text is one row further down the line, as
// Chrome 159 has the marks of css-text-decor/
// text-emphasis-position-over-left-002.xht one row above the ruby text of
// its reference.
func TestUprightEmphasisMarkInkIsCenteredOnItsCharacter(t *testing.T) {
	const middle = 120
	// The character is centered on the same rows as the base of a ruby,
	// whose one-character ruby text is shorter than it.
	for _, text := range []string{"X", "<ruby>X<rt>X</rt></ruby>"} {
		for _, mark := range []string{"p", "\uFE45", "\u56FD", "\u25CF"} {
			top, bottom := inkRows(t, `<div style="position:absolute;top:100px;left:100px;writing-mode:vertical-rl;text-orientation:upright;font:40px/40px Ahem;color:white;text-emphasis:'`+mark+`' black">`+text+`</div>`)
			if center := float64(top+bottom+1) / 2; center < middle-0.5 || center > middle+0.5 {
				t.Errorf("%s, mark %q: ink rows %d-%d, centered on %.1f, want on %d", text, mark, top, bottom, center, middle)
			}
		}
	}
}
