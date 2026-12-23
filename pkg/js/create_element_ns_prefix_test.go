package js

import "testing"

// createElementNS takes the element's prefix and namespace from its
// arguments, a null namespace included (Document::createElementNS,
// core/dom/document.cc), and getElementsByTagName matches the qualified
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
