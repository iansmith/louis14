package js

import "testing"

// The names a script reads of an element in no HTML, SVG or MathML namespace
// are its own: localName is the local name, tagName and nodeName the
// qualified name, upper-cased for an HTML element alone (Element::nodeName,
// core/dom/element.cc), and both serializations write the qualified name.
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
