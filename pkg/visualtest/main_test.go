package visualtest

import (
	"image/color"
	"testing"
)

// TestRunnerText: the runner draws text as Chrome does in web tests, each glyph
// at whole pixels and without smooth edges.
func TestRunnerText(t *testing.T) {
	const width, height = 400, 60
	draw := func(name, body string) (inkEnd int) {
		img := renderWithBase(t, "", width, height, `<!DOCTYPE html><body style="margin: 10px; font: 17px serif">`+body)
		smooth := 0
		for y := range height {
			for x := range width {
				switch color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y {
				case 255:
				case 0:
					inkEnd = max(inkEnd, x+1)
				default:
					smooth++
				}
			}
		}
		if smooth != 0 {
			t.Errorf("%s: %d pixels are neither black nor white", name, smooth)
		}
		if inkEnd == 0 {
			t.Fatalf("%s: no black pixel", name)
		}
		return inkEnd
	}
	// A letter whose advance is whole moves what follows it by n times that.
	one := draw("one", `<span>i</span>|`)
	many := draw("many", `<span>iiiiiiiiiiiiiiiiiiiii</span>|`)
	if (many-one)%20 != 0 {
		t.Errorf("20 more letters take %d pixels, not a whole number each", many-one)
	}
}
