package render_test

import (
	"bytes"
	"image"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// text-decoration-thickness: from-font takes the underline thickness of the
// decoration's used font (ComputeDecorationThickness,
// core/paint/text_decoration_info.cc:65-92 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b: used_font.UnderlineThickness()
// .value_or(auto)), at least 1px (TextDecorationInfo::ComputeThickness,
// :429-452). The WPT UnderlineTest faces have 2048 units per em and a post
// underlineThickness of 200 (Thick) and 1 (Thin): at 64px, 6.25px and
// 0.03px. A solid line floors its thickness (drawLineAsRect), so Thick
// paints 6px and Thin the 1px minimum, which is also what auto paints.

// underlineTestFont is the start of the path of an UnderlineTest face, before
// its name and extension.
const underlineTestFont = `../pkg/visualtest/testdata/wpt-css3/css-text-decor/resources/UnderlineTest-`

const (
	fromFontThick = 6 // px: floor(200 / 2048 * 64)
	fromFontThin  = 1 // px: the minimum
)

// fromFontPage renders body in a 300x200 viewport with the Thick and Thin
// faces declared. Text is 64px and black; the tests paint decorations blue,
// so blue pixels are decoration alone.
func fromFontPage(t *testing.T, doc *html.Document, opts ...render.RenderOption) *image.RGBA {
	t.Helper()
	img, _ := render.RenderDocument(t, doc, 300, 200, opts...)
	return img
}

func fromFontDocument(t *testing.T, rules, body string) *html.Document {
	t.Helper()
	return render.ParsePage(t, `<!DOCTYPE html><style>
@font-face { font-family: Thick; src: url(`+underlineTestFont+`Thick.ttf) }
@font-face { font-family: Thin; src: url(`+underlineTestFont+`Thin.ttf) }
body { margin: 0; font: 64px/100px Thick; color: black }
.d { text-decoration: underline blue; text-decoration-thickness: from-font; text-decoration-skip-ink: none }
`+rules+`
</style>`+body)
}

// decorationLineThickness measures the blue decoration line: the most blue
// pixels across it anywhere along it, in a column of a horizontal line or a
// row of a vertical one. Glyphs paint over an underline where they touch
// it, so one column or row may hold fewer.
func decorationLineThickness(img *image.RGBA, vertical bool) int {
	along, across := img.Bounds().Dx(), img.Bounds().Dy()
	if vertical {
		along, across = across, along
	}
	most := 0
	for i := 0; i < along; i++ {
		n := 0
		for j := 0; j < across; j++ {
			x, y := i, j
			if vertical {
				x, y = j, i
			}
			if img.RGBAAt(x, y) == gutterTestBlue {
				n++
			}
		}
		most = max(most, n)
	}
	return most
}

// In horizontal text the thickness comes from the decorating box's font,
// not the decorated fragment's (TextDecorationInfo::ResolveDecorationAt,
// core/paint/text_decoration_info.cc:239-243 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b: decoration.used_font =
// decorating_box->GetUsedFont()).
func TestTextDecorationThicknessFromFont_UsesDecoratingBoxFont(t *testing.T) {
	for _, tc := range []struct {
		box, fragment string
		want          int
	}{
		{"Thick", "Thick", fromFontThick},
		{"Thin", "Thin", fromFontThin},
		{"Thick", "Thin", fromFontThick},
		{"Thin", "Thick", fromFontThin},
	} {
		img := fromFontPage(t, fromFontDocument(t, "", `<div class="d" style="font-family: `+tc.box+`"><span style="font-family: `+tc.fragment+`">aaGaa</span></div>`))
		if got := decorationLineThickness(img, false); got != tc.want {
			t.Errorf("%s box around %s text: from-font underline is %dpx thick, want %d (the box's)", tc.box, tc.fragment, got, tc.want)
		}
	}
}

// A vertical run has no decorating box (ResolveDecorationAt,
// text_decoration_info.cc:202-215, same SHA: disabled unless the decorating
// box's writing mode is horizontal), so each fragment's own font gives the
// thickness: upright runs, and sideways runs in vertical-rl and sideways-lr.
func TestTextDecorationThicknessFromFont_Vertical(t *testing.T) {
	for _, tc := range []struct{ name, style string }{
		{"upright", "writing-mode: vertical-rl; text-orientation: upright"},
		{"mixed", "writing-mode: vertical-rl"},
		{"sideways orientation", "writing-mode: vertical-rl; text-orientation: sideways"},
		{"sideways-rl", "writing-mode: sideways-rl"},
		{"sideways-lr", "writing-mode: sideways-lr"},
	} {
		img := fromFontPage(t, fromFontDocument(t, "", `<div class="d" style="font-family: Thin; `+tc.style+`"><span style="font-family: Thick">aaGaa</span></div>`))
		if got := decorationLineThickness(img, true); got != fromFontThick {
			t.Errorf("%s: from-font underline is %dpx thick, want %d (the fragment's)", tc.name, got, fromFontThick)
		}
	}
}

// A highlight's own decoration is not painted from a decorating box
// (ShouldUseDecoratingBox, text_decoration_info.cc:55-63, same SHA): it
// takes the highlighted fragment's font.
func TestTextDecorationThicknessFromFont_HighlightLayer(t *testing.T) {
	doc := fromFontDocument(t, `
	#d { font-family: Thin }
	span { font-family: Thick }
	span::selection { text-decoration: overline blue; text-decoration-thickness: from-font; text-decoration-skip-ink: none }`,
		`<div id="d"><span id="s">aaGaa</span></div>`)
	node := doc.Root.ElementByID("s").Children[0]
	doc.Selection = &html.Range{StartContainer: node, StartOffset: 0, EndContainer: node, EndOffset: 5}
	img := fromFontPage(t, doc, render.WithEditingState())
	if got := decorationLineThickness(img, false); got != fromFontThick {
		t.Errorf("::selection's from-font overline is %dpx thick, want %d (the fragment's font)", got, fromFontThick)
	}
}

// A solid line paints floor(thickness) rows (RoundDownThickness,
// core/paint/decoration_line_painter.cc:21-23 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and an overline grows
// floor(thickness) out from the text top (TextDecorationOffset::
// ComputeUnderlineOffsetForUnder, core/layout/text_decoration_offset.cc:
// 84-85, same SHA), so a fractional from-font thickness paints what the
// whole pixels below it do: Thick at 58px is 5.66px, painted as 5px is.
func TestTextDecorationThicknessFromFont_FractionalPaintsAsItsFloor(t *testing.T) {
	page := func(line, writingMode, thickness string) *image.RGBA {
		return fromFontPage(t, fromFontDocument(t, "",
			`<div style="margin: 20px; font-size: 58px; text-decoration: `+line+` blue; text-decoration-skip-ink: none; text-decoration-thickness: `+thickness+`; `+writingMode+`">aaGaa</div>`))
	}
	// Sideways runs paint no overline from a block's decoration yet,
	// whatever its thickness, so they are measured by their underline.
	for _, tc := range []struct{ line, writingMode string }{
		{"underline", ""},
		{"overline", ""},
		{"underline", "writing-mode: vertical-rl; text-orientation: upright"},
		{"overline", "writing-mode: vertical-rl; text-orientation: upright"},
		{"underline", "writing-mode: vertical-rl"},
		{"overline", "writing-mode: vertical-rl"},
		{"underline", "writing-mode: sideways-rl"},
		{"underline", "writing-mode: sideways-lr"},
	} {
		fromFont, want := page(tc.line, tc.writingMode, "from-font"), page(tc.line, tc.writingMode, "5px")
		if got := decorationLineThickness(want, tc.writingMode != ""); got != 5 {
			t.Errorf("%s %q: the 5px line is %dpx thick", tc.line, tc.writingMode, got)
		}
		if !bytes.Equal(fromFont.Pix, want.Pix) {
			t.Errorf("%s %q: a 5.66px from-font line does not paint as a 5px line does", tc.line, tc.writingMode)
		}
	}
}

// The thickness is the font's at the used font size, though louis14 opens
// faces at whole pixel sizes: Thick at 30.6px is 2.99px, painted 2px, where
// the 31px face's 3.03px would paint 3px.
func TestTextDecorationThicknessFromFont_ScalesToTheUsedFontSize(t *testing.T) {
	img := fromFontPage(t, fromFontDocument(t, "", `<div class="d" style="font-size: 30.6px">aaGaa</div>`))
	if got := decorationLineThickness(img, false); got != 2 {
		t.Errorf("from-font underline at 30.6px is %dpx thick, want 2", got)
	}
}
