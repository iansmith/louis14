package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// TestViewBackgroundPaintsUnderInlineBodyContent pins the paint order of
// ViewPainter::PaintRootElementGroup (view_painter.cc:264 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the body background
// propagated to the view paints first, under everything, and the body
// itself skips it (LayoutBoxModelObject::BackgroundTransfersToView,
// layout_box_model_object.cc:1095-1125; BoxFragmentPainter::PaintBackground,
// box_fragment_painter.cc:1923). A display:inline body painted its
// canvas-filling background from its own (foreground) paint slot, over its
// block-in-inline child (css-backgrounds/background-color-body-propagation-003).
func TestViewBackgroundPaintsUnderInlineBodyContent(t *testing.T) {
	const src = `<!DOCTYPE html><html><body style="margin:0;display:inline;background:green">` +
		`<div style="width:50px;height:50px;background:blue"></div></body></html>`
	img := render.RenderPage(t, src, 200, 200)
	if got, want := rgbAt(img, 25, 25), (color.RGBA{0, 0, 255, 255}); got != want {
		t.Errorf("block child at (25,25) = %v, want %v (view background painted over it)", got, want)
	}
	if got, want := rgbAt(img, 150, 150), (color.RGBA{0, 128, 0, 255}); got != want {
		t.Errorf("canvas at (150,150) = %v, want %v", got, want)
	}
}

// TestViewBackgroundTranslucentRootPaintsOnce: the view paints the root
// background once, blended over the base white (PaintRootElementGroup's
// combined_background_color, view_painter.cc:416-431 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the root box paints none of
// its own (BackgroundTransfersToView).
func TestViewBackgroundTranslucentRootPaintsOnce(t *testing.T) {
	const src = `<!DOCTYPE html><html style="background:rgba(0,0,255,0.5)"><body style="margin:0"></body></html>`
	img := render.RenderPage(t, src, 200, 200)
	got := img.RGBAAt(100, 100)
	// White blended with 50% blue: (127|128, 127|128, 255).
	if got.B != 255 || got.R < 126 || got.R > 129 || got.G < 126 || got.G > 129 || got.A != 255 {
		t.Errorf("canvas at (100,100) = %v, want ~rgb(128,128,255) opaque", got)
	}
}

// TestViewBackgroundPaintsUnderNegativeZChildren: the view background
// paints before the root's stacking context, so a z-index:-1 child of a
// body with a perspective (the body's background propagates) paints over
// it (ViewPainter::PaintBoxDecorationBackground runs in the view's
// background phase, view_painter.cc:76 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The negative-z patch of
// css-transforms/perspective-split-by-zero-w-ref.html relies on this.
func TestViewBackgroundPaintsUnderNegativeZChildren(t *testing.T) {
	const src = `<!DOCTYPE html><html><body style="margin:0;perspective:500px;background:green">` +
		`<p style="margin:0;position:absolute;z-index:-1;left:0;top:0;width:50px;height:50px;background:blue"></p></body></html>`
	img := render.RenderPage(t, src, 200, 200)
	if got, want := rgbAt(img, 25, 25), (color.RGBA{0, 0, 255, 255}); got != want {
		t.Errorf("negative-z child at (25,25) = %v, want %v", got, want)
	}
}

// TestRootOverflowDoesNotClipRootBox: the document element is the viewport
// defining element when its overflow is not visible, and such a box does not
// respect CSS overflow — the viewport clips instead (LayoutBlock::
// RespectsCSSOverflow, layout_block.cc:166-170; Document::
// ViewportDefiningElement, document.cc:4147-4180 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Content past a short root's
// border box stays visible (css-transforms/transform-fixed-bg-007,
// css-overflow/overflow-body-propagation-007-ref).
func TestRootOverflowDoesNotClipRootBox(t *testing.T) {
	const src = `<!DOCTYPE html><html style="overflow:hidden"><body style="margin:0">` +
		`<div style="height:20px"></div>` +
		`<div style="position:relative;top:30px;width:50px;height:50px;background:blue"></div></body></html>`
	img := render.RenderPage(t, src, 200, 200)
	if got, want := rgbAt(img, 25, 90), (color.RGBA{0, 0, 255, 255}); got != want {
		t.Errorf("content below the root box at (25,90) = %v, want %v", got, want)
	}
}

// TestViewBackgroundNestedDocument: an iframe's document has a view of its
// own, which paints the root's background over the whole frame viewport
// (the iframe's content box) even where the root's margin leaves it
// uncovered — FramePainter::Paint paints the child frame's LayoutView
// (paint/frame_painter.cc:24-82 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose ViewPainter background
// rect is the view's overflow clip rect (LayoutView::BackgroundRect,
// layout/layout_view.h:296-299). A child frame paints no base background
// color (LocalFrameView::ShouldPaintBaseBackgroundColor,
// frame/local_frame_view.cc:1755-1758), so outside the frame the embedder
// shows through.
func TestViewBackgroundNestedDocument(t *testing.T) {
	const src = `<!DOCTYPE html><html><body style="margin:0">` +
		`<iframe style="border:0;width:100px;height:80px;margin:10px" srcdoc="` +
		`<html style='background:green;margin:30px;height:10px'><body style='margin:0'></body></html>` +
		`"></iframe></body></html>`
	img := render.RenderPage(t, src, 200, 200)
	if got, want := rgbAt(img, 15, 15), (color.RGBA{0, 128, 0, 255}); got != want {
		t.Errorf("frame viewport at (15,15), outside the nested root's border box = %v, want %v", got, want)
	}
	if got, want := rgbAt(img, 105, 85), (color.RGBA{0, 128, 0, 255}); got != want {
		t.Errorf("frame viewport bottom-right corner (105,85) = %v, want %v", got, want)
	}
	if got, want := rgbAt(img, 5, 5), (color.RGBA{255, 255, 255, 255}); got != want {
		t.Errorf("embedder at (5,5) = %v, want %v (white)", got, want)
	}
	if got, want := rgbAt(img, 115, 50), (color.RGBA{255, 255, 255, 255}); got != want {
		t.Errorf("embedder right of the frame (115,50) = %v, want %v", got, want)
	}
}

// TestViewBackgroundInsideRootOpacity: the view paints the root element's
// background in the root's effect, so the root's opacity applies to it, and
// before the root's transform (root_element_background_painting_state is the
// root's LocalBorderBoxProperties with its PreTransform,
// ViewPainter::PaintBoxDecorationBackground, view_painter.cc:183-188 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). WPT
// compositing/root-element-opacity and
// compositing/root-element-background-margin-opacity.
func TestViewBackgroundInsideRootOpacity(t *testing.T) {
	near := func(got, want color.RGBA) bool {
		d := func(a, b uint8) bool { x := int(a) - int(b); return x >= -1 && x <= 1 }
		return d(got.R, want.R) && d(got.G, want.G) && d(got.B, want.B) && got.A == 255
	}
	const colorSrc = `<!DOCTYPE html><html style="background:#BBB;opacity:0.5"><body style="margin:0"></body></html>`
	img := render.RenderPage(t, colorSrc, 200, 200)
	if got, want := img.RGBAAt(100, 100), (color.RGBA{0xDD, 0xDD, 0xDD, 255}); !near(got, want) {
		t.Errorf("root background color at (100,100) = %v, want ~%v (opacity 0.5 over the base white)", got, want)
	}
	// A background image of a root with a margin and a transform: in the
	// opacity, at the untransformed root's border box.
	const imageSrc = `<!DOCTYPE html><html style="margin:50px;width:50px;height:50px;opacity:0.5;` +
		`transform:translateX(20px);background:linear-gradient(blue,blue) top left no-repeat">` +
		`<body style="margin:0"></body></html>`
	img = render.RenderPage(t, imageSrc, 200, 200)
	if got, want := img.RGBAAt(55, 75), (color.RGBA{128, 128, 255, 255}); !near(got, want) {
		t.Errorf("root background image at (55,75) = %v, want ~%v (opacity 0.5, not transformed)", got, want)
	}
	if got, want := img.RGBAAt(110, 75), (color.RGBA{255, 255, 255, 255}); got != want {
		t.Errorf("past the root's border box at (110,75) = %v, want %v", got, want)
	}
}
