package render_test

import (
	"bytes"
	"testing"
)

// A border-image-outset given as a number multiplies the computed border
// width, which is whole pixels, so a 2.5px border paints as a 2px one does
// (ComputedStyle::ImageOutsets, core/style/computed_style.cc:2665-2673 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestBorderImageOutset_FractionalBorderWidth(t *testing.T) {
	paint := func(width string) []uint8 {
		return renderAA(t, `<div style="margin:20px;width:40px;height:40px;border:`+width+` solid red;`+
			`border-image:linear-gradient(blue,blue) 1;border-image-outset:2"></div>`).Pix
	}
	if !bytes.Equal(paint("2.5px"), paint("2px")) {
		t.Error("a 2.5px border with border-image-outset: 2 paints differently from a 2px one")
	}
}
