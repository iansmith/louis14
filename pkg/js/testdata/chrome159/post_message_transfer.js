function attempt(label, f) { try { f(); log(label + ": ok"); } catch (e) { log(label + ": " + e.name + ": " + e.message); } }
var bytes = (...values) => new Uint8Array(values).buffer;
addEventListener("message", e => {
  var d = e.data, name = Object.prototype.toString.call(d);
  log("got " + name + " " + (d instanceof ArrayBuffer ? [d.byteLength, new Uint8Array(d)] : ArrayBuffer.isView(d) ? [d.byteOffset, d.length, d] : JSON.stringify(d)));
});
var a = bytes(1, 2, 3), b = bytes(4, 5), c = bytes(6, 7, 8, 9), view = new Uint8Array(c, 1, 2), kept = bytes(1);
attempt("third argument", () => postMessage(a, "*", [a]));
attempt("dictionary", () => postMessage(b, {targetOrigin: "*", transfer: [b]}));
attempt("view", () => postMessage(view, "*", [c]));
log("after: " + a.byteLength + " " + b.byteLength + " " + c.byteLength + " " + view.length);
attempt("not in the message", () => postMessage("x", "*", [bytes(1)]));
attempt("iterable", () => postMessage("y", "*", new Set([bytes(1)])));
attempt("detached in the message", () => postMessage(a, "*"));
attempt("detached in the list", () => postMessage(1, "*", [a]));
attempt("object in the list", () => postMessage(1, "*", [{get x() { log("NO, getter"); }}]));
attempt("duplicate", () => postMessage(1, "*", [kept, kept]));
attempt("primitive in the list", () => postMessage(1, "*", [1]));
attempt("no sequence", () => postMessage(1, "*", 5));
attempt("no sequence in the dictionary", () => postMessage(1, {transfer: 5}));
attempt("message that cannot be cloned", () => postMessage(() => 1, "*", [kept]));
attempt("bad origin", () => postMessage(kept, "foo", [kept]));
log("kept: " + kept.byteLength);
