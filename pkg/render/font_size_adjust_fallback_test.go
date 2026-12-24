package render

import (
	"image"
	"math"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/layout"
	"louis14/pkg/text"
	"louis14/pkg/text/fontselection"
)

// TestFontSizeAdjustFallbackFont_LayoutAndPaintAgree: a fallback font that
// font-size-adjust sizes by its own aspect value is laid out and painted at
// that one size.
func TestFontSizeAdjustFallbackFont_LayoutAndPaintAgree(t *testing.T) {
	const content = "aaaaaaaaaa"
	doc := ParsePage(t, `<!DOCTYPE html><style>
@font-face { font-family: LOU1389-Paint; src: url(ahem-ex-500.otf); unicode-range: U+20; }
body { margin: 0 }
div { font: 50px LOU1389-Paint, serif; font-size-adjust: from-font }
</style><div>`+content+`</div>`)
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
			if b.Text == content {
				box = b
			}
			find(b.Children)
		}
	}
	find(engine.Layout(doc))
	if box == nil {
		t.Fatal("no text box")
	}

	// Liberation Serif at the size that gives it ahem-ex-500's x-height.
	serif := fonts.NewFont("serif", fontselection.NormalRequest, false, false, true, css.FontSynthesisStyleAuto)
	ownSize := 0.5 / (text.FontXHeightFromFont(50, serif.PrimaryFontPath()) / 50) * 50
	want := serif.Shape(content, nil, ownSize, nil).Width

	r := NewRendererForImage(image.NewRGBA(image.Rect(0, 0, 800, 100)))
	r.SetFonts(fonts)
	layer := newPaintLayer(box)
	painted := r.fontOfLayer(layer).Shape(content, nil, layer.FontSize, layer.FontFeatures).Width
	if math.Abs(box.Width-want) > 0.02 || math.Abs(painted-want) > 0.02 {
		t.Errorf("laid out %v wide and painted %v wide, want %v, Liberation Serif at %vpx",
			box.Width, painted, want, ownSize)
	}
}
