package js

import (
	"strings"
	"testing"
)

// createElementNS takes the element's prefix and namespace from its
// arguments, a null namespace included (Document::createElementNS,
// core/dom/document.cc:1486 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and
// getElementsByTagName matches the qualified
// name.
func TestCreateElementNSPrefixAndNullNamespace(t *testing.T) {
	got := runMarkupScript(t, New(), "", `
		var s = new XMLSerializer();
		log(s.serializeToString(document.createElementNS(null, "p")));
		log(s.serializeToString(document.createElementNS("urn:x", "a:b")));
		var h = document.createElementNS("http://www.w3.org/1999/xhtml", "h:span");
		document.body.appendChild(h);
		log(document.getElementsByTagName("h:span").length);
		log(document.getElementsByTagName("span").length);
		log(h.outerHTML);`)
	want := `<p/>;<a:b xmlns:a="urn:x"/>;1;0;<h:span></h:span>;`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// The reserved prefixes xml and xmlns, and the XMLNS namespace, go only with
// each other (Document::HasValidNamespaceForElements,
// core/dom/document.cc:1778 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1885
// @ feb46ee808abee961e9321277b70b55697d3f8ad). Names are case-sensitive.
func TestCreateElementNSReservedPrefixes(t *testing.T) {
	got := runMarkupScript(t, New(), "", `
		var xml = "http://www.w3.org/XML/1998/namespace";
		var xmlns = "http://www.w3.org/2000/xmlns/";
		[["urn:x", "xml:a"], ["urn:x", "xmlns:a"], ["urn:x", "xmlns"],
		 [xmlns, "a"], [xmlns, "p:a"],
		 [xml, "xml:a"], [xmlns, "xmlns:a"], [xmlns, "xmlns"], ["urn:x", "XML:a"]
		].forEach(function (c) {
			try {
				document.createElementNS(c[0], c[1]);
				log("ok");
			} catch (e) {
				log(e.name);
			}
		});`)
	want := strings.Repeat("NamespaceError;", 5) + strings.Repeat("ok;", 4)
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// createElementNS keeps the case of the prefix, which the reserved prefixes
// are told apart by, and getElementsByTagName finds the element in any case
// (louis14 matches tag names without it).
func TestCreateElementNSPrefixKeepsCase(t *testing.T) {
	got := runMarkupScript(t, New(), "", `
		var a = document.createElementNS("urn:x", "XML:a");
		var h = document.createElementNS("http://www.w3.org/1999/xhtml", "H:span");
		document.body.appendChild(a);
		document.body.appendChild(h);
		var s = new XMLSerializer();
		log(s.serializeToString(a));
		log(h.outerHTML);
		log(document.getElementsByTagName("XML:a").length);
		log(document.getElementsByTagName("h:span").length);
		log(document.body.getElementsByTagName("H:span").length);`)
	want := `<XML:a xmlns:XML="urn:x"/>;<H:span></H:span>;1;1;1;`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
