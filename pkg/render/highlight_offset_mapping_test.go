package render_test

import (
	"image"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// A highlight is behind the characters its range is on, also after white space,
// line breaks, soft hyphens and bidi controls that no line paints. The
// rectangles wanted are where Chrome 159 paints them; those of ::target-text,
// which has no script interface, are ::highlight's.
func TestHighlightAfterUnpaintedText(t *testing.T) {
	const (
		// 20px Ahem from (10, 20).
		pre         = "white-space:pre;"
		wrapped     = "width:60px;"
		firstLetter = "#t::first-letter{color:transparent}"
	)
	for _, kind := range highlightKinds {
		for _, c := range []struct {
			name, sheet, style, inner string
			// The text node, in tree order, and the range in it.
			node, start, end int
			want             image.Rectangle
		}{
			{"line break", "", pre, "XX\nXXX", 0, 4, 5, image.Rect(30, 40, 50, 60)},
			{"line break, text-fit", "", pre + textFitGrow, "XX\nXXX", 0, 4, 5, image.Rect(50, 60, 90, 100)},
			{"blank line", "", pre, "XX\n\nXXX", 0, 5, 6, image.Rect(30, 60, 50, 80)},
			{"line break before a preserved space", "", pre, "XX\n XX", 0, 4, 5, image.Rect(30, 40, 50, 60)},
			{"line break, pre-line", "", "white-space:pre-line;", "XX \n XXX", 0, 6, 7, image.Rect(30, 40, 50, 60)},
			{"space at a wrapped line's end", "", wrapped, "XXX XXX", 0, 5, 6, image.Rect(30, 40, 50, 60)},
			{"space before the first line", "", wrapped, " XXX", 0, 2, 3, image.Rect(30, 20, 50, 40)},
			{"collapsed spaces", "", "", "XX  XXX", 0, 5, 6, image.Rect(90, 20, 110, 40)},
			{"all", "", "", " XXX  XX", 0, 0, 8, image.Rect(10, 20, 130, 40)},
			{"transformed", "", pre + "text-transform:uppercase;", "xx\nxßx", 0, 4, 5, image.Rect(30, 40, 70, 60)},
			{"full-width space before a line break", "", pre + "text-transform:full-width;", "X \nXXX", 0, 4, 5, image.Rect(30, 40, 50, 60)},
			{"full-width space alone", "", pre + "text-transform:full-width;", "X \nXXX", 0, 1, 2, image.Rect(30, 20, 50, 40)},
			{"full-width space and bidi control", "", pre + "text-transform:full-width;", "X &#x202e;\nXXX", 0, 5, 6, image.Rect(30, 40, 50, 60)},
			{"full-width space before the full-width character", "", pre + "text-transform:full-width;", "X \u3000X \nX", 0, 6, 7, image.Rect(10, 40, 30, 60)},
			{"full-width space and line break before the full-width character", "", pre + "text-transform:full-width;", "X \n\u3000XX", 0, 1, 2, image.Rect(30, 20, 50, 40)},
			{"full-width character after three line breaks", "", pre + "text-transform:full-width;", "X \n\n\n\u3000XX", 0, 5, 6, image.Rect(10, 80, 30, 100)},
			{"text after three line breaks and the full-width character", "", pre + "text-transform:full-width;", "X \n\n\n\u3000XX", 0, 6, 7, image.Rect(30, 80, 50, 100)},
			{"full-width spaces before a line break at the end", "", pre + "text-transform:full-width;", "\u00c9X  \n", 0, 3, 4, image.Rect(70, 20, 90, 40)},
			{"right to left", "", wrapped + "direction:rtl;unicode-bidi:bidi-override;", "XX XXX", 0, 5, 6, image.Rect(10, 40, 30, 60)},
			{"bidi control", "", "", "X&#x202e;XXX", 0, 3, 4, image.Rect(50, 20, 70, 40)},
			{"space and bidi control", "", "", "X &#x202e;XX&#x202c; X", 0, 7, 8, image.Rect(110, 20, 130, 40)},
			{"soft hyphen", "", wrapped, "X XX&shy;XXX", 0, 6, 7, image.Rect(30, 60, 50, 80)},
			{"after a comment", "", pre, "XX\n<!-- -->\nXXX", 1, 2, 3, image.Rect(30, 60, 50, 80)},
			{"nested", "", wrapped, "XX <b> XX</b> XX", 1, 2, 3, image.Rect(30, 40, 50, 60)},
			{"after nested", "", wrapped, "XX <b>XX</b> XX", 2, 2, 3, image.Rect(30, 60, 50, 80)},
			{"ellipsis", "", wrapped + "white-space:nowrap;overflow:hidden;text-overflow:ellipsis;", " XXXXX", 0, 2, 3, image.Rect(30, 20, 50, 40)},
			{"::first-letter", firstLetter, wrapped, " XXX XXX", 0, 1, 2, image.Rect(10, 20, 30, 40)},
			{"after ::first-letter", firstLetter, wrapped, " XXX XXX", 0, 6, 7, image.Rect(30, 40, 50, 60)},
		} {
			t.Run(kind+", "+c.name, func(t *testing.T) {
				doc := highlightedTextPage(t, kind, c.sheet, c.style, c.inner)
				highlightRange(doc, kind, textNodesAsWritten(doc.Root.ElementByID("t"))[c.node], c.start, c.end)
				img, _ := render.RenderDocument(t, doc, 220, 160, render.WithEditingState())
				if got := pixelBounds(img, isRed); got != c.want {
					t.Errorf("background painted at %v, want %v", got, c.want)
				}
			})
		}
	}
}

// A highlight is behind its character also where the parser dropped a line
// break from the DOM's text (LOU-974). The first X after the U+3000 is at [3, 4)
// here and at [4, 5) in Chrome 159, which paints it at the rectangle wanted.
func TestHighlightInCollapsedFullWidthText(t *testing.T) {
	want := image.Rect(50, 40, 70, 60)
	for _, kind := range highlightKinds {
		t.Run(kind, func(t *testing.T) {
			doc := highlightedTextPage(t, kind, "", "white-space:pre;text-transform:full-width;", "X\n \u3000XX")
			highlightRange(doc, kind, doc.Root.ElementByID("t").Children[0], 3, 4)
			img, _ := render.RenderDocument(t, doc, 220, 160, render.WithEditingState())
			if got := pixelBounds(img, isRed); got != want {
				t.Errorf("background painted at %v, want %v", got, want)
			}
		})
	}
}

// highlightedTextPage returns a page with inner in the element t, 20px Ahem
// from (10, 20), and red highlights of that kind.
func highlightedTextPage(t *testing.T, kind, sheet, style, inner string) *html.Document {
	t.Helper()
	return render.ParsePage(t, `<style>`+sheet+`::`+kind+`{background:red;color:transparent}</style>`+
		`<body style="margin:0"><div id="t" style="position:absolute;left:10px;top:20px;width:120px;font:20px/1 Ahem;color:transparent;`+style+`">`+inner+`</div></body>`)
}

// textNodesAsWritten returns the text nodes under n in tree order. Each gets
// the white space it was written with, as in a browser (the parser collapses
// it, LOU-974), so that offsets count in the text as written.
func textNodesAsWritten(n *html.Node) []*html.Node {
	if n.Type == html.TextNode {
		n.Text = n.RawText
		return []*html.Node{n}
	}
	var nodes []*html.Node
	for _, child := range n.Children {
		nodes = append(nodes, textNodesAsWritten(child)...)
	}
	return nodes
}
