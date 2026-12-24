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
