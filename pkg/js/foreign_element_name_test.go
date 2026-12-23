package js

import (
	"testing"

	"louis14/pkg/html"
)

// The names a script reads of an element in no HTML, SVG or MathML namespace
// are its own: localName is the local name, tagName and nodeName the
// qualified name, upper-cased for an HTML element alone (Element::nodeName,
// core/dom/element.cc:4191 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :4275 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and both serializations write the
// qualified name.
func TestForeignElementNames(t *testing.T) {
	got := runMarkupScript(t, New(), `<div id="box"></div>`, `
		var serializer = new XMLSerializer();
		var box = document.getElementById("box");
		var elements = [
			document.createElementNS(null, "circle"),
			document.createElementNS("urn:x", "br"),
			document.createElementNS("urn:x", "a:br"),
			document.createElementNS("http://www.w3.org/2000/svg", "circle"),
			document.createElement("br")
		];
		elements.forEach(function (e) {
			box.appendChild(e);
			log(e.localName + " " + e.tagName + " " + e.nodeName + " " + serializer.serializeToString(e));
		});
		log(box.innerHTML);
		log(document.querySelectorAll("br").length);
		log(document.querySelector("circle") === elements[0]);
		log(elements[1].matches("br"));
		log(document.getElementsByTagName("br").length);
		log(document.getElementsByTagName("a:br").length);`)
	want := `circle circle circle <circle/>;` +
		`br br br <br xmlns="urn:x"/>;` +
		`br a:br a:br <a:br xmlns:a="urn:x"/>;` +
		`circle circle circle <circle xmlns="http://www.w3.org/2000/svg"/>;` +
		`br BR BR <br xmlns="http://www.w3.org/1999/xhtml" />;` +
		`<circle></circle><br></br><a:br></a:br><circle></circle><br>;` +
		`3;true;true;2;1;`
	if got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

// An XML document's innerHTML is parsed by the XML parser
// (XMLDocumentParser::ParseDocumentFragment,
// core/xml/parser/xml_document_parser.cc:541 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :562 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so an HTML name does not break
// out of the context's namespace: the <span> stays an SVG element, whose
// tagName is not upper-cased.
func TestInnerHTMLInXMLDocumentKeepsContextNamespace(t *testing.T) {
	doc, err := html.ParseDocument(`<html xmlns="http://www.w3.org/1999/xhtml"><body>
<div id="log"></div><svg xmlns="http://www.w3.org/2000/svg" id="s"></svg></body></html>`, "application/xhtml+xml", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc.Scripts = append(doc.Scripts, `var s = document.getElementById("s");
s.innerHTML = "<span></span>";
document.getElementById("log").textContent = s.firstChild.tagName;`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	if got := getTextContent(doc.Root.ElementByID("log")); got != "span" {
		t.Errorf("tagName %q, want %q", got, "span")
	}
}

// The shadow host names are matched by local name, whatever the namespace,
// while a custom element is one of the HTML namespace
// (html.Node.CanAttachShadowRoot).
func TestAttachShadowOnForeignElements(t *testing.T) {
	runShadowScript(t, `
		for (const [namespace, name] of [["urn:x", "div"], ["urn:x", "a:span"], [null, "div"]]) {
			var root = document.createElementNS(namespace, name).attachShadow({mode: "open"});
			check(root.mode, "open", namespace + " " + name);
		}
		for (const [namespace, name] of [["urn:x", "video"], ["urn:x", "my-element"], [null, "my-element"]]) {
			var element = document.createElementNS(namespace, name);
			throws(() => element.attachShadow({mode: "open"}), "NotSupportedError", namespace + " " + name);
		}
	`)
}
