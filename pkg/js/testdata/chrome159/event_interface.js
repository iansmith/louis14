// Event, CustomEvent and MessageEvent as interfaces: what script constructs,
// and what the members of an event that is not being dispatched do.
function attempt(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
function describe(e) {
  return [e.type, e.target, e.srcElement, e.currentTarget, e.eventPhase, e.bubbles, e.cancelable, e.composed, e.defaultPrevented,
    e.returnValue, e.cancelBubble, e.isTrusted, e.composedPath().length].join("|");
}
[Event, CustomEvent, MessageEvent].forEach(function (I) {
  log("# " + I.name);
  log([typeof I, I.length, I.prototype.constructor === I, Object.getPrototypeOf(I) === (I === Event ? Function.prototype : Event),
    Object.getPrototypeOf(I.prototype) === (I === Event ? Object.prototype : Event.prototype), Object.prototype.toString.call(I.prototype)].join(" "));
  log(describe(new I("x")));
  log(describe(new I("x", undefined)));
  log(describe(new I("x", null)));
  log(describe(new I("x", {bubbles: true, cancelable: true, composed: true})));
  log(describe(new I("x", {bubbles: 1, cancelable: "", composed: {}})));
  log(describe(new I(null)));
  log(attempt(() => new I));
  log(attempt(() => I("x")));
  log(attempt(() => new I("x", 5)));
  log(attempt(() => new I(Symbol()).type));
  log(attempt(() => { new I({toString() { throw new RangeError("mine"); }}); }));
  var read = [], members = {};
  ["bubbles", "cancelable", "composed", "detail", "data", "origin", "lastEventId", "source", "ports", "userActivation"].forEach(function (name) {
    Object.defineProperty(members, name, {get() { read.push(name); }});
  });
  new I("x", members);
  log("reads " + read);
  var e = new I("x");
  log("own " + Object.getOwnPropertyNames(e) + " " + (e instanceof Event) + " " + (e instanceof I) + " " + e);
  var d = Object.getOwnPropertyDescriptor(e, "isTrusted");
  log(["isTrusted", typeof d.get, d.set, d.enumerable, d.configurable, d.get.name, d.get === Object.getOwnPropertyDescriptor(new I("y"), "isTrusted").get].join(" "));
  log(attempt(() => { "use strict"; e.isTrusted = true; return e.isTrusted; }));
  class Sub extends I {
    constructor(type, init) { super(type, init); this.own = 1; }
    get twice() { return this.type + this.type; }
  }
  var s = new Sub("s", {bubbles: true});
  log([s.twice, s.own, s.bubbles, s instanceof Sub, s instanceof I, s.constructor.name].join(" "));
});
log("# the constants");
["NONE", "CAPTURING_PHASE", "AT_TARGET", "BUBBLING_PHASE"].forEach(function (name) {
  log([name, Event[name], Event.prototype[name], new Event("x")[name], CustomEvent[name]].join(" "));
});
log("# the members of the prototypes");
[Event, CustomEvent].forEach(function (I) {
  Object.getOwnPropertyNames(I.prototype).sort().forEach(function (name) {
    var d = Object.getOwnPropertyDescriptor(I.prototype, name);
    log([name, typeof d.value, d.value && d.value.length, typeof d.get, typeof d.set, d.enumerable, d.configurable, d.writable].join(" "));
  });
});
log("# cancelling");
var e = new Event("x", {cancelable: true});
e.preventDefault(); log(describe(e));
e.returnValue = true; log(describe(e));
e = new Event("x", {cancelable: true});
e.returnValue = false; log(describe(e));
e = new Event("x");
e.returnValue = false; log(describe(e));
e.preventDefault(); log(describe(e));
log("# propagation");
e = new Event("x");
e.cancelBubble = false; log(e.cancelBubble);
e.cancelBubble = true; log(e.cancelBubble);
e.cancelBubble = false; log(e.cancelBubble);
e = new Event("x"); e.stopPropagation(); log(e.cancelBubble);
e = new Event("x"); e.stopImmediatePropagation(); log(e.cancelBubble);
log("# initEvent");
e = new Event("x", {bubbles: true, cancelable: true, composed: true});
e.preventDefault(); e.stopPropagation();
log(attempt(() => e.initEvent("y"))); log(describe(e));
log(attempt(() => e.initEvent("z", true, true))); log(describe(e));
log(attempt(() => e.initEvent()));
log(attempt(() => e.initEvent("", 1, null))); log(describe(e));
log("# detail");
var object = {}, symbol = Symbol("s"), f = function () {};
[object, symbol, f, 5, -0, "s", null, undefined, true, window, document, document.body, e, NaN].forEach(function (value, i) {
  log(i + " " + Object.is(new CustomEvent("x", {detail: value}).detail, value));
});
log(new CustomEvent("x").detail + " " + new CustomEvent("x", {}).detail + " " + new CustomEvent("x", {detail: undefined}).detail);
e = new CustomEvent("x", {detail: 1});
e.initCustomEvent("y", true, true, object); log(describe(e) + " " + (e.detail === object));
e.initCustomEvent("z"); log(describe(e) + " " + e.detail);
e.initCustomEvent("z", false, false, undefined); log(e.detail);
log(attempt(() => e.initCustomEvent()));
log("# timeStamp");
var before = performance.now(); e = new Event("x"); var after = performance.now();
log(typeof e.timeStamp + " " + (Math.abs(e.timeStamp - before) < 1000) + " " + (e.timeStamp - after < 1000));
log("# MessageEvent");
var ports = [];
e = new MessageEvent("x", {ports: ports, data: object});
log([e.data === object, e.ports === e.ports, e.ports === ports, Object.isFrozen(e.ports), e.ports.length].join(" "));
[{ports: 5}, {ports: [5]}, {ports: [{}]}, {ports: [window]}, {userActivation: 5}, {userActivation: {}}, {origin: Symbol()}, {lastEventId: Symbol()}].forEach(function (init, i) {
  log(i + " " + attempt(() => new MessageEvent("x", init).ports.length));
});
log(new MessageEvent("x", {origin: "\ud800", lastEventId: "\ud800"}).lastEventId.length);
e.initMessageEvent("y", true, true, symbol, "o", "id", window, []);
log(describe(e) + " " + [e.data === symbol, e.origin, e.lastEventId, e.source === window, e.ports.length].join(" "));
e.initMessageEvent("z", false, false, 1, "o", "id", document.body);
log(describe(e) + " " + [e.data, e.source === document.body].join(" "));
e.initMessageEvent("z");
log(describe(e) + " " + [e.data, e.origin, e.lastEventId, e.source, e.ports.length].join(" "));
log(attempt(() => e.initMessageEvent()));
log(attempt(() => e.initMessageEvent("z", false, false, 1, "", "", 5)));
log(MessageEvent.prototype.initMessageEvent.length);
log("# clones");
[Event, CustomEvent, MessageEvent].forEach(function (I) {
  log(attempt(() => { postMessage(new I("x"), "*"); }));
});
log("# createEvent");
["Event", "event", "EVENTS", "HTMLEvents", "htmlevents", "SVGEvents", "CustomEvent", "customevent", "MessageEvent"].forEach(function (name) {
  var e = document.createEvent(name);
  log(name + " " + Object.prototype.toString.call(e) + " " + describe(e));
});
["", "nothing", "Event ", "customevents", "ProgressEvent", "PopStateEvent"].forEach(function (name) {
  log(name + " " + attempt(() => document.createEvent(name)));
});
log(attempt(() => document.createEvent()));
log("# another this");
[undefined, {}, Object.create(new Event("x")), Event.prototype].forEach(function (value) {
  log(attempt(() => Event.prototype.preventDefault.call(value)));
  log(attempt(() => Object.getOwnPropertyDescriptor(Event.prototype, "type").get.call(value)));
});
log(attempt(() => CustomEvent.prototype.initCustomEvent.call(new Event("x"), "y")));
log(attempt(() => Event.prototype.initEvent.call(new CustomEvent("x"), "y")));
