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
