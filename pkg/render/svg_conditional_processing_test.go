package render_test

import (
	"image/color"
	"strings"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

const (
	svgGreenRect = `<rect width=20 height=20 fill="green"/>`
	svgBlueRect  = `<rect width=20 height=20 fill="blue"/>`
	svgHalfRect  = `<rect width=10 height=20 fill="white"/>`
	svgGreenStop = `<stop stop-color="green"/>`
	svgBlueStop  = `<stop stop-color="blue"/>`
	svgGreenFO   = `<foreignObject width=20 height=20><div class=g></div></foreignObject>`
	svgBlueFO    = `<foreignObject width=20 height=20><div class=b></div></foreignObject>`

	// Users of the resource t. The second color of a fill shows when t is no
	// paint server.
	svgFillOrBlue   = `<rect width=20 height=20 fill="url(#t) blue"/>`
	svgFillOrGreen  = `<rect width=20 height=20 fill="url(#t) green"/>`
	svgGreenMasked  = `<rect width=20 height=20 fill="green" mask="url(#t)"/>`
	svgGreenClipped = `<rect width=20 height=20 fill="green" clip-path="url(#t)"/>`
)

// checkSVGHalves checks the colors of the left and the right half of a 20x20
// <svg> with the given content: g green, b blue, . white. In the content, X is
// a requiredExtensions attribute that fails, and the classes g and b give an
// HTML element that color.
func checkSVGHalves(t *testing.T, svg, want string) {
	t.Helper()
	colors := map[byte]color.RGBA{'g': canvasGreen, 'b': gutterTestBlue, '.': canvasWhite}
	svg = strings.ReplaceAll(svg, " X", ` requiredExtensions="x"`)
	img := render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}.g,.b{height:20px;background:green}.b{background:blue}</style><svg width=20 height=20>`+svg+`</svg>`, 20, 20)
	wantPixel(t, img, 5, 10, colors[want[0]], "left half")
	wantPixel(t, img, 15, 10, colors[want[1]], "right half")
}

// A <switch> lays out its first child that passes the conditional processing
// attributes (LayoutSVGTransformableContainer::IsChildAllowed, core/layout/svg/
// layout_svg_transformable_container.cc:39-75), and a graphics element that
// fails them has no layout object anywhere (SVGTests::IsValid, core/svg/
// svg_tests.cc:107-143 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The colors
// are Chrome 159's, with its default accepted languages en-US,en.
func TestSVGConditionalProcessing_Paint(t *testing.T) {
	lang := func(tags string) string {
		return `<rect width=20 height=20 fill="green" systemLanguage="` + tags + `"/>`
	}
	for _, tc := range []struct{ name, svg, want string }{
		// The first valid child of a <switch>.
		{"FO before the fallback", `<switch>` + svgGreenFO + svgBlueRect + `</switch>`, "gg"},
		{"FO after a valid child", `<switch>` + svgGreenRect + svgBlueFO + `</switch>`, "gg"},
		{"FO of the XHTML extension", `<switch><foreignObject width=20 height=20 requiredExtensions="http://www.w3.org/1999/xhtml"><div class=g></div></foreignObject>` + svgBlueRect + `</switch>`, "gg"},
		{"FO of the XHTML and MathML extensions", `<switch><foreignObject width=20 height=20 requiredExtensions=" http://www.w3.org/1999/xhtml  http://www.w3.org/1998/Math/MathML"><div class=g></div></foreignObject>` + svgBlueRect + `</switch>`, "gg"},
		{"FO of an unknown extension among known ones", `<switch><foreignObject width=20 height=20 requiredExtensions="http://www.w3.org/1999/xhtml x"><div class=b></div></foreignObject>` + svgGreenRect + `</switch>`, "gg"},
		{"FO of an empty extension list", `<switch><foreignObject width=20 height=20 requiredExtensions=""><div class=b></div></foreignObject>` + svgGreenRect + `</switch>`, "gg"},
		{"a child that fails, two that pass", `<switch><g X>` + svgBlueRect + `</g>` + svgGreenRect + svgBlueRect + `</switch>`, "gg"},
		{"no child passes", `<switch><rect width=20 height=20 X/></switch>`, ".."},
		{"use", `<defs><g id=t>` + svgGreenRect + `</g></defs><switch><use href="#t"/>` + svgBlueRect + `</switch>`, "gg"},
		{"nested svg", `<switch><svg X>` + svgBlueRect + `</svg><svg>` + svgGreenRect + `</svg><svg>` + svgBlueRect + `</svg></switch>`, "gg"},
		// A child that renders nothing still counts as the first valid child.
		// Conditional attributes are ignored on title and mask, but not on
		// animate and defs.
		{"title first", `<switch><title>t</title>` + svgBlueRect + `</switch>`, ".."},
		{"desc first", `<switch><desc>t</desc>` + svgBlueRect + `</switch>`, ".."},
		{"defs first", `<switch><defs></defs>` + svgBlueRect + `</switch>`, ".."},
		{"style first", `<switch><style></style>` + svgBlueRect + `</switch>`, ".."},
		{"unknown element first", `<switch><foo></foo>` + svgBlueRect + `</switch>`, ".."},
		{"display:none first", `<switch><g display="none"/>` + svgBlueRect + `</switch>`, ".."},
		{"title that fails first", `<switch><title X>t</title>` + svgBlueRect + `</switch>`, ".."},
		{"mask that fails first", `<switch><mask X></mask>` + svgBlueRect + `</switch>`, ".."},
		{"unknown element with a rect first", `<switch><foo>` + svgBlueRect + `</foo>` + svgBlueRect + `</switch>`, ".."},
		{"animate first", `<switch><animate/>` + svgBlueRect + `</switch>`, ".."},
		{"animate that fails first", `<switch><animate X/>` + svgGreenRect + `</switch>`, "gg"},
		{"defs that fails first", `<switch><defs X></defs>` + svgGreenRect + `</switch>`, "gg"},
		// A display:contents child is replaced by its children. It still blocks
		// later siblings, and its own conditional attributes are ignored.
		{"contents child with two rects", `<switch><g style="display:contents">` + svgGreenRect + svgBlueRect + `</g>` + svgBlueRect + `</switch>`, "gg"},
		{"contents child that fails, then a rect", `<switch><g X style="display:contents"><rect width=10 height=20 fill="green"/>` + svgBlueRect + `</g><rect x=10 width=10 height=20 fill="blue"/></switch>`, "gb"},
		{"empty contents child, then a rect", `<switch><g style="display:contents"></g>` + svgBlueRect + `</switch>`, ".."},
		{"contents child after a valid one", `<switch><g/><g style="display:contents">` + svgGreenRect + `</g></switch>`, "gg"},
		{"contents child with two FOs", `<switch><g style="display:contents">` + svgGreenFO + svgBlueFO + `</g></switch>`, "gg"},
		{"contents child after a valid one with an FO", `<switch><g/><g style="display:contents">` + svgGreenFO + `</g></switch>`, "gg"},
		{"contents svg", `<switch><svg style="display:contents">` + svgGreenRect + svgBlueRect + `</svg></switch>`, "gg"},
		{"contents child that fails in a g", `<g X style="display:contents">` + svgGreenRect + `</g>`, "gg"},
		{"FO that fails in a contents g", `<g style="display:contents"><foreignObject X width=20 height=20><div class=b></div></foreignObject></g>`, ".."},
		// An animation element fails with any SVG ancestor that fails, HTML
		// between them or not.
		{"animate below a contents g that fails", `<g X style="display:contents"><switch><animate/>` + svgGreenRect + `</switch></g>`, "gg"},
		{"set in a contents child that fails", `<switch><g X style="display:contents"><set/>` + svgGreenRect + `</g></switch>`, "gg"},
		{"animate below a contents g that fails and an FO", `<g X style="display:contents"><foreignObject width=20 height=20><svg><switch><animate/>` + svgGreenRect + `</switch></svg></foreignObject></g>`, "gg"},
		{"animate below a contents g", `<g style="display:contents"><switch><animate/>` + svgBlueRect + `</switch></g>`, ".."},
		{"animate below many others", `<switch>` + strings.Repeat(`<animate>`, 40) + strings.Repeat(`</animate>`, 40) + svgBlueRect + `</switch>`, ".."},
		// The children of an <a> in a <switch> are those of the <switch> too,
		// but not what is in one of them.
		{"a with two rects", `<switch><a>` + svgGreenRect + svgBlueRect + `</a></switch>`, "gg"},
		{"a with a title and a rect", `<switch><a><title>t</title>` + svgBlueRect + `</a></switch>`, ".."},
		{"a with two FOs", `<switch><a>` + svgGreenFO + svgBlueFO + `</a></switch>`, "gg"},
		{"a in a contents child", `<switch><g style="display:contents"><a>` + svgGreenRect + svgBlueRect + `</a></g></switch>`, "gg"},
		{"contents child of an a", `<switch><a><g style="display:contents">` + svgGreenRect + svgBlueRect + `</g></a></switch>`, "gg"},
		{"g in an a", `<switch><a><g>` + svgBlueRect + svgGreenRect + `</g></a></switch>`, "gg"},
		{"gradient second in an a", `<switch><a><g/><linearGradient id=t>` + svgBlueStop + `</linearGradient></a></switch>` + svgFillOrGreen, "gg"},
		// The elements whose attributes count.
		{"switch", `<switch X>` + svgBlueRect + `</switch>`, ".."},
		{"g", `<g X>` + svgBlueRect + `</g>`, ".."},
		{"a", `<a X>` + svgBlueRect + `</a>`, ".."},
		{"svg", `<svg X>` + svgBlueRect + `</svg>`, ".."},
		{"use that fails", `<defs><g id=t>` + svgBlueRect + `</g></defs><use href="#t" X/>`, ".."},
		{"target of a use", `<defs><g id=t X>` + svgBlueRect + `</g></defs><use href="#t"/>`, ".."},
		{"svg target of a use", `<defs><svg id=t X>` + svgBlueRect + `</svg></defs><use href="#t"/>`, ".."},
		{"symbol", `<symbol id=t X>` + svgBlueRect + `</symbol><use href="#t"/>`, ".."},
		{"requiredFeatures is no condition", `<rect width=20 height=20 fill="green" requiredFeatures="x"/>`, "gg"},
		{"linearGradient", `<linearGradient id=t X>` + svgGreenStop + `</linearGradient>` + svgFillOrBlue, "gg"},
		{"stop", `<linearGradient id=t><stop stop-color="green" X/></linearGradient>` + svgFillOrBlue, "gg"},
		{"filter", `<filter id=t X><feFlood flood-color="green"/></filter><rect width=20 height=20 fill="blue" filter="url(#t)"/>`, "gg"},
		{"clipPath", `<clipPath id=t X>` + svgHalfRect + `</clipPath>` + svgGreenClipped, "g."},
		{"mask", `<mask id=t X>` + svgHalfRect + `</mask>` + svgGreenMasked, "g."},
		{"pattern", `<pattern id=t width=1 height=1 X>` + svgGreenRect + `</pattern>` + svgFillOrBlue, "gg"},
		// louis14 does not paint markers: a gradient in one shows that the
		// <marker> keeps its layout object.
		{"gradient in a marker", `<marker X><linearGradient id=t>` + svgGreenStop + `</linearGradient></marker>` + svgFillOrBlue, "gg"},
		// The content of a resource.
		{"child of a clipPath", `<clipPath id=t><rect width=20 height=20 X/>` + svgHalfRect + `</clipPath>` + svgGreenClipped, "g."},
		{"child of a mask", `<mask id=t><rect width=20 height=20 fill="white" X/>` + svgHalfRect + `</mask>` + svgGreenMasked, "g."},
		{"child of a pattern", `<pattern id=t width=1 height=1>` + svgGreenRect + `<rect width=20 height=20 fill="blue" X/></pattern>` + svgFillOrBlue, "gg"},
		{"switch in a mask", `<mask id=t><switch>` + svgHalfRect + `<rect width=20 height=20 fill="white"/></switch></mask>` + svgGreenMasked, "g."},
		{"switch in a pattern", `<pattern id=t width=1 height=1><switch>` + svgGreenRect + svgBlueRect + `</switch></pattern>` + svgFillOrBlue, "gg"},
		{"switch in a use", `<defs><switch id=t>` + svgGreenRect + svgBlueRect + `</switch></defs><use href="#t"/>`, "gg"},
		{"contents child of a mask", `<mask id=t><g style="display:contents">` + svgHalfRect + `</g></mask><rect width=20 height=20 fill="blue" mask="url(#t)"/>`, ".."},
		{"contents child of a pattern", `<pattern id=t width=1 height=1><g style="display:contents">` + svgGreenRect + `</g></pattern>` + svgFillOrBlue, "gg"},
		// A resource in content that is not laid out does not resolve: a paint
		// falls back, and a clip or a mask is ignored.
		{"gradient in a g that fails", `<g X><linearGradient id=t>` + svgBlueStop + `</linearGradient></g>` + svgFillOrGreen, "gg"},
		{"gradient in a defs that fails", `<defs X><linearGradient id=t>` + svgBlueStop + `</linearGradient></defs>` + svgFillOrGreen, "gg"},
		{"pattern in a g that fails", `<g X><pattern id=t width=1 height=1>` + svgBlueRect + `</pattern></g>` + svgFillOrGreen, "gg"},
		{"clipPath in a g that fails", `<g X><clipPath id=t>` + svgHalfRect + `</clipPath></g>` + svgGreenClipped, "gg"},
		{"mask in a g that fails", `<g X><mask id=t>` + svgHalfRect + `</mask></g>` + svgGreenMasked, "gg"},
		// The filter still applies, but with no layout object it runs in sRGB
		// (in linearRGB this green would be 188).
		{"filter in a g that fails", `<g X><filter id=t><feColorMatrix values="0 0 0 0 0 0 0 .502 0 0 0 0 0 0 0 0 0 0 1 0"/></filter></g><rect width=20 height=20 fill="blue" filter="url(#t)"/>`, "gg"},
		{"marker in a g that fails", `<g X><marker id=t markerWidth=20 markerHeight=20 markerUnits=userSpaceOnUse overflow=visible>` + svgBlueRect + `</marker></g><path d="M0 0L1 0" marker-start="url(#t)"/>`, ".."},
		{"gradient in the second child of a switch", `<switch><g/><g><linearGradient id=t>` + svgBlueStop + `</linearGradient></g></switch>` + svgFillOrGreen, "gg"},
		{"gradient second in a switch", `<switch><g/><linearGradient id=t>` + svgBlueStop + `</linearGradient></switch>` + svgFillOrGreen, "gg"},
		{"gradient first in a switch", `<switch><linearGradient id=t>` + svgGreenStop + `</linearGradient>` + svgBlueRect + `</switch>` + svgFillOrBlue, "gg"},
		{"gradient in a contents child after a valid one", `<switch><g/><g style="display:contents"><linearGradient id=t>` + svgGreenStop + `</linearGradient></g></switch>` + svgFillOrBlue, "gg"},
		{"gradient second in a contents child", `<switch><g style="display:contents"><g/><linearGradient id=t>` + svgBlueStop + `</linearGradient></g></switch>` + svgFillOrGreen, "gg"},
		{"target of a use in a g that fails", `<g X><g id=t>` + svgGreenRect + `</g></g><use href="#t"/>`, "gg"},
		// A <use> in a <clipPath> whose target fails adds no geometry.
		{"clipPath of a use of a rect that fails", `<defs><rect id=r width=10 height=20 X/></defs><clipPath id=t><use href="#r"/></clipPath>` + svgGreenClipped, ".."},
		{"clipPath of a use of a rect that fails, and a rect", `<defs><rect id=r width=20 height=20 X/></defs><clipPath id=t><use href="#r"/><rect width=10 height=20 /></clipPath>` + svgGreenClipped, "g."},
		{"clipPath of a use of a display:none rect", `<defs><rect id=r width=10 height=20 style="display:none"/></defs><clipPath id=t><use href="#r"/></clipPath>` + svgGreenClipped, ".."},
		// An <a> takes no <a>, which still counts as the first valid child.
		{"a in an a in a switch", `<switch><a><a>` + svgBlueRect + `</a>` + svgBlueRect + `</a></switch>`, ".."},
		// HTML in what is not laid out.
		{"absolutely positioned content", `<foreignObject X width=20 height=20><div class=b style="position:absolute;top:0;width:20px"></div></foreignObject>`, ".."},
		{"fixed positioned content", `<switch><g/><foreignObject width=20 height=20><div class=b style="position:fixed;top:0;width:20px"></div></foreignObject></switch>`, ".."},
		{"svg in the content", `<foreignObject width=20 height=20><svg X width=20 height=20 style="background:blue"></svg></foreignObject>`, ".."},
		// The tags of systemLanguage.
		{"systemLanguage en", lang("en"), "gg"},
		{"systemLanguage en-US", lang("en-US"), "gg"},
		{"systemLanguage EN-us", lang("EN-us"), "gg"},
		{"systemLanguage en-GB", lang("en-GB"), "gg"},
		{"systemLanguage en-US-x", lang("en-US-x"), "gg"},
		{"systemLanguage fr,en", lang("fr,en"), "gg"},
		{"systemLanguage fr, en ", lang("fr, en "), "gg"},
		{"systemLanguage fr", lang("fr"), ".."},
		{"systemLanguage eng", lang("eng"), ".."},
		{"systemLanguage e", lang("e"), ".."},
		{"systemLanguage ", lang(""), ".."},
		// Only the HTML spaces separate and surround values.
		{"systemLanguage en in tabs", lang("fr,\t\n\f\ren\t"), "gg"},
		{"systemLanguage en after a no-break space", lang("&nbsp;en"), ".."},
		{"systemLanguage en before a no-break space", lang("en&nbsp;"), ".."},
		{"extensions with tabs between", `<rect width=20 height=20 fill="green" requiredExtensions="&#9;http://www.w3.org/1999/xhtml&#12;http://www.w3.org/1999/xhtml"/>`, "gg"},
		{"extensions with a no-break space between", `<rect width=20 height=20 fill="blue" requiredExtensions="http://www.w3.org/1999/xhtml&nbsp;http://www.w3.org/1999/xhtml"/>`, ".."},
		{"extension before a no-break space", `<rect width=20 height=20 fill="blue" requiredExtensions="http://www.w3.org/1999/xhtml&nbsp;"/>`, ".."},
	} {
		t.Run(tc.name, func(t *testing.T) { checkSVGHalves(t, tc.svg, tc.want) })
	}
}

// An outermost <svg> that fails its conditional processing attributes has no
// box, unless it is the document element (SVGSVGElement::LayoutObjectIsNeeded,
// core/svg/svg_svg_element.cc:504-515 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and holds no resource.
func TestSVGConditionalProcessing_OutermostSVG(t *testing.T) {
	const next = `<b style="display:inline-block;width:20px;height:20px;background:green"></b>`
	for _, tc := range []struct{ name, html string }{
		{"inline", `<svg width=20 height=20 requiredExtensions="x" style="background:blue"></svg>` + next},
		{"block", `<svg width=20 height=20 requiredExtensions="" style="background:blue;display:block"></svg>` + next},
		{"flex item", `<div style="display:flex"><svg width=20 height=20 systemLanguage="fr" style="background:blue"></svg>` + next + `</div>`},
		{"in a display:contents element", `<div style="display:contents"><svg width=20 height=20 requiredExtensions="x" style="background:blue"></svg></div>` + next},
		{"clipPath in it", `<svg width=20 height=20 requiredExtensions="x"><clipPath id=c><rect width=1 height=1 /></clipPath></svg><div style="width:20px;height:20px;background:green;clip-path:url(#c)"></div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0;line-height:0}</style><body>`+tc.html, 40, 40)
			wantPixel(t, img, 10, 10, canvasGreen, "what follows the <svg> is in its place")
		})
	}
}

// The document element is exempt from its own conditional attributes, its
// children are not, and an animation element in it still fails with it.
func TestSVGConditionalProcessing_DocumentElement(t *testing.T) {
	for _, tc := range []struct{ name, content string }{
		{"rect that fails", `<rect width="20" height="20" fill="green"/><rect requiredExtensions="x" width="20" height="20" fill="blue"/>`},
		{"animate", `<switch><animate/><rect width="20" height="20" fill="green"/></switch>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := html.ParseSVGDocument(`<svg xmlns="http://www.w3.org/2000/svg" requiredExtensions="x" width="20" height="20">` + tc.content + `</svg>`)
			if err != nil {
				t.Fatal(err)
			}
			img, _ := render.RenderDocument(t, doc, 20, 20)
			wantPixel(t, img, 10, 10, canvasGreen, "center")
		})
	}
}

// Script sets the attributes with their case kept, where the HTML parser
// lowercases them.
func TestSVGConditionalProcessing_ScriptAttributes(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		want        color.RGBA
	}{
		{"requiredExtensions", "x", canvasWhite},
		{"systemLanguage", "fr", canvasWhite},
		{"systemLanguage", "en", canvasGreen},
	} {
		t.Run(tc.name+" "+tc.value, func(t *testing.T) {
			img, _ := renderScripted(t, `<!DOCTYPE html><style>body{margin:0}svg{display:block}</style><svg width=20 height=20>`+svgGreenRect+`</svg>
<script>document.querySelector("rect").setAttribute("`+tc.name+`", "`+tc.value+`")</script>`, 20, 20)
			wantPixel(t, img, 10, 10, tc.want, "center")
		})
	}
}
