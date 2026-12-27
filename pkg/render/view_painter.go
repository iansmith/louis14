package render

import (
	"image"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/layout"
)

// ViewPainter paints the view's background: the canvas background, taken
// from the document element's style or propagated from the body's
// (css.PropagateStyleToViewport). Mirrors Blink's ViewPainter
// (core/paint/view_painter.{h,cc} @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// louis14 has no LayoutView object or paint property trees: the view
// background is painted from inside the root element's layer paint, at the
// point where the root's effects (filter / mask / blend isolation buffers)
// are active but its transform is not yet applied — Blink paints it in the
// root element's LocalBorderBoxProperties with the transform replaced by
// its PreTransform (view_painter.cc:183-201). Each document has a view: a
// nested (iframe) document's root layer switches the renderer to its own
// view while it paints (enterFrameView).
type ViewPainter struct {
	// layoutView is the view layout built for the document; nil when the
	// boxes were not laid out by a LayoutView.
	layoutView *layout.LayoutView
	// rootLayer is the paint layer of the document element; its box is
	// the view's positioning box (BoxBackgroundPaintContext::
	// positioning_box_ = RootBox()).
	rootLayer *PaintLayer
	// transferringBody is the first body's layout object when its
	// background transfers to the view (BackgroundTransfersToView), else
	// nil. Resolved once per paint: drawBackground asks for every box.
	transferringBody *layout.LayoutInputNode
	// style is the viewport's propagated style: its background and its
	// scrollbars' colours.
	style css.ViewportStyle
	// viewRect is the view as this renderer paints it, in document space:
	// the canvas, the embedder's viewport rect, or a nested document's
	// frame viewport. It can be larger than the viewport layout used: an
	// auto-height render paints a target as tall as the document.
	viewRect geometry.PhysicalRect
	// backgroundRect is the view's background rect in document space
	// (ViewPainter::BackgroundRect, view_painter.cc:454-459): the view's
	// overflow clip rect (LayoutView::BackgroundRect, see newViewPainter)
	// — viewRect less the scrollbars and scrollbar gutters the view
	// reserves (LayoutView::OverflowClipRectInternal → ExcludeScrollbars,
	// layout/layout_view.cc:613-639 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; layout.LayoutView.
	// ComputeScrollbars).
	backgroundRect geometry.PhysicalRect
}

// newViewPainter builds the view painter for the document element rootBox
// painted through rootLayer, running the background half of
// StyleResolver::PropagateStyleToViewport (style_resolver.cc:3416-3499 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Returns nil when the root box
// has no layout object (an empty document).
// rootLayer may be the layer of the LayoutView, which holds the element's.
func newViewPainter(r *Renderer, rootBox *layout.Box, rootLayer *PaintLayer) *ViewPainter {
	rootLayer = rootLayer.rootElementLayer()
	root := rootBox.LayoutNode
	if root == nil || !root.IsDocumentElement() {
		return nil
	}
	body := root.FirstBodyElement()
	if !body.BackgroundTransfersToView() {
		body = nil
	}
	rect := geometry.PhysicalRectFromRect(r.target.Bounds())
	if frame := rootBox.Parent; frame != nil {
		// A nested document's view is the frame's viewport, the embedding
		// LayoutIFrame's content box (LayoutView::BackgroundRect is its
		// OverflowClipRect, layout/layout_view.h:296-299 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		rect = toLayoutRect(
			frame.X+frame.Border.Left+frame.Padding.Left,
			frame.Y+frame.Border.Top+frame.Padding.Top,
			max(0, frame.Width-frame.Border.Left-frame.Border.Right-frame.Padding.Left-frame.Padding.Right),
			max(0, frame.Height-frame.Border.Top-frame.Border.Bottom-frame.Padding.Top-frame.Padding.Bottom))
	} else if r.embeddedViewport.W > 0 && r.embeddedViewport.H > 0 {
		rect = toLayoutRect(0, 0, r.embeddedViewport.W, r.embeddedViewport.H)
	}
	// The scrollbars and gutters the view reserves, taken off the rect
	// this renderer paints: the target can be larger than the viewport
	// layout used (an auto-height render taller than its placeholder
	// viewport, a target wider than a meta viewport width), and the
	// document is painted across all of it.
	backgroundRect := rect
	view := root.LayoutView()
	if view != nil {
		sb := view.ComputeScrollbars(layout.IncludeScrollbarGutter)
		backgroundRect = rect.Contract(toLayoutStrut(css.BoxEdge{Top: sb.Top, Right: sb.Right, Bottom: sb.Bottom, Left: sb.Left}))
	}
	return &ViewPainter{
		layoutView:       view,
		rootLayer:        rootLayer,
		transferringBody: body,
		style:            layout.PropagateStyleToViewport(root),
		viewRect:         rect,
		backgroundRect:   backgroundRect,
	}
}

// enterOverflowClip starts painting the view's contents: everything the
// document paints, the view background and fixed-position boxes included,
// is clipped to the view's overflow clip rect, which leaves out the view's
// scrollbars and scrollbar gutters (LayoutView::OverflowClipRectInternal,
// layout/layout_view.cc:613-639 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Those strips show the
// document's background color and no background image — in Chrome the
// color under the frame's contents (LocalFrameView::DocumentBackgroundColor,
// handed to the compositor); Chrome 157 paints `linear-gradient(lime, lime)
// blue` on a root with `scrollbar-gutter: stable both-edges` lime between
// the gutters and blue in them. The view's scrollbars are painted over
// the strips of the scrollbars it has (paintScrollbars), outside the clip
// and outside the root element's effects: Chrome 157 paints the same
// scrollbar over compositing/root-element-filter's inverted root as over
// its reference. A view that reserves nothing clips nothing here: its clip
// is the paint target's bounds or the frame's content clip. Returns the
// function that ends the clip.
func (v *ViewPainter) enterOverflowClip(r *Renderer) (exit func()) {
	if v == nil {
		return func() {}
	}
	view, clip := geometry.ToPixelSnappedRect(v.viewRect), geometry.ToPixelSnappedRect(v.backgroundRect)
	if clip == view {
		return func() {}
	}
	r.dc.Push()
	if v.style.BackgroundColor.A > 0 {
		// The strips around the clip rect: left and right span the view's
		// height and own the corners, top and bottom span the clip's width,
		// so none overlaps another.
		for _, gutter := range []image.Rectangle{
			image.Rect(view.Min.X, view.Min.Y, clip.Min.X, view.Max.Y), // left
			image.Rect(clip.Max.X, view.Min.Y, view.Max.X, view.Max.Y), // right
			image.Rect(clip.Min.X, view.Min.Y, clip.Max.X, clip.Min.Y), // top
			image.Rect(clip.Min.X, clip.Max.Y, clip.Max.X, view.Max.Y), // bottom
		} {
			if !gutter.Empty() {
				r.dc.DrawRectangle(float64(gutter.Min.X), float64(gutter.Min.Y), float64(gutter.Dx()), float64(gutter.Dy()))
			}
		}
		r.setColor(v.style.BackgroundColor)
		r.dc.Fill()
	}
	v.paintScrollbars(r)
	r.dc.DrawRectangle(float64(clip.Min.X), float64(clip.Min.Y), float64(clip.Dx()), float64(clip.Dy()))
	r.dc.Clip()
	return r.dc.Pop
}

// paintScrollbars paints the scrollbars the view has along the edges of
// the view rect, with the widget a box's scrollbars use
// (paintScrollbarWidgets): the LayoutView's scrollable area paints its
// overflow controls like any scroll container's (ScrollableAreaPainter::
// PaintOverflowControls; scrollable_area_painter.cc is not in the local
// Blink copy, so no line is cited). A gutter reserved for a scrollbar the
// view does not have is not a scrollbar (PaintLayerScrollableArea::
// RectForVerticalScrollbar / RectForHorizontalScrollbar, core/paint/
// paint_layer_scrollable_area.cc:1488-1527 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The colours are the document
// element's scrollbar-color, which propagates to the viewport
// (ViewportStyle.ScrollbarColor), and the thumb follows the view's scroll
// offset.
func (v *ViewPainter) paintScrollbars(r *Renderer) {
	if v.layoutView == nil {
		return
	}
	sb := v.layoutView.ComputeScrollbars(layout.ExcludeScrollbarGutter)
	if sb == (layout.PhysicalEdges{}) {
		return
	}
	rect := layout.PhysicalRect{
		Offset: layout.PhysicalOffset{X: v.viewRect.Offset.LeftF64(), Y: v.viewRect.Offset.TopF64()},
		Size:   layout.PhysicalSize{Width: v.viewRect.Size.WidthF64(), Height: v.viewRect.Size.HeightF64()},
	}
	r.paintScrollbarWidgets(scrollbarWidgets{
		paddingBox: rect,
		clip:       rect,
		scrollbars: sb,
		colors:     v.style.ScrollbarColor,
		scroll:     v.layoutView.ScrollBox(),
	})
}

// backgroundTransfersToView reports whether layer's box leaves its
// background to the view (LayoutBoxModelObject::BackgroundTransfersToView,
// layout/layout_box_model_object.go): the document element and the
// transferring body of the document this renderer's view paints.
func (r *Renderer) backgroundTransfersToView(layer *PaintLayer) bool {
	if r.view == nil || layer.Box == nil || layer.Box.LayoutNode == nil {
		return false
	}
	n := layer.Box.LayoutNode
	return n == r.view.rootLayer.Box.LayoutNode || n == r.view.transferringBody
}

// enterFrameView makes the view of a nested document current when layer
// is that document's top one: the embedding frame paints the child
// frame's LayoutView (FramePainter::Paint, paint/frame_painter.cc:24-82 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, from EmbeddedContentPainter),
// so the nested root and its body leave their backgrounds to that view.
// Returns the view to restore when the layer is done, and whether it
// switched.
func (r *Renderer) enterFrameView(layer *PaintLayer) (outer *ViewPainter, entered bool) {
	root := layer.rootElementLayer()
	if !isFrameDocumentRoot(root.Box) {
		return nil, false
	}
	if r.view != nil && root == r.view.rootLayer {
		return nil, false
	}
	outer = r.view
	r.view = newViewPainter(r, root.Box, root)
	return outer, true
}

// rootElementLayer returns the layer of the document element when layer is the
// one of its LayoutView, else layer.
func (layer *PaintLayer) rootElementLayer() *PaintLayer {
	if layer.documentElementLayer != nil {
		return layer.documentElementLayer
	}
	return layer
}

// isFrameDocumentRoot reports whether box is the root of a frame's
// document: a document element with a parent box, its frame owner.
func isFrameDocumentRoot(box *layout.Box) bool {
	return box != nil && box.Parent != nil && box.LayoutNode != nil && box.LayoutNode.IsDocumentElement()
}

// paintViewBackground paints the view background when layer is the
// document element's layer; callers invoke it where the root's effects are
// active and before its transform is applied.
func (r *Renderer) paintViewBackground(layer *PaintLayer) {
	if r.paintsViewBackground(layer) {
		r.view.PaintRootElementGroup(r)
	}
}

// paintsViewBackground reports whether a view background is painted with
// layer: it is the layer of the view's document element, and the view has a
// background (should_paint_background, view_painter.cc:162-164 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *Renderer) paintsViewBackground(layer *PaintLayer) bool {
	return r.view != nil && layer == r.view.rootLayer &&
		(r.view.style.BackgroundColor.A > 0 || r.view.style.BackgroundLayers != nil)
}

// PaintRootElementGroup paints the view background: the propagated
// background color over the whole background rect, then each fill layer,
// bottom to top, positioned against the root element's border box and
// clipped to the background rect (background-clip is ignored). Mirrors
// ViewPainter::PaintRootElementGroup (view_painter.cc:264-450 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the base background (white)
// is filled by Render / RenderEmbedded before painting starts, and the
// root color is blended over it source-over (combined_background_color,
// :416-431).
func (v *ViewPainter) PaintRootElementGroup(r *Renderer) {
	paintRect := v.backgroundRect
	px := geometry.ToPixelSnappedRect(paintRect)
	if v.style.BackgroundColor.A > 0 {
		r.dc.DrawRectangle(float64(px.Min.X), float64(px.Min.Y), float64(px.Dx()), float64(px.Dy()))
		r.setColor(v.style.BackgroundColor)
		r.dc.Fill()
	}
	if v.style.BackgroundLayers == nil {
		return
	}
	// The image offset maps the view's paint rect onto the root element's
	// border box (view_painter.cc:346-347: −root paint offset + paint rect
	// origin), so tiling starts at the root's origin.
	ctx := v.newViewBoxBackgroundPaintContext(paintRect)
	r.dc.Push()
	defer r.dc.Pop()
	r.dc.DrawRectangle(float64(px.Min.X), float64(px.Min.Y), float64(px.Dx()), float64(px.Dy()))
	r.dc.Clip()
	rootStyle := v.rootLayer.Box.Style
	v.style.BackgroundLayers.IterateReverse(func(bg *css.FillLayer) {
		if img := r.loadFillLayerImage(v.rootLayer, bg); bg.Gradient != "" || !img.isNone() {
			r.paintFillLayerImage(ctx, paintRect, bg, img, v.style.ImageRendering, rootStyle)
		}
	})
}

// newViewBoxBackgroundPaintContext builds the view's
// BoxBackgroundPaintContext (box_background_paint_context.cc:92-115 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): positioning_box_ is the root
// box, the positioning area is the root's border-box size
// (positioning_size_override_ = RootBox().StitchedSize()), and the element
// positioning offset maps paintRect onto the root's border box.
// has_background_fixed_to_viewport_ is LayoutView::
// IsBackgroundAttachmentFixedObject: the view's style has a fixed image
// layer (layout_box_model_object.cc:480-482). The fixed positioning area is
// the viewport, the view's background rect.
func (v *ViewPainter) newViewBoxBackgroundPaintContext(paintRect geometry.PhysicalRect) *BoxBackgroundPaintContext {
	rootBox := v.rootLayer.Box
	rootRect := backgroundPaintRect(borderBoxRect(rootBox))
	return &BoxBackgroundPaintContext{
		paintingView:                   true,
		hasBackgroundFixedToViewport:   v.style.BackgroundLayers.AnyLayerHasFixedAttachmentImage(),
		positioningSizeOverride:        rootRect.Size,
		elementPositioningAreaOffset:   paintRect.Offset.Sub(rootRect.Offset),
		borderOutsets:                  toLayoutStrut(rootBox.Border),
		paddingOutsets:                 toLayoutStrut(rootBox.Padding),
		fixedAttachmentPositioningArea: v.backgroundRect,
	}
}
