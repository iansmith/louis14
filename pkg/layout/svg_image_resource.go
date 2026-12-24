package layout

import (
	"image"

	"louis14/pkg/geometry"
	"louis14/pkg/graphics"
	"louis14/pkg/images"
	"louis14/pkg/layout/svg"
	urlpkg "louis14/pkg/url"
)

// svgImageResource is an SVG <image> element's image: the
// svg.LayoutImageResource over the document's image loading. Mirrors what
// LayoutSVGImage and SVGImagePainter read of Blink's LayoutImageResource
// (core/layout/layout_image_resource.{h,cc} @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type svgImageResource struct {
	// src is the image's absolute URL.
	src     string
	fetcher images.ImageFetcher
	// respectOrientation is LayoutImageResource::ImageOrientation: the
	// style's image-orientation.
	respectOrientation graphics.RespectImageOrientationEnum
	sizingInfo         NaturalSizingInfo
	errorOccurred      bool
}

// svgImageResources returns the SVG layout pass's image resource loader
// (svg.SVGLayoutInfo.ImageResources) over fetcher. An image is requested
// with its element's crossorigin attribute, as an <img>'s is: an
// SVGImageElement loads through an ImageLoader too, and again when the
// attribute's state changes (SVGImageElement::ParseAttribute,
// core/svg/svg_image_element.cc:134 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which here is the next layout.
func svgImageResources(fetcher images.ImageFetcher) func(*svg.SVGImage) svg.LayoutImageResource {
	return func(elt *svg.SVGImage) svg.LayoutImageResource {
		r := &svgImageResource{src: elt.Href, fetcher: fetcher, respectOrientation: styleImageOrientation(elt.Style)}
		if elt.Style != nil {
			r.src = urlpkg.CompleteURL(elt.Href, elt.Style.BaseDir)
		}
		if node := SVGElementDOMNode(elt.Element); node != nil {
			r.fetcher = images.FetcherWithCrossOrigin(fetcher, node.CrossOriginAttribute())
		}
		r.sizingInfo, r.errorOccurred = imageNaturalSizingInfo(r.src, r.fetcher, r.respectOrientation)
		return r
	}
}

func (r *svgImageResource) ErrorOccurred() bool { return r.errorOccurred }

func (r *svgImageResource) AspectRatio() geometry.SizeF { return r.sizingInfo.AspectRatio }

func (r *svgImageResource) ConcreteObjectSize(defaultObjectSize geometry.SizeF) geometry.SizeF {
	return ConcreteObjectSizeF(r.sizingInfo, defaultObjectSize)
}

// Image loads the image through the loader's cache. An image louis14 does
// not load now, or one that failed, has none.
func (r *svgImageResource) Image() (bitmap image.Image, svgImage *images.SVGImage) {
	if r.errorOccurred || !images.ImageLoadIsAttempted(r.src, r.fetcher) {
		return nil, nil
	}
	if svgImage = images.LoadSVGImageWithFetcher(r.src, r.fetcher); svgImage != nil {
		return nil, svgImage
	}
	bitmap, err := images.LoadImageForOrientation(r.src, r.fetcher, r.respectOrientation)
	if err != nil {
		return nil, nil
	}
	return bitmap, nil
}
