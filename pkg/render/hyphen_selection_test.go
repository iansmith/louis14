package render_test

import (
	"image"
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// The hyphen of a broken line has no text of the DOM: it is selected whole
// where the character before it is, the soft hyphen
// (LayoutSelection::ComputeSelectionStatus of generated text,
// core/editing/layout_selection.cc:663-701 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and it, not the text before it,
// selects the soft line break. That character is found in the fragments
// before the hyphen in visual order (FragmentItem::StartOffsetInContainer,
// core/layout/inline/fragment_item.cc:619-638 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so a hyphen that comes first
// on the first line, right to left, is never selected. Every want is what
// Chrome 159 paints.
func TestSelection_HyphenString(t *testing.T) {
	type want struct {
		x, y     int
		selected bool
		why      string
	}
	const (
		one   = "XX&shy;YYYY"
		two   = "X&shy;X&shy;YYYY"
		sharp = "ß&shy;x&shy;yyyy" // Uppercase, ß is the two letters SS: offsets past it move.
		upper = "width: 90px; text-transform: uppercase"
		rtl   = "direction: rtl; unicode-bidi: bidi-override"
	)
	for _, tc := range []struct {
		name, style, text string
		from, to          int // UTF-16 offsets in the text.
		wants             []want
	}{
		{"before the soft hyphen", "", one, 0, 2, []want{
			{10, 10, true, "XX"}, {50, 10, false, "the hyphen"}}},
		{"with the soft hyphen", "", one, 0, 3, []want{
			{10, 10, true, "XX"}, {50, 10, true, "the hyphen"}, {10, 30, false, "line 2"}}},
		{"one character of line 2", "", one, 0, 4, []want{
			{10, 30, true, "the first Y"}, {30, 30, false, "the second Y"}}},
		{"all", "", one, 0, 7, []want{
			{50, 10, true, "the hyphen"}, {70, 10, true, "the line break, past the hyphen"}, {90, 10, false, "past the line break"}}},
		{"an earlier soft hyphen, before the hyphen's", "", two, 0, 2, []want{
			{10, 10, true, "the first X"}, {30, 10, false, "the second X"}, {50, 10, false, "the hyphen"}}},
		{"an earlier soft hyphen, with the hyphen's", "", two, 2, 4, []want{
			{10, 10, false, "the first X"}, {30, 10, true, "the second X"}, {50, 10, true, "the hyphen"}}},
		{"an earlier soft hyphen, line 2", "", two, 4, 5, []want{
			{10, 30, true, "the first Y"}, {30, 30, false, "the second Y"}, {50, 10, false, "the hyphen"}}},
		{"transformed, before the hyphen's soft hyphen", upper, sharp, 0, 2, []want{
			{10, 10, true, "SS"}, {50, 10, false, "X"}, {70, 10, false, "the hyphen"}}},
		{"transformed, with the hyphen's soft hyphen", upper, sharp, 2, 4, []want{
			{10, 10, false, "SS"}, {50, 10, true, "X"}, {70, 10, true, "the hyphen"}}},
		{"right to left, before the soft hyphen", rtl, one, 0, 2, []want{
			{40, 10, true, "XX"}, {20, 10, false, "the hyphen"}}},
		{"right to left, with the soft hyphen", rtl, one, 0, 3, []want{
			{40, 10, true, "XX"}, {20, 10, false, "the hyphen, first on its line"}}},
		// The soft hyphen before the text is in no fragment before the hyphen.
		{"right to left, up to a leading soft hyphen", rtl, "&shy;XX&shy;YYYY", 0, 3, []want{
			{40, 10, true, "XX"}, {20, 10, false, "the hyphen, first on its line"}}},
		{"right to left, all", rtl, two, 0, 8, []want{
			{60, 10, true, "the first X"}, {40, 10, true, "the second X"}, {20, 10, false, "the hyphen"}, {5, 10, false, "past the hyphen"}}},
		{"right to left, an earlier soft hyphen", rtl, two, 2, 4, []want{
			{60, 10, false, "the first X"}, {40, 10, true, "the second X"}, {20, 10, false, "the hyphen"}}},
	} {
		img := renderHyphenSelection(t, "", tc.style, tc.text, tc.from, tc.to)
		for _, w := range tc.wants {
			pixel := canvasWhite
			if w.selected {
				pixel = inlineLayerLime
			}
			wantPixel(t, img, w.x, w.y, pixel, tc.name+": "+w.why)
		}
	}
}

// A ::first-letter splits its text. The hyphen of a later break is still
// selected with the text's soft hyphen, as Chrome 159 does.
func TestSelection_HyphenStringAfterFirstLetter(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to int // UTF-16 offsets in the text.
		want     color.RGBA
	}{
		{"all", 0, 7, inlineLayerLime},
		{"past the soft hyphen", 3, 7, canvasWhite},
	} {
		img := renderHyphenSelection(t, "div::first-letter { color: transparent }", "", "XX&shy;YYYY", tc.from, tc.to)
		wantPixel(t, img, 50, 10, tc.want, tc.name+": the hyphen")
	}
}

// renderHyphenSelection renders a 70px block of text in 20px Ahem, hyphenated
// with "Z", with the UTF-16 range [from, to) of its first text selected.
func renderHyphenSelection(t *testing.T, sheet, style, text string, from, to int) *image.RGBA {
	t.Helper()
	doc := render.ParsePage(t, `<!DOCTYPE html><style>
	body { margin: 0 }
	div { font: 20px/20px Ahem; width: 70px; color: transparent; hyphenate-character: "Z" }
	div::selection { background: lime; color: transparent }
	`+sheet+`
</style><div id="d" style="`+style+`">`+text+`</div>`)
	highlightRange(doc, "selection", doc.Root.ElementByID("d").Children[0], from, to)
	img, _ := render.RenderDocument(t, doc, 100, 60, render.WithEditingState())
	return img
}
