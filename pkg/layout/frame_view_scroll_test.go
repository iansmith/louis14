package layout

import (
	"errors"
	"testing"

	"louis14/pkg/html"
)

// frameViewScrollChild is a frame document 1000px square with a box at
// (300, 300) and a fixed-position box at the view's origin. pkg/js's
// child_frame_test.go has the same page and frame.
const frameViewScrollChild = `<!DOCTYPE html>
<style>html { scrollbar-width: none; } body { margin: 0; }</style>
<div id="target" style="position: absolute; left: 300px; top: 300px; width: 10px; height: 10px"></div>
<div id="fixed" style="position: fixed; left: 0; top: 0; width: 5px; height: 5px"></div>
<div style="width: 1000px; height: 1000px"></div>`

// loadFramePage lays out page, whose #frame iframe embeds child, once, which
// loads the frame's document. pass lays the page out again and returns its
// boxes.
func loadFramePage(t *testing.T, page, child string) (owner *html.Node, pass func() map[*html.Node]*Box) {
	t.Helper()
	doc, err := html.Parse(page)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	pass = func() map[*html.Node]*Box {
		le := NewLayoutEngine(800, 600)
		le.SetDocumentFetcher(func(string) (string, string, error) { return child, "", nil })
		le.Layout(doc)
		return le.NodeBoxes()
	}
	pass()
	if owner = elementByID(doc.Root, "frame"); owner == nil || owner.NestedDocument == nil {
		t.Fatal("the first layout pass did not load the frame's document")
	}
	return owner, pass
}

// layoutFrameViewScrollPage lays out a page whose 50px-square iframe at
// (20, 30) embeds frameViewScrollChild, asking the frame's view for the
// scroll offset requested.
func layoutFrameViewScrollPage(t *testing.T, requested html.ScrollOffset) (owner *html.Node, boxes map[*html.Node]*Box) {
	t.Helper()
	owner, pass := loadFramePage(t, `<!DOCTYPE html><body style="margin: 0">
<iframe id="frame" src="child.html" style="position: absolute; left: 20px; top: 30px; border: 0; width: 50px; height: 50px"></iframe>`, frameViewScrollChild)
	owner.NestedDocument.Root.ScrollOffset = requested
	return owner, pass()
}

// frameChildBox returns the box of #id of the document owner embeds.
func frameChildBox(t *testing.T, owner *html.Node, boxes map[*html.Node]*Box, id string) *Box {
	t.Helper()
	box := boxes[elementByID(owner.NestedDocument.Root, id)]
	if box == nil {
		t.Fatalf("no box for #%s of the frame's document", id)
	}
	return box
}

// A frame's view scrolls its document: the scroll offset on the frame's
// Document node (the LayoutView's node) translates the view's scrolling
// contents, as the top-level view's does (the view's ScrollTranslation,
// FragmentPaintPropertyTreeBuilder::UpdateScrollTranslation,
// core/paint/paint_property_tree_builder.cc:3556 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; every LocalFrameView has its own
// LayoutViewport, core/frame/local_frame_view.cc:4477-4480, same SHA). A
// fixed-position box the view contains is not in its scrolling contents.
func TestLayoutNestedDocument_ViewScrollOffsetTranslatesContents(t *testing.T) {
	owner, boxes := layoutFrameViewScrollPage(t, html.ScrollOffset{X: 300, Y: 300})
	frame := boxes[owner]
	if frame == nil {
		t.Fatal("no box for the iframe")
	}
	if target := frameChildBox(t, owner, boxes, "target"); target.X != frame.X || target.Y != frame.Y {
		t.Errorf("#target at (%v, %v), want the frame's origin (%v, %v): the view is scrolled to it", target.X, target.Y, frame.X, frame.Y)
	}
	if fixed := frameChildBox(t, owner, boxes, "fixed"); fixed.X != frame.X || fixed.Y != frame.Y {
		t.Errorf("#fixed at (%v, %v), want the frame's origin (%v, %v): the view does not scroll it", fixed.X, fixed.Y, frame.X, frame.Y)
	}
	view := boxes[owner.NestedDocument.Root]
	if view == nil {
		t.Fatal("NodeBoxes has no box for the frame's Document node (its LayoutView's)")
	}
	if want := (html.ScrollOffset{X: 300, Y: 300}); view.ScrollOffset != want {
		t.Errorf("the frame view's scroll offset = %+v, want %+v", view.ScrollOffset, want)
	}
}

// The requested offset is clamped to the frame view's scroll range: 1000px
// of document in a 50px view.
func TestLayoutNestedDocument_ViewScrollOffsetClamped(t *testing.T) {
	owner, boxes := layoutFrameViewScrollPage(t, html.ScrollOffset{X: 5000, Y: 5000})
	view := boxes[owner.NestedDocument.Root]
	if view == nil {
		t.Fatal("NodeBoxes has no box for the frame's Document node (its LayoutView's)")
	}
	if want := (html.ScrollOffset{X: 950, Y: 950}); view.ScrollOffset != want {
		t.Errorf("the frame view's scroll offset = %+v, want %+v", view.ScrollOffset, want)
	}
	frame, target := boxes[owner], frameChildBox(t, owner, boxes, "target")
	if target.X != frame.X-650 || target.Y != frame.Y-650 {
		t.Errorf("#target at (%v, %v), want (%v, %v)", target.X, target.Y, frame.X-650, frame.Y-650)
	}
}

// A frame whose document embeds itself stops loading at the second
// self-reference: a frame is not loaded from a URL two of its ancestor
// frames already have, one level of self-reference being allowed
// (NavigationRequest::IsSelfReferentialURL,
// content/browser/renderer_host/navigation_request.cc:9029-9057 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). So it is for a frame with no box.
func TestOpenFrameOwnerURL_SelfReferentialURLIsNotLoaded(t *testing.T) {
	for _, attribute := range []string{"", "hidden"} {
		self := `<!DOCTYPE html><iframe id="frame" src="self.html" ` + attribute + `></iframe>`
		doc, err := html.Parse(self)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		// Past limit the fetch fails, which ends an unguarded recursion: each
		// level is laid out more than once, so the fetches grow exponentially
		// with it.
		const limit = 8
		fetches := 0
		le := NewLayoutEngine(800, 600)
		le.SetDocumentFetcher(func(uri string) (string, string, error) {
			if fetches++; fetches > limit {
				return "", "", errors.New("the frame keeps embedding itself")
			}
			return self, "", nil
		})
		le.Layout(doc)
		// self.html in the page, self.html in itself once, and no further.
		depth := 0
		for d := doc; ; depth++ {
			owner := elementByID(d.Root, "frame")
			if owner == nil || owner.NestedDocument == nil {
				break
			}
			d = owner.NestedDocument
		}
		if depth != 2 {
			t.Errorf("%q: self.html is embedded %d levels deep, want 2", attribute, depth)
		}
	}
}
