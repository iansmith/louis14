// Package url provides URL composition primitives that mirror Blink's
// `platform/weborigin/kurl.{h,cc}` @ chromium-main
// d4ecdfed88f962439247c2ad36b8fe47805b1520. It sits at the bottom of
// louis14's import graph (no internal dependencies) so both `pkg/html`
// and `pkg/css` can call into it for parse-time URL resolution.
//
// Two flavors of base URL coexist in louis14: filesystem-relative WPT
// fixtures (`"support"`, `"wpt-css3/filter-effects"`) and fully-qualified
// URLs (`"https://example.com/styles/"`). path.Join handles the first
// correctly but mangles the second by collapsing `https://` to `https:/`.
// net/url handles the second correctly but treats the first as opaque-
// path URLs whose ResolveReference semantics don't match path.Join. We
// dispatch on `IsAbsoluteURL(base)` to use the right primitive for each.
//
// Import alias suggestion at use sites: `urlpkg "louis14/pkg/url"` to
// avoid colliding with the standard `net/url` import.
package url

import (
	"net/url"
	"path"
	"strings"
)

// CompleteURL resolves a relative URL reference against a base URL.
// Mirrors Blink's KURL(BaseURL(), url) resolution at kurl.cc::Init.
//
//   - Absolute ref (scheme:, //, /): returned unchanged.
//   - Fragment-only ref ("#id"): returned unchanged, naming the document
//     itself. Unlike KURL: this is CSS url()'s rule (CSSUrlData's is_local_,
//     core/css/css_url_data.cc:92 @
//     feb46ee808abee961e9321277b70b55697d3f8ad), kept here because every
//     caller looks such a reference up in the document.
//   - Empty / "." base with relative ref: ref returned unchanged
//     (top-level filesystem documents leave URLs relative; the renderer's
//     fetcher resolves them).
//   - Absolute base + relative ref: net/url.ResolveReference (RFC 3986).
//   - Relative base + relative ref: path.Join (filesystem-WPT fixtures).
func CompleteURL(raw, base string) string {
	if raw == "" || raw[0] == '#' {
		return raw
	}
	if IsAbsoluteURL(raw) {
		return raw
	}
	if base == "" || base == "." {
		return raw
	}
	if !IsAbsoluteURL(base) {
		return path.Join(base, raw)
	}
	baseURL, errB := url.Parse(base)
	refURL, errR := url.Parse(raw)
	if errB != nil || errR != nil {
		return path.Join(base, raw)
	}
	return baseURL.ResolveReference(refURL).String()
}

// URLDir returns the directory portion of a URL. Mirrors taking `path.Dir`
// on a filesystem path but preserves scheme + authority on absolute URLs
// (path.Dir collapses `https://` to `https:/`). Trailing-slash convention
// differs by regime: relative paths follow path.Dir (no trailing slash);
// absolute URLs retain the trailing slash so the result can be fed back
// into CompleteURL for per-segment composition.
//
//	URLDir("support/main.css")                = "support"
//	URLDir("https://cdn.example.com/x/y.css") = "https://cdn.example.com/x/"
//	URLDir("/styles/main.css")                = "/styles/"
//	URLDir("https://example.com/main.css")    = "https://example.com/"
//	URLDir("")                                = ""
func URLDir(uri string) string {
	if uri == "" {
		return ""
	}
	if !IsAbsoluteURL(uri) {
		return path.Dir(uri)
	}
	u, err := url.Parse(uri)
	if err != nil {
		return path.Dir(uri)
	}
	if i := strings.LastIndex(u.Path, "/"); i >= 0 {
		u.Path = u.Path[:i+1]
	}
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

// IsAbsoluteURL reports whether s is an absolute URL form that must not
// be base-joined: one with a scheme, a scheme-relative one ("//foo") or a
// root-relative one ("/foo").
func IsAbsoluteURL(s string) bool {
	return strings.HasPrefix(s, "/") || hasScheme(s)
}

// hasScheme reports whether s starts with a URL scheme and its ":"
// (RFC 3986 §3.1: a letter, then letters, digits, "+", "-" or ".").
func hasScheme(s string) bool {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z':
		case i > 0 && ('0' <= c && c <= '9' || c == '+' || c == '-' || c == '.'):
		default:
			return c == ':' && i > 0
		}
	}
	return false
}

// ResolveBaseDir returns the base that the resource at href gives the URLs
// in it, href being relative to base: what CompleteURL takes for those. An
// absolute or root-relative result is the whole URL, whose directory RFC 3986
// resolution reads. A relative one is the directory, "" for the top, which
// path.Join needs: it is taken before the join drops the trailing slash, and
// href's query and fragment are no part of it.
func ResolveBaseDir(href, base string) string {
	if !IsAbsoluteURL(href) {
		if i := strings.IndexAny(href, "?#"); i >= 0 {
			href = href[:i]
		}
		if href == "" {
			return base
		}
	}
	if IsAbsoluteURL(href) || IsAbsoluteURL(base) {
		return CompleteURL(href, base)
	}
	dir := path.Join(base, href)
	// An href ending in a file name names its directory; one ending in "/",
	// "." or ".." is a directory itself.
	if last := href[strings.LastIndex(href, "/")+1:]; last != "" && last != "." && last != ".." {
		dir = path.Dir(dir)
	}
	if dir == "." {
		return ""
	}
	return dir
}
