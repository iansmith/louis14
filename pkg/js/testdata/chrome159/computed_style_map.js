// Element.computedStyleMap(), StylePropertyMapReadOnly, CSSStyleValue,
// CSSKeywordValue and CSSImageValue: the interface objects, the members with
// their errors, iteration, and which elements have a computed style.
//
// CSSStyleValue's parse and parseAll, attributeStyleMap and the names of the
// interfaces louis14 lacks are not logged. Neither are the number and the
// names of all properties: louis14 has fewer than Chrome.
var sheet = document.createElement("style");
sheet.textContent = "#x { color: rgb(1, 2, 3); background-color: rgb(9, 9, 9); --b: 1; --Case: 2; --e:; }";
document.body.appendChild(sheet);
var x = document.createElement("div");
x.id = "x";
document.body.appendChild(x);
var m = x.computedStyleMap();

function describe(v) {
  if (v === null || typeof v !== "object" && typeof v !== "function") return typeof v + " " + v;
  return Object.prototype.toString.call(v).slice(8, -1) + "(" + v + ")";
}
function t(name, f) {
  var r;
  try { r = describe(f()); } catch (e) { r = e.constructor.name + ": " + e.message; }
  log(name + " = " + r);
}

// The map of an element.
t("map", function() { return m; });
t("same map", function() { return m === x.computedStyleMap(); });
t("another element's map", function() { return m === document.body.computedStyleMap(); });
t("computedStyleMap.length", function() { return x.computedStyleMap.length; });
t("computedStyleMap in", function() { return "computedStyleMap" in x; });
t("computedStyleMap of a document", function() { return document.computedStyleMap; });
t("computedStyleMap of a text", function() { return document.createTextNode("").computedStyleMap; });
t("own names", function() { return Object.getOwnPropertyNames(m).length; });
t("instanceof", function() { return m instanceof StylePropertyMapReadOnly; });

// The interface objects.
[["StylePropertyMapReadOnly", function() { return StylePropertyMapReadOnly; }],
 ["CSSStyleValue", function() { return CSSStyleValue; }],
 ["CSSImageValue", function() { return CSSImageValue; }],
 ["CSSKeywordValue", function() { return CSSKeywordValue; }]].forEach(function(c) {
  var name = c[0], f = c[1];
  t(name + " length", function() { return f().length; });
  t(name + " name", function() { return f().name; });
  t("new " + name, function() { var C = f(); return new C(); });
  t(name + "()", function() { var C = f(); return C("a"); });
  t(name + " prototype names", function() { return Object.getOwnPropertyNames(f().prototype).sort().join(); });
  t(name + " enumerable", function() { return Object.keys(f().prototype).join(); });
  t(name + " on window", function() { return JSON.stringify(Object.getOwnPropertyDescriptor(window, name)); });
});
t("CSSImageValue inherits", function() { return Object.getPrototypeOf(CSSImageValue) === CSSStyleValue && Object.getPrototypeOf(CSSImageValue.prototype) === CSSStyleValue.prototype; });
t("CSSKeywordValue inherits", function() { return Object.getPrototypeOf(CSSKeywordValue) === CSSStyleValue && Object.getPrototypeOf(CSSKeywordValue.prototype) === CSSStyleValue.prototype; });
t("StylePropertyMapReadOnly inherits", function() { return Object.getPrototypeOf(StylePropertyMapReadOnly.prototype) === Object.prototype; });
t("CSSStyleImageValue", function() { return typeof CSSStyleImageValue; });
t("CSSURLImageValue", function() { return typeof CSSURLImageValue; });
t("get's descriptor", function() { return JSON.stringify(Object.getOwnPropertyDescriptor(StylePropertyMapReadOnly.prototype, "get")); });
t("get.length", function() { return m.get.length; });
t("getAll.length", function() { return m.getAll.length; });
t("has.length", function() { return m.has.length; });
t("forEach.length", function() { return m.forEach.length; });
t("forEach is Array's", function() { return m.forEach === [].forEach; });
t("@@iterator is entries", function() { return m[Symbol.iterator] === m.entries; });
t("entries.name", function() { return m.entries.name; });

// The wrong `this`.
t("size, wrong this", function() { return StylePropertyMapReadOnly.prototype.size; });
["get", "getAll", "has", "entries", "keys", "values", "forEach"].forEach(function(name) {
  t(name + ", wrong this", function() { return StylePropertyMapReadOnly.prototype[name].call({}, "color"); });
});
t("get, inherited this", function() { return Object.create(m).get("color"); });
t("toString, wrong this", function() { return CSSStyleValue.prototype.toString.call({}); });
t("value, wrong this", function() { return CSSKeywordValue.prototype.value; });
t("computedStyleMap, wrong this", function() { return x.computedStyleMap.call({}); });

// Property names.
["get", "getAll", "has"].forEach(function(name) {
  t(name + "()", function() { return m[name](); });
  t(name + "(nonsense)", function() { return m[name]("nonsense"); });
  t(name + "(symbol)", function() { return m[name](Symbol("s")); });
});
["", null, undefined, 3, "backgroundImage", " color", "color ", "color;", "color:red", "color)", "--", "-", "-internal-visited-color",
 "font-synthesis-position", "text-decoration-skip-spaces", "COLOR", "Color", {toString: function() { return "COLOR"; }},
 "--b", "--B", "--Case", "--case", "--zz", "--e", "--a b", "all", "src", "unicode-range", "font-display", "size-adjust", "syntax", "range"].forEach(function(name) {
  t("get(" + (typeof name === "string" ? '"' + name.replace(";", "SEMICOLON") + '"' : typeof name) + ")", function() {
    try {
      var v = m.get(name);
      // A custom property's value is a CSSUnparsedValue in Chrome.
      return v && String(name).slice(0, 2) === "--" ? "custom " + v : v;
    } catch (e) { e.message = e.message.replace(";", "SEMICOLON"); throw e; }
  });
});
["--b", "--zz", "--e", "all", "src", "color", "COLOR", "background-color", "background"].forEach(function(name) {
  t("has(" + name + ")", function() { return m.has(name); });
  t("getAll(" + name + ").length", function() { return m.getAll(name).length; });
});
t("getAll is an array", function() { return Array.isArray(m.getAll("color")); });

// CSSKeywordValue.
t("new CSSKeywordValue('')", function() { return new CSSKeywordValue(""); });
t("new CSSKeywordValue('none')", function() { return new CSSKeywordValue("none"); });
t("new CSSKeywordValue(null)", function() { return new CSSKeywordValue(null).value; });
t("new CSSKeywordValue(undefined)", function() { return new CSSKeywordValue(undefined).value; });
t("new CSSKeywordValue(symbol)", function() { return new CSSKeywordValue(Symbol("s")); });
t("instanceof CSSStyleValue", function() { return new CSSKeywordValue("a") instanceof CSSStyleValue; });
["foo bar", "1a", "-1", "-", "--x", "a.b", "a_b-c9", "é", "a\u0001b", "a\u007f", "a\u0000b", "(", "\u{1F600}"].forEach(function(value) {
  t("keyword " + escape(value), function() { return escape(new CSSKeywordValue(value).toString()) + " " + escape(new CSSKeywordValue(value).value); });
});
t("lone surrogate", function() { return new CSSKeywordValue("\ud800").value.charCodeAt(0); });
var kv;
t("value = ''", function() { kv = new CSSKeywordValue("none"); kv.value = ""; });
t("value after ''", function() { return kv.value; });
t("value = 'x y'", function() { kv.value = "x y"; return kv; });
t("value = symbol", function() { kv.value = Symbol("s"); });

// Values are objects of their own, and the map is live.
t("get twice", function() { return m.get("display") === m.get("display"); });
t("getAll twice", function() { return m.getAll("display") === m.getAll("display"); });
t("a changed keyword", function() { m.get("display").value = "none"; return m.get("display"); });
t("live", function() { x.style.color = "rgb(4, 5, 6)"; return m.get("color"); });
t("live, removed", function() { x.style.color = ""; return m.get("color"); });
t("size = 3", function() { var size = m.size; m.size = 3; return m.size === size; });

// Iteration.
t("size", function() { return typeof m.size + " " + (m.size > 3); });
t("entries()", function() { return m.entries(); });
t("an iterator's prototype chain", function() {
  return Object.getPrototypeOf(Object.getPrototypeOf(m.entries())) === Object.getPrototypeOf(Object.getPrototypeOf([][Symbol.iterator]()));
});
t("an iterator's names", function() { return Object.getOwnPropertyNames(Object.getPrototypeOf(m.entries())).join(); });
t("iterators share a prototype", function() { return Object.getPrototypeOf(m.entries()) === Object.getPrototypeOf(m.keys()); });
t("next.length", function() { return m.entries().next.length; });
t("next, wrong this", function() { return m.entries().next.call({}); });
t("an iterator is its own iterator", function() { var i = m.keys(); return i[Symbol.iterator]() === i; });
t("an entry", function() { var e = m.entries().next().value; return e.length + " " + typeof e[0] + " " + Array.isArray(e[1]); });
t("a value", function() { return Array.isArray(m.values().next().value); });
t("done", function() { var i = m.keys(), n = 0, r; while (!(r = i.next()).done) n++; return JSON.stringify([n === m.size, Object.keys(r), r.value === undefined, i.next().done]); });
t("spread", function() { return [...m].length === m.size; });
t("the order of the names", function() {
  function group(name) { return name.slice(0, 2) === "--" ? 2 : name[0] === "-" ? 1 : 0; }
  var names = [...m.keys()];
  return names.every(function(name, i) {
    var before = names[i - 1];
    return !i || group(before) < group(name) || group(before) === group(name) && before < name;
  });
});
t("the last names", function() { return [...m.keys()].slice(-3).join(); });
t("no shorthand", function() { var names = [...m.keys()]; return ["background", "margin", "font", "all", "word-wrap"].some(function(n) { return names.includes(n); }); });
t("every name has values", function() { return [...m].every(function(e) { return m.has(e[0]) && e[1].length > 0 && e[1].length === m.getAll(e[0]).length && e[1][0] instanceof CSSStyleValue; }); });
t("an iterator is a snapshot", function() {
  var i = m.entries(), size = m.size, n = 0;
  x.style.setProperty("--new", "1");
  for (var e of i) n++;
  return n === size && m.size === size + 1;
});
t("forEach()", function() { return m.forEach(); });
t("forEach(3)", function() { return m.forEach(3); });
t("forEach", function() {
  var calls = 0, first;
  var r = m.forEach(function(values, name, map) { if (!calls++) first = [Array.isArray(values), typeof name, map === m, this === window, arguments.length]; });
  return r + " " + (calls === m.size) + " " + first.join();
});
t("forEach's thisArg", function() { var self; m.forEach(function() { self = this; }, x); return self === x; });
t("forEach, a callback that throws", function() { m.forEach(function(values, name) { throw new RangeError("stop"); }); });

// Elements without a box, and without a style.
var hidden = document.createElement("div");
hidden.style.cssText = "display: none; width: 30px; color: rgb(7, 8, 9)";
hidden.innerHTML = "<p></p>";
document.body.appendChild(hidden);
t("display: none", function() { var h = hidden.computedStyleMap(); return h.get("display") + " " + h.get("color") + " " + h.get("width") + " " + h.has("height"); });
t("in display: none", function() { var h = hidden.firstChild.computedStyleMap(); return h.get("display") + " " + h.get("color"); });
var detached = document.createElement("div");
detached.style.color = "rgb(255, 0, 0)";
var d;
t("detached", function() { d = detached.computedStyleMap(); return d; });
t("detached size", function() { return d.size; });
t("detached get", function() { return d.get("color"); });
t("detached get, shorthand", function() { return d.get("background"); });
t("detached get, nonsense", function() { return d.get("nonsense"); });
t("detached getAll", function() { return d.getAll("color").length; });
t("detached has", function() { return d.has("color"); });
t("detached entries", function() { return [...d].length; });
t("attached now", function() { document.body.appendChild(detached); return d.get("color") + " " + (d.size > 0); });
t("detached again", function() { detached.remove(); return d.get("color") + " " + d.size; });
