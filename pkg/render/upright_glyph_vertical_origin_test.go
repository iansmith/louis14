package render_test

import "testing"

// An upright glyph of a vertical line is drawn with its baseline at its own
// font's vertical origin below the top of its cell, not at the primary
// font's ascent: HarfBuzz subtracts the origin Blink's
// HarfBuzzGetGlyphVerticalOrigin returns (platform/fonts/shaping/
// harfbuzz_face.cc:271-291 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) from
// the glyph's offset, and that origin comes from OpenTypeVerticalData::
// GetVerticalTranslationsForGlyphs (platform/fonts/opentype/
// open_type_vertical_data.cc:303-358 @ the same SHA).
//
// The text is 50px Ahem, whose ascent is 40px. Ahem has no ideograph:
// U+56FD is drawn in Noto Sans CJK (pkg/text's
// TestShapeUprightVertical_GlyphOffset has that), whose VORG table gives it
// a vertical origin of 880/1000 em, 44px below the top of the cell. Set
// horizontally in a 50px line the same glyph sits on Ahem's baseline, 40px
// below the top: upright, it is the same ink 4px lower.
func TestUprightGlyphDrawnAtItsFontsVerticalOrigin(t *testing.T) {
	rows := func(style, text string) (top, bottom int) {
		t.Helper()
		return inkRows(t, `<div style="position:absolute;top:20px;left:20px;font:50px/50px Ahem;`+style+`">`+text+`</div>`)
	}
	const upright = "writing-mode:vertical-rl;text-orientation:upright"
	t.Run("fallback font with VORG", func(t *testing.T) {
		hTop, hBottom := rows("", "&#x56fd;")
		vTop, vBottom := rows(upright, "&#x56fd;")
		if vTop != hTop+4 || vBottom != hBottom+4 {
			t.Errorf("upright ink rows %d-%d, horizontal %d-%d: want the upright ink 4px below the horizontal ink",
				vTop, vBottom, hTop, hBottom)
		}
	})
	// Ahem has no vhea table: its glyph's origin is Ahem's ascent, 40px,
	// and X (40px above the baseline, 10px below) fills its cell.
	t.Run("font without vertical metrics", func(t *testing.T) {
		if top, bottom := rows(upright, "X"); top != 20 || bottom != 69 {
			t.Errorf("upright X ink rows %d-%d, want 20-69", top, bottom)
		}
	})
	// An emphasis mark of an upright line is not placed by a vertical
	// origin: the center of its glyph's bounds is on the middle of its
	// character (TestUprightEmphasisMarkInkIsCenteredOnItsCharacter). The
	// same character as the ruby text of the marked one is in a cell on
	// its vertical origin, here one row further down the line, as Chrome
	// 159 has the marks of css-text-decor/
	// text-emphasis-position-over-left-002.xht one row above the ruby text
	// of its reference.
	t.Run("emphasis mark", func(t *testing.T) {
		const style = upright + ";color:white"
		markTop, markBottom := rows(style+";text-emphasis:'&#x56fd;' black", "X")
		rubyTop, rubyBottom := rows(style, `<ruby>X<rt style="color:black">&#x56fd;</rt></ruby>`)
		if markTop != rubyTop-1 || markBottom != rubyBottom-1 {
			t.Errorf("mark ink rows %d-%d, want one row above those of the ruby text, %d-%d", markTop, markBottom, rubyTop, rubyBottom)
		}
	})
}
