package html

import (
	"testing"

	urlpkg "louis14/pkg/url"
	"louis14/pkg/weborigin"
)

func TestDocumentSecurityOrigin(t *testing.T) {
	unknown := weborigin.SecurityOrigin{}
	a, b := weborigin.Create("http://a.test:8000"), weborigin.Create("https://b.test")
	opaque := weborigin.Create("data:,")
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
		{"srcdoc in a document of opaque origin", urlpkg.AboutSrcdocURL, opaque, opaque},
		{"about:blank in a document of opaque origin", "about:blank", opaque, opaque},
		{"absolute", "https://b.test/y.html", a, b},
		{"absolute in a document of unknown origin", "https://b.test/y.html", unknown, b},
		{"relative", "y.html", unknown, unknown},
		{"relative in a document with an origin", "y.html", a, a},
		{"root-relative", "/y.html", unknown, unknown},
		{"root-relative in a document with an origin", "/y.html", a, a},
		{"scheme-relative", "//b.test/y.html", a, weborigin.Create("http://b.test")},
		{"scheme-relative in a document of unknown origin", "//b.test/y.html", unknown, unknown},
	} {
		doc := &Document{Source: FrameSource{URL: tc.url}}
		doc.CommitSecurityOrigin(tc.container)
		if got := doc.SecurityOrigin(); got != tc.want {
			t.Errorf("%s: origin %+v, want %+v", tc.name, got, tc.want)
		}
	}
	// Every other document of an opaque origin has one of its own, and keeps it.
	for _, url := range []string{"about:other", "data:text/html,x"} {
		for _, container := range []weborigin.SecurityOrigin{a, opaque} {
			doc := &Document{Source: FrameSource{URL: url}}
			doc.CommitSecurityOrigin(container)
			got := doc.SecurityOrigin()
			if got.IsZero() || got.ToString() != "null" {
				t.Errorf("%s: origin %+v, want an opaque one", url, got)
			}
			if got == weborigin.Create(url) || got == container {
				t.Errorf("%s: origin %+v is that of another document", url, got)
			}
			if got != doc.SecurityOrigin() {
				t.Errorf("%s: the document has two origins", url)
			}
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
