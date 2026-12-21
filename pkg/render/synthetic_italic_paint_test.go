package render_test

import (
	"image"
	"image/color"
	"slices"
	"testing"

	"louis14/pkg/render"
)

// Bold and italic text in the default font of a Japanese, Korean or Chinese
// page (LOU-1245): Noto Sans CJK has a bold face and no italic one, so bold
// is the bold face and italic is the upright face drawn slanted by a
// quarter (FontPlatformData::CreateSkFont's setSkewX(-1/4),
// third_party/blink/renderer/platform/fonts/font_platform_data.cc:272 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

// cjkPage renders U+53E3 (a square) at 80px in a Japanese page's default font.
func cjkPage(t *testing.T, style string) *image.RGBA {
	t.Helper()
	return render.RenderPage(t, `<!DOCTYPE html><html><body style="margin:20px;background:white;color:black">`+
		`<div lang="ja" style="font-size: 80px; line-height: 100px; `+style+`">&#x53E3;</div></body></html>`, 300, 150)
}

// cjkInk is the ink of cjkPage.
func cjkInk(t *testing.T, style string) [][]uint8 {
	t.Helper()
	return inkOf(t, cjkPage(t, style))
}

// inkLeft is the first column of row with more than half coverage, or -1.
func inkLeft(row []uint8) int {
	return slices.IndexFunc(row, func(c uint8) bool { return c > 127 })
}

// slant is how far to the right the ink of the first row starts from where
// that of the last row starts, over the height between them. The rows are
// the first and the last with a column inkLeft finds: the square's top and
// bottom strokes.
func slant(t *testing.T, ink [][]uint8) float64 {
	t.Helper()
	solid := func(row []uint8) bool { return inkLeft(row) >= 0 }
	top := slices.IndexFunc(ink, solid)
	if top < 0 {
		t.Fatal("no row of the ink is solid")
	}
	bottom := len(ink) - 1
	for !solid(ink[bottom]) {
		bottom--
	}
	if bottom == top {
		t.Fatal("the ink has one solid row")
	}
	return float64(inkLeft(ink[top])-inkLeft(ink[bottom])) / float64(bottom-top)
}

func inkSum(ink [][]uint8) (sum int) {
	for _, row := range ink {
		for _, c := range row {
			sum += int(c)
		}
	}
	return sum
}

func TestItalicCJKTextIsDrawnSlanted(t *testing.T) {
	upright := cjkInk(t, "")
	if s := slant(t, upright); s != 0 {
		t.Fatalf("the upright square slants by %v", s)
	}
	for _, style := range []string{"font-style: italic", "font-style: italic; font-weight: bold"} {
		if s := slant(t, cjkInk(t, style)); s < 0.23 || s > 0.27 {
			t.Errorf("%s: the square slants by %.3f, want 1/4", style, s)
		}
	}
	if none := cjkInk(t, "font-style: italic; font-synthesis-style: none"); !sameInk(none, upright) {
		t.Errorf("font-synthesis-style: none: the italic square is not the upright one (slant %.3f)", slant(t, none))
	}
}

func TestBoldCJKTextIsDrawnInTheBoldFace(t *testing.T) {
	regular, bold := inkSum(cjkInk(t, "")), inkSum(cjkInk(t, "font-weight: bold"))
	if float64(bold) < 1.3*float64(regular) {
		t.Errorf("bold square: ink %d, regular %d; the bold face's strokes are thicker", bold, regular)
	}
}

// A slanted glyph keeps the pixel column of the upright one: the slant is
// the font's (SkFont::setSkewX in FontPlatformData::CreateSkFont, cited
// above), not a transform of the text, so the pen snaps as it does for
// upright text wherever the run starts within a pixel.
func TestSlantedTextSnapsToPixelsAsUprightTextDoes(t *testing.T) {
	left := func(style, padding string) int {
		t.Helper()
		// The page around a transformed element is not white (inkBounds).
		dark := func(c color.RGBA) bool { return c.R < 128 && c.A > 128 }
		return pixelBounds(cjkPage(t, style+"; padding-left: "+padding), dark).Min.X
	}
	// Under a scale the pen of upright text is floored too.
	for _, transform := range []string{"none", "scale(1.5)", "scale(2)"} {
		upright := "transform-origin: 0 0; font-size: 40px; transform: " + transform
		slanted := upright + "; font-style: italic"
		upright0, slanted0 := left(upright, "0px"), left(slanted, "0px")
		for _, padding := range []string{"0.2px", "0.3px", "0.4px", "0.5px", "0.7px"} {
			if moved, want := left(slanted, padding)-slanted0, left(upright, padding)-upright0; moved != want {
				t.Errorf("transform %s: padding-left %s moves the slanted square by %dpx and the upright one by %dpx", transform, padding, moved, want)
			}
		}
	}
}

// Text drawn through a buffer has room for its slant: the blurred shadow
// of a slanted square and a sideways slanted square are as wide as the
// square itself.
func TestSlantedTextIsNotCutByItsBuffer(t *testing.T) {
	slanted := cjkInk(t, "font-style: italic")
	width, height := len(slanted[0]), len(slanted)
	if shadow := cjkInk(t, "font-style: italic; color: white; text-shadow: 0 0 1px black"); len(shadow[0]) < width {
		t.Errorf("the blurred shadow of the slanted square is %dpx wide, the square %dpx", len(shadow[0]), width)
	}
	sideways := cjkInk(t, "font-style: italic; writing-mode: vertical-rl; text-orientation: sideways")
	if len(sideways) != width || len(sideways[0]) != height {
		t.Errorf("the sideways slanted square is %dx%d, want the %dx%d square turned", len(sideways[0]), len(sideways), width, height)
	}
}
