package html

import (
	"testing"

	urlpkg "louis14/pkg/url"
)

// The <img> of an image document completes to the document's URL, and the
// title names that URL's last path component, or its host
// (ImageDocument::UpdateTitle, core/html/image_document.cc:341-356 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestImageDocument_URL(t *testing.T) {
	for _, tc := range []struct {
		url, title string
	}{
		{"a.png", "a.png (3×2)"},
		{"dir/a.png?x=/y#/z", "a.png (3×2)"},
		{"dir/a:b.png", "a:b.png (3×2)"},
		{"/root/a.png", "a.png (3×2)"},
		{"http://example.test:8000/p/a%20b.png", "a b.png (3×2)"},
		// A name that is not UTF-8 once decoded reads as Latin-1, all of it.
		{"caf%C3%A9.png", "café.png (3×2)"},
		{"caf%E9.png", "café.png (3×2)"},
		{"%C3%A9%E9.png", "Ã©é.png (3×2)"},
		{"http://example.test:8000/p/pictures/", "pictures (3×2)"},
		{"http://example.test:8000/", "example.test (3×2)"},
		{"data:image/png;base64,AAAA", "png;base64,AAAA (3×2)"},
	} {
		baseDir := urlpkg.ResolveBaseDir(tc.url, "")
		doc := NewImageDocument("image/png", baseDir)
		src := doc.CreateImageDocumentStructure(tc.url)
		if got := urlpkg.CompleteURL(src, baseDir); got != tc.url {
			t.Errorf("%q: src %q completes to %q", tc.url, src, got)
		}
		doc.SetImageDocumentTitle(tc.url, 3, 2)
		if got := doc.head().Children[len(doc.head().Children)-1].Children[0].Text; got != tc.title {
			t.Errorf("%q: title %q, want %q", tc.url, got, tc.title)
		}
	}
}

// A document with no element, and an image without a width, get no title.
func TestImageDocument_NoTitle(t *testing.T) {
	empty := NewImageDocument("image/png", "")
	empty.SetImageDocumentTitle("a.png", 3, 2)
	if len(empty.Root.Children) != 0 {
		t.Error("empty document got an element")
	}
	doc := NewImageDocument("image/png", "")
	doc.CreateImageDocumentStructure("a.png")
	before := len(doc.head().Children)
	doc.SetImageDocumentTitle("a.png", 0, 2)
	if len(doc.head().Children) != before {
		t.Error("an image without a width got a title")
	}
}
