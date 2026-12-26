package css

// The part of core/html/html_image_element.cc's source selection that needs
// the style engine (media queries and sizes), as of Chrome 159
// (feb46ee808abee961e9321277b70b55697d3f8ad). The srcset algorithm itself is
// in pkg/html.

import (
	"strings"

	"louis14/pkg/html"
	"louis14/pkg/network/mime"
)

// SelectSourceURL is HTMLImageElement::SelectSourceURL: it chooses the image
// of img, an <img> of doc in a viewport of the given size, from the <source>
// children of a parent <picture>, else from the img's own srcset and src, and
// stores it on the node.
func SelectSourceURL(doc *html.Document, img *html.Node, viewportWidth, viewportHeight float64) {
	values := newDocumentMediaValues(doc, viewportWidth, viewportHeight)
	candidate := findBestFitImageFromPictureParent(doc, img, values)
	if candidate.IsEmpty() {
		var src, srcset *string
		var size float32 // only srcset's w descriptors read it
		if value, ok := img.GetAttribute("src"); ok {
			src = &value
		}
		if value, ok := img.GetAttribute("srcset"); ok {
			srcset = &value
			size = sourceSize(img, values)
		}
		candidate = html.BestFitSourceForImageAttributes(values.DevicePixelRatio, size, src, srcset, doc)
	}
	img.SetBestFitURLAndDPRFromImageCandidate(candidate)
}

// findBestFitImageFromPictureParent is
// HTMLImageElement::FindBestFitImageFromPictureParent
// (html_image_element.cc:549): the first <source> before img with a usable
// type, media and srcset.
func findBestFitImageFromPictureParent(doc *html.Document, img *html.Node, values *MediaValues) html.ImageCandidate {
	picture := img.Parent
	if picture.HasHTMLTagName("picture") {
		evaluator := NewMediaQueryEvaluator(values)
		for _, source := range picture.Children {
			if source == img {
				break
			}
			if !source.HasHTMLTagName("source") {
				continue
			}
			srcset, _ := source.GetAttribute("srcset")
			typ, _ := source.GetAttribute("type")
			if srcset == "" || !supportedImageType(typ) {
				continue
			}
			// No media attribute matches (HTMLSourceElement::MediaQueryMatches).
			if media, _ := source.GetAttribute("media"); media != "" && !evaluator.Eval(ParseMediaQuerySet(media)) {
				continue
			}
			candidate := html.BestFitSourceForSrcsetAttribute(values.DevicePixelRatio, sourceSize(source, values), srcset, doc)
			if !candidate.IsEmpty() {
				return candidate
			}
		}
	}
	return html.ImageCandidate{}
}

// sourceSize is HTMLImageElement::SourceSize: the length element's sizes
// attribute gives the image.
func sourceSize(element *html.Node, values *MediaValues) float32 {
	sizes, _ := element.GetAttribute("sizes")
	return newSizesAttributeParser(values, sizes).Size()
}

// decodableImageTypes are the image types pkg/images has a decoder for, SVG
// apart. Blink asks the same of its own decoders, and a <source> of any other
// type must lose to the <img>'s own image.
var decodableImageTypes = map[string]bool{
	"image/jpeg": true, "image/pjpeg": true, "image/jpg": true,
	"image/png": true, "image/apng": true, "image/x-png": true,
	"image/gif": true,
}

// supportedImageType is HTMLImageElement::SupportedImageType
// (html_image_element.cc:453) with
// MIMETypeRegistry::IsSupportedImagePrefixedMIMEType
// (mime_type_registry.cc:104 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// for the types louis14 can decode.
func supportedImageType(contentType string) bool {
	essence, _, _ := strings.Cut(contentType, ";")
	essence = strings.ToLower(strings.TrimSpace(essence))
	return essence == "" || decodableImageTypes[essence] ||
		strings.HasPrefix(essence, "image/") && mime.IsSupportedNonImageMIMEType(essence)
}
