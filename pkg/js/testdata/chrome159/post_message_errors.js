function attempt(label, f) { try { f(); log(label + ": ok"); } catch (e) { log(label + ": " + e.name + ": " + e.message); } }
var node = document.createElement("div");
attempt("no arguments", () => postMessage());
for (const origin of ["foo", "http://", "", "/foo", 5, null, undefined, "/", "*", "http://example.com"])
  attempt("origin " + JSON.stringify(origin), () => postMessage(1, origin));
attempt("options, bad origin", () => postMessage(1, {targetOrigin: "foo"}));
attempt("options", () => postMessage(1, {targetOrigin: "*"}));
attempt("options, no origin", () => postMessage(1, {}));
attempt("no origin", () => postMessage(1));
attempt("function", () => postMessage(function foo() { return 1 }, "*"));
attempt("arrow in object", () => postMessage({a: () => 1}, "*"));
attempt("method in array in map", () => postMessage(new Map([[1, [Math.max]]]), "*"));
attempt("symbol", () => postMessage(Symbol("x"), "*"));
attempt("node", () => postMessage(node, "*"));
attempt("node in object", () => postMessage({a: [node]}, "*"));
attempt("document", () => postMessage(document, "*"));
attempt("window", () => postMessage(window, "*"));
attempt("message event", () => postMessage(new MessageEvent("x"), "*"));
attempt("promise", () => postMessage(Promise.resolve(), "*"));
attempt("weak map", () => postMessage(new WeakMap, "*"));
attempt("weak set", () => postMessage(new WeakSet, "*"));
attempt("proxy", () => postMessage(new Proxy({}, {}), "*"));
attempt("generator", () => postMessage((function* () {})(), "*"));
attempt("getter that throws", () => postMessage({get a() { throw new RangeError("mine") }}, "*"));
attempt("function and bad origin", () => postMessage(function () {}, "foo"));
