package render_test

import (
	"image"
	"image/color"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

var highlightFuchsia = color.RGBA{255, 0, 255, 255}

// highlightDecorationColumn renders "X X" (Ahem, 20px, 10px down the page) with
// divRules on the div and selectionRules on its ::selection, selects the
// whole text, and returns how many pixels of each color the column through
// the middle of the space holds. The space has no glyph ink, so only
// text decorations paint there; they are 2px thick.
func highlightDecorationColumn(t *testing.T, divRules, selectionRules string) map[color.RGBA]int {
	t.Helper()
	doc := render.ParsePage(t, `<!DOCTYPE html><style>
	body { margin: 0 }
	div { margin-top: 10px; font: 20px/20px Ahem; color: red; `+divRules+` }
	div::selection { `+selectionRules+` }
	div, div::selection { text-decoration-thickness: 2px; text-decoration-skip-ink: none }
</style><div id="d">X X</div>`)
	text := doc.Root.ElementByID("d").Children[0]
	doc.Selection = &html.Range{StartContainer: text, StartOffset: 0, EndContainer: text, EndOffset: 3}
	img, _ := render.RenderDocument(t, doc, 80, 40, render.WithEditingState())
	return columnColors(img, 30, 0, 40)
}

// columnColors counts the pixels of each color in column x, rows [y0, y1).
func columnColors(img *image.RGBA, x, y0, y1 int) map[color.RGBA]int {
	counts := map[color.RGBA]int{}
	for y := y0; y < y1; y++ {
		counts[img.RGBAAt(x, y)]++
	}
	return counts
}

// In a highlighted part an originating decoration is painted in the part's
// current color (HighlightPainter::PaintDecorationsOnlyLineThrough,
// core/paint/highlight_painter.cc:1200-1255 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b: SetHighlightOverrideColor(
// part.style.current_color)). The highlight's text-decoration-color colors
// only the highlight's own decoration, and this ::selection has none.
func TestHighlightDecoration_OriginatingTakesPartCurrentColor(t *testing.T) {
	got := highlightDecorationColumn(t,
		"text-decoration: line-through blue",
		"color: lime; text-decoration-color: fuchsia")
	if got[inlineLayerLime] != 2 || got[highlightFuchsia] != 0 || got[gutterTestBlue] != 0 {
		t.Errorf("line-through under ::selection = %v, want 2px of lime (the selection's color)", got)
	}
}

// A highlight that sets no color has the color of the layer below
// (HighlightStyleUtils::ResolveColorsFromPreviousLayer,
// core/highlight/highlight_style_utils.cc:544-577, same SHA), here the
// originating element's red, and the originating decoration still loses its
// own blue.
func TestHighlightDecoration_OriginatingLosesItsColorUnderUncoloredHighlight(t *testing.T) {
	got := highlightDecorationColumn(t,
		"text-decoration: line-through blue",
		"background-color: yellow")
	if got[canvasRed] != 2 || got[gutterTestBlue] != 0 {
		t.Errorf("line-through under ::selection = %v, want 2px of red (the originating color)", got)
	}
}

// Each active highlight layer paints its own decoration beside the
// originating ones (HighlightOverlay::ComputeParts pushes one
// HighlightDecoration per active layer, core/paint/highlight_overlay.cc:
// 690-715, same SHA), colored by the layer's text-decoration-color.
func TestHighlightDecoration_LayerAddsItsOwnDecoration(t *testing.T) {
	got := highlightDecorationColumn(t,
		"text-decoration: line-through blue",
		"color: lime; text-decoration: underline fuchsia")
	if got[inlineLayerLime] != 2 || got[highlightFuchsia] != 2 || got[gutterTestBlue] != 0 {
		t.Errorf("decorations under ::selection = %v, want 2px lime line-through and 2px fuchsia underline", got)
	}
}

// A highlight's decoration is painted from the highlight's own style
// (TextDecorationPainter::UpdateDecorationInfo with the layer's style,
// highlight_painter.cc:1175-1178, same SHA): every line it names, not one.
func TestHighlightDecoration_LayerDecorationKeepsEveryLine(t *testing.T) {
	got := highlightDecorationColumn(t, "",
		"color: lime; text-decoration: overline line-through fuchsia")
	if got[highlightFuchsia] != 4 {
		t.Errorf("decorations under ::selection = %v, want 4px of fuchsia (overline and line-through)", got)
	}
}

// A highlight's text-decoration-color that is currentcolor is the layer's
// own color (HighlightStyleUtils::MaybeResolveColor falls back to the
// color property, highlight_style_utils.cc:300-313, same SHA).
func TestHighlightDecoration_LayerDecorationDefaultsToLayerColor(t *testing.T) {
	got := highlightDecorationColumn(t, "",
		"color: lime; text-decoration: underline")
	if got[inlineLayerLime] != 2 {
		t.Errorf("underline under ::selection = %v, want 2px of lime", got)
	}
}

// With no color set by the layer or any layer below it, that color is the
// originating element's (ResolveColorsFromPreviousLayer,
// highlight_style_utils.cc:544-577, same SHA).
func TestHighlightDecoration_LayerDecorationDefaultsToOriginatingColor(t *testing.T) {
	got := highlightDecorationColumn(t, "",
		"background-color: yellow; text-decoration: underline")
	if got[canvasRed] != 2 {
		t.Errorf("underline under ::selection = %v, want 2px of red (the originating color)", got)
	}
}
