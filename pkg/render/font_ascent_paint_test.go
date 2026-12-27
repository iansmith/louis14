package render_test

import (
	"fmt"
	"testing"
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
