package layout

import (
	"image"

	"louis14/pkg/css"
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
// (svg.SVGLayoutInfo.ImageResources) over fetcher.
func svgImageResources(fetcher images.ImageFetcher) func(href string, style *css.Style) svg.LayoutImageResource {
	return func(href string, style *css.Style) svg.LayoutImageResource {
		r := &svgImageResource{src: href, fetcher: fetcher, respectOrientation: styleImageOrientation(style)}
		if style != nil {
			r.src = urlpkg.CompleteURL(href, style.BaseDir)
		}
		r.sizingInfo, r.errorOccurred = imageNaturalSizingInfo(r.src, fetcher, r.respectOrientation)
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
