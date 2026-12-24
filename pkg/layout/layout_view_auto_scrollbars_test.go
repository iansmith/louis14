package layout

import (
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
)

// TestLayoutViewAutoScrollbars_AnyOverflowingDocument pins the viewport's
// auto scrollbars for documents that set no overflow at all (LOU-1083):
// `visible` on the viewport-defining element propagates to the viewport as
// `auto` (StyleResolver::PropagateStyleToViewport, core/css/resolver/
// style_resolver.cc:3599-3611 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// so the view gets a scrollbar on each axis the document overflows it on
// (PaintLayerScrollableArea::ComputeScrollbarExistence, core/paint/
// paint_layer_scrollable_area.cc:1732-1849, same SHA) and the document is
// laid out inside it.
//
// Every row is Chrome 157's answer (headless, 800px wide, 15px scrollbars):
// `width: 100%` 785 and a `right: 0` fixed box ending at 785 for a vertical
// scrollbar, a `bottom: 0` fixed box lifted by 15 for a horizontal one.
// Overflow above or left of the view's scroll origin, a fixed-position box
// the view contains, and anything clipped by an `overflow: hidden` box
// scroll nothing.
func TestLayoutViewAutoScrollbars_AnyOverflowingDocument(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	const vw, vh = 800.0, 600.0
	tests := []struct {
		name, css, content    string
		wantRight, wantBottom float64 // the viewport's scrollbars
		skipWidth             bool    // #p's width does not show the scrollbar (vertical mode, negative width)
	}{
		{"tall", "", `<div style="height: 3000px"></div>`, sb, 0, false},
		{"wide", "", `<div style="height: 100px; width: 3000px"></div>`, 0, sb, false},
		{"tall and wide", "", `<div style="height: 3000px; width: 3000px"></div>`, sb, sb, false},
		{"tall, and too wide once the vertical scrollbar is there", "", `<div style="height: 100px; width: 790px"></div><div style="height: 3000px"></div>`, sb, sb, false},
		{"nothing overflows", "", `<div style="height: 100px"></div>`, 0, 0, false},
		{"tall and wide under a hidden root", "html { overflow: hidden }", `<div style="height: 3000px; width: 3000px"></div>`, 0, 0, false},
		{"tall under a hidden body", "body { overflow: hidden }", `<div style="height: 3000px"></div>`, 0, 0, false},
		{"tall content clipped by a hidden box", "", `<div style="height: 100px; overflow: hidden"><div style="height: 3000px"></div></div>`, 0, 0, false},
		{"tall float", "", `<div style="float: left; height: 3000px; width: 10px"></div>`, sb, 0, false},

		{"vertical-rl root", "html { writing-mode: vertical-rl }", `<div style="width: 3000px; height: 100px"></div>`, 0, sb, true},
		{"vertical-rl body", "body { writing-mode: vertical-rl }", `<div style="width: 3000px; height: 100px"></div>`, 0, sb, true},
		{"vertical-lr root", "html { writing-mode: vertical-lr }", `<div style="width: 3000px; height: 100px"></div>`, 0, sb, true},

		{"absolute box below the viewport", "", `<div style="height: 100px"></div><div style="position: absolute; top: 580px; height: 100px; width: 10px"></div>`, sb, 0, false},
		{"absolute box above and left of the viewport", "", `<div style="height: 100px"></div><div style="position: absolute; top: -580px; left: -500px; height: 100px; width: 10px"></div>`, 0, 0, false},
		{"negative margin-right", "", `<div style="height: 100px; margin-right: -100px"></div>`, 0, sb, false},
		{"negative margin-left and margin-top", "", `<div style="height: 100px; margin-left: -100px; margin-top: -50px"></div>`, 0, 0, false},
		{"translated below the viewport", "", `<div style="height: 100px; transform: translateY(550px)"></div>`, sb, 0, false},
		{"translated past the right edge", "", `<div style="height: 100px; transform: translateX(100px)"></div>`, 0, sb, false},
		{"translated past the left edge", "", `<div style="height: 100px; transform: translateX(-900px)"></div>`, 0, 0, false},
		{"relatively positioned root, shifted down", "html { position: relative; top: 550px }", `<div style="height: 100px"></div>`, sb, 0, false},
		{"relatively positioned root, shifted right", "html { position: relative; left: 100px }", `<div style="height: 100px"></div>`, 0, sb, false},

		{"root margin-bottom", "html { margin-bottom: 3000px }", `<div style="height: 100px"></div>`, sb, 0, false},
		{"root margin-right", "html { margin-right: 3000px }", `<div style="height: 100px"></div>`, 0, sb, true},
		{"body margin-bottom", "body { margin-bottom: 3000px }", `<div style="height: 100px"></div>`, sb, 0, false},
		{"root padding-bottom", "html { padding-bottom: 3000px }", `<div style="height: 100px"></div>`, sb, 0, false},

		// The fixed-position boxes the view contains are not in its
		// scrollable overflow, wherever they sit in the tree; one a
		// transformed ancestor contains overflows through that ancestor.
		{"fixed box past the viewport", "", `<div style="position: fixed; top: 0; height: 3000px; width: 3000px"></div>`, 0, 0, false},
		{"fixed box nested in a box that does not contain it", "", `<div><div style="position: fixed; top: 0; height: 3000px; width: 10px"></div></div>`, 0, 0, false},
		{"fixed box nested in a relatively positioned hidden box", "", `<div style="position: relative; overflow: hidden; height: 50px"><div style="position: fixed; top: 0; height: 3000px; width: 3000px"></div></div>`, 0, 0, false},
		{"fixed box contained by a transformed box", "", `<div style="transform: translateX(0)"><div style="position: fixed; top: 0; height: 3000px; width: 10px"></div></div>`, sb, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><style>html, body { margin: 0 } `+tt.css+`</style>`+tt.content+
				`<div id="p" style="width: 100%; height: 1px"></div><div id="f" style="position: fixed; right: 0; bottom: 0; width: 10px; height: 10px"></div>`)
			right, bottom := vw-tt.wantRight, vh-tt.wantBottom
			if p := findBoxByID(root, "p"); !tt.skipWidth && p.Width != right {
				t.Errorf("width: 100%% is %v, want %v", p.Width, right)
			}
			if f := findBoxByID(root, "f"); f.X+f.Width != right || f.Y+f.Height != bottom {
				t.Errorf("fixed box ends at (%v, %v), want (%v, %v)", f.X+f.Width, f.Y+f.Height, right, bottom)
			}
		})
	}
}

// TestLayoutViewAutoScrollbars_OverflowIsJudgedAgainstTheScrollbarsNotTheGutters
// pins what the document must exceed to get an auto scrollbar: the view's
// size less the other axis's scrollbar when the view has one — a gutter
// reserved for a scrollbar the view does not have is not taken off
// (PaintLayerScrollableArea::HasHorizontalOverflow / HasVerticalOverflow,
// core/paint/paint_layer_scrollable_area.cc:1368-1390 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b: LayoutContentRect(
// kIncludeScrollbars) less VerticalScrollbarWidth / HorizontalScrollbarHeight).
//
// Chrome 157 (800 wide, 15px): with `scrollbar-gutter: stable` a 795px box
// gets no horizontal scrollbar and an 805px one does; next to a tall box,
// which puts the vertical scrollbar in the gutter, 795px does. With
// `stable both-edges` an absolute box reaching 20px past the content box
// gets none and one reaching 40px past does.
func TestLayoutViewAutoScrollbars_OverflowIsJudgedAgainstTheScrollbarsNotTheGutters(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	tests := []struct {
		name, css, content string
		wantBottom         float64 // the viewport's horizontal scrollbar
	}{
		{"stable, 795px box", "html { scrollbar-gutter: stable }", `<div style="height: 10px; width: 795px"></div>`, 0},
		{"stable, 805px box", "html { scrollbar-gutter: stable }", `<div style="height: 10px; width: 805px"></div>`, sb},
		{"stable, tall 795px box", "html { scrollbar-gutter: stable }", `<div style="height: 3000px; width: 795px"></div>`, sb},
		{"both-edges, absolute box 20px past the content box", "html { scrollbar-gutter: stable both-edges }", `<div style="position: absolute; left: -20px; right: -20px; top: 10px; height: 20px"></div>`, 0},
		{"both-edges, absolute box 40px past the content box", "html { scrollbar-gutter: stable both-edges }", `<div style="position: absolute; left: -20px; right: -40px; top: 10px; height: 20px"></div>`, sb},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><style>html, body { margin: 0 } `+tt.css+`</style>`+tt.content+
				`<div id="f" style="position: fixed; right: 0; bottom: 0; width: 10px; height: 10px"></div>`)
			if f := findBoxByID(root, "f"); f.X+f.Width != 800-sb || f.Y+f.Height != 600-tt.wantBottom {
				t.Errorf("fixed box ends at (%v, %v), want (%v, %v)", f.X+f.Width, f.Y+f.Height, 800-sb, 600-tt.wantBottom)
			}
		})
	}
}

// TestLayoutViewAutoScrollbars_NestedDocument pins the same for a frame's
// document, whose viewport is the frame's content box: a tall document in
// a 300x200 iframe is laid out 300 less the scrollbar wide, a short one
// 300, and `scrolling="no"` on the iframe turns the frame's scrollbars off
// (LayoutView::CalculateScrollbarModes reads FrameOwner::ScrollbarMode,
// core/layout/layout_view.cc:702-707 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 157: 285, 300, 300.
func TestLayoutViewAutoScrollbars_NestedDocument(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	inner := func(height string) string {
		return `<!doctype html><style>html, body { margin: 0 }</style><div style='height: ` + height + `'></div><div id='p' style='width: 100%; height: 1px'></div>`
	}
	tests := []struct {
		name, attrs, height string
		want                float64
	}{
		{"tall", "", "3000px", 300 - sb},
		{"short", "", "50px", 300},
		{"tall, scrolling=no", `scrolling="no"`, "3000px", 300},
		{"tall, scrolling=NO", `scrolling="NO"`, "3000px", 300},
		{"tall, scrolling=yes", `scrolling="yes"`, "3000px", 300 - sb},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := html.Parse(`<!doctype html><style>html, body { margin: 0 } iframe { border: 0; width: 300px; height: 200px; display: block }</style>` +
				`<iframe id="i" ` + tt.attrs + ` srcdoc="` + inner(tt.height) + `"></iframe>`)
			if err != nil {
				t.Fatal(err)
			}
			engine := NewLayoutEngine(800, 600)
			engine.Layout(doc)
			owner := elementByID(doc.Root, "i")
			if owner == nil || owner.NestedDocument == nil {
				t.Fatal("the iframe has no content document")
			}
			p := engine.NodeBoxes()[elementByID(owner.NestedDocument.Root, "p")]
			if p == nil {
				t.Fatal("missing #p in the content document")
			}
			if p.Width != tt.want {
				t.Errorf("width: 100%% in the frame is %v, want %v", p.Width, tt.want)
			}
		})
	}
}

// TestLayoutViewAutoScrollbars_RelayoutDoesNotCountTwice pins that the
// layouts the view's auto scrollbars cause (layoutRootInView lays the root
// out again inside each new scrollbar) leave counters, list ordinals and
// generated content as one layout would: they belong to the layout tree,
// which is built once. No Blink analog for the test itself: Blink's
// counters live on LayoutCounter nodes of the layout tree too.
func TestLayoutViewAutoScrollbars_RelayoutDoesNotCountTwice(t *testing.T) {
	const page = `<!doctype html><style>
		html, body { margin: 0 }
		body { counter-reset: c }
		.i { counter-increment: c }
		.i::before { content: counter(c) "-" counters(c, ".") }
		.tall { height: 3000px; width: 790px }
	</style><body>
		<div class="i"></div><div class="i"></div>
		<ol><li>a</li><li>b</li><li>c</li></ol>
		<div class="i"></div>
		<div class="tall"></div>
		<div id="p" style="width: 100%; height: 1px"></div>
	</body>`
	sb := classicScrollbarWidth(&css.Style{})
	fl := layoutFallbackHTML(t, page, nil)
	// Both scrollbars: the 790px box overflows once the vertical one is
	// there, so the root was laid out three times.
	if p := findBoxByID(fl.root, "p"); p.Width != 800-sb {
		t.Fatalf("width: 100%% is %v, want %v: the view has no vertical scrollbar", p.Width, 800-sb)
	}
	if got, want := strings.Join(pseudoTexts(fl.root, "::before"), " "), "1-1 2-2 3-3"; got != want {
		t.Errorf("::before texts %q, want %q", got, want)
	}
	if got, want := strings.Join(pseudoTexts(fl.root, "::marker"), " "), "1. 2. 3."; got != want {
		t.Errorf("::marker texts %q, want %q", got, want)
	}
}

// TestLayoutViewAutoScrollbars_AutoHeightViewHasNoVerticalOne pins that a
// view whose height is a placeholder (LayoutEngine.SetViewportHeightIsAuto,
// an auto-height render) still judges no vertical auto scrollbar: the
// target is as tall as the document. It does get the horizontal one, which
// reserves nothing at the placeholder's bottom edge.
func TestLayoutViewAutoScrollbars_AutoHeightViewHasNoVerticalOne(t *testing.T) {
	doc, err := html.Parse(`<!doctype html><style>html, body { margin: 0 }</style><div style="height: 12000px; width: 3000px"></div>` +
		`<div id="p" style="width: 100%; height: 1px"></div><div id="f" style="position: fixed; right: 0; bottom: 0; width: 10px; height: 10px"></div>`)
	if err != nil {
		t.Fatal(err)
	}
	engine := NewLayoutEngine(800, 10000)
	engine.SetViewportHeightIsAuto(true)
	root := engine.Layout(doc)[0]
	if p := findBoxByID(root, "p"); p.Width != 800 {
		t.Errorf("width: 100%% is %v, want 800", p.Width)
	}
	if f := findBoxByID(root, "f"); f.X+f.Width != 800 || f.Y+f.Height != 10000 {
		t.Errorf("fixed box ends at (%v, %v), want (800, 10000)", f.X+f.Width, f.Y+f.Height)
	}
}

// With the hide-scrollbars setting no scrollbar exists, whatever the
// overflow, and a stable gutter is still reserved. Chrome 157 with
// --hide-scrollbars (the flag cmd/l14open's Chrome references are captured
// with): a tall document and html { overflow: scroll } keep the 800x600
// viewport; html { scrollbar-gutter: stable } leaves 800 less the gutter.
func TestLayoutViewHideScrollbars(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	tests := []struct {
		name, css, content string
		wantRight          float64
	}{
		{"tall", ``, `<div style="height: 3000px"></div>`, 800},
		{"tall and wide", ``, `<div style="height: 3000px; width: 3000px"></div>`, 800},
		{"overflow: scroll", `html { overflow: scroll }`, ``, 800},
		{"stable gutter", `html { scrollbar-gutter: stable }`, `<div style="height: 3000px"></div>`, 800 - sb},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := html.Parse(`<!doctype html><style>html, body { margin: 0 } ` + tt.css + `</style>` + tt.content +
				`<div id="f" style="position: fixed; right: 0; bottom: 0; width: 1px; height: 1px"></div>`)
			if err != nil {
				t.Fatal(err)
			}
			engine := NewLayoutEngine(800, 600)
			engine.SetHideScrollbars(true)
			root := engine.Layout(doc)[0]
			if f := findBoxByID(root, "f"); f.X+f.Width != tt.wantRight || f.Y+f.Height != 600 {
				t.Errorf("fixed box ends at (%v, %v), want (%v, 600)", f.X+f.Width, f.Y+f.Height, tt.wantRight)
			}
		})
	}
}

// The hide-scrollbars setting is every scrollable area's, not only the
// view's (PaintLayerScrollableArea::ComputeScrollbarExistence). Chrome 157
// with --hide-scrollbars: a 100px overflow: scroll box has a 100px client
// width, and one with a stable gutter 100 less the gutter.
func TestHideScrollbars_ScrollContainers(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	tests := []struct {
		name, style string
		want        float64
	}{
		{"overflow: scroll", `overflow: scroll`, 100},
		{"overflow: auto, overflowing", `overflow: auto`, 100},
		{"stable gutter", `overflow: auto; scrollbar-gutter: stable`, 100 - sb},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := html.Parse(`<!doctype html><div style="width: 100px; height: 100px; ` + tt.style + `">` +
				`<div id="c" style="height: 300px"></div></div>`)
			if err != nil {
				t.Fatal(err)
			}
			engine := NewLayoutEngine(800, 600)
			engine.SetHideScrollbars(true)
			if c := findBoxByID(engine.Layout(doc)[0], "c"); c.Width != tt.want {
				t.Errorf("content is %v wide, want %v", c.Width, tt.want)
			}
		})
	}
}

// TestLayoutViewAutoScrollbars_ScrollOriginIsThePropagatedDirections pins
// which way the view scrolls from: by the direction propagated to the
// viewport, the body's when it propagates and else the document element's
// (StyleResolver::PropagateStyleToViewport, core/css/resolver/
// style_resolver.cc:3437-3445 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
// direction_style = body_style ? body_style : document_element_style).
// Overflow on the far side of that origin scrolls nothing.
//
// Chrome 157 (800x600): under `body { direction: rtl }` a 3000px box (it
// overflows leftward) and an absolute box at left: -900px get a horizontal
// scrollbar and one at left: 900px gets none; `html { direction: rtl }`
// alone does the same; `html { direction: rtl } body { direction: ltr }`
// scrolls rightward again.
func TestLayoutViewAutoScrollbars_ScrollOriginIsThePropagatedDirections(t *testing.T) {
	sb := classicScrollbarWidth(&css.Style{})
	const wide = `<div style="width: 3000px; height: 10px"></div>`
	abs := func(left string) string {
		return `<div style="position: absolute; left: ` + left + `; top: 0; width: 10px; height: 10px"></div>`
	}
	tests := []struct {
		name, css, content string
		wantBottom         float64 // the viewport's horizontal scrollbar
	}{
		{"rtl body, wide box", "body { direction: rtl }", wide, sb},
		{"rtl body, absolute box right of the viewport", "body { direction: rtl }", abs("900px"), 0},
		{"rtl body, absolute box left of the viewport", "body { direction: rtl }", abs("-900px"), sb},
		{"rtl root, wide box", "html { direction: rtl }", wide, sb},
		{"rtl root, absolute box right of the viewport", "html { direction: rtl }", abs("900px"), 0},
		{"rtl root and ltr body, wide box", "html { direction: rtl } body { direction: ltr }", wide, sb},
		{"rtl root and ltr body, absolute box right of the viewport", "html { direction: rtl } body { direction: ltr }", abs("900px"), sb},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><style>html, body { margin: 0 } `+tt.css+`</style>`+tt.content+
				`<div id="f" style="position: fixed; right: 0; bottom: 0; width: 10px; height: 10px"></div>`)
			if f := findBoxByID(root, "f"); f.X+f.Width != 800 || f.Y+f.Height != 600-tt.wantBottom {
				t.Errorf("fixed box ends at (%v, %v), want (800, %v)", f.X+f.Width, f.Y+f.Height, 600-tt.wantBottom)
			}
		})
	}
}

// TestLayoutStyleForElement pins the style the document element is laid
// out with: the body's writing mode and direction, when they propagate to
// the viewport (HTMLHtmlElement::LayoutStyleForElement, core/html/
// html_html_element.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a
// body wider than the viewport overflows the way it runs and the view
// scrolls to it.
//
// Chrome 157 (800x600): `body { direction: rtl; width: 3000px }` and a
// `writing-mode: vertical-rl` body holding a 3000px box both put the body
// at -2200..800 and give the view a horizontal scrollbar; with the
// propagation stopped by `contain: paint` on the body, the rtl body stays
// at 0..3000.
func TestLayoutStyleForElement(t *testing.T) {
	tests := []struct {
		name, css, content string
		wantX              float64 // the body's left edge
	}{
		{"wide rtl body", "body { direction: rtl; width: 3000px; height: 10px }", "", -2200},
		{"vertical-rl body", "body { writing-mode: vertical-rl }", `<div style="width: 3000px; height: 100px"></div>`, -2200},
		{"wide rtl body that does not propagate", "body { direction: rtl; width: 3000px; height: 10px; contain: paint }", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><style>html, body { margin: 0 } `+tt.css+`</style><body id="b">`+tt.content)
			if b := findBoxByID(root, "b"); b.X != tt.wantX || b.Width != 3000 {
				t.Errorf("body spans %v..%v, want %v..%v", b.X, b.X+b.Width, tt.wantX, tt.wantX+3000)
			}
		})
	}
}

// TestHideScrollbars_ContentSizedScrollContainers pins the hide-scrollbars
// setting on boxes sized from their contents, whose sizing reads the box's
// scrollbars before the box is laid out: with the setting on, an
// `overflow: scroll` table cell, grid item or inline-block around a 50x50
// box is 50x50 (PaintLayerScrollableArea::ComputeScrollbarExistence's
// first exit, core/paint/paint_layer_scrollable_area.cc:1738-1747 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, makes the box's scrollbars
// zero wherever they are read). Chrome 157 --hide-scrollbars: 50x50 each
// (65x65 without it).
func TestHideScrollbars_ContentSizedScrollContainers(t *testing.T) {
	const content = `<div style="width: 50px; height: 50px"></div>`
	tests := []struct{ name, html string }{
		{"table cell", `<table cellspacing="0" cellpadding="0"><tr><td id="s" style="overflow: scroll; padding: 0">` + content + `</td></tr></table>`},
		{"grid item", `<div style="display: grid; width: max-content"><div id="s" style="overflow: scroll">` + content + `</div></div>`},
		{"inline-block", `<span id="s" style="display: inline-block; overflow: scroll">` + content + `</span>`},
		{"float", `<div id="s" style="float: left; overflow: scroll">` + content + `</div>`},
		{"flex item", `<div style="display: flex"><div id="s" style="overflow: scroll">` + content + `</div></div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := html.Parse(`<!doctype html>` + tt.html)
			if err != nil {
				t.Fatal(err)
			}
			engine := NewLayoutEngine(800, 600)
			engine.SetHideScrollbars(true)
			if s := findBoxByID(engine.Layout(doc)[0], "s"); s.Width != 50 || s.Height != 50 {
				t.Errorf("box is %vx%v, want 50x50", s.Width, s.Height)
			}
		})
	}
}

// TestLayoutViewAutoScrollbars_NoneAcrossAnEmptyView pins that a view with
// no height gets no horizontal auto scrollbar and one with no width no
// vertical one, whatever overflows: "don't add auto scrollbars if the box
// contents aren't visible" (PaintLayerScrollableArea::
// ComputeScrollbarExistence, core/paint/paint_layer_scrollable_area.cc:
// 1836-1848 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b:
// VisibleContentRect(kIncludeScrollbars).height() / .width()). This is a
// `height: 0` or `width: 0` iframe.
func TestLayoutViewAutoScrollbars_NoneAcrossAnEmptyView(t *testing.T) {
	overflow := geometry.PhysicalRect{Size: geometry.PhysicalSizeFromF64Round(3000, 3000)}
	tests := []struct {
		name                         string
		size                         PhysicalSize
		wantHorizontal, wantVertical bool
	}{
		{"no height", PhysicalSize{Width: 300}, false, true},
		{"no width", PhysicalSize{Height: 200}, true, false},
		{"neither", PhysicalSize{}, false, false},
		{"both", PhysicalSize{Width: 300, Height: 200}, true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := &LayoutView{size: tt.size}
			v.updateAfterLayout(overflow)
			if v.hasHorizontalScrollbar != tt.wantHorizontal || v.hasVerticalScrollbar != tt.wantVertical {
				t.Errorf("scrollbars: horizontal %v, vertical %v; want %v, %v",
					v.hasHorizontalScrollbar, v.hasVerticalScrollbar, tt.wantHorizontal, tt.wantVertical)
			}
		})
	}
}
