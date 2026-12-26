function attempt(f) { try { return f(); } catch (e) { return e.name + ": " + e.message; } }
function elements(m) {
  return [m.m11, m.m12, m.m13, m.m14, m.m21, m.m22, m.m23, m.m24,
          m.m31, m.m32, m.m33, m.m34, m.m41, m.m42, m.m43, m.m44].join(",");
}
function show(m) {
  return (m.is2D ? [m.a, m.b, m.c, m.d, m.e, m.f].join(",") : elements(m)) + "|" + m.is2D + "|" + m.isIdentity;
}
function entry(label, f) { log(label + ":" + attempt(function() { return show(f()); })); }
var six = [1.5, 2, 3, 4, 5.25, 6];
var sixteen = [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16];

// The interface objects.
log([typeof DOMMatrix, typeof DOMMatrixReadOnly, DOMMatrix.length, DOMMatrixReadOnly.length, DOMMatrix.name, DOMMatrixReadOnly.name].join(","));
log([Object.getPrototypeOf(DOMMatrix) === DOMMatrixReadOnly,
     Object.getPrototypeOf(DOMMatrix.prototype) === DOMMatrixReadOnly.prototype,
     Object.getPrototypeOf(DOMMatrixReadOnly) === Function.prototype,
     WebKitCSSMatrix === DOMMatrix, DOMMatrix.prototype.constructor === DOMMatrix].join(","));
var matrix = new DOMMatrix(), readOnly = new DOMMatrixReadOnly();
log([matrix instanceof DOMMatrix, matrix instanceof DOMMatrixReadOnly, readOnly instanceof DOMMatrix, readOnly instanceof DOMMatrixReadOnly,
     Object.prototype.toString.call(matrix), Object.prototype.toString.call(readOnly)].join(","));
log(["a", "m11", "is2D", "isIdentity"].map(function(name) {
  var own = Object.getOwnPropertyDescriptor(DOMMatrix.prototype, name), base = Object.getOwnPropertyDescriptor(DOMMatrixReadOnly.prototype, name);
  return name + "=" + (own ? typeof own.get + "/" + typeof own.set : "none") + "/" + (base ? typeof base.get + "/" + typeof base.set + "/" + base.enumerable + "/" + base.configurable : "none");
}).join(","));
log(["translate", "scale", "rotate", "multiply", "inverse", "toJSON", "toString", "translateSelf", "invertSelf", "setMatrixValue"].map(function(name) {
  return name + "=" + DOMMatrix.prototype.hasOwnProperty(name) + "/" + DOMMatrixReadOnly.prototype.hasOwnProperty(name) + "/" + (DOMMatrix.prototype[name] ? DOMMatrix.prototype[name].length : "-");
}).join(","));
log(["fromMatrix", "fromFloat32Array", "fromFloat64Array"].map(function(name) {
  return name + "=" + DOMMatrix.hasOwnProperty(name) + "/" + DOMMatrixReadOnly.hasOwnProperty(name) + "/" + DOMMatrix[name].length + "/" + (DOMMatrix[name] === DOMMatrixReadOnly[name]);
}).join(","));
log(attempt(function() { return DOMMatrix(); }));
log(attempt(function() { return DOMMatrixReadOnly(); }));

// The constructors.
entry("none", function() { return new DOMMatrix(); });
entry("undefined", function() { return new DOMMatrix(undefined); });
entry("six", function() { return new DOMMatrix(six); });
entry("sixteen", function() { return new DOMMatrix(sixteen); });
entry("sixteen-flat", function() { return new DOMMatrix([1, 2, 0, 0, 3, 4, 0, 0, 0, 0, 1, 0, 5, 6, 0, 1]); });
entry("readonly-six", function() { return new DOMMatrixReadOnly(six); });
entry("readonly-sixteen", function() { return new DOMMatrixReadOnly(sixteen); });
entry("strings", function() { return new DOMMatrix(["1", "2", " 3 ", true, null, "x"]); });
entry("non-finite", function() { return new DOMMatrix([NaN, Infinity, -Infinity, 1, 0, -0]); });
entry("typed", function() { return new DOMMatrix(new Float32Array([0.1, 0, 0, 0.3, 0.7, 0.9])); });
entry("identity-six", function() { return new DOMMatrix([1, 0, 0, 1, 0, 0]); });
entry("identity-sixteen", function() { return new DOMMatrix([1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1]); });
entry("empty", function() { return new DOMMatrix([]); });
entry("five", function() { return new DOMMatrix([1, 2, 3, 4, 5]); });
entry("seven", function() { return new DOMMatrixReadOnly([1, 2, 3, 4, 5, 6, 7]); });
entry("number", function() { return new DOMMatrix(5); });
entry("null", function() { return new DOMMatrix(null); });
entry("object", function() { return new DOMMatrix({}); });
entry("matrix", function() { return new DOMMatrix(new DOMMatrix(six)); });
entry("extra", function() { return new DOMMatrix(six, sixteen); });

// The attributes of DOMMatrix are settable, those of DOMMatrixReadOnly are not.
var settable = new DOMMatrix();
["a", "b", "c", "d", "e", "f"].forEach(function(name, i) { settable[name] = i + 2; });
entry("set-2d", function() { return settable; });
log([settable.m11, settable.m12, settable.m21, settable.m22, settable.m41, settable.m42].join(","));
settable.m11 = "7.5"; settable.m42 = NaN;
entry("set-aliases", function() { return settable; });
["m13", "m14", "m23", "m24", "m31", "m32", "m34", "m43"].forEach(function(name) {
  var zero = new DOMMatrix(); zero[name] = 0;
  var negative = new DOMMatrix(); negative[name] = -0;
  var one = new DOMMatrix(); one[name] = 1;
  var back = new DOMMatrix(); back[name] = 1; back[name] = 0;
  log(name + ":" + [zero.is2D, negative.is2D, one.is2D, back.is2D, back.isIdentity, one[name]].join(","));
});
["m33", "m44"].forEach(function(name) {
  var one = new DOMMatrix(); one[name] = 1;
  var two = new DOMMatrix(); two[name] = 2;
  var back = new DOMMatrix(); back[name] = 2; back[name] = 1;
  log(name + ":" + [one.is2D, two.is2D, back.is2D, back.isIdentity, two[name]].join(","));
});
var frozen = new DOMMatrixReadOnly(six);
frozen.a = 9; frozen.m42 = 9; frozen.is2D = false;
entry("readonly-set", function() { return frozen; });
// In strict code the assignment throws; the message is the script engine's.
log([function() { "use strict"; frozen.a = 9; }, function() { "use strict"; settable.is2D = false; }].map(function(f) {
  try { f(); return "set"; } catch (e) { return e.name; }
}).join(","));
log(attempt(function() { return Object.getOwnPropertyDescriptor(DOMMatrixReadOnly.prototype, "a").get.call({}); }));
log(attempt(function() { return Object.getOwnPropertyDescriptor(DOMMatrix.prototype, "a").set.call(frozen, 1); }));
log(attempt(function() { return DOMMatrixReadOnly.prototype.translate.call({}); }));

// fromMatrix and the dictionary rules.
entry("from-none", function() { return DOMMatrix.fromMatrix(); });
entry("from-undefined", function() { return DOMMatrix.fromMatrix(undefined); });
entry("from-null", function() { return DOMMatrix.fromMatrix(null); });
entry("from-empty", function() { return DOMMatrix.fromMatrix({}); });
entry("from-a", function() { return DOMMatrix.fromMatrix({a: 2, f: 7}); });
entry("from-m", function() { return DOMMatrix.fromMatrix({m11: 2, m12: 3, m21: 4, m22: 5, m41: 6, m42: 7}); });
entry("from-both", function() { return DOMMatrix.fromMatrix({a: 2, m11: 2, e: NaN, m41: NaN}); });
entry("from-mismatch", function() { return DOMMatrix.fromMatrix({a: 2, m11: 3}); });
entry("from-mismatch-zero", function() { return DOMMatrix.fromMatrix({b: 0, m12: -0}); });
entry("from-mismatch-nan", function() { return DOMMatrix.fromMatrix({f: NaN, m42: 0}); });
entry("from-3d", function() { return DOMMatrix.fromMatrix({m13: 2, m44: 3}); });
entry("from-is2d-false", function() { return DOMMatrix.fromMatrix({is2D: false}); });
entry("from-is2d-true", function() { return DOMMatrix.fromMatrix({is2D: true, a: 3}); });
entry("from-is2d-true-3d", function() { return DOMMatrix.fromMatrix({is2D: true, m13: 1}); });
entry("from-is2d-true-m33", function() { return DOMMatrix.fromMatrix({is2D: true, m33: 0}); });
entry("from-is2d-true-defaults", function() { return DOMMatrix.fromMatrix({is2D: true, m33: 1, m44: 1, m13: -0}); });
entry("from-strings", function() { return DOMMatrix.fromMatrix({a: "2", is2D: 0}); });
entry("from-matrix", function() { return DOMMatrix.fromMatrix(new DOMMatrix(six)); });
entry("from-matrix-3d", function() { return DOMMatrix.fromMatrix(new DOMMatrixReadOnly(sixteen)); });
entry("from-number", function() { return DOMMatrix.fromMatrix(5); });
entry("from-string", function() { return DOMMatrix.fromMatrix("matrix(1, 0, 0, 1, 0, 0)"); });
entry("from-array", function() { return DOMMatrix.fromMatrix(six); });
entry("readonly-from", function() { return DOMMatrixReadOnly.fromMatrix({a: 2}); });
log([DOMMatrix.fromMatrix() instanceof DOMMatrix, DOMMatrixReadOnly.fromMatrix() instanceof DOMMatrix,
     DOMMatrixReadOnly.fromMatrix() instanceof DOMMatrixReadOnly].join(","));
log(attempt(function() { return DOMMatrixReadOnly.fromMatrix({a: 2, m11: 3}); }));
log(attempt(function() { return DOMMatrixReadOnly.fromMatrix(5); }));
var order = [];
DOMMatrix.fromMatrix(new Proxy({}, {get: function(target, name) { if (typeof name == "string") order.push(name); return undefined; }}));
log(order.join(","));

// The typed array forms.
entry("f32-six", function() { return DOMMatrix.fromFloat32Array(new Float32Array([0.1, 0, 0, 0.3, 0.7, 0.9])); });
entry("f32-sixteen", function() { return DOMMatrix.fromFloat32Array(new Float32Array(sixteen)); });
entry("f64-six", function() { return DOMMatrix.fromFloat64Array(new Float64Array([0.1, 0, 0, 0.3, 0.7, 0.9])); });
entry("f64-sixteen", function() { return DOMMatrixReadOnly.fromFloat64Array(new Float64Array(sixteen)); });
entry("f32-five", function() { return DOMMatrix.fromFloat32Array(new Float32Array(5)); });
entry("f32-five-readonly", function() { return DOMMatrixReadOnly.fromFloat32Array(new Float32Array(5)); });
entry("f64-five", function() { return DOMMatrix.fromFloat64Array(new Float64Array(5)); });
entry("f64-five-readonly", function() { return DOMMatrixReadOnly.fromFloat64Array(new Float64Array(5)); });
entry("f32-array", function() { return DOMMatrix.fromFloat32Array(six); });
entry("f32-f64", function() { return DOMMatrix.fromFloat32Array(new Float64Array(6)); });
entry("f64-f32", function() { return DOMMatrix.fromFloat64Array(new Float32Array(6)); });
entry("f32-none", function() { return DOMMatrix.fromFloat32Array(); });
entry("f64-none", function() { return DOMMatrixReadOnly.fromFloat64Array(); });
var array32 = new DOMMatrix([0.1, 0, 0, 0.3, 0.7, 0.9]).toFloat32Array(), array64 = new DOMMatrix(sixteen).toFloat64Array();
log([Object.prototype.toString.call(array32), array32.length, Array.prototype.join.call(array32, ",")].join("|"));
log([Object.prototype.toString.call(array64), array64.length, Array.prototype.join.call(array64, ",")].join("|"));
log(Array.prototype.join.call(new DOMMatrixReadOnly(six).toFloat64Array(), ","));

// The stringifier and toJSON.
log(String(new DOMMatrix()));
log(String(new DOMMatrix(six)));
log(String(new DOMMatrixReadOnly(sixteen)));
log(new DOMMatrix([1e21, 1e-7, -0, 0.1, 1 / 3, 123456789.125]).toString());
log(attempt(function() { return String(new DOMMatrix([NaN, 0, 0, 1, 0, 0])); }));
log(attempt(function() { return new DOMMatrixReadOnly([1, 0, 0, 1, Infinity, 0]) + ""; }));
log(JSON.stringify(new DOMMatrix(six)));
log(JSON.stringify(new DOMMatrixReadOnly(sixteen)));
log(JSON.stringify(new DOMMatrix([NaN, 0, 0, 1, 0, 0]).toJSON()));
log(Object.keys(new DOMMatrix().toJSON()).join(","));

// A trailing undefined argument is not passed, another one is a string.
[[undefined, 5], [undefined, undefined], [undefined, null], ["scale(2)", 5], [six, 5]].forEach(function(args, i) {
  entry("arguments" + i, function() { return new DOMMatrix(args[0], args[1]); });
  entry("arguments-readonly" + i, function() { return new DOMMatrixReadOnly(args[0], args[1]); });
});

// An array is the sequence of its elements, whatever its @@iterator is.
function withIterator(iterator) { var array = six.slice(); array[Symbol.iterator] = iterator; return array; }
function* reversed() { yield* six.slice().reverse(); }
[null, undefined, reversed].forEach(function(iterator, i) {
  entry("array-iterator" + i, function() { return new DOMMatrix(withIterator(iterator)); });
  log(attempt(function() { return new Blob(withIterator(iterator)).size; }));
});
entry("object-iterator", function() { return new DOMMatrix({[Symbol.iterator]: reversed}); });
entry("array-hole", function() { return new DOMMatrix([1, 2, , 4, 5, 6]); });
entry("array-getter", function() { return new DOMMatrix(Object.defineProperty([1, 2, 3, 4, 5], 5, {get: function() { return 9; }})); });
entry("array-shrinks", function() { var array = [{valueOf: function() { array.length = 3; return 1; }}, 2, 3, 4, 5, 6]; return new DOMMatrix(array); });

// The order of the members. transformPoint needs DOMPoint, which louis14 does
// not have.
[DOMMatrixReadOnly.prototype, DOMMatrix.prototype, DOMMatrixReadOnly, DOMMatrix].forEach(function(object) {
  log(Object.keys(object).filter(function(name) { return name !== "transformPoint"; }).join(","));
});
