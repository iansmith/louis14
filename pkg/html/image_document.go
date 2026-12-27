package html

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"louis14/pkg/network/mime"
	urlpkg "louis14/pkg/url"
	stdnet "louis14/std/net"
)

// An image document is what a frame holds when its response is an image
// (DocumentInit::ComputeDocumentType, core/dom/document_init.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad): a page with that image as the one
// child of its body. Blink builds it in core/html/image_document.cc @ feb46ee8.
// Only a frame's arm is here: the dark background, the shadow tree that centres
// the image and shrink-to-fit zooming belong to the outermost main frame
// (ImageDocument::ShouldShrinkToFit, :602).

// IsImageDocumentType reports whether a response of the Content-Type
// contentType makes an image document: one of a supported image type, which
// image/svg+xml is not (IsSupportedImageResourceMIMEType,
// core/dom/document_init.cc @ feb46ee8).
func IsImageDocumentType(contentType string) bool {
	return mime.IsSupportedImageMIMEType(mimeEssence(contentType))
}

// NewImageDocument returns the image document of a response of the
// Content-Type contentType whose base URL is baseDir, with no element yet: a response without bytes gets none
// (ImageDocumentParser::AppendBytes, image_document.cc:140-143 @ feb46ee8).
// It is in no-quirks mode (ImageDocument::ImageDocument, :237-238).
func NewImageDocument(contentType, baseDir string) *Document {
	doc := NewDocument()
	doc.MIMEType = mimeEssence(contentType)
	doc.fallbackBaseURL, doc.BaseDir = baseDir, baseDir
	doc.SetCompatibilityMode(NoQuirksMode)
	return doc
}

// CreateImageDocumentStructure gives an image document its elements, the
// <img> showing url, the response's own, and returns that <img>'s src
// (ImageDocument::CreateDocumentStructure, image_document.cc:252-338, and
// HTMLImageElement::StartLoadingImageDocument, core/html/
// html_image_element.cc:1189-1198 @ feb46ee8).
func (d *Document) CreateImageDocumentStructure(url string) string {
	root := newImageDocumentElement("html", map[string]string{"style": "height: 100%;"})
	d.Root.AddChild(root)
	head := newImageDocumentElement("head", nil)
	head.AddChild(newImageDocumentElement("meta", map[string]string{
		"name":    "viewport",
		"content": "width=device-width, minimum-scale=0.1",
	}))
	body := newImageDocumentElement("body", map[string]string{"style": "margin: 0px; height: 100%;"})
	src := imageDocumentSrc(url)
	body.AddChild(newImageDocumentElement("img", map[string]string{
		// ImageDocument::UpdateImageStyle (core/html/image_document.cc:445
		// @ feb46ee8) for a frame.
		"style": "display: block;-webkit-user-select: none;",
		"src":   src,
	}))
	root.AddChild(head)
	root.AddChild(body)
	return src
}

// SetImageDocumentTitle titles an image document "name (W×H)" after url, the
// response's own, and the image's size as its orientation presents it
// (ImageDocument::UpdateTitle, image_document.cc:341-356, and ImageTitle,
// :127-138 @ feb46ee8). An image without a width gives no title.
func (d *Document) SetImageDocumentTitle(url string, width, height int) {
	head := d.head()
	if head == nil || width == 0 {
		return
	}
	title := newImageDocumentElement("title", nil)
	title.AppendText(imageDocumentFileName(url) + " (" + strconv.Itoa(width) + "×" + strconv.Itoa(height) + ")")
	head.AddChild(title)
}

// head returns the <head> of the document element, or nil.
func (d *Document) head() *Node {
	for _, root := range d.Root.Children {
		for _, child := range root.Children {
			if child.TagName == "head" {
				return child
			}
		}
	}
	return nil
}

func newImageDocumentElement(tag string, attributes map[string]string) *Node {
	if attributes == nil {
		attributes = map[string]string{}
	}
	return &Node{Type: ElementNode, TagName: tag, Attributes: attributes, Children: []*Node{}}
}

// imageDocumentSrc returns what completes to url against the image document's
// base, which is url's own directory. Blink writes the absolute URL, but a
// fixture's URL is only known relative to the embedding document's base, so
// such a one is written as its last segment.
func imageDocumentSrc(url string) string {
	if urlpkg.IsAbsoluteURL(url) {
		return url
	}
	path := withoutQueryAndFragment(url)
	start := strings.LastIndex(path, "/") + 1
	// "./" keeps a segment with a ":" from reading as a scheme, and an empty
	// one from being no URL at all.
	if name := path[start:]; name == "" || strings.Contains(name, ":") {
		return "./" + url[start:]
	}
	return url[start:]
}

// imageDocumentFileName returns url's last path component, percent-decoded, or
// its host when the path is empty (ImageDocument::UpdateTitle;
// KURL::LastPathComponent, platform/weborigin/kurl.cc:346 @ feb46ee8, takes
// the one before a final slash).
func imageDocumentFileName(url string) string {
	path := withoutQueryAndFragment(url)
	if _, rest, ok := strings.Cut(path, "://"); ok {
		_, path, _ = strings.Cut(rest, "/")
	}
	path = strings.TrimSuffix(path, "/")
	name := path[strings.LastIndex(path, "/")+1:]
	if name == "" {
		return urlpkg.NewKURL(url).Host()
	}
	return utf8OrIsomorphic(stdnet.LenientPercentDecode(name))
}

// utf8OrIsomorphic returns s if it is UTF-8, else the string whose code points
// are the bytes of s (DecodeUrlEscapeSequences with kUtf8OrIsomorphic,
// url/url_util.cc:833 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func utf8OrIsomorphic(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	// Every byte has a code point, so there is no error to report.
	latin1, _ := charmap.ISO8859_1.NewDecoder().String(s)
	return latin1
}

func withoutQueryAndFragment(url string) string {
	if end := strings.IndexAny(url, "?#"); end >= 0 {
		return url[:end]
	}
	return url
}
