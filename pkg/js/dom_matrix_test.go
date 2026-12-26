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
