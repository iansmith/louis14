package visualtest

import (
	"image/color"
	"os"
	"testing"

	"louis14/pkg/text"
	"mazarin/textshape"
)

// TestMain runs the package's tests with text as wptrunner's Chrome draws it.
// wptrunner turns the feature NoFontAntialiasing on
// (third_party/wpt_tools/wpt/tools/wptrunner/wptrunner/browsers/chrome.py:209 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so glyphs are not anti-aliased
// (FontPlatformData::CreateSkFont, platform/fonts/font_platform_data.cc:275-278 @
// feb46ee808abee961e9321277b70b55697d3f8ad). For such glyphs Skia uses monochrome
// hinting, and rounds the hinted advances to whole pixels
// (src/ports/SkTypeface_fontations.cpp:410-418,600-606 @
// 0426edc17189413179d678b2cb18ba27d97a364b). We don't hint; turning subpixel
// positioning off makes them whole here.
//
// l14render-file -web-test-text draws a page the same way.
func TestMain(m *testing.M) {
	text.SetSubpixelPositioning(false)
	textshape.SetFontAntiAlias(false)
	os.Exit(m.Run())
}

// TestRunnerText: the runner draws text as wptrunner's Chrome does, each glyph at
// whole pixels and without smooth edges.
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
