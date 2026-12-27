package weborigin

import "testing"

func TestSecurityOrigin_IsSameOriginWith(t *testing.T) {
	const page = "http://web-platform.test:8000/a/b.html"
	for _, tc := range []struct {
		name, a, b string
		want       bool
	}{
		{"same host and port", page, "http://web-platform.test:8000/c.png?q#f", true},
		{"scheme and host in capitals", page, "HTTP://WEB-Platform.test:8000/", true},
		{"user info", page, "http://user:pass@web-platform.test:8000/", true},
		{"other port", page, "http://web-platform.test:8001/", false},
		{"no port", page, "http://web-platform.test/", false},
		{"other host", page, "http://not-web-platform.test:8000/", false},
		{"subdomain", page, "http://www.web-platform.test:8000/", false},
		{"other scheme", page, "https://web-platform.test:8000/", false},
		{"http default port", "http://a.test/", "http://a.test:80/", true},
		{"https default port", "https://a.test/", "https://a.test:443/", true},
		{"no path", "http://a.test", "http://a.test?q", true},
		{"IPv6 host", "http://[::1]:8000/", "http://[::1]:8000/x", true},
		{"IPv6 host, other port", "http://[::1]:8000/", "http://[::1]:8001/x", false},
		{"blob of the page", page, "blob:http://web-platform.test:8000/6a7b", true},
		{"blob of another origin", page, "blob:http://web-platform.test:8001/6a7b", false},
		{"blob of an opaque origin", page, "blob:null/6a7b", false},
		{"data", page, "data:image/png;base64,AAAA", false},
		{"two data URLs", "data:,a", "data:,a", false},
		{"about:blank", page, "about:blank", false},
		{"unknown scheme", "foo://a.test/", "foo://a.test/", false},
		{"invalid port", "http://a.test:x/", "http://a.test:x/", false},
		{"relative URL", page, "c.png", false},
	} {
		a, b := Create(tc.a), Create(tc.b)
		if got := a.IsSameOriginWith(b); got != tc.want {
			t.Errorf("%s: %q same origin with %q = %v, want %v", tc.name, tc.a, tc.b, got, tc.want)
		}
		if got := b.IsSameOriginWith(a); got != tc.want {
			t.Errorf("%s: %q same origin with %q = %v, want %v", tc.name, tc.b, tc.a, got, tc.want)
		}
	}
}

// An opaque origin is the same as itself and its copies, and as no other, not
// even one of the same URL (SecurityOrigin::IsSameOriginWith,
// security_origin.cc:600-601 @ feb46ee8).
func TestSecurityOrigin_OpaqueIsSameOriginWithItself(t *testing.T) {
	for _, url := range []string{"data:,a", "about:blank", "foo://a.test/", "http://a.test:x/"} {
		origin := Create(url)
		copied := origin
		if !origin.IsSameOriginWith(copied) {
			t.Errorf("%s: the origin is not the same as its copy", url)
		}
		if other := Create(url); origin == other || origin.IsSameOriginWith(other) {
			t.Errorf("%s: two origins made for it are the same", url)
		}
		if origin.IsZero() || origin.ToString() != "null" || origin.Protocol() != "" {
			t.Errorf("%s: origin %+v, want an opaque one", url, origin)
		}
	}
	if unknown := (SecurityOrigin{}); unknown.IsSameOriginWith(unknown) {
		t.Error("an origin that is not known is the same as itself")
	}
}

func TestSecurityOrigin_ToString(t *testing.T) {
	for url, want := range map[string]string{
		"http://web-platform.test:8000/a/b.html": "http://web-platform.test:8000",
		"http://A.test:80/":                      "http://a.test",
		"https://a.test:443/":                    "https://a.test",
		"https://a.test:80/":                     "https://a.test:80",
		"blob:https://a.test/6a7b":               "https://a.test",
		// The host is the canonical one: each row is new URL(url).origin as
		// measured in Chrome 159.
		"http://ex ample.com/":       "http://ex%20ample.com",
		"http://A.TEST./x":           "http://a.test.",
		"http://[0:0::1]:81/":        "http://[::1]:81",
		"http://0x7f.1/":             "http://127.0.0.1",
		"http:a.test/x":              "http://a.test",
		"HTTP://User@A.test:80/":     "http://a.test",
		"ws://a.test/":               "ws://a.test",
		"file:///a/b":                "file://",
		"blob:blob:https://a.test/1": "null",
		"data:,a":                    "null",
		"about:blank":                "null",
	} {
		if got := Create(url).ToString(); got != want {
			t.Errorf("Create(%q).ToString() = %q, want %q", url, got, want)
		}
	}
}

// The zero SecurityOrigin is an origin that is not known; every created one,
// opaque ones included, is known.
func TestSecurityOrigin_IsZero(t *testing.T) {
	if !(SecurityOrigin{}).IsZero() {
		t.Error("the zero SecurityOrigin is not zero")
	}
	for _, url := range []string{"http://a.test/", "data:,a", "file:///a", "a.png", ""} {
		if Create(url).IsZero() {
			t.Errorf("Create(%q) is the zero SecurityOrigin", url)
		}
	}
}
