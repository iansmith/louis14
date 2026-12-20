package render_test

import (
	"bytes"
	"image"
	"slices"
	"testing"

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
