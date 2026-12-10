package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// TestScrollbarExistence_FramesetHasNoScrollbars pins that a <frameset>
// never has scrollbars, whatever its overflow: PaintLayerScrollableArea::
// ComputeScrollbarExistence gives a frameset (and a fieldset) none
// (core/paint/paint_layer_scrollable_area.cc:1738-1747 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so none is reserved or
// painted. WPT css-overflow/overflow-no-frameset-propagation expects a
// blank page for `<frameset style="overflow:scroll">`; Chrome 157 reports
// the frameset's client size equal to its box.
func TestScrollbarExistence_FramesetHasNoScrollbars(t *testing.T) {
	for _, overflow := range []string{"scroll", "auto"} {
		t.Run(overflow, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><frameset id="f" style="overflow:`+overflow+`"></frameset>`)
			f := findBoxByID(root, "f")
			if f == nil {
				t.Fatal("missing frameset box")
			}
			if f.HasHorizontalScrollbar || f.HasVerticalScrollbar {
				t.Errorf("frameset scrollbars: horizontal %v, vertical %v; want none", f.HasHorizontalScrollbar, f.HasVerticalScrollbar)
			}
			if f.Scrollbar != (css.BoxEdge{}) {
				t.Errorf("frameset reserves %+v for scrollbars, want nothing", f.Scrollbar)
			}
			if f.Height != 0 {
				t.Errorf("empty frameset is %v tall, want 0 (no horizontal scrollbar)", f.Height)
			}
		})
	}
}

// TestScrollbarExistence_FieldsetContainerHasNoScrollbars pins that a
// fieldset's own box has no scrollbars: its anonymous content box scrolls
// (ComputeScrollbarExistence's IsFieldset(), same Blink lines as above).
// The fieldset's min-content inline size therefore holds one scrollbar,
// the content box's: 300 of content, 2 x 12 of padding, 2 x 2 of border
// and the scrollbar (Chrome 157, 15px scrollbar: 343 for both overflow
// values).
func TestScrollbarExistence_FieldsetContainerHasNoScrollbars(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	for _, overflow := range []string{"scroll", "auto"} {
		t.Run(overflow, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><body style="margin:0">
<fieldset id="f" style="overflow:`+overflow+`; width:200px; height:100px; margin:0"><legend>L</legend><div style="height:300px;width:300px"></div></fieldset>`)
			f := findBoxByID(root, "f")
			if f == nil {
				t.Fatal("missing fieldset box")
			}
			if f.HasHorizontalScrollbar || f.HasVerticalScrollbar || f.Scrollbar != (css.BoxEdge{}) {
				t.Errorf("fieldset scrollbars: horizontal %v, vertical %v, reserved %+v; want none",
					f.HasHorizontalScrollbar, f.HasVerticalScrollbar, f.Scrollbar)
			}
			if want := 300 + 2*12 + 2*2 + sb; f.Width != want {
				t.Errorf("fieldset is %v wide, want %v", f.Width, want)
			}
			content := f.Children[len(f.Children)-1]
			if !content.HasVerticalScrollbar || content.Scrollbar.Right != sb {
				t.Errorf("fieldset content box: vertical scrollbar %v, reserved %+v; want a %vpx scrollbar",
					content.HasVerticalScrollbar, content.Scrollbar, sb)
			}
		})
	}
}

// TestUpdateScrollbarsAfterLayout_FramesetRecordsNoAutoScrollbar pins that
// an overflowing `overflow: auto` frameset records no scrollbar on its
// node: PaintLayerScrollableArea::UpdateAfterLayout takes both answers
// from ComputeScrollbarExistence, which gives a frameset none before it
// looks at the overflow (core/paint/paint_layer_scrollable_area.cc:
// 1021-1075, :1738-1747 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A
// recorded scrollbar would mark the ancestors' intrinsic inline sizes
// dirty for nothing.
func TestUpdateScrollbarsAfterLayout_FramesetRecordsNoAutoScrollbar(t *testing.T) {
	root := layoutRootTestHTML(t, `<!doctype html><frameset id="f" style="overflow:auto; height:50px"><frameset style="height:200px"></frameset></frameset>`)
	f := findBoxByID(root, "f")
	if f == nil {
		t.Fatal("missing frameset box")
	}
	if n := f.LayoutNode; n.hasHorizontalScrollbar || n.hasVerticalScrollbar {
		t.Errorf("frameset node records scrollbars: horizontal %v, vertical %v; want none", n.hasHorizontalScrollbar, n.hasVerticalScrollbar)
	}
}

// TestIsFrameSet_HTMLElementOnly pins that only an HTML <frameset> is a
// frameset box: Blink's LayoutFrameSet is created by HTMLFrameSetElement,
// so an element named frameset in another namespace is an ordinary box
// that keeps its scrollbars.
func TestIsFrameSet_HTMLElementOnly(t *testing.T) {
	htmlFrameset := &html.Node{Type: html.ElementNode, TagName: "frameset"}
	svgFrameset := &html.Node{Type: html.ElementNode, TagName: "frameset"}
	svgFrameset.SetNamespaceURI(html.SVGNamespaceURI)
	if !(&LayoutInputNode{DOMNode: htmlFrameset}).IsFrameSet() {
		t.Error("an HTML <frameset> is not a frameset box")
	}
	if (&LayoutInputNode{DOMNode: svgFrameset}).IsFrameSet() {
		t.Error("an SVG-namespace <frameset> is a frameset box, want an ordinary box")
	}
}

// TestScrollbarExistence_ViewportDefiningElementHasNoScrollbars pins that
// the element whose overflow propagates to the viewport has no scrollbars
// of its own: CanHaveOverflowScrollbars (core/paint/
// paint_layer_scrollable_area.cc:1409-1411, tested first in
// ComputeScrollbarExistence, :1738-1747 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The viewport-defining element
// is the root when its overflow is not visible, else the body
// (Document::ViewportDefiningElement); a body under a root with
// non-visible overflow is an ordinary scroll container.
func TestScrollbarExistence_ViewportDefiningElementHasNoScrollbars(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	tests := []struct {
		name, rootStyle, bodyStyle string
		wantBody                   css.BoxEdge
	}{
		{"root scroll", "overflow: scroll", "", css.BoxEdge{}},
		{"root auto, overflowing", "overflow: auto", "", css.BoxEdge{}},
		{"body scroll under a visible root", "", "overflow: scroll", css.BoxEdge{}},
		{"body auto under a visible root, overflowing", "", "overflow: auto; height: 50px", css.BoxEdge{}},
		{"body scroll under a hidden root", "overflow: hidden", "overflow: scroll", css.BoxEdge{Right: sb, Bottom: sb}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><html style="`+tt.rootStyle+`"><body id="b" style="margin: 0; `+tt.bodyStyle+`">
<div style="width: 2000px; height: 2000px"></div>`)
			body := findBoxByID(root, "b")
			if body == nil {
				t.Fatal("missing body box")
			}
			if root.Scrollbar != (css.BoxEdge{}) || root.HasHorizontalScrollbar || root.HasVerticalScrollbar {
				t.Errorf("root element scrollbars: horizontal %v, vertical %v, reserved %+v; want none",
					root.HasHorizontalScrollbar, root.HasVerticalScrollbar, root.Scrollbar)
			}
			if body.Scrollbar != tt.wantBody {
				t.Errorf("body reserves %+v for scrollbars, want %+v", body.Scrollbar, tt.wantBody)
			}
		})
	}
}
