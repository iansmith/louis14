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

// An upright emphasis mark in vertical text is set down its cell from the
// ascent of the font that has its glyph, as the cell's own advance is that
// font's and as a horizontal mark sits on that font's metrics
// (Font::GetEmphasisMarkGlyphData's font is the one
// ShapeResultBloberizer::AddEmphasisMark adds the glyph with in every
// writing mode, platform/fonts/font.cc:112-127, :251-257;
// platform/fonts/shaping/shape_result_bloberizer.cc:237-264;
// ShapeResult::EmphasisMarkGlyphData, platform/fonts/shaping/
// shape_result.cc:957-969). An upright glyph's cell and its origin in the
// cell are its own font's: the font's height and its ascent when the font
// has no vertical metrics (OpenTypeVerticalData::AdvanceHeight and
// GetVerticalTranslationsForGlyphs, platform/fonts/opentype/
// open_type_vertical_data.cc:290-301, :355-356). All @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// Ahem has no U+25CF, so the mark of a 40px Ahem text is set in the serif
// fallback at 20px, whose ascent is not Ahem's 16px. The mark's cell is
// centered on the 40px character, which is where the reference centers an
// upright 20px serif U+25CF in a 40px line.
func TestUprightEmphasisMarkSitsOnMarkFontAscent(t *testing.T) {
	const vertical = `position:absolute;top:100px;left:100px;writing-mode:vertical-rl;text-orientation:upright;`
	top, bottom := inkRows(t, `<div style="`+vertical+`font:40px/40px Ahem;color:white;text-emphasis:filled circle black">X</div>`)
	wantTop, wantBottom := inkRows(t, `<div style="`+vertical+`height:40px;text-align:center;font:20px/22px serif">&#x25CF;</div>`)
	if top != wantTop || bottom != wantBottom {
		t.Errorf("mark ink rows %d-%d, want %d-%d: those of an upright serif mark centered on the character", top, bottom, wantTop, wantBottom)
	}
}
