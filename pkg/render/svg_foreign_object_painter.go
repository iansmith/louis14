package render

import (
	"image"
	"image/color"
	"image/draw"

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
// leaves them to it, scoped_svg_paint_state.cc:126-131 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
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
	// (CSSMaskPainter::MaskBoundingBox, css_mask_painter.cc:44-98; both @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). One that resolves to no
	// <mask> is no mask (HasSingleInvalidSVGMaskLayer), and any other mask is
	// the layer's (hasSVGMask).
	masker := lookupSVGElementMasker(pctx, foreignObject.Style)
	if masker == nil {
		paintSVGForeignObjectLayer(pctx, layer)
		return
	}
	paintUnderSVGMask(pctx, masker, foreignObject.ObjectBoundingBox(), func() {
		paintSVGForeignObjectLayer(pctx, layer)
	})
}

// paintUnderSVGMask paints an SVG element under masker and the mask clip, the
// pixels around box, the element's reference box for effects. paint draws the
// element with its other effects. It paints onto the canvas, where a
// mix-blend-mode or a backdrop-filter finds its backdrop; the canvas then ends
// with its colors before, moved to the painted ones by the mask's value, so
// nothing paint draws past the box stays.
//
// no Blink analog: Blink's mask is an effect node in the element's effect,
// which blends the content after it is masked (FragmentPaintPropertyTreeBuilder
// ::UpdateEffect, core/paint/paint_property_tree_builder.cc:2120-2139 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Opacity, blending and
// backdrop-filter are linear in that mask, so the result is the same.
func paintUnderSVGMask(pctx *svgPaintContext, masker *svg.SVGResourceMasker, box geometry.RectF, paint func()) {
	maskClip := rectFFromRect(geometry.ToEnclosingRect(box))
	if maskClip.IsEmpty() {
		return
	}
	// The alpha of each region's buffer is the mask's value in the clip.
	type maskedRegion struct {
		bounds image.Rectangle
		mask   *image.RGBA
	}
	var regions []maskedRegion
	forEachSVGEffectBuffer(pctx, maskClip, func(toDevice geometry.Transform, bounds image.Rectangle) {
		clip, clipCtx := newSVGEffectSource(pctx, bounds, toDevice)
		clipCtx.dc.SetColor(color.White)
		clipCtx.dc.DrawRectangle(maskClip.X(), maskClip.Y(), maskClip.Width(), maskClip.Height())
		clipCtx.dc.Fill()
		applySVGMaskToBuffer(clip, pctx.Renderer.rasterizeSVGElementMask(masker, box, pctx.viewport.Size,
			bounds.Dx(), bounds.Dy(), bounds.Min.X, bounds.Min.Y, toDevice), masker.MaskType)
		regions = append(regions, maskedRegion{bounds, clip})
	})
	if len(regions) == 0 {
		return
	}

	canvas := pctx.Renderer.target
	result := image.NewRGBA(canvas.Rect)
	draw.Draw(result, result.Rect, canvas, canvas.Rect.Min, draw.Src)
	paint()
	for _, region := range regions {
		for y := region.bounds.Min.Y; y < region.bounds.Max.Y; y++ {
			for x := region.bounds.Min.X; x < region.bounds.Max.X; x++ {
				from := result.Pix[result.PixOffset(x, y):][:4]
				to := canvas.Pix[canvas.PixOffset(x, y):][:4]
				if [4]uint8(from) == [4]uint8(to) {
					continue
				}
				t := float64(alphaAlpha(region.mask, x-region.bounds.Min.X, y-region.bounds.Min.Y)) / 255
				for i := range from {
					from[i] = lerpU8(from[i], to[i], t)
				}
			}
		}
	}
	draw.Draw(canvas, canvas.Rect, result, canvas.Rect.Min, draw.Src)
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
// <foreignObject> (LayoutObject::IsSVGForeignObject, core/layout/
// layout_object.h:1230 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), not text
// in it.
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
