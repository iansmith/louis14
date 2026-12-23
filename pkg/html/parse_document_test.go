package html

import "testing"

// ParseDocument parses by the document's MIME type and not by its bytes: in
// an XML document every element and text stays where it is written and
// nothing is implied (Document::CreateParser, core/dom/document.cc:
// 3586-3620 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestParseDocument(t *testing.T) {
	const page = `<!DOCTYPE html><html xmlns="http://www.w3.org/1999/xhtml"><title>t</title>text<p/>x</html>`
	const prolog = `<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><title>t</title>text<p/>x</html>`
	const xml = `document(html(title("t") "text" p "x"))`
	const html = `document(html(head(title("t")) body("text" p "x")))`
	for _, tc := range []struct{ name, src, mimeType, want string }{
		{"XHTML", page, "application/xhtml+xml", xml},
		{"XML", page, "text/xml", xml},
		{"with parameters", page, "Application/XHTML+XML; charset=utf-8", xml},
		{"XHTML with a prolog", prolog, "application/xhtml+xml", xml},
		{"HTML", page, "text/html", html},
		{"HTML with a prolog", prolog, "text/html", html},
		{"not known", page, "", html},
		{"not known, with a prolog", prolog, "", xml},
		{"text in an XML document's head", `<html><head><title>t</title>prose</head><body>b</body></html>`, "application/xhtml+xml",
			`document(html(head(title("t") "prose") body("b")))`},
		{"text in an HTML document's head", `<!doctype html><head><title>x</title>Hello`, "text/html",
			`document(html(head(title("x")) body("Hello")))`},
		// No start tag closes another element, and an end tag closes its own.
		{"XML paragraphs and list items", `<html><body><p><div>a</div>b</p><li><li>c</li>d</li></body></html>`, "text/xml",
			`document(html(body(p(div("a") "b") li(li("c") "d"))))`},
		{"XML void element names", `<html><body><br>x</br>y<br/>z</body></html>`, "text/xml", `document(html(body(br("x") "y" br "z")))`},
		{"XML empty script and style", `<html xmlns="http://www.w3.org/1999/xhtml"><head><script src="a.js"/><style/></head><body>b</body></html>`, "text/xml", `document(html(head(style) body("b")))`},
		{"XML CDATA section", `<html><body><p>a<![CDATA[ <b> > &amp; ]]>c</p></body></html>`, "text/xml", `document(html(body(p("a" "<b> > &amp;" "c"))))`},
		{"XML end tags in literal text", `<html xmlns="http://www.w3.org/1999/xhtml"><head><style>/*<![CDATA[*/ </style> /*]]>*/ <!-- </style> --></style></head><body>b</body></html>`, "text/xml",
			`document(html(head(style("/**/ </style> /**/")) body("b")))`},
		{"XML nested body", "<html><body><div><body>a</body>b</div></body>c</html>\n", "text/xml",
			`document(html(body(div(body("a") "b")) "c"))`},
	} {
		doc, err := ParseDocument(tc.src, tc.mimeType, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := treeShape(doc.Root); got != tc.want {
			t.Errorf("%s\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
}

// Only the HTML parser drops the newline that starts a <pre>.
func TestParseDocumentPreNewline(t *testing.T) {
	for mimeType, want := range map[string]string{"text/html": "a", "application/xhtml+xml": "\na"} {
		doc, err := ParseDocument(`<html><body><pre id="p">`+"\na</pre></body></html>", mimeType, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := doc.Root.ElementByID("p").Children[0].RawText; got != want {
			t.Errorf("%s: the pre holds %q, want %q", mimeType, got, want)
		}
	}
}

// The character data of an XML <style>: comments go, references are decoded,
// and a CDATA section is literal text.
func TestParseDocumentXMLStyle(t *testing.T) {
	for _, tc := range []struct{ src, mimeType, want string }{
		{`<!-- a -->p &gt; b {}`, "text/xml", `p > b {}`},
		{`<![CDATA[ <!-- p &gt; b {} --> ]]>`, "text/xml", ` <!-- p &gt; b {} --> `},
		{`/*<![CDATA[*/ p {} /*]]>*/`, "text/xml", `/**/ p {} /**/`},
		{`<!-- p {} -->`, "text/html", `<!-- p {} -->`},
	} {
		doc, err := ParseDocument(`<html xmlns="http://www.w3.org/1999/xhtml"><head><style id="s">`+tc.src+`</style></head><body></body></html>`, tc.mimeType, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := doc.Root.ElementByID("s").Children[0].Text; got != tc.want {
			t.Errorf("%s as %s: %q, want %q", tc.src, tc.mimeType, got, tc.want)
		}
	}
}

// A fragment is HTML, whatever it starts with.
func TestParseFragmentWithXMLProlog(t *testing.T) {
	nodes, err := ParseFragment(`<?xml version="1.0"?>hello <b>x</b> world`)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 3 || nodes[0].Text != "hello " || nodes[2].Text != " world" {
		t.Errorf("%d nodes, want the two texts and the element", len(nodes))
	}
}
