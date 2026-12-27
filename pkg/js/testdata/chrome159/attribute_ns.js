// getAttributeNS, setAttributeNS, hasAttributeNS and removeAttributeNS.
var XML = "http://www.w3.org/XML/1998/namespace";
var XMLNS = "http://www.w3.org/2000/xmlns/";
var XL = "http://www.w3.org/1999/xlink";
var U = "urn:x";
function div() { return document.createElement("div"); }
function svgA() { return document.createElementNS("http://www.w3.org/2000/svg", "a"); }
function show(values) {
	return values.map(function (v) {
		return String(JSON.stringify(v));
	}).join(" ");
}
function attempt(f) {
	try {
		return "ok " + show([f()]);
	} catch (e) {
		return e.name + " " + e.code + ": " + e.message;
	}
}
// Names are logged with their control characters escaped.
function printable(s) {
	return s.replace(/[\u0000-\u001f]/g, function (c) { return "\\" + c.charCodeAt(0); });
}

["", ":a", ":", "p:", "xmlns:", "a b", "a\tb", "a\nb", "a\fb", "a\rb", "a\u0000b", "a/b", "a=b", "a>b",
	"p q:c", "p/:c", "p>:c", "p=q:c", "1:c", "a\u000bb", "a\u00a0b", "a<b", "1a", "-a", "a'\"b", "\u00e9", "p:a:b", "p::"
].forEach(function (name) {
	var e = div();
	var colon = name.indexOf(":");
	var ns = colon < 0 ? null : U;
	log("name " + printable(name) + ": " + printable(attempt(function () {
		e.setAttributeNS(ns, name, "v");
		return [e.getAttributeNS(ns, name.slice(colon + 1)), e.getAttribute(name)];
	})));
});

[[null, "p:a"], ["", "p:a"], [U, "xml:a"], [null, "xml:a"], [U, "xmlns"], [null, "xmlns"], [U, "xmlns:a"],
	[XMLNS, "p:xmlns"], [XMLNS, "a"], [XMLNS, "p:a"], [XML, "xml:a"], [XML, "p:a"], [XML, "a"], [U, "p:xmlns"],
	[XMLNS, "xmlns"], [XMLNS, "xmlns:a"], [null, "a"], ["", "a"], [undefined, "a"]
].forEach(function (c) {
	var e = div();
	var local = c[1].slice(c[1].indexOf(":") + 1);
	log("namespace " + show([c[0], c[1]]) + ": " + attempt(function () {
		e.setAttributeNS(c[0], c[1], "v");
		return [e.getAttributeNS(c[0], local), e.hasAttributeNS(c[0], local), e.getAttributeNS("urn:other", local)];
	}));
});

var e = div();
e.setAttributeNS(U, undefined, "1");
e.setAttributeNS(null, null, "2");
log("undefined and null names: " + show([e.getAttributeNS(U, "undefined"), e.getAttributeNS(null, null)]));
e.setAttributeNS(null, "v", null);
e.setAttributeNS(null, "w", undefined);
log("null and undefined values: " + show([e.getAttribute("v"), e.getAttribute("w")]));
var converted = [];
function converting(label, value) {
	return { toString: function () { converted.push(label); return value; } };
}
log("conversions: " + attempt(function () {
	e.setAttributeNS(converting("namespace", null), converting("name", "a b"), converting("value", "v"));
}) + " after " + converted.join(" "));

[["setAttributeNS", [null, "a"]], ["setAttributeNS", []], ["getAttributeNS", [null]],
	["hasAttributeNS", [null]], ["removeAttributeNS", []]
].forEach(function (c) {
	var e = div();
	log("too few arguments: " + attempt(function () { return e[c[0]].apply(e, c[1]); }));
});

e = div();
e.setAttributeNS(null, "FooBar", "1");
log("case: " + show([e.getAttributeNS(null, "FooBar"), e.getAttributeNS(null, "foobar"), e.outerHTML]));
log("absent: " + show([e.getAttributeNS(U, "a"), e.hasAttributeNS(U, "a"), e.removeAttributeNS(U, "a")]));

e = svgA();
e.setAttributeNS(XL, "xlink:href", "#a");
log("xlink: " + show([e.getAttribute("xlink:href"), e.getAttribute("href"), e.getAttributeNS(XL, "href"),
	e.getAttributeNS(null, "href"), e.getAttributeNS(null, "xlink:href"), e.getAttributeNS(XL, "xlink:href"),
	e.hasAttributeNS(XL, "href"), e.hasAttributeNS("", "href"), e.hasAttribute("xlink:href")]));

[div(), svgA()].forEach(function (e) {
	e.setAttribute("xlink:href", "#b");
	log("plain xlink:href: " + show([e.getAttributeNS(XL, "href"), e.getAttributeNS(null, "xlink:href"),
		e.getAttributeNS("", "xlink:href"), e.getAttributeNS(undefined, "xlink:href")]));
});

function read(e) {
	return show([e.getAttribute("p:a"), e.getAttributeNS(U, "a"), e.getAttributeNS(null, "p:a")]);
}
e = div();
e.setAttributeNS(U, "p:a", "1");
e.setAttribute("p:a", "2");
log("set again plainly: " + read(e));
e.setAttributeNS(U, "q:a", "3");
log("set again with another prefix: " + read(e) + " " + show([e.getAttribute("q:a")]));
e.setAttributeNS(U, "a", "4");
log("set again without a prefix: " + read(e) + " " + show([e.getAttribute("a")]));
log("removeAttributeNS misses: " + show([e.removeAttributeNS(null, "a"), e.removeAttributeNS(U, "p:a")]) + " " + read(e));
log("removeAttributeNS: " + show([e.removeAttributeNS(U, "a")]) + " " + read(e));
e.setAttribute("p:a", "5");
log("removed by namespace, then set plainly: " + read(e));
e.removeAttribute("p:a");
e.setAttributeNS(U, "p:a", "6");
e.removeAttribute("p:a");
e.setAttribute("p:a", "7");
log("removed by name, then set plainly: " + read(e));
e = svgA();
e.setAttributeNS(XL, "xlink:href", "#c");
e.removeAttribute("xlink:href");
e.setAttribute("xlink:href", "#d");
log("xlink removed, then set plainly: " + show([e.getAttributeNS(XL, "href"), e.getAttributeNS(null, "xlink:href")]));

var holder = div();
document.body.appendChild(holder);
e = div();
e.setAttributeNS(U, "p:a", "1");
var child = div();
child.setAttributeNS(XMLNS, "xmlns:p", U);
e.appendChild(child);
holder.appendChild(e);
var copy = e.cloneNode(true);
log("cloned: " + read(copy) + " " + show([copy.firstChild.getAttributeNS(XMLNS, "p")]));
log("imported: " + read(document.importNode(e, false)));
copy.setAttributeNS(U, "a", "2");
log("the clone set apart: " + read(e) + " " + read(copy));
var template = document.createElement("template");
document.body.appendChild(template);
template.content.appendChild(e);
log("imported from a template: " + read(document.importNode(template.content, true).firstChild));
log("adopted from a template: " + read(document.adoptNode(template.content.firstChild)));

holder.innerHTML = '<div id="d" xml:lang="en"></div>' +
	'<svg xmlns:xlink="http://www.w3.org/1999/xlink" xmlns:foo="urn:f" foo:bar="1"><use xlink:href="#a" xml:space="preserve"/></svg>';
var parsed = holder.firstChild;
var root = parsed.nextSibling;
var use = root.firstChild;
log("parsed html: " + show([parsed.getAttributeNS(XML, "lang"), parsed.getAttributeNS(null, "xml:lang")]));
log("parsed svg: " + show([use.getAttributeNS(XL, "href"), use.getAttributeNS(null, "xlink:href"),
	use.getAttributeNS(XML, "space"), root.getAttributeNS(XMLNS, "xlink"), root.getAttributeNS(XMLNS, "foo"),
	root.getAttributeNS(null, "foo:bar")]));
log("parsed, cloned: " + show([root.cloneNode(true).firstChild.getAttributeNS(XL, "href")]));
use.setAttributeNS(XL, "xl:href", "#c");
log("parsed, set with another prefix: " + show([use.getAttribute("xlink:href"), use.getAttribute("xl:href")]));
use.setAttributeNS(XL, "href", "#d");
use.setAttribute("xlink:href", use.getAttribute("xlink:href") + "e");
log("parsed, set again: " + show([use.getAttributeNS(XL, "href"), use.getAttributeNS(null, "href")]));
use.removeAttributeNS(XL, "href");
log("parsed, removed: " + show([use.hasAttribute("xlink:href")]));
use.setAttribute("xlink:href", "#f");
log("parsed, removed, then set plainly: " + show([use.getAttributeNS(XL, "href"), use.getAttributeNS(null, "xlink:href")]));
parsed.setAttributeNS(XML, "xml:lang", "nl");
log("xml:lang: " + show([parsed.getAttributeNS(XML, "lang"), parsed.matches(":lang(nl)")]));

e = div();
e.setAttributeNS(U, "onclick", "1");
log("namespaced onclick: " + show([e.onclick, e.getAttributeNS(U, "onclick")]));
e.removeAttributeNS(U, "onclick");
e.setAttributeNS(null, "onclick", "1");
log("onclick: " + show([typeof e.onclick]));
e.removeAttributeNS(null, "onclick");
log("onclick removed: " + show([e.onclick]));
e.setAttributeNS(null, "style", "width: 7px");
document.body.appendChild(e);
log("style: " + getComputedStyle(e).width);
e.removeAttributeNS(null, "style");
log("style removed: " + show([getComputedStyle(e).width === "7px"]));
