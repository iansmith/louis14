// Package url completes a URL reference against a base URL. It sits at the
// bottom of louis14's import graph (no internal dependencies) so both
// `pkg/html` and `pkg/css` can call into it for parse-time URL resolution.
//
// The resolution is Chromium's, which Blink's KURL runs (url::ResolveRelative):
// the unexported functions below carry the names of the functions of
// Chromium's url/ they port. Every line is cited at Chrome 159,
// feb46ee808abee961e9321277b70b55697d3f8ad (feb46ee8), and is the same at
// the pin a9f50e522efa9005e6ec765a9a785c74f5c2c86b (a9f50e52) unless the
// pin's line is given too.
//
// louis14's own part is the base. Chromium resolves against a canonical URL;
// louis14's bases are as a document wrote them, and come in two kinds, which
// splitBase tells apart once:
//
//   - a WPT fixture directory (`"support"`, `"wpt-css3/filter-effects"`,
//     "" or "." for the top): no scheme and no leading slash, kept without
//     its trailing slash. It is a file path: the result stays relative,
//     keeps a ".." that leads above the top, and nothing in it is
//     percent-encoded. A result that would read as a URL has "./" in front
//     (doResolveRelativePath);
//   - any other base, a whole URL (`"https://example.com/styles/a.css"`,
//     `"/styles/a.css"`), whose path splitBase makes canonical, and which
//     is then cut at its last slash.
//
// Also louis14's: a fragment-only reference and an empty one are returned
// as they are (CompleteURL); a reference that begins with "/" keeps its
// spelling under a base without a scheme or a host (doResolveRelative); an
// absolute reference is returned as written and a host is copied, neither
// made canonical: KURL (kurl.go) is the canonicalizer of whole URLs, and
// CompleteURL does not go through it. Not ported: Windows
// drive letters and UNC paths, filesystem: URLs, the query's character
// encoding, and for the base CompleteURL is given, a string, the separate
// rules of a scheme that is not special (such a base is read as a special
// one). A KURL base of such a scheme is resolved by those rules, on its
// parsed parts (NewKURLWithBase, url_canon_relative.go).
//
// Import alias suggestion at use sites: `urlpkg "louis14/pkg/url"` to
// avoid colliding with the standard `net/url` import.
package url

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

// CompleteURL resolves a URL reference against a base URL, as Blink's
// Document::CompleteURL does with KURL(BaseURL(), url). Tabs and new lines
// are removed from the reference and the spaces around it trimmed first
// (DoResolveRelative, url/url_util.cc:327-332 @ feb46ee8; DoIsRelativeUrl,
// url/url_canon_relative.cc:113), then:
//
//   - an empty reference stays empty: callers read "" as no URL. KURL gives
//     the base, which pkg/css's RewriteURLs writes for a url() of only white
//     space;
//   - a fragment-only one ("#id") is returned as it is, naming the document
//     itself. Unlike KURL: this is CSS url()'s rule (CSSUrlData's is_local_,
//     core/css/css_url_data.cc:92 @ feb46ee8), kept here because every
//     caller looks such a reference up in the document;
//   - any other is resolved by doResolveRelative, which gives "" too for
//     one that nothing resolves.
//
// Under an empty or "." base, the top fixture directory, "./x" becomes "x"
// and not a URL: that directory has no path of its own to put in front, so
// the result stays relative to it, and the renderer's fetcher resolves it.
func CompleteURL(raw, base string) string {
	relative := trimReference(raw)
	if relative == "" || relative[0] == '#' {
		return relative
	}
	return doResolveRelative(splitBase(base), relative)
}

// baseURL is a base split into what relative resolution reads of it.
type baseURL struct {
	// scheme is the scheme in lower case with its ":", "" for none.
	scheme string
	// prefix is what a result has before its path: the scheme, the slashes
	// and the authority.
	prefix string
	// hasHost says prefix holds an authority, be it empty (file:///).
	hasHost bool
	// path begins with a slash. A URL's is canonical. A fixture directory's
	// is as written, under a root that stands for the top directory, and
	// ends with a slash.
	path string
	// query is the query with its "?", "" for none.
	query string
	// fixture says the base is a fixture directory, not a URL.
	fixture bool
	// hierarchical is false for a base only a bare fragment is relative
	// to: a scheme with an opaque path (about:blank, data:).
	hierarchical bool
}

// splitBase splits a base as louis14 keeps them (see the package comment).
// A URL is parsed as Chromium parses one: a file: URL by doParseFileURL,
// one with a special scheme or two slashes by doParseAfterSpecialScheme;
// one slash begins a path, and a scheme that is not special with no slash
// has an opaque path (DoResolveRelative, url/url_util.cc:334-345 @
// feb46ee8).
//
// Chromium's base is canonical (url/url_canon_relative.cc:34, :228-229 @
// feb46ee8), so a URL's path is made so here: its dot segments are gone
// before CopyToLastSlash cuts it, and one that ends in ".." names the
// directory above, not a file in this one. A fixture directory ends with a
// slash, which no cut moves, and its dots are resolved with the
// reference's, where the ones that lead above the top are counted.
func splitBase(base string) baseURL {
	if !IsAbsoluteURL(base) {
		dir := "/" + base
		if !strings.HasSuffix(dir, "/") {
			dir += "/"
		}
		return baseURL{path: dir, fixture: true, hierarchical: true}
	}
	n := schemeLength(base)
	b := baseURL{scheme: strings.ToLower(base[:n]), hierarchical: true}
	rest := base[n:]
	var fullPath string
	slashes := countConsecutiveSlashesOrBackslashes(rest)
	switch {
	case b.scheme == "file:":
		var host string
		host, fullPath = doParseFileURL(rest)
		b.prefix, b.hasHost = "file://"+host, true
	case isStandardScheme(b.scheme) || slashes >= 2:
		var authority string
		authority, fullPath = doParseAfterSpecialScheme(rest)
		b.prefix, b.hasHost = b.scheme+"//"+authority, true
	case slashes == 1:
		b.prefix, fullPath = b.scheme, rest
	default:
		return baseURL{scheme: b.scheme}
	}
	var path string
	path, b.query, _ = parsePath(fullPath)
	b.path = string(doPath(nil, path, canonSpecialURL))
	return b
}

// doResolveRelative resolves relative, a reference that is not empty,
// against base. Mirrors DoResolveRelative (url/url_util.cc:320-389 @
// feb46ee8), which fails for a reference nothing can resolve (:349-354):
// that one has no URL, "". Returned as written it would be read as a path
// in the top fixture directory. Chromium canonicalizes a reference that is
// an absolute URL (:386-388); louis14 returns it as written.
//
// So it does a reference that begins with "/" under a base that has no
// scheme and no host to give it: the loaders open such a URL as a path in
// the corpus, and do not decode a percent-encoded one. (A path relative to
// a root-relative base is percent-encoded all the same, as Chromium's is:
// so it was before this resolver, and so the loaders find its files.)
func doResolveRelative(base baseURL, relative string) string {
	if base.scheme == "" && !base.hasHost && relative[0] == '/' {
		return relative
	}
	component, isRelative, ok := doIsRelativeURL(base, relative)
	switch {
	case !ok:
		return ""
	case !isRelative:
		return relative
	}
	return doResolveRelativeURL(base, component)
}

// doRemoveURLWhitespace removes the tabs and new lines of a URL, other than
// those of a data: URL, which loses only the ones before its scheme.
// Mirrors DoRemoveUrlWhitespace (url/url_canon_etc.cc:32-92 @ feb46ee8,
// :31-97 @ a9f50e52; the data: URL at :68-81, :67-86).
func doRemoveURLWhitespace(input string) string {
	const removable = "\t\n\r"
	if !strings.ContainsAny(input, removable) {
		return input
	}
	const data = "data:"
	trimmed := strings.TrimLeft(input, removable)
	if len(trimmed) > len(data) && strings.EqualFold(trimmed[:len(data)], data) {
		return trimmed
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(removable, r) {
			return -1
		}
		return r
	}, input)
}

// trimURL trims the spaces and control characters around a URL. Mirrors
// TrimUrl (url/url_parse_internal.h:40-57 @ feb46ee8) with
// ShouldTrimFromUrl (:29-31).
func trimURL(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// trimReference returns a URL reference as it is read: without its tabs and
// new lines (doRemoveURLWhitespace) and the spaces around it (trimURL).
func trimReference(s string) string {
	return trimURL(doRemoveURLWhitespace(s))
}

// isSlashOrBackslash mirrors IsSlashOrBackslash
// (url/url_parse_internal.h:20-25 @ feb46ee8).
func isSlashOrBackslash(c byte) bool {
	return c == '/' || c == '\\'
}

// countConsecutiveSlashesOrBackslashes counts the slashes s begins with.
// Mirrors CountConsecutiveSlashesOrBackslashes
// (url/url_parse_internal.h:63-72 @ feb46ee8).
func countConsecutiveSlashesOrBackslashes(s string) int {
	n := 0
	for n < len(s) && isSlashOrBackslash(s[n]) {
		n++
	}
	return n
}

// isStandardScheme reports whether scheme, in lower case with its ":", is
// one of Chromium's standard schemes (url/url_util.cc:50-64 @ feb46ee8),
// filesystem: aside.
func isStandardScheme(scheme string) bool {
	switch scheme {
	case "https:", "http:", "file:", "ftp:", "wss:", "ws:":
		return true
	}
	return false
}

// doParseAfterSpecialScheme splits what follows a special scheme's ":" into
// the authority and the rest: any number of slashes, then the authority up
// to the next slash, "?" or "#". Mirrors DoParseAfterSpecialScheme
// (url/third_party/mozilla/url_parse.cc:320-348 @ feb46ee8).
func doParseAfterSpecialScheme(s string) (authority, fullPath string) {
	s = s[countConsecutiveSlashesOrBackslashes(s):]
	end := strings.IndexAny(s, `/\?#`)
	if end < 0 {
		end = len(s)
	}
	return s[:end], s[end:]
}

// doParseFileURL splits what follows "file:" into the host and the rest:
// exactly two slashes begin a host, which ends at the next slash; else the
// path begins at the last of the leading slashes. Mirrors DoParseFileUrl
// (url/url_parse_file.cc:108-185 @ feb46ee8, the lines that are not
// Windows') with DoParseUnc (:64-88).
func doParseFileURL(s string) (host, fullPath string) {
	slashes := countConsecutiveSlashesOrBackslashes(s)
	if slashes == 2 {
		s = s[slashes:]
		end := strings.IndexAny(s, `/\`)
		if end < 0 {
			end = len(s)
		}
		return s[:end], s[end:]
	}
	return "", s[max(slashes-1, 0):]
}

// parsePath splits a path with what follows it: the fragment begins at the
// first "#" and the query at the first "?" before it. Each keeps its
// delimiter, and is "" when there is none. Mirrors ParsePath
// (url/third_party/mozilla/url_parse.cc:229-279 @ feb46ee8).
func parsePath(s string) (path, query, ref string) {
	if i := strings.IndexByte(s, '#'); i >= 0 {
		s, ref = s[:i], s[i:]
	}
	if i := strings.IndexByte(s, '?'); i >= 0 {
		s, query = s[:i], s[i:]
	}
	return s, query, ref
}

// doIsRelativeURL reports whether url is relative to base, and returns the
// part of it to resolve: all of it, or what follows the scheme when that is
// base's own, a standard one, with no slash or one after it. Mirrors
// DoIsRelativeUrl (url/url_canon_relative.cc:104-222 @ feb46ee8). A url
// with a scheme is an absolute URL otherwise (:186-190, :221). ok is false
// where Chromium fails: nothing is relative to a base that is no hierarchy
// (:115-119, :153-156, and :169-172 for what is before a ":" but is no
// scheme), but for a bare fragment, which any base that has a scheme takes
// (:150-152, :166-168; DoResolveRelativeUrl fails without one, :554-562).
func doIsRelativeURL(base baseURL, url string) (component string, isRelative, ok bool) {
	n := schemeLength(url)
	if n == 0 {
		ok = base.hierarchical || (strings.HasPrefix(url, "#") && base.scheme != "")
		return url, ok, ok
	}
	if !isStandardScheme(base.scheme) || !strings.EqualFold(url[:n], base.scheme) {
		return "", false, true
	}
	if countConsecutiveSlashesOrBackslashes(url[n:]) >= 2 {
		return "", false, true
	}
	return url[n:], true, true
}

// doResolveRelativeURL resolves relative, which doIsRelativeURL found
// relative to base. Mirrors DoResolveRelativeUrl
// (url/url_canon_relative.cc:539-625 @ feb46ee8, the lines that are not
// Windows'); an empty relative gives the base without its fragment
// (:565-572) by doResolveRelativePath.
func doResolveRelativeURL(base baseURL, relative string) string {
	if countConsecutiveSlashesOrBackslashes(relative) >= 2 {
		if base.scheme == "file:" {
			return doResolveAbsoluteFile(relative)
		}
		return doResolveRelativeHost(base, relative)
	}
	return doResolveRelativePath(base, relative)
}

// doResolveRelativeHost resolves relative, which begins with two slashes:
// it keeps base's scheme alone. Mirrors DoResolveRelativeHost
// (url/url_canon_relative.cc:478-521 @ feb46ee8).
func doResolveRelativeHost(base baseURL, relative string) string {
	authority, fullPath := doParseAfterSpecialScheme(relative)
	return canonicalizeAfterAuthority(base.scheme+"//"+authority, fullPath)
}

// doResolveAbsoluteFile resolves relative, which begins with two slashes,
// against a file: base: it is a file: URL without its scheme. Mirrors
// DoResolveAbsoluteFile (url/url_canon_relative.cc:526-535 @ feb46ee8),
// which writes "file://" (DoCanonicalizeFileUrl,
// url/url_canon_fileurl.cc:139).
func doResolveAbsoluteFile(relative string) string {
	host, fullPath := doParseFileURL(relative)
	return canonicalizeAfterAuthority("file://"+host, fullPath)
}

// canonicalizeAfterAuthority returns prefix, which ends with an authority,
// followed by the canonical form of the path, query and fragment in
// fullPath.
func canonicalizeAfterAuthority(prefix, fullPath string) string {
	path, query, ref := parsePath(fullPath)
	out := doPath([]byte(prefix), path, canonSpecialURL)
	return string(appendQueryAndRef(out, query, ref))
}

// doResolveRelativePath resolves relative, a path with a query and a
// fragment, any of them absent. Mirrors DoResolveRelativePath
// (url/url_canon_relative.cc:317-472 @ feb46ee8):
//
//   - a path that begins with a slash replaces base's (:387-393);
//   - any other is appended to base's, cut at its last slash (:400-413);
//   - without a path base's stays, and without a query too base's query
//     (:444-466).
//
// A fixture directory's path is not canonical as a URL's is (splitBase), so
// it is canonicalized here along with relative's.
//
// A fixture directory (see the package comment) is a path under a root that
// stands for the top directory: the result is the path below that root,
// "../" before it for each ".." that led above, and the query and fragment
// as written. "./" goes before a result that would not read as a path in
// the directory: the empty one, the top itself; one whose first segment is
// empty, which begins with a slash; and one whose first segment looks like
// a scheme. Chromium keeps both segments (http://h/dir//x.png,
// http://h/dir/a:b.png). A path that begins with a backslash leaves the
// fixture directory, and is a URL (one that begins with a slash is
// doResolveRelative's).
func doResolveRelativePath(base baseURL, relative string) string {
	path, query, ref := parsePath(relative)
	fixture := base.fixture
	switch {
	case path == "":
		path = base.path
		if query == "" {
			query = base.query
		}
	case isSlashOrBackslash(path[0]):
		fixture = false
	default:
		path = copyToLastSlash(base.path) + path
	}
	out := []byte(base.prefix)
	pathBegin := len(out)
	out, above := doPartialPathInternal(out, pathBegin, path, canonSpecialURL, fixture)
	if fixture {
		dir := strings.Repeat("../", above) + string(out[pathBegin+1:])
		if dir == "" || IsAbsoluteURL(dir) {
			dir = "./" + dir
		}
		return dir + query + ref
	}
	// "/." goes before a path that would read as a host (:418-432).
	if !base.hasHost {
		out, _ = insertSlashDot(out, pathBegin)
	}
	return string(appendQueryAndRef(out, query, ref))
}

// copyToLastSlash returns path up to and including its last slash, "" when
// it has none. Mirrors CopyToLastSlash (url/url_canon_relative.cc:230-248 @
// feb46ee8).
func copyToLastSlash(path string) string {
	return path[:strings.LastIndexAny(path, `/\`)+1]
}

// doPath appends the canonical form of a whole path to out, with a slash in
// front when it has none. An empty one is "/" in a special URL and stays
// empty in any other, where a backslash is no slash either
// (kNonSpecialLeadingSlashHandling is on, url/url_features.cc:35 @ feb46ee8).
// Mirrors DoPath (url/url_canon_path.cc:319-367 @ feb46ee8).
func doPath(out []byte, path string, mode canonMode) []byte {
	pathBegin := len(out)
	special := mode != canonNonSpecialURL
	if path == "" {
		if special {
			out = append(out, '/')
		}
		return out
	}
	if path[0] != '/' && !(special && path[0] == '\\') {
		out = append(out, '/')
	}
	out, _ = doPartialPathInternal(out, pathBegin, path, mode, false)
	return out
}

// doPartialPathInternal appends the canonical form of path to out, whose
// path begins at pathBegin. Mirrors DoPartialPathInternal
// (url/url_canon_path.cc:181-300 @ feb46ee8):
//
//   - a single-dot segment is skipped and a double-dot one takes the
//     segment before it away, "%2e" being a dot in either (:211-248); any
//     other dot is copied, "%2e" as written (:226-235, :249-258;
//     kPreservePercentEncodedDotInPath is on, url/url_features.cc:45-46);
//   - a backslash is a slash in a special URL, and itself in any other
//     (:260-272);
//   - a "%" is copied, whether or not it escapes anything (:273-288);
//   - the characters of kPathCharLookup's ESCAPE (:54-79) are
//     percent-encoded, a byte at a time (:289-291).
//
// No empty segment is dropped. A fixture directory's path (fixture) is a
// file path, which louis14 leaves as written but for the dots and the
// backslashes; above counts its double-dot segments that had no segment to
// take, the output being at its root.
func doPartialPathInternal(out []byte, pathBegin int, path string, mode canonMode, fixture bool) (canonical []byte, above int) {
	for i := 0; i < len(path); i++ {
		if dotLen := isDot(path[i:]); dotLen > 0 {
			disposition, consumed := notADirectory, 0
			if len(out) > pathBegin && out[len(out)-1] == '/' {
				disposition, consumed = classifyAfterDot(path[i+dotLen:])
			}
			switch disposition {
			case notADirectory:
				out = append(out, path[i:i+dotLen]...)
			case directoryCur:
			case directoryUp:
				if len(out)-1 == pathBegin {
					above++
				}
				out = backUpToPreviousSlash(out, pathBegin)
			}
			i += dotLen + consumed - 1
			continue
		}
		switch c := path[i]; {
		case c == '\\' && mode != canonNonSpecialURL:
			out = append(out, '/')
		case !fixture && shouldEscapeInPath(c):
			out = appendEscapedChar(out, c)
		default:
			out = append(out, c)
		}
	}
	return out, above
}

// isDot returns the length of the dot s begins with: 1 for ".", 3 for
// "%2e" in either case, 0 for none. Mirrors IsDot
// (url/url_canon_internal.h:219-229 @ feb46ee8).
func isDot(s string) int {
	switch {
	case strings.HasPrefix(s, "."):
		return 1
	case len(s) >= 3 && strings.EqualFold(s[:3], "%2e"):
		return 3
	}
	return 0
}

// dotDisposition says what a dot after a slash is. Mirrors DotDisposition
// (url/url_canon_path.cc:82-92 @ feb46ee8).
type dotDisposition int

const (
	// notADirectory: the dot begins a name.
	notADirectory dotDisposition = iota
	// directoryCur: a single-dot segment.
	directoryCur
	// directoryUp: a double-dot segment.
	directoryUp
)

// classifyAfterDot classifies a dot that follows a slash by s, what comes
// after it, and returns how much of s belongs to the dot segment: a second
// dot and the slash that ends the segment. Mirrors ClassifyAfterDot
// (url/url_canon_path.cc:105-136 @ feb46ee8).
func classifyAfterDot(s string) (disposition dotDisposition, consumed int) {
	if s == "" {
		return directoryCur, 0
	}
	if isSlashOrBackslash(s[0]) {
		return directoryCur, 1
	}
	if secondDotLen := isDot(s); secondDotLen > 0 {
		switch afterSecondDot := s[secondDotLen:]; {
		case afterSecondDot == "":
			return directoryUp, secondDotLen
		case isSlashOrBackslash(afterSecondDot[0]):
			return directoryUp, secondDotLen + 1
		}
	}
	return notADirectory, 0
}

// backUpToPreviousSlash takes the last segment of out, which ends with a
// slash, away, and nothing at the first slash, at pathBegin. Mirrors
// BackUpToPreviousSlash (url/url_canon_path.cc:151-167 @ feb46ee8).
func backUpToPreviousSlash(out []byte, pathBegin int) []byte {
	last := len(out) - 1
	if last == pathBegin {
		return out
	}
	return out[:pathBegin+bytes.LastIndexByte(out[pathBegin:last], '/')+1]
}

// shouldEscapeInPath reports whether c is percent-encoded in a path:
// kPathCharLookup's ESCAPE (url/url_canon_path.cc:54-79 @ feb46ee8), without
// the "%" and the backslash that doPartialPathInternal handles itself.
func shouldEscapeInPath(c byte) bool {
	return c <= ' ' || c >= 0x7f || strings.IndexByte("\"#<>?^`{|}", c) >= 0
}

// shouldEscapeInQuery reports whether c is percent-encoded in a query: it
// is no query character (IsQueryChar, url/url_canon_internal.h:178-180 @
// feb46ee8, of kSharedCharTypeTable, :64).
func shouldEscapeInQuery(c byte) bool {
	return c <= ' ' || c >= 0x7f || strings.IndexByte("\"#'<>", c) >= 0
}

// shouldEscapeInFragment reports whether c is percent-encoded in a
// fragment. Mirrors kShouldEscapeCharInFragment (url/url_canon_etc.cc:268-298
// @ feb46ee8, :273-303 @ a9f50e52).
func shouldEscapeInFragment(c byte) bool {
	return c <= ' ' || c >= 0x7f || strings.IndexByte("\"<>`", c) >= 0
}

// appendQueryAndRef appends the canonical form of query and ref, each with
// its delimiter or empty. Mirrors DoCanonicalizeQuery
// (url/url_canon_query.cc:102-119 @ feb46ee8) and DoCanonicalizeRef
// (url/url_canon_etc.cc:302-330 @ feb46ee8, :307-335 @ a9f50e52). Neither
// set holds its own delimiter, so that is copied.
func appendQueryAndRef(out []byte, query, ref string) []byte {
	out = appendStringOfType(out, query, shouldEscapeInQuery)
	return appendStringOfType(out, ref, shouldEscapeInFragment)
}

// appendStringOfType appends s with the ASCII characters shouldEscape names
// percent-encoded, and every other character as its UTF-8 bytes
// percent-encoded, U+FFFD standing for a sequence that is not UTF-8. Mirrors
// the loop of DoAppendStringOfType (url/url_canon_internal.cc:88-100 @
// feb46ee8), which DoCanonicalizeRef has too.
func appendStringOfType(out []byte, s string, shouldEscape func(byte) bool) []byte {
	// Ranging over a string gives U+FFFD for each byte that is not UTF-8.
	for _, r := range s {
		switch {
		case r >= utf8.RuneSelf:
			for _, b := range utf8.AppendRune(nil, r) {
				out = appendEscapedChar(out, b)
			}
		case shouldEscape(byte(r)):
			out = appendEscapedChar(out, byte(r))
		default:
			out = append(out, byte(r))
		}
	}
	return out
}

// appendEscapedChar appends c percent-encoded. Mirrors AppendEscapedChar
// (url/url_canon_internal.h:243-249 @ feb46ee8).
func appendEscapedChar(out []byte, c byte) []byte {
	const hex = "0123456789ABCDEF"
	return append(out, '%', hex[c>>4], hex[c&0xf])
}

// URLDir returns the directory portion of a URL, a base that CompleteURL
// reads back as the URL's own. Trailing-slash convention differs by regime:
// a fixture path gives its directory as ResolveBaseDir does (no trailing
// slash, "." for the top directory); an absolute URL retains the trailing
// slash. Nothing is relative to a URL with an opaque path, so nothing is to
// its directory, and it is returned whole. uri is read as CompleteURL reads a
// reference (trimReference).
//
//	URLDir("support/main.css")                = "support"
//	URLDir("main.css")                        = "."
//	URLDir("https://cdn.example.com/x/y.css") = "https://cdn.example.com/x/"
//	URLDir("/styles/main.css")                = "/styles/"
//	URLDir("https://example.com/main.css")    = "https://example.com/"
//	URLDir("data:text/css,x")                 = "data:text/css,x"
//	URLDir("")                                = ""
func URLDir(uri string) string {
	uri = trimReference(uri)
	if uri == "" {
		return ""
	}
	if !IsAbsoluteURL(uri) {
		if dir := ResolveBaseDir(uri, ""); dir != "" {
			return dir
		}
		return "."
	}
	if dir := CompleteURL(".", uri); dir != "" {
		return dir
	}
	return uri
}

// IsAbsoluteURL reports whether s is an absolute URL form that must not
// be base-joined: one with a scheme, a scheme-relative one ("//foo") or a
// root-relative one ("/foo").
func IsAbsoluteURL(s string) bool {
	return strings.HasPrefix(s, "/") || schemeLength(s) > 0
}

// schemeLength returns the length of the scheme s starts with, its ":"
// included, and 0 when it starts with none: what is before the first ":"
// (DoExtractScheme, url/third_party/mozilla/url_parse.cc:282-300 @
// feb46ee8) is a letter, then letters, digits, "+", "-" or "."
// (IsValidScheme, url/url_canon_relative.cc:69-100).
func schemeLength(s string) int {
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z':
		case i > 0 && ('0' <= c && c <= '9' || c == '+' || c == '-' || c == '.'):
		case c == ':' && i > 0:
			return i + 1
		default:
			return 0
		}
	}
	return 0
}

// ResolveBaseDir returns the base that the resource at href gives the URLs
// in it, href being relative to base: what CompleteURL takes for those. An
// absolute or root-relative result is the whole URL, whose path CompleteURL
// cuts at its last slash. A relative one is the directory of the resolved
// path, "" for the top, without its slash (a directory whose last segment
// is empty keeps a slash for that segment); href's query and fragment are
// no part of it. An href without a path, or one that nothing resolves,
// leaves base as it is.
func ResolveBaseDir(href, base string) string {
	href = trimReference(href)
	if !IsAbsoluteURL(href) {
		href, _, _ = parsePath(href)
	}
	resolved := CompleteURL(href, base)
	switch {
	case resolved == "":
		// No path in href, or nothing resolves it.
		return base
	case IsAbsoluteURL(resolved):
		return resolved
	}
	// A path ending in a file name names its directory; one ending in "/"
	// is a directory itself.
	dir := resolved[:max(strings.LastIndex(resolved, "/"), 0)]
	switch {
	case dir == ".":
		return ""
	case strings.HasSuffix(dir, "/"):
		return dir + "/"
	}
	return dir
}
