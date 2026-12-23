package html

import (
	"strings"
	"testing"
)

// Every HTML document is html > head, body: the tree builder implies
// whichever of the three the markup leaves out, at the latest at end of
// file. The expected trees are Chrome 157's (--dump-dom).
func TestHTMLTreeBuilder_ImpliedHtmlHeadBody(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		// End of file in each of the early insertion modes.
		{"empty string", ``, `document(html(head body))`},
		{"only a comment", `<!-- c -->`, `document(html(head body))`},
		{"only a doctype", `<!doctype html>`, `document(html(head body))`},
		{"html, then EOF", `<html></html>`, `document(html(head body))`},
		{"head, then EOF", `<head></head>`, `document(html(head body))`},
		{"text in the head", `<!doctype html><head><title>x</title>Hello`, `document(html(head(title("x")) body("Hello")))`},
		{"title, then EOF", `<title>x</title>`, `document(html(head(title("x")) body))`},
		{"explicit html and head content only",
			"<!doctype html>\n<html class=a>\n<title>x</title>\n<link rel=help href=x>\n<style>body{}</style>\n<script>var a</script>\n",
			`document(html(head(title("x") link style("body{}")) body))`},
		{"head content only, no html tag", "<!doctype html>\n<style>body{}</style>\n", `document(html(head(style("body{}")) body))`},
		{"explicit head, then EOF", `<!doctype html><html><head><title>x</title></head></html>`, `document(html(head(title("x")) body))`},

		// A token that is not head content implies what is missing before it.
		{"body content first", `<!doctype html><p>x`, `document(html(head body(p("x"))))`},
		{"body content after html", `<!doctype html><html><p>x`, `document(html(head body(p("x"))))`},
		{"body tag after html", `<!doctype html><html><body><p>x`, `document(html(head body(p("x"))))`},
		{"head content, then body content", `<!doctype html><meta charset=utf-8><div>x</div>`, `document(html(head(meta) body(div("x"))))`},
		{"text after head content, no head tag", "<!doctype html>\n<title>x</title>\n<link rel=help href=x>\nHello <b>b</b>", `document(html(head(title("x") link) body("Hello" b("b"))))`},
		{"text after a style, no head tag", `<!doctype html><style>a{}</style>Hello`, `document(html(head(style("a{}")) body("Hello")))`},
		{"body tag in head", `<!doctype html><head><title>x</title><body class=b>y`, `document(html(head(title("x")) body("y")))`},
		{"body content in head", `<!doctype html><html><head><title>x</title><div>d</div><style>a{}</style>`,
			`document(html(head(title("x")) body(div("d") style("a{}"))))`},

		// Head content after the head goes back into it.
		{"head content after head", `<!doctype html><html><head></head><style>a{}</style><p>x`, `document(html(head(style("a{}")) body(p("x"))))`},
		{"several after head", `<!doctype html><html><head><title>x</title></head><link rel=help href=x><meta name=a><body>y`,
			`document(html(head(title("x") link meta) body("y")))`},
		{"data script before head", `<!doctype html><html><script type="text/plain">d</script>`, `document(html(head(script("d")) body))`},

		// A second html, head or body start tag makes no element.
		{"html tag after head content", `<!doctype html><title>x</title><html lang=en><head><meta charset=utf-8></head><body>y`,
			`document(html(head(title("x") meta) body("y")))`},
		{"second head", `<!doctype html><html><head></head><head><title>t</title></head><body>`, `document(html(head(title("t")) body))`},
		{"html, head and body tags in body", `<!doctype html><body><p>x</p><html lang=fr><head><body id=i>z`, `document(html(head body#i(p("x") "z")))`},
		{"head content after body", `<!doctype html><body>a</body><style>b{}</style>c`, `document(html(head body("a" style("b{}") "c")))`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			if got := treeShape(doc.Root); got != tt.want {
				t.Errorf("tree\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

// A repeated html or body start tag adds the attributes the element does
// not have yet. Chrome 157: <html lang="fr">, <body id="i">.
func TestHTMLTreeBuilder_RepeatedHtmlAndBodyTagsMergeAttributes(t *testing.T) {
	doc, err := Parse(`<!doctype html><html lang=en><body class=a><p>x</p><html lang=fr dir=rtl><body class=b id=i>z`)
	if err != nil {
		t.Fatal(err)
	}
	html := doc.Root.Children[len(doc.Root.Children)-1]
	if html.Attributes["lang"] != "en" || html.Attributes["dir"] != "rtl" {
		t.Errorf("html attributes %v, want lang=en dir=rtl", html.Attributes)
	}
	body := html.Children[len(html.Children)-1]
	if body.TagName != "body" || body.Attributes["class"] != "a" || body.Attributes["id"] != "i" {
		t.Errorf("%s attributes %v, want body class=a id=i", body.TagName, body.Attributes)
	}
}

// An SVG document is XML: nothing is implied.
func TestHTMLTreeBuilder_XMLDocumentImpliesNothing(t *testing.T) {
	doc, err := ParseSVGDocument(`<svg xmlns="http://www.w3.org/2000/svg"><title>t</title></svg>`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := treeShape(doc.Root), `document(svg(title("t")))`; got != want {
		t.Errorf("tree %s, want %s", got, want)
	}
}

// A fragment has no html, head or body of its own, and tags for them make no
// element. The expected nodes are Chrome 157's for div.innerHTML = src.
func TestHTMLTreeBuilder_FragmentImpliesNothing(t *testing.T) {
	tests := []struct{ src, want string }{
		{``, ``},
		{`<title>x</title>`, `title("x")`},
		{`<p>x</p>`, `p("x")`},
		{"\n<style>a{}</style>", `style("a{}")`},
		{"\n<div>x</div>", `div("x")`},
		{` <title>t</title><p>x</p>`, `title("t") p("x")`},
		{"\n<link rel=help href=x>", `link`},
		{"\n<meta name=a>", `meta`},
		{"\n<script>1</script>", `script("1")`},
		{`<html><head><title>t</title></head><body class=b><p>x</p></body></html>`, `title("t") p("x")`},
		{`<p>a</p><style>b{}</style>`, `p("a") style("b{}")`},
		{`<script>1</script><p>x</p>`, `script("1") p("x")`},
		{`text <b>b</b>`, `"text" b("b")`},
		{`<body><p>x</p>`, `p("x")`},
		{`<head><meta name=a>`, `meta`},
	}
	for _, tt := range tests {
		nodes, err := ParseFragment(tt.src)
		if err != nil {
			t.Fatal(err)
		}
		var shapes []string
		for _, n := range nodes {
			if s := treeShape(n); s != "" {
				shapes = append(shapes, s)
			}
		}
		if got := strings.Join(shapes, " "); got != tt.want {
			t.Errorf("fragment %q\n got %s\nwant %s", tt.src, got, tt.want)
		}
	}
	// Leading whitespace is the fragment's first node, not a reason to keep
	// a wrapper.
	nodes, err := ParseFragment("\n<div>x</div>")
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 || nodes[0].Type != TextNode || nodes[1].TagName != "div" {
		t.Errorf("fragment with leading whitespace: %d nodes, want a text node and the div", len(nodes))
	}
}

// html and body tags inside foreign content, or in an XML document, are
// elements like any other: nothing is merged onto the document's html and
// body. Chrome 157 for the XML document (an .xht file): the nested body is
// an element. For the same markup in an HTML document Chrome merges, which
// louis14 does not do yet.
func TestHTMLTreeBuilder_HtmlAndBodyTagsInForeignContent(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"XML document",
			`<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><head><title>t</title></head><body><div><body class="inner"><p>x</p></body></div></body></html>`,
			`document(html(head(title("t")) body(div(body(p("x"))))))`},
		{"body in foreignObject", `<!doctype html><body><svg><foreignObject><body style="background:red" class=inner><p>x</p></body></foreignObject></svg>`,
			`document(html(head body(svg(foreignobject(body(p("x")))))))`},
		{"html in foreignObject", `<!doctype html><body><svg><foreignObject><html xmlns="http://www.w3.org/1999/xhtml" lang=fr><p>x</p></html></foreignObject></svg>`,
			`document(html(head body(svg(foreignobject(html(p("x")))))))`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			if got := treeShape(doc.Root); got != tt.want {
				t.Errorf("tree\n got %s\nwant %s", got, tt.want)
			}
			html := doc.Root.Children[len(doc.Root.Children)-1]
			body := html.Children[len(html.Children)-1]
			if html.Attributes["lang"] != "" || body.Attributes["class"] != "" || body.Attributes["style"] != "" {
				t.Errorf("attributes merged onto the document: html %v, body %v", html.Attributes, body.Attributes)
			}
		})
	}
}

// HTML ignores the self-closing flag on html, head and body: they stay
// open. Chrome 157's trees.
func TestHTMLTreeBuilder_SelfClosingHtmlHeadBodyStayOpen(t *testing.T) {
	tests := []struct{ src, want string }{
		{`<!doctype html><html><body/><p>after</p>`, `document(html(head body(p("after"))))`},
		{`<!doctype html><html/><p>after</p>`, `document(html(head body(p("after"))))`},
		{`<!doctype html><html><head/><title>t</title><p>after</p>`, `document(html(head(title("t")) body(p("after"))))`},
	}
	for _, tt := range tests {
		doc, err := Parse(tt.src)
		if err != nil {
			t.Fatal(err)
		}
		if got := treeShape(doc.Root); got != tt.want {
			t.Errorf("%s\n got %s\nwant %s", tt.src, got, tt.want)
		}
	}
}

// <title> is RCDATA and, scripting being on, <noscript> is raw text: tags
// inside them are their text, so neither can hold the page's body. After
// the head a <noscript> is body content. Chrome 157's trees.
func TestHTMLTreeBuilder_TitleAndNoscriptHoldText(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"body tag in a noscript after the head", `<!doctype html><head></head><noscript><body class=b><p>content`,
			`document(html(head body(noscript("<body class=b><p>content"))))`},
		{"body tag in a title", `<!doctype html><head><title>t<body>x`, `document(html(head(title("t<body>x")) body))`},
		{"noscript in the head", `<!doctype html><head><noscript><link rel=help href=x><div>d</div></noscript></head><body>y`,
			`document(html(head(noscript("<link rel=help href=x><div>d</div>")) body("y")))`},
		{"noscript in the body", `<!doctype html><body><noscript><p>ns</p></noscript><p>after</p>`,
			`document(html(head body(noscript("<p>ns</p>") p("after"))))`},
		{"character references in a title", `<!doctype html><title>a &amp; b &lt;i&gt;</title>`, `document(html(head(title("a & b <i>")) body))`},
		{"an SVG title is an element", `<!doctype html><body><svg><title>a<g></g></title></svg>`, `document(html(head body(svg(title("a" g)))))`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			if got := treeShape(doc.Root); got != tt.want {
				t.Errorf("tree\n got %s\nwant %s", got, tt.want)
			}
		})
	}
}

// Only space, tab, LF, FF and CR are whitespace to the tree builder: a
// no-break space after the head is text, and implies the body. Chrome 157:
// <body>&nbsp;x</body>.
func TestHTMLTreeBuilder_NoBreakSpaceIsNotWhitespace(t *testing.T) {
	doc, err := Parse(`<html><head></head>&nbsp;<body>x`)
	if err != nil {
		t.Fatal(err)
	}
	html := doc.Root.Children[len(doc.Root.Children)-1]
	for _, c := range html.Children {
		if c.Type == TextNode {
			t.Errorf("text %q is a child of html", c.Text)
		}
	}
	body := html.Children[len(html.Children)-1]
	if body.TagName != "body" || len(body.Children) == 0 || !strings.HasPrefix(body.Children[0].Text, "\u00a0") {
		t.Errorf("body does not start with the no-break space: %s", treeShape(body))
	}
}

// TestHTMLTreeBuilder_AppropriateEndTag pins what ends the text of a
// <title>, <noscript>, <style> or <script>: `</name` in any case followed by
// white space, `/` or `>`, up to the next `>` — the tokenizer's "appropriate
// end tag" (HTMLTokenizer's RCDATA / RAWTEXT / script-data end tag name
// states, core/html/parser/html_tokenizer.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the file is not in louis14's
// Blink cache). A longer name does not end it. Every tree is Chrome 157's.
func TestHTMLTreeBuilder_AppropriateEndTag(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"space", `<!doctype html><title>a</title ><p>x`, `document(html(head(title("a")) body(p("x"))))`},
		{"newline", "<!doctype html><title>a</title\n><p>x", `document(html(head(title("a")) body(p("x"))))`},
		{"attribute", `<!doctype html><title>a</title foo="b"><p>x`, `document(html(head(title("a")) body(p("x"))))`},
		{"solidus", `<!doctype html><title>a</title/><p>x`, `document(html(head(title("a")) body(p("x"))))`},
		{"upper case and tab", "<!doctype html><title>a</TITLE\t><p>x", `document(html(head(title("a")) body(p("x"))))`},
		{"a longer name is text", `<!doctype html><title>a</titlex><p>x</title>y`, `document(html(head(title("a</titlex><p>x")) body("y")))`},
		{"noscript in the head", `<!doctype html><head><noscript>n</noscript ><p>x`, `document(html(head(noscript("n")) body(p("x"))))`},
		{"noscript in the body", `<!doctype html><body><noscript>n</noscript foo><p>x`, `document(html(head body(noscript("n") p("x"))))`},
		{"style", `<!doctype html><style>p{}</style ><p>x`, `document(html(head(style("p{}")) body(p("x"))))`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc, err := Parse(tt.src)
			if err != nil {
				t.Fatal(err)
			}
			if got := treeShape(doc.Root); got != tt.want {
				t.Errorf("tree\n got %s\nwant %s", got, tt.want)
			}
		})
	}
	t.Run("fragment", func(t *testing.T) {
		nodes, err := ParseFragment(`<title>a</title ><p>x</p>`)
		if err != nil {
			t.Fatal(err)
		}
		root := &Node{Type: ElementNode, TagName: "fragment", Children: nodes}
		if got, want := treeShape(root), `fragment(title("a") p("x"))`; got != want {
			t.Errorf("tree %s, want %s", got, want)
		}
	})
}

// TestHTMLTreeBuilder_SelfClosedHeadDoesNotKeepText pins the text after a
// self-closed <head/>: the tag's self-closing flag is ignored, so the head
// is open, and non-white-space characters close it and imply the body as
// they do for any head (HTMLTreeBuilder::ProcessCharacterBuffer's
// kInHeadMode case, html_tree_builder.cc:2645-2655 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 157's trees.
func TestHTMLTreeBuilder_SelfClosedHeadDoesNotKeepText(t *testing.T) {
	tests := []struct{ src, want string }{
		{`<!doctype html><html><head/>prose<p>x</p>`, `document(html(head body("prose" p("x"))))`},
		{`<!doctype html><html><head/>  <title>t</title>prose<p>x</p>`, `document(html(head(title("t")) body("prose" p("x"))))`},
	}
	for _, tt := range tests {
		doc, err := Parse(tt.src)
		if err != nil {
			t.Fatal(err)
		}
		if got := treeShape(doc.Root); got != tt.want {
			t.Errorf("%s\n got %s\nwant %s", tt.src, got, tt.want)
		}
	}
}

// TestHTMLTreeBuilder_XMLPrologTextImpliesNoBody pins text between the head
// content and the <body> tag of a document with an XML prolog: it is the
// html element's child and the <body> tag is the body, not an element
// nested in an implied one. Blink's XML parser implies nothing (Chrome 157,
// as application/xhtml+xml).
func TestHTMLTreeBuilder_XMLPrologTextImpliesNoBody(t *testing.T) {
	doc, err := Parse(`<?xml version="1.0"?><html xmlns="http://www.w3.org/1999/xhtml"><title>t</title>prose<body>b</body></html>`)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := treeShape(doc.Root), `document(html(title("t") "prose" body("b")))`; got != want {
		t.Errorf("tree\n got %s\nwant %s", got, want)
	}
}

// In a context outside the XHTML namespace a fragment's elements take the
// context's namespace and an end tag closes by local name, until an HTML
// start tag breaks out of the foreign content
// (HTMLTreeBuilder::ProcessTokenInForeignContent,
// core/html/parser/html_tree_builder.cc:3025 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :3136 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Elsewhere louis14 does not
// model that breakout (LOU-437 decision L7).
func TestHTMLTreeBuilder_FragmentInForeignContext(t *testing.T) {
	for _, tc := range []struct{ name, namespace, content, want string }{
		{"siblings in a namespace", "urn:x", `<a>1</a><c>2</c>`, "{urn:x}a('1') {urn:x}c('2')"},
		{"siblings in no namespace", "", `<a>1</a><c>2</c>`, "{}a('1') {}c('2')"},
		{"nested", "urn:x", `<a><c></c></a><d></d>`, "{urn:x}a({urn:x}c) {urn:x}d"},
		{"end tag closes an ancestor", "urn:x", `<a><c></a><d></d>`, "{urn:x}a({urn:x}c) {urn:x}d"},
		{"HTML start tags", SVGNamespaceURI, `<div><span>x</span></div><g></g>`, "div(span('x')) s:g"},
		{"HTML start tag pops foreign elements", SVGNamespaceURI, `<g><g><div></div></g></g>`, "s:g(s:g) div"},
		{"HTML start tag in a namespace", "urn:x", `<a>1</a><b>2</b>`, "{urn:x}a('1') b('2')"},
		{"font", SVGNamespaceURI, `<font></font><font color="red"></font>`, "s:font font"},
		{"a block closes the paragraph that broke out", SVGNamespaceURI, `<p><section></section><g></g>`, "p section s:g"},
		{"integration point", SVGNamespaceURI, `<foreignObject><div></div></foreignObject>`, "s:foreignobject(div)"},
	} {
		context := &Node{Type: ElementNode, TagName: "host"}
		context.SetNamespaceURI(tc.namespace)
		nodes, err := ParseFragmentInContext(tc.content, context, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := childrenText(&Node{Children: nodes}); got != tc.want {
			t.Errorf("%s: %s parsed as %q, want %q", tc.name, tc.content, got, tc.want)
		}
	}
}
