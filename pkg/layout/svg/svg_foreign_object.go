package svg

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// SVGForeignObject is an SVG <foreignObject>: a leaf of the SVG tree whose
// content is a block of CSS boxes. Mirrors Blink's LayoutSVGForeignObject
// (core/layout/svg/layout_svg_foreign_object.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which is a LayoutBlockFlow:
// here the block is the element's own box in the CSS box tree, laid out by
// SVGLayoutInfo.LayoutForeignObject.
type SVGForeignObject struct {
	// Element is the <foreignObject> element.
	Element ElementAdapter
	// Style is the element's computed style.
	Style *css.Style
	// Viewport is the size of the nearest SVG viewport, the reference box
	// of the element's CSS transform for transform-box: view-box.
	Viewport geometry.SizeF

	// box is the element's box, Blink's viewport_.
	box       geometry.RectF
	transform geometry.AffineTransform
}

// NewSVGForeignObject builds an SVGForeignObject from a <foreignObject>
// element with its computed style. Its box is the computed x, y, width and
// height, resolved against lengthCtx; an auto width or height is 0, and so is
// a negative one, which only a style-less tree's attribute can be
// (LayoutSVGForeignObject::UpdateSVGLayout,
// layout_svg_foreign_object.cc:112-121 @ a9f50e52).
func NewSVGForeignObject(elt ElementAdapter, style *css.Style, lengthCtx SVGLengthContext) *SVGForeignObject {
	attr, _ := elt.Attribute("transform")
	return &SVGForeignObject{
		Element: elt, Style: style, Viewport: lengthCtx.ViewportSize(),
		box: geometry.RectF{
			Origin: geometry.PointF{
				X: geometryLength(elt, style, "x", LengthModeWidth, lengthCtx),
				Y: geometryLength(elt, style, "y", LengthModeHeight, lengthCtx),
			},
			Size: geometry.SizeF{
				Width:  max(geometryLength(elt, style, "width", LengthModeWidth, lengthCtx), 0),
				Height: max(geometryLength(elt, style, "height", LengthModeHeight, lengthCtx), 0),
			},
		},
		transform: ParseSVGTransform(attr),
	}
}

// ObjectBoundingBox returns the element's box
// (layout_svg_foreign_object.h:68 @ a9f50e52).
func (f *SVGForeignObject) ObjectBoundingBox() geometry.RectF { return f.box }

// StrokeBoundingBox returns the element's box: it has no stroke
// (layout_svg_foreign_object.h:69 @ a9f50e52).
func (f *SVGForeignObject) StrokeBoundingBox() geometry.RectF { return f.box }

// PaintOffset returns where the element's box starts in its user space, in
// layout units: Blink's overridden_location_ (layout_svg_foreign_object.cc:
// 127-155 @ a9f50e52).
func (f *SVGForeignObject) PaintOffset() geometry.PhysicalOffset {
	return geometry.PhysicalOffsetFromF64Floor(f.box.Origin.X, f.box.Origin.Y)
}

// LocalTransform returns the parsed `transform` attribute; a specified CSS
// transform replaces it at paint time (ElementTransform).
func (f *SVGForeignObject) LocalTransform() geometry.AffineTransform { return f.transform }

// UpdateSVGLayout lays out the element's content in its box
// (LayoutSVGForeignObject::UpdateSVGLayout,
// layout_svg_foreign_object.cc:96-177 @ a9f50e52).
func (f *SVGForeignObject) UpdateSVGLayout(info SVGLayoutInfo) SVGLayoutResult {
	if info.LayoutForeignObject != nil {
		info.LayoutForeignObject(f)
	}
	return SVGLayoutResult{}
}

// Paint is a no-op: pkg/render's SVG foreignObject painter paints it.
func (f *SVGForeignObject) Paint(ctx *SVGPaintContext) {}

// ForEachForeignObject calls visit on each <foreignObject> in the root's
// content, in tree order; not on those in a resource, which have no box.
func (r *SVGRoot) ForEachForeignObject(visit func(*SVGForeignObject)) {
	var walk func([]SVGNode)
	walk = func(nodes []SVGNode) {
		for _, node := range nodes {
			switch n := node.(type) {
			case *SVGForeignObject:
				visit(n)
			case *SVGContainer:
				walk(n.Children)
			case *SVGViewportContainer:
				walk(n.Children)
			}
		}
	}
	walk(r.Children)
}
