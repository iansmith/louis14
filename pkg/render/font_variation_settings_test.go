package render_test

import (
	"bytes"
	"fmt"
	"testing"

	"louis14/pkg/render"

	"mazarin/textshape"
)

// The variable fonts of these tests: Inter has the axis wght 100..400..900
// and the stem of its "l" is wider at each; UnderlineTest has UNDS
// 0..500..1000, the thickness of its underline.
const (
	interVF     = `../pkg/visualtest/testdata/wpt-css3/css-fonts/variations/resources/Inter.var.subset.ttf`
	underlineVF = `../pkg/visualtest/testdata/wpt-css3/css-text-decor/resources/UnderlineTest-VF.ttf`
)

// variationPaths is a page that paints an "l" on each path text takes to the
// screen: the text of a box, SVG text, a list marker and an emphasis mark.
// Each is 120px below the one before.
func variationPaths(settings string) string {
	return fmt.Sprintf(`<!DOCTYPE html><style>
		@font-face { font-family: I; src: url("%s") }
		body { margin: 0 }
		div, ul, svg { position: absolute; left: 0; margin: 0; font: 100px/120px I; font-variation-settings: %s }
	</style>
	<div style="top: 0">l</div>
	<svg style="top: 120px" width="100" height="120"><text x="0" y="100">l</text></svg>
	<ul style="top: 240px; list-style: 'l' inside"><li></li></ul>
	<div style="top: 360px; font-size: 200px; line-height: 240px; text-emphasis: 'l'; color: transparent; text-emphasis-color: black">l</div>`,
		interVF, settings)
}

// Every path paints the glyphs of the font's instance at the position that
// font-variation-settings gives. The stems are Chrome 159's, which hints them
// to whole pixels.
func TestFontVariationSettingsPaint(t *testing.T) {
	for _, tc := range []struct {
		settings string
		// The first and last dark column of the box's and the SVG text's
		// stem, and of the emphasis mark's.
		text, emphasis [2]int
	}{
		{"'wght' 100", [2]int{10, 11}, [2]int{21, 22}},
		{"normal", [2]int{8, 15}, [2]int{20, 27}},
		{"'wght' 900", [2]int{5, 23}, [2]int{20, 38}},
	} {
		img := render.RenderPage(t, variationPaths(tc.settings), 200, 600)
		for _, path := range []struct {
			name string
			y    int
			want [2]int
		}{
			{"text", 60, tc.text},
			{"SVG text", 180, tc.text},
			// In the list's padding of 40px.
			{"marker", 300, [2]int{tc.text[0] + 40, tc.text[1] + 40}},
			{"emphasis mark", 404, tc.emphasis},
		} {
			first, last := darkColumnSpan(img, path.y)
			if abs(first-path.want[0]) > 1 || abs(last-path.want[1]) > 1 {
				t.Errorf("%s at %s: stem from %d to %d, want %v", path.name, tc.settings, first, last, path.want)
			}
		}
	}
}

// font-style positions the slnt axis, whose direction is the opposite one,
// within the range of the font-style descriptor, or the whole axis when it is
// absent (FontCustomPlatformData::GetFontPlatformData, platform/fonts/
// font_custom_platform_data.cc:194-218 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Inter's goes from -10 to 0. The
// stems are Chrome 159's.
func TestFontStyleSlantsVariableFontPaint(t *testing.T) {
	for _, tc := range []struct {
		descriptor, style string
		// The first dark column of the stem of an "l" near its top and near
		// its bottom.
		top, bottom int
	}{
		{"", "normal", 15, 15},
		{"", "italic", 28, 8},
		{"", "oblique", 28, 8},
		{"", "oblique 5deg", 22, 12},
		{"", "oblique -5deg", 15, 15},
		{"font-style: italic", "normal", 28, 8},
	} {
		img := render.RenderPage(t, fmt.Sprintf(`<!DOCTYPE html><style>
			@font-face { font-family: I; src: url("%s"); %s }
			body { margin: 0 }
			div { font: 200px/240px I; font-style: %s }
		</style><div>l</div>`, interVF, tc.descriptor, tc.style), 200, 240)
		top, _ := darkColumnSpan(img, 60)
		bottom, _ := darkColumnSpan(img, 180)
		if abs(top-tc.top) > 1 || abs(bottom-tc.bottom) > 1 {
			t.Errorf("font-style: %s in a face with %q: the stem is at %d and %d, want %d and %d",
				tc.style, tc.descriptor, top, bottom, tc.top, tc.bottom)
		}
	}
}

// text-decoration-thickness: from-font is the underline thickness of the
// instance, which MVAR's unds varies. Chrome 159 paints 1, 4 and 9 rows.
func TestFontVariationSettingsUnderlineThickness(t *testing.T) {
	for _, tc := range []struct{ unds, want int }{{1, 1}, {500, 4}, {1000, 9}} {
		img := render.RenderPage(t, fmt.Sprintf(`<!DOCTYPE html><style>
			@font-face { font-family: U; src: url("%s") }
			body { margin: 0 }
			div { font: 100px/150px U; color: transparent; text-decoration: underline black from-font; font-variation-settings: 'UNDS' %d }
		</style><div>aaa</div>`, underlineVF, tc.unds), 300, 150)
		if rows := inkBounds(img).Dy(); rows != tc.want {
			t.Errorf("'UNDS' %d: the underline is %d pixels thick, want %d", tc.unds, rows, tc.want)
		}
	}
}

// A page with more settings than there are font slots paints each text as a
// page with only that one does, and the plain font after them.
func TestFontVariationSettingsPaintBeyondFontSlots(t *testing.T) {
	const settings = textshape.MaxFonts + 4
	head := fmt.Sprintf(`<!DOCTYPE html><style>
		@font-face { font-family: I; src: url("%s") }
		body { margin: 0 }
		div { font: 40px/40px I; height: 40px; overflow: hidden }
	</style>`, interVF)
	line := func(n int) string {
		return fmt.Sprintf(`<div style="font-variation-settings: 'wght' %g">l</div>`, 100+800*float64(n)/(settings-1))
	}
	const plain = `<div>l</div><div style="font-family: Ahem">l</div>`

	page := head
	for n := range settings {
		page += line(n)
	}
	img := render.RenderPage(t, page+plain, 40, 40*(settings+2))
	row := func(n, rows int) []uint8 { return img.Pix[40*n*img.Stride : 40*(n+rows)*img.Stride] }
	var before []uint8
	for _, n := range []int{0, 1, settings / 2, settings - 2, settings - 1} {
		if !bytes.Equal(row(n, 1), render.RenderPage(t, head+line(n), 40, 40).Pix) {
			t.Errorf("text %d is not painted as on a page of its own", n)
		}
		if bytes.Equal(row(n, 1), before) {
			t.Errorf("text %d is painted as the lighter one before it", n)
		}
		before = row(n, 1)
	}
	if !bytes.Equal(row(settings, 2), render.RenderPage(t, head+plain, 40, 80).Pix) {
		t.Error("the fonts without settings are not painted as on a page of their own")
	}
}
