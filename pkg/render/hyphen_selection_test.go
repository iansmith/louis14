package render_test

import (
	"testing"

	"louis14/pkg/render"
)

// The hyphen of a broken line has no text of the DOM: it is selected whole
// where the character before it is, the soft hyphen
// (LayoutSelection::ComputeSelectionStatus of generated text,
// core/editing/layout_selection.cc:663-701 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and it, not the text before it,
// selects the soft line break. Every want is what Chrome 159 paints.
func TestSelection_HyphenString(t *testing.T) {
	const page = `<!DOCTYPE html><style>
	body { margin: 0 }
	div { font: 20px/20px Ahem; width: 70px; color: transparent; hyphenate-character: "Z" }
	div::selection { background: lime; color: transparent }
</style>`
	type want struct {
		x, y     int
		selected bool
		why      string
	}
	for _, tc := range []struct {
		name, style string
		end         int // Offsets of "XX\u00adYYYY" from 0.
		wants       []want
	}{
		{"before the soft hyphen", "", 2, []want{
			{10, 10, true, "XX"}, {50, 10, false, "the hyphen"}}},
		{"with the soft hyphen", "", 3, []want{
			{10, 10, true, "XX"}, {50, 10, true, "the hyphen"}, {10, 30, false, "line 2"}}},
		{"one character of line 2", "", 4, []want{
			{10, 30, true, "the first Y"}, {30, 30, false, "the second Y"}}},
		{"all", "", 7, []want{
			{50, 10, true, "the hyphen"}, {70, 10, true, "the line break, past the hyphen"}, {90, 10, false, "past the line break"}}},
		{"right to left, before the soft hyphen", "direction: rtl; unicode-bidi: bidi-override", 2, []want{
			{40, 10, true, "XX"}, {20, 10, false, "the hyphen"}}},
		{"right to left, with the soft hyphen", "direction: rtl; unicode-bidi: bidi-override", 3, []want{
			{40, 10, true, "XX"}, {20, 10, true, "the hyphen"}}},
	} {
		doc := render.ParsePage(t, page+`<div id="d" style="`+tc.style+`">XX&shy;YYYY</div>`)
		text := doc.Root.ElementByID("d").Children[0]
		highlightRange(doc, "selection", text, 0, tc.end)
		img, _ := render.RenderDocument(t, doc, 100, 60, render.WithEditingState())
		for _, w := range tc.wants {
			pixel := canvasWhite
			if w.selected {
				pixel = inlineLayerLime
			}
			wantPixel(t, img, w.x, w.y, pixel, tc.name+": "+w.why)
		}
	}
}
