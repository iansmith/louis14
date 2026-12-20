package render_test

import (
	"bytes"
	"image"
	"slices"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// Paint draws each run of a text fragment's shape result in that run's
// font (Font::DrawText → ShapeResultBloberizer::FillGlyphsNG,
// third_party/blink/renderer/platform/fonts/font.cc:91-110 and
// shaping/shape_result_bloberizer.cc:520-560 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

// inkOf returns the dark pixels of a black-on-white render, cropped to
// their bounding box, as rows of coverage. The crop is on purpose: the
// references set the fallback character in a span of the fallback font,
// whose own line metrics may move the baseline of the line.
func inkOf(t *testing.T, img *image.RGBA) [][]uint8 {
	t.Helper()
	ink := inkBounds(img)
	if ink.Empty() {
		t.Fatal("nothing painted")
	}
	rows := make([][]uint8, 0, ink.Dy())
	for y := ink.Min.Y; y < ink.Max.Y; y++ {
		row := make([]uint8, 0, ink.Dx())
		for x := ink.Min.X; x < ink.Max.X; x++ {
			row = append(row, 255-img.RGBAAt(x, y).R)
		}
		rows = append(rows, row)
	}
	return rows
}

func sameInk(a, b [][]uint8) bool { return slices.EqualFunc(a, b, bytes.Equal) }

func renderFallbackText(t *testing.T, body string) [][]uint8 {
	t.Helper()
	return inkOf(t, render.RenderPage(t, `<!DOCTYPE html><html><body style="margin:20px;background:white;color:black">`+body+`</body></html>`, 300, 150))
}

// Ahem has no alpha: the alpha of an Ahem text is drawn with the glyph of
// the fallback font, serif, not with Ahem's .notdef.
func TestTextPaintedInFallbackFontForMissingGlyph(t *testing.T) {
	got := renderFallbackText(t, `<div style="font: 40px/60px Ahem">&#x3B1;</div>`)
	want := renderFallbackText(t, `<div style="font: 40px/60px Ahem"><span style="font-family: serif">&#x3B1;</span></div>`)
	if !sameInk(got, want) {
		t.Errorf("the alpha of an Ahem text is not serif's alpha: ink %dx%d, want %dx%d", len(got[0]), len(got), len(want[0]), len(want))
	}
}

// A text of two runs is drawn run by run, each in its font at the
// position the run before it ends.
func TestTextPaintedRunByRunAcrossFallback(t *testing.T) {
	got := renderFallbackText(t, `<div style="font: 40px/60px Ahem">X&#x3B1;&#x3B2;X</div>`)
	want := renderFallbackText(t, `<div style="font: 40px/60px Ahem">X<span style="font-family: serif">&#x3B1;&#x3B2;</span>X</div>`)
	if !sameInk(got, want) {
		t.Errorf("Ahem X, serif alpha beta, Ahem X: ink %dx%d, want %dx%d", len(got[0]), len(got), len(want[0]), len(want))
	}
}

// Upright vertical text draws each character in its own font too.
func TestVerticalTextPaintedInFallbackFontForMissingGlyph(t *testing.T) {
	style := `writing-mode: vertical-rl; text-orientation: upright; font: 40px/60px Ahem`
	got := renderFallbackText(t, `<div style="`+style+`">&#x3B1;</div>`)
	want := renderFallbackText(t, `<div style="`+style+`"><span style="font-family: serif">&#x3B1;</span></div>`)
	if !sameInk(got, want) {
		t.Errorf("the upright alpha of an Ahem text is not serif's alpha: ink %dx%d, want %dx%d", len(got[0]), len(got), len(want[0]), len(want))
	}
}

// A selected part of a fragment set in two fonts is painted with the runs
// of that part, not with the whole fragment's: the selected "X alpha" of
// "X alpha, space, X" is an Ahem X and serif's alpha, as it is unselected.
func TestSelectedPartOfFallbackTextPaintedRunByRun(t *testing.T) {
	page := func(selected bool) [][]uint8 {
		doc := render.ParsePage(t, `<!DOCTYPE html><style>
body { margin: 20px; background: white; color: black }
div { font: 40px/60px Ahem }
::selection { background: white; color: black }
</style><div id="d">X&#x3B1; X</div>`)
		if selected {
			node := doc.Root.ElementByID("d").Children[0]
			doc.Selection = &html.Range{StartContainer: node, StartOffset: 0, EndContainer: node, EndOffset: 2}
		}
		img, _ := render.RenderDocument(t, doc, 300, 150, render.WithEditingState())
		return inkOf(t, img)
	}
	if got, want := page(true), page(false); !sameInk(got, want) {
		t.Errorf("text with its first two characters selected: ink %dx%d, want %dx%d", len(got[0]), len(got), len(want[0]), len(want))
	}
}

// The runs of a right-to-left fragment are drawn in the order of its
// reordered text: two Hebrew words of a monospace text, set in the
// monospace fallback font around a space of the primary font, stay in
// their places.
func TestRightToLeftTextPaintedRunByRunInVisualOrder(t *testing.T) {
	style := `direction: rtl; font: 30px/40px monospace`
	got := renderFallbackText(t, `<div style="`+style+`">&#x5D0;&#x5D1;&#x5D2; &#x5D3;&#x5D4;</div>`)
	want := renderFallbackText(t, `<div style="`+style+`"><span>&#x5D0;&#x5D1;&#x5D2;</span> <span>&#x5D3;&#x5D4;</span></div>`)
	if !sameInk(got, want) {
		t.Errorf("two Hebrew words in one fragment are not drawn as in two: ink %dx%d, want %dx%d", len(got[0]), len(got), len(want[0]), len(want))
	}
}
