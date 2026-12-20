package render_test

import "testing"

// -webkit-text-fill-color is the color glyphs are filled with, in place of
// color: TextPainter::TextPaintingStyle sets TextPaintStyle::fill_color from
// it and current_color from color (core/paint/text_painter.cc:693-696 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and TextPainter fills the glyphs
// in fill_color (text_painter.cc:120-121). The pixel is inside the first X.
func TestTextFillColor_FillsGlyphs(t *testing.T) {
	img := highlightOverlayPage(t, `div { color: red; -webkit-text-fill-color: lime }`, "X X", 0, 0, 0)
	wantPixel(t, img, 10, 10, inlineLayerLime, "glyph painted in -webkit-text-fill-color")
}

// The property is inherited (`inherited: true`, core/css/
// css_properties.json5:7874-7888, same SHA), and its initial value
// currentcolor is the color of the element that uses it
// (WebkitTextFillColor::ColorIncludingFallback resolves against
// style.GetCurrentColor(), core/css/properties/longhands/
// longhands_custom.cc:12106-12117).
func TestTextFillColor_Inherits(t *testing.T) {
	img := highlightOverlayPage(t, `
	body { -webkit-text-fill-color: lime }
	div { color: red }`, "X X", 0, 0, 0)
	wantPixel(t, img, 10, 10, inlineLayerLime, "glyph painted in the inherited -webkit-text-fill-color")

	img = highlightOverlayPage(t, `
	body { color: red; -webkit-text-fill-color: currentcolor }
	div { color: lime }`, "X X", 0, 0, 0)
	wantPixel(t, img, 10, 10, inlineLayerLime, "an inherited currentcolor fill is the div's own color")
}

// A currentcolor text-decoration-color is the fill color, not color
// (ComputedStyle::DecorationColorIncludingFallback, core/style/
// computed_style.cc:2465-2484 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The column runs through the space, where only the 2px underline paints.
func TestTextFillColor_ColorsCurrentColorDecoration(t *testing.T) {
	img := highlightOverlayPage(t, `div {
		color: red; -webkit-text-fill-color: lime;
		text-decoration: underline; text-decoration-thickness: 2px; text-decoration-skip-ink: none }`, "X X", 0, 0, 0)
	if got := columnColors(img, 30, 0, 40); got[inlineLayerLime] != 2 || got[canvasRed] != 0 {
		t.Errorf("underline column = %v, want 2px of lime (the fill color)", got)
	}
}

// A text-shadow without a color is in currentcolor, which stays color
// (TextPaintStyle::current_color, core/paint/text_painter.cc:693-694, same
// SHA). The first X's shadow covers the space after it.
func TestTextFillColor_LeavesCurrentColorShadow(t *testing.T) {
	img := highlightOverlayPage(t, `div { color: red; -webkit-text-fill-color: lime; text-shadow: 25px 0 }`, "X X", 0, 0, 0)
	wantPixel(t, img, 30, 10, canvasRed, "shadow in color, not in the fill color")
	wantPixel(t, img, 10, 10, inlineLayerLime, "glyph in the fill color")
}

// In a highlight that sets no color the glyphs are filled with the current
// color of the layer below, here the originating element's color, not with
// its fill color (HighlightStyleUtils::ResolveColorsFromPreviousLayer:
// fill_color = previous_layer_style.style.current_color, core/highlight/
// highlight_style_utils.cc:555-557 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTextFillColor_UncoloredHighlightFillsInCurrentColor(t *testing.T) {
	img := highlightOverlayPage(t, `
	div { color: red; -webkit-text-fill-color: lime }
	div::selection { background-color: yellow }`, "X X", 0, 3, 0)
	wantPixel(t, img, 10, 10, canvasRed, "selected glyph in the originating color")
	wantPixel(t, img, 30, 10, inlineLayerYellow, "selection background in the space")
}

// -webkit-text-fill-color does not apply to a highlight pseudo-element (it
// has no valid_for_highlight, css_properties.json5:7874-7888, same SHA), so
// the highlight's fill is its color (HighlightStyleUtils::MaybeResolveColor
// falls back to color, highlight_style_utils.cc:300-312). WPT
// css-pseudo/highlight-styling-003.html.
func TestTextFillColor_IgnoredInHighlight(t *testing.T) {
	img := highlightOverlayPage(t, `
	div { color: red; -webkit-text-fill-color: lime }
	div::selection { color: blue; -webkit-text-fill-color: yellow }`, "X X", 0, 3, 0)
	wantPixel(t, img, 10, 10, gutterTestBlue, "selected glyph in the selection's color")
}

// `initial` resets the fill to its initial value, currentcolor, which is the
// element's own color, not the inherited fill (default_value
// StyleColor::CurrentColor(), core/css/css_properties.json5:7882 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). `all: initial` resets it with
// every other property; the id makes the rule outrank the page's own div
// rule, and the div's font is restored after it.
func TestTextFillColor_InitialIsCurrentColor(t *testing.T) {
	img := highlightOverlayPage(t, `
	body { -webkit-text-fill-color: red }
	div { color: lime; -webkit-text-fill-color: initial }`, "X X", 0, 0, 0)
	wantPixel(t, img, 10, 10, inlineLayerLime, "initial fill is the div's own color")

	img = highlightOverlayPage(t, `
	body { -webkit-text-fill-color: red }
	div#d { all: initial; display: block; font: 20px/20px Ahem; color: lime }`, "X X", 0, 0, 0)
	wantPixel(t, img, 10, 10, inlineLayerLime, "all: initial resets the fill to the div's own color")
}
