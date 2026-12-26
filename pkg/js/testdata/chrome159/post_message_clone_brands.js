// What an object is made of decides how it is cloned: its prototype and its
// Symbol.toStringTag, which script can change, do not.
addEventListener("message", function (e) {
  var v = e.data.value, view = ArrayBuffer.isView(v) ? " " + v.constructor.name + " " + v.byteLength + " " + new Uint8Array(v.buffer, v.byteOffset)[0] : "";
  log(e.data.name + ": arrived as " + (Array.isArray(v) ? "array" : typeof v) + view + " {" + Object.keys(v).map(key => key + "=" + v[key]) + "}");
});
function attempt(name, make) {
  try { postMessage({name, value: make()}, "*"); } catch (e) { log(name + ": " + e.name + " " + e.message); }
}

// Plain objects that say they are something else.
for (const tag of ["Generator", "Symbol", "WeakMap", "WeakSet", "WeakRef", "Array Iterator", "My Iterator", "DataView", "Uint8Array", "Promise", "Window"])
  attempt("class with tag " + tag, () => { class C { constructor() { this.a = 1; } get [Symbol.toStringTag]() { return tag; } } return new C; });
attempt("own tag", () => ({a: 1, [Symbol.toStringTag]: "WeakMap"}));
var iteratorPrototype = Object.getPrototypeOf([][Symbol.iterator]());
var prototypes = {WeakMap: WeakMap.prototype, WeakSet: WeakSet.prototype, Symbol: Symbol.prototype, DataView: DataView.prototype, Map: Map.prototype,
  Date: Date.prototype, Promise: Promise.prototype, "array iterator": iteratorPrototype, generator: (function* () {}).prototype, MessageEvent: MessageEvent.prototype};
for (const name in prototypes) attempt("prototype of " + name, () => Object.defineProperty(Object.create(prototypes[name]), "a", {value: 1, enumerable: true}));

// Objects of kinds that are not cloned, and one that is.
var buffer = new Uint8Array([7, 8, 9]).buffer;
var kinds = {
  "WeakMap": () => new WeakMap,
  "WeakSet": () => new WeakSet,
  "Symbol object": () => Object(Symbol("x")),
  "generator": () => (function* () {})(),
  "array iterator": () => [][Symbol.iterator](),
  "map iterator": () => new Map().entries(),
  "set iterator": () => new Set().values(),
  "string iterator": () => ""[Symbol.iterator](),
  "regexp iterator": () => "a".matchAll(/a/g),
  "arguments": () => (function () { return arguments; })(1),
  "promise": () => Promise.resolve(),
  "message event": () => new MessageEvent("x"),
  "DataView": () => new DataView(buffer, 1),
};
for (const name in kinds) {
  attempt(name, kinds[name]);
  attempt(name + ", prototype null", () => Object.setPrototypeOf(kinds[name](), null));
  attempt(name + ", prototype Object", () => Object.setPrototypeOf(kinds[name](), Object.prototype));
  attempt(name + ", prototype of a class", () => Object.setPrototypeOf(kinds[name](), (class A {}).prototype));
  attempt(name + ", own tag", () => Object.defineProperty(kinds[name](), Symbol.toStringTag, {value: "Tag"}));
  attempt(name + ", prototype null, own tag", () => Object.defineProperty(Object.setPrototypeOf(kinds[name](), null), Symbol.toStringTag, {value: "Tag"}));
  attempt(name + ", own toString", () => Object.defineProperty(kinds[name](), "toString", {value: () => "mine"}));
}

// Other array buffer views.
attempt("DataView of a class", () => new (class D extends DataView { get [Symbol.toStringTag]() { return "D"; } })(buffer, 2));
attempt("Uint8Array, prototype null", () => Object.setPrototypeOf(new Uint8Array(buffer, 1), null));
var transferred = new ArrayBuffer(4), detached = {DataView: new DataView(transferred, 1), Uint8Array: new Uint8Array(transferred, 1)};
postMessage({name: "transfer", value: {}}, "*", [transferred]);
for (const name in detached) attempt(name + ", detached", () => detached[name]);

// Properties a getter changes before their turn.
class P { get b() { return "inherited getter"; } }
P.prototype.c = "inherited value";
attempt("properties deleted by a getter", () => Object.create(P.prototype, {
  a: {enumerable: true, get() { delete this.b; delete this.c; return 1; }},
  b: {enumerable: true, configurable: true, value: 2}, c: {enumerable: true, configurable: true, value: 3}, d: {enumerable: true, value: 4}}));
attempt("elements deleted by a getter", () => {
  var array = [0, 1, 2];
  Object.setPrototypeOf(array, Object.setPrototypeOf({1: "inherited"}, Array.prototype));
  return Object.defineProperty(array, 0, {get() { delete this[1]; return "zero"; }});
});
attempt("property made non-enumerable by a getter", () => ({get a() { Object.defineProperty(this, "b", {enumerable: false}); return 1; }, b: 2}));
attempt("property made a getter by a getter", () => ({get a() { Object.defineProperty(this, "b", {get: () => "got"}); return 1; }, b: 2}));

// The built-in prototypes with their tags taken away.
attempt("tags deleted", () => {
  for (const prototype of [DataView.prototype, WeakMap.prototype, Object.getPrototypeOf((function* () {}).prototype)]) delete prototype[Symbol.toStringTag];
  return {};
});
attempt("DataView, no tag", () => new DataView(buffer, 1));
attempt("WeakMap, no tag", () => new WeakMap);
attempt("generator, no tag", kinds.generator);
Object.defineProperty(DataView.prototype, Symbol.toStringTag, {value: "WeakMap"});
attempt("DataView, tag of a WeakMap", () => new DataView(buffer, 1));
