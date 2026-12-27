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
// requestor is the origin of the document that had it loaded: the one that
// holds the frame, or whose script navigated it. Mirrors DocumentLoader::CalculateOrigin (core/loader/document_loader.cc:2503 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :2426 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a srcdoc or about:blank document
// has its requestor's origin, any other the origin of its URL.
//
// A URL that is relative here, because the documents around the frame have no
// URL either, has the requestor's origin too. The opaque origin of a
// sandboxed frame is not ported.
func (d *Document) CommitSecurityOrigin(requestor weborigin.SecurityOrigin) {
	url := d.Source.URL
	switch {
	case strings.HasPrefix(url, "//") && !requestor.IsZero():
		// The scheme is the requestor's.
		d.securityOrigin = weborigin.Create(requestor.Protocol() + ":" + url)
	case !urlpkg.IsAbsoluteURL(url), strings.HasPrefix(url, "/"), d.IsSrcdocDocument(),
		urlpkg.ProtocolIs(url, "about") && urlpkg.NewKURL(url).IsAboutBlankURL():
		d.securityOrigin = requestor
	default:
		d.securityOrigin = weborigin.Create(url)
	}
}
