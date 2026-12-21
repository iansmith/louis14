package js

import "testing"

// LOU-1222 (fecolormatrix-special-value): XMLSerializer.serializeToString
// serializes a node as XML (XMLSerializer::serializeToString, core/xml/
// xml_serializer.cc:29-34 → MarkupAccumulator with SerializationType::kXml,
// core/editing/serializers/markup_accumulator.cc:237-405 and
// markup_formatter.cc:358-366, :435-444 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Attributes are written in
// name order here: html.Node does not keep their source order.
func TestXMLSerializer_SerializeToString(t *testing.T) {
	for _, tc := range []struct{ name, markup, node, want string }{
		{
			// The default namespace is declared on the element that
			// introduces it; SVG names keep their case; an element with
			// no children self-closes.
			"svg in html",
			`<svg id="n" viewBox="0 0 10 10" width="10"><defs><linearGradient id="g"><stop offset="0%"></stop></linearGradient>` +
				`<filter filterUnits="objectBoundingBox" id="f"><feColorMatrix type="matrix" values="1 0"></feColorMatrix></filter></defs><rect fill="url(#g)"></rect></svg>`,
			`document.getElementById("n")`,
			`<svg xmlns="http://www.w3.org/2000/svg" id="n" viewBox="0 0 10 10" width="10"><defs><linearGradient id="g"><stop offset="0%"/></linearGradient>` +
				`<filter filterUnits="objectBoundingBox" id="f"><feColorMatrix type="matrix" values="1 0"/></filter></defs><rect fill="url(#g)"/></svg>`,
		},
		{
			"an xmlns attribute that matches is the declaration",
			`<div id="n"><svg xmlns="http://www.w3.org/2000/svg"></svg></div>`,
			`document.getElementById("n").firstChild`,
			`<svg xmlns="http://www.w3.org/2000/svg"/>`,
		},
		{
			// An HTML void element self-closes with a space; another empty
			// HTML element keeps its end tag.
			"html",
			`<div id="n">a &amp; b &lt; c<br><span title="x&quot;y"></span></div>`,
			`document.getElementById("n")`,
			`<div xmlns="http://www.w3.org/1999/xhtml" id="n">a &amp; b &lt; c<br /><span title="x&quot;y"></span></div>`,
		},
		{
			"a namespace change inside the subtree is declared there",
			`<p id="n"><svg><foreignObject><b></b></foreignObject></svg></p>`,
			`document.getElementById("n")`,
			`<p xmlns="http://www.w3.org/1999/xhtml" id="n"><svg xmlns="http://www.w3.org/2000/svg"><foreignObject><b xmlns="http://www.w3.org/1999/xhtml"></b></foreignObject></svg></p>`,
		},
		{
			"an xlink attribute declares its prefix",
			`<svg id="n"><use xlink:href="#a"></use></svg>`,
			`document.getElementById("n").firstChild`,
			`<use xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" xlink:href="#a"/>`,
		},
		{
			"white space in an attribute value is a character reference",
			`<i id="n" title="a&#10;b&#9;c&#13;d&gt;e"></i>`,
			`document.getElementById("n")`,
			`<i xmlns="http://www.w3.org/1999/xhtml" id="n" title="a&#10;b&#9;c&#13;d&gt;e"></i>`,
		},
		{
			// An HTML element's xmlns attribute is in no namespace: it
			// is no declaration to drop (MatchesDefaultNsDeclaration by
			// kNamespaceUri, markup_accumulator.cc:67-84, :260-268).
			"an html element keeps its xmlns attribute",
			`<div id="n" xmlns="foo"></div>`,
			`document.getElementById("n")`,
			`<div xmlns="http://www.w3.org/1999/xhtml" id="n" xmlns="foo"></div>`,
		},
		{
			"a foreign element's xmlns attribute that disagrees is dropped",
			`<div id="n"><svg xmlns="foo"></svg></div>`,
			`document.getElementById("n").firstChild`,
			`<svg xmlns="http://www.w3.org/2000/svg"/>`,
		},
		{
			"text",
			`<i id="n">a&lt;b</i>`,
			`document.getElementById("n").firstChild`,
			`a&lt;b`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runMarkupScript(t, New(), tc.markup,
				`document.getElementById("log").textContent = new XMLSerializer().serializeToString(`+tc.node+`);`)
			if got != tc.want {
				t.Errorf("serializeToString =\n %s\nwant\n %s", got, tc.want)
			}
		})
	}
}

// serializeToString's argument is a Node.
func TestXMLSerializer_NotANode(t *testing.T) {
	got := runMarkupScript(t, New(), "", `
		try { new XMLSerializer().serializeToString({}); log("no exception"); }
		catch (e) { log(e instanceof TypeError); }`)
	if want := "true;"; got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}
