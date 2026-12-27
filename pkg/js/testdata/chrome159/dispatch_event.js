// EventTarget.dispatchEvent() of a node, the document, the window and a
// FileReader.
function attempt(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
function name(t) {
  return t === window ? "window" : t === document ? "document" : t && t.nodeType ? (t.id || t.nodeName) : String(t);
}
function describe(e) {
  return [e.type, name(e.target), name(e.srcElement), name(e.currentTarget), e.eventPhase, e.isTrusted, e.defaultPrevented, e.cancelBubble,
    "[" + e.composedPath().map(name) + "]"].join(" ");
}
var host = document.createElement("div");
document.body.appendChild(host);
host.innerHTML = '<div id="outer"><p id="inner">text</p></div>';
var outer = document.getElementById("outer"), inner = document.getElementById("inner");
var targets = [window, document, document.documentElement, document.body, outer, inner];
targets.forEach(function (t) {
  t.addEventListener("x", function (e) { log("capture " + name(this) + " " + describe(e)); }, true);
  t.addEventListener("x", function (e) { log("listener " + name(this) + " " + describe(e)); });
});
[[inner, true], [inner, false], [document, true], [window, true]].forEach(function (c) {
  log("# at " + name(c[0]) + " bubbles " + c[1]);
  var e = new Event("x", {bubbles: c[1]});
  log(c[0].dispatchEvent(e));
  log("after " + describe(e));
});
log("# at a text node");
var kept = new Event("x", {bubbles: true});
log(inner.firstChild.dispatchEvent(kept));
log("after " + name(kept.target));
log("# again at another target");
log(outer.dispatchEvent(kept));
log("after " + name(kept.target));
log("# at an element out of the document");
var loose = document.createElement("div"), child = loose.appendChild(document.createElement("b"));
loose.id = "loose";
[loose, child].forEach(function (t) { t.addEventListener("y", function (e) { log(name(this) + " " + describe(e)); }); });
var out = new Event("y", {bubbles: true});
log(child.dispatchEvent(out));
log("after " + describe(out));
log("# at the window and a reader after an element");
window.addEventListener("w", function (e) { log(describe(e)); });
var reused = new Event("w"), file = new FileReader;
inner.dispatchEvent(reused);
window.dispatchEvent(reused);
file.addEventListener("w", function (e) { log(e.composedPath().length + " " + (e.composedPath()[0] === file) + " " + (e.target === file)); });
file.dispatchEvent(reused);
log("# a load event");
[window, document, inner].forEach(function (t) { t.addEventListener("load", function (e) { if (!e.isTrusted) log(name(this) + " " + describe(e)); }, t !== inner); });
var loaded = new Event("load", {bubbles: true});
log(inner.dispatchEvent(loaded));
log("after " + describe(loaded));

log("# the arguments");
log(attempt(() => inner.dispatchEvent()));
log(attempt(() => inner.dispatchEvent(null)));
log(attempt(() => inner.dispatchEvent(undefined)));
log(attempt(() => inner.dispatchEvent({})));
log(attempt(() => inner.dispatchEvent("x")));
log(attempt(() => inner.dispatchEvent(Object.create(new Event("x")))));
log(attempt(() => inner.dispatchEvent(document.createEvent("Event"))));
log(attempt(() => window.dispatchEvent(document.createEvent("Event"))));
var initialized = document.createEvent("Event");
initialized.initEvent("nobody listens", true, true);
log(attempt(() => inner.dispatchEvent(initialized)));
log([inner, document, window, new FileReader].map(t => typeof t.dispatchEvent + " " + t.dispatchEvent.length + " " + t.dispatchEvent.name));

log("# while it is being dispatched");
inner.addEventListener("again", function (e) {
  log(attempt(() => inner.dispatchEvent(e)));
  log(attempt(() => window.dispatchEvent(e)));
  e.initEvent("other", false, false);
  log(describe(e) + " " + e.bubbles + " " + e.cancelable);
}, {once: true});
var again = new Event("again", {bubbles: true, cancelable: true});
log(inner.dispatchEvent(again));
log(inner.dispatchEvent(again));
var custom = new CustomEvent("custom", {detail: 1});
inner.addEventListener("custom", function (e) { e.initCustomEvent("other", true, true, 2); log(e.type + " " + e.detail); });
inner.dispatchEvent(custom); log(custom.type + " " + custom.detail);

log("# what it returns");
inner.addEventListener("cancel me", function (e) { e.preventDefault(); });
log(inner.dispatchEvent(new Event("cancel me")));
log(inner.dispatchEvent(new Event("cancel me", {cancelable: true})));
inner.addEventListener("cancel me too", function (e) { e.returnValue = false; });
log(inner.dispatchEvent(new Event("cancel me too", {cancelable: true})));
var canceled = new Event("nobody listens", {cancelable: true}); canceled.preventDefault();
log(inner.dispatchEvent(canceled) + " " + canceled.defaultPrevented);

log("# stopping");
outer.addEventListener("stop", function (e) { log("outer capture"); if (e.detail == 1) e.stopPropagation(); }, true);
inner.addEventListener("stop", function (e) { log("inner capture"); if (e.detail == 2) e.stopPropagation(); }, true);
inner.addEventListener("stop", function (e) { log("inner"); if (e.detail == 3) e.cancelBubble = true; if (e.detail == 4) e.stopImmediatePropagation(); });
inner.addEventListener("stop", function (e) { log("inner second"); });
outer.addEventListener("stop", function (e) { log("outer"); });
[0, 1, 2, 3, 4].forEach(function (n) {
  var e = new CustomEvent("stop", {bubbles: true, detail: n});
  log(n + ":"); inner.dispatchEvent(e); log(describe(e));
});
log("already stopped:");
var stopped = new CustomEvent("stop", {bubbles: true}); stopped.stopPropagation();
log(inner.dispatchEvent(stopped)); log(describe(stopped));
log(inner.dispatchEvent(stopped));
var stoppedNow = new CustomEvent("stop", {bubbles: true}); stoppedNow.stopImmediatePropagation();
log(window.dispatchEvent(stoppedNow)); log(describe(stoppedNow));

log("# a listener that dispatches, throws, and changes the tree");
inner.addEventListener("nest", function (e) {
  log("before"); outer.dispatchEvent(new Event("nested")); log("after " + describe(e));
});
outer.addEventListener("nested", function (e) { log("nested " + describe(e)); });
inner.dispatchEvent(new Event("nest"));
outer.addEventListener("move", function () { log("outer"); });
inner.addEventListener("move", function (e) { inner.remove(); log(describe(e)); });
inner.dispatchEvent(new Event("move", {bubbles: true}));
outer.appendChild(inner);

log("# an event the engine made");
var reader = new FileReader();
reader.onload = function (e) {
  log(describe(e).replace("[object FileReader]", "reader"));
  log(attempt(() => reader.dispatchEvent(e)));
  setTimeout(function () {
    reader.onload = function (e) { log("load again " + e.isTrusted + " " + (e.target === reader) + " " + (e.composedPath()[0] === reader) + " " + e.composedPath().length); };
    log(attempt(() => reader.dispatchEvent(e)));
    log(e.isTrusted + " " + e.composedPath().length + " " + e.currentTarget);
    inner.onload = function (e) { log("inner load " + e.isTrusted + " " + name(e.target)); };
    log(attempt(() => inner.dispatchEvent(e)));
    log("done");
  }, 0);
};
reader.readAsText(new Blob(["x"]));
