package render

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// paintWithScopedSVGPaintState paints an SVG element's content under the
// element's effects: its clip-path, its mask and its opacity. paintContent
// draws the content with the paint context it is given, which is pctx or,
// when a mask or an opacity needs the content as a group, the context of an
// offscreen buffer covering visualRect(), the content's extent in user
// space, asked for only then.
// referenceBox is the element's reference box for effects
// (SVGResources::ReferenceBoxForEffects), which objectBoundingBox units
// resolve against. pctx's draw context is in the element's user space, its
// own transform included.
//
// Mirrors ScopedSVGPaintState (core/paint/scoped_svg_paint_state.cc:64-151 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): ApplyPaintPropertyState puts
// the content under the element's effect node, which carries its opacity
// (:126-138), and its clip-path clip (:147-151), and the destructor paints
// the mask (:84-93). <clipPath> content takes the clip-path alone
// (ApplyEffects, :117-125). Blink records the content under these property
// nodes; louis14 clips the draw context and composites a buffer.
//
// The filter (:128-136) is not applied here: a container, a shape and an
// <image> dispatch theirs before their content paints
// (trySVGFilterDispatch, svgShapePainter.paintWithFilter). A <text>'s filter
// is not applied yet.
func paintWithScopedSVGPaintState(pctx *svgPaintContext, style *css.Style, visualRect func() geometry.RectF, referenceBox geometry.RectF, paintContent func(*svgPaintContext)) {
	if style == nil {
		paintContent(pctx)
		return
	}
	if cp := style.GetClipPath(); cp != nil && cp.Type == css.ClipPathReference {
		pctx.dc.Push()
		defer pctx.dc.Pop()
		pctx.Renderer.applySVGClipPathOnSVGShape(pctx, referenceBox, cp.ReferenceID)
	}
	if pctx.clipPathContent {
		paintContent(pctx)
		return
	}
	masker := lookupSVGElementMasker(pctx, style)
	opacity := style.GetOpacity()
	if masker == nil && opacity >= 1 {
		paintContent(pctx)
		return
	}
	paintSVGContentAsGroup(pctx, masker, opacity, visualRect(), referenceBox, func(bufferCtx *svgPaintContext) bool {
		paintContent(bufferCtx)
		return true
	})
}
