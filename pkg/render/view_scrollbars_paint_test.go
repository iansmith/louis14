package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// The classic scrollbar widget louis14 paints (Renderer.paintScrollbars):
// a track with a thumb half its length.
var (
	scrollbarTrack = color.RGBA{200, 200, 200, 255}
	scrollbarThumb = color.RGBA{160, 160, 160, 255}
)

// TestViewportScrollbars_Painted pins that the LayoutView paints the
// scrollbars it has, in the strips layout reserves for them (LOU-867): the
// view is a scroll container like any other, and its scrollable area paints
// its overflow controls (ScrollableAreaPainter::PaintOverflowControls for
// the LayoutView's PaintLayerScrollableArea). Chrome 157, `html { overflow:
// scroll; background: red }` at 800x600: the 15px strips at the right and
// bottom are the scrollbar's track (250,250,250), not the canvas's red; a
// tall document with no overflow property shows a track and a thumb
// (193,193,193) at the right.
//
// The widget is louis14's own (track 200, thumb 160, half the track long),
// the one a box's scrollbars use; the page is 200x100 with 15px scrollbars
// (NativeThemeBase::GetVerticalScrollbarButtonSize,
// ui/native_theme/native_theme_base.cc:269-271 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
// The vertical bar spans the view's height and owns the corner.
func TestViewportScrollbars_Painted(t *testing.T) {
	red, lime := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}
	t.Run("overflow scroll", func(t *testing.T) {
		img := render.RenderPage(t, `<!doctype html><html style="margin:0;overflow:scroll;background:red"><body style="margin:0">`+
			`<div style="height:40px;background:lime"></div></body></html>`, 200, 100)
		assertPixel(t, img, 100, 20, lime, "the content")
		assertPixel(t, img, 100, 60, red, "the canvas")
		assertPixel(t, img, 184, 60, red, "the canvas ends at the vertical scrollbar")
		assertPixel(t, img, 185, 20, scrollbarThumb, "the vertical scrollbar's thumb, at the top")
		assertPixel(t, img, 199, 20, scrollbarThumb, "the vertical scrollbar is 15px wide")
		assertPixel(t, img, 190, 70, scrollbarTrack, "the vertical scrollbar's track")
		assertPixel(t, img, 190, 95, scrollbarTrack, "the vertical scrollbar owns the corner")
		assertPixel(t, img, 100, 84, red, "the canvas ends at the horizontal scrollbar")
		assertPixel(t, img, 40, 85, scrollbarThumb, "the horizontal scrollbar's thumb, at the left")
		assertPixel(t, img, 40, 99, scrollbarThumb, "the horizontal scrollbar is 15px tall")
		assertPixel(t, img, 150, 90, scrollbarTrack, "the horizontal scrollbar's track")
	})
	t.Run("overflow-y scroll", func(t *testing.T) {
		img := render.RenderPage(t, `<!doctype html><html style="margin:0;overflow-y:scroll;background:red"><body style="margin:0"></body></html>`, 200, 100)
		assertPixel(t, img, 190, 20, scrollbarThumb, "the vertical scrollbar's thumb")
		assertPixel(t, img, 190, 95, scrollbarTrack, "the vertical scrollbar's track reaches the bottom")
		assertPixel(t, img, 100, 95, red, "no horizontal scrollbar")
	})
	t.Run("auto scrollbar of an overflowing root", func(t *testing.T) {
		img := render.RenderPage(t, `<!doctype html><html style="margin:0;overflow:auto;background:red"><body style="margin:0">`+
			`<div style="height:500px"></div></body></html>`, 200, 100)
		assertPixel(t, img, 190, 20, scrollbarThumb, "the vertical scrollbar's thumb")
		assertPixel(t, img, 190, 70, scrollbarTrack, "the vertical scrollbar's track")
		assertPixel(t, img, 100, 95, red, "no horizontal scrollbar")
	})
	t.Run("body scroll under a visible root", func(t *testing.T) {
		img := render.RenderPage(t, `<!doctype html><html style="margin:0;background:red"><body style="margin:0;overflow:scroll"></body></html>`, 200, 100)
		assertPixel(t, img, 190, 20, scrollbarThumb, "the vertical scrollbar's thumb")
		assertPixel(t, img, 150, 90, scrollbarTrack, "the horizontal scrollbar's track")
	})
}

// TestViewportScrollbars_GutterIsNotAScrollbar pins that a gutter reserved
// for a scrollbar the view does not have stays the canvas: only the
// scrollbars that exist are painted (PaintLayerScrollableArea::
// RectForVerticalScrollbar / RectForHorizontalScrollbar, core/paint/
// paint_layer_scrollable_area.cc:1488-1527 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 157: `scrollbar-gutter:
// stable` on a root that does not overflow leaves the strip the canvas's
// colour.
func TestViewportScrollbars_GutterIsNotAScrollbar(t *testing.T) {
	blue := color.RGBA{0, 0, 255, 255}
	img := render.RenderPage(t, `<!doctype html><html style="margin:0;scrollbar-gutter:stable both-edges;background:blue"><body style="margin:0"></body></html>`, 200, 100)
	assertPixel(t, img, 8, 20, blue, "the left gutter")
	assertPixel(t, img, 190, 20, blue, "the right gutter")
}

// TestViewportScrollbars_ScrollbarColor pins the viewport scrollbars'
// colours: the document element's scrollbar-color propagates to the
// viewport (StyleResolver::PropagateStyleToViewport, core/css/resolver/
// style_resolver.cc:3652-3653 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Chrome 157, `html { overflow: scroll; scrollbar-color: blue yellow }`:
// both strips are yellow, the track.
func TestViewportScrollbars_ScrollbarColor(t *testing.T) {
	blue, yellow := color.RGBA{0, 0, 255, 255}, color.RGBA{255, 255, 0, 255}
	img := render.RenderPage(t, `<!doctype html><html style="margin:0;overflow:scroll;background:red;scrollbar-color:blue yellow"><body style="margin:0"></body></html>`, 200, 100)
	assertPixel(t, img, 190, 20, blue, "the vertical scrollbar's thumb")
	assertPixel(t, img, 190, 70, yellow, "the vertical scrollbar's track")
	assertPixel(t, img, 150, 90, yellow, "the horizontal scrollbar's track")
}

// TestViewportScrollbars_NotInTheRootsEffects pins that the viewport's
// scrollbars are the view's, not the root element's: a filter on the root
// applies to the canvas and the content and leaves the scrollbar as it is.
// Chrome 157 on compositing/root-element-filter (`filter: invert(1);
// background: #000` on a tall root): the page is white and the scrollbar
// strip is the same track and thumb as the reference's.
func TestViewportScrollbars_NotInTheRootsEffects(t *testing.T) {
	img := render.RenderPage(t, `<!doctype html><html style="margin:0;overflow:scroll;filter:invert(1);background:#000"><body style="margin:0">`+
		`<div style="height:85px"></div></body></html>`, 200, 100)
	assertPixel(t, img, 100, 40, white, "the inverted canvas")
	assertPixel(t, img, 190, 20, scrollbarThumb, "the vertical scrollbar's thumb")
	assertPixel(t, img, 190, 70, scrollbarTrack, "the vertical scrollbar's track")
	assertPixel(t, img, 150, 90, scrollbarTrack, "the horizontal scrollbar's track")
}

// TestViewportScrollbars_ThumbFollowsTheViewsScrollOffset pins the thumb's
// place: along the free half of the track by the view's scroll position
// (ScrollbarTheme::ThumbPosition, scroll/scrollbar_theme.cc:195-208 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, with louis14's half-track
// thumb). The document is 100 + 400 tall in a 100px viewport: scrolled to
// the end, the thumb is the bottom half of the track.
func TestViewportScrollbars_ThumbFollowsTheViewsScrollOffset(t *testing.T) {
	doc := render.ParsePage(t, `<!doctype html><html style="margin:0;overflow-y:scroll;background:red"><body style="margin:0">`+
		`<div style="height:500px"></div></body></html>`)
	doc.Root.ScrollOffset = html.ScrollOffset{Y: 400}
	img, _ := render.RenderDocument(t, doc, 200, 100)
	assertPixel(t, img, 190, 20, scrollbarTrack, "the track above the thumb")
	assertPixel(t, img, 190, 70, scrollbarThumb, "the thumb at the end of the track")
}

// TestViewportScrollbars_NestedDocument pins the same for a frame's view:
// its scrollbars are painted inside the frame's content box.
func TestViewportScrollbars_NestedDocument(t *testing.T) {
	lime := color.RGBA{0, 255, 0, 255}
	img := render.RenderPage(t, `<!doctype html><html style="margin:0"><body style="margin:0">`+
		`<iframe style="border:0;display:block;width:100px;height:80px" srcdoc="<!doctype html><html style='margin:0;overflow-y:scroll;background:lime'><body style='margin:0'></body></html>"></iframe>`+
		`</body></html>`, 200, 100)
	assertPixel(t, img, 40, 40, lime, "the frame's canvas")
	assertPixel(t, img, 84, 40, lime, "the frame's canvas ends at its scrollbar")
	assertPixel(t, img, 85, 40, scrollbarTrack, "the frame's scrollbar starts where its canvas ends")
	assertPixel(t, img, 90, 10, scrollbarThumb, "the frame's vertical scrollbar's thumb")
	assertPixel(t, img, 90, 70, scrollbarTrack, "the frame's vertical scrollbar's track")
	assertPixel(t, img, 110, 40, white, "outside the frame")
}

// TestViewportScrollbars_NestedDocumentThumbIsAtTheScrollPosition pins the
// thumb of a frame's view where the frame's document starts scrolled to:
// an rtl document that overflows to the left starts at the right end of its
// scroll range, so the horizontal thumb is at the right of its track
// (Scrollbar::CurrentPos is the offset from the minimum,
// ScrollbarTheme::ThumbPosition, scroll/scrollbar_theme.cc:195-208 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 157: a 300px frame
// around a 900px-wide rtl document has its thumb at the right.
func TestViewportScrollbars_NestedDocumentThumbIsAtTheScrollPosition(t *testing.T) {
	img := render.RenderPage(t, `<!doctype html><html style="margin:0"><body style="margin:0">`+
		`<iframe style="border:0;display:block;width:100px;height:80px" srcdoc="<!doctype html><html dir='rtl' style='margin:0;background:lime'><body style='margin:0'><div style='width:400px;height:10px'></div></body></html>"></iframe>`+
		`</body></html>`, 200, 100)
	assertPixel(t, img, 10, 72, scrollbarTrack, "the track left of the thumb")
	assertPixel(t, img, 90, 72, scrollbarThumb, "the thumb at the right end of the track")
}
