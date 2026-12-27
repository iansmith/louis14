package render

import (
	"fmt"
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
			img := RenderPage(t, `<!DOCTYPE html><style>
	@font-face { font-family: a; src: url(Ahem.ttf) }
	body { margin: 0; background: white }
	div { position: absolute; left: 40px; top: 40px; font: 40px/40px a; color: transparent; text-shadow: `+tt.shadow+` }
</style><div>`+tt.text+`</div>`, 160, 120)
			got := make([]int, len(tt.want))
			for i := range got {
				got[i] = 255 - int(img.RGBAAt(40-tt.from+i, 60).G)
			}
			if !slices.EqualFunc(got, tt.want, func(a, b int) bool { return max(a-b, b-a) <= tt.blendLevels }) {
				t.Errorf("the edge is %v, want Chrome's %v", got, tt.want)
			}
		})
	}
}
