package js

import (
	"fmt"
	"strings"
	"testing"
)

// Element.clientLeft, clientTop, clientWidth and clientHeight mirror
// Element::clientLeft … clientHeight (dom/element.cc:2537-2750 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Every expected value here was
// read from Chrome 159 with 15px scrollbars. The other Blink names in this
// file are of that element.cc, and for layout and style of
// core/layout/layout_box.cc, core/layout/layout_view.cc and
// core/style/computed_style.h at a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// clientCase is markup with one element #t and what Chrome reads of it:
// "clientLeft clientTop clientWidth clientHeight".
type clientCase struct{ name, markup, want string }

// runClientCases reads the four attributes of each case's #t, each case in a
// document of its own.
func runClientCases(t *testing.T, cases []clientCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			runWithLayout(t, "<!DOCTYPE html>"+c.markup, clientReader+
				fmt.Sprintf(`expect(%q, document.getElementById("t"), %q);`, c.name, c.want))
		})
	}
}

// clientReader defines expect(name, element, want) for the client attributes.
const clientReader = checkAndThrowsScript + `
function client(e) { return [e.clientLeft, e.clientTop, e.clientWidth, e.clientHeight].join(" "); }
function expect(name, e, want) { check(client(e), want, name); }
`

// clientBox is the style of a box whose four borders and four paddings
// differ: the padding box of its 100x80 content box is 114x88.
const clientBox = "width:100px;height:80px;border-style:solid;border-width:2px 3px 4px 5px;padding:1px 6px 7px 8px;"

// styled is a #t with clientBox, style and content.
func styled(style, content string) string {
	return `<div id="t" style="` + clientBox + style + `">` + content + `</div>`
}

const overflowing = `<div style="width:300px;height:300px"></div>`

// The padding box less the scrollbars, without one 0 (Element::clientWidth →
// PhysicalClientRect → LayoutBox::PhysicalPaddingBoxRect).
func TestElementClientBox(t *testing.T) {
	runClientCases(t, []clientCase{
		{"plain", styled("", ""), "5 2 114 88"},
		{"border-box", styled("box-sizing:border-box", ""), "5 2 92 74"},
		{"overflow scroll", styled("overflow:scroll", overflowing), "5 2 99 73"},
		{"overflow auto", styled("overflow:auto", overflowing), "5 2 99 73"},
		{"overflow auto without overflow", styled("overflow:auto", ""), "5 2 114 88"},
		{"overflow hidden", styled("overflow:hidden", overflowing), "5 2 114 88"},
		{"overflow clip", styled("overflow:clip", overflowing), "5 2 114 88"},
		{"overflow visible", styled("", overflowing), "5 2 114 88"},
		{"thin scrollbars", styled("overflow:scroll;scrollbar-width:thin", ""), "5 2 104 78"},
		{"no scrollbars", styled("overflow:scroll;scrollbar-width:none", ""), "5 2 114 88"},
		{"scrollbars wider than the box", `<div id="t" style="width:5px;height:5px;overflow:scroll"></div>`, "0 0 0 0"},
		{"fractions", `<div id="t" style="width:100.5px;height:50.4px;border:1.7px solid;padding:.3px"></div>`, "1 1 101 51"},
		{"percentage of nothing", `<div id="t" style="width:100px;height:50%;padding-top:10.5px"></div>`, "0 0 100 11"},
		{"visibility hidden", `<div id="t" style="visibility:hidden;width:10px;height:10px;border:2px solid"></div>`, "2 2 10 10"},
		{"list item", `<ul style="width:100px"><li id="t" style="height:20px">x</li></ul>`, "0 0 100 20"},
		{"flex item", `<div style="display:flex"><div id="t" style="width:298px;height:50px;border:1px solid;overflow:scroll"></div></div>`, "1 1 283 35"},
		{"absolute", `<div id="t" style="position:absolute;width:65px;height:50px;overflow:auto">` + overflowing + `</div>`, "0 0 50 35"},
		{"fieldset", `<fieldset id="t" style="width:100px;height:60px;border:4px solid;padding:3px;margin:0"></fieldset>`, "4 4 106 66"},
	})
}

// A box that is not there, or is not a LayoutBox, reads 0 (Element::
// GetLayoutBox).
func TestElementClientWithoutBox(t *testing.T) {
	const size = "width:50px;height:20px;border:2px solid"
	runClientCases(t, []clientCase{
		{"inline", `<span id="t" style="border:2px solid;padding:3px">text</span>`, "0 0 0 0"},
		{"empty inline", `<span id="t" style="border:2px solid"></span>`, "0 0 0 0"},
		{"line break", `a<br id="t">b`, "0 0 0 0"},
		{"display none", `<div id="t" style="display:none;` + size + `"></div>`, "0 0 0 0"},
		{"in display none", `<div style="display:none"><div id="t" style="` + size + `"></div></div>`, "0 0 0 0"},
		{"display contents", `<div id="t" style="display:contents;` + size + `">x</div>`, "0 0 0 0"},
		{"hidden input", `<input type="hidden" id="t">`, "0 0 0 0"},
	})
}

// The attributes are Element's: every element has them, no other node does,
// and a detached element reads 0.
func TestElementClientInterface(t *testing.T) {
	runWithLayout(t, `<!DOCTYPE html><body><svg id="s"></svg><math id="m"></math>x</body>`, clientReader+`
		["clientLeft", "clientTop", "clientWidth", "clientHeight"].forEach(function (name) {
			[document.documentElement, document.body, document.getElementById("s"), document.getElementById("m")].forEach(function (e) {
				if (!(name in e)) throw new Error(name + " is not in " + e.tagName);
			});
			var text = document.body.lastChild;
			check(name in text, false, name + " in a text node");
			check(text[name], undefined, "text." + name);
		});
		var detached = document.createElement("div");
		detached.style.width = "10px";
		expect("detached", detached, "0 0 0 0");
		expect("head", document.head, "0 0 0 0");
	`)
}

// scrollbar-gutter keeps its place out of the client box, also on the edge
// opposite the scrollbar (LayoutBox::ComputeScrollbars).
func TestElementClientScrollbarGutter(t *testing.T) {
	var cases []clientCase
	for _, c := range []struct{ overflow, stable, both string }{
		{"scroll", "5 2 99 73", "20 2 84 73"},
		{"auto", "5 2 99 88", "20 2 84 88"},
		{"hidden", "5 2 99 88", "20 2 84 88"},
		{"visible", "5 2 114 88", "5 2 114 88"},
		{"clip", "5 2 114 88", "5 2 114 88"},
	} {
		gutter := "overflow:" + c.overflow + ";scrollbar-gutter:stable"
		cases = append(cases,
			clientCase{c.overflow, styled(gutter, ""), c.stable},
			clientCase{c.overflow + " both-edges", styled(gutter+" both-edges", ""), c.both})
	}
	runClientCases(t, cases)
}

// A vertical scrollbar on the left is part of clientLeft: of a horizontal
// right-to-left box (ComputedStyle::ShouldPlaceBlockDirectionScrollbarOnLogicalLeft),
// and of no box in a vertical writing mode.
func TestElementClientWritingModes(t *testing.T) {
	var cases []clientCase
	for _, wm := range []string{"horizontal-tb", "vertical-rl", "vertical-lr", "sideways-rl", "sideways-lr"} {
		for _, dir := range []string{"ltr", "rtl"} {
			var scroll, gutter string
			switch {
			case wm != "horizontal-tb":
				scroll, gutter = "5 2 99 73", "5 2 114 73"
			case dir == "rtl":
				scroll, gutter = "20 2 99 73", "20 2 99 88"
			default:
				scroll, gutter = "5 2 99 73", "5 2 99 88"
			}
			style := "writing-mode:" + wm + ";direction:" + dir + ";"
			cases = append(cases,
				clientCase{wm + " " + dir, styled(style+"overflow:scroll", ""), scroll},
				clientCase{wm + " " + dir + " gutter", styled(style+"overflow:auto;scrollbar-gutter:stable", ""), gutter})
		}
	}
	runClientCases(t, cases)
}

// Replaced elements and form controls are boxes. A text field's client box
// is its content box in the inline axis, where it clips its text
// (PhysicalClientRect, InputClientRectWithoutInlinePadding).
func TestElementClientReplacedAndControls(t *testing.T) {
	const box = "border:2px solid;padding:3px"
	const field = "width:100px;height:20px;padding:5px 20px;border:2px solid"
	var fields []clientCase
	for _, typ := range []string{"text", "password", "search", "email", "tel", "url", "number", "bogus"} {
		// box-sizing, here and below: louis14's user agent sheet makes text
		// fields border-box, Chrome's (but for a search field) content-box.
		fields = append(fields, clientCase{typ + " input",
			`<input id="t" type="` + typ + `" style="box-sizing:content-box;` + field + `">`, "22 2 100 30"})
	}
	runClientCases(t, append(fields, []clientCase{
		{"canvas", `<canvas id="t" style="` + box + `"></canvas>`, "2 2 306 156"},
		{"iframe", `<iframe id="t" style="` + box + `"></iframe>`, "2 2 306 156"},
		{"image", `<img id="t" width="30" height="20" alt="" style="` + box + `">`, "2 2 36 26"},
		{"inline-block", `<span id="t" style="display:inline-block;width:20px;height:10px;border:3px solid;padding:4px"></span>`, "3 3 28 18"},
		{"border-box text input", `<input id="t" style="box-sizing:border-box;` + field + `">`, "22 2 56 16"},
		{"text input with unequal padding", `<input id="t" dir="rtl" style="box-sizing:content-box;width:100px;height:20px;padding:5px 30px 5px 10px;border:2px solid">`, "12 2 100 30"},
		{"vertical text input", `<input id="t" style="box-sizing:content-box;writing-mode:vertical-rl;width:20px;height:100px;padding:5px 20px;border:2px solid">`, "2 7 60 100"},
		{"button input", `<input id="t" type="button" value="b" style="` + field + `">`, "2 2 96 16"},
		{"textarea", `<textarea id="t" style="width:100px;height:50px;padding:5px 20px;border:2px solid"></textarea>`, "2 2 140 60"},
	}...))
}

// A table reads its whole border box, captions included (Element::
// clientWidth: box->IsTable() ? StitchedSize()), its cells their padding
// box.
func TestElementClientTables(t *testing.T) {
	table := func(style string) string {
		return `<table id="table" style="` + style + `"><caption id="cap" style="border:1px solid;height:20px">c</caption>` +
			`<colgroup><col style="width:50px"></colgroup>` +
			`<tbody><tr><td id="td" style="border:4px solid;padding:3px;height:30px">x</td></tr></tbody></table>`
	}
	type want struct{ id, client string }
	parts := func(table, caption, cell string) []want {
		return []want{{"table", table}, {"cap", caption}, {"td", cell}}
	}
	for _, c := range []struct {
		name, style string
		want        []want
	}{
		{"separate", "border:6px solid;padding:5px",
			parts("6 6 76 92", "1 1 74 20", "4 4 42 36")},
		{"collapsed", "border-collapse:collapse;border:6px solid;padding:5px",
			parts("3 3 56 70", "1 1 54 20", "3 3 44 36")},
		{"inline-table", "display:inline-table;border:6px solid",
			[]want{{"table", "6 6 66 82"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var script strings.Builder
			script.WriteString(clientReader)
			for _, w := range c.want {
				fmt.Fprintf(&script, "expect(%q, document.getElementById(%q), %q);\n", w.id, w.id, w.client)
			}
			runWithLayout(t, "<!DOCTYPE html>"+table(c.style), script.String())
		})
	}
}

// A box split over columns is measured as one piece: its inline size, and
// the block sizes of its fragments summed (LayoutBox::StitchedSize). Content
// that overflows into columns past the box's block end changes neither its
// size nor its block-end border.
func TestElementClientFragmented(t *testing.T) {
	const child = `<div style="height:250px"></div>`
	runClientCases(t, []clientCase{
		{"three columns", `<div style="columns:3;height:100px;column-fill:auto;width:320px;column-gap:10px">` +
			`<div id="t" style="border:4px solid;padding:2px">` + child + `</div></div>`, "4 4 92 254"},
		{"unequal borders", `<div style="columns:2;height:100px;column-fill:auto;width:210px;column-gap:10px">` +
			`<div id="t" style="height:180px;border-top:8px solid;border-bottom:2px solid"></div></div>`, "0 8 100 180"},
		{"overflow past the block end", `<div style="columns:3;height:100px;column-fill:auto;width:320px;column-gap:10px">` +
			`<div id="t" style="height:80px;border:4px solid">` + child + `</div></div>`, "4 4 92 80"},
		{"overflow past the block end, vertical-rl", `<div style="columns:3;height:320px;column-fill:auto;width:100px;column-gap:10px;writing-mode:vertical-rl">` +
			`<div id="t" style="width:80px;border-style:solid;border-width:2px 3px 4px 5px"><div style="width:250px"></div></div></div>`, "5 2 80 94"},
	})
}

// Of SVG, the outer <svg> and a <foreignObject> and what it holds are boxes;
// shapes, containers and inner <svg> elements are not.
func TestElementClientSVG(t *testing.T) {
	runWithLayout(t, `<!DOCTYPE html><svg id="svg" width="100" height="50" style="border:2px solid;padding:3px">
<g id="g"><rect id="rect" width="10" height="10"></rect></g><text id="text" y="20">hi<tspan id="tspan">a</tspan></text>
<foreignObject id="fo" width="40" height="30"><div id="fod" style="width:20px;height:10px;border:1px solid"></div></foreignObject>
<svg id="inner" width="10" height="10"></svg><image id="image" width="5" height="5"></image></svg>`, clientReader+`
		function id(s) { return document.getElementById(s); }
		expect("svg", id("svg"), "2 2 106 56");
		["g", "rect", "tspan", "inner", "image"].forEach(function (s) { expect(s, id(s), "0 0 0 0"); });
		expect("foreignObject", id("fo"), "0 0 40 30");
		expect("in foreignObject", id("fod"), "1 1 20 10");
	`)
}

// In standards mode the document element reads the viewport less its
// scrollbars (Element::IsViewportScrollElement, LayoutView::GetLayoutSize),
// and its own borders in clientLeft and clientTop; body reads its own box.
func TestElementClientViewport(t *testing.T) {
	for _, c := range []struct{ name, page, html, body string }{
		{"short page", `<!DOCTYPE html><body style="margin:0"><div style="height:30px"></div>`, "0 0 800 600", "0 0 800 30"},
		{"tall page", `<!DOCTYPE html><body style="margin:0"><div style="height:900px"></div>`, "0 0 785 600", "0 0 785 900"},
		{"root with borders", `<!DOCTYPE html><html style="border:5px solid;border-left-width:9px;margin:10px;width:100px;height:50px"><body style="margin:0;height:20px">`, "9 5 800 600", "0 0 100 20"},
		{"gutters are not scrollbars", `<!DOCTYPE html><html style="scrollbar-gutter:stable both-edges"><body style="margin:0;height:20px">`, "0 0 800 600", "0 0 770 20"},
		{"hidden overflow", `<!DOCTYPE html><html style="overflow:hidden"><body style="margin:0"><div style="height:900px"></div>`, "0 0 800 600", "0 0 800 900"},
		{"body scrolls the view", `<!DOCTYPE html><body style="margin:0;overflow:scroll;width:50px;height:50px">`, "0 0 785 585", "0 0 50 50"},
		{"root display contents", `<!DOCTYPE html><html style="display:contents"><body style="margin:0;height:20px">`, "0 0 800 600", "0 0 800 20"},
		{"body display none", `<!DOCTYPE html><body style="display:none">x`, "0 0 800 600", "0 0 0 0"},
		{"quirks", `<body style="margin:4px;border:2px solid"><div style="height:30px"></div>`, "0 0 800 600", "2 2 800 600"},
		{"quirks root with borders", `<html style="border:3px solid;margin:5px;height:100px;width:200px"><body style="margin:0">`, "3 3 200 100", "0 0 800 600"},
		{"quirks body display none", `<body style="display:none;border:3px solid">x`, "0 0 800 600", "0 0 800 600"},
		{"quirks body scrolls the view", `<body style="overflow:scroll;width:50px;height:50px;border:1px solid">x`, "0 0 785 585", "1 1 785 585"},
	} {
		t.Run(c.name, func(t *testing.T) {
			runWithLayout(t, c.page, clientReader+fmt.Sprintf(
				`expect("html", document.documentElement, %q); expect("body", document.body, %q);`, c.html, c.body))
		})
	}
}

// Each frame's document reads its own viewport.
func TestElementClientInFrame(t *testing.T) {
	frames := map[string]string{
		"std.html":    `<!DOCTYPE html><body style="margin:0"><div style="height:30px"></div>`,
		"tall.html":   `<!DOCTYPE html><body style="margin:0"><div style="height:900px"></div>`,
		"rtl.html":    `<!DOCTYPE html><html dir="rtl" style="overflow:scroll"><body>x`,
		"thin.html":   `<!DOCTYPE html><html style="overflow:scroll;scrollbar-width:thin"><body>x`,
		"quirks.html": `<body style="margin:0;border:2px solid">`,
	}
	const frame = ` style="width:200px;height:120px;border:0" src=`
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html>
<iframe id="std"`+frame+`std.html></iframe><iframe id="tall"`+frame+`tall.html></iframe>
<iframe id="rtl"`+frame+`rtl.html></iframe><iframe id="thin"`+frame+`thin.html></iframe>
<iframe id="quirks"`+frame+`quirks.html></iframe>
<body onload='`+clientReader+`
	function doc(id) { return document.getElementById(id).contentDocument; }
	expect("std", doc("std").documentElement, "0 0 200 120");
	expect("std body", doc("std").body, "0 0 200 30");
	expect("tall", doc("tall").documentElement, "0 0 185 120");
	expect("rtl", doc("rtl").documentElement, "0 0 185 105");
	expect("thin", doc("thin").documentElement, "0 0 190 110");
	expect("quirks body", doc("quirks").body, "2 2 200 120");
	document.body.setAttribute("data-ran", "1");
'>`, frames)
	expectBodyAttr(t, doc, "data-ran", "1")
}

// The script of css-values/vh-update-and-transition-in-subframe: the frame
// sizes a box from its documentElement.clientHeight, which follows the
// frame's height when the page changes it.
func TestElementClientSubframeViewportHeight(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html>
<iframe id="frame" src="child.html" style="width:600px;height:200px;border:1px solid"></iframe>
<body onload='
	var frame = document.getElementById("frame");
	frame.style.height = "300px";
	document.body.setAttribute("data-resized", frame.contentDocument.documentElement.clientHeight);
'>`,
		map[string]string{"child.html": `<!DOCTYPE html>
<body style="margin:0"><div id="ref"></div>
<script>
var h = document.documentElement.clientHeight;
document.getElementById("ref").style.height = Math.round(20 * h / 100) + "px";
document.body.setAttribute("data-read", h + " " + document.getElementById("ref").style.height);
</script>`})
	expectBodyAttr(t, frameDocument(t, doc, "frame"), "data-read", "200 40px")
	expectBodyAttr(t, doc, "data-resized", "300")
}
