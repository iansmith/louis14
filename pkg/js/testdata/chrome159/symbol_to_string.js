// A Symbol is no string: converting one for a string argument, attribute
// or dictionary member throws.
var sym = Symbol("http://a/");
function attempt(label, fn) {
  try { log(label + ":ok:" + fn()); } catch (e) { log(label + ":" + e.name + ":" + e.message); }
}
attempt("URL", function() { return new URL(sym).href; });
attempt("URL base", function() { return new URL("a", sym).href; });
attempt("canParse", function() { return URL.canParse(sym); });
attempt("canParse base", function() { return URL.canParse("a", sym); });
attempt("parse", function() { return URL.parse(sym); });
var u = new URL("http://h/");
attempt("href", function() { u.href = sym; return u.href; });
attempt("hash", function() { u.hash = sym; return u.href; });
attempt("search", function() { u.search = sym; return u.href; });
attempt("location.hash", function() { location.hash = sym; return location.hash; });
attempt("location.href", function() { location.href = sym; return location.hash; });
attempt("location", function() { location = sym; return location.hash; });
attempt("Blob part", function() { return new Blob([sym]).size; });
attempt("Blob type", function() { return new Blob([], {type: sym}).type; });
attempt("slice", function() { return new Blob(["ab"]).slice(0, 1, sym).type; });
attempt("revoke", function() { return URL.revokeObjectURL(sym); });
attempt("readAsText", function() { new FileReader().readAsText(new Blob(["a"]), sym); return "started"; });
attempt("toString", function() { return new URL({toString: function() { return sym; }}).href; });
attempt("toString string", function() { return new URL({toString: function() { return "http://o/"; }}).href; });
attempt("toPrimitive", function() {
  var o = {};
  o[Symbol.toPrimitive] = function(hint) { return "http://" + hint + "/"; };
  return new URL(o).href;
});
function attemptFetch(label, input, init) {
  var p;
  try { p = fetch(input, init); } catch (e) { log(label + ":threw:" + e.name); return Promise.resolve(); }
  return p.then(function(r) { log(label + ":ok:" + r.status); },
                function(e) { log(label + ":rejected:" + e.name + ":" + e.message); });
}
attemptFetch("fetch", sym)
.then(function() { return attemptFetch("method", "data:,x", {method: sym}); })
.then(function() { return attemptFetch("mode", "data:,x", {mode: sym}); })
.then(function() { return attemptFetch("credentials", "data:,x", {credentials: sym}); });
