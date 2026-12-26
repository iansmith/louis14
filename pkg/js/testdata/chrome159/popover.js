// The popover attribute, its IDL attribute, showPopover(), hidePopover() and
// togglePopover(), and the style of a popover.
// The log is not laid out, as it would be again for every style read.
document.getElementById("log").style.display = "none";
var host = document.createElement("div");
document.body.appendChild(host);
var svgNS = "http://www.w3.org/2000/svg";
function add(popover, parent, tag) {
	var e = document.createElement(tag || "div");
	if (popover !== null) e.setAttribute("popover", popover);
	(parent || host).appendChild(e);
	return e;
}
function detached() {
	var e = document.createElement("div");
	e.setAttribute("popover", "auto");
	return e;
}
function isOpen(e) { return e.matches(":popover-open"); }
function styles(e, properties) {
	var s = getComputedStyle(e);
	return properties.map(function (p) { return s[p]; }).join(" ");
}
function display(e) { return styles(e, ["display"]); }
function addStyle(text) {
	var s = document.createElement("style");
	s.textContent = text;
	document.head.appendChild(s);
}
function test(name, f) {
	var result;
	host.textContent = "";
	try {
		result = String(f());
	} catch (e) {
		result = e.name + " " + e.code + ": " + e.message;
	}
	log(name + ": " + result);
}

[null, "", "auto", "AUTO", "hint", "Hint", "manual", "MANUAL", "junk", " auto", "none"].forEach(function (v) {
	test("get " + JSON.stringify(v), function () { return JSON.stringify(add(v).popover); });
});
["auto", "hint", "manual", "junk", "", "HINT", 5, null, undefined].forEach(function (v) {
	test("set " + JSON.stringify(v), function () {
		var e = add("manual");
		e.popover = v;
		return JSON.stringify(e.getAttribute("popover")) + " " + JSON.stringify(e.popover);
	});
});
test("members", function () {
	return ["popover", "showPopover", "hidePopover", "togglePopover"].map(function (k) {
		return (k in host) + " " + (k in document.createElementNS(svgNS, "svg"));
	}).join();
});
test("methods", function () {
	return [host.showPopover, host.hidePopover, host.togglePopover].map(function (f) {
		return f.name + " " + f.length;
	}).join();
});

["showPopover", "hidePopover", "togglePopover"].forEach(function (method) {
	test(method + " without the attribute", function () { return add(null)[method](); });
	test(method + " disconnected without the attribute", function () { return document.createElement("div")[method](); });
	test(method + " disconnected", function () { return detached()[method](); });
	test(method + " in a template", function () {
		var t = document.createElement("template");
		t.innerHTML = "<div popover></div>";
		return t.content.firstChild[method]();
	});
	["auto", "hint", "manual"].forEach(function (type) {
		test(method + " twice, " + type, function () {
			var e = add(type);
			return [isOpen(e), e[method](), isOpen(e), e[method](), isOpen(e)].join();
		});
		test(method + " once open, " + type, function () {
			var e = add(type);
			e.showPopover();
			return [isOpen(e), e[method](), isOpen(e)].join();
		});
	});
});
test("togglePopover(true) disconnected", function () { return detached().togglePopover(true); });
test("togglePopover(false) disconnected", function () { return detached().togglePopover(false); });
test("togglePopover's argument", function () {
	var e = add("manual");
	return [true, true, false, false, {force: true}, {force: false}, {}, null, undefined, 0, "", "x",
		{force: undefined}, {force: 0}].map(function (arg) { return e.togglePopover(arg); }).join();
});
[5, null, {source: 5}, {source: null}, {source: document.createElementNS(svgNS, "svg")}, {source: host}].forEach(function (arg, i) {
	test("showPopover argument " + i, function () { return add("manual").showPopover(arg); });
});
test("togglePopover source", function () { return add("manual").togglePopover({source: 5}); });
test("showPopover on an object", function () { return host.showPopover.call({}); });
test("showPopover on an svg", function () { return host.showPopover.call(document.createElementNS(svgNS, "svg")); });

test("style", function () {
	var e = add("manual");
	var box = ["position", "top", "left", "right", "bottom", "width", "height", "marginTop", "marginLeft"];
	var closed = styles(e, box);
	e.showPopover();
	return closed + " / " + styles(e, box);
});
// Each of these elements has a margin, a padding, a border or a size of its
// own in the user-agent sheet.
["div", "p", "ul", "blockquote", "fieldset", "legend", "hr", "button", "input", "textarea"].forEach(function (tag) {
	test("style of a " + tag, function () {
		return styles(add("manual", host, tag), ["display", "position", "width", "marginTop", "marginRight",
			"marginBottom", "marginLeft", "paddingTop", "paddingRight", "paddingBottom", "paddingLeft",
			"borderTopWidth", "borderTopStyle", "borderTopColor", "overflowX", "overflowY", "color", "backgroundColor"]);
	});
});
// The user-agent rules of these elements that are more specific than those of
// a popover keep the properties they set: a popover has the values the element
// has without the attribute.
function kept(name, tag, attributes, properties) {
	test("kept by " + name, function () {
		var elements = [add(null, host, tag), add("manual", host, tag)];
		elements.forEach(function (e) {
			for (var a in attributes) e.setAttribute(a, attributes[a]);
		});
		elements[1].showPopover();
		return properties.filter(function (p) {
			return styles(elements[0], [p]) === styles(elements[1], [p]);
		}).join(" ");
	});
}
var boxProperties = ["marginTop", "paddingTop", "paddingLeft", "borderTopWidth", "overflowX"];
["", "junk", "text", "TEXT", "email", "number", "password", "search", "tel", "url", "date", "datetime-local", "month",
	"week", "time", "checkbox", "radio", "range", "color", "file", "image", "hidden", "button", "submit",
	"reset"].forEach(function (type) {
	kept("input " + type, "input", type ? {type: type} : {}, boxProperties);
});
kept("a select", "select", {}, boxProperties);
kept("select multiple", "select", {multiple: ""}, ["paddingTop", "borderTopWidth", "overflowX"]);
kept("select size", "select", {size: 4}, ["paddingTop", "borderTopWidth", "overflowX"]);
kept("a button", "button", {}, ["backgroundColor"].concat(boxProperties));
kept("a color input", "input", {type: "color"}, ["width", "height"]);
kept("a link", "a", {href: "x"}, ["color"]);
test("color of a file input and an a without href", function () {
	var input = add("manual", host, "input"), a = add("manual", host, "a");
	input.setAttribute("type", "file");
	host.style.color = "rgb(1, 2, 3)";
	var colors = [input, a].map(function (e) { return styles(e, ["color"]); });
	host.style.color = "";
	return colors.join();
});
addStyle(".flex { display: flex } .revert { display: revert } .sides { margin: 1px; padding: 2px } .absolute { position: absolute }");
["div", "span"].forEach(function (tag) {
	["", "flex", "revert"].forEach(function (name) {
		test("display of a " + tag + " " + name, function () {
			var e = add("manual", host, tag);
			e.className = name;
			var closed = display(e);
			e.showPopover();
			return closed + " " + display(e);
		});
	});
});
test("author margin and padding", function () {
	var e = add("manual", host, "p");
	e.className = "sides";
	return styles(e, ["marginTop", "marginLeft", "paddingTop", "paddingLeft"]);
});
test("author position", function () {
	var e = add("manual");
	e.className = "absolute";
	return styles(e, ["position"]);
});
test("box", function () {
	var e = add("manual"), boxes = [];
	e.textContent = "x";
	["showPopover", "hidePopover"].forEach(function (method) {
		boxes.push(e.offsetHeight > 0);
		e[method]();
	});
	return boxes.concat(e.offsetHeight > 0).join();
});
test("hidden input", function () {
	var e = add("manual", host, "input");
	e.type = "hidden";
	e.showPopover();
	return isOpen(e) + " " + display(e);
});
test("dialog", function () {
	var d = add("auto", host, "dialog"), states = [display(d)];
	d.showPopover();
	states.push(display(d));
	d.hidePopover();
	states.push(display(d));
	d.setAttribute("open", "");
	states.push(display(d));
	d.showPopover();
	states.push(display(d));
	return states.join();
});
test("summary", function () {
	host.innerHTML = "<details><summary popover></summary><summary popover></summary></details>" +
		"<details open><p></p><summary popover></summary></details><div><summary popover></summary></div>";
	return [].map.call(host.querySelectorAll("summary"), function (s) {
		var states = [styles(s, ["display", "position"])], main = display(s) == "list-item";
		function logMarker() {
			if (main) states.push(styles(s, ["listStyleType", "listStylePosition", "counterIncrement"]));
		}
		logMarker();
		s.showPopover();
		states.push(display(s));
		logMarker();
		s.hidePopover();
		states.push(display(s));
		return states.join();
	}).join(" / ");
});
test("svg", function () {
	var s = document.createElementNS(svgNS, "svg");
	s.setAttribute("popover", "");
	host.appendChild(s);
	return display(s) + " " + getComputedStyle(s).position + " " + isOpen(s);
});
test("siblings", function () {
	var s = add(null), p = add("manual");
	s.id = "sibling";
	addStyle("#sibling { color: rgb(1, 1, 1) } #sibling:has(+ :popover-open) { color: rgb(2, 2, 2) }" +
		"#sibling:not(:has(+ :popover-open)) { background: rgb(3, 3, 3) }");
	function style() { return getComputedStyle(s).color + " " + getComputedStyle(s).backgroundColor; }
	var states = [style()];
	p.showPopover();
	states.push(style());
	p.hidePopover();
	states.push(style());
	return states.join(" / ");
});

test("cloneNode", function () {
	var e = add("manual");
	e.showPopover();
	var c = e.cloneNode(true);
	host.appendChild(c);
	var states = [isOpen(e), isOpen(c)];
	c.showPopover();
	return states.concat(isOpen(e), isOpen(c)).join();
});
test("remove an ancestor", function () {
	var parent = add(null), e = add("manual", parent);
	e.showPopover();
	parent.remove();
	var states = [isOpen(e)];
	host.appendChild(parent);
	states.push(isOpen(e));
	e.showPopover();
	return states.concat(isOpen(e)).join();
});
test("move", function () {
	var e = add("auto");
	e.showPopover();
	host.appendChild(e);
	return isOpen(e);
});
["innerHTML", "textContent"].forEach(function (property) {
	test(property, function () {
		var parent = add(null), e = add("auto", parent);
		e.showPopover();
		parent[property] = "";
		return isOpen(e);
	});
});
test("the parser", function () {
	host.innerHTML = "<div popover></div><div popover=manual></div>";
	var e = host.firstChild, m = host.lastChild;
	m.showPopover();
	e.showPopover();
	return [e.popover, m.popover, isOpen(e), isOpen(m)].join();
});
