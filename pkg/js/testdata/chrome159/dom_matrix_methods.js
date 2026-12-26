function attempt(f) { try { return f(); } catch (e) { return e.name + ": " + e.message; } }
function show(m) {
  var values = m.is2D ? [m.a, m.b, m.c, m.d, m.e, m.f] :
      [m.m11, m.m12, m.m13, m.m14, m.m21, m.m22, m.m23, m.m24, m.m31, m.m32, m.m33, m.m34, m.m41, m.m42, m.m43, m.m44];
  return values.join(",") + "|" + m.is2D;
}
// Each base is a matrix whose elements gfx::Transform keeps as doubles (a
// full matrix), and the identity, on which only one operation is done. The
// angles are ones whose sine, cosine and tangent Go's math package and the C
// library Chrome uses agree on.
var bases = {
  identity: function() { return new DOMMatrix(); },
  affine: function() { return new DOMMatrix([1.5, 2, 3, 5, 5.25, 6]); },
  solid: function() { return new DOMMatrix([1, 0.5, 0, 0, -0.25, 2, 0.125, 0, 0, 0, 4, 0.5, 1, 2, 3, 1]); },
};
function label(argument) {
  if (argument instanceof DOMMatrixReadOnly) return "[" + show(argument) + "]";
  return argument && typeof argument == "object" ? JSON.stringify(argument) : String(argument);
}
// table logs method(arguments) on each base (or each of baseNames), for the method of
// DOMMatrixReadOnly and for its ...Self form, which must return the matrix
// it changed.
function table(method, self, argumentLists, baseNames) {
  argumentLists.forEach(function(args) {
    log(method + "(" + args.map(label).join(",") + ")=" + (baseNames || Object.keys(bases)).map(function(name) {
      return attempt(function() {
        var readOnly = bases[name](), before = show(readOnly);
        var result = readOnly[method].apply(readOnly, args);
        var text = show(result);
        if (!(result instanceof DOMMatrix) || result === readOnly || show(readOnly) != before) text += "!readonly";
        if (self) {
          var changed = bases[name](), returned = changed[self].apply(changed, args);
          if (returned !== changed) text += "!self-return";
          if (show(changed) != text) text += "!self=" + show(changed);
        }
        return text;
      });
    }).join(" "));
  });
}
table("translate", "translateSelf", [[], [10], [10, 20], [10, 20, 30], [0.1, 0.2], [0, 0, 0], [0, 0, -0], ["3", null], [0, 0, NaN], [1, 2, 3, 4]]);
// A value that is not finite spreads through a full matrix.
var full = ["affine", "solid"];
table("translate", "translateSelf", [[NaN], [1e40, 0]], full);
table("scale", "scaleSelf", [[], [2], [2, 3], [2, 3, 4], [2, 3, 1, 10, 20], [2, 3, 4, 5, 6, 7],
                              [1], [1, 1, 1, 5, 6, 7], [1, 1, 1, 5, 6], [1, 1, 2], [0.5, 0.25], [0], [-1, 1], [2, 3, 1, 0, 0, 5]]);
table("scale", "scaleSelf", [[2, undefined, 1, 10, 20], [2, undefined, undefined, 10], [NaN]], full);
table("scaleNonUniform", null, [[], [2], [2, 3], [1, 1], [0.5, 0.25]]);
table("scale3d", "scale3dSelf", [[], [2], [2, 10, 20, 30], [1], [1, 0, 0, 5], [0.5, 4, 8]]);
table("rotate", "rotateSelf", [[], [30], [0], [90], [180], [360], [-45], [20, 30], [20, 30, 15], [0, 0, 30], [30, 0, 0], [0, 30], [30, undefined], [30, undefined, undefined],
                                [undefined, 30], [0, 0, 0], [30, 0], [NaN]]);
table("rotateFromVector", "rotateFromVectorSelf", [[], [1, 1], [0, 0], [0, 1], [-1, 0], [3, -4], [1]]);
table("rotateAxisAngle", "rotateAxisAngleSelf", [[], [0, 0, 1, 30], [1, 0, 0, 30], [0, 1, 0, 30], [0, 0, 0, 45], [0, 0, 2, 90], [0, 0, 1], [0, 0, 1, 0], [1, 0, 0, 0]]);
// An axis that is none of x, y and z, on the bases whose products with it are exact.
table("rotateAxisAngle", "rotateAxisAngleSelf", [[1, 1, 0, 90], [0, 3, 4, 90]], ["identity", "solid"]);
table("skewX", "skewXSelf", [[], [30], [15], [-20], [0]]);
table("skewY", "skewYSelf", [[], [30], [15], [-20], [0]]);
table("multiply", "multiplySelf", [[], [{}], [{a: 2, e: 0.5}], [{m13: 1}], [{is2D: false}], [new DOMMatrix([2, 0, 0, 3, 0.1, 7])], [new DOMMatrixReadOnly([1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0.25, 4, 5, 6, 1])],
                                   [{a: 1, m11: 2}], [5], [null], [undefined]]);
table("flipX", null, [[]]);
table("flipY", null, [[]]);
table("inverse", "invertSelf", [[]]);
function preMultiply(base, other) { var m = bases[base](); var returned = m.preMultiplySelf(other); return show(m) + (returned === m ? "" : "!self-return"); }
log("preMultiplySelf=" + [["affine", {a: 2, e: 0.5}], ["affine", new DOMMatrix([1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0.25, 4, 5, 6, 1])], ["solid", {a: 2, e: 0.5}], ["identity", new DOMMatrix([2, 0, 0, 3, 0.1, 7])],
                           ["affine", undefined], ["affine", {a: 1, m11: 2}], ["affine", 5]].map(function(c) {
  return attempt(function() { return preMultiply(c[0], c[1]); });
}).join(" "));
// A singular matrix inverts to NaN and is not 2D any more.
log("singular=" + [[0, 0, 0, 0, 0, 0], [1, 2, 2, 4, 0, 0], [1, 0, 0, 1, NaN, 0], [1, 0, 0, 1e-200, 0, 0], [1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1]].map(function(values) {
  var m = new DOMMatrix(values), inverse = m.inverse();
  m.invertSelf();
  return show(inverse) + "/" + show(m) + "/" + inverse.isIdentity;
}).join(" "));
log("singular-identity=" + show(new DOMMatrix().scale(0).inverse()) + " " + show(new DOMMatrix().inverse()) + " " + show(new DOMMatrix().translate(8, -2).inverse()));
// is2D never comes back.
var sticky = new DOMMatrix([1.5, 2, 3, 5, 5.25, 6]);
sticky.rotateSelf(0, 30).rotateSelf(0, -30);
log("sticky=" + show(sticky) + " " + show(sticky.translate(1, 2)) + " " + show(sticky.inverse()) + " " + show(new DOMMatrix().translate(0, 0, 5).translate(0, 0, -5)));
// The methods of DOMMatrixReadOnly make a DOMMatrix.
var readOnly = new DOMMatrixReadOnly([1.5, 2, 3, 5, 5.25, 6]);
log(["translate", "scale", "scaleNonUniform", "scale3d", "rotate", "rotateFromVector", "rotateAxisAngle", "skewX", "skewY", "multiply", "flipX", "flipY", "inverse"].map(function(name) {
  var result = readOnly[name]();
  return name + "=" + (result instanceof DOMMatrix) + "/" + (Object.getPrototypeOf(result) === DOMMatrix.prototype) + "/" + (name + "Self" in readOnly);
}).join(","));
log(show(readOnly));
// A symbol and a BigInt are not converted to a number: what was being
// converted leads the message, in every way a matrix takes a number.
[["symbol", Symbol()], ["bigint", BigInt(1)]].forEach(function(c) {
  var name = c[0], value = c[1];
  var matrix = new DOMMatrix();
  ["translate", "scale", "scale3d", "rotate", "rotateFromVector", "rotateAxisAngle", "skewX", "skewY",
   "translateSelf", "scaleSelf", "scale3dSelf", "rotateSelf", "rotateFromVectorSelf", "rotateAxisAngleSelf", "skewXSelf", "skewYSelf"].forEach(function(method) {
    log(name + "-" + method + "=" + attempt(function() { return matrix[method](value); }));
  });
  log(name + "-second=" + attempt(function() { return matrix.scale(1, value); }) + " " + attempt(function() { return matrix.rotate(1, value); }) + " " +
      attempt(function() { return matrix.rotate(1, 2, value); }) + " " + attempt(function() { return matrix.scaleNonUniform(1, value); }));
  log(name + "-sequence=" + attempt(function() { return new DOMMatrix([value, 0, 0, 1, 0, 0]); }) + " " + attempt(function() { return new DOMMatrixReadOnly([value, 0, 0, 1, 0, 0]); }));
  log(name + "-member=" + attempt(function() { return DOMMatrix.fromMatrix({a: value}); }) + " " + attempt(function() { return DOMMatrixReadOnly.fromMatrix({m13: value}); }) + " " +
      attempt(function() { return matrix.multiply({m11: value}); }) + " " + attempt(function() { return matrix.multiplySelf({m33: value}); }));
  log(name + "-attribute=" + attempt(function() { return matrix.a = value; }) + " " + attempt(function() { return matrix.m13 = value; }));
});
// So is one an object's valueOf returns; what valueOf throws is not changed.
[function() { return Symbol(); }, function() { return BigInt(1); }, function() { throw new RangeError("mine"); }, function() { throw new TypeError("mine"); }].forEach(function(valueOf, i) {
  log("valueOf" + i + "=" + attempt(function() { return new DOMMatrix().translate({valueOf: valueOf}); }));
});
