package html

import (
	"strings"

	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
)

// SecurityOrigin returns the document's origin
// (ExecutionContext::GetSecurityOrigin), the zero value when it is not
// known. Mirrors DocumentLoader::CalculateOrigin
// (core/loader/document_loader.cc:2503 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :2426 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a srcdoc or about:blank document
// has its owner document's origin, any other the origin of its URL.
//
// louis14 is not told a top-level document's URL, so its origin is not known.
// A frame's URL that is relative there, because the documents around it have
// no URL either, has the origin of the document that holds the frame. The
// opaque origin of a sandboxed frame is not ported.
func (d *Document) SecurityOrigin() weborigin.SecurityOrigin {
	if d == nil {
		return weborigin.SecurityOrigin{}
	}
	url := d.Source.URL
	switch {
	case strings.HasPrefix(url, "//"):
		// The scheme is the container's.
		container := d.Source.Container.SecurityOrigin()
		if container.IsZero() {
			return container
		}
		return weborigin.Create(container.Protocol() + ":" + url)
	case !urlpkg.IsAbsoluteURL(url), strings.HasPrefix(url, "/"), isAboutBlankURL(url):
		return d.Source.Container.SecurityOrigin()
	}
	return weborigin.Create(url)
}

// isAboutBlankURL reports whether url is about:blank, with or without a
// query and a fragment (KURL::IsAboutBlankUrl).
func isAboutBlankURL(url string) bool {
	if end := strings.IndexAny(url, "?#"); end >= 0 {
		url = url[:end]
	}
	return equalIgnoringASCIICase(url, "about:blank")
}
