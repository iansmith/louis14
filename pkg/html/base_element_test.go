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
