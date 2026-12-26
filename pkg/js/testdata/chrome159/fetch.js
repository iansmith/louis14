function err(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
var p = fetch("data:text/plain,hello%20world");
log(Object.prototype.toString.call(p) + "," + (p instanceof Promise) + "," + typeof fetch + fetch.length + "," + typeof Response);
p.then(function(r) {
  log(Object.prototype.toString.call(r) + "," + (r instanceof Response));
  log(r.ok + "," + r.status + "," + JSON.stringify(r.statusText) + "," + r.type + "," + r.url + "," + r.redirected + "," + r.bodyUsed);
  var t = r.text(); log("used:" + r.bodyUsed);
  r.text().catch(function(e) { log(e.name + ": " + e.message); });
  r.blob().catch(function(e) { log(e.name + ": " + e.message); });
  return t;
}).then(function(t) { log("text:" + t); return fetch("data:application/json,%7B%22a%22%3A1%7D"); })
.then(function(r) { return r.json(); })
.then(function(j) { log("json:" + j.a); return fetch("data:image/png;base64,AAEC"); })
.then(function(r) { return r.blob(); })
.then(function(b) { log("blob:" + (b instanceof Blob) + b.size + "," + b.type); return fetch("data:,abc"); })
.then(function(r) { return r.arrayBuffer(); })
.then(function(b) { log("buf:" + Object.prototype.toString.call(b) + b.byteLength); return fetch("data:,abc"); })
.then(function(r) { return r.bytes(); })
.then(function(b) { log("bytes:" + (b instanceof Uint8Array) + b.length); return fetch("data:text/plain,not json"); })
.then(function(r) { return r.json(); })
.catch(function(e) { log("json-error:" + e.name); return fetch(URL.createObjectURL(new Blob(["from blob"], {type: "a/b"}))); })
.then(function(r) { log("blob-url:" + r.status + r.type + (r.url.indexOf("blob:file:///") === 0)); return r.blob(); })
.then(function(b) { log("blob-url-blob:" + b.type + b.size); return b.text(); })
.then(function(t) { log(t); return fetch("nope://x/"); })
.catch(function(e) { log(e.name + ": " + e.message); return fetch("data:,x", {mode: "bogus"}); })
.catch(function(e) { log(e.name + ": " + e.message); return fetch(); })
.catch(function(e) { log(e.name + ": " + e.message); return fetch("http://%zz/"); })
.catch(function(e) { log(e.name + ": " + e.message); });
log("sync");
