package js

import (
	"testing"

	"louis14/pkg/html"
)

// getAttributeNS, setAttributeNS, hasAttributeNS and removeAttributeNS
// (Element::getAttributeNS, setAttributeNS, removeAttributeNS and
// hasAttributeNS, core/dom/element.cc:3767, :8461, :8572 and :8614 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestAttributeNS(t *testing.T) {
	// louis14 does not match :lang() yet.
	runChrome159Scenario(t, "attribute_ns", `xml:lang: "nl" true`, `xml:lang: "nl" false`)
}

// The XML parser gives a prefixed attribute the namespace its prefix is
// declared as, and the attribute keeps it when its element is cloned, imported
// or moved out from under the declaration. The log is Chrome 159's.
func TestAttributeNSInXMLDocument(t *testing.T) {
	const markup = `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:p="urn:p">
<body><div id="log"></div><div id="a" p:x="1" xml:lang="en"><span p:y="2" xmlns:r="urn:p" r:own="3"/></div>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:k="http://www.w3.org/1999/xlink"><use id="u" k:href="#a"/></svg></body></html>`
	doc := parseXHTML(t, markup)
	got := runLoggingScript(t, New(), doc, `
		function show(values) { return values.map(function (v) { return JSON.stringify(v); }).join(" "); }
		var U = "urn:p", XL = "http://www.w3.org/1999/xlink", XML = "http://www.w3.org/XML/1998/namespace", XMLNS = "http://www.w3.org/2000/xmlns/";
		var a = document.getElementById("a");
		var span = a.firstChild;
		var use = document.getElementById("u");
		log("parsed: " + show([a.getAttributeNS(U, "x"), a.getAttributeNS(null, "p:x"), a.getAttributeNS(XML, "lang"), span.getAttributeNS(U, "y"), span.getAttributeNS(U, "own"), span.getAttributeNS(U, "none"), a.getAttributeNS(null, "q:z"), document.documentElement.getAttributeNS(XMLNS, "p"), use.getAttributeNS(XL, "href")]));
		log("cloned: " + show([span.cloneNode(false).getAttributeNS(U, "y"), use.cloneNode(false).getAttributeNS(XL, "href"), document.importNode(span, false).getAttributeNS(U, "y")]));
		a.removeChild(span);
		use.parentNode.removeChild(use);
		log("removed: " + show([span.getAttributeNS(U, "y"), use.getAttributeNS(XL, "href")]));`)
	want := `parsed: "1" null "en" "2" "3" null null "urn:p" "#a";cloned: "2" "#a" "2";removed: "2" "#a";`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// XMLSerializer declares the prefixes of namespaced attributes, and leaves an
// attribute in no namespace as it is named. The log is Chrome 159's.
func TestAttributeNSSerialization(t *testing.T) {
	runChrome159Scenario(t, "attribute_serialize")
}

// A parsed prefixed attribute is serialized with a declaration of its prefix
// where the element has left the one it was parsed under. The log is Chrome
// 159's.
func TestAttributeNSSerializationInXMLDocument(t *testing.T) {
	const markup = `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:p="urn:p">
<body><div id="log"></div><div id="a"><span p:y="2"/></div>
<svg xmlns="http://www.w3.org/2000/svg" xmlns:k="http://www.w3.org/1999/xlink"><use id="u" k:href="#a"/></svg></body></html>`
	doc := parseXHTML(t, markup)
	got := runLoggingScript(t, New(), doc, `
		function show(e) { return new XMLSerializer().serializeToString(e); }
		var a = document.getElementById("a");
		var span = a.firstChild;
		var use = document.getElementById("u");
		log("in subtree: " + show(a));
		a.removeChild(span);
		use.parentNode.removeChild(use);
		log("moved: " + show(span));
		log("moved use: " + show(use));`)
	want := `in subtree: <div xmlns="http://www.w3.org/1999/xhtml" id="a"><span xmlns:p="urn:p" p:y="2"></span></div>;` +
		`moved: <span xmlns="http://www.w3.org/1999/xhtml" xmlns:p="urn:p" p:y="2"></span>;` +
		`moved use: <use xmlns="http://www.w3.org/2000/svg" id="u" xmlns:k="http://www.w3.org/1999/xlink" k:href="#a"/>;`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// A <use>'s reference is its href in no namespace, else the XLink one under any
// prefix (SVGAnimatedHref::UseXLink, core/svg/svg_animated_href.cc:71-81 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 159 gives the <use>
// elements with a reference here the width of #r, the others none.
func TestAttributeNSHref(t *testing.T) {
	cases := []struct{ id, set, want string }{
		{"prefixed", `e.setAttributeNS(XL, "xl:href", "#r")`, "#r"},
		{"unprefixed", `e.setAttributeNS(XL, "href", "#r")`, "#r"},
		{"plain-wins", `e.setAttributeNS(XL, "xl:href", "#r2"); e.setAttribute("href", "#r")`, "#r"},
		{"no-namespace", `e.setAttribute("xlink:href", "#r")`, ""},
		{"other-namespace", `e.setAttributeNS("urn:x", "href", "#r")`, ""},
		{"other-then-xlink", `e.setAttributeNS("urn:x", "href", "#r2"); e.setAttributeNS(XL, "xl:href", "#r")`, "#r"},
	}
	script := `var XL = "http://www.w3.org/1999/xlink", e;`
	for _, c := range cases {
		script += `
			e = document.createElementNS("http://www.w3.org/2000/svg", "use");
			e.setAttribute("id", "` + c.id + `");
			` + c.set + `;
			document.body.appendChild(e);`
	}
	doc := parseHTML(t, logMarkup)
	runLoggingScript(t, New(), doc, script)
	for _, c := range cases {
		if got := doc.Root.ElementByID(c.id).HrefString(); got != c.want {
			t.Errorf("%s: HrefString = %q, want %q", c.id, got, c.want)
		}
	}
}

// An SVG <image> starts a load for its href, else its XLink href whatever
// the prefix, and for no other attribute called href.
func TestAttributeNSImageLoad(t *testing.T) {
	runChrome159Scenario(t, "attribute_image_href")
}

// parseXHTML parses markup as an XML document.
func parseXHTML(t *testing.T, markup string) *html.Document {
	t.Helper()
	doc, err := html.ParseDocument(markup, "application/xhtml+xml", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}
