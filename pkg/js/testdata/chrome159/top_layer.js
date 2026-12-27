// The document's top layer, as popovers use it: the `overlay` property, the
// styles the top layer adjusts and the boxes of the elements.
document.getElementById("log").style.display = "none";
var host = document.createElement("div");
document.body.appendChild(host);
document.body.style.margin = "0";
var sheet = document.createElement("style");
sheet.textContent = "[popover] { border: 0; padding: 0; margin: 0; width: 50px; height: 50px }";
document.head.appendChild(sheet);
function add(style) {
	var e = document.createElement("div");
	e.setAttribute("popover", "manual");
	if (style) e.setAttribute("style", style);
	host.appendChild(e);
	return e;
}
function state(e) {
	var s = getComputedStyle(e);
	return ["overlay", s.overlay, "position", s.position, "display", s.display].join(" ");
}
function rect(e) {
	return [e.offsetLeft, e.offsetTop, e.offsetWidth, e.offsetHeight].join(",");
}
function test(name, f) {
	host.textContent = "";
	log(name + ": " + f());
}

test("closed", function () { return state(add()); });
test("shown", function () { var e = add(); e.showPopover(); return state(e); });
test("hidden", function () { var e = add(); e.showPopover(); e.hidePopover(); return state(e); });
test("removed and inserted again", function () {
	var e = add();
	e.showPopover(); e.remove(); host.appendChild(e);
	var inserted = state(e);
	e.showPopover();
	return inserted + " / " + state(e);
});
test("without its popover attribute", function () {
	var e = add();
	e.showPopover(); e.removeAttribute("popover");
	return state(e);
});
test("overlay is not the author's", function () {
	var e = add("overlay: none !important"), f = add("overlay: auto"), g = document.createElement("div");
	g.style.overlay = "auto";
	host.appendChild(g);
	e.showPopover();
	return [getComputedStyle(e).overlay, getComputedStyle(f).overlay, g.style.overlay, getComputedStyle(g).overlay].join(" ");
});
test("overlay is not inherited", function () {
	var e = add(), child = document.createElement("div");
	child.style.overlay = "inherit";
	e.appendChild(child);
	e.showPopover();
	return getComputedStyle(child).overlay;
});
["static", "relative", "sticky", "absolute", "fixed"].forEach(function (position) {
	test("position: " + position, function () {
		var e = add("position: " + position);
		e.showPopover();
		return getComputedStyle(e).position;
	});
});
["contents", "inline", "inline-block", "flex", "inline-flex"].forEach(function (display) {
	test("display: " + display, function () {
		var e = add("display: " + display);
		e.showPopover();
		return getComputedStyle(e).display;
	});
});
["relative", "fixed"].forEach(function (position) {
	test("position: " + position + " on the document element", function () {
		var root = document.documentElement;
		root.setAttribute("popover", "manual");
		root.setAttribute("style", "display: flex; position: " + position);
		root.showPopover();
		var shown = state(root);
		root.hidePopover();
		var result = shown + " / " + getComputedStyle(root).overlay;
		root.removeAttribute("popover");
		root.removeAttribute("style");
		return result;
	});
});
test("in a display: none parent", function () {
	host.style.display = "none";
	var e = add();
	e.showPopover();
	var result = getComputedStyle(e).overlay + " " + rect(e);
	host.style.display = "";
	return result + " / " + getComputedStyle(e).overlay + " " + rect(e);
});
test("containing block", function () {
	host.setAttribute("style", "position: relative; top: 40px; left: 70px; width: 200px; height: 200px; transform: translate(10px, 10px); overflow: hidden");
	var a = add("position: absolute; width: 50%; inset: 0 auto auto 0"),
		b = add("position: absolute; width: 50%; inset: auto"),
		c = add("width: 50%; height: 25%; inset: 10% auto auto 10%");
	a.showPopover(); b.showPopover(); c.showPopover();
	var result = [rect(a), rect(b), rect(c), a.offsetParent].join(" ");
	host.removeAttribute("style");
	return result;
});
// The scroll size of the page before a popover is shown, with it fixed and
// with it absolute; then with an ordinary absolute box in its place. The page
// has no scrollbars, as Chrome ran.
[
	["no style", "overflow: hidden"],
	["transform", "overflow: hidden; transform: translate(20px, 20px)"],
	["margin, border and padding", "overflow: hidden; margin: 30px 0 0 40px; border: 5px solid; padding: 7px"],
	["position: relative", "overflow: hidden; position: relative; top: 30px; left: 30px"],
	["contain: paint", "overflow: hidden; contain: paint"],
	["overflow: clip", "overflow: clip"],
	["all of them", "overflow: clip; contain: paint; margin: 30px 0 0 40px; border: 5px solid; padding: 7px; position: relative; top: 30px; left: 30px; transform: translate(20px, 20px)"]
].forEach(function (html) {
	test("scrollable overflow, " + html[0] + " on <html>", function () {
		var root = document.documentElement, child = document.createElement("div");
		var e = add("width: 100px; height: 100px; inset: 900px auto auto 900px");
		function size() { return root.scrollWidth + "x" + root.scrollHeight; }
		child.setAttribute("style", "position: fixed; top: 700px; left: 1200px; width: 100px; height: 100px");
		e.appendChild(child);
		root.setAttribute("style", html[1] + "; height: 100px");
		var sizes = [size()];
		e.showPopover();
		sizes.push(size());
		e.style.position = "absolute";
		sizes.push(size());
		child.remove();
		e.removeAttribute("popover");
		sizes.push(size());
		root.removeAttribute("style");
		return sizes.join(" ");
	});
});
