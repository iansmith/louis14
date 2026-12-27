package render_test

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// Where a decoration line is painted: Blink's TextDecorationOffset
// (core/layout/text_decoration_offset.cc:16-120) and TextDecorationInfo's
// ComputeUnderlineLineData and ComputeLineThroughLineData (core/paint/
// text_decoration_info.cc:337-355, :379-389), with the decorating box's style
// (InlinePaintContext::SetLineBox, core/paint/inline_paint_context.cc:317-354),
// all @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b. The rows are those Chrome 159
// paints the 3px lines in, of a 60px line of text in a 100px block.
//
// Far and Close are UnderlineTest faces whose post table puts the underline
// far below the baseline and close to it, and VF one whose UNDO axis moves it
// through MVAR's undo.
func TestTextDecorationLinePosition(t *testing.T) {
	const (
		fromFont = "text-underline-position: from-font; "
		under    = "text-underline-position: under; "
		row      = 100 // px: the height of a case
	)
	cases := []struct {
		name, style string
		inner       string // the style of a span around the text
		class       string
		top, rows   int
	}{
		// ComputeUnderlineOffsetAuto: half the thickness below the baseline,
		// at least 1px, and for text-underline-offset: auto alone.
		{"auto, 1px thick", "text-decoration-thickness: 1px", "", "", 44, 1},
		{"auto", "", "", "", 45, 3},
		{"auto, 5px thick", "text-decoration-thickness: 5px", "", "", 46, 5},
		{"auto, 8px thick", "text-decoration-thickness: 8px", "", "", 47, 8},
		{"offset 0px", "text-underline-offset: 0px", "", "", 43, 3},
		{"offset 4.6px", "text-underline-offset: 4.6px", "", "", 48, 3},
		{"offset -3px", "text-underline-offset: -3px", "", "", 40, 3},
		{"offset 25%", "text-underline-offset: 25%", "", "", 53, 3},

		// ComputeUnderlineOffsetFromFont.
		{"from-font, Far", "font-family: Far; " + fromFont, "", "", 49, 3},
		{"from-font, Close", "font-family: Close; " + fromFont, "", "", 43, 3},
		{"from-font, offset 2.6px", "font-family: Far; text-underline-offset: 2.6px; " + fromFont, "", "", 51, 3},
		{"from-font at 30.6px", "font: 30.6px/60px Far; " + fromFont, "", "", 44, 3},
		{"from-font, 'UNDO' 200", "font-family: VF; font-variation-settings: 'UNDO' 200; " + fromFont, "", "", 44, 3},
		{"from-font, 'UNDO' 1000", "font-family: VF; font-variation-settings: 'UNDO' 1000; " + fromFont, "", "", 49, 3},

		// ComputeUnderlineOffsetForUnder: 1px below the em box.
		{"under", under, "", "", 52, 3},
		{"under, offset 4.6px", "text-underline-offset: 4.6px; " + under, "", "", 56, 3},
		{"under, Liberation Sans", "font-family: 'Liberation Sans'; " + under, "", "", 53, 3},

		// ComputeLineThroughLineData: centered on 2/3 of the ascent.
		{"line-through", "text-decoration-line: line-through", "", "", 29, 3},
		{"line-through at 58px", "font-size: 58px; text-decoration-line: line-through", "", "", 31, 3},
		{"line-through, Liberation Sans", "font: 37px/60px 'Liberation Sans'; text-decoration-line: line-through", "", "", 30, 3},
		{"line-through, Ahem", "font-family: Ahem; text-decoration-line: line-through", "", "", 30, 3},

		// ResolveDecorationAt: the font is the decorating box's. The
		// line-through is still from the top of the text it is painted on.
		{"auto, smaller text", "font: 48px/60px Far", "font: 20px Close", "", 48, 3},
		{"from-font, smaller text", "font: 48px/60px Far; " + fromFont, "font: 20px Close", "", 53, 3},
		{"under, smaller text", "font: 48px/60px Far; " + under, "font: 20px Close", "", 56, 3},
		{"line-through, smaller text", "font: 48px/60px Far; text-decoration-line: line-through", "font: 20px Close", "", 56, 3},

		// The decorating box of a block's decoration is the line the text is
		// in, with the style of the block that has the line, and percentages
		// are of its font size.
		{"auto, inner block", "font: 48px/60px Far", "display: block; font: 20px/60px Close", "", 39, 3},
		{"from-font, inner block", "font: 48px/60px Far; " + fromFont, "display: block; font: 20px/60px Close", "", 37, 3},
		{"under, inner block", "font: 48px/60px Far; " + under, "display: block; font: 20px/60px Close", "", 42, 3},
		{"line-through, inner block", "font: 48px/60px Far; text-decoration-line: line-through", "display: block; font: 20px/60px Close", "", 29, 3},
		{"thickness 10%, inner block", "font: 48px/60px Far; text-decoration-thickness: 10%", "display: block; font: 20px/60px Close", "", 38, 2},
		{"offset 25%, inner block", "font: 48px/60px Far; text-underline-offset: 25%", "display: block; font: 20px/60px Close", "", 42, 3},

		// ComputeThickness: a thickness of auto is a tenth of the computed font
		// size, at least 1px and painted in whole rows.
		{"auto thickness at 8px", "font-size: 8px; text-decoration-thickness: auto", "", "", 33, 1},
		{"auto thickness at 16px", "font-size: 16px; text-decoration-thickness: auto", "", "", 36, 1},
		{"auto thickness at 24px", "font-size: 24px; text-decoration-thickness: auto", "", "", 40, 2},
		{"auto thickness at 48px", "font-size: 48px; text-decoration-thickness: auto", "", "", 49, 4},
		{"auto thickness, overline", "text-decoration-line: overline; text-decoration-thickness: auto", "", "", 2, 4},
		{"auto thickness, line-through", "text-decoration-line: line-through; text-decoration-thickness: auto", "", "", 29, 4},
		{"auto thickness, inner block", "font: 48px/60px Far; text-decoration-thickness: auto", "display: block; font: 20px/60px Close", "", 38, 2},
		{"auto thickness, font-size-adjust 0.2", "font-family: Far; font-size-adjust: 0.2; text-decoration-thickness: auto", "", "", 37, 4},

		// The used font is the first line's, and its ascent the face's
		// ascent-override.
		{"from-font, 60px first line", "font-family: Far; " + fromFont, "", "first-line", 59, 3},
		{"from-font, inline on a 60px first line", "font: 20px/60px Far; text-decoration: none", "text-decoration: underline blue 3px; " + fromFont, "first-line", 59, 3},
		{"under, inline on a 60px first line", "font: 20px/60px Far; text-decoration: none", "text-decoration: underline blue 3px; " + under, "first-line", 63, 3},
		{"ascent-override, auto", "font-family: Low", "", "", 37, 3},
		{"ascent-override, from-font", "font-family: Low; " + fromFont, "", "", 41, 3},
		{"ascent-override, under", "font-family: Low; " + under, "", "", 44, 3},
		{"ascent-override, line-through", "font-family: Low; text-decoration-line: line-through", "", "", 27, 3},
	}

	page := `<!DOCTYPE html><style>`
	for _, face := range []string{"Thick", "Far", "Close", "VF"} {
		page += fmt.Sprintf(`@font-face { font-family: %s; src: url(%s%[1]s.ttf) }`, face, underlineTestFont)
	}
	page += `@font-face { font-family: Low; ascent-override: 50%; src: url(` + underlineTestFont + `Far.ttf) }
		body { margin: 0 }
		.first-line::first-line { font-size: 60px }
		section { height: 100px; overflow: hidden }
		div { font: 40px/60px Thick; color: transparent; text-decoration: underline blue 3px; text-decoration-skip-ink: none }
	</style>`
	for _, tc := range cases {
		page += fmt.Sprintf(`<section><div class="%s" style="%s"><span style="%s">aaaa</span></div></section>`, tc.class, tc.style, tc.inner)
	}
	img := render.RenderPage(t, page, 100, row*len(cases))
	for i, tc := range cases {
		column := img.SubImage(image.Rect(5, i*row, 6, (i+1)*row)).(*image.RGBA)
		line := pixelBounds(column, func(c color.RGBA) bool { return c == gutterTestBlue })
		if top := line.Min.Y - i*row; top != tc.top || line.Dy() != tc.rows {
			t.Errorf("%s: the line is %d rows from %d, want %d from %d", tc.name, line.Dy(), top, tc.rows, tc.top)
		}
	}
}
