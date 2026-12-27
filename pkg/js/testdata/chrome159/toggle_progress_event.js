// ToggleEvent and ProgressEvent as interfaces: what script constructs, the
// source of an event script dispatches, and the objects the engine makes.
document.documentElement.className = "reftest-wait";
function attempt(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
function show(value) { return typeof value === "string" ? JSON.stringify(value) : value === null || typeof value !== "object" ? typeof value + " " + value : value.id || Object.prototype.toString.call(value); }
var interfaces = [[ToggleEvent, ["oldState", "newState", "source"]], [ProgressEvent, ["lengthComputable", "loaded", "total"]]];
interfaces.forEach(function (pair) {
  var I = pair[0], members = pair[1];
  function describe(e) { return members.map(function (name) { return show(e[name]); }).join("|"); }
  log("# " + I.name);
  log([typeof I, I.length, Object.getPrototypeOf(I) === Event, Object.getPrototypeOf(I.prototype) === Event.prototype,
    Object.prototype.toString.call(I.prototype), Object.getOwnPropertyNames(I.prototype).sort()].join(" "));
  members.forEach(function (name) {
    var d = Object.getOwnPropertyDescriptor(I.prototype, name);
    log([name, typeof d.get, d.get.name, d.set, d.enumerable, d.configurable].join(" "));
    log(attempt(function () { return d.get.call(new Event("x")); }).replace(/:.*/, ""));
    var e = new I("x");
    e[name] = 5;
    log(describe(e));
  });
  [undefined, null, {}, {oldState: "a", newState: null, lengthComputable: 1, loaded: 3, total: 1.5}, {oldState: {}, loaded: "7", total: null},
    {oldState: "\ud800", loaded: -1, total: 2e20}, {source: undefined, newState: undefined, loaded: undefined}].forEach(function (init, i) {
    log(i + " " + attempt(function () { return describe(new I("x", init)); }));
  });
  [{loaded: NaN}, {loaded: Infinity}, {total: "x"}, {total: -Infinity}, {source: 5}, {source: {}}, {source: document}, {source: window}, {source: document.createTextNode("t")}, {oldState: Symbol()}, {loaded: Symbol()}, {loaded: 1n}].forEach(function (init, i) {
    log(i + " " + attempt(function () { return describe(new I("x", init)); }));
  });
  var read = [], getters = {};
  ["bubbles", "cancelable", "composed"].concat(members).forEach(function (name) {
    Object.defineProperty(getters, name, {get: function () { read.push(name); }});
  });
  new I("x", getters);
  log("reads " + read);
  var e = new I("x", {bubbles: true});
  log([e instanceof I, e instanceof Event, e.bubbles, e.isTrusted, Object.getOwnPropertyNames(e), String(e)].join(" "));
  class Sub extends I { get mine() { return this[members[0]]; } }
  log(attempt(function () { return show(new Sub("s", {oldState: "o", lengthComputable: true}).mine); }));
  log(attempt(function () { return I("x"); }).replace(/:.*/, "") + " " + attempt(function () { return new I; }).replace(/:.*/, ""));
});
log("# the source of an event of script's");
function tree(id, parent) {
  var host = document.createElement("div"); host.id = id;
  parent.appendChild(host);
  var root = host.attachShadow({mode: "open"});
  root.innerHTML = '<i id="' + id + '-in"></i>';
  return root;
}
var outer = tree("outer", document.body), inner = tree("inner", outer), beside = tree("beside", document.body);
var nodes = {outer: outer.host, "outer-in": outer.firstChild, inner: inner.host, "inner-in": inner.firstChild, "beside-in": beside.firstChild, body: document.body};
function hear(target, source, init) {
  var heard = [], e = new ToggleEvent("t", Object.assign({source: nodes[source], bubbles: true, composed: true}, init));
  function listener(event) { heard.push((this === window ? "window" : this === document ? "document" : this.id || this.nodeName) + ":" + show(event.source)); }
  var targets = Object.values(nodes).concat(outer, inner, document, window);
  targets.forEach(function (t) { t.addEventListener("t", listener); });
  log(target + " from " + source + ": before " + show(e.source));
  nodes[target].dispatchEvent(e);
  targets.forEach(function (t) { t.removeEventListener("t", listener); });
  log("  " + heard.join(" ") + ", after " + show(e.source) + " " + show(e.target));
}
["outer", "outer-in", "inner-in", "body"].forEach(function (target) {
  Object.keys(nodes).forEach(function (source) { hear(target, source); });
});
hear("inner-in", "outer-in", {composed: false});
var detached = document.createElement("b"); detached.id = "detached";
nodes.detached = detached;
hear("outer-in", "detached");
hear("detached", "outer-in");
hear("detached", "detached");
log("# the engine's");
var popover = document.createElement("div"); popover.popover = "auto"; popover.id = "popover";
document.body.appendChild(popover);
["beforetoggle", "toggle"].forEach(function (type) {
  popover.addEventListener(type, function (e) {
    log([type, e instanceof ToggleEvent, Object.getPrototypeOf(e) === ToggleEvent.prototype, e, Object.getOwnPropertyNames(e), e.oldState, e.newState, show(e.source), e.composed, e.bubbles, e.isTrusted].join(" "));
  });
});
popover.showPopover();
popover.hidePopover();
popover.showPopover({source: nodes.outer});
var reader = new FileReader();
["loadstart", "progress", "load", "loadend"].forEach(function (type) {
  reader.addEventListener(type, function (e) {
    log([type, e instanceof ProgressEvent, Object.getPrototypeOf(e) === ProgressEvent.prototype, e, Object.getOwnPropertyNames(e), e.lengthComputable, e.loaded, e.total, e.isTrusted].join(" "));
  });
});
reader.onloadend = function () { setTimeout(function () { log("end"); document.documentElement.className = ""; }, 100); };
setTimeout(function () { reader.readAsText(new Blob(["hello"])); }, 50);
