package render

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/layout"
	"louis14/pkg/layout/svg"
)

// paintSVGForeignObject paints an SVG <foreignObject>: its box's layer, at its
// place among its SVG siblings, inside the element's transform. Mirrors the
// LayoutSVGForeignObject branch of SVGContainerPainter::Paint and
// SVGRootPainter::PaintReplaced (core/paint/svg_container_painter.cc:137-146,
// core/paint/svg_root_painter.cc:83-92 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which paint it with
// PaintLayerPainter::PaintLayerForReplacedNormalFlowStackingContext: the layer
// applies the element's effects, clip-path and mask (ScopedSVGPaintState
// leaves them to it, scoped_svg_paint_state.cc:126-131).
//
// It paints nothing without a layer: an element whose box was not made.
func paintSVGForeignObject(pctx *svgPaintContext, foreignObject *svg.SVGForeignObject) {
	layer := pctx.rootLayer.svgForeignObjectLayer(foreignObject)
	if layer == nil {
		return
	}
	guard := pushScopedSVGTransform(pctx, svg.ElementTransform(foreignObject, foreignObject.Style, foreignObject.Viewport), geometry.RectF{})
	defer guard.Close()

	// A mask that is a <mask> reference is the SVG one, in the element's user
	// space (SVGMaskPainter::PaintSVGMaskLayer with ReferenceBoxForEffects,
	// core/paint/svg_mask_painter.cc:119-133), over the border box
	// (CSSMaskPainter::MaskBoundingBox, css_mask_painter.cc:44-98). One that
	// resolves to no <mask> is no mask (HasSingleInvalidSVGMaskLayer), and any
	// other mask is the layer's (hasSVGMask).
	masker := lookupSVGElementMasker(pctx, foreignObject.Style)
	if masker == nil {
		paintSVGForeignObjectLayer(pctx, layer)
		return
	}
	box := foreignObject.ObjectBoundingBox()
	maskClip := rectFFromRect(geometry.ToEnclosingRect(box))
	paintSVGContentAsGroup(pctx, masker, 1, maskClip, box, func(bufferCtx *svgPaintContext) bool {
		clip := pushScopedSVGTransform(bufferCtx, geometry.Identity(), maskClip)
		defer clip.Close()
		paintSVGForeignObjectLayer(bufferCtx, layer)
		return true
	})
}

// paintSVGForeignObjectLayer paints a <foreignObject>'s layer in pctx's
// current user space, the element's.
func paintSVGForeignObjectLayer(pctx *svgPaintContext, layer *PaintLayer) {
	// The renderer the paint walk started in knows the page's layers. Inside
	// an SVG effect it paints onto the effect's buffer. The clips outside do
	// not reach into the element's space.
	r := pctx.SelectionRenderer
	outerDC, outerTarget := r.dc, r.target
	r.dc, r.target = pctx.dc, pctx.Renderer.target
	r.pushClipBarrier()
	// The layer's boxes are in page coordinates.
	origin := svgContentOrigin(pctx.rootLayer.Box)
	r.dc.Translate(-origin.X, -origin.Y)
	r.paintLayer(layer)
	r.popClipNode()
	r.dc, r.target = outerDC, outerTarget
}

// svgForeignObjectLayer returns the layer of a <foreignObject> in the content
// of layer's <svg>, nil when it has no box.
func (layer *PaintLayer) svgForeignObjectLayer(foreignObject *svg.SVGForeignObject) *PaintLayer {
	if layer == nil {
		return nil
	}
	node := layout.SVGElementDOMNode(foreignObject.Element)
	for _, l := range layer.SVGForeignObjects {
		if l.Box.Node == node {
			return l
		}
	}
	return nil
}

// isSVGForeignObjectBox reports whether box is the box of an SVG
// <foreignObject> (LayoutObject::IsSVGForeignObject), not text in it.
func isSVGForeignObjectBox(box *layout.Box) bool {
	return box != nil && box.Text == "" && box.Node.HasSVGTagName("foreignobject")
}

// hasSVGMask reports whether box's mask is one its SVG painter applies: the
// <mask> reference of a <foreignObject>.
func hasSVGMask(box *layout.Box) bool {
	if !isSVGForeignObjectBox(box) {
		return false
	}
	_, ok := css.ParseURLReference(box.Style.GetMaskImage())
	return ok
}

// svgContentOrigin is where the user space of svgBox's <svg> starts, before
// its viewBox transform: the content box of the pixel-snapped border box
// (transformToPixelSnappedBorderBox).
func svgContentOrigin(svgBox *layout.Box) geometry.PointF {
	t := transformToPixelSnappedBorderBox(svgBox, false)
	return geometry.PointF{X: t.E, Y: t.F}
}

// alignSVGForeignObjects moves the <foreignObject> boxes in an <svg>'s box by
// the <svg>'s own pixel snapping, so that their boxes snap to pixels in the
// <svg>'s user space, as Blink's do: there an SVG child's paint offset starts
// from zero (FragmentPaintPropertyTreeBuilder::UpdatePaintOffset for an SVG
// child, core/paint/paint_property_tree_builder.cc:605-621 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), while louis14's boxes are in page
// coordinates. Doing it again moves nothing.
func alignSVGForeignObjects(svgBox *layout.Box) {
	root := svgRootOf(svgBox)
	if root == nil {
		return
	}
	boxes := make(map[*html.Node]*layout.Box)
	for _, child := range svgBox.Children {
		if isSVGForeignObjectBox(child) {
			boxes[child.Node] = child
		}
	}
	if len(boxes) == 0 {
		return
	}
	origin := svgContentOrigin(svgBox)
	root.ForEachForeignObject(func(foreignObject *svg.SVGForeignObject) {
		if box := boxes[layout.SVGElementDOMNode(foreignObject.Element)]; box != nil {
			offset := foreignObject.PaintOffset()
			layout.MoveBoxTo(box, origin.X+offset.LeftF64(), origin.Y+offset.TopF64())
		}
	})
}
