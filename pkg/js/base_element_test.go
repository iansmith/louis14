package js

import (
	"testing"

	"louis14/pkg/html"
)

// A <base> a script adds, changes or removes updates the document base URL
// (HTMLBaseElement::ParseAttribute, InsertedInto and RemovedFrom,
// core/html/html_base_element.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestBaseElement_ScriptUpdatesDocumentBaseURL(t *testing.T) {
	const make = `var b = document.createElement("base"); b.setAttribute("href", "sub/");`
	const add = make + `document.head.appendChild(b);`
	for _, c := range []struct{ name, script, want string }{
		{"not connected", make + `b.setAttribute("href", "x/"); b.href = "y/";`, ""},
		{"appended", add, "sub"},
		{"setAttribute", add + `b.setAttribute("href", "other/");`, "other"},
		{"href setter", add + `b.href = "other/";`, "other"},
		{"removeAttribute", add + `b.removeAttribute("href");`, ""},
		{"removed", add + `b.remove();`, ""},
		{"removeChild", add + `document.head.removeChild(b);`, ""},
		{"replaced", add + `var p = document.createElement("p"); document.head.replaceChild(p, b);`, ""},
		{"innerHTML", `document.body.innerHTML = '<div><base href="sub/"></div>';`, "sub"},
		{"innerHTML removing", add + `document.head.innerHTML = "";`, ""},
		{"textContent removing", add + `document.head.textContent = "";`, ""},
		{"inserted before", add + `var c = document.createElement("base"); c.setAttribute("href", "first/");
			document.head.insertBefore(c, b);`, "first"},
	} {
		doc := parseHTML(t, `<head></head><body></body>`)
		doc.Scripts = append(doc.Scripts, c.script)
		if err := New().Execute(doc); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if doc.BaseDir != c.want {
			t.Errorf("%s: base = %q, want %q", c.name, doc.BaseDir, c.want)
		}
	}
}

// base.href completes the attribute against the fallback base URL, not the
// base URL it sets itself (HTMLBaseElement::href).
func TestBaseElement_HrefResolvesAgainstFallbackBase(t *testing.T) {
	doc, err := html.ParseDocumentWithBaseURL(`<base id="b" href="x/"><base id="c" href="y/"><div id="log"></div>`,
		"text/html", "http://example.com/d/", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc.Scripts = append(doc.Scripts, `document.getElementById("log").textContent =
		document.getElementById("b").href + " " + document.getElementById("c").href;`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	const want = "http://example.com/d/x/ http://example.com/d/y/"
	if got := getTextContent(doc.Root.ElementByID("log")); got != want {
		t.Errorf("base.href = %q, want %q", got, want)
	}
}
