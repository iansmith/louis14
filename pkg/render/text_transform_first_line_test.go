package render_test

import (
	"testing"

	"louis14/pkg/render"
)

// The text-transform of ::first-line is that of the texts on the first
// line and of no other. Blink lays the first line out with a second
// InlineItemsData whose text is transformed with the first-line style
// (InlineNode::ShapeTextForFirstLineIfNeeded, core/layout/inline/
// inline_node.cc:1787-1855 @ feb46ee808abee961e9321277b70b55697d3f8ad; :1799
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// In Ahem "p" is ink below the baseline alone and "P" the whole em square:
// at 20px the top of a line is ink for "P" and white for "p".
func TestTextTransform_OfFirstLine(t *testing.T) {
	const page = `<!DOCTYPE html><style>
		body { margin: 0; font: 20px/20px Ahem; color: green }
		p { margin: 0 }
	</style>`
	for _, tc := range []struct {
		name, html string
		want       [2]string // the text each line paints
	}{
		{"uppercase, of the first line alone",
			`<style>p::first-line { text-transform: uppercase }</style><p>pp pp<br>pp</p>`,
			[2]string{"PP PP", "pp"}},
		{"uppercase, of a text in an inline too",
			`<style>p::first-line { text-transform: uppercase }</style><p>p<span>pp</span><br>pp</p>`,
			[2]string{"PPP", "pp"}},
		{"capitalize that is the text's own too is not done again for the text of an inline",
			`<style>p, p::first-line { text-transform: capitalize }</style><p>p<span>pp</span><br>pp</p>`,
			[2]string{"Ppp", "Pp"}},
		{"uppercase, of a first line beside a block",
			`<style>div::first-line { text-transform: uppercase }</style><div>pp<p>pp</p></div>`,
			[2]string{"PP", "pp"}},
		{"uppercase, of generated content too",
			`<style>p::first-line { text-transform: uppercase } p::before { content: "pp" }</style><p>p<br>pp</p>`,
			[2]string{"PPP", "pp"}},
		{"uppercase, of a first letter too",
			`<style>p::first-line { text-transform: uppercase } p::first-letter { color: green }</style><p>pp pp<br>pp</p>`,
			[2]string{"PP PP", "pp"}},
		// The style of ::first-line inherits the text-transform of its
		// element, which is not one that ::first-line gives the line.
		{"none, of a block in an element whose ::first-line has no text-transform",
			`<style>div { text-transform: uppercase } div::first-line { color: green }</style>
			<div><p style="text-transform: none">pp</p></div>`,
			[2]string{"pp", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, _ := render.RenderDocument(t, render.ParsePage(t, page+tc.html), 200, 40)
			for line, text := range tc.want {
				for i, glyph := range text {
					top, descent := canvasWhite, canvasWhite
					if glyph != ' ' {
						descent = canvasGreen
					}
					if glyph == 'P' {
						top = canvasGreen
					}
					why := "glyph " + string(glyph) + " of " + text
					wantPixel(t, img, 20*i+10, 20*line+5, top, "the top of "+why)
					wantPixel(t, img, 20*i+10, 20*line+18, descent, "the descent of "+why)
				}
			}
		})
	}
}
