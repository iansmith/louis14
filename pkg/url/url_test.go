package url

import "testing"

// TestCompleteURL covers the kinds of base and of reference:
//   - empty / "." base: the top fixture directory
//   - relative base: a fixture directory (filesystem-WPT fixtures)
//   - a root-relative base and a base with a scheme: a whole URL
//   - an absolute reference, a fragment-only one and an empty one
func TestCompleteURL(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		base string
		want string
	}{
		// Passthrough cases.
		{"empty-raw", "", "support", ""},
		{"empty-base", "foo.svg", "", "foo.svg"},
		{"dot-base", "foo.svg", ".", "foo.svg"},

		// A reference with a scheme, in any case, is absolute.
		{"uppercase-scheme", "HTTP://example.com/a.png", "support", "HTTP://example.com/a.png"},
		{"about", "about:blank", "support", "about:blank"},
		{"blob", "blob:abc", "support", "blob:abc"},
		{"colon-after-slash", "a/b:c.png", "support", "support/a/b:c.png"},
		{"colon-first", ":a.png", "support", "support/:a.png"},

		// Filesystem-relative base + relative ref (today's WPT semantics).
		{"rel-base-rel-ref", "foo.svg", "support", "support/foo.svg"},
		{"fixture-base-trailing-slash", "x.png", "support/", "support/x.png"},
		{"rel-base-parent-ref", "../foo.svg", "support/sub", "support/foo.svg"},
		{"rel-base-deep-ref", "a/b.svg", "support", "support/a/b.svg"},

		// The URL Standard's path segments: a single-dot one is dropped, a
		// double-dot one takes the one before it, and either as the last
		// leaves a directory, which keeps its slash; the path ends at the
		// first "?" or "#".
		{"directory-ref", "dir/", "sub", "sub/dir/"},
		{"dot-ref", ".", "a/b", "a/b/"},
		{"dot-slash-ref", "./", "a/b", "a/b/"},
		{"dot-dot-ref", "..", "a/b", "a/"},
		{"dot-dot-slash-ref", "../", "a/b", "a/"},
		{"trailing-dot", "y/.", "a", "a/y/"},
		{"trailing-dot-dot", "y/..", "a", "a/"},
		{"inner-dot", "x/./y.png", "a", "a/x/y.png"},
		{"percent-encoded-dots", "%2e%2E/%2E/x.png", "a/b", "a/x.png"},
		{"half-encoded-dot-dot", ".%2e/x.png", "a/b", "a/x.png"},
		{"above-the-base", "../../x.png", "sub", "../x.png"},
		{"to-the-top", "..", "sub", "./"},
		{"empty-segment", "x//y.png", "a", "a/x//y.png"},
		{"dots-in-a-name", "..x/.y/z..", "a", "a/..x/.y/z.."},
		{"query-with-dots", "x.css?v=a/../b", "sub", "sub/x.css?v=a/../b"},
		{"fragment-with-dots", "x.svg#a/./b", "sub", "sub/x.svg#a/./b"},
		{"directory-with-query", "dir/?q", "sub", "sub/dir/?q"},
		{"query-only", "?q", "sub", "sub/?q"},
		{"empty-base-dot", ".", "", "./"},
		{"empty-base-query-only", "?q", "", "./?q"},
		{"empty-base-query", "x.png?v", "", "x.png?v"},
		{"empty-base-dot-dot", "..", "", "../"},
		{"empty-base-inner-dots", "./x/../y.png", "", "y.png"},

		// A reference with a "%" that escapes nothing is a path all the
		// same, relative to the directory of an absolute base, and stays
		// below its root.
		{"stray-percent-root-relative-base", "100%.png", "/a/i.css", "/a/100%.png"},
		{"stray-percent-https-base", "100%.png", "https://example.com/a/i.css?v=1/2#f", "https://example.com/a/100%.png"},
		{"stray-percent-host-only-base", "100%.png", "https://example.com", "https://example.com/100%.png"},
		{"stray-percent-directory", "x%/", "/a/i.css", "/a/x%/"},
		{"stray-percent-above-the-root", "../../../100%.png", "/a/i.css", "/100%.png"},
		{"stray-percent-with-query", "100%.png?v=%", "/a/i.css", "/a/100%.png?v=%"},
		{"colon-in-first-segment", "1:2.png", "/a/i.css", "/a/1:2.png"},
		{"stray-percent-empty-segment-in-base", "100%.png", "/a//i.css", "/a//100%.png"},
		{"stray-percent-in-fragment-of-query-only", "?q#50%", "/a/i.css?old", "/a/i.css?q#50%"},

		// Absolute http base + relative ref (the case that broke under path.Join).
		{
			"https-base-rel-ref",
			"foo.svg",
			"https://example.com/styles/",
			"https://example.com/styles/foo.svg",
		},
		{
			"https-base-parent-ref",
			"../foo.svg",
			"https://example.com/styles/sub/",
			"https://example.com/styles/foo.svg",
		},
		{
			"http-base-deep-ref",
			"a/b.svg",
			"http://example.com/styles/",
			"http://example.com/styles/a/b.svg",
		},

		// Absolute ref short-circuits regardless of base.
		{
			"scheme-ref-passthrough",
			"https://other.example.com/x.svg",
			"https://example.com/styles/",
			"https://other.example.com/x.svg",
		},
		{
			"data-ref-passthrough",
			"data:image/svg+xml,<svg/>",
			"support",
			"data:image/svg+xml,<svg/>",
		},
		{
			"root-relative-ref-passthrough",
			"/abs/foo.svg",
			"support",
			"/abs/foo.svg",
		},

		// Scheme-relative ref + absolute base inherits scheme
		// (DoResolveRelativeHost, url/url_canon_relative.cc:478-521 @
		// feb46ee808abee961e9321277b70b55697d3f8ad, the same lines @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{
			"scheme-relative-ref",
			"//cdn.example.com/x.svg",
			"https://example.com/styles/",
			"https://cdn.example.com/x.svg",
		},

		// A base with a scheme: the path is cut at its last slash, and the
		// path and the fragment are percent-encoded.
		{"scheme-base-file", "x.png", "https://h/a/i.css", "https://h/a/x.png"},
		{"scheme-base-parent", "../x.png", "https://h/a/b/i.css", "https://h/a/x.png"},
		{"scheme-base-above-the-root", "../../../x.png", "https://h/a/b/i.css", "https://h/x.png"},
		{"scheme-base-query", "x.png?v=1", "https://h/a/i.css", "https://h/a/x.png?v=1"},
		{"scheme-base-fragment", "x.svg#f", "https://h/a/i.css", "https://h/a/x.svg#f"},
		{"scheme-base-query-only", "?q", "https://h/a/i.css?old#f", "https://h/a/i.css?q"},
		{"scheme-base-space", "a b.png", "https://h/a/i.css", "https://h/a/a%20b.png"},
		{"scheme-base-non-ascii", "é.png", "https://h/a/i.css", "https://h/a/%C3%A9.png"},
		{"scheme-base-space-in-fragment", "x.svg#a b", "https://h/a/i.css", "https://h/a/x.svg#a%20b"},
		{"scheme-base-non-ascii-in-fragment", "x.svg#é", "https://h/a/i.css", "https://h/a/x.svg#%C3%A9"},
		{"scheme-base-no-path", "x.png", "http://h", "http://h/x.png"},
		{"scheme-base-no-path-query-in-base", "x.png", "http://h?q", "http://h/x.png"},
		{"scheme-base-userinfo-port", "x.png", "http://u:p@h:81/a/i.css", "http://u:p@h:81/a/x.png"},
		{"scheme-base-uppercase-scheme-lowered", "x.png", "HTTP://H/A/i.css", "http://H/A/x.png"},
		{"file-base", "x.png", "file:///x/a.css", "file:///x/x.png"},
		{"file-base-parent", "../x.png", "file:///x/y/a.css", "file:///x/x.png"},

		// A root-relative base resolves the same way, without a scheme and
		// a host to put in front.
		{"root-base-file", "x.png", "/a/i.css", "/a/x.png"},
		{"root-base-parent", "../x.png", "/a/b/i.css", "/a/x.png"},
		{"root-base-above-the-root", "../../../x.png", "/a/b/i.css", "/x.png"},
		{"root-base-query", "x.png?v=1", "/a/i.css", "/a/x.png?v=1"},
		{"root-base-fragment", "x.svg#f", "/a/i.css", "/a/x.svg#f"},
		{"root-base-query-only", "?q", "/a/i.css?old#f", "/a/i.css?q"},
		{"root-base-space", "a b.png", "/a/i.css", "/a/a%20b.png"},
		{"root-base-non-ascii", "é.png", "/a/i.css", "/a/%C3%A9.png"},
		{"root-base-space-in-fragment", "x.svg#a b", "/a/i.css", "/a/x.svg#a%20b"},
		{"root-base-non-ascii-in-fragment", "x.svg#é", "/a/i.css", "/a/x.svg#%C3%A9"},
		{"root-base-invalid-escape-in-fragment", "x.svg#a%zz", "/a/i.css", "/a/x.svg#a%zz"},

		// In a path an escape that is already there, brackets and
		// sub-delimiters are kept; braces, "|", "^", "`", a double quote and
		// angle brackets are percent-encoded.
		{"root-base-escape-kept", "a%20b.png", "/a/i.css", "/a/a%20b.png"},
		{"root-base-escaped-slash-kept", "a%2fb.png", "/a/i.css", "/a/a%2fb.png"},
		{"root-base-escaped-dot-in-a-name", "x%2ey.png", "/a/i.css", "/a/x%2ey.png"},
		{"root-base-sub-delims", "a'b(c)!*.png", "/a/i.css", "/a/a'b(c)!*.png"},
		{"root-base-brackets", "a[b].png", "/a/i.css", "/a/a[b].png"},
		{"root-base-other-kept-punctuation", "a;b,c=d&e+f$g@h~.png", "/a/i.css", "/a/a;b,c=d&e+f$g@h~.png"},
		{"root-base-braces", "a{b}.png", "/a/i.css", "/a/a%7Bb%7D.png"},
		{"root-base-pipe-caret-backtick", "a|b^c`.png", "/a/i.css", "/a/a%7Cb%5Ec%60.png"},
		{"root-base-quote-angle", "a\"<>.png", "/a/i.css", "/a/a%22%3C%3E.png"},

		// The base's own path is percent-encoded too; its query and fragment
		// are dropped.
		{"root-base-space-in-base", "x.png", "/a b/i.css", "/a%20b/x.png"},
		{"root-base-non-ascii-in-base", "x.png", "/a/é/i.css", "/a/%C3%A9/x.png"},
		{"root-base-escape-in-base", "x.png", "/a/%20b/i.css", "/a/%20b/x.png"},
		{"root-base-slash-in-base-query", "x.png", "/a/i.css?v=1/2", "/a/x.png"},
		{"root-base-fragment-in-base", "x.png", "/a/i.css#frag", "/a/x.png"},

		// Directories and dot segments.
		{"root-base-root", "x.png", "/", "/x.png"},
		{"root-base-directory", "x.png", "/a/", "/a/x.png"},
		{"root-base-directory-ref", "dir/", "/a/i.css", "/a/dir/"},
		{"root-base-dot", ".", "/a/b/i.css", "/a/b/"},
		{"root-base-dot-dot", "..", "/a/b/i.css", "/a/"},
		{"root-base-leading-dot", "./x.png", "/a/i.css", "/a/x.png"},
		{"root-base-empty-segment", "x//y.png", "/a/i.css", "/a/x//y.png"},

		// A scheme-relative base keeps its host.
		{"host-base", "x.png", "//h/a/i.css", "//h/a/x.png"},
		// A base with a host and no scheme gives its host as one with a
		// scheme does (DoResolveRelativePath, url/url_canon_relative.cc:
		// 387-393 @ feb46ee8), and loses it to a reference's
		// (DoResolveRelativeHost, :478-521).
		{"host-base-root-ref", "/r.png", "//h/a/i.css", "//h/r.png"},
		{"host-base-host-ref", "//h2/x.png", "//h/a/i.css", "//h2/x.png"},

		// A reference that begins with a slash, against a base without a
		// scheme, is returned as written.
		{"root-base-root-ref", "/r.png", "/a/i.css", "/r.png"},
		{"root-base-host-ref", "//h/x.png", "/a/i.css", "//h/x.png"},
		{"root-base-stray-percent-root-ref", "/r.png", "/a/50%/i.css", "/r.png"},
		{"root-base-stray-percent-host-ref", "//h/x.png", "/a/50%/i.css", "//h/x.png"},
		{"fixture-base-host-ref", "//h/x.png", "support", "//h/x.png"},

		// A fixture directory is a file path: nothing is percent-encoded.
		{"fixture-base-space", "a b.png", "support", "support/a b.png"},
		{"fixture-base-non-ascii", "é.png", "support", "support/é.png"},
		{"fixture-base-space-in-query", "x.png?a b", "support", "support/x.png?a b"},
		{"fixture-base-space-in-fragment", "x.svg#a b", "support", "support/x.svg#a b"},
		{"fixture-base-non-ascii-in-fragment", "x.svg#é", "support", "support/x.svg#é"},
		{"fixture-base-escape-kept", "a%20b.png", "support", "support/a%20b.png"},
		{"fixture-base-space-in-base", "x.png", "a b", "a b/x.png"},

		// The rows below give Chrome's result, worked out from Chromium's
		// url/ at feb46ee808abee961e9321277b70b55697d3f8ad; the lines are the
		// same at a9f50e522efa9005e6ec765a9a785c74f5c2c86b unless a row says
		// otherwise. A row whose base is a fixture directory ("", ".", "a",
		// "support") gives louis14's form of that result: Chrome has no such
		// base, and the row's result is the path Chrome gives under the
		// directory's URL, kept relative to the fixture root.

		// A base whose path holds a "%" that escapes nothing is cut at its
		// last slash like any other (CopyToLastSlash,
		// url/url_canon_relative.cc:230-248; the "%" is passed through,
		// DoPartialPathInternal, url/url_canon_path.cc:281-288).
		{"stray-percent-in-base", "x.png", "/a/50%/i.css", "/a/50%/x.png"},
		{"stray-percent-in-base-parent", "../x.png", "/a/50%/i.css", "/a/x.png"},
		{"stray-percent-in-base-query-only", "?q", "/a/50%/i.css", "/a/50%/i.css?q"},
		{"stray-percent-in-base-file-name", "x.png", "/a/100%.css", "/a/x.png"},
		{"stray-percent-in-scheme-base", "x.png", "http://h/a/50%/i.css", "http://h/a/50%/x.png"},

		// A base with a scheme gives its scheme, and its host, to a
		// reference that begins with a slash (DoResolveRelativePath,
		// url/url_canon_relative.cc:387-393; DoResolveRelativeHost,
		// :478-521; for a file: base DoResolveAbsoluteFile, :526-535, with
		// DoParseFileUrl, url/url_parse_file.cc:171-183).
		{"scheme-base-root-ref", "/r.png", "http://h/a/50%/i.css", "http://h/r.png"},
		{"scheme-base-host-ref", "//h2/x.png", "http://h/a/50%/i.css", "http://h2/x.png"},
		{"scheme-base-host-ref-no-path", "//h2", "http://h/a/i.css", "http://h2/"},
		{"file-base-root-ref", "/r.png", "file:///x/a.css", "file:///r.png"},
		{"file-base-host-ref", "//h/x.png", "file:///x/a.css", "file://h/x.png"},
		{"file-base-three-slashes-ref", "///r.png", "file:///x/a.css", "file:///r.png"},

		// A first segment with a colon that is no scheme is a path
		// (DoIsRelativeUrl, url/url_canon_relative.cc:163-176), and a file:
		// base keeps its empty host.
		{"colon-in-first-segment-file-base", "1:2.png", "file:///x/a.css", "file:///x/1:2.png"},
		{"file-base-one-slash", "x.png", "file:/x/a.css", "file:///x/x.png"},

		// The base's own scheme, then no slashes or one, is a relative
		// reference (DoIsRelativeUrl, url/url_canon_relative.cc:209-218);
		// another scheme is an absolute URL (:186-190).
		{"same-scheme-ref", "http:x.png", "http://h/a/i.css", "http://h/a/x.png"},
		{"same-scheme-ref-uppercase", "HTTP:/x.png", "http://h/a/i.css", "http://h/x.png"},
		{"other-scheme-ref", "https:x.png", "http://h/a/i.css", "https:x.png"},

		// Tabs and new lines are removed from a reference
		// (DoRemoveUrlWhitespace, url/url_canon_etc.cc:83-92 @ feb46ee8,
		// :88-97 @ a9f50e52), and spaces and control characters around it
		// are trimmed (TrimUrl, url/url_parse_internal.h:40-57). A data:
		// URL keeps its own (:68-81 @ feb46ee8, :67-86 @ a9f50e52), which
		// is one that follows nothing but tabs and new lines: after a space
		// it loses them like any other reference.
		{"newline-in-ref", "x\n.png", "/a/i.css", "/a/x.png"},
		{"tab-in-ref", "x\t.png", "/a/i.css", "/a/x.png"},
		{"carriage-return-in-ref", "x\r.png", "https://h/a/i.css", "https://h/a/x.png"},
		{"spaces-around-ref", "  x.png ", "/a/i.css", "/a/x.png"},
		{"newline-in-ref-fixture-base", "x\n.png", "support", "support/x.png"},
		{"spaces-around-ref-fixture-base", " x.png\n", "support", "support/x.png"},
		{"spaces-around-absolute-ref", " http://h/x.png ", "support", "http://h/x.png"},
		{"spaces-around-root-ref", " /r.png ", "support", "/r.png"},
		{"spaces-around-fragment-ref", " #f ", "support", "#f"},
		{"only-spaces", " \n ", "support", ""},
		{"newline-in-data-ref", "data:text/plain,a\nb", "support", "data:text/plain,a\nb"},
		{"newline-in-data-ref-uppercase", "DATA:text/plain,a\tb ", "/a/i.css", "DATA:text/plain,a\tb"},
		{"newline-before-data-ref", "\n\tdata:text/plain,a\nb", "/a/i.css", "data:text/plain,a\nb"},
		{"space-before-data-ref", " data:text/plain,a\tb", "/a/i.css", "data:text/plain,ab"},

		// "%2e" is a dot in a dot segment (IsDot,
		// url/url_canon_internal.h:219-229) and is kept where it is none
		// (DoPartialPathInternal, url/url_canon_path.cc:228-235, :249-256).
		{"percent-encoded-dot-dot-root-base", "%2e%2e/x.png", "/a/b/i.css", "/a/x.png"},
		{"percent-encoded-dot-dot-scheme-base", "%2E%2e/x.png", "https://h/a/b/i.css", "https://h/a/x.png"},
		{"percent-encoded-dot-root-base", "%2e/x.png", "/a/b/i.css", "/a/b/x.png"},
		{"percent-encoded-dot-leading-a-name", "%2Ex.png", "/a/i.css", "/a/%2Ex.png"},
		{"percent-encoded-dots-in-base", "x.png", "/a/b/%2e%2E/i.css", "/a/x.png"},

		// A backslash is a slash (DoPartialPathInternal,
		// url/url_canon_path.cc:260-272; IsSlashOrBackslash,
		// url/url_parse_internal.h:20-25).
		{"root-base-backslash", "a\\b.png", "/a/i.css", "/a/a/b.png"},
		{"fixture-base-backslash", "a\\b.png", "support", "support/a/b.png"},
		{"scheme-base-backslashes-host-ref", "\\\\h2\\x.png", "http://h/a/i.css", "http://h2/x.png"},

		// A query is percent-encoded by its own set, which has the space,
		// the quotes and the angle brackets (IsQueryChar,
		// url/url_canon_internal.h:178, in AppendStringOfType,
		// url/url_canon_internal.cc:88-100), and a fragment by its own,
		// which has no single quote and no braces
		// (kShouldEscapeCharInFragment, url/url_canon_etc.cc:268-298 @
		// feb46ee8, :273-303 @ a9f50e52).
		{"root-base-space-in-query", "x.png?a b", "/a/i.css", "/a/x.png?a%20b"},
		{"scheme-base-non-ascii-in-query", "x.png?é", "https://h/a/i.css", "https://h/a/x.png?%C3%A9"},
		{"root-base-quotes-in-query", "x.png?a'b\"c<d>", "/a/i.css", "/a/x.png?a%27b%22c%3Cd%3E"},
		{"root-base-quotes-in-fragment", "x.svg#a'b\"c<d>`{}", "/a/i.css", "/a/x.svg#a'b%22c%3Cd%3E%60{}"},

		// Nothing is relative to a base that is no hierarchy
		// (DoIsRelativeUrl, url/url_canon_relative.cc:153-156, and :169-172
		// for what is before a ":" but is no scheme): Chromium fails
		// (DoResolveRelative, url/url_util.cc:349-354), and the reference
		// has no URL. Returned as written it would be read as a path in
		// the top fixture directory.
		{"about-blank-base", "x.png", "about:blank", ""},
		{"data-base", "x.png", "data:text/html,<p>", ""},
		{"blob-base", "x.png", "blob:http://h/0-1", ""},
		{"data-base-root-ref", "/x.png", "data:text/html,<p>", ""},
		{"data-base-host-ref", "//h/x.png", "data:text/html,<p>", ""},
		{"data-base-query-ref", "?q", "data:text/html,<p>", ""},
		{"data-base-no-scheme-ref", "1:2.png", "data:text/html,<p>", ""},
		// A reference with a scheme is a URL under any base (:186-190).
		{"data-base-scheme-ref", "http://h/x.png", "data:text/html,<p>", "http://h/x.png"},

		// Chromium's base is canonical (url/url_canon_relative.cc:34,
		// :228-229), so its dot segments are gone before its path is cut at
		// the last slash (CopyToLastSlash, :230-248): a base that ends in
		// ".." names the directory above, not a file called "..".
		{"root-base-ends-in-dot-dot", "x.png", "/a/b/..", "/a/x.png"},
		{"scheme-base-ends-in-dot-dot", "../x.png", "http://h/a/b/..", "http://h/x.png"},
		{"scheme-base-ends-in-encoded-dot-dot", "x.png", "http://h/a/b/%2E%2e", "http://h/a/x.png"},
		{"file-base-ends-in-dot-dot", "x.png", "file:///a/b/..", "file:///a/x.png"},
		{"root-base-ends-in-dot-dot-query-ref", "?q", "/a/b/..", "/a/?q"},
		{"root-base-ends-in-dot", "x.png", "/a/b/.", "/a/b/x.png"},
		{"root-base-inner-dot-dot", "x.png", "/a/b/../c/i.css", "/a/c/x.png"},

		// A fixture directory's result stays a path in it. One that would
		// read as a URL, by the slash of an empty first segment or by a
		// first segment that looks like a scheme, has "./" in front.
		// Chromium keeps the empty segment (DoPartialPathInternal,
		// url/url_canon_path.cc:181-300, drops none) and the colon:
		// http://h/dir//x.png, http://h/dir/a:b.png.
		{"empty-base-empty-first-segment", ".//x.png", "", ".//x.png"},
		{"fixture-base-empty-first-segment", "..//x.png", "a", ".//x.png"},
		{"empty-base-inner-empty-first-segment", "a/..//b.png", "", ".//b.png"},
		{"empty-base-scheme-like-first-segment", "./a:b.png", "", "./a:b.png"},
		{"dot-base-scheme-like-first-segment", "./a:b/x.css", ".", "./a:b/x.css"},
		{"fixture-base-scheme-like-segment", "./a:b.png", "sub", "sub/a:b.png"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CompleteURL(tc.raw, tc.base)
			if got != tc.want {
				t.Errorf("CompleteURL(%q, %q):\n  got  = %q\n  want = %q",
					tc.raw, tc.base, got, tc.want)
			}
		})
	}
}

// TestCompleteURL_PathJoinMangleAvoided pins the central correctness target:
// an absolute scheme-prefixed base must NOT collapse to a single slash.
// path.Join("https://example.com/styles", "foo.svg") returns
// "https:/example.com/styles/foo.svg" (mangled); CompleteURL must not.
func TestCompleteURL_PathJoinMangleAvoided(t *testing.T) {
	got := CompleteURL("foo.svg", "https://example.com/styles/")
	mangled := "https:/example.com/styles/foo.svg"
	if got == mangled {
		t.Errorf("CompleteURL collapsed scheme '//' to '/': got %q", got)
	}
	want := "https://example.com/styles/foo.svg"
	if got != want {
		t.Errorf("CompleteURL: got %q, want %q", got, want)
	}
}

// TestURLDir pins the directory-portion semantics for both relative and
// absolute URLs. Trailing-slash convention differs: relative paths follow
// path.Dir (no trailing slash); absolute URLs keep the trailing slash so
// the result feeds back into CompleteURL correctly.
func TestURLDir(t *testing.T) {
	cases := []struct {
		uri  string
		want string
	}{
		{"", ""},
		{"foo.css", "."},
		{"support/main.css", "support"},
		{"support/sub/main.css", "support/sub"},
		{"https://example.com/styles/main.css", "https://example.com/styles/"},
		{"https://example.com/main.css", "https://example.com/"},
		{"http://example.com/x/y/z.css", "http://example.com/x/y/"},
		{"/styles/main.css", "/styles/"},
		{"/main.css", "/"},
		{"//cdn.example.com/x/main.css", "//cdn.example.com/x/"},
		// The directory is the one CompleteURL reads back: it keeps the
		// "./" that keeps a segment with a colon a path, and the slash of
		// an empty last segment (ResolveBaseDir).
		{"./a:b/x.css", "./a:b"},
		{"a//x.css", "a//"},
		{"x.css?a/b", "."},
		// Nothing is relative to a URL with an opaque path, so nothing is
		// to its directory: it is no fixture directory ("").
		{"data:text/css,x", "data:text/css,x"},
		{"about:blank", "about:blank"},
		// The spaces around a URL are not part of it (CompleteURL).
		{"  https://example.com/styles/main.css", "https://example.com/styles/"},
		{"\n/styles/main.css ", "/styles/"},
		{"  ", ""},
	}
	for _, tc := range cases {
		t.Run(tc.uri, func(t *testing.T) {
			got := URLDir(tc.uri)
			if got != tc.want {
				t.Errorf("URLDir(%q): got %q, want %q", tc.uri, got, tc.want)
			}
		})
	}
}

// TestURLDirRoundTrip verifies that URLDir followed by CompleteURL with a
// relative ref reconstructs the original directory + new filename. This is
// the central composition contract: fetcher code does
// `CompleteURL(uri, URLDir(parentURI))`.
func TestURLDirRoundTrip(t *testing.T) {
	cases := []struct {
		parentURI string
		newFile   string
		want      string
	}{
		{"support/inner.html", "hueRotate.svg", "support/hueRotate.svg"},
		{
			"https://example.com/styles/main.css",
			"hueRotate.svg",
			"https://example.com/styles/hueRotate.svg",
		},
		{
			"/styles/main.css",
			"hueRotate.svg",
			"/styles/hueRotate.svg",
		},
		{"./a:b/x.css", "img.png", "./a:b/img.png"},
		{"a//x.css", "img.png", "a//img.png"},
		{"data:text/css,x", "img.png", ""},
	}
	for _, tc := range cases {
		t.Run(tc.parentURI, func(t *testing.T) {
			dir := URLDir(tc.parentURI)
			got := CompleteURL(tc.newFile, dir)
			if got != tc.want {
				t.Errorf("CompleteURL(%q, URLDir(%q)=%q):\n  got  = %q\n  want = %q",
					tc.newFile, tc.parentURI, dir, got, tc.want)
			}
		})
	}
}

// TestResolveBaseDir: the directory louis14 keeps for a <base href>, resolved
// against the document's fallback base (HTMLBaseElement's href as
// Document::ProcessBaseElement completes it). An absolute or root-relative
// result keeps the whole URL, whose directory CompleteURL reads.
func TestResolveBaseDir(t *testing.T) {
	for _, c := range []struct{ name, href, fallback, want string }{
		{"empty", "", "a", "a"},
		{"relative directory", "sub/", "", "sub"},
		{"relative file", "sub/page.html", "", "sub"},
		{"bare name is a file", "sub", "a", "a"},
		{"dot", ".", "a", "a"},
		{"dot dot", "..", "a/b", "a"},
		{"trailing dot dot", "c/..", "a", "a"},
		{"parent file", "../x.html", "a/b", "a"},
		{"escaping the top", "../../images/", "", "../../images"},
		{"query and fragment", "sub/p.html?x=/y#z/w", "a", "a/sub"},
		{"query only", "?x", "a", "a"},
		{"root relative", "/images/", "a", "/images/"},
		{"root relative file", "/images/p.html", "", "/images/p.html"},
		{"absolute", "http://x/y/z", "a", "http://x/y/z"},
		{"uppercase scheme", "HTTP://x/y/", "a", "HTTP://x/y/"},
		{"relative against absolute", "z/", "http://x/y/", "http://x/y/z/"},
		{"parent against root relative", "../", "/a/b/", "/a/"},
		{"directory in a directory", "dir/", "sub", "sub/dir"},
		{"trailing dot", "y/.", "a", "a/y"},
		{"dot dot to the top", "..", "a", ""},
		{"dot dot above the top", "../..", "a", ".."},
		{"percent-encoded dot dot", "%2E%2e", "a/b", "a"},
		{"name ending in dots", "y/z..", "a", "a/y"},
		// As CompleteURL: a "%" in the base that escapes nothing, the
		// spaces around a reference, a backslash for a slash.
		{"stray percent in the base", "x/i.css", "/a/50%/b.css", "/a/50%/x/i.css"},
		{"spaces around", " sub/p.html ", "a", "a/sub"},
		{"backslash", "a\\b.css", "sub", "sub/a"},
		// A base that ends in ".." names the directory above.
		{"base ending in dot dot", "x/i.css", "/a/b/..", "/a/x/i.css"},
		// An href under a data: URL has no URL, so the base stays, as for
		// an empty href ("" would name the top directory).
		{"relative under a data: base", "x/", "data:text/html,<p>", "data:text/html,<p>"},
		{"root relative under a data: base", "/x/", "data:text/html,<p>", "data:text/html,<p>"},
		// A directory keeps the slash of an empty last segment, and the
		// "./" of one that would read as a URL.
		{"empty first segment", "a/..//b.css", "", ".//"},
		{"empty inner segment", "a//b.css", "sub", "sub/a//"},
		{"scheme-like first segment", "./a:b/x.css", "", "./a:b"},
	} {
		if got := ResolveBaseDir(c.href, c.fallback); got != c.want {
			t.Errorf("%s: ResolveBaseDir(%q, %q) = %q, want %q", c.name, c.href, c.fallback, got, c.want)
		}
	}
}

// TestResolveBaseDirRoundTrip: the directory ResolveBaseDir takes from a
// result that keeps its "./" is a fixture directory again, under which a
// reference resolves as Chromium resolves it under the resource's URL
// (http://h/dir/a:b/x.css, http://h/dir//b.css).
func TestResolveBaseDirRoundTrip(t *testing.T) {
	for _, c := range []struct{ name, href, base, ref, want string }{
		{"scheme-like directory", "./a:b/x.css", "", "y.png", "./a:b/y.png"},
		{"scheme-like directory, parent", "./a:b/x.css", "", "../y.png", "y.png"},
		{"empty first segment", "a/..//b.css", "", "x.png", ".//x.png"},
		{"empty first segment, parent", "a/..//b.css", "", "../x.png", "x.png"},
		{"empty inner segment, parent", "a//b.css", "sub", "../x.png", "sub/a/x.png"},
	} {
		dir := ResolveBaseDir(c.href, c.base)
		if got := CompleteURL(c.ref, dir); got != c.want {
			t.Errorf("%s: CompleteURL(%q, ResolveBaseDir(%q, %q)=%q) = %q, want %q",
				c.name, c.ref, c.href, c.base, dir, got, c.want)
		}
	}
}

// A fragment-only reference names the document itself, whatever the base
// (CSSUrlData's is_local_, core/css/css_url_data.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad), one nothing is relative to
// included.
func TestCompleteURL_FragmentOnly(t *testing.T) {
	for _, base := range []string{"images", "http://example.com/a/", "/images/", "data:text/html,<p>", "about:blank"} {
		if got := CompleteURL("#clip", base); got != "#clip" {
			t.Errorf("CompleteURL(%q, %q) = %q, want it unchanged", "#clip", base, got)
		}
	}
}
