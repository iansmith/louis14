package html

import (
	"slices"
	"testing"
)

// The document base URL is the first <base href> in tree order, completed
// against the fallback base URL (Document::ProcessBaseElement and
// Document::UpdateBaseURL, core/dom/document.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad). louis14 keeps it as
// Document.BaseDir.
func TestBaseElement_DocumentBaseURL(t *testing.T) {
	for _, c := range []struct{ name, markup, fallback, want string }{
		{"no base", ``, "", ""},
		{"no base with a fallback", ``, "a", "a"},
		{"relative", `<base href="sub/">`, "", "sub"},
		{"relative file", `<base href="sub/page.html">`, "", "sub"},
		{"relative to the fallback", `<base href="../x/">`, "a/b", "a/x"},
		{"root-relative", `<base href="/images/">`, "a", "/images/"},
		{"absolute", `<base href="http://example.com/s/">`, "a", "http://example.com/s/"},
		{"empty", `<base href="">`, "a", "a"},
		{"whitespace-padded", "<base href=\" \t\nsub/ \r\f\">", "", "sub"},
		{"data", `<base href="data:text/html,x">`, "a", "a"},
		{"javascript", `<base href="JavaScript:void(0)">`, "a", "a"},
		{"first of two", `<base href="one/"><base href="two/">`, "", "one"},
		{"first without href", `<base target="_blank"><base href="two/">`, "", "two"},
		{"first href empty", `<base href=""><base href="two/">`, "a", "a"},
		{"in the body", `<body><div><base href="sub/"></div>`, "", "sub"},
		{"in a template", `<template><base href="sub/"></template>`, "", ""},
		{"in svg", `<svg><base href="sub/"></base></svg>`, "", ""},
		{"in a shadow tree", `<div><template shadowrootmode="open"><base href="sub/"></template></div>`, "", ""},
	} {
		doc, err := ParseDocumentWithBaseURL(c.markup, "text/html", c.fallback, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if doc.BaseDir != c.want {
			t.Errorf("%s: base = %q, want %q", c.name, doc.BaseDir, c.want)
		}
		if got := doc.FallbackBaseURL(); got != c.fallback {
			t.Errorf("%s: fallback base = %q, want %q", c.name, got, c.fallback)
		}
	}
}

// The parser completes a <link> or <script> URL against the base in force
// when it meets the element.
func TestBaseElement_ParserLoadsAgainstBaseInForce(t *testing.T) {
	var sheets, scripts []string
	doc, err := ParseDocument(
		`<link rel="stylesheet" href="a.css"><script src="a.js"></script>`+
			`<base href="sub/">`+
			`<link rel="stylesheet" href="b.css"><script src=" b.js "></script>`,
		"text/html",
		func(uri string) (string, error) { sheets = append(sheets, uri); return "p{}", nil },
		func(uri string) (string, error) { scripts = append(scripts, uri); return "1", nil },
	)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a.css", "sub/b.css"}; !slices.Equal(sheets, want) {
		t.Errorf("sheets fetched = %q, want %q", sheets, want)
	}
	if want := []string{"a.js", "sub/b.js"}; !slices.Equal(scripts, want) {
		t.Errorf("scripts fetched = %q, want %q", scripts, want)
	}
	var hrefs []string
	for _, s := range doc.Stylesheets {
		hrefs = append(hrefs, s.Href)
	}
	if want := []string{"a.css", "b.css"}; !slices.Equal(hrefs, want) {
		t.Errorf("sheet hrefs = %q, want %q (the attribute)", hrefs, want)
	}
}

// A <link>'s sheet is not loaded when its href completes to no URL: under a
// base nothing is relative to, or empty (LinkStyle::LoadStylesheetIfNeeded,
// core/html/link_style.cc:259-265, the same lines @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Handed to the fetcher, "" would
// name the fetcher's own base, the page.
func TestBaseElement_LinkWithNoURLIsNotFetched(t *testing.T) {
	for _, c := range []struct{ name, markup, fallback string }{
		{"relative under a data: base", `<link rel="stylesheet" href="a.css">`, "data:text/html,x"},
		{"relative under about:blank", `<link rel="stylesheet" href="a.css">`, "about:blank"},
		{"empty href", `<link rel="stylesheet" href="">`, "sub"},
		{"href of spaces", `<link rel="stylesheet" href=" ">`, ""},
	} {
		var fetched []string
		doc, err := ParseDocumentWithBaseURL(c.markup, "text/html", c.fallback,
			func(uri string) (string, error) { fetched = append(fetched, uri); return "p{}", nil }, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(fetched) != 0 {
			t.Errorf("%s: fetched %q, want no fetch", c.name, fetched)
		}
		if len(doc.Stylesheets) != 0 {
			t.Errorf("%s: %d sheets, want none", c.name, len(doc.Stylesheets))
		}
	}
}

// A <script> whose src completes to no URL is not fetched, and its inline
// text does not run in its place: the element is an external script from its
// src on (ScriptLoader::PrepareScript, core/script/script_loader.cc:798-809 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :794-805 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestBaseElement_ScriptWithNoURLIsNotFetched(t *testing.T) {
	for _, fallback := range []string{"data:text/html,x", "about:blank"} {
		var fetched []string
		doc, err := ParseDocumentWithBaseURL(`<script src="a.js">inline()</script>`, "text/html", fallback, nil,
			func(uri string) (string, error) { fetched = append(fetched, uri); return "fetched()", nil })
		if err != nil {
			t.Fatalf("%s: %v", fallback, err)
		}
		if len(fetched) != 0 {
			t.Errorf("%s: fetched %q, want no fetch", fallback, fetched)
		}
		if len(doc.Scripts) != 0 {
			t.Errorf("%s: scripts = %q, want none", fallback, doc.Scripts)
		}
	}
}

// Adding, moving and removing a <base> through the node API updates the
// document base URL (HTMLBaseElement::InsertedInto and RemovedFrom,
// core/html/html_base_element.cc @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestBaseElement_TreeMutation(t *testing.T) {
	doc, err := ParseDocumentWithBaseURL(`<body></body>`, "text/html", "a", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	body := bodyOf(doc)
	element := func(tag string, attrs map[string]string) *Node {
		return &Node{Type: ElementNode, TagName: tag, Attributes: attrs}
	}
	base := func(href string) *Node { return element("base", map[string]string{"href": href}) }
	want := func(step, base string) {
		t.Helper()
		if doc.BaseDir != base {
			t.Errorf("%s: base = %q, want %q", step, doc.BaseDir, base)
		}
	}

	detached := element("div", map[string]string{})
	detached.AddChild(base("detached/"))
	want("base in a detached element", "a")

	body.AddChild(detached)
	want("its subtree connected", "a/detached")

	first := base("first/")
	body.InsertBefore(first, detached)
	want("an earlier base inserted", "a/first")

	body.RemoveChild(first)
	want("the earlier base removed", "a/detached")

	body.RemoveChild(detached)
	want("the last base removed", "a")

	body.AddChild(base("again/"))
	doc.RemoveChildren(body)
	want("the children removed", "a")
}

// Removing a shadow host forgets the base URLs its shadow tree's sheets were
// made with: reinserting it makes them anew.
func TestBaseElement_ReinsertedShadowStyle(t *testing.T) {
	doc, err := ParseDocumentWithBaseURL(
		`<div id="host"><template shadowrootmode="open"><style>p{}</style></template></div>`,
		"text/html", "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	style := doc.ShadowRoots()[0].RootNode().Children[0]
	pinned := func() bool { return style.styleSheetBase != nil }
	doc.Root.AddChild(&Node{Type: ElementNode, TagName: "base", Attributes: map[string]string{"href": "sub/"}})
	if !pinned() {
		t.Fatal("the base change did not keep the shadow sheet's base URL")
	}
	host := doc.Root.ElementByID("host")
	parent := host.Parent
	parent.RemoveChild(host)
	parent.AddChild(host)
	if pinned() {
		t.Error("the reinserted shadow <style> kept the base URL of the removed sheet")
	}
}

// The nodes of an insertion are told of it in tree order, one inserted node
// after the other, so the base URL changes when the first <base> of the
// inserted node that holds the document's new <base href> is told: a <style>
// told before that made its sheet with the old base URL, one told after it
// makes it with the new (ContainerNode::InsertNodeVector and
// NotifyNodeInsertedInternal, core/dom/container_node.cc:398-428 and
// 1402-1433 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// HTMLStyleElement::InsertedInto, core/html/html_style_element.cc:71-82 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestBaseElement_StyleInsertedWithBase(t *testing.T) {
	for _, c := range []struct {
		name, markup string
		newBase      []string // the ids of the <style>s made with the new base URL
	}{
		{"one subtree",
			`<div><style id="before"></style><base href="sub/"><style id="after"></style>` +
				`<p><style id="nested"></style></p></div>`,
			[]string{"after", "nested"}},
		{"a base with no href first in the subtree",
			`<div><base target="t"><style id="between"></style><base href="sub/"></div>`,
			[]string{"between"}},
		{"sibling nodes",
			`<base target="t"><style id="before"></style><base href="sub/"><style id="after"></style>`,
			[]string{"after"}},
		{"a later sibling node",
			`<p><base href="sub/"></p><style id="after"></style><div><style id="nested"></style></div>`,
			[]string{"after", "nested"}},
		// The element with the id "host" hosts <style id="shadow">.
		{"a shadow tree after the base",
			`<div><base href="sub/"><span id="host"></span></div>`,
			[]string{"shadow"}},
		{"a shadow tree before the base",
			`<div><span id="host"><style id="slotted"></style></span><base href="sub/"><style id="after"></style></div>`,
			[]string{"after"}},
	} {
		doc, err := ParseDocumentWithBaseURL(`<head><style id="existing"></style></head><body></body>`, "text/html", "a", nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		body := bodyOf(doc)
		children, err := ParseFragmentInContext(c.markup, body, false)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		for _, child := range children {
			child.Parent = body
			if host := child.ElementByID("host"); host != nil {
				appendElement(attachOpenShadow(t, doc, host).RootNode(), "style", "shadow")
			}
		}
		body.Children = children
		body.ChildrenChanged()
		if doc.BaseDir != "a/sub" {
			t.Fatalf("%s: base = %q, want %q", c.name, doc.BaseDir, "a/sub")
		}
		var got []string
		var walk func(n *Node)
		walk = func(n *Node) {
			if n.HasHTMLTagName("style") {
				if n.styleSheetBase == nil {
					got = append(got, n.Attributes["id"])
				} else if *n.styleSheetBase != "a" {
					t.Errorf("%s: <style id=%s> kept base URL %q, want the old one, %q", c.name, n.Attributes["id"], *n.styleSheetBase, "a")
				}
			}
			n.ForEachShadowIncludingChild(walk)
		}
		walk(doc.Root)
		if !slices.Equal(got, c.newBase) {
			t.Errorf("%s: the <style>s with the new base URL are %q, want %q", c.name, got, c.newBase)
		}
	}
}
