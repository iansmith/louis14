package js

import (
	"strings"
	"testing"
)

// scrollIntoViewPrelude has the helpers the scripts below share. offsets
// reads the scroll offsets of the window and of the elements named, as
// "x,y x,y ...".
const scrollIntoViewPrelude = checkAndThrowsScript + `
function id(s) { return document.getElementById(s); }
function offsets() {
	var s = window.scrollX + "," + window.scrollY;
	for (var i = 0; i < arguments.length; i++) s += " " + id(arguments[i]).scrollLeft + "," + id(arguments[i]).scrollTop;
	return s;
}
function rect(e) { return e.getClientRects()[0]; }
function reset() { window.scrollTo(0, 0); }
// focusAt focuses the editable #target with the caret at offset in node, and
// returns where the window is then.
function focusAt(node, offset) {
	getSelection().collapse(node, offset);
	return refocus();
}
// focusWith is focusAt with a selection from offset i in a to j in b.
function focusWith(a, i, b, j) {
	var range = document.createRange();
	range.setStart(a, i); range.setEnd(b, j);
	getSelection().removeAllRanges(); getSelection().addRange(range);
	return refocus();
}
function refocus() {
	id("target").blur(); reset(); // the selection focused it
	id("target").focus(); return window.scrollY;
}
// reveal scrolls to a place, and returns the window's offsets then. A place is
// a caret's [node, offset], a selection's [node, offset, node, offset], or an
// element: one that has a tabindex is focused, any other centered.
function reveal(place) {
	if (place.length == 2) { focusAt(place[0], place[1]); return offsets(); }
	if (place.length == 4) { focusWith(place[0], place[1], place[2], place[3]); return offsets(); }
	reset();
	if (place.hasAttribute("tabindex")) place.focus();
	else place.scrollIntoView({block: "center", inline: "center"});
	return offsets();
}
function near(got, want, what, within) {
	within = within || 1;
	if (Math.abs(got - want) > within) throw new Error(what + ": got " + got + ", want " + want + " within " + within);
}
`

// scrollIntoViewCase is a page, laid out at 800x600 with no scrollbars and
// no body margin, and the script that checks it.
type scrollIntoViewCase struct{ name, page, script string }

func runScrollIntoViewCases(t *testing.T, cases []scrollIntoViewCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runWithLayout(t, `<!DOCTYPE html><style>html { scrollbar-width: none } body { margin: 0 }</style>`+tc.page, scrollIntoViewPrelude+tc.script)
		})
	}
}

// viewTarget is a 3000x4000 page with a 100x50 #target at (1000, 2000),
// given extra attributes and style.
func viewTarget(attributes, style string) string {
	return `<div style="width: 3000px; height: 4000px"></div><div id="target" ` + attributes +
		` style="position: absolute; left: 1000px; top: 2000px; width: 100px; height: 50px; ` + style + `"></div>`
}

// betweenFillers puts element 2000px down a page, with as much below it.
func betweenFillers(element string) string {
	const filler = `<div style="height: 2000px"></div>`
	return filler + element + filler
}

// revealCase has the content of an editable #target, t in the scripts, 250px
// wide at (1000, 2000), and the places to reveal in it. x is the element with
// that id, f and l the first and last child of t. want is where the window is
// scrolled to for each place.
type revealCase struct{ name, style, html, places, want string }

func runRevealCases(t *testing.T, tests []revealCase) {
	t.Helper()
	var cases []scrollIntoViewCase
	for _, tc := range tests {
		cases = append(cases, scrollIntoViewCase{tc.name, betweenFillers(`<style>body { width: 3000px }</style>
<div id="target" contenteditable style="margin-left: 1000px; width: 250px; font: 20px/40px Ahem; ` + tc.style + `">` + tc.html + `</div>`), `
			var t = id("target"), x = id("x"), f = t.firstChild, l = t.lastChild;
			check([` + tc.places + `].map(reveal).join(" "), "` + tc.want + `", "offsets");`})
	}
	runScrollIntoViewCases(t, cases)
}

// Element.scrollIntoView and scrollIntoViewIfNeeded in the view alone, 800x600:
// how each argument aligns the box (Element::scrollIntoView,
// core/dom/element.cc:2237 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :2349 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// Element::scrollIntoViewIfNeeded, :2454 and :2459;
// ResolveToPhysicalAlignment and GetScrollOffsetToExpose,
// core/scroll/scroll_into_view_util.cc:539 and :646, :711 and :818).
func TestScrollIntoViewAlignment(t *testing.T) {
	page := viewTarget("", "")
	runScrollIntoViewCases(t, []scrollIntoViewCase{
		{"no argument is block start, inline nearest", page, `
			id("target").scrollIntoView(); check(offsets(), "300,2000", "offset");`},
		{"undefined and null are the default options", page, `
			id("target").scrollIntoView(undefined); check(offsets(), "300,2000", "undefined"); reset();
			id("target").scrollIntoView(null); check(offsets(), "300,2000", "null");`},
		{"booleans", page, `
			id("target").scrollIntoView(true); check(offsets(), "300,2000", "true"); reset();
			id("target").scrollIntoView(false); check(offsets(), "300,1450", "false");`},
		{"other primitives convert to a boolean", page, `
			id("target").scrollIntoView(0); check(offsets(), "300,1450", "0"); reset();
			id("target").scrollIntoView("x"); check(offsets(), "300,2000", "x");`},
		{"options", page, `
			function to(options) { reset(); id("target").scrollIntoView(options); return offsets(); }
			check(to({}), "300,2000", "{}");
			check(to({block: "auto", inline: "auto"}), "300,2000", "auto");
			check(to({block: "start", inline: "start"}), "1000,2000", "start");
			check(to({block: "center", inline: "center"}), "650,1725", "center");
			check(to({block: "end", inline: "end"}), "300,1450", "end");
			check(to({block: "nearest", inline: "nearest"}), "300,1450", "nearest");
			check(to({behavior: "smooth"}), "300,2000", "behavior");`},
		{"a bad enum value throws a TypeError and scrolls nothing", page, `
			["block", "inline", "behavior", "container"].forEach(function(member) {
				var options = {}; options[member] = "top";
				throws(function() { id("target").scrollIntoView(options); }, "TypeError", member);
			});
			check(offsets(), "0,0", "offset");`},
		{"nearest keeps a visible box in place and uses the closest edge", page, `
			window.scrollTo(500, 1700); id("target").scrollIntoView({block: "nearest"});
			check(offsets(), "500,1700", "visible");
			window.scrollTo(2000, 3000); id("target").scrollIntoView({block: "nearest"});
			check(offsets(), "1000,2000", "before");`},
		{"scrollIntoViewIfNeeded", page, `
			id("target").scrollIntoViewIfNeeded(); check(offsets(), "650,1725", "hidden is centered");
			window.scrollTo(500, 1700); id("target").scrollIntoViewIfNeeded(); check(offsets(), "500,1700", "visible");
			window.scrollTo(1050, 1425); id("target").scrollIntoViewIfNeeded(); check(offsets(), "1000,1450", "partly visible");
			reset(); id("target").scrollIntoViewIfNeeded(false); check(offsets(), "300,1450", "false");
			reset(); id("target").scrollIntoViewIfNeeded(undefined); check(offsets(), "650,1725", "undefined");`},
		{"clamped to the scroll range", `<div style="height: 1000px"></div><div id="target" style="height: 10px"></div>`, `
			id("target").scrollIntoView(); check(offsets(), "0,410", "offset");`},
		{"start in right-to-left text is the right edge", viewTarget("", "direction: rtl"), `
			id("target").scrollIntoView({inline: "start"}); check(offsets(), "300,2000", "start");
			id("target").scrollIntoView({inline: "end"}); check(offsets(), "1000,2000", "end");`},
		{"block is horizontal in a vertical writing mode", viewTarget("", "writing-mode: vertical-rl"), `
			id("target").scrollIntoView(); check(offsets(), "300,1450", "default"); reset();
			id("target").scrollIntoView({block: "end", inline: "start"}); check(offsets(), "1000,2000", "end, start");`},
	})
}

// The scroll bubbles up the containing block chain, and each scroller scrolls
// by what the ones inside it left to do (GetScrollParent and
// PerformBubblingScrollIntoViewWithResult, core/scroll/
// scroll_into_view_util.cc:86 and :163 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :238 and :316 @
// feb46ee808abee961e9321277b70b55697d3f8ad; PaintLayerScrollableArea::
// ScrollIntoView, core/paint/paint_layer_scrollable_area.cc:2523 and :2548).
func TestScrollIntoViewBubbles(t *testing.T) {
	const nested = `<div style="height: 1000px"></div>
<div id="outer" style="overflow: hidden; border: 5px solid; width: 300px; height: 200px">
 <div style="height: 500px"></div>
 <div id="inner" style="overflow: hidden; border: 3px solid; width: 200px; height: 100px">
  <div style="height: 400px"></div><div id="target" style="height: 20px"></div><div style="height: 400px"></div>
 </div><div style="height: 500px"></div>
</div><div style="height: 3000px"></div>`
	runScrollIntoViewCases(t, []scrollIntoViewCase{
		// inner's contents start 503px down outer's; the page's outer at 1005.
		{"nested scrollers", nested, `
			id("target").scrollIntoView(); check(offsets("outer", "inner"), "0,1005 0,503 0,400", "offsets");`},
		{"container nearest scrolls the nearest scroller only", nested, `
			id("target").scrollIntoView({container: "nearest"}); check(offsets("outer", "inner"), "0,0 0,0 0,400", "nearest");
			id("target").scrollIntoView({container: "all"}); check(offsets("outer", "inner"), "0,1005 0,503 0,400", "all");`},
		{"a scroller does not scroll itself", nested, `
			id("inner").scrollTo(0, 50); id("inner").scrollIntoView();
			check(offsets("outer", "inner"), "0,1005 0,500 0,50", "offsets");`},
		{"what a clamped scroller left is scrolled by the view", `<div style="height: 1000px"></div>
<div id="inner" style="overflow: hidden; height: 100px"><div style="height: 180px"></div><div id="target" style="height: 20px"></div></div>
<div style="height: 3000px"></div>`, `
			id("target").scrollIntoView(); check(offsets("inner"), "0,1080 0,100", "offsets");`},
		{"an absolutely positioned target skips a scroller that does not contain it", `<div id="inner" style="overflow: hidden; height: 100px">
 <div style="height: 2000px"></div><div id="target" style="position: absolute; height: 20px"></div><div style="height: 2000px"></div></div>
<div style="height: 6000px"></div>`, `
			id("target").scrollIntoView(); check(offsets("inner"), "0,2000 0,0", "offsets");`},
		{"an absolutely positioned target scrolls a scroller that contains it", `<div id="inner" style="position: relative; overflow: hidden; height: 100px">
 <div style="height: 2000px"></div><div id="target" style="position: absolute; top: 700px; height: 20px"></div></div>
<div style="height: 3000px"></div>`, `
			id("target").scrollIntoView(); check(offsets("inner"), "0,0 0,700", "offsets");`},
		{"a fixed target does not scroll the view", `<div style="height: 3000px"></div>
<div style="position: fixed; top: 100px; width: 100px; height: 50px; overflow: hidden" id="inner"><div style="height: 300px"></div><div id="target" style="height: 10px"></div><div style="height: 300px"></div></div>`, `
			id("inner").scrollIntoView(); check(offsets("inner"), "0,0 0,0", "fixed box");
			id("target").scrollIntoView(); check(offsets("inner"), "0,0 0,300", "in a fixed box");`},
		{"overflow clip does not scroll", `<div id="inner" style="overflow: clip; height: 100px"><div style="height: 700px"></div><div id="target" style="height: 20px"></div></div>
<div style="height: 3000px"></div>`, `
			id("target").scrollIntoView(); check(offsets("inner"), "0,700 0,0", "offsets");`},
		{"negative offsets of a right-to-left scroller", `<div id="inner" style="direction: rtl; overflow: hidden; position: relative; width: 100px; height: 100px">
 <div style="width: 1000px; height: 10px"></div><div id="target" style="position: absolute; left: -500px; top: 0; width: 20px; height: 20px"></div></div>`, `
			id("target").scrollIntoView({inline: "nearest"}); check(offsets("inner"), "0,0 -500,0", "nearest");
			id("inner").scrollTo(0, 0);
			id("target").scrollIntoView({inline: "start"}); check(offsets("inner"), "0,0 -580,0", "start");`},
		{"hidden root", `<style>html { overflow: hidden }</style>` + viewTarget("", ""), `
			id("target").scrollIntoView(); check(offsets(), "300,2000", "offsets");
			check(document.documentElement.scrollTop, 2000, "document.documentElement.scrollTop");`},
		{"hidden body, visible root", `<style>body { overflow: hidden }</style>` + viewTarget("", ""), `
			id("target").scrollIntoView(); check(offsets(), "300,2000", "offsets");
			check(document.body.scrollTop, 0, "document.body.scrollTop");`},
		{"a contained body is its own scroller", `<style>body { overflow: hidden; contain: paint; height: 100px }</style>
<div style="height: 500px"></div><div id="target" style="height: 20px"></div><div style="height: 500px"></div>`, `
			id("target").scrollIntoView(); check(offsets(), "0,0", "offsets");
			check(document.body.scrollTop, 500, "document.body.scrollTop");`},
	})
}

// What is scrolled into view for an element that is not one box
// (LayoutInline::AnchorPhysicalLocation and
// AbsoluteBoundingBoxRectHandlingEmptyInline, core/layout/
// layout_inline.cc:467-501 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :521-555 @ feb46ee808abee961e9321277b70b55697d3f8ad), and nothing for one
// with no layout object.
func TestScrollIntoViewTargets(t *testing.T) {
	runScrollIntoViewCases(t, []scrollIntoViewCase{
		{"no box", betweenFillers(`<div id="none" style="display: none"></div><div id="contents" style="display: contents"><div>x</div></div>`), `
			id("none").scrollIntoView(); id("none").scrollIntoViewIfNeeded(); check(offsets(), "0,0", "none");
			id("contents").scrollIntoView(); check(offsets(), "0,0", "contents");
			document.createElement("div").scrollIntoView(); check(offsets(), "0,0", "not connected");`},
		{"an inline is all its lines", betweenFillers(`<div style="font: 20px/100px sans-serif"><span id="target">a<br>b<br>c</span></div>`), `
			id("target").scrollIntoView({block: "start"}); near(rect(id("target")).top, 0, "start");
			// rect is the first line's; the third is 200px further down.
			id("target").scrollIntoView({block: "end"}); near(rect(id("target")).bottom + 200, 600, "end");`},
		{"an inline with only an inline inside", betweenFillers(`<div><span id="target"><b id="b">x</b></span></div>`), `
			id("target").scrollIntoView(); near(rect(id("b")).top, 0, "top");`},
		{"an inline around a block", betweenFillers(`<span id="target"><div style="height: 50px"></div></span>`), `
			id("target").scrollIntoView(); check(offsets(), "0,2000", "offsets");`},
		{"an empty inline is where its next sibling is", betweenFillers(`<div><a id="target"></a><img style="width: 10px; height: 100px; vertical-align: top"></div>`), `
			id("target").scrollIntoView(); check(offsets(), "0,2000", "offsets");`},
		{"an inline in a later column", betweenFillers(`<div style="columns: 2; column-fill: auto; height: 1000px; font: 20px/500px sans-serif">
<p style="margin: 0">a<br>b<br>c<br><a id="target">d</a><a id="empty"></a>e</p></div>`), `
			id("target").scrollIntoView(); near(window.scrollY, 2500 + 250 - 12, "target", 6);
			reset(); id("empty").scrollIntoView(); near(window.scrollY, 2500 + 250 - 12, "empty", 6);`},
		// \xe9 is é in Latin-1, and invalid UTF-8.
		{"an empty inline beside invalid UTF-8", betweenFillers("<div>caf\xe9 <a id='target'></a><b id='b'>noir</b></div>"), `
			id("target").scrollIntoView(); near(rect(id("b")).top, 0, "top");`},
		// Must not take time quadratic in the number of spans: a script that
		// runs for longer than defaultTaskBudget is stopped, and fails.
		{"thousands of empty inlines", betweenFillers(`<div>ab<span id="target">` + strings.Repeat("<span></span>", 6000) + `</span><b id="b">cd</b></div>`), `
			id("target").scrollIntoView(); near(rect(id("b")).top, 0, "top");`},
		{"in a shadow tree", betweenFillers(`<div id="host"></div>`), `
			var root = id("host").attachShadow({mode: "open"});
			root.innerHTML = '<div style="height: 100px"></div><p style="margin: 0; height: 10px"></p>';
			root.querySelector("p").scrollIntoView(); check(offsets(), "0,2100", "offsets");`},
	})
}

// A frame's scroll goes on in the page that holds the frame, from the frame's
// own view (GetScrollParent and AdjustRectAndParamsForParentFrame,
// core/scroll/scroll_into_view_util.cc:86 and :134 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :238 and :286 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestScrollIntoViewFromFrame(t *testing.T) {
	const page = `<!DOCTYPE html><style>html { scrollbar-width: none } body { margin: 0 }</style>
<div style="height: 1000px"></div>
<iframe id="frame" src="child.html" style="display: block; border: 5px solid; width: 200px; height: 100px"></iframe>
<div style="height: 3000px"></div>`
	for _, tc := range []struct {
		name, style   string
		frameY, pageY float64 // vertical scroll offsets
	}{
		{"in flow", "", 700, 1005},
		// The scroll stops at the frame a box is fixed to.
		{"fixed to the frame", "position: fixed; top: 0; ", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, _ := runPageWithFrames(t, page, map[string]string{
				"child.html": `<!DOCTYPE html><style>html { scrollbar-width: none } body { margin: 0 }</style>
<div style="height: 700px"></div><div id="target" style="` + tc.style + `height: 20px"></div><div style="height: 700px"></div>
<script>document.getElementById("target").scrollIntoView();</script>`,
			})
			if got := frameDocument(t, doc, "frame").Root.ScrollOffset.Y; got != tc.frameY {
				t.Errorf("the frame is scrolled to %v, want %v", got, tc.frameY)
			}
			if got := doc.Root.ScrollOffset.Y; got != tc.pageY {
				t.Errorf("the page is scrolled to %v, want %v", got, tc.pageY)
			}
		})
	}
}

// onePixelImage is the URL of an image to stretch.
const onePixelImage = "data:image/gif;base64,R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"

// focus() scrolls the element it focuses into view: centered when it is out of
// view, not at all when it is in view, only vertically when it sticks out
// sideways (Element::UpdateSelectionOnFocus, core/dom/element.cc:8559 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :8993 @
// feb46ee808abee961e9321277b70b55697d3f8ad). All cases pass in Chrome 159.
func TestFocusScrollsIntoView(t *testing.T) {
	page := viewTarget(`tabindex="1"`, "")
	const centered = `
			id("target").focus(); var r = rect(id("target"));
			near((r.top + r.bottom) / 2, 300, "middle");`
	runScrollIntoViewCases(t, []scrollIntoViewCase{
		{"out of view", page, `id("target").focus(); check(offsets(), "650,1725", "offset");`},
		{"in view", page, `window.scrollTo(500, 1700); id("target").focus(); check(offsets(), "500,1700", "offset");`},
		{"partly in view", page, `window.scrollTo(1050, 1425); id("target").focus(); check(offsets(), "1050,1450", "offset");`},
		{"preventScroll", page, `
			id("target").focus({preventScroll: true}); check(offsets(), "0,0", "offset");
			check(document.activeElement, id("target"), "focused");`},
		{"already focused", page, `
			id("target").focus(); window.scrollTo(0, 0); id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"an element that is not focusable", viewTarget("", ""), `id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"a scroller around it", `<div id="inner" style="overflow: hidden; height: 100px"><div style="height: 500px"></div>
<div id="target" tabindex="0" style="height: 20px"></div><div style="height: 500px"></div></div>`, `
			id("target").focus(); check(offsets("inner"), "0,0 0,460", "offsets");`},
		{"button", betweenFillers(`<button id="target">x</button>`), centered},
		{"disabled button", betweenFillers(`<button id="target" disabled>x</button>`), `id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"button in a disabled fieldset", betweenFillers(`<fieldset disabled><button id="target">x</button></fieldset>`), `
			id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"SVG link", betweenFillers(`<svg style="display: block" width="100" height="100"><a id="target" href="#"><rect width="100" height="100"/></a></svg>`), `
			id("target").focus(); check(offsets(), "0,1750", "offset");`},
		{"link", betweenFillers(`<a id="target" href="#">x</a>`), centered},
		{"anchor without href", betweenFillers(`<a id="target">x</a>`), `id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"text field", betweenFillers(`<input id="target">`), centered},
		{"select() does not scroll", betweenFillers(`<textarea id="target"></textarea>`), `id("target").select(); check(offsets(), "0,0", "offset");`},
		{"iframe", betweenFillers(`<iframe id="target"></iframe>`), `id("target").focus(); check(offsets(), "0,0", "offset");`},
		// The caret is revealed, not the box: a tall box ends up with its
		// first line in the middle.
		{"textarea", betweenFillers(`<textarea id="target" style="display: block; margin: 0; border: 0; padding: 0; height: 1000px; line-height: 20px"></textarea>`), `
			id("target").focus(); near(window.scrollY, 1710, "offset");`},
		{"editable element", betweenFillers(`<div id="target" contenteditable style="height: 3000px; line-height: 20px"></div>`), `
			id("target").focus(); near(window.scrollY, 1710, "offset");`},
		// The caret between narrow and wide letters goes to the middle of
		// the box.
		{"caret within a text", `<style>div { font-size: 20px; white-space: nowrap }</style>
<div id="target" contenteditable style="width: 100px; height: 30px; overflow: hidden">` + strings.Repeat("i", 60) + strings.Repeat("W", 60) + `</div>
<div id="narrow" style="position: absolute">` + strings.Repeat("i", 60) + `</div>`, `
			focusAt(id("target").firstChild, 60); near(id("target").scrollLeft, id("narrow").offsetWidth - 50, "offset");`},
		// The caret at a place in an element, where the selection was left.
		{"caret between an element's children", betweenFillers(`<style>p { margin: 0; height: 1000px; line-height: 20px }</style>
<div id="target" contenteditable><p>a</p><p>b</p><p></p><p style="height: 100px"><img style="display: block; width: 10px; height: 100px"></p></div>`), `
			var t = id("target");
			near(focusAt(t, 0), 1710, "before the first text");
			near(focusAt(t, 1), 2710, "before the second text");
			near(focusAt(t, 2), 3710, "before an empty block");
			near(focusAt(t.children[2], 0), 3710, "in an empty block");
			near(focusAt(t.children[3], 1), 4709, "after an image");
			t.lastChild.remove(); t.lastChild.remove();
			near(focusAt(t, 2), 2710, "at the end");`},
		{"caret before a line break", betweenFillers(`<div id="target" contenteditable style="line-height: 1000px">a<br>b</div>`), `
			near(focusAt(id("target"), 1), 2200, "offset");`},
		{"caret between flex items", betweenFillers(`<style>span { height: 1000px; line-height: 20px }</style>
<div id="target" contenteditable style="display: flex; flex-direction: column"><span>a</span><span>b</span></div>`), `
			near(focusAt(id("target"), 1), 2710, "offset");`},
		{"caret in a later column", betweenFillers(`<div style="columns: 2; column-fill: auto; height: 2000px; line-height: 1000px">
<p id="target" contenteditable style="margin: 0">a<br>b<br>c<br>d</p></div>`), `
			near(focusAt(id("target").lastChild, 1), 3200, "offset");`},
		// The place in the text is kept across what layout leaves out of its
		// boxes: a line's trailing space, a line break, a soft hyphen.
		{"caret below wrapped lines", betweenFillers(`<div id="target" contenteditable style="width: 1em; overflow-wrap: normal; font-size: 20px; line-height: 20px">` + strings.Repeat("aaaa ", 150) + `</div>`), `
			near(focusAt(id("target").firstChild, 5 * 74 + 1), 2000 + 74 * 20 - 290, "offset");`},
		{"caret below preserved line breaks", betweenFillers(`<pre id="target" contenteditable style="margin: 0; line-height: 20px">` + strings.Repeat(" a\n", 100) + strings.Repeat("\n", 100) + `a</pre>`), `
			var t = id("target").firstChild;
			near(focusAt(t, 3 * 99), 2000 + 99 * 20 - 290, "in the text");
			near(focusAt(t, 3 * 100 + 50), 2000 + 150 * 20 - 290, "in an empty line");
			near(focusAt(t, 3 * 100 + 100), 2000 + 200 * 20 - 290, "in the last line");`},
		{"caret above the first text", betweenFillers(`<pre id="target" contenteditable style="margin: 0; line-height: 20px">x` + strings.Repeat("\n", 100) + `a</pre>`), `
			id("target").firstChild.data = id("target").firstChild.data.slice(1);
			near(focusAt(id("target").firstChild, 10), 2000 + 10 * 20 - 290, "offset");`},
		{"caret after soft hyphens", betweenFillers(`<div id="target" contenteditable style="line-height: 20px">` + strings.Repeat("a&shy;", 30) + ` ` + strings.Repeat("a", 200) + `</div>`), `
			near(focusAt(id("target").firstChild, 2 * 29), 1710, "offset");`},
		// The place between two lines that nothing separates is in the second.
		{"caret at a break within a word", betweenFillers(`<div id="target" contenteditable style="width: 20px; word-break: break-all; font: 20px/20px Ahem">abcdef</div>`), `
			var lines = id("target").offsetHeight / 20, perLine = 6 / lines;
			near(focusAt(id("target").firstChild, perLine), 1730, "second line");
			near(focusAt(id("target").firstChild, 6), 2000 + (lines - 1) * 20 - 290, "end");`},
		// A range is revealed as a whole, not its start: what of it the boxes
		// around it do not clip, and nothing when that is nothing.
		{"selected range", betweenFillers(`<style>p { margin: 0; height: 1000px; line-height: 20px }</style>
<div id="target" contenteditable><p>abc</p><p>def</p><p style="line-height: 0"><img src="` + onePixelImage + `" style="width: 10px; height: 100px"></p></div>`), `
			var t = id("target"), p = t.children;
			near(focusWith(p[0].firstChild, 1, p[1].firstChild, 2), 2210, "two texts");
			near(focusWith(t, 0, t, 2), 2210, "two blocks");
			near(focusWith(p[1].firstChild, 0, p[1].firstChild, 2), 2710, "the second text");
			near(focusWith(t, 1, t, 3), 3250, "a text and an image");
			near(focusWith(p[0].firstChild, 3, p[1].firstChild, 0), 0, "no character");`},
		{"selected range sideways", `<div id="target" contenteditable style="width: 100px; height: 30px; overflow: hidden; white-space: nowrap; font-size: 20px">` + strings.Repeat("W", 60) + `</div>
<div id="wide" style="position: absolute; font-size: 20px">WWWWWWWWWW</div>`, `
			var text = id("target").firstChild, ten = id("wide").offsetWidth;
			focusWith(text, 20, text, 22); check(id("target").scrollLeft, 0, "a range out of view");
			focusWith(text, 3, text, 22); check(id("target").scrollLeft, 0, "a range partly in view");
			focusAt(text, 20); near(id("target").scrollLeft, 2 * ten - 50, "a caret", 2);`},
		// The caret beside a box in a line is at the bottom of the line.
		{"caret before an image and a text", betweenFillers(`<div id="target" contenteditable style="line-height: 20px"><p style="margin: 0"><img src="` + onePixelImage + `" style="display: block; height: 2000px">text</p></div>`), `
			near(focusAt(id("target"), 0), 1709, "offset");`},
		// It is as tall as the font without its line gap, 18px here.
		{"caret before an image, in a font with a line gap", betweenFillers(`<div id="target" contenteditable style="font: 400px 'Liberation Serif'"><img src="` + onePixelImage + `" style="display: block; height: 2000px"></div>`), `
			near(focusAt(id("target"), 0), 1922, "offset");`},
		{"caret before an image in the first of many lines", betweenFillers(`<div id="target" contenteditable style="line-height: 20px"><p style="margin: 0"><img src="` + onePixelImage + `" style="height: 100px; vertical-align: top"><br>` + strings.Repeat("a<br>", 100) + `</p></div>`), `
			near(focusAt(id("target"), 0), 1750, "offset");`},
		{"caret after the last line breaks", betweenFillers(`<pre id="target" contenteditable style="margin: 0; line-height: 20px">a` + strings.Repeat("\n", 100) + `</pre>`), `
			near(focusAt(id("target"), 0), 1710, "before the text");
			near(focusAt(id("target"), 1), 3690, "after the text");
			near(focusAt(id("target").firstChild, 100), 3690, "before the last break");
			near(focusAt(id("target").firstChild, 101), 3690, "at the end of the text");`},
		{"caret after the last line breaks of a textarea", betweenFillers(`<textarea id="target" style="display: block; margin: 0; border: 0; padding: 0; height: 3000px; line-height: 20px; white-space: pre-wrap"></textarea>`), `
			id("target").focus({preventScroll: true});
			id("target").value = "a" + "\n".repeat(100);
			id("target").blur();
			id("target").focus(); near(window.scrollY, 3710, "offset");`},
		// An empty inline is where it would have text.
		{"empty editable inline", betweenFillers(`<div style="line-height: 20px"><img src="` + onePixelImage + `" style="display: block; height: 500px">x <span id="target" contenteditable></span> y</div>`), `
			id("target").focus(); near(window.scrollY, 2210, "offset");`},
		{"empty editable inline after a line break", betweenFillers(`<div style="line-height: 20px">` + strings.Repeat("x<br>", 25) + `<span id="target" contenteditable></span></div>`), `
			id("target").focus(); near(window.scrollY, 2210, "offset");`},
		{"caret in an empty inline-block after a line break", betweenFillers(`<div id="target" contenteditable style="line-height: 20px">` + strings.Repeat("x<br>", 25) + `<span style="display: inline-block; width: 100px; height: 20px"></span></div>`), `
			near(focusAt(id("target"), 50), 2210, "before"); near(focusAt(id("target").lastChild, 0), 2210, "inside");`},
		// A text control has its own selection, whatever the page's is.
		{"page selected around a textarea", betweenFillers(`<textarea id="target" style="display: block; margin: 0; border: 0; padding: 0; height: 3000px; line-height: 20px">` + strings.Repeat("a\n", 100) + `</textarea>`), `
			getSelection().selectAllChildren(document.body);
			id("target").focus(); near(window.scrollY, 1710, "offset");`},
		{"empty vertical-rl element", `<div id="target" contenteditable style="writing-mode: vertical-rl; width: 3000px; height: 100px; line-height: 20px"></div>`, `
			id("target").focus(); check(offsets(), "2200,0", "offset");`},
		{"caret after a tall image in vertical-rl", `<div id="target" contenteditable style="writing-mode: vertical-rl; width: 100px; height: 3000px"><img src="` + onePixelImage + `" style="width: 20px; height: 2000px"></div>`, `
			near(focusAt(id("target"), 1), 1700, "offset");`},
		{"caret beside a tall image in sideways-lr", `<div id="target" contenteditable style="writing-mode: sideways-lr; width: 100px; height: 3000px"><img src="` + onePixelImage + `" style="width: 20px; height: 2000px"></div>`, `
			near(focusAt(id("target"), 0), 2400, "before"); near(focusAt(id("target"), 1), 701, "after");`},
		{"caret in a blank line of a later column", betweenFillers(`<div style="columns: 2; column-fill: auto; height: 1000px"><pre id="target" contenteditable style="margin: 0; line-height: 20px">` + strings.Repeat("a\n", 50) + strings.Repeat("\n", 40) + `</pre></div>`), `
			near(focusAt(id("target").firstChild, 105), 1810, "sixth line of the column");
			near(focusAt(id("target").firstChild, 130), 2310, "thirty-first line of the column");`},
		{"object showing its fallback", betweenFillers(`<object id="target" tabindex="0" style="display: block; height: 100px">fallback</object>`), centered},
		{"object showing an image", betweenFillers(`<object id="target" tabindex="0" data="x.png" style="display: block; height: 100px"></object>`), centered},
		{"embed showing an image", betweenFillers(`<embed id="target" tabindex="0" src="x.png" style="display: block; height: 100px">`), centered},
		{"object without fallback", betweenFillers(`<object id="target" tabindex="0" type="text/html"> <param name="a"></object>`), `
			id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"embed", betweenFillers(`<embed id="target" tabindex="0">`), `id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"inert", betweenFillers(`<button id="target" inert>x</button>`), `id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"in an inert element", betweenFillers(`<div inert><p><button id="target">x</button></p></div>`), `
			id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"editable element, preventScroll", betweenFillers(`<div id="target" contenteditable style="height: 30px"></div>`), `
			id("target").focus({preventScroll: true}); check(offsets(), "0,0", "offset");`},
	})
}

// Where the caret is, for each kind of content beside it, writing mode and
// column. The caret before, inside and after the content is centered in the
// view; want has its middle for each, from the top left corner of the block's
// content box. In the second column all of it is further along the line, by
// the column's size. All values are Chrome 159's, in both columns.
func TestFocusRevealsCaretPlace(t *testing.T) {
	contents := []struct{ name, html, places string }{
		{"text", `aaaa`, `[t.firstChild, 0], [t.firstChild, 2], [t.firstChild, 4]`},
		{"image", `<img src="` + onePixelImage + `" style="width: 100px; height: 60px">`,
			`[t, 0], [t.firstChild, 0], [t, 1]`},
		{"br", `aa<br>aa`, `[t, 1], [t.childNodes[1], 0], [t, 2]`},
		{"empty block", `<div>aa</div><div style="block-size: 40px"></div><div>aa</div>`, `[t, 1], [t.childNodes[1], 0], [t, 2]`},
		// The parser drops the first line break of a <pre>.
		{"breaks at the start", "\n\n\naa", `[t.firstChild, 0], [t.firstChild, 1], [t.firstChild, 2]`},
		{"breaks at the end", "aa\n\n", `[t.firstChild, 2], [t.firstChild, 3], [t.firstChild, 4]`},
	}
	var cases []scrollIntoViewCase
	for _, mode := range []struct {
		name         string
		secondColumn string    // how much further on the second column is
		want         [6]string // for each of contents, three places
	}{
		{"horizontal-tb", "[200, 0]", [6]string{
			"[1,20], [41,20], [81,20]", "[1,37], [1,37], [100,37]", "[41,20], [41,20], [1,60]",
			"[1,60], [1,60], [1,100]", "[1,20], [1,60], [1,100]", "[41,20], [1,60], [1,60]"}},
		{"vertical-rl", "[0, 200]", [6]string{
			"[180,1], [180,41], [180,81]", "[150,1], [150,1], [150,60]", "[180,41], [180,41], [140,1]",
			"[140,1], [140,1], [100,1]", "[180,1], [140,1], [100,1]", "[180,41], [140,1], [140,1]"}},
		{"vertical-lr", "[0, 200]", [6]string{
			"[20,1], [20,41], [20,81]", "[50,1], [50,1], [50,60]", "[20,41], [20,41], [60,1]",
			"[60,1], [60,1], [100,1]", "[20,1], [60,1], [100,1]", "[20,41], [60,1], [60,1]"}},
		{"sideways-lr", "[0, -200]", [6]string{
			"[20,400], [20,361], [20,321]", "[57,400], [57,400], [57,341]", "[20,361], [20,361], [60,400]",
			"[60,400], [60,400], [100,400]", "[20,400], [60,400], [100,400]", "[20,361], [60,400], [60,400]"}},
	} {
		for _, column := range []struct{ name, style, lead, shift string }{
			{"one column", "", "", "[0, 0]"},
			{"second column", "columns: 2; column-gap: 0; column-fill: auto", `<div style="block-size: 200px"></div>`, mode.secondColumn},
		} {
			for i, content := range contents {
				cases = append(cases, scrollIntoViewCase{mode.name + "/" + column.name + "/" + content.name,
					`<div style="width: 4000px; height: 4000px"></div>
<div style="position: absolute; left: 1000px; top: 1000px; inline-size: 400px; block-size: 200px; writing-mode: ` + mode.name + `; ` + column.style + `">` + column.lead +
						`<pre id="target" contenteditable style="margin: 0; font: 20px/40px Ahem">` + content.html + `</pre></div>`, `
			var t = id("target"), want = [` + mode.want[i] + `], shift = ` + column.shift + `;
			[` + content.places + `].forEach(function(place, i) {
				var y = focusAt(place[0], place[1]);
				near(window.scrollX + 400, 1000 + want[i][0] + shift[0], "place " + i + ", x");
				near(y + 300, 1000 + want[i][1] + shift[1], "place " + i + ", y");
			});`})
			}
		}
	}
	runScrollIntoViewCases(t, cases)
}

// The caret in content that has no text of its own, whose text the parser or
// a pseudo-element changes, that a position cannot be in, or whose text is in
// table boxes or in both directions. All values are Chrome 159's.
func TestFocusRevealsCaretInSpecialContent(t *testing.T) {
	runRevealCases(t, []revealCase{
		// An empty editable block has a line all the same.
		{"empty block", "", ``, `[t, 0]`, "601,1720"},
		// At the top of its line: layout gives the empty block no line, so on the
		// baseline it is 14px lower than in Chrome, and the caret with it.
		{"empty inline-block", "display: inline-block; width: 50px; vertical-align: top", ``, `[t, 0]`, "601,1720"},
		{"only a comment", "white-space: pre-wrap", `<!---->`, `[t, 0]`, "601,1720"},
		// The white space of the page's source, which the style preserves.
		{"line break before a text", "white-space: pre-wrap", "\na", `[t, 0], [f, 0], [f, 2]`, "601,1720 601,1720 621,1760"},
		{"line break before a text, pre-line", "white-space: pre-line", "\na", `[t, 0], [f, 2]`, "601,1720 621,1760"},
		{"only a line break", "white-space: pre-wrap", "\n", `[t, 0]`, "601,1720"},
		{"tab before a text", "white-space: pre-wrap", "\ta", `[t, 0]`, "601,1720"},
		// The content of a pseudo-element has no place for the caret.
		{"only a pseudo-element", "height: 50px", `</div><style>#target:empty::before { content: "Type" }</style><div>`, `[t, 0]`, "601,1720"},
		{"paragraph with only a pseudo-element", "", `<style>p { margin: 0 } .g::before { content: "xx" }</style><p>x</p><p class="g"></p>`,
			`[t, 2], [l, 0]`, "601,1760 601,1760"},
		{"paragraph with only a block pseudo-element", "", `<style>p { margin: 0 } .g::before { content: "xx"; display: block }</style><p>x</p><p class="g"></p>`,
			`[t, 2], [l, 0]`, "601,1760 601,1760"},
		// A caret is only before or after a text control that is not focused.
		{"after a textarea", "", `ab<textarea style="width: 50px; height: 50px"></textarea>cd`, `[t, 2]`, "696,1735"},
		{"beside a textarea", "", `<textarea style="width: 50px; height: 50px">x</textarea>`, `[t, 0], [t, 1]`, "601,1735 656,1735"},
		{"ruby base", "", `<ruby>ab<rt>c</rt></ruby>`, `[t, 0], [f.firstChild, 1], [f.firstChild, 2]`, "601,1720 621,1720 641,1720"},
		{"letter-spacing", "letter-spacing: 60px; width: 900px", `abcdefgh`, `[f, 0], [f, 1], [f, 7]`, "601,1720 681,1720 1161,1720"},
		{"word-spacing", "word-spacing: 100px; width: 600px", `a b c d`, `[f, 1], [f, 2], [f, 6]`, "621,1720 741,1720 1021,1720"},
		{"first letter", "", `<style>#target::first-letter { color: red }</style>abc`, `[t, 0], [l, 0], [l, 1], [l, 3]`, "601,1720 601,1720 621,1720 661,1720"},
		{"first letter after white space", "", `<style>#x::first-letter { font-size: 40px }</style><div id="x"> "abc</div>`, `[x.firstChild, 0], [x.firstChild, 1], [x.firstChild, 2], [x.firstChild, 3], [x.firstChild, 4], [x.firstChild, 0, x.firstChild, 2]`, "601,1720 601,1720 641,1720 681,1726 701,1726 620,1723"},
		// In the block's font: layout leaves the preserved white space out of the
		// letter's box, which has it in Chrome.
		{"first letter after preserved white space", "white-space: pre-wrap", `<style>#x::first-letter { color: red }</style><div id="x"> abc</div>`, `[x.firstChild, 0], [x.firstChild, 1], [x.firstChild, 2], [x.firstChild, 4], [x.firstChild, 0, x.firstChild, 1], [x.firstChild, 0, x.firstChild, 2]`, "601,1720 621,1720 641,1720 681,1720 610,1720 620,1720"},
		{"only a first letter after preserved white space", "white-space: pre-wrap", `<style>#x::first-letter { color: red }</style><div id="x"> a</div>`, `[x.firstChild, 0], [x.firstChild, 1], [x, 0]`, "601,1720 621,1720 601,1720"},
		{"large first letter", "", `<style>#x::first-letter { font-size: 60px }</style><div id="x">abc</div>`, `[x.firstChild, 0], [x.firstChild, 1], [x.firstChild, 2]`, "601,1720 661,1732 681,1732"},
		{"floating first letter", "", `<style>#x::first-letter { float: left; font-size: 60px; line-height: 80px }</style><div id="x">abcd</div>`, `[x.firstChild, 0], [x.firstChild, 1], [x.firstChild, 2]`, "601,1740 661,1720 681,1720"},
		{"first letter of an inline", "", `<style>#x::first-letter { color: red }</style><div id="x"><b>a</b>bc</div>`, `[x, 0], [x.firstChild.firstChild, 1], [x.lastChild, 1]`, "601,1720 621,1720 641,1720"},
		{"text in both directions", "direction: rtl", `ab!! cd!`, `[f, 0], [f, 1], [f, 2], [f, 3], [f, 5], [f, 6], [f, 8]`, "850,1720 731,1720 751,1720 771,1720 811,1720 831,1720 691,1720"},
		{"text in an isolate", "", `<bdi>ab</bdi>ef`, `[l, 0], [f.firstChild, 2]`, "641,1720 641,1720"},
		{"text in an inline <div>", "", `<div style="display: inline">ab</div>ef`, `[l, 0]`, "641,1720"},
		{"right-to-left text that is cut off", "overflow: hidden; text-overflow: ellipsis; width: 60px; white-space: nowrap", `<bdo dir="rtl">abcdef</bdo>gh`, `[t, 0], [t, 1], [t, 2], [l, 1], [l, 0]`, "630,1720 630,1720 660,1720 641,1720 630,1720"},
		{"only line breaks without a box", "", `<div id="x" style="display: contents"><br><br></div><div>gh</div>`, `[t, 0], [x, 0], [x, 1], [x, 2]`, "601,1800 601,1800 601,1800 601,1800"},
		{"table in an element without a box", "", `<div id="x" style="display: contents"><table cellpadding="0" cellspacing="0"><tr><td>ab</table></div><div>gh</div>`, `[t, 0], [x, 0], [x, 1]`, "601,1720 601,1720 601,1760"},
		{"list item with only an empty inline", "", `<ul style="margin: 0"><li id="x"><span></span></ul>`, `[x, 0], [x, 1], [x.firstChild, 0]`, "641,1720 641,1720 641,1720"},
		{"empty orthogonal scroller", "", `<div id="x" style="writing-mode: vertical-rl; overflow: hidden; width: 30px"></div>`, `[x, 0]`, "601,1701"},
		{"empty block in an orthogonal scroller", "", `<div id="x" style="display: inline-block; writing-mode: vertical-rl; overflow: hidden; width: 30px"><div></div></div>`, `[x, 0]`, "601,1727"},
		{"line breaks in a relatively positioned inline", "", `ab<span id="x" style="position: relative; left: 7px; top: 9px"><br><br></span>cd`, `[x, 0], [x, 1], [x, 2]`, "641,1720 608,1769 601,1800"},
		{"table", "display: table; width: auto", `ab`, `[t, 0], [f, 1], [t, 1]`, "601,1720 621,1720 640,1720"},
		{"inline-table", "", `ab<b style="display: inline-table">cd</b>ef`, `[t, 1], [t.childNodes[1].firstChild, 1], [t, 2]`, "641,1720 661,1720 680,1720"},
		{"text and a cell in a table", "", `<div style="display: table"><span>ab</span><b style="display: table-cell">cd</b>ef</div>`, `[f.firstChild.firstChild, 1], [f.childNodes[1].firstChild, 1], [f.lastChild, 1]`, "621,1720 661,1720 701,1720"},
		{"text in table rows", "", `<div style="display: table-row">ab</div><div style="display: table-row">cd</div>`, `[t, 0], [f.firstChild, 1], [l.firstChild, 1]`, "601,1720 621,1720 621,1760"},
		{"right-to-left text with word-spacing", "", `<bdo dir="rtl" style="word-spacing: 60px">a bc</bdo>`, `[f.firstChild, 0], [f.firstChild, 1], [f.firstChild, 2], [f.firstChild, 3]`, "601,1720 721,1720 641,1720 621,1720"},
		{"directional formatting characters", "", `ab &#x202E;cd&#x202C; ef`, `[f, 0], [f, 3], [f, 5], [f, 6], [f, 8], [f, 10]`, "601,1720 661,1720 681,1720 701,1720 721,1720 761,1720"},
	})
}

// Which part of a selection is revealed: the box around the selected text,
// line breaks and images (LayoutSelection::AbsoluteSelectionBounds,
// core/editing/layout_selection.cc:1002 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// with a space's width for each line that ends in it. All values are Chrome
// 159's.
func TestFocusRevealsSelection(t *testing.T) {
	runRevealCases(t, []revealCase{
		{"line break", "", `ab<br>cd`, `[f, 0, f, 2], [t, 0, t, 2], [t, 1, t, 2], [t, 1, t, 3], [t, 0, t, 3], [f, 1, l, 1]`, "620,1720 630,1720 650,1720 630,1740 630,1740 630,1740"},
		{"last line break", "", `ab<br>`, `[t, 0, t, 2], [t, 1, t, 2]`, "630,1720 641,1720"},
		{"line break in its own font", "", `a<br style="font-size: 60px">d`, `[t, 0, t, 2], [t, 1, t, 2]`, "640,1720 650,1720"},
		{"empty line", "", `ab<br><br>cd`, `[t, 1, t, 2], [t, 2, t, 3], [t, 1, t, 3]`, "650,1720 610,1760 630,1740"},
		{"empty block", "", `<div>ab</div><div><br></div><div>cd</div>`, `[t, 0, t, 1], [t, 1, t, 2], [t, 0, t, 2], [t, 0, t, 3], [f.firstChild, 1, l.firstChild, 1]`, "620,1720 610,1760 630,1740 630,1760 630,1760"},
		// A script sets the text: the parser puts its line breaks elsewhere.
		{"preserved line breaks", "white-space: pre-wrap", `<span id="x"></span>`, `(x.textContent = "a\nb\n\nc", [x.firstChild, 1, x.firstChild, 2]), [x.firstChild, 3, x.firstChild, 4], [x.firstChild, 4, x.firstChild, 5], [x.firstChild, 0, x.firstChild, 6]`, "630,1720 630,1760 610,1800 620,1780"},
		{"from the end of a text", "", `<div>ab</div><div>cd</div>`, `[f.firstChild, 2, l.firstChild, 1], [f.firstChild, 2, l.firstChild, 0]`, "610,1760 0,0"},
		{"blocks in a table", "display: table; width: auto", `<div>ab</div><div>cd</div>`, `[t, 0, t, 1], [t, 1, t, 2], [t, 0, t, 2]`, "620,1720 620,1760 630,1740"},
		{"wrapped lines", "width: 80px", `<div>ab cd ef</div><div>gh</div>`, `[f.firstChild, 0, f.firstChild, 2], [f.firstChild, 0, f.firstChild, 3], [f.firstChild, 3, f.firstChild, 8], [t, 0, t, 1], [f.firstChild, 6, l.firstChild, 1]`, "620,1720 630,1720 630,1780 630,1760 630,1820"},
		{"empty inline before a block", "", `ab<span></span><div>cd</div>`, `[f, 0, l.firstChild, 1], [f, 1, l.firstChild, 0]`, "620,1740 630,1720"},
		{"empty inline with a border, right to left", "direction: rtl", `<bdo dir="rtl">ab</bdo><span style="border: 2px solid"></span><div>cd</div>`, `[f.firstChild, 0, l.firstChild, 1], [f.firstChild, 1, l.firstChild, 0]`, "830,1740 820,1720"},
		{"float below the line", "", `ab<i style="float: left; width: 240px">x</i><div>cd</div>`, `[f, 0, l.firstChild, 1], [f, 1, l.firstChild, 0]`, "620,1760 620,1740"},
		{"float after a space where the line wraps", "width: 70px; overflow-wrap: normal", `ab <i style="float: left">x</i>cd<div>ef</div>`, `[f, 0, l.firstChild, 1], [f, 1, t.childNodes[2], 1]`, "630,1760 630,1740"},
		{"float before a space where the line wraps", "width: 70px; overflow-wrap: normal", `ab<i style="float: left">x</i> cd<div>ef</div>`, `[f, 0, l.firstChild, 1], [f, 1, t.childNodes[2], 1], [f, 1, t.childNodes[2], 2]`, "630,1760 630,1720 630,1740"},
		{"table in an element without a box", "", `<div id="x" style="display: contents"><table cellpadding="0" cellspacing="0"><tr><td>ab</table></div><div>gh</div>`, `[t, 0, t, 1]`, "620,1720"},
		{"text wider than its scroller", "overflow-wrap: normal", `<div id="x" style="overflow: hidden; width: 30px">hello world foo bar baz qux</div><div>gh</div>`, `[x.firstChild, 1, x.firstChild, 13], [x.firstChild, 1, x.firstChild, 21]`, "615,1760 615,1800"},
		{"first letter wider than its scroller", "overflow-wrap: normal", `<style>#x::first-letter { font-size: 60px }</style><div id="x" style="overflow: hidden; width: 60px; line-height: 80px">hello wo</div><div>gh</div>`, `[x.firstChild, 5], [x.firstChild, 0, x.firstChild, 5]`, "660,1752 630,1746"},
		{"inline flexbox", "direction: rtl", `<div id="x" style="display: inline-flex; direction: ltr">ab</div><div>gh</div>`, `[t, 0, t, 2], [t, 0, t, 1], [x, 0, x, 1]`, "840,1740 830,1720 830,1720"},
		{"inline-block with a scrolled overflow", "", `ab<div id="x" style="display: inline-block; overflow: hidden; width: 60px; white-space: nowrap">cdefghij</div>kl`, `[f, 2, x.firstChild, 6], [f, 2, l, 1], [f, 1, x.firstChild, 6]`, "670,1720 670,1720 660,1727"},
		{"line cut off before a preserved line break", "overflow: hidden; text-overflow: ellipsis; width: 60px; white-space: pre", `<span id="x"></span>`, `(x.textContent = "abcdef\ngh", [x.firstChild, 4, x.firstChild, 7]), [x.firstChild, 2, x.firstChild, 8]`, "0,0 610,1760"},
		{"line cut off before a line break", "overflow: hidden; text-overflow: ellipsis; width: 60px; white-space: nowrap", `abcdef<br>gh`, `[t, 0, t, 1], [t, 0, t, 2], [t, 1, t, 2]`, "620,1720 620,1720 0,0"},
		{"right-to-left block", "direction: rtl", `ab<br>cd`, `[t, 0, t, 2], [t, 1, t, 2]`, "820,1720 800,1720"},
		{"centered lines", "text-align: center", `ab<br>cd`, `[t, 0, t, 2], [t, 1, t, 2]`, "735,1720 755,1720"},
		{"vertical-rl", "writing-mode: vertical-rl; height: 300px", `<div>ab</div><div>cd</div>`, `[t, 0, t, 1], [t, 0, t, 2]`, "830,1720 810,1730"},
		{"sideways-lr", "writing-mode: sideways-lr; height: 300px", `<div>ab</div><div>cd</div>`, `[t, 0, t, 1], [t, 0, t, 2]`, "620,1980 640,1970"},
		{"lines of an inline-block", "", `ab<span id="x" style="display: inline-block; width: 160px; height: 100px">x<br>yy</span>cd`, `[t, 1, t, 2], [x, 0, x, 2]`, "660,1740 660,1720"},
		{"two columns", "columns: 2; column-gap: 0; column-fill: auto; height: 40px; width: 300px", `ab<br>cd`, `[t, 0, t, 1], [t, 0, t, 3], [t, 2, t, 3]`, "620,1720 630,1720 620,1720"},
		{"text overflow", "overflow: hidden; text-overflow: ellipsis; white-space: nowrap; width: 100px", `abcdefghi`, `[f, 0, f, 9], [f, 3, f, 9]`, "640,1720 670,1720"},
		{"partly hidden lines", "overflow: hidden; height: 60px", `ab<br>cd<br>ef<br>gh`, `[t, 0, t, 7], [t, 4, t, 7]`, "630,1730 0,0"},
		{"cells of a table", "", `<table cellpadding="0" cellspacing="0"><tr><td>ab<td>cd<tr><td>e<td>f</table>`, `[t, 0, t, 1]`, "650,1740"},
		{"text and a cell in a table", "", `<div style="display: table"><span>ab</span><b style="display: table-cell">cd</b>ef</div>`, `[f, 0, f, 3]`, "660,1720"},
		{"absolutely positioned block", "", `<div id="x" style="position: absolute; top: 900px; left: 40px">xy</div>ab`, `[x.firstChild, 0, x.firstChild, 2], [t, 0, t, 1], [t, 1, t, 2], [t, 0, t, 2]`, "0,620 0,620 620,1720 40,1170"},
		{"hidden block", "", `<div style="position: absolute; top: 900px; visibility: hidden">xy</div>ab`, `[t, 0, t, 2]`, "620,1720"},
		{"out of the editable", "", `ab<br>cd</div><p id="x" style="margin: 0 0 0 1500px; font: 20px/40px Ahem">xyz</p><div>`, `[f, 0, x.firstChild, 2], [f, 1, x.firstChild, 0]`, "870,1760 630,1740"},
		{"shadow tree", "", `<div id="x"></div>ab`, `(x.attachShadow({mode: "open"}).innerHTML = '<p style="margin: 0 0 0 60px">xyz</p>', [t, 0, t, 2])`, "670,1740"},
		{"image", "", `ab<img src="` + onePixelImage + `" style="width: 60px; height: 10px; vertical-align: top">cd`, `[t, 0, t, 2], [t, 1, t, 2]`, "650,1720 670,1720"},
		{"image that is a block", "", `ab<img src="` + onePixelImage + `" style="display: block; width: 60px; height: 100px">cd`, `[t, 1, t, 2], [t, 0, t, 3]`, "630,1790 630,1790"},
		{"hidden image", "", `ab<img src="` + onePixelImage + `" style="visibility: hidden; width: 60px; height: 100px">cd`, `[t, 0, t, 2], [t, 0, t, 3]`, "620,1757 670,1757"},
		{"canvas", "", `ab<canvas style="width: 60px; height: 100px"></canvas>cd`, `[t, 1, t, 2], [t, 0, t, 3]`, "0,0 670,1757"},
		{"video", "", `ab<video style="width: 60px; height: 100px"></video>cd`, `[t, 1, t, 2], [t, 0, t, 2]`, "670,1757 650,1757"},
		{"pseudo-element", "", `<style>#x::before { content: "qq" }</style><span id="x">ab</span>cd`, `[t, 1, t, 2], [x.firstChild, 0, x.firstChild, 1], [t, 1, t, 3]`, "660,1720 650,1720 680,1720"},
		{"first letter", "", `<style>#target::first-letter { color: red }</style>abc`, `[l, 0, l, 1], [l, 0, l, 3], [l, 1, l, 2], [t, 1, t, 2]`, "610,1720 630,1720 630,1720 630,1720"},
		// Each end counts from the start of its own block, in both of them.
		{"floating first letter", "", `<style>#x::first-letter { float: left; font-size: 60px; line-height: 80px }</style><div id="x">abcdef</div><div>xy</div>`, `[x.firstChild, 0, x.firstChild, 1], [x.firstChild, 0, x.firstChild, 2], [x.firstChild, 1, x.firstChild, 3], [x.firstChild, 2, x.firstChild, 3], [x.firstChild, 0, l.firstChild, 1]`, "0,0 640,1740 660,1740 690,1720 690,1740"},
		{"part of a text in both directions", "direction: rtl", `ab!! cd!`, `[f, 0, f, 1], [f, 2, f, 4], [f, 1, f, 6]`, "720,1720 770,1720 780,1720"},
		{"part of a right-to-left text", "", `<bdo dir="rtl" style="word-spacing: 60px">a bc</bdo>`, `[f.firstChild, 0, f.firstChild, 1], [f.firstChild, 1, f.firstChild, 3]`, "730,1720 670,1720"},
	})
}

// Where an inline element without content is: its place in the line, in the
// height of its own font (LayoutInline::AbsoluteBoundingBoxRectHandlingEmptyInline
// and AnchorPhysicalLocation, core/layout/layout_inline.cc:544 and :521 @
// feb46ee808abee961e9321277b70b55697d3f8ad). All values are Chrome 159's.
func TestScrollIntoViewEmptyInline(t *testing.T) {
	runRevealCases(t, []revealCase{
		{"at the end", "", `ab<span id="x"></span>`, `x`, "641,1711"},
		{"at the end, focused", "", `ab<span id="x" tabindex="1"></span>`, `x`, "641,1711"},
		{"between texts, focused", "", `ab<span id="x" tabindex="1"></span>cd`, `x`, "641,1711"},
		{"with padding", "", `ab<span id="x" style="padding: 3px"></span>cd`, `x`, "643,1720"},
		{"with padding, at the end", "", `ab<span id="x" style="padding: 3px"></span>`, `x`, "643,1720"},
		{"with padding, alone", "", `<span id="x" style="padding: 3px"></span>`, `x`, "603,1720"},
		{"alone", "", `<span id="x"></span>`, `x`, "601,1711"},
		{"around one with padding", "", `ab<span id="x"><b style="padding: 3px"></b></span>cd`, `x`, "643,1720"},
		{"with a border", "", `ab<span id="x" style="border: 3px solid"></span>cd`, `x`, "643,1720"},
		{"with margins", "", `ab<span id="x" style="margin: 9px"></span>cd`, `x`, "650,1711"},
		{"with a background", "", `ab<span id="x" style="background: red"></span>cd`, `x`, "641,1711"},
		{"relatively positioned", "", `ab<b style="position: relative; left: 9px"><span id="x"></span></b>cd`, `x`, "650,1711"},
		{"in another font", "", `ab<span id="x" style="font-size: 10px"></span>cd`, `x`, "641,1719"},
		{"before a line break", "", `ab<span id="x"></span><br>cd`, `x`, "641,1711"},
		{"after a line break", "", `ab<br><span id="x"></span>`, `x`, "601,1751"},
		{"before a wrapped word", "width: 50px", `ab <span id="x"></span>cd`, `x`, "641,1711"},
		{"before an image", "", `ab<span id="x"></span><img src="` + onePixelImage + `" style="width: 60px; height: 100px">`, `x`, "641,1785"},
		{"after an image", "", `<img src="` + onePixelImage + `" style="width: 60px; height: 100px"><span id="x"></span>`, `x`, "661,1785"},
		{"before a float", "", `ab<span id="x"></span><i style="float: right">x</i>cd`, `x`, "641,1711"},
		{"before an absolutely positioned box", "", `ab<span id="x"></span><i style="position: absolute; top: 0">x</i>cd`, `x`, "641,1711"},
		{"before a block", "", `ab<span id="x"></span><div>cd</div>`, `x`, "641,1711"},
		{"in a vertical block", "", `<div style="writing-mode: vertical-rl; width: 50px"><span id="x"></span></div>`, `x`, "651,1701"},
		{"after a block in a vertical block", "", `<div style="writing-mode: vertical-rl; width: 90px"><div>ab</div><span id="x"></span></div>`, `x`, "651,1701"},
		{"at the start of what wraps", "width: 70px; overflow-wrap: normal", `ab <b><span id="x"></span>cd</b>`, `x`, "601,1751"},
		{"where a wider word would wrap", "width: 50px; overflow-wrap: normal", `ab <b><span id="x"></span>cd</b>`, `x`, "641,1711"},
		{"between blocks", "", `<div>ab</div><span id="x"></span><div>cd</div>`, `x`, "601,1741"},
		{"with padding, between blocks", "", `<div>ab</div><span id="x" style="padding: 3px"></span><div>cd</div>`, `x`, "603,1760"},
		{"after a block's margin", "", `<div style="margin: 10px 0">ab</div><span id="x"></span><div>cd</div>`, `x`, "601,1761"},
		{"with padding, after a block's margin", "", `<div style="margin: 10px 0">ab</div><span id="x" style="padding: 3px"></span><div>cd</div>`, `x`, "603,1780"},
		{"in a list item", "", `<ul style="margin: 0"><li><span id="x"></span></ul>`, `x`, "641,1711"},
		{"with padding, in a list item", "", `<ul style="margin: 0"><li><span id="x" style="padding: 3px"></span></ul>`, `x`, "643,1720"},
		{"in a list item without a marker", "", `<ul style="margin: 0; list-style: none"><li><span id="x"></span></ul>`, `x`, "641,1701"},
		{"around a line break", "", `ab<span id="x"><br></span>cd`, `x`, "641,1711"},
		{"around a line break, at the start", "", `<span id="x"><br></span>cd`, `x`, "601,1711"},
		{"right-to-left text", "direction: rtl", `ab<span id="x"></span>`, `x`, "811,1711"},
		{"after a right-to-left override", "", `ab<bdo dir="rtl">cd</bdo><span id="x"></span>`, `x`, "681,1711"},
		{"vertical-rl", "writing-mode: vertical-rl; height: 300px", `ab<span id="x"></span>`, `x`, "821,1741"},
	})
}
