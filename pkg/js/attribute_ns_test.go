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
	doc, err := html.ParseDocument(markup, "application/xhtml+xml", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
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
