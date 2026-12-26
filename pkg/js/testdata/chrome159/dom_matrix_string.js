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
 "scale(calc(2%))", "scale(calc(50% + 50%))", "scale(calc(2%), 1)", "translate(calc(10%))", "scale3d(50%, 1, 2)",
 // A math function is a value of its type, of the tokens in it: a comment
 // is neither an operator nor the white space one needs.
 "matrix(calc(1 + 1), 0, 0, 1, 0, 0)", "rotate3d(calc(1), 0, 0, 90deg)", "scale(calc(1 + 1))", "scale(calc(NaN))", "scale(calc(1px / 1px))", "translate(calc(1px * 2 / 4))", "translate(calc(0))",
 "translate(-webkit-calc(1px + 2px))", "translate(min(1px, 2px), max(1px, 2px))", "translate(clamp(1px, 5px, 3px))", "translate(min(1em, 2px))", "translate(calc(1em - 1em))",
 "translate(calc(1/**/0px))", "translate(calc(1px/**/+/**/2px))", "translate(calc(1px /**/ + /**/ 2px))", "translate(calc(1px+ 2px))",
 // perspective()'s length is not negative, and a math function is clamped to that.
 "perspective(calc(-1px))", "perspective(0px)", "perspective(0)", "perspective(calc(1em))",
 // There is no element to substitute a var() or an env() for.
 "translate(var(--x, 1px))", "translate(env(x, 1px))", "translate(calc(var(--x) + 1px))",
 // A name and a unit may be written with escapes.
 "\\74ranslate(1px)", "translate(1\\70x)",
 // Zero needs no unit where an angle is expected.
 "rotate(0)", "rotate(-0.0)", "skew(0, 0)", "rotate3d(0, 0, 1, 0)", "rotate(0) scale(2)", "rotate(calc(0))",
 // Each function has its types of argument.
 "translate((1px))", "translate(,1px)", "matrix(1 0 0 1 0 0)", "matrix(50%, 0, 0, 1, 0, 0)", "translateZ(10%)", "translate3d(1px, 2px, 10%)", "perspective(10%)",
 "matrix(1e400, 0, 0, 1, 0, 0)",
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
