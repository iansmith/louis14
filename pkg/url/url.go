// Package url provides URL composition primitives that mirror Blink's
// `platform/weborigin/kurl.{h,cc}` @ chromium-main
// d4ecdfed88f962439247c2ad36b8fe47805b1520. It sits at the bottom of
// louis14's import graph (no internal dependencies) so both `pkg/html`
// and `pkg/css` can call into it for parse-time URL resolution.
//
// Two flavors of base URL coexist in louis14: filesystem-relative WPT
// fixtures (`"support"`, `"wpt-css3/filter-effects"`), which are directories
// kept without their trailing slash, and fully-qualified URLs
// (`"https://example.com/styles/"`). resolveRelativePath joins the first in
// URL space; net/url resolves the second, and treats the first as opaque-
// path URLs. We dispatch on `IsAbsoluteURL(base)` to use the right primitive
// for each; a reference net/url rejects is joined to the second in URL space
// too (completeUnparsedReference).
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
//   - Absolute base + relative ref: net/url.ResolveReference (RFC 3986),
//     or completeUnparsedReference for a ref net/url rejects.
//   - Relative base + relative ref: resolveRelativePath. An empty or "."
//     base is the top directory, so the result stays relative to it (the
//     renderer's fetcher resolves it).
func CompleteURL(raw, base string) string {
	if raw == "" || raw[0] == '#' {
		return raw
	}
	if IsAbsoluteURL(raw) {
		return raw
	}
	if IsAbsoluteURL(base) {
		if baseURL, err := url.Parse(base); err == nil {
			if refURL, err := url.Parse(raw); err == nil {
				return baseURL.ResolveReference(refURL).String()
			}
			return completeUnparsedReference(baseURL, raw)
		}
	}
	return resolveRelativePath(base, raw)
}

// completeUnparsedReference completes ref, a relative reference that net/url
// rejects, against the absolute base: its path is joined to the directory of
// base's, and stays below the root. Such is a "%" that escapes nothing, which
// KURL passes through as it is (DoPartialPathInternal, url/
// url_canon_path.cc:281-288, the same lines @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), or a first segment with a colon
// that ends no scheme (hasScheme).
func completeUnparsedReference(base *url.URL, ref string) string {
	origin := url.URL{Scheme: base.Scheme, User: base.User, Host: base.Host}
	if ref[0] == '?' {
		// No path: base's own stays whole.
		return origin.String() + base.EscapedPath() + ref
	}
	dir, _ := path.Split(base.EscapedPath())
	resolved := resolveRelativePath(strings.TrimPrefix(dir, "/"), ref)
	for strings.HasPrefix(resolved, "../") {
		resolved = resolved[len("../"):]
	}
	return origin.String() + "/" + strings.TrimPrefix(resolved, "./")
}

// resolveRelativePath resolves the relative reference ref against the
// relative directory dir, "" or "." for the top, by the URL Standard's path
// state (https://url.spec.whatwg.org/#path-state), as KURL canonicalizes a
// path (DoPartialPathInternal, url/url_canon_path.cc:181, dots at :211-245,
// the same lines @ feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//   - the path ends at the first "?" or "#", which the rest follows as it is;
//   - a single-dot segment is skipped, a double-dot one takes the segment
//     before it away, and "%2e" is a dot in either;
//   - a last segment that is one of those, or empty, names a directory, so
//     the result ends in "/";
//   - no other empty segment is dropped.
//
// A double-dot segment with none before it stays, since a relative directory
// has directories above it; and the top directory is spelled "./".
func resolveRelativePath(dir, ref string) string {
	rest := ""
	if i := strings.IndexAny(ref, "?#"); i >= 0 {
		ref, rest = ref[:i], ref[i:]
	}
	segments := strings.Split(ref, "/")
	if dir != "" {
		segments = append(strings.Split(strings.TrimSuffix(dir, "/"), "/"), segments...)
	}
	// The last segment names a directory when it is empty or dots.
	last := segments[len(segments)-1]
	directory := last == "" || dotPathSegment(last) != ""
	if last == "" {
		segments = segments[:len(segments)-1]
	}
	resolved := segments[:0]
	for _, segment := range segments {
		switch dotPathSegment(segment) {
		case ".":
		case "..":
			if len(resolved) > 0 && resolved[len(resolved)-1] != ".." {
				resolved = resolved[:len(resolved)-1]
			} else {
				resolved = append(resolved, "..")
			}
		default:
			resolved = append(resolved, segment)
		}
	}
	if len(resolved) == 0 {
		resolved = append(resolved, ".")
	}
	joined := strings.Join(resolved, "/")
	if directory {
		joined += "/"
	}
	return joined + rest
}

// dotPathSegment returns "." for a single-dot path segment, ".." for a
// double-dot one and "" for any other, "%2e" in any case being a dot
// (https://url.spec.whatwg.org/#single-dot-path-segment; ClassifyAfterDot,
// url/url_canon_path.cc:105, the same line at both SHAs above).
func dotPathSegment(segment string) string {
	if len(segment) > len("%2e%2e") {
		return ""
	}
	switch dots := strings.ReplaceAll(strings.ToLower(segment), "%2e", "."); dots {
	case ".", "..":
		return dots
	}
	return ""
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
// resolution reads. A relative one is the directory of the resolved path, ""
// for the top, without its slash; href's query and fragment are no part of
// it.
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
	// A path ending in a file name names its directory; one ending in "/"
	// is a directory itself.
	resolved := resolveRelativePath(base, href)
	dir := resolved[:max(strings.LastIndex(resolved, "/"), 0)]
	if dir == "." {
		return ""
	}
	return dir
}
