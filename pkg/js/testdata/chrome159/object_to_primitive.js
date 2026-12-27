// An object that does not become a string or a number: the TypeError of the
// conversion says where it was; what script throws in it is not changed.
function attempt(label, fn) {
  try { log("  " + label + " ok " + fn()); } catch (e) { log("  " + label + " " + (e && e.name) + ": " + (e && e.message)); }
}
var mine = new TypeError("mine");
var values = {
  "no methods": Object.create(null),
  "methods give objects": {toString() { return {}; }, valueOf() { return []; }},
  "toPrimitive gives an object": {[Symbol.toPrimitive]() { return {}; }},
  "toPrimitive gives a symbol": {[Symbol.toPrimitive]() { return Symbol("s"); }},
  "toString throws": {toString() { throw mine; }, valueOf() { throw mine; }},
  "toString throws a string": {toString() { throw "a string"; }, valueOf() { throw "a string"; }},
  "toString is deep": {toString() { return String(Object.create(null)); }, valueOf() { return +Object.create(null); }},
};
for (var name in values) {
  var v = values[name];
  log("# " + name);
  attempt("String", function () { return String(v); });
  attempt("Number", function () { return +v; });
  attempt("createEvent", function () { return document.createEvent(v); });
  attempt("addEventListener", function () { return document.addEventListener(v, null); });
  attempt("URL", function () { return new URL(v); });
  attempt("canParse", function () { return URL.canParse(v); });
  attempt("location.hash", function () { location.hash = v; });
  attempt("Blob type", function () { return new Blob([], {type: v}).type; });
  attempt("CSSKeywordValue", function () { return new CSSKeywordValue(v); });
  attempt("DOMMatrix", function () { return new DOMMatrix([v, 0, 0, 0, 0, 0]); });
  attempt("m11", function () { new DOMMatrix().a = v; });
}
