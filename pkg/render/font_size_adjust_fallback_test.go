package render

import (
	"fmt"
	"image"
	"math"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/layout"
	"louis14/pkg/text"
	"louis14/pkg/text/fontselection"
)

const sizeAdjustFallbackContent = "aaaaaaaaaa"

// sizeAdjustFallbackPage lays out sizeAdjustFallbackContent at fontSize with
// adjust, in a primary face (ahem-ex-500, x-height 0.5em) that has only the
// space, so that the text is in the serif fallback. It returns a renderer of
// the page, the text's layer and the serif font.
func sizeAdjustFallbackPage(t *testing.T, fontSize float64, adjust string) (*Renderer, *PaintLayer, *text.Font) {
	t.Helper()
	doc := ParsePage(t, fmt.Sprintf(`<!DOCTYPE html><style>
@font-face { font-family: LOU1389-Paint; src: url(ahem-ex-500.otf); unicode-range: U+20; }
body { margin: 0 }
div { font: %vpx LOU1389-Paint, serif; font-size-adjust: %s }
</style><div>%s</div>`, fontSize, adjust, sizeAdjustFallbackContent))
	fonts, ok := pageFontConfig(t, doc, 800, 600)
	if !ok {
		t.Fatal("the page declares no @font-face")
	}
	engine := layout.NewLayoutEngine(800, 600)
	engine.SetFontConfig(fonts)
	var box *layout.Box
	var find func([]*layout.Box)
	find = func(boxes []*layout.Box) {
		for _, b := range boxes {
			if b.Text == sizeAdjustFallbackContent {
				box = b
			}
			find(b.Children)
		}
	}
	find(engine.Layout(doc))
	if box == nil {
		t.Fatal("no text box")
	}
	r := NewRendererForImage(image.NewRGBA(image.Rect(0, 0, 800, 100)))
	r.SetFonts(fonts)
	t.Cleanup(r.closeTempFonts)
	serif := fonts.NewFont("serif", fontselection.NormalRequest, false, false, true, css.FontSynthesisStyleAuto)
	return r, newPaintLayer(box), serif
}

// TestFontSizeAdjustFallbackFont_LayoutAndPaintAgree: a fallback font that
// font-size-adjust sizes by its own aspect value is laid out and painted at
// that one size.
func TestFontSizeAdjustFallbackFont_LayoutAndPaintAgree(t *testing.T) {
	r, layer, serif := sizeAdjustFallbackPage(t, 50, "from-font")

	// Liberation Serif at the size that gives it ahem-ex-500's x-height.
	ownSize := 0.5 / (text.FontXHeightFromFont(50, serif.PrimaryFontPath()) / 50) * 50
	want := serif.Shape(sizeAdjustFallbackContent, nil, ownSize, nil).Width

	painted := r.fontOfLayer(layer).Shape(sizeAdjustFallbackContent, nil, layer.FontSize, layer.FontFeatures).Width
	if math.Abs(layer.Box.Width-want) > 0.02 || math.Abs(painted-want) > 0.02 {
		t.Errorf("laid out %v wide and painted %v wide, want %v, Liberation Serif at %vpx",
			layer.Box.Width, painted, want, ownSize)
	}
}

// TestFontSizeAdjustFallbackFont_PaintedAtTheLayoutSize: the renderer's font of
// a fallback face has the size layout shaped it at, rounded as every font the
// renderer opens is, also where the primary font's used size is a fraction of
// a pixel.
func TestFontSizeAdjustFallbackFont_PaintedAtTheLayoutSize(t *testing.T) {
	// The primary font is used at half the computed size.
	for _, size := range []float64{35, 39} {
		r, layer, serif := sizeAdjustFallbackPage(t, size, "0.25")
		ownSize := 0.25 / (text.FontXHeightFromFont(size, serif.PrimaryFontPath()) / size) * size

		painted := r.measureTextStr(sizeAdjustFallbackContent, r.fontIDForLayer(layer), layer.featureInputs())
		want := r.measureInFont(sizeAdjustFallbackContent, r.openFont(serif.PrimaryFontPath(), ownSize), layer.featureInputs())
		if painted != want {
			t.Errorf("%vpx: the fallback is painted %v wide, want %v, Liberation Serif at %vpx",
				size, painted, want, ownSize)
		}
	}
}
