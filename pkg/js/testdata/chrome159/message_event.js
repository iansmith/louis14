function attempt(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
function describe(e) {
  return [e.type, e.data, e.origin, e.lastEventId, e.source === window ? "window" : e.source, e.ports.length, Array.isArray(e.ports),
    e.userActivation, e.isTrusted, e.bubbles, e.cancelable, e.composed, e.defaultPrevented, e.eventPhase].join("|");
}
log(describe(new MessageEvent("message", {data: 1, origin: "q", lastEventId: "z", source: window, ports: [], bubbles: true, cancelable: true})));
log(describe(new MessageEvent("x")));
log(describe(new MessageEvent("x", null)));
log(attempt(() => new MessageEvent));
log(attempt(() => MessageEvent("x")));
log(attempt(() => new MessageEvent("x", 5)));
log(attempt(() => new MessageEvent("x", {source: 5})));
log(attempt(() => { var data = {}; return new MessageEvent("x", {data}).data === data; }));
log(typeof MessageEvent + " " + MessageEvent.length + " " + MessageEvent.name + " " + ("data" in MessageEvent.prototype));
log("onmessage " + window.onmessage + " " + ("onmessage" in window));
onmessage = 5; log("onmessage 5: " + onmessage);
addEventListener("message", function (e) {
  log("listener " + describe(e) + " " + (e instanceof MessageEvent) + " " + Object.prototype.toString.call(e) + " " + e.constructor.name);
  log((this === window) + " " + (e.target === window) + " " + (e.currentTarget === window) + " " + (e.srcElement === window) + " own " + Object.keys(e));
  var isTrusted = Object.getOwnPropertyDescriptor(e, "isTrusted");
  log("isTrusted " + typeof isTrusted.get + " " + isTrusted.configurable + " " + isTrusted.enumerable);
  setTimeout(() => log("later " + e.currentTarget + " " + e.eventPhase + " " + (e.target === window)), 0);
});
addEventListener("message", () => log("capture"), true);
addEventListener("message", e => { if (e.data == "stop") { e.stopImmediatePropagation(); log("stop"); } }, true);
var handler = onmessage = function (e) { log("handler " + e.data); };
log(String(onmessage === handler));
document.addEventListener("message", () => log("NO, the document is not in the path"));
postMessage("one", "*");
postMessage("stop", "*");
