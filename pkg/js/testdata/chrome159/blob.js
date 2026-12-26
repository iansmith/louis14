function err(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
var b = new Blob(["ab", "cd"], {type: "Text/Plain"});
log(b.size + "," + b.type + "," + Object.prototype.toString.call(b) + "," + (b instanceof Blob));
var e = new Blob(); log(e.size + "," + JSON.stringify(e.type));
log(typeof Blob + "," + Blob.length + "," + Blob.name);
log(JSON.stringify(new Blob(["x"], {type: "te\u0001xt"}).type) + "," + JSON.stringify(new Blob(["x"], {type: "t\u00e9"}).type) + "," + new Blob([], {type: "A b~"}).type);
log(new Blob(["\u00e9"]).size + "," + new Blob(["\ud800"]).size);
var ab = new Uint8Array([1, 2, 3]).buffer;
var mixed = new Blob([ab, new Uint8Array([4, 5]), b, "z", 7, null, new DataView(ab, 1)]);
log(mixed.size);
var s = b.slice(1, 3, "A/B"); log(s.size + "," + s.type + "," + (s instanceof Blob));
log(b.slice(-1).size + "," + b.slice(2, 1).size + "," + b.slice(0, 100).size + "," + b.slice().size + "," + b.slice(-100, -1).size + "," + JSON.stringify(b.slice(1).type));
log(JSON.stringify(b.slice(0, 1, "\u0001").type));
log(new Blob(["a\r\nb\rc\nd"], {endings: "native"}).size + "," + new Blob(["a\r\nb\rc\nd"], {endings: "transparent"}).size + "," + new Blob(["a\r\nb\rc\nd"]).size);
log(err(function() { return new Blob(["x"], {endings: "bogus"}); }));
log(err(function() { return Blob(); }));
log(err(function() { return new Blob("abc"); }));
log(err(function() { return new Blob(5); }));
log(err(function() { return new Blob([], 5); }));
log(new Blob(undefined, undefined).size + "," + new Blob([], null).size + "," + new Blob(new Set(["ab", "c"])).size);
b.size = 99; b.type = "x"; log(b.size + "," + b.type);
var d = Object.getOwnPropertyDescriptor(Blob.prototype, "size");
log(typeof d.get + "," + typeof d.set + "," + d.enumerable + "," + d.configurable);
log(err(function() { return d.get.call({}); }));
log(["size","type","slice","text","arrayBuffer","bytes"].map(function(n) { return n in Blob.prototype; }).join(""));
var p = b.text();
log(Object.prototype.toString.call(p));
p.then(function(t) { log("text:" + t); return s.text(); })
 .then(function(t) { log("slice:" + t); return mixed.arrayBuffer(); })
 .then(function(buf) { log("buf:" + Object.prototype.toString.call(buf) + buf.byteLength + ":" + Array.prototype.join.call(new Uint8Array(buf), ",")); return mixed.bytes(); })
 .then(function(bytes) { log("bytes:" + (bytes instanceof Uint8Array) + ":" + bytes.length); return new Blob([new Uint8Array([0xff, 0x41])]).text(); })
 .then(function(t) { log("bad-utf8:" + t.length + ":" + t.charCodeAt(0)); });
log("sync-end");
