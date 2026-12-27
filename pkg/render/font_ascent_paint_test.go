package render_test

import (
	"fmt"
	"image"
	"testing"

	"louis14/pkg/render"
)

// overridingAhem is Ahem with an ascent of 14px and a descent of 5px at 12px,
// where the font's own are 10px and 2px (9.6 and 2.4, rounded).
const overridingAhem = `<style>@font-face{font-family:Over;src:url(Ahem.ttf);ascent-override:120%;descent-override:43%}</style>`

// Text and its decorations are painted from the whole-pixel ascent and
// descent layout places the text's box by, the font face's ascent-override
// and descent-override included (FontMetrics::AscentDescentWithHacks,
// platform/fonts/font_metrics.cc:63-66, :116-118, read by
// TextFragmentPainter::Paint, core/paint/text_fragment_painter.cc:517-518,
// both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The rows are Chrome 159's.
func TestTextPaintsAtRoundedFontAscent(t *testing.T) {
	const line = "color:transparent;text-decoration:1px black "
	for _, c := range []struct {
		name, style string
		rows        [4][2]int // first and last row of ink at top 10, 10.25, 10.5 and 10.65px
	}{
		{"text", "", [4][2]int{{10, 21}, {10, 21}, {11, 22}, {11, 22}}},
		{"overline", line + "overline", [4][2]int{{9, 9}, {9, 9}, {10, 10}, {10, 10}}},
		{"line-through", line + "line-through", [4][2]int{{16, 16}, {16, 16}, {17, 17}, {17, 17}}},
		// The box is 19px high, 3.5px over and under the line.
		{"text, overridden", "font-family:Over", [4][2]int{{10, 21}, {10, 21}, {11, 22}, {11, 22}}},
		{"overline, overridden", "font-family:Over;" + line + "overline", [4][2]int{{5, 5}, {5, 5}, {6, 6}, {6, 6}}},
	} {
		for i, top := range []string{"10", "10.25", "10.5", "10.65"} {
			t.Run(fmt.Sprintf("%s at %spx", c.name, top), func(t *testing.T) {
				first, last := inkRows(t, overridingAhem+`<div style="position:absolute;top:`+top+`px;font:12px/1 Ahem;`+c.style+`">A</div>`)
				if first != c.rows[i][0] || last != c.rows[i][1] {
					t.Errorf("ink on rows %d-%d, want %d-%d", first, last, c.rows[i][0], c.rows[i][1])
				}
			})
		}
	}
}

// An inline box is as high as its font, the overrides included: Chrome 159
// paints this background on the rows 16-34.
func TestInlineBoxHasOverriddenFontHeight(t *testing.T) {
	first, last := inkRows(t, overridingAhem+`<div style="position:absolute;top:20px;font:12px/1 Over;color:transparent"><span style="background:black">A</span></div>`)
	if first != 16 || last != 34 {
		t.Errorf("background on rows %d-%d, want 16-34", first, last)
	}
}

// Upright vertical text, emphasis marks and ruby annotations are placed by
// the overridden ascent and descent too: an upright glyph by the font's
// ascent less its central one (ShapeResultBloberizer::Add,
// platform/fonts/shaping/shape_result_bloberizer.h:100-103), marks and
// annotations by the base's em height within its ascent and descent
// (AdjustTextOverUnderOffsetsForEmHeight and ComputeEmHeight,
// core/layout/inline/ruby_utils.cc:36-107, all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The rectangles are Chrome 159's.
func TestOverriddenAscentPlacesUprightTextMarksAndAnnotations(t *testing.T) {
	const (
		tall  = "ascent-override:200%;descent-override:0%"
		short = "ascent-override:50%;descent-override:50%"
		over  = `<span style="text-emphasis:'X'">A</span>`
		under = `<span style="text-emphasis:'X';text-emphasis-position:under right">A</span>`
		ruby  = `<ruby>A<rt>B</rt></ruby>`
	)
	for _, c := range []struct {
		name, override, style, body string
		want                        image.Rectangle
	}{
		{"upright, tall", tall, "writing-mode:vertical-rl;text-orientation:upright", "A", image.Rect(20, 60, 40, 80)},
		{"upright, short", short, "writing-mode:vertical-rl;text-orientation:upright", "A", image.Rect(20, 60, 40, 80)},
		{"upright with a mark, tall", tall, "writing-mode:vertical-rl;text-orientation:upright;text-emphasis:'X'", "A", image.Rect(20, 60, 50, 80)},
		{"rotated with a mark, tall", tall, "writing-mode:vertical-rl;text-emphasis:'X'", "A", image.Rect(6, 60, 50, 80)},
		{"mark over, tall", tall, "text-emphasis:'X'", "A", image.Rect(0, 84, 20, 114)},
		{"mark over, short", short, "text-emphasis:'X'", "A", image.Rect(0, 70, 20, 94)},
		{"mark under, short", short, "text-emphasis:'X';text-emphasis-position:under right", "A", image.Rect(0, 74, 20, 104)},
		// On a line too low for the mark, which grows by the overridden
		// ascent or descent less the same em height.
		{"mark over on a low line, short", short, "line-height:20px", over + `<br>A`, image.Rect(0, 60, 20, 104)},
		{"mark under on a low line, tall", tall, "line-height:20px", under + `<br>A`, image.Rect(0, 74, 20, 134)},
		{"mark over an annotation, short", short, "text-emphasis:'X'", ruby, image.Rect(0, 63, 20, 94)},
		{"annotation over, short", short, "", ruby, image.Rect(0, 70, 20, 94)},
		{"annotation under, tall", tall, "ruby-position:under", ruby, image.Rect(0, 94, 20, 120)},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>@font-face{font-family:Over;src:url(Ahem.ttf);`+c.override+`}
div{position:absolute;top:60px;left:0;font:20px/60px Over}</style><div style="`+c.style+`">`+c.body+`</div>`, 100, 160)
			if got := inkBounds(img); got != c.want {
				t.Errorf("painted %v, want %v", got, c.want)
			}
		})
	}
}

// Overrides move the baseline of a text and size its box, and leave its glyphs
// as they are: their ink reaches out of the box where the overrides are less
// than the font's own ascent and descent. Blink takes the ink from the glyphs
// (InkOverflow::ComputeTextInkOverflow, core/layout/ink_overflow.cc:438-452;
// TextPainter::ClipDecorationLine, core/paint/text_painter.cc:574-622, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The rectangles are Chrome 159's.
func TestOverriddenAscentKeepsGlyphInk(t *testing.T) {
	const (
		filter    = "line-height:0;filter:brightness(1);"
		underline = "color:transparent;text-decoration:underline 2px black;text-underline-offset:"
	)
	for _, c := range []struct {
		name, ascent, descent, style, body string
		want                               image.Rectangle
	}{
		{"filter", "40%", "10%", filter, "A", image.Rect(30, 27, 50, 47)},
		{"filter, vertical-rl", "40%", "10%", filter + "writing-mode:vertical-rl", "A", image.Rect(23, 40, 43, 60)},
		{"filter, sideways-lr", "40%", "10%", filter + "writing-mode:sideways-lr", "A", image.Rect(17, 40, 37, 60)},
		{"filter, upright", "40%", "10%", filter + "writing-mode:vertical-rl;text-orientation:upright", "A", image.Rect(20, 40, 40, 60)},
		{"no height, vertical-rl", "0%", "0%", "line-height:0;writing-mode:vertical-rl", "A", image.Rect(26, 40, 46, 60)},
		{"no height, sideways-lr", "0%", "0%", "line-height:0;writing-mode:sideways-lr", "A", image.Rect(14, 40, 34, 60)},
		// The glyphs fill their own 16px over and 4px under the baseline.
		// The line skips them there, and nowhere else.
		{"underline in the ink", "80%", "0%", underline + "0", "A A", image.Rect(52, 58, 68, 60)},
		{"underline under the ink", "80%", "100%", underline + "8px", "A A", image.Rect(30, 56, 90, 58)},
		{"underline in the ink, vertical-rl", "80%", "0%", "writing-mode:vertical-rl;" + underline + "0", "A A", image.Rect(27, 62, 29, 78)},
		{"underline under the ink, vertical-rl", "80%", "100%", "writing-mode:vertical-rl;" + underline + "0", "A A", image.Rect(27, 40, 29, 100)},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>@font-face{font-family:Ahem;src:url(Ahem.ttf);ascent-override:`+c.ascent+`;descent-override:`+c.descent+`}
div{position:absolute;top:40px;left:30px;font:20px/1 Ahem}</style><div style="`+c.style+`">`+c.body+`</div>`, 120, 120)
			if got := inkBounds(img); got != c.want {
				t.Errorf("painted %v, want %v", got, c.want)
			}
		})
	}
}
