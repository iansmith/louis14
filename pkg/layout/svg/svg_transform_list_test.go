package svg

import (
	"testing"

	"louis14/pkg/geometry"
)

// Every Blink reference in this file is
// third_party/blink/renderer/core/svg/svg_transform_list.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// SVGTransformList::SetValueAsString (:426-440) keeps one SVGTransform per
// function, each with its SVGTransformType, its angle (rotate, skewX and
// skewY only) and its own matrix (TransformDataFromValues, :159-185).
func TestParseSVGTransformList_Items(t *testing.T) {
	list := ParseSVGTransformList("translate(10 20) scale(2), rotate(90, 5, 5) skewX(30) skewY(-15) matrix(1 2 3 4 5 6)")
	want := []SVGTransform{
		{Type: SVGTransformTranslate, Matrix: geometry.Translate(10, 20)},
		{Type: SVGTransformScale, Matrix: geometry.Scale(2, 2)},
		{Type: SVGTransformRotate, Angle: 90, Matrix: geometry.Translate(5, 5).Compose(geometry.Rotate(90)).Compose(geometry.Translate(-5, -5))},
		{Type: SVGTransformSkewX, Angle: 30, Matrix: geometry.SkewX(30)},
		{Type: SVGTransformSkewY, Angle: -15, Matrix: geometry.SkewY(-15)},
		{Type: SVGTransformMatrix, Matrix: geometry.NewAffineTransform(1, 2, 3, 4, 5, 6)},
	}
	if len(list) != len(want) {
		t.Fatalf("length = %d, want %d", len(list), len(want))
	}
	for i, w := range want {
		got := list[i]
		if got.Type != w.Type || got.Angle != w.Angle || !nearAffine(got.Matrix, w.Matrix) {
			t.Errorf("item %d = %+v, want %+v", i, got, w)
		}
	}
}

// SVGTransformList::SetValueAsString (:426-440) clears the list when the
// value does not parse, and an empty value is the empty list. The matrix
// the element paints with is the same list's, so it is the identity then.
func TestParseSVGTransformList_ErrorClears(t *testing.T) {
	for _, in := range []string{"", "   ", "translate(10) bogus(1)", "translate(10) rotate(1, 2)", "scale(2", "translate"} {
		if list := ParseSVGTransformList(in); len(list) != 0 {
			t.Errorf("ParseSVGTransformList(%q) has %d items, want 0", in, len(list))
		}
		if got := ParseSVGTransform(in); !got.IsIdentity() {
			t.Errorf("ParseSVGTransform(%q) = %+v, want identity", in, got)
		}
	}
}

// SVGTransformList::Concatenate (:215-220) multiplies the items' matrices in order.
func TestSVGTransformList_Concatenate(t *testing.T) {
	const in = "translate(10 20) scale(2) rotate(45)"
	if got, want := ParseSVGTransformList(in).Concatenate(), ParseSVGTransform(in); !nearAffine(got, want) {
		t.Errorf("Concatenate() = %+v, want %+v", got, want)
	}
	if got := SVGTransformList(nil).Concatenate(); !got.IsIdentity() {
		t.Errorf("empty Concatenate() = %+v, want identity", got)
	}
}
