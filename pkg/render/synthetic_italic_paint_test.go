package render_test

import (
	"slices"
	"testing"
)

// Bold and italic text in the default font of a Japanese, Korean or Chinese
// page (LOU-1245): Noto Sans CJK has a bold face and no italic one, so bold
// is the bold face and italic is the upright face drawn slanted by a
// quarter (FontPlatformData::CreateSkFont's setSkewX(-1/4),
// third_party/blink/renderer/platform/fonts/font_platform_data.cc:272 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

// cjkInk renders U+53E3 (a square) at 80px in a Japanese page's default font.
func cjkInk(t *testing.T, style string) [][]uint8 {
	t.Helper()
	return renderFallbackText(t, `<div lang="ja" style="font-size: 80px; line-height: 100px; `+style+`">&#x53E3;</div>`)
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
