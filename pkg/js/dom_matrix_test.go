package js

import "testing"

// DOMMatrixReadOnly and DOMMatrix as Chrome 159 has them (core/geometry/
// dom_matrix_read_only.{idl,cc} and dom_matrix.{idl,cc} @
// feb46ee808abee961e9321277b70b55697d3f8ad): the interface objects, the
// constructors from nothing, a sequence and a typed array, fromMatrix and
// its dictionary, the element attributes, is2D and isIdentity, toString and
// toJSON, each with the errors Chrome throws.
func TestDOMMatrix(t *testing.T) { runChrome159Scenario(t, "dom_matrix") }

// The methods: translate, scale, scale3d, scaleNonUniform, rotate,
// rotateFromVector, rotateAxisAngle, skewX, skewY, multiply, flipX, flipY
// and inverse, which leave the matrix alone and return a new DOMMatrix, and
// DOMMatrix's ...Self forms, preMultiplySelf and invertSelf, which change
// it and return it.
func TestDOMMatrixMethods(t *testing.T) { runChrome159Scenario(t, "dom_matrix_methods") }

// A matrix from a transform list: the constructors with a string and
// DOMMatrix's setMatrixValue (DOMMatrixReadOnly::SetMatrixValueFromString,
// dom_matrix_read_only.cc:456), with the lists Chrome refuses to parse and
// the ones whose values it cannot resolve at parse time.
func TestDOMMatrixFromString(t *testing.T) { runChrome159Scenario(t, "dom_matrix_string") }

// A known difference from Chrome: a length divided by a length is a number in
// Chrome 159, where this matrix is the identity. pkg/css does not port
// Blink's typed arithmetic (createArithmeticOperation's comment), so the
// string does not parse. When it does, move the string to the scenario above.
func TestDOMMatrixFromString_TypedArithmetic(t *testing.T) {
	got := runMarkupScript(t, New(), "", `
		try { log(new DOMMatrix("scale(calc(1px / 1px))").toString()); } catch (e) { log(e.name); }`)
	if want := "SyntaxError;"; got != want {
		t.Errorf("scale(calc(1px / 1px)) = %q, want %q; Chrome 159 has matrix(1, 0, 0, 1, 0, 0)", got, want)
	}
}

// perspective(none) is a value of the transform property and the identity:
// the one word a transform function takes. Chrome 159 cannot say so, its
// renderer crashes on new DOMMatrix("perspective(none)")
// (TransformBuilder::IsResolvableAtParseTime casts each argument to a
// CSSPrimitiveValue, core/css/resolver/transform_builder.cc:110 @
// feb46ee808abee961e9321277b70b55697d3f8ad, and the word is an identifier),
// so the scenario above leaves it out.
func TestDOMMatrixFromString_PerspectiveNone(t *testing.T) {
	got := runMarkupScript(t, New(), "", `
		var m = new DOMMatrix("perspective(none)");
		log(m.isIdentity + "," + m.is2D);`)
	if want := "true,false;"; got != want {
		t.Errorf("perspective(none) = %q, want %q", got, want)
	}
}
