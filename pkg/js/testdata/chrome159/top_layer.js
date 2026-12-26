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
test("transition of overlay", function () {
	var e = add("transition: overlay 10s allow-discrete, display 10s allow-discrete");
	e.showPopover();
	var shown = state(e);
	e.hidePopover();
	var hiding = state(e) + " " + e.matches(":popover-open");
	e.showPopover();
	return shown + " / " + hiding + " / " + state(e);
});
