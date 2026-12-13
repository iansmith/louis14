package render_test

import (
	"image"
	"image/color"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// highlightOverlayPage renders text (Ahem, 20px, one line at the origin)
// with rules, the div's text selected over [selStart, selEnd) and, when
// customEnd > 0, a custom highlight "h" over [0, customEnd).
func highlightOverlayPage(t *testing.T, rules, text string, selStart, selEnd, customEnd int) *image.RGBA {
	t.Helper()
	doc := render.ParsePage(t, `<!DOCTYPE html><style>
	body { margin: 0 }
	div { font: 20px/20px Ahem; color: black }
	`+rules+`
</style><div id="d">`+text+`</div>`)
	node := doc.Root.ElementByID("d").Children[0]
	if selEnd > selStart {
		doc.Selection = &html.Range{StartContainer: node, StartOffset: selStart, EndContainer: node, EndOffset: selEnd}
	}
	if customEnd > 0 {
		doc.CustomHighlights = map[string][]*html.Range{
			"h": {{StartContainer: node, StartOffset: 0, EndContainer: node, EndOffset: customEnd}},
		}
		doc.CustomHighlightOrder = []string{"h"}
	}
	img, _ := render.RenderDocument(t, doc, 100, 40, render.WithEditingState())
	return img
}

// The originating element's shadow is painted for the whole fragment
// before any highlight overlay (TextFragmentPainter::Paint, case kOverlay:
// PaintOriginatingShadow then PaintHighlightOverlays,
// core/paint/text_fragment_painter.cc:770-776 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a highlight's background
// covers the shadow of the glyphs it highlights. The first X's shadow
// reaches 5px into the space after it.
func TestHighlightOverlay_BackgroundCoversOriginatingShadow(t *testing.T) {
	img := highlightOverlayPage(t, `
	div { text-shadow: 5px 0 blue }
	div::selection { background-color: yellow; color: black }`, "X X", 0, 3, 0)
	wantPixel(t, img, 22, 10, inlineLayerYellow, "the selection background covers the originating shadow")
	wantPixel(t, img, 30, 10, inlineLayerYellow, "selection background in the space")
}

// A highlight layer's own shadow is painted after that layer's background
// (HighlightPainter::PaintHighlightOverlays, core/paint/
// highlight_painter.cc:862-940, same SHA).
func TestHighlightOverlay_LayerShadowPaintsOverItsBackground(t *testing.T) {
	img := highlightOverlayPage(t, `
	div { text-shadow: 5px 0 blue }
	div::selection { background-color: yellow; color: black; text-shadow: 5px 0 lime }`, "X X", 0, 3, 0)
	wantPixel(t, img, 22, 10, inlineLayerLime, "the selection's shadow over its background")
}

// Every part's text proper is painted after all shadows
// (PaintHighlightOverlays' last loop, highlight_painter.cc:942-996, same
// SHA): the second X's originating shadow, 25px to the left, lies under
// the first X's glyph even though the first X is an earlier part.
func TestHighlightOverlay_TextProperPaintsOverLaterPartsShadows(t *testing.T) {
	img := highlightOverlayPage(t, `
	div { text-shadow: -25px 0 blue }
	div::selection { color: black }`, "XX", 0, 1, 0)
	wantPixel(t, img, 10, 10, black, "the first glyph over the second glyph's shadow")
}

// Each active layer paints its own background, bottom layer first
// (PaintHighlightOverlays' per-layer loop, highlight_painter.cc:862-907,
// same SHA): half-transparent red under half-transparent blue.
func TestHighlightOverlay_EachLayerPaintsItsBackground(t *testing.T) {
	img := highlightOverlayPage(t, `
	div { color: transparent }
	div::highlight(h) { background-color: rgba(255, 0, 0, 0.5); color: transparent }
	div::selection { background-color: rgba(0, 0, 255, 0.5); color: transparent }`, "XXX", 0, 2, 3)
	// White, then red at 0.5 (255,128,128), then blue at 0.5.
	wantPixelWithinOne(t, img, 10, 10, color.RGBA{128, 64, 191, 255}, "selection over the custom highlight")
	wantPixelWithinOne(t, img, 50, 10, color.RGBA{255, 128, 128, 255}, "the custom highlight alone")
}

// With no highlight, shadows are painted before the decorations when there
// are both (TextFragmentPainter::Paint, case kNoHighlights:
// paint_shadows_first, text_fragment_painter.cc:739-757, same SHA): the
// underline lies over the glyphs' shadow.
func TestTextPaint_ShadowPaintsBelowUnderline(t *testing.T) {
	img := highlightOverlayPage(t, `
	div { color: transparent; text-shadow: 0 0 blue; text-decoration: underline red;
	      text-decoration-thickness: 2px; text-decoration-skip-ink: none }`, "XXX", 0, 0, 0)
	if got := columnColors(img, 30, 0, 20); got[canvasRed] != 2 {
		t.Errorf("column through the text = %v, want 2px of red underline over the blue shadow", got)
	}
}
