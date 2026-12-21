package geometry

import (
	"image"
	"math"
)

// ToEnclosingRect is the smallest pixel rect that contains r:
// gfx::ToEnclosingRect (ui/gfx/geometry/rect_conversions.cc:31 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A rect of negative size gives
// an empty one.
func ToEnclosingRect(r RectF) image.Rectangle {
	return image.Rectangle{
		Min: image.Pt(int(math.Floor(r.X())), int(math.Floor(r.Y()))),
		Max: image.Pt(int(math.Ceil(r.Right())), int(math.Ceil(r.Bottom()))),
	}
}
