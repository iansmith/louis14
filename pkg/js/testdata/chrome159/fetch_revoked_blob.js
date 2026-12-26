// A request holds the blob of its blob: URL from the time it is made:
// revoking the URL after fetch() was called does not fail the fetch, and a
// fetch() made after it does.
var u = URL.createObjectURL(new Blob(["hello"], {type: "text/plain"}));
var p = fetch(u);
URL.revokeObjectURL(u);
p.then(function(r) { return r.text(); })
.then(function(t) { log("before:ok:" + t); }, function(e) { log("before:" + e.name); })
.then(function() { return fetch(u); })
.then(function(r) { log("after:ok"); }, function(e) { log("after:" + e.name + ":" + e.message); });
