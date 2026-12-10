package layout

import (
	"testing"

	"louis14/pkg/css"
)

// TestLayoutViewScrollbarGutter pins the scrollbar-gutter the viewport
// reserves for the root element's `scrollbar-gutter`: the value propagates
// to the viewport (StyleResolver::PropagateStyleToViewport, core/css/
// resolver/style_resolver.cc:3648-3649 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and the LayoutView reserves
// the gutter (LayoutBox::HasScrollbarGutters / ComputeScrollbarsInternal,
// core/layout/layout_box.cc:1551-1630, same SHA), so the root element, a
// percentage width, and absolutely and fixed positioned boxes the view
// contains all live in the viewport less the gutter.
//
// Chrome 157 (15px scrollbar, 800px viewport): `stable` puts the root at
// 0..785 and `right: 0` boxes end at 785; `stable both-edges` puts the
// root at 15..785 and `left: 0` boxes start at 15; an rtl root keeps the
// gutter on the right; a body's scrollbar-gutter reserves nothing.
func TestLayoutViewScrollbarGutter(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	const vw = 800.0
	tests := []struct {
		name, rootStyle, bodyStyle string
		wantLeft, wantRight        float64 // the gutters
	}{
		{"stable", "scrollbar-gutter: stable", "", 0, sb},
		{"stable both-edges", "scrollbar-gutter: stable both-edges", "", sb, sb},
		{"stable with overflow-y: auto on the root", "scrollbar-gutter: stable; overflow-y: auto", "", 0, sb},
		{"stable on an rtl root stays on the right", "scrollbar-gutter: stable; direction: rtl", "", 0, sb},
		{"auto", "scrollbar-gutter: auto", "", 0, 0},
		{"the body's gutter does not propagate", "", "scrollbar-gutter: stable; overflow: auto", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><html style="margin: 0; `+tt.rootStyle+`"><body style="margin: 0; `+tt.bodyStyle+`">
<div id="pc" style="width: 100%; height: 10px"></div>
<div id="al" style="position: absolute; left: 0; top: 20px; width: 10px; height: 10px"></div>
<div id="ar" style="position: absolute; right: 0; top: 40px; width: 10px; height: 10px"></div>
<div id="aw" style="position: absolute; left: 0; top: 60px; width: 100%; height: 10px"></div>
<div id="fl" style="position: fixed; left: 0; top: 80px; width: 10px; height: 10px"></div>
<div id="fr" style="position: fixed; right: 0; top: 100px; width: 10px; height: 10px"></div>`)
			left, right := tt.wantLeft, vw-tt.wantRight
			if root.X != left || root.Width != right-left {
				t.Errorf("root element spans %v..%v, want %v..%v", root.X, root.X+root.Width, left, right)
			}
			if root.Scrollbar != (css.BoxEdge{}) {
				t.Errorf("root element reserves %+v itself, want nothing (the gutter is the viewport's)", root.Scrollbar)
			}
			for _, want := range []struct {
				id       string
				x, width float64
			}{
				{"pc", left, right - left},
				{"al", left, 10},
				{"ar", right - 10, 10},
				{"aw", left, right - left},
				{"fl", left, 10},
				{"fr", right - 10, 10},
			} {
				b := findBoxByID(root, want.id)
				if b == nil {
					t.Fatalf("missing #%s", want.id)
				}
				if b.X != want.x || b.Width != want.width {
					t.Errorf("#%s spans %v..%v, want %v..%v", want.id, b.X, b.X+b.Width, want.x, want.x+want.width)
				}
			}
		})
	}
}

// TestLayoutViewScrollbarGutter_VerticalRoot pins the gutter of a vertical
// root: the horizontal scrollbar is its block-direction scrollbar, so the
// gutter is at the bottom and none is on the right (HasScrollbarGutters'
// IsHorizontalWritingMode() test per orientation, layout_box.cc:1560-1574
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The root's inline size is
// the viewport height less the gutter.
func TestLayoutViewScrollbarGutter_VerticalRoot(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	root := layoutRootTestHTML(t, `<!doctype html><html style="margin: 0; writing-mode: vertical-rl; scrollbar-gutter: stable both-edges"><body style="margin: 0">
<div id="ab" style="position: absolute; bottom: 0; right: 0; width: 10px; height: 10px"></div>`)
	if root.Y != sb || root.Height != 600-2*sb {
		t.Errorf("root element spans y %v..%v, want %v..%v", root.Y, root.Y+root.Height, sb, 600-sb)
	}
	if got := root.X + root.Width; got != 800 {
		t.Errorf("root element ends at x %v, want 800 (no gutter on the right)", got)
	}
	ab := findBoxByID(root, "ab")
	if ab == nil {
		t.Fatal("missing #ab")
	}
	if got := ab.Y + ab.Height; got != 600-sb {
		t.Errorf("#ab (bottom: 0) ends at y %v, want %v", got, 600-sb)
	}
	if got := ab.X + ab.Width; got != 800 {
		t.Errorf("#ab (right: 0) ends at x %v, want 800", got)
	}
}
