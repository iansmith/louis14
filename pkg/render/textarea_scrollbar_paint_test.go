package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// TestTextareaHorizontalScrollbarPaints pins that a scrolling <textarea>
// paints its horizontal scrollbar along the bottom of its padding box, with
// the thumb at the start of the line: the left in ltr, the right in rtl.
func TestTextareaHorizontalScrollbarPaints(t *testing.T) {
	blue, white := color.RGBA{0, 0, 255, 255}, color.RGBA{255, 255, 255, 255}
	for _, tt := range []struct {
		direction      string
		thumbX, trackX int
	}{
		{"ltr", 30, 100},
		{"rtl", 90, 20},
	} {
		t.Run(tt.direction, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}`+
				`textarea{font:40px/1 Ahem;width:120px;height:100px;border:1px solid;padding:0;margin:0;`+
				`overflow-x:auto;overflow-y:hidden;white-space:pre;background:yellow;color:green;`+
				`scrollbar-color:blue white;direction:`+tt.direction+`}</style>`+
				`<textarea>XXX &#10;X</textarea>`, 200, 200)
			// The strip is rows 86 to 100, inside the 1px border.
			for _, y := range []int{87, 99} {
				wantPixel(t, img, tt.thumbX, y, blue, "thumb")
				wantPixel(t, img, tt.trackX, y, white, "track")
			}
			if got := rgbAt(img, tt.thumbX, 83); got == blue {
				t.Errorf("above the strip at (%d,83) = %v, want no scrollbar", tt.thumbX, got)
			}
		})
	}
}

// TestInputPaintsNoScrollbar pins that an <input> with overflow: scroll
// paints no scrollbar.
func TestInputPaintsNoScrollbar(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>body{margin:0}`+
		`input{width:120px;height:100px;overflow:scroll;scrollbar-color:blue blue}</style><input>`, 200, 200)
	blue := color.RGBA{0, 0, 255, 255}
	if r := pixelBounds(img, func(c color.RGBA) bool { return c == blue }); !r.Empty() {
		t.Errorf("scrollbar pixels in %v", r)
	}
}
