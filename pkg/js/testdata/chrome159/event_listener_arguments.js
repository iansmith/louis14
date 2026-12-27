// The arguments of addEventListener and removeEventListener: which are
// refused, and in what order they are converted.
var f = function () {};
["addEventListener", "removeEventListener"].forEach(function (method) {
  function call(what, args) {
    var result;
    try { result = String(document.body[method].apply(document.body, args)); } catch (e) { result = e.name + ": " + e.message; }
    log(method + " " + what + ": " + result);
  }
  function options(names) {
    var o = {};
    names.forEach(function (name) { Object.defineProperty(o, name, {get: function () { log(" " + name); }}); });
    return o;
  }
  var type = {toString: function () { log(" type"); return "x"; }};
  call("nothing", []);
  call("a type", ["x"]);
  call("a type that is not converted", [type]);
  call("a function", ["x", f]);
  call("null", ["x", null]);
  call("undefined", ["x", undefined]);
  call("an object", ["x", {}]);
  call("5", ["x", 5]);
  call("a string", ["x", "s"]);
  call("true", ["x", true]);
  call("a Symbol", ["x", Symbol("s")]);
  call("a Symbol for the type", [Symbol("s"), 5]);
  call("the order", [type, f, options(["passive", "once", "capture"])]);
  call("the order for null", [type, null, options(["passive", "once", "capture"])]);
  call("the order for 5", [type, 5, options(["capture"])]);
  call("a type that throws", [{toString: function () { throw new RangeError("no"); }}, 5]);
});
