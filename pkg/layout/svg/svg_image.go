package svg

import (
	"image"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/images"
)

// LayoutImageResource is the image an <image> element loads: what
// LayoutSVGImage and SVGImagePainter read of Blink's LayoutImageResource
// (core/layout/layout_image_resource.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). pkg/layout implements it over
// the document's image loading (SVGLayoutInfo.ImageResources), as the
// natural sizing types live there.
type LayoutImageResource interface {
	// ErrorOccurred reports that the image failed to load.
	ErrorOccurred() bool
	// AspectRatio is the natural aspect ratio (GetNaturalDimensions(1).
	// aspect_ratio), empty when the image has none.
	AspectRatio() geometry.SizeF
	// ConcreteObjectSize is ConcreteObjectSize(GetNaturalDimensions(1),
	// defaultObjectSize): the default sizing algorithm over the natural
	// dimensions.
	ConcreteObjectSize(defaultObjectSize geometry.SizeF) geometry.SizeF
	// Image is the loaded image (GetImage): a bitmap, oriented as the
	// style's image-orientation asks, or an SVG document to draw for a
	// container size (SVGImageForContainer); both nil when there is none
	// to draw.
	Image() (bitmap image.Image, svgImage *images.SVGImage)
}

// defaultObjectSize is LayoutReplaced::kDefaultWidth × kDefaultHeight
// (core/layout/layout_replaced.h @ a9f50e52), the default object size of
// LayoutSVGImage::CalculateObjectSize (layout_svg_image.cc:108-109).
var defaultObjectSize = geometry.SizeF{Width: 300, Height: 150}

// SVGImage is an SVG <image>: a leaf whose box is its x, y, width and
// height, the last two from the image's natural size when they are auto.
// Mirrors Blink's LayoutSVGImage (core/layout/svg/layout_svg_image.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type SVGImage struct {
	// Element is the <image> element.
	Element ElementAdapter
	// Style is the element's computed style.
	Style *css.Style
	// Viewport is the size of the nearest SVG viewport, the reference box
	// of the element's CSS transform for transform-box: view-box.
	Viewport geometry.SizeF
	// Href is the image URL ("" when there is none).
	Href string
	// PreserveAspectRatio is the parsed preserveAspectRatio attribute.
	PreserveAspectRatio PreserveAspectRatio
	// ImageResource is the element's image, set by the layout pass
	// (UpdateSVGLayout) when it loads images; nil before it and for an
	// element with no image.
	ImageResource LayoutImageResource

	// styleSize is the computed width and height, negative for an auto one
	// (LayoutSVGImage::CalculateObjectSize takes a negative length as auto
	// too, which only a style-less tree's attribute can be).
	styleSize geometry.SizeF
	box       geometry.RectF
	transform geometry.AffineTransform
}

// NewSVGImage builds an SVGImage from an <image> element with its computed
// style, resolving its x, y, width and height against lengthCtx
// (LayoutSVGImage::UpdateBoundingBox, layout_svg_image.cc:140-151 @
// a9f50e52). They are the computed CSS x, y, width and height, which the
// attributes map to (svg_image_element.cc:41-64); without a style (only a
// tree built with no style resolver), the attributes. The box takes an auto
// width or height from the image once the layout pass has given the element
// its image resource (UpdateSVGLayout); until then it is the style size
// (CalculateObjectSize's no-image branch).
func NewSVGImage(elt ElementAdapter, style *css.Style, lengthCtx SVGLengthContext) *SVGImage {
	if elt == nil {
		return nil
	}
	img := &SVGImage{
		Element: elt, Style: style, Viewport: lengthCtx.ViewportSize(), Href: ElementHref(elt),
		PreserveAspectRatio: ElementPreserveAspectRatio(elt),
	}
	size := func(name string, mode SVGLengthMode) float64 {
		v, ok := optGeometryLength(elt, style, name, mode, lengthCtx)
		switch {
		case !ok:
			return -1
		case style != nil:
			// A computed width or height is never negative: a calc()
			// below zero is 0, not auto.
			return max(v, 0)
		}
		return v
	}
	img.styleSize = geometry.SizeF{Width: size("width", LengthModeWidth), Height: size("height", LengthModeHeight)}
	img.box.Origin = geometry.PointF{
		X: geometryLength(elt, style, "x", LengthModeWidth, lengthCtx),
		Y: geometryLength(elt, style, "y", LengthModeHeight, lengthCtx),
	}
	img.UpdateBoundingBox()
	v, _ := elt.Attribute("transform")
	img.transform = ParseSVGTransform(v)
	return img
}

// CalculateObjectSize returns the size of the image's box: the computed
// width and height, an auto one (or a negative one) taken from the image's
// natural dimensions by the default sizing algorithm. Mirrors
// LayoutSVGImage::CalculateObjectSize (layout_svg_image.cc:95-138 @
// a9f50e52). A gfx::SizeF holds no negative dimension, so a negative style
// size that is kept is 0.
func (s *SVGImage) CalculateObjectSize() geometry.SizeF {
	styleSize := geometry.SizeF{Width: max(s.styleSize.Width, 0), Height: max(s.styleSize.Height, 0)}
	widthIsAuto, heightIsAuto := s.styleSize.Width < 0, s.styleSize.Height < 0
	if !widthIsAuto && !heightIsAuto {
		return styleSize
	}
	if s.ImageResource == nil || s.ImageResource.ErrorOccurred() {
		return styleSize
	}
	concreteObjectSize := s.ImageResource.ConcreteObjectSize(defaultObjectSize)
	if widthIsAuto && heightIsAuto {
		return concreteObjectSize
	}
	// ResolveHeightForRatio / ResolveWidthForRatio (core/layout/
	// natural_sizing_info.h:61-73 @ a9f50e52), whose louis14 ports live in
	// pkg/layout, which imports this package.
	aspectRatio := s.ImageResource.AspectRatio()
	hasIntrinsicRatio := !aspectRatio.IsEmpty()
	if heightIsAuto {
		if hasIntrinsicRatio {
			return geometry.SizeF{Width: styleSize.Width, Height: styleSize.Width * aspectRatio.Height / aspectRatio.Width}
		}
		return geometry.SizeF{Width: styleSize.Width, Height: concreteObjectSize.Height}
	}
	if hasIntrinsicRatio {
		return geometry.SizeF{Width: styleSize.Height * aspectRatio.Width / aspectRatio.Height, Height: styleSize.Height}
	}
	return geometry.SizeF{Width: concreteObjectSize.Width, Height: styleSize.Height}
}

// UpdateBoundingBox sizes the object bounding box and reports whether it
// changed (LayoutSVGImage::UpdateBoundingBox, layout_svg_image.cc:140-151 @
// a9f50e52).
func (s *SVGImage) UpdateBoundingBox() bool {
	old := s.box
	s.box.Size = s.CalculateObjectSize()
	return old != s.box
}

// HasImage reports whether the element has an image resource: one is made
// for any href, and stays when it fails to load (LayoutImageResource::
// HasImage, core/layout/layout_image_resource.h:55 @ a9f50e52).
func (s *SVGImage) HasImage() bool { return s.Href != "" }

// ObjectBoundingBox returns the image's box.
func (s *SVGImage) ObjectBoundingBox() geometry.RectF { return s.box }

// StrokeBoundingBox returns the image's box: an image has no stroke
// (LayoutSVGImage::StrokeBoundingBox, layout_svg_image.h:86-89 @ a9f50e52).
func (s *SVGImage) StrokeBoundingBox() geometry.RectF { return s.box }

// LocalTransform returns the parsed `transform` attribute; a specified CSS
// transform replaces it at paint time (ElementTransform).
func (s *SVGImage) LocalTransform() geometry.AffineTransform { return s.transform }

// UpdateSVGLayout takes the element's image resource from the layout pass
// and sizes the box with it (LayoutSVGImage::UpdateSVGLayout,
// layout_svg_image.cc:153-172 @ a9f50e52).
func (s *SVGImage) UpdateSVGLayout(info SVGLayoutInfo) SVGLayoutResult {
	if s.ImageResource == nil && s.HasImage() && info.ImageResources != nil {
		s.ImageResource = info.ImageResources(s)
	}
	return SVGLayoutResult{BoundsChanged: s.UpdateBoundingBox()}
}

// Paint is a no-op: pkg/render's SVG image painter paints it.
func (s *SVGImage) Paint(ctx *SVGPaintContext) {}

// ElementHref returns elt's href, trimmed: the SVG 2 `href` attribute when it
// is specified, even empty, else the SVG 1.1 `xlink:href`; "" when neither
// is (SVGAnimatedHref::BackingString / UseXLink,
// core/svg/svg_animated_href.cc:71-81 @ a9f50e52).
func ElementHref(elt ElementAdapter) string {
	v, ok := elt.Attribute("href")
	if !ok {
		v, _ = elt.Attribute("xlink:href")
	}
	return strings.TrimSpace(v)
}

// newSVGLeaf builds the layout object of a leaf element whose geometry is
// its own: a basic shape or <path> (SVGShape), an <image> (SVGImage) or a
// <foreignObject> (SVGForeignObject), with its computed style. ok is false
// for any other tag. Shared by both tree builders.
func newSVGLeaf(elt ElementAdapter, lengthCtx SVGLengthContext, styleResolver StyleResolver) (node SVGNode, ok bool) {
	tag := elt.TagName()
	if tag != "image" && tag != "foreignobject" && !svgShapeTags[tag] {
		return nil, false
	}
	var style *css.Style
	if styleResolver != nil {
		style = styleResolver(elt)
	}
	switch tag {
	case "image":
		return NewSVGImage(elt, style, lengthCtx), true
	case "foreignobject":
		return NewSVGForeignObject(elt, style, lengthCtx), true
	}
	if shape := NewSVGShape(elt, style, lengthCtx); shape != nil {
		return shape, true
	}
	return nil, true
}
