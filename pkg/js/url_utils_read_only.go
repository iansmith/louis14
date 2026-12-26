package js

import (
	"strconv"

	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
)

// The getters that URL and Location share: the static members of Blink's
// UrlUtilsReadOnly (core/url/url_utils_read_only.h:46-76 and
// url_utils_read_only.cc:43-74 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// DOMURLUtilsReadOnly, core/url/dom_url_utils_read_only.cc:41-68 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, the same code under the older
// name).

// urlUtilsReadOnlyAttribute is one attribute of UrlUtilsReadOnly, read off a
// URL.
type urlUtilsReadOnlyAttribute struct {
	name string
	get  func(url urlpkg.KURL) string
}

// urlUtilsReadOnlyAttributes are the attributes after href, in the order of
// url.idl.
var urlUtilsReadOnlyAttributes = []urlUtilsReadOnlyAttribute{
	{"origin", urlOrigin},
	{"protocol", func(url urlpkg.KURL) string { return url.Protocol() + ":" }},
	{"username", urlpkg.KURL.User},
	{"password", urlpkg.KURL.Pass},
	{"host", urlHost},
	{"hostname", urlpkg.KURL.Host},
	{"port", urlPort},
	{"pathname", urlpkg.KURL.GetPath},
	{"search", urlpkg.KURL.QueryWithLeadingQuestionMark},
	{"hash", urlpkg.KURL.FragmentIdentifierWithLeadingNumberSign},
}

// urlOrigin mirrors UrlUtilsReadOnly::origin (url_utils_read_only.cc:43 @
// feb46ee8, dom_url_utils_read_only.cc:41 @ a9f50e52).
func urlOrigin(url urlpkg.KURL) string {
	if url.IsNull() {
		return ""
	}
	return weborigin.Create(url.GetString()).ToString()
}

// urlHost mirrors UrlUtilsReadOnly::host (url_utils_read_only.cc:50 @
// feb46ee8, dom_url_utils_read_only.cc:47 @ a9f50e52). A canonical URL has
// no port that is its scheme's default (IsDefaultPortForProtocol,
// platform/weborigin/known_ports.cc:48 at both), so the port it has is one
// to show.
func urlHost(url urlpkg.KURL) string {
	if !url.HasPort() {
		return url.Host()
	}
	return url.Host() + ":" + urlPort(url)
}

// urlPort mirrors UrlUtilsReadOnly::port (url_utils_read_only.cc:60 @
// feb46ee8, dom_url_utils_read_only.cc:55 @ a9f50e52).
func urlPort(url urlpkg.KURL) string {
	if url.HasPort() {
		return strconv.Itoa(int(url.Port()))
	}
	return ""
}
