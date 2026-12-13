package render_test

import (
	"image"
	"image/color"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// fastSelectionPage renders "ii∫∫∫" in the italic CSSTest face, whose ∫
// overhangs its advance on both sides, orange on black, with the characters
// [selStart, selEnd) selected and painted by selectionRule. It is the page
// of css-pseudo/selection-background-painting-order.html.
func fastSelectionPage(t *testing.T, selectionRule string, selStart, selEnd int) *image.RGBA {
	t.Helper()
	doc := render.ParsePage(t, `<!DOCTYPE html><style>
@font-face { font-family: CSSTest; src: url(CSSTest/csstest-basic-italic.ttf) }
body { margin: 0 }
main { font: 80px/1 CSSTest; margin: 40px; width: min-content }
span { background: black; color: orange }
span::selection { `+selectionRule+` }
</style><main><span id="d">ii∫∫∫</span></main>`)
	node := doc.Root.ElementByID("d").Children[0]
	doc.Selection = &html.Range{StartContainer: node, StartOffset: selStart, EndContainer: node, EndOffset: selEnd}
	img, _ := render.RenderDocument(t, doc, 400, 200, render.WithEditingState())
	return img
}

// With only a selection over a text fragment, and no decorations, the
// unselected text is painted whole before the selection background
// (SelectionPaintState::PaintSuppressingTextProperWhereSelected then
// PaintSelectionBackground; TextFragmentPainter::Paint, case kFastSelection,
// core/paint/text_fragment_painter.cc:764-789 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). So the tail of the first
// unselected ∫, which reaches back into the selection, shows through the
// translucent background: orange under 75% blue is rgb(64, 41, 191).
func TestFastSelection_BackgroundPaintsOverUnselectedText(t *testing.T) {
	img := fastSelectionPage(t, "background: #0000FFC0; color: transparent", 0, 3)
	dimmedOrange := pixelBounds(img, func(c color.RGBA) bool {
		return c.R >= 48 && c.R <= 80 && c.G >= 25 && c.G <= 60 && c.B >= 170
	})
	if dimmedOrange.Empty() {
		t.Error("no orange dimmed by the selection background: the unselected ∫ must reach under it")
	}
}

// The selected text that falls outside the selection rectangle is painted
// in the originating style, and only what is inside it in the selection's
// (TextPainter::PaintSelectedText, core/paint/text_painter.cc:468-507, same
// SHA). The last ∫ overhangs the end of the text, past the rectangle, so its
// hook stays orange though the selection's color is transparent.
func TestFastSelection_SelectedTextOutsideTheRectKeepsItsColor(t *testing.T) {
	img := fastSelectionPage(t, "background: transparent; color: transparent", 3, 5)
	black := pixelBounds(img, func(c color.RGBA) bool { return c.R == 0 && c.G == 0 && c.B == 0 && c.A == 255 })
	if black.Empty() {
		t.Fatal("the text's black background is not painted")
	}
	orangePastTheText := pixelBounds(img, func(c color.RGBA) bool { return c.R == 255 && c.G == 165 && c.B == 0 }).
		Intersect(image.Rect(black.Max.X, 0, img.Bounds().Max.X, img.Bounds().Max.Y))
	if orangePastTheText.Empty() {
		t.Errorf("no orange past the end of the text (x >= %d): the last ∫'s hook must keep the originating color", black.Max.X)
	}
}
