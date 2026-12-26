// What cancels an event: preventDefault(), but not in a passive listener, and
// the value an event handler returns, but not one of addEventListener().
// louis14 has no dispatchEvent(): its test defines fire(), which returns
// whether the event was canceled.
window.fire = window.fire || function (target, type, cancelable) {
	return !target.dispatchEvent(new Event(type, {bubbles: true, cancelable: cancelable}));
};
var host = document.createElement("div"), outer, inner;
document.body.appendChild(host);
function prevent(event) { event.preventDefault(); }
// test logs whether an event at inner that can be canceled, and one that
// cannot, are canceled, and what a listener of host sees, after prepare(type)
// has added listeners.
function test(name, prepare, type) {
	type = type || "load";
	log("# " + name);
	[true, false].forEach(function (cancelable) {
		var seen;
		host.innerHTML = "<div><div></div></div>";
		outer = host.firstChild;
		inner = outer.firstChild;
		prepare(type);
		host.addEventListener(type, function (event) { seen = event.defaultPrevented; }, {once: true});
		log([" " + type, cancelable, fire(inner, type, cancelable), seen].join(" "));
	});
}
[["false", false], ["undefined", undefined], ["true", true], ["null", null], ["0", 0], ["an empty string", ""], ["'false'", "false"],
	["a Boolean object", new Boolean(false)]].forEach(function (value) {
	function f() { return value[1]; }
	test("an event handler returns " + value[0], function (type) { inner["on" + type] = f; });
	test("a listener returns " + value[0], function (type) { inner.addEventListener(type, f); });
});
[false, true].forEach(function (value) {
	// Only of an ErrorEvent at the window does true cancel, and false not.
	test("an error event's handler returns " + value, function (type) { inner["on" + type] = function () { return value; }; }, "error");
});
test("an event handler of an ancestor returns false", function (type) { outer["on" + type] = function () { return false; }; });
test("an event handler throws", function (type) { inner["on" + type] = function () { null.x; return false; }; });
["return false", "return true", "false", "event.preventDefault()"].forEach(function (body) {
	test("the content attribute " + body, function (type) { inner.setAttribute("on" + type, body); });
	test("the content attribute " + body + " of an ancestor", function (type) { outer.setAttribute("on" + type, body); });
});
test("preventDefault() in an event handler returning true", function (type) {
	inner["on" + type] = function (event) { event.preventDefault(); return true; };
});
test("the events after a handler returns false", function (type) {
	inner["on" + type] = function () { return false; };
	inner.addEventListener(type, function (event) { log(" " + event.type + " " + event.cancelable + " " + event.defaultPrevented); });
});

[undefined, false, true, {}, {passive: false}, {passive: true}, {passive: 1}, {passive: null}, {passive: true, capture: true},
	{passive: true, once: true}].forEach(function (options) {
	test("preventDefault() with the options " + JSON.stringify(options), function (type) {
		inner.addEventListener(type, prevent, options);
	});
});
test("defaultPrevented in a passive listener", function (type) {
	inner.addEventListener(type, function (event) { event.preventDefault(); log(" " + event.defaultPrevented); }, {passive: true});
});
test("a passive listener, then one that is not", function (type) {
	inner.addEventListener(type, prevent, {passive: true});
	outer.addEventListener(type, prevent);
});
test("a listener, then a passive one", function (type) {
	inner.addEventListener(type, prevent);
	outer.addEventListener(type, function (event) { event.preventDefault(); log(" " + event.defaultPrevented); }, {passive: true});
});
test("a passive listener, then an event handler returning false", function (type) {
	inner.addEventListener(type, prevent, {passive: true});
	inner["on" + type] = function () { return false; };
});
test("a passive listener that throws, then one that is not passive", function (type) {
	inner.addEventListener(type, function () { null.x; }, {passive: true});
	inner.addEventListener(type, prevent);
});
test("an event in a passive listener of another", function (type) {
	inner.addEventListener(type, function () {
		outer.addEventListener("nested", prevent);
		log(" nested " + fire(outer, "nested", true));
	}, {passive: true});
});
test("preventDefault() of the outer event in a listener of a nested one", function (type) {
	inner.addEventListener(type, function (event) {
		outer.addEventListener("nested", function () { event.preventDefault(); });
		fire(outer, "nested", true);
	}, {passive: true});
});
test("preventDefault() after the event", function (type) {
	var kept;
	inner.addEventListener(type, function (event) { kept = event; }, {passive: true});
	fire(inner, type, true);
	kept.preventDefault();
	log(" " + kept.defaultPrevented);
});
test("added again as passive", function (type) {
	inner.addEventListener(type, prevent);
	inner.addEventListener(type, prevent, {passive: true});
});
test("added again as not passive", function (type) {
	inner.addEventListener(type, prevent, {passive: true});
	inner.addEventListener(type, prevent, {passive: false});
});
test("a passive listener removed", function (type) {
	var calls = 0;
	function f() { calls++; }
	inner.addEventListener(type, f, {passive: true});
	inner.removeEventListener(type, f);
	fire(inner, type, true);
	log(" " + calls);
});
["addEventListener", "removeEventListener"].forEach(function (name) {
	var read = [], options = {};
	["passive", "once", "capture"].forEach(function (option) {
		Object.defineProperty(options, option, {get: function () { read.push(option); }});
	});
	host[name]("load", prevent, options);
	log(name + " reads " + read);
});
[["Reflect.get", Reflect.get], ["Reflect.get bound", Reflect.get.bind(null, {}, "x")], ["Math.max", Math.max]].forEach(function (f) {
	test("the event handler " + f[0], function (type) { inner["on" + type] = f[1]; });
});
["preventDefault", "stopPropagation", "stopImmediatePropagation"].forEach(function (name) {
	test(name + "() of another this", function (type) {
		inner.addEventListener(type, function (event) {
			[["undefined", undefined], ["{}", {}], ["an object that inherits from the event", Object.create(event)]].forEach(function (value) {
				try {
					event[name].call(value[1]);
					log(" " + value[0] + " ok");
				} catch (e) {
					log(" " + value[0] + " " + e.name + ": " + e.message);
				}
			});
		});
		inner.addEventListener(type, function () { log(" the next listener"); });
	});
});
test("preventDefault() of another event", function (type) {
	inner.addEventListener(type, function (event) {
		outer.addEventListener("nested", function (nested) {
			nested.preventDefault.call(event);
			log(" nested " + nested.defaultPrevented);
		});
		fire(outer, "nested", true);
	});
});
test("assigning to the attributes", function (type) {
	var names = ["type", "bubbles", "cancelable", "composed", "defaultPrevented", "eventPhase", "target", "currentTarget"], kept;
	function values(event) {
		return " " + names.map(function (name) {
			return event[name] === inner ? "inner" : event[name] === outer ? "outer" : event[name];
		}).join(" ");
	}
	inner.addEventListener(type, function (event) {
		kept = event;
		names.forEach(function (name) { event[name] = 7; });
		log(values(event));
		names.forEach(function (name) {
			try {
				(function () { "use strict"; event[name] = 7; })();
				log(" " + name + " assigned");
			} catch (e) {
				log(" " + name + " " + e.name);
			}
		});
	});
	outer.addEventListener(type, function (event) { log(values(event)); });
	fire(inner, type, true);
	log(values(kept));
});
