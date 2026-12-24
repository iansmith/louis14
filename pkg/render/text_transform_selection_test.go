package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// transformedSelectionPage holds "ﬁXX" (Ahem, 20px), which uppercase makes
// "FIXX": the three bytes of the ligature become two.
const transformedSelectionPage = `<!DOCTYPE html><style>
	body { margin: 0 }
	div { font: 20px/20px Ahem; width: 200px; color: transparent; text-transform: uppercase }
	div::selection { background: lime; color: transparent }
</style>`

// A selection's DOM offsets are mapped to the transformed text the
// fragments hold, through the offset map of the text's transform.
// InlineItemsBuilder (core/layout/inline/inline_items_builder.cc:625-640 @
// feb46ee808abee961e9321277b70b55697d3f8ad) builds the offset mapping units
// of such a text from TextOffsetMap::CreateLengthMap.
func TestSelection_OffsetsMapThroughTextTransform(t *testing.T) {
	for _, tc := range []struct {
		name       string
		start, end int // UTF-16 offsets in "ﬁXX"
		want       [4]color.RGBA
	}{
		{"the character after the ligature", 1, 2, [4]color.RGBA{canvasWhite, canvasWhite, inlineLayerLime, canvasWhite}},
		{"the ligature", 0, 1, [4]color.RGBA{inlineLayerLime, inlineLayerLime, canvasWhite, canvasWhite}},
		{"the last character", 2, 3, [4]color.RGBA{canvasWhite, canvasWhite, canvasWhite, inlineLayerLime}},
		{"all of it", 0, 3, [4]color.RGBA{inlineLayerLime, inlineLayerLime, inlineLayerLime, inlineLayerLime}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := render.ParsePage(t, transformedSelectionPage+`<div id="d">ﬁXX</div>`)
			text := doc.Root.ElementByID("d").Children[0]
			doc.Selection = &html.Range{StartContainer: text, StartOffset: tc.start, EndContainer: text, EndOffset: tc.end}
			img, _ := render.RenderDocument(t, doc, 200, 40, render.WithEditingState())
			for i, want := range tc.want {
				wantPixel(t, img, 20*i+10, 10, want, "glyph "+string("FIXX"[i])+" of FIXX")
			}
			wantPixel(t, img, 90, 10, canvasWhite, "nothing is selected past the text")
		})
	}
}

// A selection of the whole element selects every fragment of a text whose
// transform changes its length, in each of the element's texts.
func TestSelection_WholeElementWithTextTransform(t *testing.T) {
	img, _ := renderScripted(t, transformedSelectionPage+`<div id="d">ﬁX<!-- -->ﬀX</div>`+
		`<script>getSelection().selectAllChildren(document.getElementById("d"));</script>`,
		200, 40, render.WithEditingState())
	for i := range len("FIXFFX") {
		wantPixel(t, img, 20*i+10, 10, inlineLayerLime, "glyph "+string("FIXFFX"[i])+" of FIXFFX")
	}
	wantPixel(t, img, 130, 10, canvasWhite, "nothing is selected past the text")
}

// Whether a selection runs past a soft line break is decided in the
// transformed text too: "ﬁX XXX" is "FIX XXX", three glyphs to a line. A
// selection ending after the "X" (UTF-16 offset 2) ends at the fragment's
// end and does not select the break; one ending after the space does
// (LayoutSelection::ComputeSelectionStatus, core/editing/
// layout_selection.cc:695-760 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSelection_SoftLineBreakWithTextTransform(t *testing.T) {
	for _, tc := range []struct {
		end  int
		want color.RGBA
	}{{2, canvasWhite}, {3, inlineLayerLime}} {
		doc := render.ParsePage(t, transformedSelectionPage+`<style>div { width: 100px }</style><div id="d">ﬁX XXX</div>`)
		text := doc.Root.ElementByID("d").Children[0]
		doc.Selection = &html.Range{StartContainer: text, StartOffset: 0, EndContainer: text, EndOffset: tc.end}
		img, _ := render.RenderDocument(t, doc, 200, 60, render.WithEditingState())
		wantPixel(t, img, 50, 10, inlineLayerLime, "line 1 glyphs are selected")
		wantPixel(t, img, 70, 10, tc.want, "space-width widening past line 1")
	}
}

// Paint draws the text layout transformed and does not transform it again:
// the "p" in the <b> follows a letter, so capitalize leaves it, and Ahem's
// "p" has no ink above the baseline where its "P" has.
func TestPaint_DoesNotTransformTextAgain(t *testing.T) {
	doc := render.ParsePage(t, `<!DOCTYPE html><style>
		body { margin: 0; background: white }
		div { font: 100px/1 Ahem; color: black; text-transform: capitalize }
	</style><div>p<b style="font-weight: normal">p</b></div>`)
	img, _ := render.RenderDocument(t, doc, 300, 120)
	wantPixel(t, img, 50, 10, black, "the first letter is capitalized: P")
	wantPixel(t, img, 150, 10, canvasWhite, "the second is not: p has no ink above the baseline")
	wantPixel(t, img, 150, 90, black, "p has ink below the baseline")
}
