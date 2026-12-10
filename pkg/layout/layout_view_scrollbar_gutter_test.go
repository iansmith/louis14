package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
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

// TestLayoutViewScrollbars_PropagatedOverflowScroll pins the scrollbars the
// viewport reserves for a propagated `overflow: scroll`: the viewport takes
// the overflow of the viewport-defining element (StyleResolver::
// PropagateStyleToViewport, core/css/resolver/style_resolver.cc:3521-3611 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), an always-on scrollbar per
// `scroll` axis, and reserves it like any box (LayoutBox::
// ComputeScrollbarsInternal, core/layout/layout_box.cc:1577-1630, same
// SHA). The root element and the boxes the view contains live inside.
//
// Chrome 157 (15px scrollbar, 800px wide): `html { overflow: scroll }`
// puts the root at 0..785 and a `right: 0; bottom: 0` fixed or absolute
// box 15px above the viewport's bottom; `overflow-y: scroll` reserves only
// the right; a body's `overflow: scroll` under a visible root does the
// same as the root's, and nothing under a hidden root; `scrollbar-width:
// thin` on the root thins the viewport's scrollbars; an rtl root keeps the
// vertical scrollbar on the right.
func TestLayoutViewScrollbars_PropagatedOverflowScroll(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	const vw, vh = 800.0, 600.0
	tests := []struct {
		name, rootStyle, bodyStyle string
		wantRight, wantBottom      float64 // the viewport's scrollbars
	}{
		{"root scroll", "overflow: scroll", "", sb, sb},
		{"root overflow-y scroll", "overflow-y: scroll", "", sb, 0},
		{"root overflow-x scroll", "overflow-x: scroll", "", 0, sb},
		{"body scroll under a visible root", "", "overflow: scroll", sb, sb},
		{"body scroll under a hidden root", "overflow: hidden", "overflow: scroll", 0, 0},
		{"root scroll, thin", "overflow: scroll; scrollbar-width: thin", "", 10, 10},
		{"root scroll, rtl", "overflow: scroll; direction: rtl", "", sb, sb},
		{"root auto", "overflow: auto", "", 0, 0},
		{"root hidden", "overflow: hidden", "", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><html style="margin: 0; `+tt.rootStyle+`"><body style="margin: 0; `+tt.bodyStyle+`">
<div id="f" style="position: fixed; right: 0; bottom: 0; width: 10px; height: 10px"></div>
<div id="a" style="position: absolute; right: 0; bottom: 0; width: 10px; height: 10px"></div>`)
			right, bottom := vw-tt.wantRight, vh-tt.wantBottom
			if root.X != 0 || root.Width != right {
				t.Errorf("root element spans %v..%v, want 0..%v", root.X, root.X+root.Width, right)
			}
			for _, id := range []string{"f", "a"} {
				b := findBoxByID(root, id)
				if b == nil {
					t.Fatalf("missing #%s", id)
				}
				if b.X+b.Width != right || b.Y+b.Height != bottom {
					t.Errorf("#%s ends at (%v, %v), want (%v, %v)", id, b.X+b.Width, b.Y+b.Height, right, bottom)
				}
			}
		})
	}
}

// TestLayoutViewScrollbars_AutoOverflow pins the viewport's `overflow:
// auto` scrollbars (PR #602 review, finding 1): when the viewport-defining
// element's overflow is auto and the document overflows the view, the view
// gets the scrollbar and the document is laid out again inside it
// (PaintLayerScrollableArea::ComputeScrollbarExistence with
// HasHorizontalOverflow / HasVerticalOverflow for a kAuto mode,
// core/paint/paint_layer_scrollable_area.cc:1732-1849, :1368-1390 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, on the LayoutView). The
// element itself has no scrollbar.
//
// Chrome 157 (15px scrollbar, 800px wide): each vertical row below lays
// the content out 785 wide; the wide-child row keeps 800 and lifts a
// `bottom: 0` fixed box by 15; a vertical scrollbar that makes a 790px
// child overflow brings the horizontal one too; `overflow-x: clip` on the
// body or the root with a tall and wide child gives the vertical scrollbar
// only, `overflow-y: clip` on the body the horizontal one only.
func TestLayoutViewScrollbars_AutoOverflow(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	const vw, vh = 800.0, 600.0
	tests := []struct {
		name, css, content    string
		wantRight, wantBottom float64 // the viewport's scrollbars
	}{
		{"body auto, html and body 100% tall", "html, body { height: 100% } body { overflow: auto }", `<div id="c" style="height: 3000px"></div>`, sb, 0},
		{"root auto, 100% tall", "html { height: 100%; overflow: auto }", `<div id="c" style="height: 3000px"></div>`, sb, 0},
		{"body auto, auto height", "body { overflow: auto }", `<div id="c" style="height: 3000px"></div>`, sb, 0},
		{"root auto, wide child", "html { overflow: auto }", `<div id="c" style="height: 100px; width: 3000px"></div>`, 0, sb},
		{"root auto, absolute box below the viewport", "html { overflow: auto }", `<div id="c" style="height: 100px"></div><div style="position: absolute; top: 580px; height: 100px; width: 10px"></div>`, sb, 0},
		{"root auto, tall and wide", "html { overflow: auto }", `<div id="c" style="height: 3000px; width: 3000px"></div>`, sb, sb},
		{"root auto, the vertical scrollbar makes the content too wide", "html { overflow: auto }", `<div id="c" style="height: 3000px; width: 790px"></div>`, sb, sb},
		{"root auto, nothing overflows", "html { overflow: auto }", `<div id="c" style="height: 100px"></div>`, 0, 0},
		{"root overflow-y auto with overflow-x hidden, tall and wide", "html { overflow-x: hidden; overflow-y: auto }", `<div id="c" style="height: 3000px; width: 3000px"></div>`, sb, 0},
		// `clip` on one axis leaves the other visible, which the viewport
		// takes as auto (style_resolver.cc:3599-3611): css-overflow/
		// overflow-body-propagation-007 and -008 against their `overflow:
		// hidden auto` / `auto hidden` references.
		{"body overflow-x clip, tall and wide", "body { overflow-x: clip }", `<div id="c" style="height: 3000px; width: 3000px"></div>`, sb, 0},
		{"body overflow-y clip, tall and wide", "body { overflow-y: clip }", `<div id="c" style="height: 3000px; width: 3000px"></div>`, 0, sb},
		{"root overflow-x clip, tall and wide", "html { overflow-x: clip }", `<div id="c" style="height: 3000px; width: 3000px"></div>`, sb, 0},
		// PR #602 review round 2, finding 2: a fixed-position box the view
		// contains is not in the view's scrollable overflow; one contained
		// by a transformed ancestor overflows through that ancestor.
		// Chrome 157: 800 and 785.
		{"root auto, fixed box past the viewport", "html { overflow: auto }", `<div style="position: fixed; top: 0; height: 3000px; width: 3000px"></div>`, 0, 0},
		{"root auto, fixed box past the viewport in a transformed box", "html { overflow: auto }", `<div style="transform: translateX(0)"><div style="position: fixed; top: 0; height: 3000px; width: 10px"></div></div>`, sb, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><style>html, body { margin: 0 } `+tt.css+`</style>`+tt.content+
				`<div id="p" style="width: 100%; height: 1px"></div><div id="f" style="position: fixed; right: 0; bottom: 0; width: 10px; height: 10px"></div>`)
			right, bottom := vw-tt.wantRight, vh-tt.wantBottom
			if root.Scrollbar != (css.BoxEdge{}) {
				t.Errorf("root element reserves %+v itself, want nothing", root.Scrollbar)
			}
			if body := root.Children[0]; body.Scrollbar != (css.BoxEdge{}) {
				t.Errorf("body reserves %+v itself, want nothing", body.Scrollbar)
			}
			if p := findBoxByID(root, "p"); p.Width != right {
				t.Errorf("width: 100%% is %v, want %v", p.Width, right)
			}
			if f := findBoxByID(root, "f"); f.X+f.Width != right || f.Y+f.Height != bottom {
				t.Errorf("fixed box ends at (%v, %v), want (%v, %v)", f.X+f.Width, f.Y+f.Height, right, bottom)
			}
		})
	}
}

// TestLayoutViewScrollbarGutter_WritingModeFromBody pins which scrollbar
// the viewport's gutter is for when the body's writing mode differs from
// the root's (PR #602 review, finding 5): the viewport takes writing mode
// and direction from the body when it propagates, else from the root
// (StyleResolver::PropagateStyleToViewport, core/css/resolver/
// style_resolver.cc:3437-3445 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// and the gutter is for the block-direction scrollbar of that mode.
//
// Chrome 157: `html { scrollbar-gutter: stable }` with a vertical-rl body
// reserves the bottom, also under `html { overflow: hidden }`; a
// vertical-rl root with a horizontal-tb body reserves the right.
func TestLayoutViewScrollbarGutter_WritingModeFromBody(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	tests := []struct {
		name, rootStyle, bodyStyle string
		wantRight, wantBottom      float64
	}{
		{"vertical-rl body", "", "writing-mode: vertical-rl", 0, sb},
		{"vertical-rl body under a hidden root", "overflow: hidden", "writing-mode: vertical-rl", 0, sb},
		{"vertical-rl root, horizontal-tb body", "writing-mode: vertical-rl", "writing-mode: horizontal-tb", sb, 0},
		{"vertical-rl root, body without a writing mode of its own", "writing-mode: vertical-rl", "", 0, sb},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><html style="margin: 0; scrollbar-gutter: stable; `+tt.rootStyle+`"><body style="margin: 0; `+tt.bodyStyle+`">
<div id="f" style="position: fixed; right: 0; bottom: 0; width: 10px; height: 10px"></div>`)
			f := findBoxByID(root, "f")
			if f == nil {
				t.Fatal("missing #f")
			}
			if right, bottom := 800-tt.wantRight, 600-tt.wantBottom; f.X+f.Width != right || f.Y+f.Height != bottom {
				t.Errorf("fixed box ends at (%v, %v), want (%v, %v)", f.X+f.Width, f.Y+f.Height, right, bottom)
			}
		})
	}
}

// TestLayoutViewUpdateAfterLayout_ReportsOnlyAChangedContentRect pins when
// the view asks for another layout (PR #602 review round 2, nit 4): only
// when a new auto scrollbar changes the rect the document is laid out in.
// A scrollbar that fills a gutter already reserved (`scrollbar-gutter:
// stable`) or takes no space (`scrollbar-width: none`) leaves it as it is.
// No Blink analog: Blink's relayout is driven by the box's own
// scrollbar-change invalidation.
func TestLayoutViewUpdateAfterLayout_ReportsOnlyAChangedContentRect(t *testing.T) {
	tall := geometry.PhysicalRect{Size: geometry.PhysicalSizeFromF64Round(700, 3000)}
	tests := []struct {
		name                            string
		scrollbarGutter, scrollbarWidth string
		want                            bool
	}{
		{"no gutter", "", "", true},
		{"stable gutter", "stable", "", false},
		{"scrollbar-width none", "", "none", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := &LayoutView{size: PhysicalSize{Width: 800, Height: 600}, hasPropagatedOverflow: true}
			v.style.ScrollbarGutter, v.style.ScrollbarWidth = tt.scrollbarGutter, tt.scrollbarWidth
			if got := v.updateAfterLayout(tall); got != tt.want {
				t.Errorf("updateAfterLayout = %v, want %v", got, tt.want)
			}
			if !v.hasVerticalScrollbar {
				t.Error("the view has no vertical scrollbar for a 3000px tall document")
			}
		})
	}
}
