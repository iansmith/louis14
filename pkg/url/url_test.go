package url

import "testing"

// TestCompleteURL covers the four resolution regimes:
//   - empty / "." base: passthrough
//   - relative base + relative ref: path.Join (filesystem-WPT fixtures)
//   - absolute base + relative ref: net/url.ResolveReference (RFC 3986)
//   - absolute ref + any base: passthrough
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

		// A reference net/url rejects is a path all the same, relative to
		// the directory of an absolute base, and stays below its root.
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

		// Scheme-relative ref + absolute base inherits scheme.
		{
			"scheme-relative-ref",
			"//cdn.example.com/x.svg",
			"https://example.com/styles/",
			"//cdn.example.com/x.svg",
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
	} {
		if got := ResolveBaseDir(c.href, c.fallback); got != c.want {
			t.Errorf("%s: ResolveBaseDir(%q, %q) = %q, want %q", c.name, c.href, c.fallback, got, c.want)
		}
	}
}

// A fragment-only reference names the document itself, whatever the base
// (CSSUrlData's is_local_, core/css/css_url_data.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCompleteURL_FragmentOnly(t *testing.T) {
	for _, base := range []string{"images", "http://example.com/a/", "/images/"} {
		if got := CompleteURL("#clip", base); got != "#clip" {
			t.Errorf("CompleteURL(%q, %q) = %q, want it unchanged", "#clip", base, got)
		}
	}
}
