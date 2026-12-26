// The method and body members of fetch()'s init.
var blobURL = URL.createObjectURL(new Blob(["blob"], {type: "text/plain"}));
function attempt(label, input, init) {
  var p;
  try { p = fetch(input, init); } catch (e) { log(label + ":threw:" + e.name); return Promise.resolve(); }
  return p.then(function(r) {
    return r.text().then(function(t) { log(label + ":ok:" + r.status + ":" + JSON.stringify(t)); });
  }, function(e) { log(label + ":rejected:" + e.name + ":" + e.message); });
}
attempt("order", "data:,x", {
  get mode() { log("mode"); return undefined; },
  get method() { log("method"); return undefined; },
  get credentials() { log("credentials"); return undefined; },
  get body() { log("body"); return undefined; }
})
.then(function() { return attempt("body with GET", "data:,x", {body: "b"}); })
.then(function() { return attempt("body with HEAD", "data:,x", {method: "HEAD", body: "b"}); })
.then(function() { return attempt("null body", "data:,x", {body: null}); })
.then(function() { return attempt("TRACE", "data:,x", {method: "TRACE"}); })
.then(function() { return attempt("track", "data:,x", {method: "track"}); })
.then(function() { return attempt("CONNECT", "data:,x", {method: "CONNECT"}); })
.then(function() { return attempt("bad token", "data:,x", {method: "a b"}); })
.then(function() { return attempt("not ASCII", "data:,x", {method: "\u00e9"}); })
.then(function() { return attempt("not a ByteString", "data:,x", {method: "a\u0100"}); })
.then(function() { return attempt("empty", "data:,x", {method: ""}); })
.then(function() { return attempt("get", "data:,x", {method: "get"}); })
.then(function() { return attempt("null method", "data:,x", {method: null}); })
.then(function() { return attempt("POST data", "data:,x", {method: "POST", body: "b"}); })
.then(function() { return attempt("POST data no body", "data:,x", {method: "POST"}); })
.then(function() { return attempt("HEAD data", "data:,x", {method: "HEAD"}); })
.then(function() { return attempt("patch data", "data:,x", {method: "patch"}); })
.then(function() { return attempt("QUERY data", "data:,x", {method: "QUERY"}); })
.then(function() { return attempt("GET blob", blobURL, {method: "GET"}); })
.then(function() { return attempt("POST blob", blobURL, {method: "POST"}); })
.then(function() { return attempt("HEAD blob", blobURL, {method: "HEAD"}); })
.then(function() { return attempt("navigate", "data:,x", {method: "a b", mode: "navigate"}); })
.then(function() { return attempt("credentials URL", "http://u:p@h.test/", {method: "a b"}); });
