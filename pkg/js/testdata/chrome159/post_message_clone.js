function describe(v) {
  var tag = Object.prototype.toString.call(v);
  if (v === null || typeof v != "object") return typeof v + ":" + (Object.is(v, -0) ? "-0" : String(v));
  if (tag == "[object Map]") return "Map{" + [...v].map(e => describe(e[0]) + "=>" + describe(e[1])) + "} keys " + Object.keys(v);
  if (tag == "[object Set]") return "Set{" + [...v].map(describe) + "}";
  if (tag == "[object Date]") return "Date " + v.getTime();
  if (tag == "[object RegExp]") return "RegExp " + v + " lastIndex " + v.lastIndex;
  if (v instanceof Error) return v.constructor.name + " " + v.name + ", " + v.message + ", keys " + Object.keys(v) + ", cause " + ("cause" in v ? describe(v.cause) : "none");
  if (tag == "[object ArrayBuffer]") return "ArrayBuffer " + [...new Uint8Array(v)];
  if (ArrayBuffer.isView(v)) return v.constructor.name + "@" + v.byteOffset + "/" + v.byteLength + "/" + v.buffer.byteLength;
  if (/Number|String|Boolean|BigInt/.test(tag)) return tag + v;
  if (Array.isArray(v)) return "Array(" + v.length + ")[" + Object.keys(v).map(k => k + ":" + describe(v[k])) + "]";
  return (Object.getPrototypeOf(v) === Object.prototype ? "plain" : "other") + tag + "{" + Object.keys(v).map(k => k + ":" + describe(v[k])) + "}";
}
var count = 0;
addEventListener("message", function (e) {
  var d = e.data;
  count++;
  if (d && d.cycle) log(count + " cycle " + (d.self === d) + " " + (d.array[0] === d) + " shared " + (d.one === d.two));
  else if (typeof d == "string" && d.length == 3) return;
  else log(count + " " + describe(d) + " " + (e.data === d));
});
var holes = [1, , 3]; holes.x = "y";
var typeError = new TypeError("message", {cause: 5}); typeError.extra = 1;
var named = new Error("m"); named.name = "Weird";
var regExp = /a+/gi; regExp.lastIndex = 3;
var inheriting = Object.create({p: 1}); inheriting.own = 2;
Object.defineProperty(inheriting, "hidden", {value: 1, enumerable: false}); inheriting[Symbol("s")] = 1;
class Foo { constructor() { this.x = 1 } get y() { return 2 } }
var cyclic = {cycle: 1}; cyclic.self = cyclic; cyclic.array = [cyclic]; cyclic.one = cyclic.two = {};
var map = new Map([[1, {a: 1}], ["k", new Set([1, "b"])]]); map.expando = 1;
for (const value of [undefined, null, true, -0, NaN, 1.5, "text", 10n, [1, "a", [2]], holes, {a: 1, b: {c: null, d: undefined}},
  {get g() { return 7 }}, new Date(5), new Date(NaN), regExp, map, new Set([1]), new Number(3), new String("st"),
  new Boolean(false), Object(3n), inheriting, new Foo, typeError, named, new Uint8Array([1, 2, 3]).buffer,
  new Uint8Array([1, 2, 3, 4]).subarray(1, 3), new Float64Array([1, 2]), new DataView(new ArrayBuffer(4), 1), cyclic])
  postMessage(value, "*");
// The message is what the value was when it was posted.
var changed = {a: 1}; postMessage(changed, "*"); changed.a = 2;
var order = []; postMessage({get b() { order.push("b"); return 1 }, get a() { order.push("a"); return 2 }}, "*"); log("read " + order);
var growing = {get a() { delete growing.b; return 1 }, b: 2, c: 3}; postMessage(growing, "*");
postMessage("s\ud800x", "*");
addEventListener("message", e => { if (e.data.length == 3 && typeof e.data == "string") log("lone surrogate " + e.data.charCodeAt(1).toString(16)); });
