package html

import (
	"fmt"
	"strings"
	"testing"
)

// parseXHTML parses content as an XHTML document.
func parseXHTML(t *testing.T, content string) *Document {
	t.Helper()
	doc, err := ParseDocument(content, "application/xhtml+xml", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// elementByID returns the element under root whose id is id.
func elementByID(t *testing.T, root *Node, id string) *Node {
	t.Helper()
	n := root.ElementByID(id)
	if n == nil {
		t.Fatalf("no element with id %q", id)
	}
	return n
}

// An XML element's namespace is the one its prefix, or the default namespace,
// is declared as in scope; its local name is the name after the prefix
// (XMLDocumentParser::StartElementNs, core/xml/parser/xml_document_parser.cc:1070
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Outside the XHTML, SVG and
// MathML namespaces TagName holds the namespace too (see Node.TagName).
func TestXMLElementNamespaces(t *testing.T) {
	doc := parseXHTML(t, `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:html="http://www.w3.org/1999/xhtml">
<body>
<p id="default">a</p>
<html:p id="prefixed">b</html:p>
<p id="other" xmlns="http://www.example.com/ns">c<span id="inherited">d</span></p>
<p id="none" xmlns="">e<span id="none-child">f</span></p>
<p id="after">g</p>
<a:b id="self" xmlns:a="urn:self">h</a:b>
<a:b id="outofscope">i</a:b>
<u:v id="undeclared"/>
<svg id="unknown-svg"/>
<svg id="svg" xmlns="http://www.w3.org/2000/svg"><rect id="rect"/><foreignObject><div id="div" xmlns="http://www.w3.org/1999/xhtml"/></foreignObject></svg>
<s:rect id="srect" xmlns:s="http://www.w3.org/2000/svg"/>
</body>
</html>`)
	for _, tc := range []struct{ id, tag, ns string }{
		{"default", "p", XHTMLNamespaceURI},
		{"prefixed", "p", XHTMLNamespaceURI},
		{"other", "{http://www.example.com/ns}p", "http://www.example.com/ns"},
		{"inherited", "{http://www.example.com/ns}span", "http://www.example.com/ns"},
		{"none", "{}p", ""},
		{"none-child", "{}span", ""},
		{"after", "p", XHTMLNamespaceURI},
		{"self", "{urn:self}b", "urn:self"},
		{"outofscope", "{}a:b", ""},
		{"undeclared", "{}u:v", ""},
		{"unknown-svg", "svg", XHTMLNamespaceURI},
		{"svg", "svg", SVGNamespaceURI},
		{"rect", "rect", SVGNamespaceURI},
		{"div", "div", XHTMLNamespaceURI},
		{"srect", "rect", SVGNamespaceURI},
	} {
		n := elementByID(t, doc.Root, tc.id)
		if n.TagName != tc.tag || n.NamespaceURI() != tc.ns {
			t.Errorf("#%s: <%s> in %q, want <%s> in %q", tc.id, n.TagName, n.NamespaceURI(), tc.tag, tc.ns)
		}
	}
	// An end tag closes the element of its qualified name, so the prefixed
	// elements are siblings.
	body := elementByID(t, doc.Root, "default").Parent
	for _, id := range []string{"prefixed", "other", "none", "after", "self"} {
		if got := elementByID(t, doc.Root, id).Parent; got != body {
			t.Errorf("#%s is inside <%s>, want <body>", id, got.TagName)
		}
	}
}

// An XML document that declares no namespace has its elements in none.
func TestXMLElementsWithoutDeclarationsHaveNoNamespace(t *testing.T) {
	doc := parseXHTML(t, `<html><body><p id="p">a</p></body></html>`)
	if n := elementByID(t, doc.Root, "p"); n.NamespaceURI() != "" {
		t.Errorf("namespace = %q, want none", n.NamespaceURI())
	}
}

// An HTML document has no namespace declarations.
func TestHTMLDocumentIgnoresXMLNS(t *testing.T) {
	doc, err := ParseDocument(`<p id="p" xmlns="">a</p>`, "text/html", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := elementByID(t, doc.Root, "p"); n.NamespaceURI() != XHTMLNamespaceURI {
		t.Errorf("namespace = %q, want XHTML", n.NamespaceURI())
	}
}

// A prefixed XHTML script or style is that element, and a script or link in
// a foreign namespace is not (Blink creates HTMLScriptElement,
// HTMLStyleElement and HTMLLinkElement from the qualified name's local name
// and namespace: Document::CreateRawElement, core/dom/document.cc:1295 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestXMLScriptAndStyleByNamespace(t *testing.T) {
	doc, err := ParseDocument(`<html xmlns="http://www.w3.org/1999/xhtml" xmlns:h="http://www.w3.org/1999/xhtml">
<head>
<h:style>p { color: red }</h:style>
<link xmlns="urn:x" rel="stylesheet" href="a.css"/>
<h:script>prefixed()</h:script>
<script xmlns="urn:x">foreign()</script>
<script xmlns="">unnamespaced()</script>
<svg xmlns="http://www.w3.org/2000/svg"><script>svg()</script><style>rect { fill: red }</style></svg>
</head>
<body/>
</html>`, "application/xhtml+xml", func(string) (string, error) { return "p { color: green }", nil }, nil)
	if err != nil {
		t.Fatal(err)
	}
	var sheets []string
	for _, s := range doc.Stylesheets {
		sheets = append(sheets, s.Text)
	}
	if got, want := strings.Join(sheets, "|"), "p { color: red }|rect { fill: red }"; got != want {
		t.Errorf("sheets = %q, want %q", got, want)
	}
	if got, want := strings.Join(doc.Scripts, "|"), "prefixed()|svg()"; got != want {
		t.Errorf("scripts = %q, want %q", got, want)
	}
}

// A clone keeps the namespace and the prefix.
func TestPrefixedElementCloneAndSerialize(t *testing.T) {
	doc := parseXHTML(t, `<a:b id="b" xmlns:a="urn:x"><c xmlns=""></c></a:b>`)
	b := elementByID(t, doc.Root, "b")
	clone := b.CloneNode(true)
	if clone.NamespaceURI() != "urn:x" || clone.Children[0].NamespaceURI() != "" {
		t.Errorf("clone namespaces = %q and %q, want urn:x and none", clone.NamespaceURI(), clone.Children[0].NamespaceURI())
	}
	if got, want := clone.SerializeXML(), `<a:b id="b" xmlns:a="urn:x"><c xmlns=""/></a:b>`; got != want {
		t.Errorf("serialization = %s, want %s", got, want)
	}
}

// XMLSerializer keeps a prefix the context namespace does not already give
// the element (MarkupAccumulator::AppendStartTagOpen,
// core/editing/serializers/markup_accumulator.cc:286 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSerializeXMLPrefixedElements(t *testing.T) {
	doc := parseXHTML(t, `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:s="http://www.w3.org/2000/svg"><body id="body"><h:p>a</h:p><s:rect id="rect"/></body></html>`)
	const (
		xhtml = `xmlns="http://www.w3.org/1999/xhtml"`
		svg   = `xmlns:s="http://www.w3.org/2000/svg"`
	)
	for _, tc := range []struct {
		name string
		node *Node
		want string
	}{
		{"subtree without the declaration", elementByID(t, doc.Root, "rect"),
			`<s:rect ` + svg + ` id="rect"/>`},
		{"declared on an ancestor outside", elementByID(t, doc.Root, "body"),
			`<body ` + xhtml + ` id="body"><p>a</p><s:rect ` + svg + ` id="rect"/></body>`},
		{"declared on an ancestor serialized", elementByID(t, doc.Root, "body").Parent,
			`<html ` + xhtml + ` xmlns:h="http://www.w3.org/1999/xhtml" ` + svg + `><body id="body"><p>a</p><s:rect id="rect"/></body></html>`},
	} {
		if got := tc.node.SerializeXML(); got != tc.want {
			t.Errorf("%s:\ngot  %s\nwant %s", tc.name, got, tc.want)
		}
	}
}

// A reference in an XML document to an entity its internal subset declares is
// replaced by the entity's text, so a namespace declared through one, as
// Adobe Illustrator writes them, is the namespace (Blink's XML parser
// substitutes entities: XML_PARSE_NOENT,
// core/xml/parser/xml_document_parser.cc:835 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :856 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The first declaration of a name
// binds (XML 1.0 §4.2).
func TestXMLInternalSubsetEntities(t *testing.T) {
	doc, err := ParseSVGDocument(`<?xml version="1.0"?>
<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd" [
	<!-- a comment's "quote and ]> end nothing -->
	<!ENTITY % parameter "ignored">
	<!ENTITY ns_svg "http://www.w3.org/2000/svg">
	<!ENTITY ns_svg "urn:second">
	<!ENTITY greater "a > b">
	<!ENTITY twice "&greater;&#38;amp; &greater;">
	<!ENTITY self "x&self;">
	<!ENTITY external SYSTEM "file:///etc/hostname">
]>
<svg xmlns="&ns_svg;" id="root"><desc id="text" title="&twice; &self; &external; &amp;lt;">&twice;</desc><style id="style">&greater;<![CDATA[&greater;]]></style></svg>`)
	if err != nil {
		t.Fatal(err)
	}
	root := elementByID(t, doc.Root, "root")
	if got := root.NamespaceURI(); got != SVGNamespaceURI {
		t.Errorf("root namespace = %q, want SVG", got)
	}
	if len(doc.Root.Children) != 1 {
		t.Errorf("document has %d children, want the root element alone", len(doc.Root.Children))
	}
	desc := elementByID(t, doc.Root, "text")
	title, _ := desc.GetAttribute("title")
	if want := "a > b& a > b x&self; &external; &lt;"; title != want {
		t.Errorf("attribute = %q, want %q", title, want)
	}
	if got, want := desc.Children[0].Text, "a > b& a > b"; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	if got, want := doc.Stylesheets, "a > b&greater;"; len(got) != 1 || got[0].Text != want {
		t.Errorf("stylesheets = %+v, want one of %q", got, want)
	}
}

// Entities that expand into one another without bound stop expanding.
func TestXMLEntityExpansionIsBounded(t *testing.T) {
	var subset strings.Builder
	subset.WriteString(`<!ENTITY e0 "">`)
	for i := 1; i <= 9; i++ {
		fmt.Fprintf(&subset, `<!ENTITY e%d "%s">`, i, strings.Repeat(fmt.Sprintf("&e%d;", i-1), 10))
	}
	subset.WriteString(`<!ENTITY big "` + strings.Repeat("x", 1<<10) + `">`)
	doc := parseXHTML(t, `<!DOCTYPE html [`+subset.String()+`]><html xmlns="http://www.w3.org/1999/xhtml"><body id="b" title="&e9;">`+strings.Repeat("&big;", 1<<15)+`</body></html>`)
	body := elementByID(t, doc.Root, "b")
	if got := len(body.Children[0].Text); got >= 1<<25 {
		t.Errorf("text is %d bytes, want expansion stopped short of %d", got, 1<<25)
	}
}

// An HTML document's internal subset declares nothing.
func TestHTMLDoctypeDeclaresNoEntities(t *testing.T) {
	doc, err := ParseDocument(`<!DOCTYPE html [<!ENTITY e "x">]><body id="b" title="&e;">`, "text/html", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := elementByID(t, doc.Root, "b").GetAttribute("title"); got != "&e;" {
		t.Errorf("attribute = %q, want &e;", got)
	}
}

// No check for a built-in element matches one of another namespace with the
// same local name, and it keeps its qualified name.
func TestForeignElementTagNames(t *testing.T) {
	doc := parseXHTML(t, `<html xmlns="http://www.w3.org/1999/xhtml" xmlns:x="urn:x">
<body><x:br id="br"/><circle id="circle" xmlns="urn:x"/><math id="math" xmlns="http://www.w3.org/1998/Math/MathML"/></body>
</html>`)
	for _, tc := range []struct{ id, tag, name string }{
		{"br", "{urn:x}br", "x:br"},
		{"circle", "{urn:x}circle", "circle"},
		{"math", "math", "math"},
	} {
		n := elementByID(t, doc.Root, tc.id)
		for _, m := range []*Node{n, n.CloneNode(true)} {
			if m.TagName != tc.tag || m.QualifiedName() != tc.name {
				t.Errorf("#%s: TagName %q and name %q, want %q and %q", tc.id, m.TagName, m.QualifiedName(), tc.tag, tc.name)
			}
		}
	}
	// An HTML serialization names it by its qualified name too.
	body := elementByID(t, doc.Root, "br").Parent
	if got, want := body.Serialize(), `<x:br id="br"></x:br><circle id="circle" xmlns="urn:x"></circle><math id="math" xmlns="http://www.w3.org/1998/Math/MathML"></math>`; got != want {
		t.Errorf("serialized %q, want %q", got, want)
	}
}
