// A request in no-cors mode takes a CORS-safelisted method alone.
var blobURL = URL.createObjectURL(new Blob(["blob"], {type: "text/plain"}));
function attempt(label, input, init) {
  var p;
  try { p = fetch(input, init); } catch (e) { log(label + ":threw:" + e.name); return Promise.resolve(); }
  return p.then(function(r) {
    return r.text().then(function(t) { log(label + ":ok:" + r.type + ":" + r.status + ":" + JSON.stringify(t)); });
  }, function(e) { log(label + ":rejected:" + e.name + ":" + e.message); });
}
attempt("PUT", "data:,x", {mode: "no-cors", method: "PUT"})
.then(function() { return attempt("delete", "data:,x", {mode: "no-cors", method: "delete"}); })
.then(function() { return attempt("patch", "data:,x", {mode: "no-cors", method: "patch"}); })
.then(function() { return attempt("QUERY", "data:,x", {mode: "no-cors", method: "QUERY"}); })
.then(function() { return attempt("OPTIONS", "data:,x", {mode: "no-cors", method: "OPTIONS"}); })
.then(function() { return attempt("GET", "data:,x", {mode: "no-cors", method: "GET"}); })
.then(function() { return attempt("get", "data:,x", {mode: "no-cors", method: "get"}); })
.then(function() { return attempt("head", "data:,x", {mode: "no-cors", method: "head"}); })
.then(function() { return attempt("post", "data:,x", {mode: "no-cors", method: "post"}); })
.then(function() { return attempt("Post body", "data:,x", {mode: "no-cors", method: "Post", body: "b"}); })
.then(function() { return attempt("no method", "data:,x", {mode: "no-cors"}); })
.then(function() { return attempt("PUT body", "data:,x", {mode: "no-cors", method: "PUT", body: "b"}); })
.then(function() { return attempt("HEAD body", "data:,x", {mode: "no-cors", method: "HEAD", body: "b"}); })
.then(function() { return attempt("TRACE", "data:,x", {mode: "no-cors", method: "TRACE"}); })
.then(function() { return attempt("PUT blob", blobURL, {mode: "no-cors", method: "PUT"}); })
.then(function() { return attempt("PUT http", "http://h.test/", {mode: "no-cors", method: "PUT"}); })
.then(function() { return attempt("PUT cors", "data:,x", {mode: "cors", method: "PUT"}); })
.then(function() { return attempt("PUT same-origin", "data:,x", {mode: "same-origin", method: "PUT"}); })
.then(function() { return attempt("PUT default", "data:,x", {method: "PUT"}); });
