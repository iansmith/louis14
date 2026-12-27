package render_test

import (
	"image"
	"image/color"
	"strings"
	"testing"

	"louis14/pkg/render"
)

// How text-fit scales the decorations, the emphasis marks and the partial
// highlights of a text (LOU-1582). The rectangles wanted in this file are where
// Chrome 159 paints them; those of ::target-text, which has no script interface,
// are ::selection's.

const textFitPageWidth, textFitPageHeight = 220, 160

// textFitCase is a text of Ahem at font-size 20px in a box at (10, 20): with
// textFitGrow, "XXX" is painted at twice its size from (10, 20) to (130, 60),
// its baseline at y = 52.
type textFitCase struct {
	name, style, inner string
	want               image.Rectangle
}

const (
	textFitGrow = "text-fit:grow consistent;"
	// textFitShrink scales "XXXX" to 0.375.
	textFitShrink = "width:60px;font-size:40px;text-fit:shrink consistent;"
	underline     = "text-decoration-line:underline;"
	overline      = "text-decoration-line:overline;"
	lineThrough   = "text-decoration-line:line-through;"
	thick2        = "text-decoration-thickness:2px;"
	offset4       = "text-underline-offset:4px;"
	// thin puts an underline of the text of textFitGrow from y = 56 to 58.
	thin = thick2 + offset4
	// percent puts it from y = 72 to 80.
	percent = "text-decoration-thickness:20%;text-underline-offset:50%;"
)

func textFitPage(style, inner string) string {
	return `<body style="margin:0"><div id="t" style="position:absolute;left:10px;top:20px;width:120px;white-space:pre;font:20px/1 Ahem;` +
		`color:rgba(0,0,0,.5);text-decoration-color:lime;text-decoration-skip-ink:none;` + style + `">` + inner + `</div></body>`
}

// isLime and isBlue match a line or a mark of that color, also below the
// half transparent text, and behind an opacity of .99.
func isLime(c color.RGBA) bool { return c.R < 16 && c.G > 100 && c.B < 16 }
func isBlue(c color.RGBA) bool { return c.R < 16 && c.G < 16 && c.B > 100 }

func isBlack(c color.RGBA) bool { return c.R < 16 && c.G < 16 && c.B < 16 }

func checkLimeRects(t *testing.T, cases []textFitCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := pixelBounds(render.RenderPage(t, textFitPage(c.style, c.inner), textFitPageWidth, textFitPageHeight), isLime); got != c.want {
				t.Errorf("painted at %v, want %v", got, c.want)
			}
		})
	}
}

// Lengths of a decoration keep their size, and percentages follow the size the
// text is painted at, as the position of the line does.
func TestTextFitDecorations(t *testing.T) {
	const spaced = textFitGrow + "letter-spacing:5px;"
	checkLimeRects(t, []textFitCase{
		{"offset of a length", textFitGrow + underline + thin, "XXX", image.Rect(10, 56, 130, 58)},
		{"offset of a percentage", textFitGrow + underline + thick2 + "text-underline-offset:50%", "XXX", image.Rect(10, 72, 130, 74)},
		{"negative offset", textFitGrow + underline + thick2 + "text-underline-offset:-50%", "XXX", image.Rect(10, 32, 130, 34)},
		{"offset of calc()", textFitGrow + underline + thick2 + "text-underline-offset:calc(50% + 0px)", "XXX", image.Rect(10, 62, 130, 64)},
		{"offset of em", textFitGrow + underline + thick2 + "text-underline-offset:0.5em", "XXX", image.Rect(10, 62, 130, 64)},
		{"thickness of a length", textFitGrow + underline + offset4 + "text-decoration-thickness:3px;", "XXX", image.Rect(10, 56, 130, 59)},
		{"thickness of a percentage", textFitGrow + underline + offset4 + "text-decoration-thickness:20%;", "XXX", image.Rect(10, 56, 130, 64)},
		{"thickness of calc()", textFitGrow + underline + offset4 + "text-decoration-thickness:calc(10% + 1px);", "XXX", image.Rect(10, 56, 130, 61)},
		{"thickness of em", textFitGrow + underline + offset4 + "text-decoration-thickness:0.2em;", "XXX", image.Rect(10, 56, 130, 60)},
		{"overline", textFitGrow + overline + percent, "XXX", image.Rect(10, 12, 130, 20)},
		{"line-through", textFitGrow + lineThrough + "text-decoration-thickness:10%", "XXX", image.Rect(10, 39, 130, 43)},
		{"position under", textFitGrow + underline + thin + "text-underline-position:under", "XXX", image.Rect(10, 65, 130, 67)},
		{"right to left", textFitGrow + underline + thin + "direction:rtl", "XXX", image.Rect(10, 56, 130, 58)},
		{"per line", "text-fit:grow per-line-all;" + underline + percent, "XXX", image.Rect(10, 72, 130, 80)},

		{"shrink", "width:60px;text-fit:shrink consistent;" + underline + offset4 + "text-decoration-thickness:20%;", "XXXXXX", image.Rect(10, 32, 70, 34)},

		{"shrink, percentages", "font-size:40px;text-fit:shrink consistent;" + underline + percent, "XXXXX", image.Rect(10, 51, 130, 56)},

		{"letter-spacing, percentages", spaced + underline + percent, "XXX", image.Rect(10, 66, 130, 73)},
		{"letter-spacing, lengths", spaced + underline + thin, "XXX", image.Rect(10, 52, 130, 54)},
		{"letter-spacing, per line", "text-fit:grow per-line-all;letter-spacing:5px;" + underline + percent, "XXX", image.Rect(10, 66, 130, 73)},
		{"letter-spacing, shrink", "font-size:40px;text-fit:shrink consistent;letter-spacing:2px;" + underline + percent, "XXXXX", image.Rect(10, 48, 130, 52)},
	})
}

// An underline with no offset is where that of text of the scaled size is.
// Chrome 159 has both at y = 53 to 55, below a gap that louis14 leaves out at
// any size (LOU-1021).
func TestTextFitAutoUnderlineOffset(t *testing.T) {
	paintedAt := func(style string) image.Rectangle {
		return pixelBounds(render.RenderPage(t, textFitPage(style+underline+thick2, "XXX"), textFitPageWidth, textFitPageHeight), isLime)
	}
	want := paintedAt("font-size:40px;")
	if want.Empty() {
		t.Fatal("no underline")
	}
	if got := paintedAt(textFitGrow); got != want {
		t.Errorf("painted at %v, want %v", got, want)
	}
}

// An inline box with a box fragment of its own, which text-fit does not scale,
// decorates its text as text that is not scaled; one without has its line from
// the text.
func TestTextFitDecorationsOfInlineBox(t *testing.T) {
	u := func(style, inner string) string {
		return `<u style="text-decoration-color:lime;` + style + `">` + inner + `</u>`
	}
	follows, own := image.Rect(10, 56, 130, 58), image.Rect(10, 40, 130, 42)
	const smaller = `XX<span style="font-size:10px">XX</span>`
	cases := []textFitCase{
		{"plain", "", u(thin, "XXX"), follows},
		{"outline of no width", "", u(thin+"outline:0 solid", "XXX"), follows},
		{"plain child", "", u(thin, "XX<span>X</span>"), follows},
		{"child with a background", "", u(thin, `XX<span style="background:#ff0">X</span>`), follows},
		{"plain, percentages", "", u(percent, "XXX"), image.Rect(10, 72, 130, 80)},

		{"background", "", u(thin+"background:#ff0", "XXX"), own},
		{"position:relative", "", u(thin+"position:relative", "XXX"), own},
		{"padding", "", u(thin+"padding:1px 0", "XXX"), own},
		{"margin", "", u(thin+"margin:1px 0", "XXX"), own},
		{"opacity", "", u(thin+"opacity:.99", "XXX"), own},
		{"child with another font size", "", u(thin, smaller), own},
		{"block with a child of another font size", underline + thin, smaller, follows},
		{"child with a vertical-align", "", u(thin, `XX<span style="vertical-align:1px">X</span>`), image.Rect(10, 41, 130, 43)},
		{"background, percentages", "", u(percent+"background:#ff0", "XXX"), image.Rect(10, 46, 130, 50)},
		{"background, overline", "", u(overline+percent+"background:#ff0", "XXX"), image.Rect(10, 16, 130, 20)},
		{"plain, letter-spacing", "letter-spacing:5px", u(thin, "XXX"), image.Rect(10, 52, 130, 54)},
		{"background, letter-spacing", "letter-spacing:5px", u(thin+"background:#ff0", "XXX"), own},

		// The own box of one of two nested boxes says nothing of the other.
		{"plain in a box", "", `<span style="background:#ff0">` + u(thin, "XXX") + `</span>`, follows},
		{"plain in a decorating box", "", u("text-decoration-color:red;background:#ff0", u(thin, "XXX")), follows},
		{"box in a decorating block", overline + percent, u(thin+"background:#ff0;text-decoration-color:red", "XXX"), image.Rect(10, 12, 130, 20)},
	}
	for i := range cases {
		cases[i].style = textFitGrow + cases[i].style
	}
	checkLimeRects(t, cases)
}

// Vertical text is decorated in the space its lines are horizontal in. "XX" is
// painted at 2.5 times its size from (60, 10) to (110, 110). The box of an
// inline decorates as its text there, with a box fragment or without.
func TestTextFitVerticalDecorations(t *testing.T) {
	const quarter = "text-decoration-thickness:20%;text-underline-offset:25%;"
	type xRange [2]int
	type edges struct{ lengths, percentages, over, through, otherSide xRange }
	vertical := edges{xRange{53, 55}, xRange{37, 47}, xRange{110, 120}, xRange{81, 86}, xRange{57, 59}}
	var cases []textFitCase
	for _, mode := range []struct {
		name, style string
		edges
	}{
		{"vertical-rl", "writing-mode:vertical-rl;", vertical},
		{"vertical-rl, upright", "writing-mode:vertical-rl;text-orientation:upright;", vertical},
		{"vertical-lr", "writing-mode:vertical-lr;", vertical},
		{"sideways-rl", "writing-mode:sideways-rl;", edges{xRange{64, 66}, xRange{47, 57}, xRange{110, 120}, xRange{81, 86}, xRange{}}},
		{"sideways-lr", "writing-mode:sideways-lr;", edges{xRange{104, 106}, xRange{113, 123}, xRange{50, 60}, xRange{84, 89}, xRange{}}},
	} {
		style := textFitGrow + "left:60px;top:10px;width:auto;height:100px;" + mode.style
		add := func(name, decoration, inner string, x xRange) {
			cases = append(cases, textFitCase{mode.name + ", " + name, style + decoration, inner, image.Rect(x[0], 10, x[1], 110)})
		}
		add("lengths", underline+thin, "XX", mode.lengths)
		add("percentages", underline+quarter, "XX", mode.percentages)
		add("overline", overline+quarter, "XX", mode.over)
		add("line-through", lineThrough+"text-decoration-thickness:10%", "XX", mode.through)
		if mode.otherSide != (xRange{}) {
			add("overline on the under side", overline+"text-decoration-thickness:2px;text-underline-position:right", "XX", mode.otherSide)
		}
		add("inline box with a background", "", `<u style="background:#ff0;text-decoration-color:lime;`+quarter+`">XX</u>`, mode.percentages)
	}
	checkLimeRects(t, cases)
}

// The gaps text-decoration-skip-ink leaves are around the glyphs as they are
// painted, wider than they are by the thickness of the line, which does not
// scale.
func TestTextFitDecorationSkipsInk(t *testing.T) {
	const skips = underline + "text-decoration-skip-ink:auto;text-decoration-thickness:4px;text-underline-offset:-6px;"
	checkLimeRects(t, []textFitCase{
		{"grow", textFitGrow + skips, "X X", image.Rect(54, 46, 86, 50)},
		{"letter-spacing of a length", textFitGrow + "letter-spacing:4px;" + skips, "X X", image.Rect(50, 42, 86, 46)},
	})
}

// The emphasis marks and their distance from the text scale with it, and the
// line is as high as they need.
func TestTextFitEmphasisMarks(t *testing.T) {
	const (
		marks     = "text-emphasis:'e' blue;"
		under     = marks + "text-emphasis-position:under right;"
		underLeft = marks + "text-emphasis-position:under left;"
		shrink    = "font-size:40px;width:80px;text-fit:shrink consistent;"
		spaced    = textFitGrow + "width:135px;letter-spacing:5px;"
		vertical  = textFitGrow + "width:auto;height:100px;left:60px;top:10px;"
	)
	span := func(style, text string) string { return `<span style="` + style + `">` + text + `</span>` }
	for _, c := range []struct {
		name, style, inner string
		marks, text        image.Rectangle
	}{
		{"grow, over", textFitGrow + marks, "XXX", image.Rect(20, 40, 120, 60), image.Rect(10, 60, 130, 100)},
		{"grow, under", textFitGrow + under, "XXX", image.Rect(20, 80, 120, 100), image.Rect(10, 40, 130, 80)},
		{"grow, per line", "text-fit:grow per-line-all;" + marks, "XXX", image.Rect(20, 40, 120, 60), image.Rect(10, 60, 130, 100)},
		{"grow, right to left", textFitGrow + marks + "direction:rtl;unicode-bidi:bidi-override", "XXX", image.Rect(20, 40, 120, 60), image.Rect(10, 60, 130, 100)},
		{"shrink, over", shrink + marks, "XXXX", image.Rect(15, 40, 85, 50), image.Rect(10, 50, 90, 70)},
		{"shrink, under", shrink + under, "XXXX", image.Rect(15, 60, 85, 70), image.Rect(10, 40, 90, 60)},
		{"span, over", textFitGrow, "X" + span(marks, "X") + "X", image.Rect(60, 40, 80, 60), image.Rect(10, 60, 130, 100)},
		{"span, under", textFitGrow, "X" + span(under, "X") + "X", image.Rect(60, 80, 80, 100), image.Rect(10, 40, 130, 80)},
		{"span, shrink", shrink, "XX" + span(marks, "X") + "X", image.Rect(55, 40, 65, 50), image.Rect(10, 50, 90, 70)},
		{"letter-spacing, over", spaced + marks, "XXX", image.Rect(20, 40, 130, 60), image.Rect(10, 60, 140, 100)},
		{"letter-spacing, under", spaced + under, "XXX", image.Rect(20, 80, 130, 100), image.Rect(10, 40, 140, 80)},

		{"vertical-rl, over", vertical + "writing-mode:vertical-rl;" + marks, "XX", image.Rect(110, 23, 135, 98), image.Rect(60, 10, 110, 110)},
		{"vertical-rl, under", vertical + "writing-mode:vertical-rl;" + underLeft, "XX", image.Rect(60, 23, 85, 98), image.Rect(85, 10, 135, 110)},
		{"sideways-lr, over", vertical + "writing-mode:sideways-lr;" + marks, "XX", image.Rect(110, 23, 135, 98), image.Rect(60, 10, 110, 110)},
		{"sideways-lr, under", vertical + "writing-mode:sideways-lr;" + underLeft, "XX", image.Rect(60, 23, 85, 98), image.Rect(85, 10, 135, 110)},

		// These are as they are without text-fit, which does not scale a ruby.
		{"no text-fit", marks, "XXX", image.Rect(15, 40, 65, 50), image.Rect(10, 50, 70, 70)},
		{"ruby base", textFitGrow, `<ruby>` + span(marks, "XXX") + `<rt style="font-size:5px;color:transparent">aa</rt></ruby>`, image.Rect(15, 40, 65, 50), image.Rect(10, 55, 70, 75)},
	} {
		t.Run(c.name, func(t *testing.T) {
			img := render.RenderPage(t, textFitPage("top:40px;"+c.style, c.inner), textFitPageWidth, textFitPageHeight)
			if got := pixelBounds(img, isBlue); got != c.marks {
				t.Errorf("marks painted at %v, want %v", got, c.marks)
			}
			if got := pixelBounds(img, func(c color.RGBA) bool { return grayPixel(c) && c.R < 200 }); got != c.text {
				t.Errorf("text painted at %v, want %v", got, c.text)
			}
		})
	}
}

// The background of a highlight of a part of the text is behind that part as
// it is painted.
func TestTextFitPartialHighlight(t *testing.T) {
	for _, kind := range highlightKinds {
		for _, c := range []textFitCase{
			{"grow", "", "XXX", image.Rect(50, 20, 90, 60)},
			{"letter-spacing", "letter-spacing:1px", "XXX", image.Rect(50, 20, 90, 59)},
			{"right to left", "direction:rtl;unicode-bidi:bidi-override", "XXX", image.Rect(50, 20, 90, 60)},
			{"vertical-rl", "writing-mode:vertical-rl;left:60px;top:10px;width:auto;height:90px", "XXX", image.Rect(60, 40, 90, 70)},
		} {
			t.Run(kind+", "+c.name, func(t *testing.T) {
				if got := pixelBounds(renderPartlyHighlighted(t, kind, c), isRed); got != c.want {
					t.Errorf("background painted at %v, want %v", got, c.want)
				}
			})
		}
	}
}

// The decorations of a text that is highlighted in part are cut to its parts as
// they are before the text is scaled, which takes away most of what lies out of
// them: a defect of Chrome 159 that louis14 has too, for as long as it copies
// HighlightPainter::ClipToPartRect.
func TestTextFitPartialHighlightCutsDecorations(t *testing.T) {
	const (
		vertical = "writing-mode:vertical-rl;left:60px;top:10px;width:auto;height:90px;"
	)
	for _, kind := range highlightKinds {
		for _, c := range []textFitCase{
			{"grow, line-through", lineThrough + thick2, "XpX", image.Rect(10, 40, 70, 42)},
			{"grow, underline", underline + thin, "XpX", image.Rectangle{}},
			{"grow, thick underline", underline + "text-decoration-thickness:20px;text-underline-offset:-10px", "XpX", image.Rect(10, 42, 70, 57)},
			{"shrink, line-through", textFitShrink + lineThrough + thick2, "XpX", image.Rect(10, 30, 130, 32)},
			{"shrink, underline", textFitShrink + underline + thin, "XpX", image.Rect(10, 40, 130, 42)},
			{"vertical-rl, line-through", vertical + lineThrough + "text-decoration-thickness:4px", "XpX", image.Rect(72, 10, 76, 70)},
			{"letter-spacing, line-through", "letter-spacing:5px;" + lineThrough + thick2, "XpX", image.Rect(10, 38, 130, 40)},
		} {
			t.Run(kind+", "+c.name, func(t *testing.T) {
				if got := pixelBounds(renderPartlyHighlighted(t, kind, c), isLime); got != c.want {
					t.Errorf("painted at %v, want %v", got, c.want)
				}
			})
		}
	}
}

// renderPartlyHighlighted renders c, growing, with the second of its
// characters in a red highlight of the given kind, on invisible text.
func renderPartlyHighlighted(t *testing.T, kind string, c textFitCase) *image.RGBA {
	t.Helper()
	return renderHighlighted(t, kind, "transparent", textFitGrow+c.style, c.inner, 1, 2)
}

// renderHighlighted renders textFitPage(style, inner), its text of the given
// color, with [start, end) of its first text node in a red highlight of the
// given kind. The node keeps the white space it has in inner, as in a browser
// (the parser collapses it, LOU-974), so that offsets count in inner.
func renderHighlighted(t *testing.T, kind, textColor, style, inner string, start, end int) *image.RGBA {
	t.Helper()
	style = "color:" + textColor + ";" + style
	doc := render.ParsePage(t, "<style>::"+kind+"{background:red;color:"+textColor+"}</style>"+textFitPage(style, inner))
	node := doc.Root.ElementByID("t").Children[0]
	node.Text, _, _ = strings.Cut(inner, "<")
	node.RawText = node.Text
	highlightRange(doc, kind, node, start, end)
	img, _ := render.RenderDocument(t, doc, textFitPageWidth, textFitPageHeight, render.WithEditingState())
	return img
}

// A highlight clips the part of a text that holds its end to where the ink of
// the glyphs ends (HighlightPainter::AdjustLineEndToInkOverflow), which Chrome
// 159 scales once too often: the end of a text that text-fit shrinks is lost.
// louis14 has the same defect.
func TestTextFitHighlightCutsLastGlyphs(t *testing.T) {
	const (
		bidi     = "direction:rtl;unicode-bidi:bidi-override;"
		vertical = "width:auto;height:60px;"
	)
	for _, c := range []struct {
		textFitCase
		start, end int
	}{
		{textFitCase{"all", textFitShrink, "XXXX", image.Rect(10, 20, 33, 35)}, 0, 4},
		{textFitCase{"second character", textFitShrink, "XpXX", image.Rect(10, 20, 63, 35)}, 1, 2},
		{textFitCase{"last characters", textFitShrink, "XXXX", image.Rect(10, 20, 63, 35)}, 2, 4},
		{textFitCase{"right to left", textFitShrink + bidi, "XXXX", image.Rect(10, 20, 70, 35)}, 0, 2},
		{textFitCase{"vertical-rl", textFitShrink + vertical + "writing-mode:vertical-rl;", "XXXX", image.Rect(10, 20, 25, 43)}, 0, 4},
		{textFitCase{"sideways-lr", textFitShrink + vertical + "writing-mode:sideways-lr;", "XXXX", image.Rect(10, 58, 25, 80)}, 0, 4},
		{textFitCase{"letter-spacing", textFitShrink + "letter-spacing:4px;", "XXXX", image.Rect(10, 20, 66, 31)}, 0, 4},
		{textFitCase{"grow", textFitGrow, "XXX", image.Rect(10, 20, 130, 60)}, 0, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := pixelBounds(renderHighlighted(t, "highlight(h)", "black", c.style, c.inner, c.start, c.end), isBlack); got != c.want {
				t.Errorf("text painted at %v, want %v", got, c.want)
			}
		})
	}
}

// A selected forced break is as wide as a space of the scaled text, and that at
// the end of a line that wraps as wide as one of the text before scaling.
func TestTextFitSelectedLineBreak(t *testing.T) {
	for _, c := range []textFitCase{
		{"forced, grow", textFitGrow, "XXX\nX", image.Rect(10, 20, 170, 100)},
		{"forced, shrink", textFitShrink, "XXXX\nX", image.Rect(10, 20, 85, 50)},
		{"forced, letter-spacing", textFitGrow + "letter-spacing:1px;", "XXX\nX", image.Rect(10, 20, 170, 98)},
		{"wrapped, grow", textFitGrow + "white-space:normal;width:100px;", "XXXX X", image.Rect(10, 20, 130, 70)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := pixelBounds(renderHighlighted(t, "selection", "transparent", c.style, c.inner, 0, len(c.inner)), isRed); got != c.want {
				t.Errorf("selection painted at %v, want %v", got, c.want)
			}
		})
	}
}
