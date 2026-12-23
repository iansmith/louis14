package visualtest

import (
	"bytes"
	"testing"
)

const (
	xhtmlDocStart = `<?xml version="1.0"?>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:x="urn:x" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:s="http://www.w3.org/2000/svg">
<head><style>body { margin: 0 }
i { display: inline-block; width: 20px; height: 20px; background: green }</style></head>
<body>`
	xhtmlDocEnd = `</body>
</html>`
	svgStart = `<svg xmlns="http://www.w3.org/2000/svg" xmlns:h="http://www.w3.org/1999/xhtml" width="100" height="100">`
	// redPNG is a 1x1 red image.
	redPNG = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC"
)

func xhtmlDoc(body string) string {
	return xhtmlDocStart + body + xhtmlDocEnd
}

// appendedToSVG is an empty <svg> a script appends an element to, made by
// the JavaScript expression element and given the attributes of a red square
// <path>.
func appendedToSVG(element string) string {
	return svgStart + `</svg><script>
var e = ` + element + `;
e.setAttribute("d", "M0 0H50V50H0Z");
e.setAttribute("fill", "red");
document.querySelector("svg").appendChild(e);
</script>`
}

// sameRender reports whether the two documents paint the same pixels.
func sameRender(t *testing.T, a, b string) bool {
	t.Helper()
	return bytes.Equal(renderRGBA(t, a, ahemSVGBase).Pix, renderRGBA(t, b, ahemSVGBase).Pix)
}

// An element is the built-in one of its name only in that element's
// namespace (Element::HasTagName compares the namespace as well as the local
// name, core/dom/element.h:689 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :729 @ feb46ee808abee961e9321277b70b55697d3f8ad; HTMLElementFactory and
// SVGElementFactory make elements by qualified name), so an element of another
// namespace is an unknown element whatever its local name, and an SVG layout
// object is made for SVG elements alone.
func TestForeignElementsAreNotBuiltInOnes(t *testing.T) {
	const circle = ` cx="50" cy="50" r="40" fill="red"/>`
	const xhtmlSVGBox = `<svg style="display:block"><div style="width:50px;height:50px;background:`
	emptySVG := svgStart + `</svg>`
	for _, tc := range []struct{ name, body, want string }{
		{"prefixed foreign circle in svg", svgStart + `<ex:circle xmlns:ex="urn:ex"` + circle + `</svg>`, emptySVG},
		{"foreign default namespace circle in svg", svgStart + `<circle xmlns="urn:ex"` + circle + `</svg>`, emptySVG},
		{"XHTML circle in svg", svgStart + `<h:circle` + circle + `</svg>`, emptySVG},
		{"createElementNS(null) path in svg", appendedToSVG(`document.createElementNS(null, "path")`), emptySVG},
		{"createElement path in svg", appendedToSVG(`document.createElement("path")`), emptySVG},
		{"XHTML tspan in svg text", svgStart + `<text x="10" y="40"><h:tspan>AB</h:tspan></text></svg>`, svgStart + `<text x="10" y="40"></text></svg>`},
		{"svg in no SVG namespace", `<h:svg width="100" height="100"><rect width="50" height="50" fill="red"/></h:svg>`, `<span></span>`},
		// What an XHTML <svg> holds is painted as CSS boxes, filters included.
		{"filter in an XHTML svg", xhtmlSVGBox + `red;filter:invert(1)"></div></svg>`, `<x:other style="display:block"><div style="width:50px;height:50px;background:cyan"></div></x:other>`},
		{"foreign br", `<i></i><x:br/><i></i>`, `<i></i><x:other/><i></i>`},
		{"foreign img", `<x:img src="` + redPNG + `" width="50" height="50"/>`, `<x:other/>`},
		{"SVG img outside svg", `<s:img src="` + redPNG + `" width="50" height="50"/>`, `<x:other/>`},
		{"foreign style", `<x:style>body { background: red }</x:style>`, `<x:other style="display:none"></x:other><x:other>body { background: red }</x:other>`},
		{"createElementNS(null) style", `<i></i><script>
var e = document.createElementNS(null, "style");
e.textContent = "i { background: red }";
document.head.appendChild(e);
</script>`, `<i></i>`},
		{"createElementNS br", `<i></i><i></i><script>
document.body.insertBefore(document.createElementNS("urn:ex", "br"), document.body.children[1]);
</script>`, `<i></i><i></i>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !sameRender(t, xhtmlDoc(tc.body), xhtmlDoc(tc.want)) {
				t.Errorf("renders differently from %s", tc.want)
			}
		})
	}
}

// A type selector matches an element of any namespace by its local name
// (SelectorChecker MatchesTagName, core/css/selector_checker.cc:162 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :164 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so these foreign elements are
// the green boxes their rules make them.
func TestTypeSelectorsMatchForeignElements(t *testing.T) {
	const box = ` { display: block; width: 50px; height: 50px; background: green }`
	want := xhtmlDoc(`<div style="width:50px;height:50px;background:green"></div>`)
	for _, name := range []string{"circle", "br", "img", "style"} {
		t.Run(name, func(t *testing.T) {
			if !sameRender(t, xhtmlDoc(`<h:style style="display:none">`+name+box+`</h:style><x:`+name+`/>`), want) {
				t.Errorf("the rule %s does not style <x:%s>", name, name)
			}
		})
	}
}

// SVG elements a script writes through innerHTML are parsed in the context of
// their <svg>, in the SVG namespace (the adjusted current node,
// HTMLTreeBuilder::AdjustedCurrentStackItem,
// core/html/parser/html_tree_builder.cc:1295 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1326 @
// feb46ee808abee961e9321277b70b55697d3f8ad; an XHTML document gets it from the
// context's default namespace, XMLDocumentParser::ParseDocumentFragment,
// core/xml/parser/xml_document_parser.cc:541 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :562 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and paint.
func TestSVGInnerHTMLPaints(t *testing.T) {
	const rect = `<rect width="50" height="50" fill="green"/>`
	// setInner is svg, closed, and a script setting the innerHTML of the
	// element selector finds to literal.
	setInner := func(svg, selector, literal string) string {
		return svg + `</svg><script>document.querySelector("` + selector + `").innerHTML = ` + literal + `;</script>`
	}
	const htmlSVG = `<body style="margin:0"><svg width="100" height="100">`
	xhtmlLiteral := `'<![CDATA[` + rect + `]]>'`
	for _, tc := range []struct{ name, body, want string }{
		{"on svg", xhtmlDoc(setInner(svgStart, "svg", xhtmlLiteral)), xhtmlDoc(svgStart + rect + `</svg>`)},
		{"on g", xhtmlDoc(setInner(svgStart+`<g></g>`, "g", xhtmlLiteral)), xhtmlDoc(svgStart + rect + `</svg>`)},
		{"in an HTML document", setInner(htmlSVG, "svg", `'`+rect+`'`), htmlSVG + rect + `</svg>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !sameRender(t, tc.body, tc.want) {
				t.Error("the <rect> set by innerHTML does not paint")
			}
		})
	}
}
