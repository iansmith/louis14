package render_test

import (
	"image/color"
	"slices"
	"testing"

	"louis14/pkg/render"
)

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
	// An emphasis mark of an upright line is drawn the same way: its ink is
	// on the rows of the same character set as the ruby text of the marked
	// character.
	t.Run("emphasis mark", func(t *testing.T) {
		const style = upright + ";color:white"
		markTop, markBottom := rows(style+";text-emphasis:'&#x56fd;' black", "X")
		rubyTop, rubyBottom := rows(style, `<ruby>X<rt style="color:black">&#x56fd;</rt></ruby>`)
		if markTop != rubyTop || markBottom != rubyBottom {
			t.Errorf("mark ink rows %d-%d, want those of the ruby text, %d-%d", markTop, markBottom, rubyTop, rubyBottom)
		}
	})
}

// Vertical text, its decorations and its emphasis marks all start at the whole
// pixel that the top of the line rounds to. The spans are Chrome 159's.
func TestVerticalText_StartsAtAWholePixel(t *testing.T) {
	const (
		underline   = "text-decoration: underline 4px blue; text-decoration-skip-ink: none; text-underline-offset: 6px; "
		lineThrough = "text-decoration: line-through 4px blue; "
		emphasis    = "text-emphasis: 'I' blue; "
		upright     = "text-orientation: upright; "
		sideways    = "text-orientation: sideways; "
		sidewaysLR  = "writing-mode: sideways-lr; "
	)
	abc, marks := [][2]int{{0, 60}}, [][2]int{{5, 15}, {25, 35}, {45, 55}}
	for _, tt := range []struct {
		style, text  string
		glyphs, blue [][2]int // at top: 0
	}{
		{upright + underline, "abc", abc, abc},
		{upright + lineThrough, "abc", nil, abc},
		{upright + emphasis, "abc", abc, marks},
		{sideways + underline, "abc", abc, abc},
		{sidewaysLR + underline, "abc", [][2]int{{40, 100}}, [][2]int{{40, 100}}},
		// Sideways and upright runs: the underline has no gap between them.
		{underline, "ab一cd", nil, [][2]int{{0, 100}}},
	} {
		for top, moved := range map[string]int{"0": 0, "0.4px": 0, "0.6px": 1} {
			t.Run(tt.style+tt.text+"/"+top, func(t *testing.T) {
				img := render.RenderPage(t, `<!DOCTYPE html><meta charset="utf-8"><style>
	body { margin: 0 }
	div { position: absolute; top: `+top+`; left: 20px; height: 100px; writing-mode: vertical-rl; font: 20px/60px Ahem; color: red; `+tt.style+` }
</style><div>`+tt.text+`</div>`, 100, 120)
				for _, painted := range []struct {
					name string
					c    color.RGBA
					want [][2]int
				}{{"glyphs", canvasRed, tt.glyphs}, {"decoration or marks", color.RGBA{0, 0, 255, 255}, tt.blue}} {
					if painted.want == nil {
						continue
					}
					want := slices.Clone(painted.want)
					for i := range want {
						want[i][0] += moved
						want[i][1] += moved
					}
					if got := colorSpans(img, painted.c, true, 0, 100); !slices.Equal(got, want) {
						t.Errorf("%s at %v, want %v", painted.name, got, want)
					}
				}
			})
		}
	}
}
