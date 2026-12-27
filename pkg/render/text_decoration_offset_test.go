package render_test

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"louis14/pkg/render"
)

const (
	fromFont = "text-underline-position: from-font; "
	under    = "text-underline-position: under; "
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
		{"auto, inner block of an under one", "font: 48px/60px Far; " + under, "display: block; font: 20px/60px Close; text-underline-position: auto", "", 39, 3},
		{"from-font, inner block of an auto one", "font: 48px/60px Far", "display: block; font: 20px/60px Close; " + fromFont, "", 37, 3},
		{"under, inner block of an auto one", "font: 48px/60px Far", "display: block; font: 20px/60px Close; " + under, "", 42, 3},
		{"auto, under inline", "font: 48px/60px Far", under, "", 48, 3},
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

	lines := make([]decorationLineCase, len(cases))
	for i, tc := range cases {
		html := fmt.Sprintf(`<div class="%s" style="%s"><span style="%s">aaaa</span></div>`, tc.class, tc.style, tc.inner)
		lines[i] = decorationLineCase{tc.name, html, tc.top, tc.rows}
	}
	checkDecorationLines(t, lines)
}

// The fragments of a right-to-left decorating box each paint their own part of
// its line, in one even coat, whether the box declares the decoration or an
// ancestor does. Only its ends go beyond them, with a negative inset. The
// extents are Chrome 159's.
func TestDecorationOfRightToLeftBoxIsPaintedOnce(t *testing.T) {
	const (
		height = 100
		words  = "aaa<b>bb</b>aa"
		broken = "aaa<br>aaaa"
	)
	cases := []struct {
		name, html string
		lines      [][2]int // the extent of the decoration on each
	}{
		{"right-to-left block in a left-to-right one", `<div><p dir="rtl">` + words + `</p></div>`, [][2]int{{110, 250}}},
		{"right-to-left block", `<div dir="rtl">` + words + `</div>`, [][2]int{{110, 250}}},
		{"right-to-left inline", `<div dir="rtl" style="text-decoration: none"><u>` + words + `</u></div>`, [][2]int{{110, 250}}},
		{"left-to-right block in a right-to-left one", `<div dir="rtl"><p dir="ltr">` + words + `</p></div>`, [][2]int{{50, 190}}},
		{"negative inset", `<div style="text-decoration-inset: -10px -20px"><p dir="rtl">` + broken + `</p></div>`, [][2]int{{190, 260}, {150, 250}}},
		{"positive inset", `<div dir="rtl" style="text-decoration-inset: 10px 20px">` + broken + `</div>`, [][2]int{{190, 240}, {190, 250}}},
	}
	page := `<!DOCTYPE html><style>
		body, p { margin: 0 }
		section { height: 100px; width: 200px; padding: 0 50px }
		div { font: 20px/40px Ahem; color: transparent; text-decoration: underline rgba(0, 0, 255, 0.5) 6px; text-decoration-skip-ink: none }
		u { text-decoration: underline rgba(0, 0, 255, 0.5) 6px }
	</style>`
	for _, tc := range cases {
		page += "<section>" + tc.html + "</section>"
	}
	img := render.RenderPage(t, page, 300, height*len(cases))
	for i, tc := range cases {
		for j, extent := range tc.lines {
			top := i*height + j*40
			line := img.SubImage(image.Rect(0, top, 300, top+40)).(*image.RGBA)
			want := image.Rect(extent[0], top+29, extent[1], top+35)
			if got := pixelBounds(line, func(c color.RGBA) bool { return c.R != 255 }); got != want {
				t.Errorf("%s, line %d: the decoration is %v, want %v", tc.name, j+1, got, want)
			}
			if more := pixelBounds(line, func(c color.RGBA) bool { return c.R != 255 && c != halfBlue }); !more.Empty() {
				t.Errorf("%s, line %d: not one coat in %v", tc.name, j+1, more)
			}
		}
	}
}

// The base of a ruby is in the line's items, so its decorating boxes are those
// of any text of the line (LogicalLineBuilder::PlaceRubyColumn, core/layout/
// inline/logical_line_builder.cc:598-616 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Its annotation is a line of its
// own. The rows are Chrome 159's.
func TestRubyDecorationLinePosition(t *testing.T) {
	const (
		ruby      = `<ruby>aaaa<rt>a</rt></ruby>`
		inner     = `<div style="font: 48px/60px Far; %s"><p>` + ruby + `</p></div>`
		raised    = `<div style="font: 48px/60px Far; %s"><p><span style="vertical-align: 10px">` + ruby + `</span></p></div>`
		firstLine = `<div style="font: 48px/60px Far; %s"><p class="first-line">` + ruby + `</p></div>`
		inRuby    = `<div style="text-decoration: none"><p class="first-line"><ruby><u style="%s">aaaa</u><rt>a</rt></ruby></p></div>`
		inRT      = `<div style="text-decoration: none"><p class="first-line" style="line-height: 90px"><ruby>aaaa<rt style="font-family: Far"><u style="%s">aaaa</u></rt></ruby></p></div>`

		lineThrough = "text-decoration-line: line-through"
		thickness   = "text-decoration-thickness: 10%"
		offset      = "text-underline-offset: 25%"
	)
	cases := []struct {
		name, html, style string
		top, rows         int
	}{
		{"auto", inner, "", 39, 3},
		{"from-font", inner, fromFont, 37, 3},
		{"under", inner, under, 42, 3},
		{"line-through", inner, lineThrough, 29, 3},
		{"thickness 10%", inner, thickness, 38, 2},
		{"offset 25%", inner, offset, 42, 3},

		{"auto, raised", raised, "", 49, 3},
		{"from-font, raised", raised, fromFont, 47, 3},
		{"under, raised", raised, under, 52, 3},
		{"line-through, raised", raised, lineThrough, 29, 3},
		{"thickness 10%, raised", raised, thickness, 48, 2},
		{"offset 25%, raised", raised, offset, 52, 3},

		{"from-font, first line", firstLine, fromFont, 79, 3},
		{"under, first line", firstLine, under, 92, 3},
		{"line-through, first line", firstLine, lineThrough, 59, 3},
		{"thickness 10%, first line", firstLine, thickness, 82, 6},
		{"offset 25%, first line", firstLine, offset, 94, 3},

		{"under, inline in the base, first line", inRuby, under, 92, 3},
		{"line-through, inline in the base, first line", inRuby, lineThrough, 59, 3},
		{"thickness 10%, inline in the base, first line", inRuby, thickness, 82, 6},

		{"from-font, inline in the annotation, first line", inRT, fromFont, 28, 3},
		{"under, inline in the annotation, first line", inRT, under, 31, 3},
		{"line-through, inline in the annotation, first line", inRT, lineThrough, 13, 3},
		{"offset 25%, inline in the annotation, first line", inRT, offset, 32, 3},
	}
	lines := make([]decorationLineCase, len(cases))
	for i, tc := range cases {
		lines[i] = decorationLineCase{tc.name, fmt.Sprintf(tc.html, tc.style), tc.top, tc.rows}
	}
	checkDecorationLines(t, lines)
}

// decorationLineCase is a block with one blue decoration line, painted in rows
// rows from top.
type decorationLineCase struct {
	name, html string
	top, rows  int
}

// checkDecorationLines renders the cases on one page with the UnderlineTest
// fonts, each in a section of 100px, and checks where their lines are.
func checkDecorationLines(t *testing.T, cases []decorationLineCase) {
	t.Helper()
	const height = 100
	page := `<!DOCTYPE html><style>`
	for _, face := range []string{"Thick", "Far", "Close", "VF"} {
		page += fmt.Sprintf(`@font-face { font-family: %s; src: url(%s%[1]s.ttf) }`, face, underlineTestFont)
	}
	page += `@font-face { font-family: Low; ascent-override: 50%; src: url(` + underlineTestFont + `Far.ttf) }
		body { margin: 0 }
		.first-line::first-line { font-size: 60px }
		p { margin: 0; font: 20px/60px Close }
		rt { color: transparent }
		u { text-decoration: underline blue 3px }
		section { height: 100px; overflow: hidden }
		div { font: 40px/60px Thick; color: transparent; text-decoration: underline blue 3px; text-decoration-skip-ink: none }
	</style>`
	for _, tc := range cases {
		page += "<section>" + tc.html + "</section>"
	}
	img := render.RenderPage(t, page, 100, height*len(cases))
	for i, tc := range cases {
		column := img.SubImage(image.Rect(16, i*height, 17, (i+1)*height)).(*image.RGBA)
		line := pixelBounds(column, func(c color.RGBA) bool { return c == gutterTestBlue })
		if top := line.Min.Y - i*height; top != tc.top || line.Dy() != tc.rows {
			t.Errorf("%s: the line is %d rows from %d, want %d from %d", tc.name, line.Dy(), top, tc.rows, tc.top)
		}
	}
}
