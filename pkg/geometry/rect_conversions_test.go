package geometry

import (
	"image"
	"testing"
)

// gfx::ToEnclosingRect (ui/gfx/geometry/rect_conversions.cc:31-40 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the floor of the near edges and
// the ceiling of the far ones, and an empty dimension stays empty wherever
// it is.
func TestToEnclosingRect(t *testing.T) {
	for _, tc := range []struct {
		r    RectF
		want image.Rectangle
	}{
		{NewRectF(10, 20, 30, 40), image.Rect(10, 20, 40, 60)},
		{NewRectF(10.5, 20.25, 30, 40), image.Rect(10, 20, 41, 61)},
		{NewRectF(-0.5, -0.5, 1, 1), image.Rect(-1, -1, 1, 1)},
		{NewRectF(10.5, 20.5, 30, 0), image.Rect(10, 20, 41, 20)},
		{NewRectF(10.5, 20.5, 0, 40), image.Rect(10, 20, 10, 61)},
	} {
		if got := ToEnclosingRect(tc.r); got != tc.want {
			t.Errorf("ToEnclosingRect(%v) = %v, want %v", tc.r, got, tc.want)
		}
	}
}
