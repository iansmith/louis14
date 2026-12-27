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
function near(got, want, what, within) {
	within = within || 1;
	if (Math.abs(got - want) > within) throw new Error(what + ": got " + got + ", want " + want + " within " + within);
}
`

// bareViewStyle begins a page with no scrollbars and no body margin.
const bareViewStyle = `<!DOCTYPE html><style>html { scrollbar-width: none } body { margin: 0 }</style>`

// scrollIntoViewCase is a page, laid out at 800x600 with no scrollbars and
// no body margin, and the script that checks it.
type scrollIntoViewCase struct{ name, page, script string }

func runScrollIntoViewCases(t *testing.T, cases []scrollIntoViewCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runWithLayout(t, bareViewStyle+tc.page, scrollIntoViewPrelude+tc.script)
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
		// Its own offset, 0,200 in Chrome 159, has no place to be kept yet.
		{"a scrolling fieldset", betweenFillers(`<fieldset style="margin: 0; padding: 0; border: 0; overflow: auto; height: 50px">
<div style="height: 200px"></div><div id="target" style="height: 20px"></div><div style="height: 200px"></div></fieldset>`), `
			id("target").scrollIntoView({container: "nearest"}); check(offsets(), "0,0", "nearest");
			id("target").scrollIntoView(); check(offsets(), "0,2000", "offsets");`},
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
		// The contents of these elements have no layout objects. A loaded
		// <object> hides its fallback.
		{"in an element that shows none of its contents", betweenFillers(`<canvas><button id="canvas">x</button></canvas><video><b id="video">x</b></video>
<audio controls><b id="audio">x</b></audio><select><option>0<option id="menu">1</select>
<select multiple size="1"><option>0<option id="multiple">1</select><input id="input"><textarea id="textarea"></textarea><img id="img" src="x.png">
<object type="image/png" data="` + pngDataURL(t, 1, 1) + `"><b id="object">x</b></object>`), `
			["canvas", "video", "audio", "menu", "multiple", "object"].forEach(function(s) { id(s).scrollIntoView(); check(offsets(), "0,0", s); });
			["input", "textarea", "img"].forEach(function(s) {
				id(s).appendChild(document.createElement("b")).scrollIntoView(); check(offsets(), "0,0", "in " + s);
			});`},
		{"in a frame in an element that shows none of its contents", betweenFillers(`<canvas><iframe id="frame" srcdoc="<button>x</button>"></iframe></canvas>`), `
			id("frame").contentDocument.querySelector("button").scrollIntoView(); check(offsets(), "0,0", "offsets");`},
		{"in the fallback of an object whose image is broken", betweenFillers(`<object type="image/png" data="data:image/png;base64,AAAA"><a id="target">x</a></object>`), `
			id("target").scrollIntoView(); near(rect(id("target")).top, 0, "top");`},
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
		// Blink does not allow a second element in a document
		// (Document::CanAcceptChild).
		{"a script put an element before the root", viewTarget("", ""), `
			document.documentElement.before(document.createElement("p"));
			id("target").scrollIntoView(); check(offsets(), "300,2000", "offsets");`},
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
	for _, tc := range []struct {
		name, style   string
		frameHeight   string
		frameY, pageY float64 // vertical scroll offsets
	}{
		{"in flow", "", "100px", 700, 1005},
		// The scroll stops at the frame a box is fixed to.
		{"fixed to the frame", "position: fixed; top: 0; ", "100px", 0, 0},
		{"a frame with no height", "", "0", 700, 1005},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, _ := runPageWithFrames(t, bareViewStyle+`
<div style="height: 1000px"></div>
<iframe id="frame" src="child.html" style="display: block; border: 5px solid; width: 200px; height: `+tc.frameHeight+`"></iframe>
<div style="height: 3000px"></div>`, map[string]string{
				"child.html": bareViewStyle + `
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

// An <object> showing a document hides its fallback and does not scroll into
// view when it is focused, also when its URL is relative to a frame's document
// and not to the page's.
func TestScrollToObjectInFrame(t *testing.T) {
	doc, _ := runPageWithFrames(t, bareViewStyle+betweenFillers(`<iframe id="frame" src="sub/a.html"></iframe>`)+`
<script>`+scrollIntoViewPrelude+`
var frame = id("frame").contentDocument;
frame.getElementById("object").focus(); check(offsets(), "0,0", "focus()");
frame.getElementById("fallback").scrollIntoView(); check(offsets(), "0,0", "scrollIntoView()");
</script>`, map[string]string{
		"sub/a.html": `<!DOCTYPE html><div style="height: 700px"></div><object id="object" tabindex="0" data="b.html"><a id="fallback">x</a></object>`,
		"sub/b.html": `<!DOCTYPE html>shown`,
	})
	if got := frameDocument(t, doc, "frame").Root.ScrollOffset.Y; got != 0 {
		t.Errorf("the frame is scrolled to %v, want 0", got)
	}
}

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
		{"focusable only the second time", betweenFillers(`<button id="disabled" disabled>x</button><button id="hidden" style="display: none">x</button>
<button id="inert" inert>x</button><div id="div">x</div>`), `
			function again(s, change) {
				reset(); id(s).focus({preventScroll: true}); change(id(s)); id(s).focus();
				var r = rect(id(s)); near((r.top + r.bottom) / 2, 300, s);
			}
			again("disabled", function(e) { e.removeAttribute("disabled"); });
			again("hidden", function(e) { e.style.display = ""; });
			again("inert", function(e) { e.removeAttribute("inert"); });
			again("div", function(e) { e.setAttribute("tabindex", "0"); });`},
		{"already focused, after an element that is not focusable", `<p id="other">x</p>` + page, `
			id("target").focus(); window.scrollTo(0, 0); id("other").focus(); id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"already focused, after a blur() of the element that is not focusable", betweenFillers(`<a id="target" href="#">x</a><p id="other">x</p>`), `
			id("target").focus(); id("other").focus(); id("other").blur(); reset(); id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"focused again after a blur()", betweenFillers(`<a id="target" href="#">x</a><p id="other">x</p>`), `
			id("target").focus(); id("other").focus(); id("target").blur(); reset();` + centered},
		{"focused again after an iframe", `<iframe id="frame"></iframe>` + betweenFillers(`<a id="target" href="#">x</a>`), `
			id("target").focus(); id("frame").focus(); check(document.activeElement, id("frame"), "focused"); reset();` + centered},
		{"area of an image", `<img usemap="#map" width="50" height="50">` + betweenFillers(`<map name="map"><area id="target" href="#"></map>`), `
			id("target").focus(); check(offsets(), "0,0", "offset"); check(document.activeElement, id("target"), "focused");`},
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
		{"button in a canvas", betweenFillers(`<canvas><button id="target">x</button></canvas>`), `
			id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"anchor without href", betweenFillers(`<a id="target">x</a>`), `id("target").focus(); check(offsets(), "0,0", "offset");`},
		{"text field", betweenFillers(`<input id="target">`), centered},
		// Then the caret, when the field is larger than the view.
		{"wide text field", betweenFillers(`<style>input { display: block; box-sizing: border-box; width: 2000px; height: 100px }</style>
<input id="target"><input id="end" style="text-align: end"><input id="rtl" dir="rtl">`), `
			function to(s) { id(s).blur(); reset(); id(s).focus(); return offsets(); }
			check(to("target"), "0,1750", "start"); check(to("end"), "1200,1850", "end"); check(to("rtl"), "1200,1950", "right-to-left");`},
		{"wide text field with a value", betweenFillers(`<style>input { display: block; box-sizing: border-box; width: 2000px; height: 100px; font: 20px Ahem }</style>
<input id="center" style="text-align: center" value="abcdefghij"><input id="end" style="text-align: end" value="abcdefghij"><input id="start" value="abcdefghij"><input id="password" type="password" style="text-align: end" value="abcdefghij"><div style="width: 3000px; height: 1px"></div>`), `
			function to(s) { id(s).blur(); reset(); id(s).focus(); return offsets(); }
			check(to("center"), "501,1750", "center"); check(to("end"), "1397,1850", "end"); check(to("start"), "0,1950", "start"); check(to("password"), "1397,2050", "password");`},
		{"tall text field", betweenFillers(`<input id="target" style="display: block; box-sizing: border-box; height: 1500px; padding-top: 700px">`), `
			id("target").focus(); check(offsets(), "0,2800", "offset");`},
		{"vertical text field", betweenFillers(`<input id="target" style="display: block; border: 0; padding: 0; writing-mode: vertical-rl; height: 1500px; text-align: end">`), `
			id("target").focus(); check(offsets(), "0,3200", "offset");`},
		{"select() does not scroll", betweenFillers(`<textarea id="target"></textarea>`), `id("target").select(); check(offsets(), "0,0", "offset");`},
		{"iframe", betweenFillers(`<iframe id="target"></iframe>`), `id("target").focus(); check(offsets(), "0,0", "offset");`},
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

// focus() leaves the focus and the scroll offsets alone when the element is
// not focusable, and focuses what stands in for a <label> or a shadow host
// (Element::Focus, IsFocusable, IsFocusableStyle and GetFocusableArea,
// core/dom/element.cc:8304, :8853, :933 and :8216 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :8727, :9287, :1002 and :8629 @
// feb46ee808abee961e9321277b70b55697d3f8ad; HTMLLabelElement::Focus,
// core/html/forms/html_label_element.cc:334). #t, below
// the view, is focused while #before has the focus; want is the id of what then
// has it (host>element in a shadow tree) and whether the page scrolled. All
// values are Chrome 159's.
func TestFocusChecksFocusability(t *testing.T) {
	const (
		refused = "before still"
		focused = "t scrolled"
		still   = "t still"
		image   = `<img usemap="#m" width="50" height="50">`
		area    = `<map name="m"><area id="t" href="#"></map>`
		tall    = `<p style="height: 500px">x</p>`
		wide    = `<p style="width: 500px; margin: 0">x</p>`
		listen  = `id("t").addEventListener("focus", function() {});`
	)
	scroller := func(overflow, content string) string {
		return `<div id="t" style="width: 50px; height: 50px; overflow: ` + overflow + `">` + content + `</div>`
	}
	shadow := func(host, options, content string) string {
		return host + `.attachShadow({mode: "open"` + options + `}).innerHTML = '` + content + `';`
	}
	const delegates, inner = `, delegatesFocus: true`, `id("t").shadowRoot.getElementById`

	var cases []scrollIntoViewCase
	for _, tc := range []struct{ html, script, want string }{
		// Element::SupportsFocus and its overrides.
		{`<div id="t">x</div>`, "", refused},
		{`<div id="t">x</div>`, listen, refused},
		{`<div id="t" tabindex="2147483647">x</div>`, "", focused},
		{`<div id="t" tabindex="99999999999">x</div>`, "", refused},
		{`<dialog id="t" open>x</dialog>`, "", focused},
		{`<dialog id="t">x</dialog>`, "", refused},
		{`<select size="3"><option id="t" tabindex="0">x</select>`, "", focused},
		{`<select><option id="t" tabindex="0">x</select>`, "", refused},
		{`<iframe id="t" tabindex="-1"></iframe>`, "", still},
		{`<iframe id="t" style="visibility: hidden"></iframe>`, "", refused},

		{`<div id="t" contenteditable=" true ">x</div>`, "", refused},

		// As the properties that reflect these attributes say.
		{`<div id="t">x</div>`, `id("t").tabIndex = -1;`, focused},
		{`<a id="t">x</a>`, `id("t").href = "#";`, focused},
		{`<video id="t"></video>`, `id("t").controls = true;`, focused},
		{`<button id="t" disabled>x</button>`, `id("t").disabled = false;`, focused},
		{`<button id="t">x</button>`, `id("t").disabled = true;`, refused},
		{`<fieldset id="f" disabled><input id="t"></fieldset>`, `id("f").disabled = false;`, focused},
		{`<div id="i" inert><input id="t"></div>`, `id("i").inert = false;`, focused},
		{`<div id="i"><input id="t"></div>`, `id("i").inert = true;`, refused},
		{`<dialog id="d"><input id="t"></dialog>`, `id("d").open = true;`, focused},
		{`<dialog id="d" open><input id="t"></dialog>`, `id("d").open = false;`, refused},

		// Element::IsFocusableStyle.
		{`<button id="t" style="display: contents">x</button>`, "", refused},
		{`<button id="t" style="visibility: hidden">x</button>`, "", refused},
		{`<div style="visibility: hidden"><button id="t" style="visibility: visible">x</button></div>`, "", focused},
		{`<div inert><p><button id="t">x</button></p></div>`, "", refused},
		{`<input id="t" type="hidden" tabindex="0">`, "", refused},

		// As it is before :focus matches.
		{`<style>a:not(:focus) { display: none }</style><a id="t" href="#">x</a>`, "", refused},
		{`<style>a { visibility: hidden } a:focus { visibility: visible }</style><a id="t" href="#">x</a>`, "", refused},
		{`<style>a:focus { display: none }</style><a id="t" href="#">x</a>`, "", still},
		{`<style>a:focus { position: absolute; top: 0 }</style><a id="t" href="#">x</a>`, "", still},

		// In a <canvas> the style is enough.
		{`<canvas><button id="t">x</button></canvas>`, "", still},
		{`<canvas><p><i id="t" tabindex="0">x</i></p></canvas>`, "", still},
		{`<canvas><iframe id="t"></iframe></canvas>`, "", still},
		{`<canvas><svg><rect id="t" tabindex="0"/></svg></canvas>`, "", still},
		{`<canvas><button id="t" style="visibility: hidden">x</button></canvas>`, "", refused},
		{`<canvas><button id="t" inert>x</button></canvas>`, "", refused},
		{`<canvas><b id="t" tabindex="0" style="display: contents">x</b></canvas>`, "", refused},
		{`<canvas><div style="display: none"><button id="t">x</button></div></canvas>`, "", refused},
		{`<canvas style="display: none"><button id="t">x</button></canvas>`, "", refused},
		{`<canvas style="visibility: hidden"><button id="t" style="visibility: visible">x</button></canvas>`, "", refused},
		{`<canvas>` + scroller("auto", tall) + `</canvas>`, "", refused},

		// HTMLMediaElement needs no style.
		{`<video id="t"></video>`, "", refused},
		{`<video id="t" controls inert></video>`, "", focused},
		{`<video id="t" controls style="visibility: hidden"></video>`, "", focused},
		{`<video id="t" tabindex="0" style="display: none"></video>`, "", still},
		{`<video><button id="t">x</button></video>`, "", refused},

		// HTMLPlugInElement: one showing a document, or as any other element.
		{`<object id="t"></object>`, "", still},
		{`<object id="t">fallback</object>`, "", refused},
		{`<object id="t" type="image/png" data="x.png"></object>`, "", refused},
		{`<object id="t" type="application/x-foo" data="x.foo"></object>`, "", refused},
		{`<embed id="t">`, "", refused},
		{`<embed id="t" src="x.png">`, "", refused},
		{`<embed id="t" type="application/x-foo" src="x.foo">`, "", refused},

		// CanBeKeyboardFocusableScroller.
		{scroller("auto", tall), "", focused},
		{scroller("hidden auto", tall), "", focused},
		{scroller("scroll", wide), "", focused},
		{scroller("auto", tall+`<button>x</button>`), "", focused},
		{scroller("auto", "x"), "", refused},
		{scroller("hidden", tall), "", refused},
		{scroller("auto hidden", tall), "", refused},
		{`<fieldset id="t" style="height: 50px; overflow: auto">` + tall + `</fieldset>`, "", refused},
		{`<div inert>` + scroller("auto", tall) + `</div>`, "", refused},

		// SVG: rendered graphics elements, which a listener makes focusable.
		{`<svg><rect id="t" tabindex="0" width="50" height="50"/></svg>`, "", focused},
		{`<svg><rect id="t" width="50" height="50"/></svg>`, "", refused},
		{`<svg><rect id="t" width="50" height="50"/></svg>`, listen, focused},
		{`<svg><rect id="t" width="50" height="50" onfocus="1"/></svg>`, "", focused},
		{`<svg><rect id="t" width="50" height="50"/></svg>`, `id("t").addEventListener("click", function() {});`, refused},
		{`<svg><defs><rect id="t" tabindex="0" width="50" height="50"/></defs></svg>`, listen, refused},
		{`<svg><symbol><a id="t" href="#">x</a></symbol></svg>`, "", refused},
		{`<svg><marker><g><rect id="t" tabindex="0"/></g></marker></svg>`, "", refused},
		{`<svg><title id="t" tabindex="0">x</title></svg>`, "", refused},

		// HTMLAreaElement: as the image of its map, which is scrolled into view.
		{image + area, "", focused},
		{image + `<map id="m" style="display: none"><p><area id="t" tabindex="0" inert></p></map>`, "", focused},
		{image + `<map name="m"><area id="t" href="#" tabindex="-1"></map>`, "", refused},
		{image + `<map name="m"><area id="t" href="#" tabindex="-99999999999"></map>`, "", focused},
		{image + `<map name="m"><area id="t"></map>`, "", refused},
		{image + `<map name="M"><area id="t" href="#"></map>`, "", refused},
		{image + `<map name="m"><map name="n"><area id="t" href="#"></map></map>`, "", refused},
		{`<img usemap="m" width="50" height="50">` + area, "", refused},
		{`<img usemap="#m" width="50" height="50" style="visibility: hidden">` + area, "", refused},
		{`<img usemap="#m" width="50" height="50" inert>` + area, "", refused},
		{`<img usemap="#m" style="display: none">` + image + area, "", refused},
		{area, "", refused},
		{`<area id="t" href="#">`, "", refused},

		// HTMLLabelElement::Focus.
		{`<label id="t" for="c">x</label><input id="c">`, "", "c scrolled"},
		{`<label id="t" for="c" style="display: none">x</label><input id="c">`, "", "c scrolled"},
		{`<label id="t"><input type="hidden"><input id="c"></label>`, "", "c scrolled"},
		{`<label id="t" tabindex="0" for="c">x</label><input id="c">`, "", focused},
		{`<label id="t" for="c"><input></label><div id="c" tabindex="0">x</div>`, "", refused},
		{`<label id="t" for="c">x</label><input id="c" disabled>`, "", refused},
		{`<label id="t">x</label>`, "", refused},

		// Element::GetFocusableArea.
		{`<div id="t" tabindex="0"></div>`, shadow(`id("t")`, delegates, `<b>x</b><input id="c"><input id="d">`), "t>c scrolled"},
		{`<div id="t"></div>`, shadow(`id("t")`, delegates, `<input id="c"><input id="d" autofocus disabled><input id="e" autofocus>`), "t>e scrolled"},
		{`<div id="t"></div>`, shadow(`id("t")`, delegates, `<label><input id="c"></label>`), "t>c scrolled"},
		{`<div id="t" style="display: contents"></div>`, shadow(`id("t")`, delegates, `<iframe id="c"></iframe>`), "t>c still"},
		{`<div id="t"></div>`, shadow(`id("t")`, delegates, `<div id="n"></div>`) + shadow(inner+`("n")`, delegates, `<input id="c">`), "t>n>c scrolled"},
		{`<div id="t"></div>`, shadow(`id("t")`, delegates, `<input id="c"><input id="d">`) +
			inner + `("d").focus({preventScroll: true});`, "t>d still"},
		{`<div id="t" tabindex="0"><button>x</button></div>`, shadow(`id("t")`, delegates, `<slot></slot>`), refused},
		{`<div id="t"></div>`, shadow(`id("t")`, "", `<input id="c">`), refused},
		{`<div id="t" tabindex="0"></div>`, shadow(`id("t")`, "", `<input id="c">`), focused},
	} {
		cases = append(cases, scrollIntoViewCase{tc.html + tc.script, `<button id="before">x</button>` + betweenFillers(tc.html), `
			id("before").focus();` + tc.script + `
			id("t").focus();
			var focused = document.activeElement, ids = focused.id;
			while (focused.shadowRoot && focused.shadowRoot.activeElement) {
				focused = focused.shadowRoot.activeElement; ids += ">" + focused.id;
			}
			check(ids + (window.scrollY > 0 ? " scrolled" : " still"), "` + tc.want + `", "focus()");`})
	}
	runScrollIntoViewCases(t, cases)
}

// The properties that make an element focusable reflect its attributes
// (Element::setTabIndex, core/dom/element.cc:846-862; HTMLElement::
// setContentEditable, core/html/html_element.cc:1169-1200; the .idl files under
// core/html/ have the others: all @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// All values are Chrome 159's.
func TestFocusabilityProperties(t *testing.T) {
	const page = `<div id="t">x</div><a id="a">x</a><b id="i" tabindex="2">x</b><input id="c">
		<svg id="s"></svg><details><summary id="m">x</summary><summary id="n">x</summary></details>`
	runScrollIntoViewCases(t, []scrollIntoViewCase{
		{"tabIndex", page, `
			var t = id("t"), s = id("s"), ids = ["t", "a", "i", "c", "s", "m", "n"];
			check(ids.map(function(e) { return id(e).tabIndex; }).join(), "-1,0,2,0,-1,0,-1", "tabIndex");
			t.tabIndex = "3x"; check(t.getAttribute("tabindex"), "0", "not a number");
			t.tabIndex = 4.7; check(t.getAttribute("tabindex"), "4", "a fraction");
			s.tabIndex = 5; check(s.getAttribute("tabindex"), "5", "SVG");
			t.setAttribute("tabindex", "99999999999"); check(t.tabIndex, -1, "out of range");`},
		{"contentEditable", page, `
			var t = id("t");
			check(t.contentEditable, "inherit", "no attribute");
			t.contentEditable = "TRUE"; check(t.getAttribute("contenteditable"), "true", "attribute");
			t.focus(); check(document.activeElement.id, "t", "focus()");
			t.setAttribute("contenteditable", ""); check(t.contentEditable, "true", "empty");
			t.setAttribute("contenteditable", "x"); check(t.contentEditable, "inherit", "invalid");
			t.contentEditable = "inherit"; check(t.hasAttribute("contenteditable"), false, "inherit");
			throws(function() { t.contentEditable = "x"; }, "SyntaxError", "invalid value");`},
		{"every interface with them", page, `
			var tags = {
				disabled: ["button", "fieldset", "input", "optgroup", "option", "select", "textarea"],
				controls: ["audio", "video"],
				inert: ["a", "button", "div", "input", "video"],
				open: ["details", "dialog"],
			};
			for (var key in tags) tags[key].forEach(function(tag) {
				var e = document.createElement(tag), what = tag + "." + key;
				check(e[key], false, what); check(key in e, true, what + " in");
				var keys = []; for (var k in e) keys.push(k);
				check(keys.indexOf(key) >= 0, true, what + " for in");
				e[key] = 1; check(e.getAttribute(key), "", what + " set"); check(e[key], true, what + " true");
				e[key] = 0; check(e.hasAttribute(key), false, what + " unset");
			});
			["a", "area"].forEach(function(tag) {
				var e = document.createElement(tag);
				check(e.href, "", tag + ".href"); e.href = "#x"; check(e.getAttribute("href"), "#x", tag + ".href set");
			});`},
		{"an element without them", page, `
			var t = id("t");
			["disabled", "controls", "href", "open"].forEach(function(key) {
				check(key in t, false, key + " in");
				t[key] = true; check(t[key], true, key); check(t.hasAttribute(key), false, key + " attribute");
			});`},
	})
}

// An inline element without content has a place too (LayoutInline::
// AbsoluteBoundingBoxRectHandlingEmptyInline and AnchorPhysicalLocation,
// core/layout/layout_inline.cc:544 and :521 @
// feb46ee808abee961e9321277b70b55697d3f8ad): #x in a block 250px wide at
// (1000, 2000), and where the window is once it is centered. All values are
// Chrome 159's. LOU-1352 is to find its place in a line that has other content.
func TestScrollIntoViewEmptyInline(t *testing.T) {
	var cases []scrollIntoViewCase
	for _, tc := range []struct{ name, style, html, want string }{
		{"with a border", "", `ab<span id="x" style="border: 3px solid"></span>cd`, "643,1720"},
		{"before an absolutely positioned box", "", `ab<span id="x"></span><i style="position: absolute; top: 0">x</i>cd`, "641,1711"},
		{"in a vertical block", "", `<div style="writing-mode: vertical-rl; width: 50px"><span id="x"></span></div>`, "651,1701"},
		{"at the start of what wraps", "width: 70px; overflow-wrap: normal", `ab <b><span id="x"></span>cd</b>`, "601,1751"},
		{"between blocks", "", `<div>ab</div><span id="x"></span><div>cd</div>`, "601,1741"},
		{"after a block's margin", "", `<div style="margin: 10px 0">ab</div><span id="x"></span><div>cd</div>`, "601,1761"},
		{"in a list item without a marker", "", `<ul style="margin: 0; list-style: none"><li><span id="x"></span></ul>`, "641,1701"},
	} {
		cases = append(cases, scrollIntoViewCase{tc.name, betweenFillers(`<style>body { width: 3000px }</style>
<div style="margin-left: 1000px; width: 250px; font: 20px/40px Ahem; ` + tc.style + `">` + tc.html + `</div>`), `
			id("x").scrollIntoView({block: "center", inline: "center"}); check(offsets(), "` + tc.want + `", "offsets");`})
	}
	runScrollIntoViewCases(t, cases)
}
