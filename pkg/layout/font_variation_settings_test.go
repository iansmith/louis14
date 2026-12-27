package layout

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"mazarin/textshape"
)

// The variable fonts of these tests. RobotoExtremo has the axes wght
// 100..400..900, wdth 75..100..125 and opsz 8..12..144, Inter wght
// 100..400..900 and slnt -10..0..0, Noto Serif wght 100..400..900 and wdth
// 62.5..100..100.
const (
	robotoVF    = `../pkg/visualtest/testdata/wpt-css3/css-fonts/support/fonts/RobotoExtremo-VF.subset.ttf`
	interVF     = `../pkg/visualtest/testdata/wpt-css3/css-fonts/variations/resources/Inter.var.subset.ttf`
	notoSerifVF = `NotoSerif-VariableFont_wdth,wght.ttf`
)

// fontFaceRule is an @font-face rule for family with file as its source and
// the given further descriptors.
func fontFaceRule(family, file, descriptors string) string {
	return fmt.Sprintf(`@font-face { font-family: %s; src: url("%s"); %s }`, family, file, descriptors)
}

// variationSample is a text in a variable font, and what Chrome 159 measures
// for it at 100px.
type variationSample struct {
	family, text, settings string
	width, ex              float64
}

// checkVariationSamples lays all samples out on one page and compares the
// width of each text and its ex unit. Chrome rounds the advance of each glyph
// to whole pixels, which layout here does not, so the widths may differ by half
// a pixel for each glyph.
func checkVariationSamples(t *testing.T, faceCSS string, samples []variationSample) {
	t.Helper()
	var page strings.Builder
	page.WriteString(`<!DOCTYPE html><style>
		body { font-size: 100px; font-optical-sizing: none }
		span, i { display: inline-block; white-space: pre }
		i { width: 1em; height: 1ex }
	</style><body>`)
	for i, s := range samples {
		style := fmt.Sprintf("font-family: %s; font-variation-settings: %s", s.family, s.settings)
		fmt.Fprintf(&page, `<div style="%s"><span id="s%d">%s</span><i id="x%d"></i></div>`, style, i, s.text, i)
	}
	root := layoutWithFontFaces(t, faceCSS, page.String())
	for i, s := range samples {
		span, ex := findBoxByID(root, fmt.Sprintf("s%d", i)), findBoxByID(root, fmt.Sprintf("x%d", i))
		if span == nil || ex == nil {
			t.Fatalf("%s %s: no boxes", s.family, s.settings)
		}
		if math.Abs(span.Width-s.width) > 0.5*float64(len(s.text)) {
			t.Errorf("%s %q at %s: width %v, want %v", s.family, s.text, s.settings, span.Width, s.width)
		}
		if s.ex != 0 && ex.Height != s.ex {
			t.Errorf("%s at %s: 1ex = %v, want %v", s.family, s.settings, ex.Height, s.ex)
		}
	}
}

// A text in a variable @font-face font is measured at the position that
// font-variation-settings gives its axes. Blink instantiates the face there
// in FontCustomPlatformData::GetFontPlatformData
// (platform/fonts/font_custom_platform_data.cc:105 @
// feb46ee808abee961e9321277b70b55697d3f8ad), so advances and metrics are the
// instance's. All values are Chrome 159's.
func TestFontVariationSettings(t *testing.T) {
	faces := fontFaceRule("R", robotoVF, "") + fontFaceRule("I", interVF, "") + fontFaceRule("N", notoSerifVF, "")
	const r, i, n = "textextext", "slantslant", "Filler 0123"
	checkVariationSamples(t, faces, []variationSample{
		{"R", r, "normal", 424, 51.359375},
		{"R", r, "'wght' 100", 386, 51.359375},
		{"R", r, "'wght' 900", 457, 52.671875},
		{"R", r, "'wdth' 75", 373, 51.359375},
		{"R", r, "'wdth' 125", 503, 51.359375},
		{"R", r, "'opsz' 8", 454, 53.171875},
		{"R", r, "'opsz' 144", 335, 44.625},
		{"R", r, "'wdth' 125, 'opsz' 144, 'wght' 900", 711, 44.625},
		// Clamped to the axis' range.
		{"R", r, "'wght' 5000", 457, 52.671875},
		// The font has no such axis.
		{"R", r, "'XXXX' 5", 424, 51.359375},
		{"I", i, "normal", 453, 0},
		{"I", i, "'wght' 100", 433, 0},
		{"I", i, "'wght' 900", 505, 0},
		{"I", i, "'slnt' -10", 453, 0},
		{"N", n, "normal", 504, 0},
		{"N", n, "'wght' 900", 548, 0},
		{"N", n, "'wdth' 62.5", 401, 0},
	})
}

// The font-variation-settings descriptor of an @font-face rule positions the
// axes that the property does not name: CSSFontFace::GetFontData merges the
// two (core/css/css_font_face.cc:153-156 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestFontVariationSettingsDescriptor(t *testing.T) {
	const r = "textextext"
	faces := fontFaceRule("Heavy", robotoVF, "font-variation-settings: 'wght' 900") +
		fontFaceRule("Light", robotoVF, "font-variation-settings: 'wght' 100") +
		fontFaceRule("Wide", robotoVF, "font-variation-settings: 'wdth' 125, 'opsz' 144")
	checkVariationSamples(t, faces, []variationSample{
		{"Heavy", r, "normal", 457, 52.671875},
		{"Heavy", r, "'wght' 100", 386, 51.359375},
		{"Light", r, "normal", 386, 51.359375},
		{"Light", r, "'wght' 900", 457, 52.671875},
		{"Wide", r, "'wght' 900", 711, 44.625},
	})
}

// A page with more settings than there are font slots, as an animation of
// font-variation-settings makes them, measures each text as a page with only
// that one does, and so do the pages after it.
func TestFontVariationSettingsBeyondFontSlots(t *testing.T) {
	const settings = textshape.MaxFonts + 4
	span := func(n int) string {
		return fmt.Sprintf(`<span id="s%d" style="display: inline-block; font-variation-settings: 'wght' %g">slantslant</span> `,
			n, 100+800*float64(n)/(settings-1))
	}
	widthOf := func(root *Box, n int) float64 { return findBoxByID(root, fmt.Sprintf("s%d", n)).Width }
	face := fontFaceRule("I", interVF, "")
	const body = `<!DOCTYPE html><body style="font: 100px I">`

	var many strings.Builder
	many.WriteString(body)
	for n := range settings {
		many.WriteString(span(n))
	}
	root := layoutWithFontFaces(t, face, many.String())
	before := 0.0
	for _, n := range []int{0, 1, settings / 2, settings - 2, settings - 1} {
		width := widthOf(root, n)
		if want := widthOf(layoutWithFontFaces(t, face, body+span(n)), n); width != want {
			t.Errorf("text %d is %v wide, on a page of its own %v", n, width, want)
		}
		if width <= before {
			t.Errorf("text %d is %v wide, no wider than the lighter one before it", n, width)
		}
		before = width
	}
	checkVariationSamples(t, face+fontFaceRule("R", robotoVF, ""), []variationSample{
		{"I", "slantslant", "'wght' 100", 433, 0},
		{"I", "slantslant", "'wght' 900", 505, 0},
		{"R", "textextext", "normal", 424, 51.359375},
	})
}
