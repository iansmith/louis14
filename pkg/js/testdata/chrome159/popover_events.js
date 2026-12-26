// The beforetoggle and toggle events of popovers, what their listeners can
// do, and the auto and hint popovers that showing or hiding one closes.
// louis14 stops at the screenshot, which this class puts off.
document.documentElement.className = "reftest-wait";
// The log is not laid out, as it would be again for every style read.
document.getElementById("log").style.display = "none";
var host = document.createElement("div");
document.body.appendChild(host);
function add(popover, parent, tag) {
	var e = document.createElement(tag || "div");
	if (popover !== null) e.setAttribute("popover", popover);
	(parent || host).appendChild(e);
	return e;
}
function open(elements) {
	return [].concat(elements).map(function (e) { return e.matches(":popover-open") ? 1 : 0; }).join("");
}
function logOpen(elements) { log(" open=" + open(elements)); }
function prevent(event) { event.preventDefault(); log(" prevented " + event.defaultPrevented); }
function watch(e, name) {
	["beforetoggle", "toggle"].forEach(function (type) {
		e.addEventListener(type, function (event) {
			log(["", name, event.type, event.oldState + "-" + event.newState,
				event.cancelable ? "cancelable" : "", event.bubbles ? "bubbles" : "", "open=" + open(e),
				getComputedStyle(e).display, String(event.source && event.source.id)].join(" "));
		});
	});
}
function once(e, type, f) { e.addEventListener(type, f, {once: true}); }
function attempt(name, f) {
	try {
		f();
		log(" " + name + " done");
	} catch (e) {
		log(" " + name + " " + e.name + ": " + e.message);
	}
}
// Each step is a list of functions, run in tasks of their own, so that the
// toggle events of one have been fired before the next.
var steps = [];
function step(name, functions) { steps.push([name, functions]); }
function runSteps() {
	var s = steps.shift();
	if (!s) {
		document.documentElement.className = "";
		return;
	}
	host.textContent = "";
	log("# " + s[0]);
	(function next() {
		var f = s[1].shift();
		if (!f) return runSteps();
		try {
			f();
		} catch (e) {
			log(" threw " + e.name + ": " + e.message);
		}
		setTimeout(next, 20);
	})();
}
var a, b, c, d, h, m;

["auto", "hint", "manual"].forEach(function (type) {
	step("show, hide " + type, [
		function () { a = add(type); watch(a, "a"); a.showPopover(); log(" shown"); },
		function () { a.hidePopover(); log(" hidden"); },
		function () { a.togglePopover(); log(" shown"); },
		function () { a.togglePopover(); log(" hidden"); }]);
});
step("the toggle event is a task", [function () {
	a = add("auto"); watch(a, "a");
	a.showPopover();
	Promise.resolve().then(function () { log(" microtask"); });
}]);
step("event handlers", [function () {
	a = add("auto");
	a.onbeforetoggle = function (event) { log(" " + event.type + " " + event.newState); };
	a.ontoggle = function (event) { log(" " + event.type + " " + event.newState); };
	a.showPopover();
}]);
step("event handlers read back", [function () {
	a = add("auto");
	function f() {}
	["onbeforetoggle", "ontoggle", "onload", "onerror"].forEach(function (name) {
		var before = a[name];
		a[name] = f;
		var set = a[name] === f;
		a[name] = null;
		log([" " + name, before === null, set, a[name] === null].join(" "));
	});
}]);
step("nodes with event handlers", [function () {
	[document.createElementNS("http://www.w3.org/2000/svg", "g"), document.createElementNS("http://www.w3.org/1998/Math/MathML", "mi"),
		document.createElementNS("urn:x", "x"), document.createTextNode("x")].forEach(function (node) {
		["onbeforetoggle", "ontoggle", "onload", "onerror"].forEach(function (name) {
			function f() {}
			var before = [name in node, node[name]];
			node[name] = f;
			log(["", node.nodeName, name].concat(before, node[name] === f).join(" "));
		});
	});
}]);
step("composed", [function () {
	a = add("manual");
	a.onbeforetoggle = function (event) { log(" " + event.composed); };
	a.showPopover();
	a.hidePopover();
	a.showPopover({source: host});
}]);
step("event handlers of content attributes", [function () {
	host.innerHTML = '<div onload="return 1"></div><div onload="}"></div>';
	log([" " + typeof host.firstChild.onload, host.firstChild.onload === host.firstChild.onload,
		host.firstChild.onload && host.firstChild.onload(), host.lastChild.onload].join(" "));
}]);
step("event handlers of body", [function () {
	function f() {}
	var body = document.body;
	["onload", "onerror"].forEach(function (name) {
		var before = body[name];
		window[name] = f;
		log([" " + name, before, body[name] === f, host[name]].join(" "));
		window[name] = null;
		log(" " + body[name]);
	});
}]);
step("no bubbling", [function () {
	a = add(null); b = add("auto", a); watch(a, "a"); watch(b, "b");
	b.showPopover();
}]);
step("show, hide in a task", [function () { a = add("auto"); watch(a, "a"); a.showPopover(); a.hidePopover(); }]);
step("show, hide, show in a task", [function () {
	a = add("manual"); watch(a, "a"); a.showPopover(); a.hidePopover(); a.showPopover();
}]);
step("hide, show in a task", [
	function () { a = add("manual"); a.showPopover(); },
	function () { watch(a, "a"); a.hidePopover(); a.showPopover(); }]);
step("cancel showing", [function () {
	a = add("manual"); watch(a, "a");
	a.addEventListener("beforetoggle", prevent);
	a.showPopover();
	logOpen(a) + " " + a.togglePopover();
}]);
step("values event handlers return", [function () {
	[false, undefined, true, 0].forEach(function (value) {
		["set", "listener"].forEach(function (kind) {
			a = add("manual");
			function f() { return value; }
			if (kind == "set") a.onbeforetoggle = f; else a.addEventListener("beforetoggle", f);
			a.showPopover();
			log([" " + kind, value, open(a)].join(" "));
		});
	});
}]);
step("an event handler returning false as it hides", [
	function () {
		a = add("manual"); a.showPopover();
		a.onbeforetoggle = a.ontoggle = function () { return false; };
		a.addEventListener("beforetoggle", function (event) { log(" " + event.type + " " + event.defaultPrevented); });
		a.addEventListener("toggle", function (event) { log(" " + event.type + " " + event.defaultPrevented); });
		a.hidePopover();
		logOpen(a);
	}]);
step("cancel showing in a passive listener", [function () {
	a = add("manual");
	a.addEventListener("beforetoggle", prevent, {passive: true});
	a.showPopover();
	logOpen(a);
}]);
step("cancel hiding", [
	function () { a = add("manual"); a.showPopover(); },
	function () {
		watch(a, "a");
		a.addEventListener("beforetoggle", prevent);
		a.hidePopover();
		logOpen(a);
	}]);

[["auto", null], ["auto", "manual"], ["auto", "hint"], ["auto", "junk"], ["auto", "AUTO"], ["auto", ""], ["manual", "junk"],
	["hint", "auto"]].forEach(function (types) {
	step("attribute " + types[0] + " to " + JSON.stringify(types[1]), [
		function () { a = add(types[0]); a.showPopover(); },
		function () {
			watch(a, "a");
			a.popover = types[1];
			log(" open=" + open(a) + " " + a.popover + " " + getComputedStyle(a).display);
		}]);
});
step("attribute removed after showing", [function () {
	a = add("auto"); watch(a, "a"); a.showPopover(); a.removeAttribute("popover"); log(" removed");
}]);
step("attribute changed while it changes", [
	function () { a = add("auto"); a.showPopover(); },
	function () {
		watch(a, "a");
		once(a, "beforetoggle", function () { a.popover = "hint"; });
		a.popover = "manual";
		log(" open=" + open(a) + " " + a.popover);
	}]);
step("attribute removed by beforetoggle, showing", [function () {
	a = add("auto"); watch(a, "a");
	once(a, "beforetoggle", function () { a.removeAttribute("popover"); });
	attempt("show", function () { a.showPopover(); });
}]);
step("attribute removed by beforetoggle, hiding", [
	function () { a = add("auto"); a.showPopover(); },
	function () {
		watch(a, "a");
		once(a, "beforetoggle", function () { a.removeAttribute("popover"); });
		attempt("hide", function () { a.hidePopover(); });
		logOpen(a);
	}]);
step("type changed by beforetoggle, showing", [function () {
	a = add("auto"); watch(a, "a");
	once(a, "beforetoggle", function () { a.popover = "manual"; });
	attempt("show", function () { a.showPopover(); });
	logOpen(a);
}]);
step("disconnected by beforetoggle, showing", [function () {
	a = add("auto"); watch(a, "a");
	once(a, "beforetoggle", function () { a.remove(); });
	attempt("show", function () { a.showPopover(); });
	attempt("toggle", function () { a.togglePopover(); });
}]);
step("disconnected by beforetoggle, hiding", [
	function () { a = add("auto"); a.showPopover(); },
	function () {
		watch(a, "a");
		once(a, "beforetoggle", function () { a.remove(); });
		attempt("hide", function () { a.hidePopover(); });
		logOpen(a);
	}]);
["auto", "manual"].forEach(function (type) {
	step("show " + type + " in a beforetoggle of showing", [function () {
		a = add("auto"); b = add(type);
		once(a, "beforetoggle", function () { attempt("inner show", function () { b.showPopover(); }); });
		attempt("show", function () { a.showPopover(); });
		logOpen([a, b]);
		attempt("show after it", function () { b.showPopover(); });
	}]);
	step("show " + type + " in a beforetoggle of hiding", [function () {
		a = add("auto"); b = add(type);
		a.showPopover();
		once(a, "beforetoggle", function () { attempt("inner show", function () { b.showPopover(); }); });
		attempt("hide", function () { a.hidePopover(); });
		logOpen([a, b]);
		attempt("show after it", function () { b.showPopover(); });
	}]);
});
step("show in a beforetoggle of an attribute change", [function () {
	a = add("auto"); b = add("manual");
	a.showPopover();
	once(a, "beforetoggle", function () { attempt("inner show", function () { b.showPopover(); }); });
	a.popover = null;
	logOpen([a, b]);
}]);
step("hide in its own beforetoggle of hiding", [
	function () { a = add("auto"); a.showPopover(); },
	function () {
		watch(a, "a");
		once(a, "beforetoggle", function () { a.hidePopover(); log(" inner open=" + open(a)); });
		a.hidePopover();
		logOpen(a);
	}]);
[["auto", "type", function () { b.popover = "manual"; }], ["hint", "type", function () { b.popover = "manual"; }],
	["auto", "tree", function () { b.remove(); }], ["hint", "tree", function () { b.remove(); }],
	["auto", "attribute", function () { b.popover = null; }]].forEach(function (change) {
	step(change[1] + " changed while it closes another " + change[0], [function () {
		a = add(change[0]); b = add("auto");
		a.showPopover();
		once(a, "beforetoggle", change[2]);
		attempt("show", function () { b.showPopover(); });
		logOpen([a, b]);
	}]);
});

step("removed", [function () { a = add("auto"); watch(a, "a"); a.showPopover(); a.remove(); logOpen(a); }]);
step("removed later", [
	function () { a = add("auto"); watch(a, "a"); a.showPopover(); },
	function () { a.remove(); host.appendChild(a); logOpen(a); a.showPopover(); }]);
step("two auto popovers", [
	function () { a = add("auto"); b = add("auto"); watch(a, "a"); watch(b, "b"); a.showPopover(); },
	function () { b.showPopover(); logOpen([a, b]); },
	function () { b.hidePopover(); logOpen([a, b]); }]);
step("auto, hint and manual", [function () {
	m = add("manual"); a = add("auto"); h = add("hint"); c = add("hint"); b = add("auto");
	[m, a, h, c, b, h, a].forEach(function (e) { e.showPopover(); logOpen([a, m, h, c, b]); });
}]);
step("nested auto popovers", [
	function () {
		a = add("auto"); b = add("auto", a); c = add("auto", b); d = add("auto", a);
		watch(a, "a"); watch(b, "b"); watch(c, "c"); watch(d, "d");
		a.showPopover(); b.showPopover(); c.showPopover();
		logOpen([a, b, c, d]);
	},
	function () { d.showPopover(); logOpen([a, b, c, d]); },
	function () { a.hidePopover(); logOpen([a, b, c, d]); }]);
step("nested by source", [function () {
	a = add("auto"); b = add("auto"); c = add(null, a, "button"); c.id = "button"; watch(b, "b");
	a.showPopover(); b.showPopover({source: c});
	logOpen([a, b]);
	a.hidePopover();
	logOpen([a, b]);
	a.showPopover(); b.togglePopover({source: c});
	logOpen([a, b]);
}]);
step("auto in hint", [function () {
	h = add("hint"); a = add("auto", h); b = add("auto"); c = add("auto");
	var all = [h, a, b, c];
	b.showPopover(); h.showPopover(); logOpen(all);
	a.showPopover(); logOpen(all);
	h.hidePopover(); logOpen(all);
	c.showPopover(); logOpen(all);
}]);
step("hints in auto", [
	function () {
		a = add("auto"); h = add("hint", a); c = add("hint", h); b = add("hint"); watch(a, "a"); watch(h, "h"); watch(c, "c");
		a.showPopover(); h.showPopover(); c.showPopover();
	},
	function () { a.hidePopover(); logOpen([a, h, c]); },
	function () { a.showPopover(); h.showPopover(); b.showPopover(); logOpen([a, h, b]); }]);
step("a hint nested in an auto, then another auto in it", [function () {
	a = add("auto"); b = add("auto", a); h = add("hint", a); c = add("hint", b);
	var all = [a, b, h, c];
	a.showPopover(); b.showPopover(); h.showPopover(); logOpen(all);
	c.showPopover(); logOpen(all);
	b.hidePopover(); logOpen(all);
	h.showPopover(); b.showPopover(); logOpen(all);
}]);
step("in a shadow tree", [function () {
	a = add("auto");
	var shadow = add(null, a).attachShadow({mode: "open"});
	shadow.innerHTML = "<div popover></div>";
	b = shadow.firstChild;
	a.showPopover(); b.showPopover(); logOpen([a, b]);
	a.remove(); logOpen([a, b]);
}]);
step("sources in shadow trees", [function () {
	function shadow(parent, id) {
		var e = add(null, parent);
		e.id = id;
		var root = e.attachShadow({mode: "open"});
		root.innerHTML = "<button id=button></button>";
		return root;
	}
	a = add("manual"); a.id = "popover"; watch(a, "a");
	var outer = shadow(null, "outer"), inner = shadow(outer, "inner"), other = shadow(null, "other");
	a.showPopover({source: inner.firstChild}); a.hidePopover();
	a.showPopover({source: outer.firstChild}); a.hidePopover();
	[[outer, inner.firstChild], [inner, outer.firstChild], [inner, other.firstChild], [inner, inner.firstChild],
		[outer, a]].forEach(function (p, i) {
		c = add("manual", p[0]); watch(c, i);
		c.showPopover({source: p[1]}); c.hidePopover();
	});
}]);
step("assigning to the attributes", [function () {
	a = add("manual");
	a.onbeforetoggle = function (event) {
		["oldState", "newState", "source"].forEach(function (name) { event[name] = "z"; });
		log([event.oldState, event.newState, event.source === document.body].join(" "));
	};
	a.showPopover({source: document.body});
}]);
runSteps();
