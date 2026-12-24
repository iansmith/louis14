package layout

import (
	"strings"
	"testing"
	"time"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// styledPage is a page of contents whose <html> and <body> have the styles
// root and body, the body with no margin.
func styledPage(root, body, contents string) string {
	return `<!DOCTYPE html><html style="` + root + `"><body style="margin: 0; ` + body + `">` + contents + `</body></html>`
}

// documentElementAndBody returns the <html> and <body> elements of doc.
func documentElementAndBody(t *testing.T, doc *html.Document) (root, body *html.Node) {
	t.Helper()
	root, body = findDOMElement(doc.Root, byTag("html")), findDOMElement(doc.Root, byTag("body"))
	if root == nil || body == nil {
		t.Fatal("the document has no <html> and <body>")
	}
	return root, body
}

// requestScrollOffset asks for offset on doc's view and on its <html> and
// <body> elements, whichever of them scroll.
func requestScrollOffset(t *testing.T, doc *html.Document, offset html.ScrollOffset) {
	t.Helper()
	root, body := documentElementAndBody(t, doc)
	for _, n := range []*html.Node{doc.Root, root, body} {
		n.ScrollOffset = offset
	}
}

// layoutScrolledPage lays src out at 800x600 with offset requested of its
// view, <html> and <body>.
func layoutScrolledPage(t *testing.T, src string, offset html.ScrollOffset) (*html.Document, map[*html.Node]*Box) {
	t.Helper()
	doc, err := html.Parse(src)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	requestScrollOffset(t, doc, offset)
	le := NewLayoutEngine(800, 600)
	le.Layout(doc)
	return doc, le.NodeBoxes()
}

// The overflow of the viewport-defining element is the viewport's: the
// element is no scroll container of its own (LayoutBlock::
// RespectsCSSOverflow is false for it, core/layout/layout_block.cc:166-170 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :115-119 @
// feb46ee808abee961e9321277b70b55697d3f8ad, so LayoutBox::UpdateFromStyle
// leaves HasNonVisibleOverflow off and LayoutObject::IsScrollContainer is
// false), and the LayoutView scrolls its contents (LayoutView::
// DocumentRect, layout_view.cc:801-804 and :799-802). Any other element's
// overflow stays its own.
func TestViewportDefiningElementScrollRange(t *testing.T) {
	for _, tc := range []struct {
		name, root, body string
		wantView         float64 // maximum vertical scroll offsets; the root never has one
		wantBody         float64
	}{
		{"hidden root", "overflow: hidden; height: 200px", "", 1400, 0},
		{"auto root", "overflow: auto; height: 200px", "", 1400, 0},
		{"clip root", "overflow: clip; height: 200px", "", 1400, 0},
		{"hidden body, visible root", "", "overflow: hidden; height: 200px", 1400, 0},
		{"clip body, visible root", "", "overflow: clip; height: 200px", 1400, 0},
		// The body's overflow does not propagate, so it keeps its scroller.
		{"hidden root and body", "overflow: hidden", "overflow: hidden; height: 200px", 0, 1800},
		{"contained body", "", "overflow: hidden; height: 200px; contain: paint", 0, 1800},
		{"contained root", "contain: layout", "overflow: hidden; height: 200px", 0, 1800},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, boxes := layoutScrolledPage(t, styledPage(tc.root, tc.body, `<div id="contents" style="height: 2000px"></div>`), html.ScrollOffset{Y: 100})
			root, body := documentElementAndBody(t, doc)
			for _, c := range []struct {
				name string
				node *html.Node
				max  float64
			}{{"view", doc.Root, tc.wantView}, {"html", root, 0}, {"body", body, tc.wantBody}} {
				if got := boxes[c.node].MaximumScrollOffset.Y; got != c.max {
					t.Errorf("%s: maximum scroll offset %v, want %v", c.name, got, c.max)
				}
			}
			if got := boxes[elementByID(doc.Root, "contents")].Y; got != -100 {
				t.Errorf("#contents at y %v, want -100, scrolled by one scroller", got)
			}
		})
	}
}

// Scrolling and clipping agree: the viewport-defining element clips none of
// its overflow (LayoutBox::ComputeOverflowClipAxes, layout_box.cc:
// 3948-3962 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3852-3864 @
// feb46ee808abee961e9321277b70b55697d3f8ad), or what the view scrolls into
// sight outside the element's box would be cut off. Paint containment clips
// whichever element it is on.
func TestViewportDefiningElementOverflowClip(t *testing.T) {
	for _, tc := range []struct {
		name, root, body   string
		wantRoot, wantBody OverflowClipAxes
	}{
		{"hidden root", "overflow: hidden", "", NoOverflowClip, NoOverflowClip},
		{"clip root", "overflow: clip", "", NoOverflowClip, NoOverflowClip},
		{"hidden body", "", "overflow: hidden", NoOverflowClip, NoOverflowClip},
		{"hidden root and body", "overflow: hidden", "overflow: hidden", NoOverflowClip, OverflowClipBothAxis},
		{"contained body", "", "overflow: hidden; contain: paint", NoOverflowClip, OverflowClipBothAxis},
		{"contained root", "overflow: hidden; contain: paint", "", OverflowClipBothAxis, NoOverflowClip},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, boxes := layoutScrolledPage(t, styledPage(tc.root, tc.body, ""), html.ScrollOffset{})
			root, body := documentElementAndBody(t, doc)
			if got := boxes[root].OverflowClipAxes; got != tc.wantRoot {
				t.Errorf("html clips axes %v, want %v", got, tc.wantRoot)
			}
			if got := boxes[body].OverflowClipAxes; got != tc.wantBody {
				t.Errorf("body clips axes %v, want %v", got, tc.wantBody)
			}
		})
	}
}

// viewScrolledContents has a sticky box 300px down, a fixed box and 2000px
// of contents.
const viewScrolledContents = `<div style="height: 2010px"><div style="height: 300px"></div>` +
	`<div id="sticky" style="position: sticky; top: 20px; left: 100px; width: 10px; height: 10px"></div>` +
	`<div id="fixed" style="position: fixed; left: 5px; top: 7px; width: 10px; height: 10px"></div>` +
	`<div style="height: 1700px"></div></div>`

// A box in a document whose viewport-defining element has `overflow: hidden`
// sticks to the view's scrollport, which does not move with the scroll and
// leaves out the view's gutters. A fixed box stays where it is. (PaintLayer::
// ContainingScrollContainerLayer, core/paint/paint_layer.cc:275-292 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, stops at scroll containers only,
// so it goes past that element to the view's layer.)
func TestViewScrollStickyAndFixed(t *testing.T) {
	gutter := classicScrollbarWidth(&css.Style{})
	for _, tc := range []struct {
		name, root, body string
		stickyX          float64
	}{
		{"hidden root", "overflow: hidden; height: 200px", "", 100},
		{"hidden body", "", "overflow: hidden; height: 200px", 100},
		{"hidden root with gutters", "scrollbar-gutter: stable both-edges; overflow: hidden; height: 200px", "", gutter + 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := styledPage(tc.root, tc.body, viewScrolledContents)
			doc, boxes := layoutScrolledPage(t, page, html.ScrollOffset{Y: 1000})
			if got := boxes[doc.Root].ScrollOffset.Y; got != 1000 {
				t.Fatalf("the view is scrolled by %v, want 1000", got)
			}
			if got := boxes[elementByID(doc.Root, "sticky")]; got.X != tc.stickyX || got.Y != 20 {
				t.Errorf("#sticky at (%v, %v), want (%v, 20)", got.X, got.Y, tc.stickyX)
			}
			if got := boxes[elementByID(doc.Root, "fixed")].Y; got != 7 {
				t.Errorf("#fixed at y %v, want 7", got)
			}
		})
	}
}

// The scrollport of a sticky box in a frame's document is the frame's view,
// whichever element defines the viewport.
func TestFrameViewScrollStickyAndFixed(t *testing.T) {
	const page = `<!DOCTYPE html><body style="margin: 0">` +
		`<iframe id="frame" src="child.html" style="position: absolute; left: 20px; top: 30px; border: 0; width: 100px; height: 100px"></iframe>`
	for _, tc := range []struct{ name, root, body string }{
		{"hidden root", "overflow: hidden", ""},
		{"hidden body", "", "overflow: hidden"},
		{"visible", "scrollbar-width: none", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner, pass := loadFramePage(t, page, styledPage(tc.root, tc.body, viewScrolledContents))
			requestScrollOffset(t, owner.NestedDocument, html.ScrollOffset{Y: 1000})
			boxes := pass()
			if got := boxes[owner.NestedDocument.Root].ScrollOffset.Y; got != 1000 {
				t.Fatalf("the frame's view is scrolled by %v, want 1000", got)
			}
			if got := frameChildBox(t, owner, boxes, "sticky").Y; got != 50 {
				t.Errorf("#sticky at y %v, want 50, 20 below the frame's top", got)
			}
			if got := frameChildBox(t, owner, boxes, "fixed").Y; got != 37 {
				t.Errorf("#fixed at y %v, want 37, 7 below the frame's top", got)
			}
		})
	}
}

// Layout asks of every box whether it is the viewport-defining element, so the
// answer must not depend on the size of the page. A <body> with no layout
// object is the case where looking for it visits every other one.
func TestViewportDefiningElementLookupTime(t *testing.T) {
	const children = 5000
	lookup := func(body string) time.Duration {
		page := styledPage("", body, strings.Repeat(`<div style="overflow: hidden"></div>`, children))
		doc, boxes := layoutScrolledPage(t, page, html.ScrollOffset{})
		_, bodyNode := documentElementAndBody(t, doc)
		best := time.Hour
		for range 3 {
			start := time.Now()
			for _, child := range bodyNode.Children {
				if !canHaveOverflowScrollbars(boxes[child].LayoutNode) {
					t.Fatal("a child of the body is the viewport-defining element")
				}
			}
			best = min(best, time.Since(start))
		}
		return best
	}
	// Visiting every object takes over 100 times as long.
	normal, none := lookup(""), lookup("display: contents")
	if none > 25*max(normal, time.Millisecond) {
		t.Errorf("%d lookups take %v with a body without a layout object, %v with one", children, none, normal)
	}
}
