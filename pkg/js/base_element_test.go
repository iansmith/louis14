package js

import (
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/layout"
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
// base URL it sets itself. With no or an empty href it is the fallback base URL,
// against which a fragment is resolved too; a frame's fallback base URL, a
// directory, keeps its slash (HTMLBaseElement::href,
// core/html/html_base_element.cc:67-92 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestBaseElement_HrefResolvesAgainstFallbackBase(t *testing.T) {
	const abs = "http://example.com/d/"
	for _, c := range []struct{ name, fallback, markup, script, want string }{
		{"two bases", abs, `<base id="b" href="x/"><base id="c" href="y/">`,
			`var got = [document.getElementById("b").href, document.getElementById("c").href];`,
			"http://example.com/d/x/ http://example.com/d/y/"},
		{"no path", abs, ``, `var b = document.createElement("base"), got = [b.href];
			["", " #x "].forEach(function (v) { b.setAttribute("href", v); got.push(b.href); });`,
			"http://example.com/d/ http://example.com/d/ http://example.com/d/#x"},
		{"relative directory", "sub", ``, `var b = document.createElement("base"), got = [b.href];
			["#x", "y/", "p.html"].forEach(function (v) { b.setAttribute("href", v); got.push(b.href); });`,
			"sub/ sub/#x sub/y/ sub/p.html"},
	} {
		doc, err := html.ParseDocumentWithBaseURL(c.markup+`<div id="log"></div>`, "text/html", c.fallback, nil, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		doc.Scripts = append(doc.Scripts, c.script+`document.getElementById("log").textContent = got.join(" ");`)
		if err := New().Execute(doc); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := getTextContent(doc.Root.ElementByID("log")); got != c.want {
			t.Errorf("%s: base.href = %q, want %q", c.name, got, c.want)
		}
	}
}

// A change to the data of a <style>'s text makes a new sheet, even back to the
// data it had (CharacterData::DidModifyData, core/dom/character_data.cc:225-242
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestBaseElement_StyleTextDataChangeDropsItsBaseURL(t *testing.T) {
	doc := parseHTML(t, `<head><style>p{}</style></head><body></body>`)
	doc.Scripts = append(doc.Scripts, `var b = document.createElement("base"); b.setAttribute("href", "sub/");
		document.head.appendChild(b);
		var text = document.querySelector("style").firstChild;
		text.data = "q{}"; text.data = "p{}";`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	doc.UpdateActiveStyleSheets()
	if base, ok := doc.Stylesheets[0].CreationBaseURL(); ok {
		t.Errorf("the sheet kept base URL %q, want the document's", base)
	}
}

// Setting a frame's src again navigates to what it completes to against the
// base URL now, the string being the same or not; a <base> added alone leaves
// the loaded document (HTMLFrameElementBase::SetLocation,
// core/html/html_frame_element_base.cc:205-210 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestBaseElement_FrameSrcSetAgainAfterBaseChange(t *testing.T) {
	const addBase = `var b = document.createElement("base"); b.setAttribute("href", "sub/"); document.head.appendChild(b);`
	const setSrc = `var f = document.querySelector("iframe"); f.src = "child.html";`
	for _, c := range []struct {
		name, script string
		kept         bool
	}{
		{"base added", addBase, true},
		{"src set again", setSrc, true},
		{"base added, src set again", addBase + setSrc, false},
	} {
		doc := parseHTML(t, `<head></head><body><iframe src="child.html"></iframe></body>`)
		e := layout.NewLayoutEngine(400, 400)
		e.SetDocumentFetcher(func(string) (string, string, error) { return `<p>child</p>`, "", nil })
		e.Layout(doc)
		doc.Scripts = append(doc.Scripts, c.script)
		if err := New().Execute(doc); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		owner := findElement(doc.Root, "iframe")
		if kept := layout.CurrentContentDocument(owner, doc.BaseDir) != nil; kept != c.kept {
			t.Errorf("%s: content document kept = %v, want %v", c.name, kept, c.kept)
		}
	}
}
