function describe(v) {
  if (v instanceof DOMException) return Object.getPrototypeOf(v).constructor.name + " " + v.name + "|" + v.message + "|" + v.code + " " + (v instanceof Error) + " " + Object.prototype.toString.call(v) + " keys " + Object.keys(v) + " extra " + v.extra;
  return Object.prototype.toString.call(v) + "{" + Object.keys(v) + "}";
}
var sent, count = 0;
addEventListener("message", function (e) {
  var d = e.data;
  if (Array.isArray(d)) log(++count + " " + (d[0] === d[1]) + " " + describe(d[0]) + ", cause " + describe(d[2].cause));
  else log(++count + " " + describe(d) + " " + (d === sent[count - 1]));
});
var extra = new DOMException("m", "NotFoundError"); extra.extra = 1;
// What an exception is, not what script says of it, is cloned.
var own = new DOMException("true message", "SyntaxError");
Object.defineProperty(own, "message", {value: "own"}); Object.defineProperty(own, "name", {value: "Own"});
var bare = new DOMException("bare", "AbortError"); Object.setPrototypeOf(bare, null);
class Sub extends DOMException { constructor() { super("sub", "DataError"); } }
var shared = new DOMException("shared", "TimeoutError");
sent = [new DOMException("not a child", "NotFoundError"), new DOMException(), new DOMException("m", "Custom"),
  extra, own, bare, new Sub(), Object.create(DOMException.prototype), [shared, shared, new Error("e", {cause: shared})]];
sent.forEach(v => postMessage(v, "*"));
