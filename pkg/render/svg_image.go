package render

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/layout"
	"louis14/pkg/text"
	stdnet "louis14/std/net"
)

// svgImageForContainer draws an SVG image laid out in a container of size
// containerSize into a w×h raster (the pixel-snapped destination), through
// louis14's own layout and paint tree. Mirrors SVGImage::DrawForContainer →
// DrawInternal → PaintRecordForCurrentFrame (core/svg/graphics/
// svg_image.cc:283-296, :451-495, :510-545 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the image's isolated SVG
// document (IsolatedSVGDocumentHost, built in SVGImage::DataChanged
// :879-930) has its root sized to the container (LayoutSVGRoot::
// SetContainerSize, PhysicalSize::FromSizeFFloor(container_size)), is laid
// out and painted, and the paint is mapped onto the destination rect. Blink
// replays a paint record; louis14 paints straight into the destination
// raster under that mapping's scale.
//
// The document has no URL (NullUrl) and runs no script: only data: URL
// resources load inside it (a nil image fetcher serves just those,
// fetchDataURLStyleSheet the style sheets), and Document.Scripts is never
// executed. Its frame view's base background is transparent
// (isolated_svg_document_host.cc:148).
//
// colorScheme is the colour scheme the image's document prefers, which the
// element that uses the image gives it (Style.ResolveColorSchemeForEmbedding):
// the preferred_color_scheme of SVGImageForContainer::Create, which its
// constructor hands to SVGImage::SetPreferredColorScheme (core/svg/graphics/
// svg_image_for_container.cc:130-138 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
//
// Returns nil when the data does not parse or a size is empty. Each drawing
// is kept for the renderer's paint pass.
func (r *Renderer) svgImageForContainer(svg *images.SVGImage, containerSize geometry.SizeF, w, h int, colorScheme css.PreferredColorScheme) image.Image {
	if w <= 0 || h <= 0 || containerSize.IsEmpty() {
		return nil
	}
	key := svgImageForContainerKey{svg, containerSize, w, h, colorScheme}
	if img, ok := r.svgImagesForContainer[key]; ok {
		return img
	}
	img := drawSVGImageForContainer(svg, containerSize, w, h, colorScheme, r.fonts)
	if r.svgImagesForContainer == nil {
		r.svgImagesForContainer = make(map[svgImageForContainerKey]image.Image)
	}
	r.svgImagesForContainer[key] = img
	return img
}

// svgImageForContainerKey identifies one SVG image drawn for one container
// into one raster size in one colour scheme; Renderer.svgImagesForContainer
// keeps each such drawing for the paint pass (read-only), as Blink reuses an
// SVGImageForContainer's paint record while nothing changes.
type svgImageForContainerKey struct {
	svg           *images.SVGImage
	containerSize geometry.SizeF
	w, h          int
	colorScheme   css.PreferredColorScheme
}

// SVGImageForCanvas returns the function that gives a canvas the image to
// draw for an <img> whose image is the SVG document svg: the document laid
// out and drawn at the image's concrete object size, which is the natural
// size it has and otherwise the default object size, the canvas's. nil for
// an empty size. Mirrors the SVG branch of ImageElementBase::
// GetSourceImageForCanvas (core/html/canvas/image_element_base.cc:71-87 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): SVGImageForContainer::Create
// at SVGImageForContainer::ConcreteObjectSize, whose Size() is that size
// rounded (core/svg/graphics/svg_image_for_container.cc:67-81 @ a9f50e52).
// fonts are the fonts of the image's document. The view info of a URL
// fragment (CreateViewInfo) is not ported, nor is the <img>'s colour scheme
// (image_element_base.cc:43-49 @ the same): the image is drawn in light.
// Each drawing is kept, as Blink keeps an SVG image's paint record, and
// shared by the canvases the function serves: drawImage only reads it.
func SVGImageForCanvas(fonts text.FontConfig) func(svg *images.SVGImage, defaultObjectSize geometry.SizeF) image.Image {
	drawn := make(map[svgImageForContainerKey]image.Image)
	return func(svg *images.SVGImage, defaultObjectSize geometry.SizeF) image.Image {
		imageSize := layout.ConcreteObjectSizeF(naturalSizingInfoForSVG(svg.Sizing), defaultObjectSize)
		w, h := int(math.Round(imageSize.Width)), int(math.Round(imageSize.Height))
		if !effectBufferUsable(w, h) {
			return nil
		}
		key := svgImageForContainerKey{svg, imageSize, w, h, css.PreferredColorSchemeLight}
		img, ok := drawn[key]
		if !ok {
			img = drawSVGImageForContainer(svg, imageSize, w, h, key.colorScheme, fonts)
			drawn[key] = img
		}
		return img
	}
}

// drawSVGImageForContainer is svgImageForContainer's drawing, with fonts
// the fonts of the image's document.
func drawSVGImageForContainer(svg *images.SVGImage, containerSize geometry.SizeF, w, h int, colorScheme css.PreferredColorScheme, fonts text.FontConfig) image.Image {
	doc, err := html.ParseSVGDocument(string(svg.Data()))
	if err != nil {
		return nil
	}
	doc.PrefersDarkColorScheme = colorScheme == css.PreferredColorSchemeDark
	doc.CSSResourceFetcher = fetchDataURLStyleSheet
	// The view is resized to the rounded container size and the root laid
	// out at the floored one (PaintRecordForCurrentFrame, :462-473); the
	// root painter scales the root onto its pixel-snapped box, which fills
	// the view (SVGRootPainter::TransformToPixelSnappedBorderBox).
	viewW, viewH := math.Round(containerSize.Width), math.Round(containerSize.Height)
	if viewW <= 0 || viewH <= 0 {
		return nil
	}
	engine := layout.NewLayoutEngine(viewW, viewH)
	engine.SetSVGRootContainerSize(geometry.PhysicalSizeFromF64Floor(containerSize.Width, containerSize.Height))
	engine.SetFontConfig(fonts)
	boxes := engine.Layout(doc)

	target := image.NewRGBA(image.Rect(0, 0, w, h))
	// NewRendererForImage points the shared text layout at the image's draw
	// context; give it back afterwards to the one that had it, a paint
	// pass's renderer or the layout a script runs between.
	defer text.SetTextLayout(text.SharedTextLayout())
	ir := NewRendererForImage(target)
	ir.SetFonts(fonts)
	// The view maps onto the destination raster: DrawForContainer's src
	// rect is the container compensated by the rounding residual, i.e. the
	// rounded view (:287-293), and DrawInternal maps src onto dst
	// (:517-518).
	ir.dc.Scale(float64(w)/viewW, float64(h)/viewH)
	ir.renderOnBase(boxes, color.RGBA{})
	return target
}

// fetchDataURLStyleSheet loads a style sheet of an SVG image's document: a
// data: URL only, whose data ends before the fragment, and whose media type
// is one a style sheet may have in a document that is not in quirks mode
// (CSSStyleSheetResource::CanUseSheet, core/loader/resource/
// css_style_sheet_resource.cc:219-223 @
// feb46ee808abee961e9321277b70b55697d3f8ad; a data: URL without a media type
// is text/plain, net/base/data_url.cc:299-303 @ the same).
func fetchDataURLStyleSheet(uri string) (string, error) {
	uri, _ = splitURLFragment(uri)
	data, mediaType, err := stdnet.DecodeDataURL(uri)
	if err != nil {
		return "", err
	}
	contentType, _, _ := strings.Cut(mediaType, ";")
	switch strings.ToLower(strings.TrimSpace(contentType)) {
	case "text/css", "application/x-unknown-content-type":
		return string(data), nil
	}
	return "", fmt.Errorf("not a style sheet: %s", stdnet.DataURLForDisplay(uri))
}
