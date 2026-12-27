package html

import (
	"testing"

	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
)

func TestDocumentSecurityOrigin(t *testing.T) {
	unknown := weborigin.SecurityOrigin{}
	a, b := weborigin.Create("http://a.test:8000"), weborigin.Create("https://b.test")
	for _, tc := range []struct {
		name      string
		url       string
		container weborigin.SecurityOrigin
		want      weborigin.SecurityOrigin
	}{
		{"srcdoc", urlpkg.AboutSrcdocURL, a, a},
		{"srcdoc in a document of unknown origin", urlpkg.AboutSrcdocURL, unknown, unknown},
		{"no URL", "", a, a},
		{"about:blank", "about:blank", a, a},
		{"about:blank with a fragment", "About:Blank#x", a, a},
		{"another about: URL is opaque", "about:other", a, weborigin.Create("about:other")},
		{"absolute", "https://b.test/y.html", a, b},
		{"absolute in a document of unknown origin", "https://b.test/y.html", unknown, b},
		{"relative", "y.html", unknown, unknown},
		{"relative in a document with an origin", "y.html", a, a},
		{"root-relative", "/y.html", unknown, unknown},
		{"root-relative in a document with an origin", "/y.html", a, a},
		{"scheme-relative", "//b.test/y.html", a, weborigin.Create("http://b.test")},
		{"scheme-relative in a document of unknown origin", "//b.test/y.html", unknown, unknown},
		{"data: is opaque", "data:text/html,x", a, weborigin.Create("data:,")},
	} {
		doc := &Document{Source: FrameSource{URL: tc.url}}
		doc.CommitSecurityOrigin(tc.container)
		if got := doc.SecurityOrigin(); got != tc.want {
			t.Errorf("%s: origin %+v, want %+v", tc.name, got, tc.want)
		}
	}
	if got := (&Document{}).SecurityOrigin(); got != unknown {
		t.Errorf("top-level document: origin %+v, want an unknown one", got)
	}
	if got := (*Document)(nil).SecurityOrigin(); got != unknown {
		t.Errorf("no document: origin %+v, want an unknown one", got)
	}
}

func TestCrossOriginAttribute(t *testing.T) {
	if got := (&Node{Type: ElementNode}).CrossOriginAttribute(); got != CrossOriginAttributeNotSet {
		t.Errorf("no attribute: %v", got)
	}
	for value, want := range map[string]CrossOriginAttributeValue{
		"":                CrossOriginAttributeAnonymous,
		"anonymous":       CrossOriginAttributeAnonymous,
		"x":               CrossOriginAttributeAnonymous,
		"use-credentials": CrossOriginAttributeUseCredentials,
		"USE-Credentials": CrossOriginAttributeUseCredentials,
		// Only ASCII letters fold: this one has a long s.
		"use-credential\u017f": CrossOriginAttributeAnonymous,
	} {
		node := &Node{Type: ElementNode, Attributes: map[string]string{"crossorigin": value}}
		if got := node.CrossOriginAttribute(); got != want {
			t.Errorf("crossorigin=%q: %v, want %v", value, got, want)
		}
	}
}
