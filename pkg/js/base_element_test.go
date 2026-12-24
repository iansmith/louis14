package js

import (
	"slices"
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
	// The script's tail: the href of b for each value of the array before it.
	const each = `.forEach(function (v) { b.setAttribute("href", v); got.push(b.href); });`
	for _, c := range []struct{ name, fallback, markup, script, want string }{
		{"two bases", abs, `<base id="b" href="x/"><base id="c" href="y/">`,
			`var got = [document.getElementById("b").href, document.getElementById("c").href];`,
			"http://example.com/d/x/ http://example.com/d/y/"},
		{"no path", abs, ``, `var b = document.createElement("base"), got = [b.href];
			["", " #x "]` + each,
			"http://example.com/d/ http://example.com/d/ http://example.com/d/#x"},
		{"relative directory", "sub", ``, `var b = document.createElement("base"), got = [b.href];
			["#x", "y/", "p.html"]` + each,
			"sub/ sub/#x sub/y/ sub/p.html"},
		// A last segment of dots names a directory, which keeps its slash
		// (the URL Standard's path state; KURL's DoPartialPathInternal,
		// url/url_canon_path.cc:181 @
		// feb46ee808abee961e9321277b70b55697d3f8ad).
		{"dot segments", "a/b", ``, `var b = document.createElement("base"), got = [];
			[".", "..", "y/..", "../.."]` + each,
			"a/b/ a/ a/b/ ./"},
		{"dot segments at the top", "", ``, `var b = document.createElement("base"), got = [];
			[".", ".."]` + each,
			"./ ../"},
		// A directory whose last segment is empty already ends in the slash
		// of that segment (urlpkg.ResolveBaseDir of "a//x.html").
		{"empty last segment", "a//", ``, `var b = document.createElement("base"), got = [b.href];
			["#x", "y/", "p.html"]` + each,
			"a// a//#x a//y/ a//p.html"},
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
// the loaded document, before or after the src was set to the URL it was
// loaded from (HTMLFrameElementBase::SetLocation,
// core/html/html_frame_element_base.cc:220-224 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :205-209 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestBaseElement_FrameSrcSetAgainAndBaseChange(t *testing.T) {
	const addBase = `var b = document.createElement("base"); b.setAttribute("href", "sub/"); document.head.appendChild(b);`
	const setSrc = `var f = document.querySelector("iframe"); f.src = "child.html";`
	const setAndRemoveSrcdoc = `var f = document.querySelector("iframe"); f.setAttribute("srcdoc", "<p>x</p>"); f.removeAttribute("srcdoc");`
	for _, c := range []struct {
		name    string
		scripts []string // with a layout pass between them
		kept    bool
	}{
		{"base added", []string{addBase}, true},
		{"src set again", []string{setSrc}, true},
		{"base added, src set again", []string{addBase + setSrc}, false},
		{"base added, layout, src set again", []string{addBase, setSrc}, false},
		{"src set again, base added", []string{setSrc + addBase}, true},
		{"src set again, layout, base added", []string{setSrc, addBase}, true},
		{"src set again twice, layout, base added", []string{setSrc + setSrc, addBase}, true},
		// A srcdoc that is removed sets the location to the src again
		// (HTMLFrameElementBase::ParseAttribute,
		// core/html/html_frame_element_base.cc:111-130 @
		// feb46ee808abee961e9321277b70b55697d3f8ad, :94-113 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"srcdoc set and removed", []string{setAndRemoveSrcdoc}, true},
		{"base added, srcdoc set and removed", []string{addBase + setAndRemoveSrcdoc}, false},
		{"base added, layout, srcdoc set and removed", []string{addBase, setAndRemoveSrcdoc}, false},
		// An <iframe>'s data attribute is no location of its.
		{"base added, layout, data set", []string{addBase, `document.querySelector("iframe").setAttribute("data", "x");`}, true},
	} {
		doc := parseHTML(t, `<head></head><body><iframe src="child.html"></iframe></body>`)
		var fetched []string
		e := layout.NewLayoutEngine(400, 400)
		e.SetDocumentFetcher(func(uri string) (string, string, error) {
			fetched = append(fetched, uri)
			return `<p>child</p>`, "", nil
		})
		e.Layout(doc)
		for i, script := range c.scripts {
			if i > 0 {
				e.Layout(doc)
			}
			doc.Scripts = []string{script}
			if err := New().Execute(doc); err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
		}
		owner := findElement(doc.Root, "iframe")
		if kept := layout.CurrentContentDocument(owner, doc.BaseDir) != nil; kept != c.kept {
			t.Errorf("%s: content document kept = %v after the scripts, want %v", c.name, kept, c.kept)
		}
		e.Layout(doc)
		want := []string{"child.html"}
		if !c.kept {
			want = append(want, "sub/child.html")
		}
		if !slices.Equal(fetched, want) {
			t.Errorf("%s: fetched %q, want %q", c.name, fetched, want)
		}
	}
}

// A <base> in a tree that is in no document is none of any document's: its
// href attribute changes no base URL (HTMLBaseElement::ParseAttribute asks
// IsInDocumentTree, core/html/html_base_element.cc:36-46 @
// feb46ee808abee961e9321277b70b55697d3f8ad; at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :36-43, the document processes
// its <base> elements for any and finds only those in its tree), and its
// href is completed
// against the fallback base URL of its node document, the script's for an
// element a custom element constructor made
// (V8HTMLConstructor::HtmlConstructor, bindings/core/v8/
// v8_html_constructor.cc:129 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :134 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestBaseElement_InConstructorMadeElement(t *testing.T) {
	doc, err := html.ParseDocumentWithBaseURL(`<div id="log"></div>`, "text/html", "a", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc.Scripts = append(doc.Scripts, `
		class A extends HTMLElement {}
		customElements.define("x-a", A);
		var el = new A();
		el.innerHTML = '<base href="x/">';
		var b = el.firstChild, got = [b.href];
		b.setAttribute("href", "y/"); got.push(b.href);
		b.href = "z/"; got.push(b.href);
		b.removeAttribute("href"); got.push(b.href);
		document.getElementById("log").textContent = got.join(" ");`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	if got, want := getTextContent(doc.Root.ElementByID("log")), "a/x/ a/y/ a/z/ a/"; got != want {
		t.Errorf("base.href = %q, want %q", got, want)
	}
	if doc.BaseDir != "a" {
		t.Errorf("base = %q, want %q: the <base> is in no document", doc.BaseDir, "a")
	}
}

// A <style> that innerHTML inserts after a <base> makes its sheet with the
// new base URL; the sheet made before keeps the old one
// (ContainerNode::InsertNodeVector, core/dom/container_node.cc:398-428 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestBaseElement_StyleInsertedWithBaseByInnerHTML(t *testing.T) {
	doc := parseHTML(t, `<head><style>p{}</style></head><body></body>`)
	doc.Scripts = append(doc.Scripts, `document.body.innerHTML = '<div><base href="sub/"><style>q{}</style></div>';`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	doc.UpdateActiveStyleSheets()
	if len(doc.Stylesheets) != 2 {
		t.Fatalf("%d sheets, want 2", len(doc.Stylesheets))
	}
	if base, ok := doc.Stylesheets[0].CreationBaseURL(); !ok || base != "" {
		t.Errorf("the sheet made before the <base> has base URL %q (kept = %v), want the old one kept", base, ok)
	}
	if base, ok := doc.Stylesheets[1].CreationBaseURL(); ok {
		t.Errorf("the inserted sheet kept base URL %q, want the document's", base)
	}
}
