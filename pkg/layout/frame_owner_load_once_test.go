package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/weborigin"
)

// TestFrameOwner_LoadsNestedDocumentOnceAndReusesIt pins that an <iframe> /
// <object> loads its content document once and later layout passes re-style
// and re-lay-out that same document instead of re-fetching and re-parsing
// it, so mutations made to it (iframe.contentDocument) survive. Blink ties
// the load to DOM insertion, not layout
// (HTMLFrameElementBase::DidNotifySubtreeInsertionsToDocument,
// core/html/html_frame_element_base.cc:185-196), and re-attaching the
// layout tree re-uses the existing content frame
// (HTMLFrameElementBase::AttachLayoutTree, :198-203;
// HTMLPlugInElement::AttachLayoutTree, core/html/html_plugin_element.cc:209-237:
// "We do not want to reload the frame if we don't have to"). All @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// Each pass uses a fresh LayoutEngine, as the visualtest harness does after
// scripts run, and the owner's display changes between passes (the
// css-display/display-change-*iframe.html scenario).
func TestFrameOwner_LoadsNestedDocumentOnceAndReusesIt(t *testing.T) {
	const child = `<!doctype html><style>body { margin: 0 }</style><div id="square" style="width:100px; height:100px"></div>`
	for _, tc := range []struct{ name, owner string }{
		{"iframe", `<iframe id="victim" src="child.html" style="width:200px; height:200px; border:none"></iframe>`},
		{"object", `<object id="victim" data="child.html" style="width:200px; height:200px"></object>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fetches := 0
			layoutPass := func(doc *html.Document) map[*html.Node]*Box {
				e := NewLayoutEngine(400, 400)
				e.SetDocumentFetcher(func(uri string) (string, string, error) {
					if uri != "child.html" {
						return "", "", fmt.Errorf("no document %q", uri)
					}
					fetches++
					return child, "", nil
				})
				e.Layout(doc)
				return e.NodeBoxes()
			}

			doc, err := html.Parse(`<!doctype html><body>` + tc.owner + `</body>`)
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			owner := elementByID(doc.Root, "victim")
			layoutPass(doc)
			nested := owner.NestedDocument
			if nested == nil {
				t.Fatal("first layout left no NestedDocument on the owner")
			}

			// Script-style mutation of the content document, then a
			// display change on the owner (a layout-tree re-attach).
			square := elementByID(nested.Root, "square")
			square.Attributes["style"] = "width:50px; height:100px"
			owner.Attributes["style"] += "; display:block"

			boxes := layoutPass(doc)
			if fetches != 1 {
				t.Errorf("content document fetched %d times across two layouts, want 1", fetches)
			}
			if owner.NestedDocument != nested {
				t.Error("second layout replaced the owner's NestedDocument")
			}
			if box := boxes[elementByID(owner.NestedDocument.Root, "square")]; box == nil {
				t.Error("second layout produced no box for the content document's #square")
			} else if box.Width != 50 {
				t.Errorf("#square width = %v after mutation + re-layout, want 50", box.Width)
			}
		})
	}
}

// TestFrameOwner_ReloadsWhenSourceChanges pins the other half: a changed
// src / srcdoc loads a new content document, as
// HTMLFrameElementBase::ParseAttribute → SetLocation → OpenURL does
// (core/html/html_frame_element_base.cc:90-118, :205-210 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFrameOwner_ReloadsWhenSourceChanges(t *testing.T) {
	docs := map[string]string{
		"a.html": `<div id="a"></div>`,
		"b.html": `<div id="b"></div>`,
	}
	layoutPass := func(doc *html.Document) {
		e := NewLayoutEngine(400, 400)
		e.SetDocumentFetcher(func(uri string) (string, string, error) {
			if c, ok := docs[uri]; ok {
				return c, "", nil
			}
			return "", "", fmt.Errorf("no document %q", uri)
		})
		e.Layout(doc)
	}
	doc, err := html.Parse(`<!doctype html><body><iframe id="victim" src="a.html"></iframe></body>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	owner := elementByID(doc.Root, "victim")
	for _, step := range []struct {
		attr, value, wantID string
	}{
		{"", "", "a"},
		{"src", "b.html", "b"},
		{"srcdoc", `<div id="s1"></div>`, "s1"},
		{"srcdoc", `<div id="s2"></div>`, "s2"},
	} {
		if step.attr != "" {
			owner.Attributes[step.attr] = step.value
		}
		layoutPass(doc)
		if owner.NestedDocument == nil || elementByID(owner.NestedDocument.Root, step.wantID) == nil {
			t.Errorf("after setting %s=%q: content document lacks #%s", step.attr, step.value, step.wantID)
		}
	}
}

// elementByID returns the first element under root whose id is id, or nil.
func elementByID(root *html.Node, id string) *html.Node {
	if root == nil {
		return nil
	}
	if v, _ := root.GetAttribute("id"); v == id && root.Type == html.ElementNode {
		return root
	}
	for _, c := range root.Children {
		if n := elementByID(c, id); n != nil {
			return n
		}
	}
	return nil
}

// A frame's document is parsed by the MIME type it was fetched with.
func TestFrameDocumentMIMEType(t *testing.T) {
	const child = `<html xmlns="http://www.w3.org/1999/xhtml"><p>x</p></html>`
	for _, tc := range []struct {
		mimeType string
		hasBody  bool
	}{{"text/html", true}, {"application/xhtml+xml", false}} {
		doc, err := html.Parse(`<!doctype html><body><iframe id="f" src="child"></iframe></body>`)
		if err != nil {
			t.Fatal(err)
		}
		e := NewLayoutEngine(800, 600)
		e.SetDocumentFetcher(func(string) (string, string, error) { return child, tc.mimeType, nil })
		e.Layout(doc)
		// In an XML document the p is the html element's only child.
		root := doc.Root.ElementByID("f").NestedDocument.Root.Children[0]
		if got := root.Children[len(root.Children)-1].TagName == "body"; got != tc.hasBody {
			t.Errorf("%s: the document has a body: %v, want %v", tc.mimeType, got, tc.hasBody)
		}
	}
}

// The root <svg> of an SVG document embedded with <object> fills the frame
// (LayoutSVGRoot::IsEmbeddedThroughFrameContainingSVGDocument); with
// <iframe> it keeps its own size.
func TestEmbeddedSVGDocumentRootSize(t *testing.T) {
	const child = `<svg xmlns="http://www.w3.org/2000/svg" width="50" height="100" viewBox="0 0 50 100"><rect width="50" height="100"/></svg>`
	const object = `<object data="x" style="display:block;width:200px;height:160px"></object>`
	const iframe = `<iframe src="x" style="display:block;border:0;width:200px;height:160px"></iframe>`
	for _, tc := range []struct {
		owner, mimeType string
		want            [2]float64
	}{
		{object, "image/svg+xml", [2]float64{200, 160}},
		{object, "image/svg+xml; charset=utf-8", [2]float64{200, 160}},
		{iframe, "image/svg+xml", [2]float64{50, 100}},
		// XML, but not an SVG document.
		{object, "application/xml", [2]float64{50, 100}},
	} {
		doc, err := html.Parse(`<!doctype html><body>` + tc.owner + `</body>`)
		if err != nil {
			t.Fatal(err)
		}
		e := NewLayoutEngine(800, 600)
		e.SetDocumentFetcher(func(string) (string, string, error) { return child, tc.mimeType, nil })
		var found *Box
		var walk func(b *Box)
		walk = func(b *Box) {
			if b.Node != nil && b.Node.TagName == "svg" {
				found = b
			}
			for _, c := range b.Children {
				walk(c)
			}
		}
		for _, b := range e.Layout(doc) {
			walk(b)
		}
		if found == nil {
			t.Errorf("%s as %s: no box for the svg", tc.owner, tc.mimeType)
		} else if got := [2]float64{found.Width, found.Height}; got != tc.want {
			t.Errorf("%s as %s: the svg is %v, want %v", tc.owner, tc.mimeType, got, tc.want)
		}
	}
}

// TestFrameOwner_BaseChangeKeepsContentDocument pins that a <base> added
// after a frame loaded does not load it again: the owner keeps the location
// it was given, and only a new one navigates
// (HTMLFrameElementBase::SetLocation, core/html/html_frame_element_base.cc:
// 205-210 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFrameOwner_BaseChangeKeepsContentDocument(t *testing.T) {
	var fetched []string
	layoutPass := func(doc *html.Document) {
		e := NewLayoutEngine(400, 400)
		e.SetDocumentFetcher(func(uri string) (string, string, error) {
			fetched = append(fetched, uri)
			return `<!doctype html><p>child</p>`, "", nil
		})
		e.Layout(doc)
	}
	doc, err := html.Parse(`<!doctype html><head></head><body><iframe id="victim" src="child.html"></iframe></body>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	owner := elementByID(doc.Root, "victim")
	layoutPass(doc)
	nested := owner.NestedDocument

	base := &html.Node{Type: html.ElementNode, TagName: "base", Attributes: map[string]string{"href": "sub/"}}
	doc.Root.AddChild(base)
	layoutPass(doc)

	if owner.NestedDocument != nested || len(fetched) != 1 {
		t.Errorf("fetched %v and NestedDocument replaced = %v, want one load of child.html", fetched, owner.NestedDocument != nested)
	}
}

// A frame's base URL comes from the path of its completed src: a slash in the
// query or the fragment is no part of it, and a src that names a directory
// keeps its slash, so that directory is the base and not the one above it
// (the URL Standard's path state, https://url.spec.whatwg.org/#path-state).
// Its location is the src without the HTML spaces around it
// (HTMLFrameElementBase::ParseAttribute,
// core/html/html_frame_element_base.cc:131-133 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :114-116 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFrameOwner_BaseURLFromSrc(t *testing.T) {
	for _, c := range []struct{ fallback, src, wantFetched, wantBase string }{
		{"", "sub/child.html?u=a/b", "sub/child.html?u=a/b", "sub"},
		{"", "sub/child.html#a/b", "sub/child.html#a/b", "sub"},
		{"", "child.html?u=a/b", "child.html?u=a/b", ""},
		{"sub", "dir/", "sub/dir/", "sub/dir"},
		{"sub", "dir/.", "sub/dir/", "sub/dir"},
		{"sub/dir", "..", "sub/", "sub"},
		{"", " \t\n\f\ra.html ", "a.html", ""},
	} {
		doc, err := html.ParseDocumentWithBaseURL(`<!doctype html><body><iframe id="victim" src="`+c.src+`"></iframe></body>`,
			"text/html", c.fallback, nil, nil)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		var fetched []string
		e := NewLayoutEngine(400, 400)
		e.SetDocumentFetcher(func(uri string) (string, string, error) {
			fetched = append(fetched, uri)
			return `<!doctype html><p>child</p>`, "", nil
		})
		e.Layout(doc)
		if !slices.Equal(fetched, []string{c.wantFetched}) {
			t.Errorf("%s in %q: fetched %q, want %q", c.src, c.fallback, fetched, c.wantFetched)
		}
		nested := elementByID(doc.Root, "victim").NestedDocument
		if nested == nil {
			t.Fatalf("%s in %q: no nested document", c.src, c.fallback)
		}
		if nested.BaseDir != c.wantBase {
			t.Errorf("%s in %q: base = %q, want %q", c.src, c.fallback, nested.BaseDir, c.wantBase)
		}
		if want := strings.Trim(c.src, " \t\n\f\r"); nested.Source.Location != want {
			t.Errorf("%q in %q: location = %q, want %q", c.src, c.fallback, nested.Source.Location, want)
		}
	}
}

// A frame moved into a document with another base URL loads what its src
// completes to there.
func TestFrameOwner_MovedToAnotherBaseReloads(t *testing.T) {
	doc, err := html.Parse(`<!doctype html><body><iframe id="victim" src="child.html"></iframe></body>`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	other, err := html.ParseDocumentWithBaseURL(`<!doctype html><body></body>`, "text/html", "sub", nil, nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	owner := elementByID(doc.Root, "victim")
	e := NewLayoutEngine(400, 400)
	e.SetDocumentFetcher(func(string) (string, string, error) { return `<!doctype html><p>child</p>`, "", nil })
	e.Layout(doc)
	if CurrentContentDocument(owner, doc.BaseDir) == nil {
		t.Fatal("the frame did not load")
	}
	owner.Parent.RemoveChild(owner)
	other.Root.AddChild(owner)
	if CurrentContentDocument(owner, other.BaseDir) != nil {
		t.Error("the moved frame kept the document it loaded against the old base URL")
	}
}

// A frame's document has the origin it was loaded with, whatever script sets
// the frame's location to next: the origin is a document's, given when it is
// committed (DocumentLoader::CalculateOrigin, core/loader/
// document_loader.cc:2503 @ feb46ee808abee961e9321277b70b55697d3f8ad, :2426
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFrameOwner_DocumentKeepsItsOrigin(t *testing.T) {
	b, c := weborigin.Create("http://b.test"), weborigin.Create("http://c.test")
	for _, tc := range []struct {
		attribute, value, next string
		want                   weborigin.SecurityOrigin
	}{
		{"srcdoc", "<p>child</p>", "<p>next</p>", b},
		{"src", "about:blank", "next.html", b},
		{"src", "y.html", "next.html", b},
		{"src", "/y.html", "next.html", b},
		{"src", "//c.test/y.html", "next.html", c},
		{"src", "http://c.test/y.html", "next.html", c},
	} {
		doc, err := html.Parse(`<!doctype html><body><iframe id="outer" src="http://b.test/x.html"></iframe></body>`)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		e := NewLayoutEngine(400, 400)
		e.SetDocumentFetcher(func(uri string) (string, string, error) {
			if uri == "http://b.test/x.html" {
				return `<!doctype html><body><iframe id="inner" ` + tc.attribute + `="` + tc.value + `"></iframe></body>`, "", nil
			}
			return `<!doctype html><p>child</p>`, "", nil
		})
		e.Layout(doc)
		outer := elementByID(doc.Root, "outer").NestedDocument
		if outer == nil {
			t.Fatalf("%s=%q: the outer frame has no document", tc.attribute, tc.value)
		}
		owner := elementByID(outer.Root, "inner")
		inner := owner.NestedDocument
		if inner == nil {
			t.Fatalf("%s=%q: the frame has no document", tc.attribute, tc.value)
		}
		if got := inner.SecurityOrigin(); got != tc.want {
			t.Errorf("%s=%q: origin %+v, want %+v", tc.attribute, tc.value, got, tc.want)
		}
		owner.Attributes[tc.attribute] = tc.next
		FrameOwnerAttributeSet(owner, tc.attribute)
		if got := inner.SecurityOrigin(); got != tc.want {
			t.Errorf("%s=%q, then %q: origin %+v, want %+v", tc.attribute, tc.value, tc.next, got, tc.want)
		}
	}
}
