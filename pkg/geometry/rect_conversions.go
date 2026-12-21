package geometry

import (
	"image"
	"math"
)

// ToEnclosingRect is the smallest pixel rect that contains r:
// gfx::ToEnclosingRect (ui/gfx/geometry/rect_conversions.cc:31-40 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An empty dimension stays
// empty, and a rect of negative size gives an empty one.
func ToEnclosingRect(r RectF) image.Rectangle {
	left, top := int(math.Floor(r.X())), int(math.Floor(r.Y()))
	right, bottom := left, top
	if r.Width() != 0 {
		right = int(math.Ceil(r.Right()))
	}
	if r.Height() != 0 {
		bottom = int(math.Ceil(r.Bottom()))
	}
	return image.Rectangle{Min: image.Pt(left, top), Max: image.Pt(right, bottom)}
}
