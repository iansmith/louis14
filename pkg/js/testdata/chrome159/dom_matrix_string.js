function attempt(f) { try { return f(); } catch (e) { return e.name + ": " + e.message; } }
function show(m) {
  var values = m.is2D ? [m.a, m.b, m.c, m.d, m.e, m.f] :
      [m.m11, m.m12, m.m13, m.m14, m.m21, m.m22, m.m23, m.m24, m.m31, m.m32, m.m33, m.m34, m.m41, m.m42, m.m43, m.m44];
  return values.join(",") + "|" + m.is2D;
}
["", " ", "none", "NONE", " none ",
 "matrix(1, 2, 3, 4, 5, 6)", "matrix(1.5,2,3,4,5.25,6)", "MATRIX(1, 0, 0, 1, 0, 0)",
 "matrix3d(1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16)", "matrix3d(1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1)",
 "translate(10px, 20px)", "translate(10px)", "translate(0.1px, 0.2px)", "translateX(5px) translateY(7px)", "translate(0px)", "translate(0)", "translate(0, 0)",
 "translate(1in)", "translate(1cm, 1mm)", "translate(1pt, 1pc)", "translate(1q)", "translate(calc(1px + 2px))", "translate(calc(1px * 3), -2px)",
 "scale(2)", "scale(2, 3)", "scaleX(2) scaleY(0.5)", "scale(50%)", "scale(0.5) translate(30px, 40px)",
 "rotate(30deg)", "rotate(0.5turn)", "rotate(1rad)", "rotate(100grad)", "rotate(90deg)", "rotateZ(30deg)",
 "skew(10deg, 20deg)", "skew(10deg)", "skewX(15deg)", "skewY(15deg)",
 "translate3d(1px, 2px, 3px)", "translate3d(1px, 2px, 0px)", "translateZ(0px)", "translateZ(5px)", "rotateX(30deg)", "rotateY(30deg)", "rotate3d(0, 0, 1, 30deg)", "rotate3d(1, 1, 0, 45deg)",
 "scale3d(1, 1, 1)", "scale3d(2, 3, 4)", "scaleZ(2)", "perspective(100px)",
 "translate(10px, 20px) rotate(30deg) scale(2)", "rotate(30deg) translate(10px, 20px)", " translate(10px)  scale(2) ",
 "bogus", "translate(10)", "translate(10px) bogus(1)", "inherit", "initial", "unset", "revert", "translate(1em)", "translate(1rem)", "translate(1ex)", "translate(1vw)",
 "translate(1ch)", "translate(10%)", "translate(10px, 10%)", "translate(calc(10% + 1px))", "translate(calc(1em + 1px))", "translate(10px", "translate(10px) x", "translate(10px) !important", "var(--x)", "rotate(30)", "matrix(1, 2, 3)",
 "translate(10px,)", "translate(10px, 20px, 30px)", "scale()", "rotate(30deg, 40deg)", "matrix(1px, 0, 0, 1, 0, 0)", "translate(10px) , scale(2)", "translate(10px)scale(2)",
 "translateX(10px, 20px)", "translate3d(1px, 2px)", "perspective(-1px)", "skew(1)", "scale(2px)", "matrix3d(1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0)",
 // An argument is a CSS number, with a unit CSS has: not everything a
 // general float parser reads, and not a word, a string or a block.
 "matrix(nan, 0, 0, 1, 0, 0)", "matrix(Infinity, 0, 0, 1, 0, 0)", "matrix(inf, 0, 0, 1, 0, 0)", "matrix(-inf, 0, 0, 1, 0, 0)", "matrix(+inf, 0, 0, 1, 0, 0)",
 "scale(nan)", "scale(NaN)", "rotate3d(nan, 0, 1, 10deg)", "matrix(1., 0, 0, 1, 0, 0)", "matrix(1_0, 0, 0, 1, 0, 0)", "matrix(0x10, 0, 0, 1, 0, 0)", "scale(0x1p3)",
 "translate(infpx)", "translate(1_0px)", "translate(1px, 1zz)", "translate(calc(1zz + 1px))", "rotate(nandeg)", "scale(none)", "scale('2')", "scale((2))", "scale(2 3)", "scale(2,)",
 "scale(+2)", "scale(.5)", "scale(1e2)", "translate(1PX)", "translate(1Q)", "SCALE(2)",
 // none is perspective()'s word alone, and nothing follows it there.
 "translate(none)", "rotate(none)", "translateX(none)", "matrix(none, 0, 0, 1, 0, 0)", "skew(none)", "translate3d(0px, 0px, none)", "rotate3d(none, 0, 1, 10deg)",
 "perspective(none, 1px)", "perspective(none none)",
 // A comment may stand between any two tokens, and ends the one before it.
 "translate(/*)*/10px)", "translate(/* x */ 10px)", "translate(10px /* x */, 2px)", "scale(2) /* x */ scale(3)", "scale(2)/**/scale(3)", "scale(1/**/0)", "/* x */ scale(2)",
 "scale(2) /* x", "/**/none/**/",
 // A percentage in a math function is not a number, in scale() too.
 "scale(calc(2%))", "scale(calc(50% + 50%))",
].forEach(function(text) {
  log(JSON.stringify(text) + "=" + attempt(function() { return show(new DOMMatrix(text)); }));
});
log(attempt(function() { return show(new DOMMatrixReadOnly("translate(10px, 20px)")); }));
log(attempt(function() { return show(new DOMMatrixReadOnly("bogus")); }));
// setMatrixValue replaces the matrix and returns it.
var m = new DOMMatrix([1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1]);
log((m.setMatrixValue("translate(10px, 20px)") === m) + "," + show(m));
log(show(m.setMatrixValue("rotateX(90deg)")) + "," + show(m.setMatrixValue("")) + "," + show(m.setMatrixValue("none")));
m.setMatrixValue("scale(3)");
log(attempt(function() { return show(m.setMatrixValue("bogus")); }) + "," + show(m));
log(attempt(function() { return show(m.setMatrixValue("translate(1em)")); }));
log(attempt(function() { return show(m.setMatrixValue("translate(10%)")); }));
log(attempt(function() { return show(m.setMatrixValue()); }));
log(attempt(function() { return show(m.setMatrixValue(null)); }) + "," + attempt(function() { return show(m.setMatrixValue(undefined)); }));
