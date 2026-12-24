package html

import (
	"strings"

	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
)

// SecurityOrigin returns the document's origin
// (ExecutionContext::GetSecurityOrigin, core/execution_context/
// execution_context.cc:392 @ feb46ee808abee961e9321277b70b55697d3f8ad, :391 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the zero value when it is not known,
// as for a top-level document: louis14 is not told its URL.
func (d *Document) SecurityOrigin() weborigin.SecurityOrigin {
	if d == nil {
		return weborigin.SecurityOrigin{}
	}
	return d.securityOrigin
}

// CommitSecurityOrigin gives d, a document just loaded from d.Source into a
// frame, the origin it keeps, whatever script does to the frame after that.
// container is the origin of the document that holds the frame. Mirrors
// DocumentLoader::CalculateOrigin (core/loader/document_loader.cc:2503 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :2426 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a srcdoc or about:blank document
// has its owner document's origin, any other the origin of its URL.
//
// A URL that is relative here, because the documents around the frame have no
// URL either, has the container's origin too. The opaque origin of a
// sandboxed frame is not ported.
func (d *Document) CommitSecurityOrigin(container weborigin.SecurityOrigin) {
	url := d.Source.URL
	switch {
	case strings.HasPrefix(url, "//") && !container.IsZero():
		// The scheme is the container's.
		d.securityOrigin = weborigin.Create(container.Protocol() + ":" + url)
	case !urlpkg.IsAbsoluteURL(url), strings.HasPrefix(url, "/"), isAboutBlankURL(url):
		d.securityOrigin = container
	default:
		d.securityOrigin = weborigin.Create(url)
	}
}

// isAboutBlankURL reports whether url is about:blank, with or without a
// query and a fragment (KURL::IsAboutBlankUrl, platform/weborigin/kurl.cc:210
// @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isAboutBlankURL(url string) bool {
	if end := strings.IndexAny(url, "?#"); end >= 0 {
		url = url[:end]
	}
	return equalIgnoringASCIICase(url, "about:blank")
}
