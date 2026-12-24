package html

import (
	"testing"

	"louis14/pkg/weborigin"
)

func TestDocumentSecurityOrigin(t *testing.T) {
	unknown := weborigin.SecurityOrigin{}
	a, b := weborigin.Create("http://a.test:8000"), weborigin.Create("https://b.test")
	inA := &Document{Source: FrameSource{URL: "http://a.test:8000/dir/x.html"}}
	top := &Document{}
	for _, tc := range []struct {
		name      string
		url       string
		container *Document
		want      weborigin.SecurityOrigin
	}{
		{"top-level document", "", nil, unknown},
		{"srcdoc", "", inA, a},
		{"srcdoc in a top-level document", "", top, unknown},
		{"about:blank", "about:blank", inA, a},
		{"about:blank with a fragment", "About:Blank#x", inA, a},
		{"another about: URL is opaque", "about:other", inA, weborigin.Create("about:other")},
		{"absolute", "https://b.test/y.html", inA, b},
		{"absolute in a top-level document", "https://b.test/y.html", top, b},
		{"relative", "y.html", top, unknown},
		{"relative in a document with an origin", "y.html", inA, a},
		{"root-relative", "/y.html", top, unknown},
		{"root-relative in a document with an origin", "/y.html", inA, a},
		{"scheme-relative", "//b.test/y.html", inA, weborigin.Create("http://b.test")},
		{"scheme-relative in a top-level document", "//b.test/y.html", top, unknown},
		{"data: is opaque", "data:text/html,x", inA, weborigin.Create("data:,")},
	} {
		doc := &Document{Source: FrameSource{URL: tc.url, Container: tc.container}}
		if got := doc.SecurityOrigin(); got != tc.want {
			t.Errorf("%s: origin %+v, want %+v", tc.name, got, tc.want)
		}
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
