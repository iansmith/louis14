package js

import (
	"fmt"
	"slices"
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

// innerHTML takes the XML or HTML rules from the context element's node
// document, however the element is reached (ParseHTMLFragmentInternal,
// core/html/parser/fragment_parser.cc:72-81 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :68-76 @
// feb46ee808abee961e9321277b70b55697d3f8ad): a <div> written into an <svg>
// of an HTML document breaks out into an HTML one, and of an XML document
// takes the <svg>'s namespace, whatever the document of the running script.
func TestInnerHTMLFollowsContextNodeDocument(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg"`
	const body = `<body>` + svg + ` id="s"></svg>` + svg + ` id="r"></svg><div id="h"></div><template id="t">` + svg + `></svg></template></body>`
	const xmlProlog = `<?xml version="1.0"?>`
	const xhtml = `<html xmlns="http://www.w3.org/1999/xhtml">`

	// write writes a <div> into an <svg> and moves the <svg> into the page's
	// #out, noting how it was reached and whose document's rules it takes.
	const script = `
var S = "http://www.w3.org/2000/svg";
function write(rules, reached, el) {
	el.innerHTML = "<div>x</div>";
	el.setAttribute("data-rules", rules);
	el.setAttribute("id", reached);
	document.getElementById("out").appendChild(el);
}
var d = document.getElementById("frame").contentDocument;
write("frame", "attached", d.getElementById("s"));
write("frame", "created", d.createElementNS(S, "svg"));
var removed = d.getElementById("r");
removed.remove();
write("frame", "removed", removed);
var shadow = d.getElementById("h").attachShadow({mode: "open"});
var empty = '<svg xmlns="' + S + '"></svg>';
shadow.innerHTML = empty;
write("frame", "shadow", shadow.firstChild);
write("frame", "template", d.getElementById("t").content.firstChild);
var template = d.createElement("template");
template.innerHTML = empty;
write("frame", "detached-template", template.content.firstChild);
var moved = document.createElementNS(S, "svg");
d.body.appendChild(moved);
write("frame", "moved-in", moved);
var movedBack = d.createElementNS(S, "svg");
document.body.appendChild(movedBack);
write("page", "moved-to-page", movedBack);
write("page", "created-by-page", document.createElementNS(S, "svg"));
`
	for _, tc := range []struct {
		name            string
		page, frame     string
		pageNS, frameNS string
	}{
		{
			name:    "HTML frame of an XML page",
			page:    xmlProlog + xhtml + `<body><div id="out"></div><iframe id="frame" src="child"></iframe><script><![CDATA[` + script + `]]></script></body></html>`,
			frame:   `<!DOCTYPE html>` + body,
			pageNS:  html.SVGNamespaceURI,
			frameNS: html.XHTMLNamespaceURI,
		},
		{
			name:    "XML frame of an HTML page",
			page:    `<!DOCTYPE html><body><div id="out"></div><iframe id="frame" src="child"></iframe><script>` + script + `</script>`,
			frame:   xmlProlog + xhtml + body + `</html>`,
			pageNS:  html.XHTMLNamespaceURI,
			frameNS: html.SVGNamespaceURI,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, _ := runPageWithFrames(t, tc.page, map[string]string{"child": tc.frame})
			written := doc.Root.ElementByID("out").Children
			if len(written) != 9 {
				t.Fatalf("%d <svg>s written, want 9", len(written))
			}
			for _, el := range written {
				reached, _ := el.GetAttribute("id")
				want := tc.frameNS
				if rules, _ := el.GetAttribute("data-rules"); rules == "page" {
					want = tc.pageNS
				}
				if len(el.Children) != 1 {
					t.Errorf("%s: %d children, want 1", reached, len(el.Children))
				} else if got := el.Children[0].NamespaceURI(); got != want {
					t.Errorf("%s: <div> in namespace %q, want %q", reached, got, want)
				}
			}
		})
	}
}

// An XML document's fragment takes the default namespace in scope at its
// context, which an element written with a prefix does not set
// (XMLDocumentParser's fragment constructor,
// core/xml/parser/xml_document_parser.cc:896-943 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :918-965 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestInnerHTMLInXMLDocumentTakesDefaultNamespace(t *testing.T) {
	doc := parseHTML(t, `<?xml version="1.0"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:s="http://www.w3.org/2000/svg"><body>
<s:svg id="prefixed"/><svg xmlns="http://www.w3.org/2000/svg"><s:g id="prefixed-in-svg"/></svg><s:g id="declaring" xmlns="urn:d"/>
<div id="host"/><div id="out"/></body></html>`)
	doc.Scripts = append(doc.Scripts, `
var S = "http://www.w3.org/2000/svg", out = document.getElementById("out");
function write(id, context) {
	context.innerHTML = "<p></p>";
	var p = context.firstChild;
	p.setAttribute("id", "in-" + id);
	out.appendChild(p);
}
function child(namespace, name) { return document.body.appendChild(document.createElementNS(namespace, name)); }
["prefixed", "prefixed-in-svg", "declaring"].forEach(function (id) { write(id, document.getElementById(id)); });
write("created-prefixed", child("urn:x", "a:b"));
write("created-null", child(null, "x"));
write("shadow", document.getElementById("host").attachShadow({mode: "open"}));
write("detached-prefixed", document.createElementNS(S, "s:svg"));`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{
		"prefixed":          html.XHTMLNamespaceURI,
		"prefixed-in-svg":   html.SVGNamespaceURI,
		"declaring":         "urn:d",
		"created-prefixed":  html.XHTMLNamespaceURI,
		"created-null":      html.XHTMLNamespaceURI,
		"shadow":            html.XHTMLNamespaceURI,
		"detached-prefixed": "",
	} {
		if p := doc.Root.ElementByID("in-" + id); p == nil {
			t.Errorf("%s: no <p>", id)
		} else if got := p.NamespaceURI(); got != want {
			t.Errorf("%s: <p> in namespace %q, want %q", id, got, want)
		}
	}
}

// elementTree lists the element descendants of root in tree order, each as
// its local name, namespace and parent's local name.
func elementTree(root *html.Node) []string {
	var rows []string
	walkTree(root, func(e *html.Node) bool {
		if e != root {
			rows = append(rows, fmt.Sprintf("%s %q in %s", e.LocalName(), e.NamespaceURI(), e.Parent.LocalName()))
		}
		return false
	})
	return rows
}

// An XML document's fragment takes the namespace an xmlns attribute in it
// declares, for that element and its descendants (XMLDocumentParser), whatever
// the context's is.
func TestInnerHTMLInXMLDocumentReadsXmlnsAttribute(t *testing.T) {
	doc := parseHTML(t, `<?xml version="1.0"?>
<html xmlns="http://www.w3.org/1999/xhtml"><body><svg xmlns="http://www.w3.org/2000/svg"><g id="g"/></svg><div id="d"/></body></html>`)
	doc.Scripts = append(doc.Scripts, `
var src = '<div xmlns="http://www.w3.org/1999/xhtml"><b></b></div><x xmlns="urn:d"><y></y></x><z xmlns=""><w></w></z><a></a>';
document.getElementById("g").innerHTML = src;
document.getElementById("d").innerHTML = src;`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	for id, context := range map[string]struct{ name, namespace string }{
		"g": {"g", html.SVGNamespaceURI},
		"d": {"div", html.XHTMLNamespaceURI},
	} {
		want := []string{
			fmt.Sprintf("div %q in %s", html.XHTMLNamespaceURI, context.name),
			fmt.Sprintf("b %q in div", html.XHTMLNamespaceURI),
			fmt.Sprintf(`x "urn:d" in %s`, context.name),
			`y "urn:d" in x`,
			fmt.Sprintf(`z "" in %s`, context.name),
			`w "" in z`,
			fmt.Sprintf("a %q in %s", context.namespace, context.name),
		}
		if got := elementTree(doc.Root.ElementByID(id)); !slices.Equal(got, want) {
			t.Errorf("%s:\ngot  %q\nwant %q", id, got, want)
		}
	}
}

// A shadow root's innerHTML has the host as its context element
// (ParseHTMLFragment), so a host outside HTML gives the fragment its own
// namespace.
func TestShadowRootInnerHTMLParsesInHostContext(t *testing.T) {
	doc := parseHTML(t, `<body id="body"></body>`)
	doc.Scripts = append(doc.Scripts, `
["urn:x", "http://www.w3.org/2000/svg"].forEach(function (namespace) {
	var host = document.body.appendChild(document.createElementNS(namespace, "div"));
	host.attachShadow({mode: "open"}).innerHTML = "<foo></foo><b></b>";
});`)
	if err := New().Execute(doc); err != nil {
		t.Fatal(err)
	}
	hosts := doc.Root.ElementByID("body").Children
	for i, namespace := range []string{"urn:x", html.SVGNamespaceURI} {
		root := hosts[i].GetShadowRoot().RootNode()
		want := []string{
			fmt.Sprintf("foo %q in ", namespace),
			fmt.Sprintf("b %q in ", html.XHTMLNamespaceURI),
		}
		if got := elementTree(root); !slices.Equal(got, want) {
			t.Errorf("%s host:\ngot  %q\nwant %q", namespace, got, want)
		}
	}
}

// localName, tagName and nodeName give an SVG element the case the parser's
// "adjust SVG tag name" table gives it.
func TestScriptNamesKeepSVGCase(t *testing.T) {
	runDatasetScript(t, `<body><svg id="s"><linearGradient></linearGradient><foreignObject></foreignObject></svg><foreignObject></foreignObject></body>`, checkAndThrowsScript+`
		function names(e, local, tag) {
			check([e.localName, e.tagName, e.nodeName].join(), [local, tag, tag].join(), local);
		}
		var s = document.getElementById("s");
		names(s.firstElementChild, "linearGradient", "linearGradient");
		names(s.lastElementChild, "foreignObject", "foreignObject");
		names(document.body.lastElementChild, "foreignobject", "FOREIGNOBJECT");
		names(document.createElementNS("http://www.w3.org/2000/svg", "clipPath"), "clipPath", "clipPath");
	`)
}
