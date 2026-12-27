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
// pixel that the top of the line rounds to. Halves round up, at negative
// positions too. The spans are Chrome 159's.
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
		for top, moved := range map[string]int{"0": 0, "0.4px": 0, "0.6px": 1, "-10.5px": -10} {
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
						want[i][0] = max(want[i][0]+moved, 0) // cut off at the top of the page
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

// The baseline of horizontal text rounds halves up at negative positions too.
// Only the lower part of the glyphs' 20px descent is on the page. The rows are
// Chrome 159's.
func TestHorizontalText_NegativeBaselineRoundsHalvesUp(t *testing.T) {
	for top, bottom := range map[string]int{"-90.5px": 10, "-90.6px": 9} {
		t.Run(top, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>
	body { margin: 0 }
	div { position: absolute; top: `+top+`; left: 0; font: 100px/1 Ahem; color: red }
</style><div>pp</div>`, 220, 40)
			want := [][2]int{{0, bottom}}
			if got := colorSpans(img, canvasRed, true, 0, 200); !slices.Equal(got, want) {
				t.Errorf("glyphs in rows %v, want %v", got, want)
			}
		})
	}
}

// Vertical text in an inline box that has a box fragment starts at the whole
// pixel that the top of that box rounds to, not the line's; an inline box with
// none, as one without a background, leaves the text where the line puts it. The
// spans are Chrome 159's.
func TestVerticalText_StartsAtAWholePixelOfItsInlineBox(t *testing.T) {
	const background, relative, plain = "background: lime", "position: relative", "color: red"
	for _, tt := range []struct {
		top, before, span string
		start             int // of the 40px of glyphs
	}{
		{"0", "10.2px", background, 10},
		{"0", "10.6px", background, 11},
		{"0.4px", "10.2px", background, 11},
		{"0.4px", "10.6px", background, 11},
		{"0.4px", "10.2px", relative, 11},
		// The line moves the text up by 0.4, to 10.
		{"0.4px", "10px", plain, 10},
		// The inline box around the text's own one has the background.
		{"0.4px", "10.2px", background + `"><span style="` + plain, 11},
	} {
		for _, orientation := range []string{"upright", "sideways"} {
			t.Run(tt.top+"/"+tt.before+"/"+tt.span+"/"+orientation, func(t *testing.T) {
				img := render.RenderPage(t, `<!DOCTYPE html><meta charset="utf-8"><style>
	body { margin: 0 }
	div { position: absolute; top: `+tt.top+`; left: 20px; writing-mode: vertical-rl; text-orientation: `+orientation+`; font: 20px/60px Ahem; color: red }
	b { display: inline-block; width: 5px; height: `+tt.before+` }
</style><div><b></b><span style="`+tt.span+`">ab</span></div>`, 100, 120)
				want := [][2]int{{tt.start, tt.start + 40}}
				if got := colorSpans(img, canvasRed, true, 0, 100); !slices.Equal(got, want) {
					t.Errorf("glyphs at %v, want %v", got, want)
				}
			})
		}
	}
}

// The two colors of a ligature that a highlight ends in meet where the moved
// text has the end, as the glyphs do. The spans are Chrome 159's.
func TestVerticalText_HighlightPartsMoveWithTheText(t *testing.T) {
	for _, tt := range []struct {
		style              string
		highlighted, plain [2]int // at top: 0
	}{
		{"text-orientation: sideways", [2]int{0, 36}, [2]int{36, 104}},
		{"writing-mode: sideways-lr", [2]int{68, 104}, [2]int{0, 68}},
	} {
		for top, moved := range map[string]int{"0": 0, "0.4px": 0, "0.6px": 1} {
			t.Run(tt.style+"/"+top, func(t *testing.T) {
				doc := render.ParsePage(t, spacedFacesPage+`<style>
	div { top: `+top+`; left: 20px; writing-mode: vertical-rl; `+tt.style+`; font: 40px/60px Serif; font-feature-settings: 'liga' 1; color: red; text-decoration: underline 6px; text-decoration-skip-ink: none }
	div::highlight(h) { color: blue }
</style><div id="d">office</div>`)
				highlightRange(doc, "highlight", doc.Root.ElementByID("d").Children[0], 0, 2)
				img, _ := render.RenderDocument(t, doc, 120, 140, render.WithEditingState())
				for _, painted := range []struct {
					c    color.RGBA
					want [2]int
				}{{color.RGBA{0, 0, 255, 255}, tt.highlighted}, {canvasRed, tt.plain}} {
					want := [][2]int{{painted.want[0] + moved, painted.want[1] + moved}}
					if got := colorSpans(img, painted.c, true, 0, 120); !slices.Equal(got, want) {
						t.Errorf("%v at %v, want %v", painted.c, got, want)
					}
				}
			})
		}
	}
}
