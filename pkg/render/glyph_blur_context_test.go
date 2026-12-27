package render

import (
	"fmt"
	"image"
	"slices"
	"testing"
)

// The blurred shadow of a glyph is Chrome 159's, value for value, and that of
// two glyphs is the shadow of one drawn over the other's: were they blurred as
// one, no light would come through between two squares that touch.
//
// The numbers are the darkness (255 less the green) along the middle of the
// text, squares of 40px of Ahem, in Chrome 159. They start `from` pixels before
// the left edge of the first square, or, where from is negative, after it.
//
// Where a translucent color is blended, blendLevels is 1: Skia rounds a product
// its own way (Chrome's values where the two squares meet, 247 and 246, are not
// even), and the canvas rounds it as image/draw does.
func TestTextShadow_BlursEachGlyphAsChrome(t *testing.T) {
	for _, tt := range []struct {
		text, shadow string
		from         int
		want         []int
		blendLevels  int
	}{
		{"X", "0 0 0.6px black", 2, []int{0, 0, 255, 255}, 0},
		{"X", "0 0 1px black", 3, []int{0, 0, 25, 230, 255}, 0},
		{"X", "0 0 3px black", 4, []int{0, 9, 35, 90, 165, 220, 246, 255}, 0},
		{"X", "0 0 3px rgba(0, 0, 0, 0.6)", 4, []int{0, 5, 21, 54, 99, 132, 147, 153}, 1},
		{"X", "0 0 4px black", 6, []int{0, 3, 13, 32, 64, 105, 150, 191, 223, 242, 252, 255}, 0},
		{"X", "0 0 7px black", 10, []int{0, 1, 3, 7, 15, 26, 42, 62, 87, 114, 141, 168, 193, 213, 229, 240, 248, 252, 254, 255}, 0},
		{"X", "0 0 10px black", 12, []int{0, 1, 3, 7, 12, 20, 29, 42, 58, 76, 96, 117, 138, 159, 179, 197, 213, 226, 235, 243, 248, 252, 254, 255}, 0},
		{"X", "0 0 20px black", 25, []int{0, 1, 1, 2, 3, 4, 6, 8, 11, 14, 16, 20, 24, 29, 35, 41, 48, 55, 63, 72, 81, 90, 99, 109, 118, 129, 139, 148, 157, 167, 176, 184, 192}, 0},
		{"XX", "0 0 3px black", -36, []int{255, 247, 225, 197, 197, 225, 246, 255}, 1},
	} {
		t.Run(fmt.Sprintf("%s %s", tt.text, tt.shadow), func(t *testing.T) {
			got := shadowDarkness(t, tt.text, "left: 40px; top: 40px; text-shadow: "+tt.shadow, image.Pt(40-tt.from, 60), image.Pt(1, 0), len(tt.want))
			if !slices.EqualFunc(got, tt.want, func(a, b int) bool { return max(a-b, b-a) <= tt.blendLevels }) {
				t.Errorf("the edge is %v, want Chrome's %v", got, tt.want)
			}
		})
	}
}

// A glyph that is not on the canvas, or not inside the clip, has the part of
// its blur that is: the darkness from 2px after the edge of a square of Ahem
// on, as in TestTextShadow_BlursEachGlyphAsChrome.
func TestTextShadow_BlurOfAGlyphOffTheCanvas(t *testing.T) {
	want := []int{76, 58, 42, 29, 20, 12, 7, 3, 1, 0}
	for _, tt := range []struct {
		name, style string
		from, step  image.Point
	}{
		{"left of the canvas", "left: -42px; top: 40px", image.Pt(0, 60), image.Pt(1, 0)},
		{"above the canvas", "left: 40px; top: -42px", image.Pt(60, 0), image.Pt(0, 1)},
		{"right of the canvas", "left: 162px; top: 40px", image.Pt(159, 60), image.Pt(-1, 0)},
		{"below the canvas", "left: 40px; top: 122px", image.Pt(60, 119), image.Pt(0, -1)},
		{"left of the clip", "left: 40px; top: 40px; width: 60px; overflow: hidden; text-indent: -42px", image.Pt(40, 60), image.Pt(1, 0)},
		{"left of the canvas, moved by a transform", "left: 100px; top: 40px; transform: translateX(-142px)", image.Pt(0, 60), image.Pt(1, 0)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := shadowDarkness(t, "X", tt.style+"; text-shadow: 0 0 10px black", tt.from, tt.step, len(want))
			if !slices.Equal(got, want) {
				t.Errorf("the blur is %v, want %v", got, want)
			}
		})
	}
}

// shadowDarkness renders text, squares of 40px of Ahem in transparent, in a
// box with style on a 160px by 120px page, and returns the darkness (255 less
// the green) of n pixels, from the pixel from on, step by step.
func shadowDarkness(t *testing.T, text, style string, from, step image.Point, n int) []int {
	t.Helper()
	img := RenderPage(t, `<!DOCTYPE html><style>
	@font-face { font-family: a; src: url(Ahem.ttf) }
	body { margin: 0; background: white; overflow: hidden }
	div { position: absolute; font: 40px/40px a; color: transparent; `+style+` }
</style><div>`+text+`</div>`, 160, 120)
	darkness := make([]int, n)
	for i := range darkness {
		at := from.Add(step.Mul(i))
		darkness[i] = 255 - int(img.RGBAAt(at.X, at.Y).G)
	}
	return darkness
}
