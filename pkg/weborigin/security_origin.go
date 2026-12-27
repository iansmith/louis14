// Package weborigin mirrors Blink's platform/weborigin: the origin of a URL
// and the same-origin comparison. Lines are cited at Chrome 159,
// feb46ee808abee961e9321277b70b55697d3f8ad (feb46ee8), and at the pin
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b (a9f50e52).
package weborigin

import (
	"strconv"
	"sync/atomic"

	urlpkg "louis14/pkg/url"
)

// SecurityOrigin is the origin of a document or a resource
// (platform/weborigin/security_origin.h:61 @ feb46ee8, :60 @ a9f50e52): a
// scheme, host and port, or an opaque origin. The zero value is an origin that
// is not known, such as that of a page rendered from a string; Blink has no
// such document.
//
// An opaque origin equals itself and its copies only, not another made for the
// same URL. So a document keeps the one it got: the srcdoc and about:blank
// documents in it share it.
type SecurityOrigin struct {
	protocol string
	// host is canonical, as KURL::Host has it: in lower case, an IPv6
	// address with its brackets.
	host string
	// port is the effective port: the scheme's default when a URL has none.
	port uint16
	// nonceIfOpaque tells opaque origins apart: 0 is none
	// (nonce_if_opaque_, security_origin.h:484 @ feb46ee8).
	nonceIfOpaque uint64
}

// lastNonce is the nonce of the opaque origin made last.
var lastNonce atomic.Uint64

// createUniqueOpaque returns an opaque origin that no other equals. Mirrors
// SecurityOrigin::CreateUniqueOpaque (security_origin.cc:256 @ feb46ee8).
func createUniqueOpaque() SecurityOrigin { return SecurityOrigin{nonceIfOpaque: lastNonce.Add(1)} }

// defaultPortForProtocol returns the default port of a scheme whose URLs
// have a host, and 0 for any other. Mirrors DefaultPortForProtocol
// (platform/weborigin/known_ports.cc:65 @ feb46ee8 and a9f50e52), whose
// ports are those the URL canonicalizer knows.
func defaultPortForProtocol(protocol string) uint16 {
	if port := urlpkg.DefaultPortForScheme(protocol); port > 0 {
		return uint16(port)
	}
	return 0
}

// Create returns the origin of the URL the text url is: SecurityOrigin::
// Create takes a KURL (security_origin.cc:252 @ feb46ee8 and a9f50e52), the
// canonical form of the text, so the origin's host is the canonical one.
//
// Louis14's own: a data: URL is not made canonical first. Its origin is
// opaque whether or not it is a valid URL (shouldTreatAsOpaqueOrigin), it
// may hold megabytes, and an origin is asked for with every request.
func Create(url string) SecurityOrigin {
	if urlpkg.ProtocolIs(url, "data") {
		return createUniqueOpaque()
	}
	return CreateFromKURL(urlpkg.NewKURL(url))
}

// CreateFromKURL returns the origin of url. Mirrors SecurityOrigin::Create
// → CreateWithReferenceOrigin with no reference origin (security_origin.cc:
// 252, :225 @ feb46ee8 and a9f50e52): an opaque origin for a URL
// shouldTreatAsOpaqueOrigin names, about:blank among them, else the origin
// of the URL, or of the one inside a blob: URL (CreateInternal, :151). The
// host is the canonical one the KURL holds, and the port the URL's, or
// without one the scheme's default; a file: URL's origin has neither
// (url::SchemeHostPort::ShouldDiscardHostAndPort).
func CreateFromKURL(url urlpkg.KURL) SecurityOrigin {
	if shouldTreatAsOpaqueOrigin(url) {
		return createUniqueOpaque()
	}
	if shouldUseInnerURL(url) {
		url = extractInnerURL(url)
	}
	if url.ProtocolIs("file") {
		return SecurityOrigin{protocol: url.Protocol()}
	}
	origin := SecurityOrigin{protocol: url.Protocol(), host: url.Host(), port: defaultPortForProtocol(url.Protocol())}
	if url.HasPort() {
		origin.port = url.Port()
	}
	return origin
}

// shouldTreatAsOpaqueOrigin mirrors ShouldTreatAsOpaqueOrigin
// (security_origin.cc:104 @ feb46ee8 and a9f50e52): a URL that is not
// valid, a blob: URL whose inner URL is not valid or is itself wrapped, and
// a URL whose scheme is not standard (data:, about:, javascript: and every
// scheme that is not registered; of the standard ones none is a no-access
// scheme).
func shouldTreatAsOpaqueOrigin(url urlpkg.KURL) bool {
	if !url.IsValid() {
		return true
	}
	if shouldUseInnerURL(url) {
		url = extractInnerURL(url)
		if !url.IsValid() || shouldUseInnerURL(url) {
			return true
		}
	}
	return !url.IsStandard()
}

// shouldUseInnerURL mirrors SecurityOrigin::ShouldUseInnerURL
// (security_origin.cc:77 @ feb46ee8 and a9f50e52) for blob:; louis14 has no
// filesystem: URLs.
func shouldUseInnerURL(url urlpkg.KURL) bool { return url.ProtocolIs("blob") }

// extractInnerURL mirrors SecurityOrigin::ExtractInnerURL
// (security_origin.cc:91 @ feb46ee8 and a9f50e52): the URL the path of a
// blob: URL is.
func extractInnerURL(url urlpkg.KURL) urlpkg.KURL { return urlpkg.NewKURL(url.GetPath()) }

// IsZero reports whether the origin is not known.
func (o SecurityOrigin) IsZero() bool { return o == SecurityOrigin{} }

// Protocol returns the origin's scheme without its colon, "" for an opaque
// origin and for one that is not known (SecurityOrigin::Protocol).
func (o SecurityOrigin) Protocol() string { return o.protocol }

// IsSameOriginWith reports whether both origins are known and are one opaque
// origin, or have the same scheme, host and port
// (SecurityOrigin::IsSameOriginWith, security_origin.cc:592 @ feb46ee8, :587
// @ a9f50e52).
func (o SecurityOrigin) IsSameOriginWith(other SecurityOrigin) bool {
	return o == other && !o.IsZero()
}

// ToString is the origin's serialization: "null" for an opaque one, and no
// port when it is the scheme's default (SecurityOrigin::ToString,
// security_origin.cc:527 @ feb46ee8, :522 @ a9f50e52; BuildRawString, :554,
// :549).
func (o SecurityOrigin) ToString() string {
	if o.nonceIfOpaque != 0 {
		return "null"
	}
	s := o.protocol + "://" + o.host
	if o.port != defaultPortForProtocol(o.protocol) {
		s += ":" + strconv.Itoa(int(o.port))
	}
	return s
}
