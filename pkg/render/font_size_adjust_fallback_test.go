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

// serifFont is fonts' serif, the fallback of sizeAdjustFallbackPage.
func serifFont(fonts text.FontConfig) *text.Font {
	return fonts.NewFont("serif", fontselection.NormalRequest, false, false, true, css.FontSynthesisStyleAuto)
}

// sizeForXHeight is the size font-size-adjust gives font for an x-height of
// aspect times the computed size.
func sizeForXHeight(font *text.Font, computed, aspect float64) float64 {
	return aspect / (text.FontXHeightFromFont(computed, font.PrimaryFontPath()) / computed) * computed
}

// sizeAdjustFallbackPage lays out sizeAdjustFallbackContent at fontSize with
// adjust, in a primary face (ahem-ex-500, x-height 0.5em) that has only the
// space, so that the text is in the serif fallback; more is markup after it. It
// returns a renderer of the page, the layer of each text by that text, and the
// serif font.
func sizeAdjustFallbackPage(t *testing.T, fontSize float64, adjust, more string) (*Renderer, map[string]*PaintLayer, *text.Font) {
	t.Helper()
	r, layers, fonts := fontFacePage(t, fmt.Sprintf(`<!DOCTYPE html><style>
@font-face { font-family: LOU1389-Paint; src: url(ahem-ex-500.otf); unicode-range: U+20; }
body { margin: 0 }
.sized { font: %vpx LOU1389-Paint, serif; font-size-adjust: %s }
</style><div class=sized>%s</div>%s`, fontSize, adjust, sizeAdjustFallbackContent, more))
	if layers[sizeAdjustFallbackContent] == nil {
		t.Fatal("no text box")
	}
	return r, layers, serifFont(fonts)
}

// fontFacePage lays out src, a page with @font-face rules, and returns a
// renderer of it, the layer of each text by that text, and the page's fonts.
func fontFacePage(t *testing.T, src string) (*Renderer, map[string]*PaintLayer, text.FontConfig) {
	t.Helper()
	doc := ParsePage(t, src)
	fonts, ok := pageFontConfig(t, doc, 800, 600)
	if !ok {
		t.Fatal("the page declares no @font-face")
	}
	engine := layout.NewLayoutEngine(800, 600)
	engine.SetFontConfig(fonts)
	layers := map[string]*PaintLayer{}
	var find func([]*layout.Box)
	find = func(boxes []*layout.Box) {
		for _, b := range boxes {
			if b.Text != "" {
				layers[b.Text] = newPaintLayer(b)
			}
			find(b.Children)
		}
	}
	find(engine.Layout(doc))
	r := NewRendererForImage(image.NewRGBA(image.Rect(0, 0, 800, 100)))
	r.SetFonts(fonts)
	t.Cleanup(r.closeTempFonts)
	return r, layers, fonts
}

// paintedWidth opens the font of layer and returns the width content is
// painted at in it.
func paintedWidth(r *Renderer, layer *PaintLayer, content string) float64 {
	return r.measureTextStr(content, r.fontIDForLayer(layer), layer.featureInputs())
}

// TestFontSizeAdjustFallbackFont_LayoutAndPaintAgree: a fallback font that
// font-size-adjust sizes by its own aspect value is laid out and painted at
// that one size.
func TestFontSizeAdjustFallbackFont_LayoutAndPaintAgree(t *testing.T) {
	r, layers, serif := sizeAdjustFallbackPage(t, 50, "from-font", "")
	layer := layers[sizeAdjustFallbackContent]

	// Liberation Serif at the size that gives it ahem-ex-500's x-height.
	ownSize := sizeForXHeight(serif, 50, 0.5)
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
		r, layers, serif := sizeAdjustFallbackPage(t, size, "0.25", "")
		layer := layers[sizeAdjustFallbackContent]
		ownSize := sizeForXHeight(serif, size, 0.25)

		painted := paintedWidth(r, layer, sizeAdjustFallbackContent)
		want := r.measureInFont(sizeAdjustFallbackContent, r.openFont(serif.PrimaryFontPath(), ownSize), layer.featureInputs())
		if painted != want {
			t.Errorf("%vpx: the fallback is painted %v wide, want %v, Liberation Serif at %vpx",
				size, painted, want, ownSize)
		}
	}
}

const plainSerifContent = "bbbbbbbbbb"

// plainSerifBesideFallbackPage is sizeAdjustFallbackPage at 50px from-font
// with plainSerifContent in serif at the size the fallback is sized to, so that
// the two open one font of the provider. It returns the plain text's layer and
// the sized text's.
func plainSerifBesideFallbackPage(t *testing.T) (r *Renderer, plain, sized *PaintLayer) {
	t.Helper()
	// Liberation Serif at the size that gives it ahem-ex-500's x-height.
	ownSize := math.Round(sizeForXHeight(serifFont(text.DefaultFontConfig()), 50, 0.5))
	r, layers, _ := sizeAdjustFallbackPage(t, 50, "from-font",
		fmt.Sprintf(`<div style="font: %vpx serif">%s</div>`, ownSize, plainSerifContent))
	if layers[plainSerifContent] == nil {
		t.Fatal("no plain text box")
	}
	return r, layers[plainSerifContent], layers[sizeAdjustFallbackContent]
}

// TestFontSizeAdjustFallbackFont_LeavesPlainTextItsSize: painting a fallback
// font that font-size-adjust sizes leaves text in the same font, at the same
// size, painted as before.
func TestFontSizeAdjustFallbackFont_LeavesPlainTextItsSize(t *testing.T) {
	r, plain, sized := plainSerifBesideFallbackPage(t)
	before := paintedWidth(r, plain, plainSerifContent)
	paintedWidth(r, sized, sizeAdjustFallbackContent)
	if after := paintedWidth(r, plain, plainSerifContent); after != before {
		t.Errorf("the plain text is %v wide after the sized fallback was painted, %v before", after, before)
	}
}

// TestFontSizeAdjustFallbackFont_LeavesAKeptFontItsSize: the same where the
// plain text's font was opened before the fallback and is used after it without
// being opened again, as SVG text keeps the font of each style
// (svgTextMeasurer).
func TestFontSizeAdjustFallbackFont_LeavesAKeptFontItsSize(t *testing.T) {
	r, plain, sized := plainSerifBesideFallbackPage(t)

	id := r.fontIDForLayer(plain)
	before := r.measureTextStr(plainSerifContent, id, plain.featureInputs())
	r.measureTextStr(sizeAdjustFallbackContent, r.fontIDForLayer(sized), sized.featureInputs())
	if after := r.measureTextStr(plainSerifContent, id, plain.featureInputs()); after != before {
		t.Errorf("the plain text is %v wide after the sized fallback was painted, %v before", after, before)
	}
}

// TestFontSizeAdjustFallbackFont_LeavesASizeAdjustFaceItsSize: 12px and 13px
// text in an @font-face with `size-adjust: 96%` open one font of the provider,
// and the fallback characters of each are still painted at its own size when
// its font is opened.
func TestFontSizeAdjustFallbackFont_LeavesASizeAdjustFaceItsSize(t *testing.T) {
	// The face has the space and "b": the rest of each text is in serif.
	const small, big = "b aaaaaaaaaa", "b mmmmmmmmmm"
	r, layers, _ := fontFacePage(t, fmt.Sprintf(`<!DOCTYPE html><style>
@font-face { font-family: LOU1389-SizeAdjust; src: url(ahem-ex-500.otf); unicode-range: U+20, U+62; size-adjust: 96%%; }
</style><div style="font: 12px LOU1389-SizeAdjust, serif">%s</div><div style="font: 13px LOU1389-SizeAdjust, serif">%s</div>`, small, big))
	for _, content := range []string{small, big} {
		layer := layers[content]
		if layer == nil {
			t.Fatalf("no text box for %q", content)
		}
		painted := paintedWidth(r, layer, content)
		if math.Abs(layer.Box.Width-painted) > 0.02 {
			t.Errorf("%q is laid out %v wide and painted %v wide", content, layer.Box.Width, painted)
		}
	}
}
