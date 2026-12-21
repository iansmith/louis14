package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// LOU-1222 (backdrop-filter-backdrop-root-mask): a masked element's contents
// are clipped to its MaskClip, the enclosing pixel rect of its mask bounding
// box, which for a box is its border box (CSSMaskPainter::MaskBoundingBox,
// core/paint/css_mask_painter.cc:44-98; FragmentPaintPropertyTreeBuilder::
// UpdateEffect, core/paint/paint_property_tree_builder.cc:1992-2005 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A child outside the border box
// paints nothing, its first pixel column and row included.
func TestMaskClip_ContentOutsideBorderBox(t *testing.T) {
	const mask = `url('data:image/svg+xml,%3Csvg xmlns="http://www.w3.org/2000/svg" width="50" height="50"%3E%3Crect width="50" height="50" fill="black"/%3E%3C/svg%3E')`
	for _, tc := range []struct {
		name, childPos string
		x, y           int
	}{
		{"right of the box", "left:50px;top:0", 50, 25},
		{"below the box", "left:0;top:50px", 25, 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}
.m{position:relative;width:50px;height:50px;background:green;mask:`+mask+`}
.c{position:absolute;width:50px;height:50px;background:red;`+tc.childPos+`}</style>
<div class="m"><div class="c"></div></div>`, 120, 120)
			wantPixel(t, img, 25, 25, canvasGreen, "the masked box")
			wantPixel(t, img, tc.x, tc.y, white, "the first pixel past the mask clip")
		})
	}
}

// A masked box with an empty border box has an empty mask clip, so its
// overflowing child paints nothing, at a fractional position too: the
// enclosing rect of an empty rect is empty (gfx::ToEnclosingRect,
// ui/gfx/geometry/rect_conversions.cc:31-40 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestMaskClip_EmptyBorderBox(t *testing.T) {
	for _, top := range []string{"0", "10.5px"} {
		t.Run("top "+top, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}
.m{position:relative;top:`+top+`;width:50px;height:0;mask:linear-gradient(black,black)}
.c{position:absolute;left:0;top:0;width:50px;height:50px;background:red}</style>
<div class="m"><div class="c"></div></div>`, 120, 120)
			if n := countPixels(img, func(c color.RGBA) bool { return c != white }); n != 0 {
				t.Errorf("%d pixels painted, want none", n)
			}
		})
	}
}
