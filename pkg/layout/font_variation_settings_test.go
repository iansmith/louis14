package layout

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"louis14/pkg/text"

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
// for it. The text has these font-variation-settings, a font-size of 100px and
// no optical sizing, and then the declarations of style.
type variationSample struct {
	family, text, settings string
	width, ex              float64
	style                  string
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
		style := fmt.Sprintf("font-family: %s; font-variation-settings: %s; %s", s.family, s.settings, s.style)
		fmt.Fprintf(&page, `<div style="%s"><span id="s%d">%s</span><i id="x%d"></i></div>`, style, i, s.text, i)
	}
	root := layoutWithFontFaces(t, faceCSS, page.String())
	for i, s := range samples {
		span, ex := findBoxByID(root, fmt.Sprintf("s%d", i)), findBoxByID(root, fmt.Sprintf("x%d", i))
		if span == nil || ex == nil {
			t.Fatalf("%s %s %s: no boxes", s.family, s.settings, s.style)
		}
		if math.Abs(span.Width-s.width) > 0.5*float64(len(s.text)) {
			t.Errorf("%s %q at %s; %s: width %v, want %v", s.family, s.text, s.settings, s.style, span.Width, s.width)
		}
		if s.ex != 0 && ex.Height != s.ex {
			t.Errorf("%s at %s; %s: 1ex = %v, want %v", s.family, s.settings, s.style, ex.Height, s.ex)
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
		{"R", r, "normal", 424, 51.359375, ""},
		{"R", r, "'wght' 100", 386, 51.359375, ""},
		{"R", r, "'wght' 900", 457, 52.671875, ""},
		{"R", r, "'wdth' 75", 373, 51.359375, ""},
		{"R", r, "'wdth' 125", 503, 51.359375, ""},
		{"R", r, "'opsz' 8", 454, 53.171875, ""},
		{"R", r, "'opsz' 144", 335, 44.625, ""},
		{"R", r, "'wdth' 125, 'opsz' 144, 'wght' 900", 711, 44.625, ""},
		// Clamped to the axis' range.
		{"R", r, "'wght' 5000", 457, 52.671875, ""},
		// The font has no such axis.
		{"R", r, "'XXXX' 5", 424, 51.359375, ""},
		{"I", i, "normal", 453, 0, ""},
		{"I", i, "'wght' 100", 433, 0, ""},
		{"I", i, "'wght' 900", 505, 0, ""},
		{"I", i, "'slnt' -10", 453, 0, ""},
		{"N", n, "normal", 504, 0, ""},
		{"N", n, "'wght' 900", 548, 0, ""},
		{"N", n, "'wdth' 62.5", 401, 0, ""},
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
		{"Heavy", r, "normal", 457, 52.671875, ""},
		{"Heavy", r, "'wght' 100", 386, 51.359375, ""},
		{"Light", r, "normal", 386, 51.359375, ""},
		{"Light", r, "'wght' 900", 457, 52.671875, ""},
		{"Wide", r, "'wght' 900", 711, 44.625, ""},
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
		{"I", "slantslant", "'wght' 100", 433, 0, ""},
		{"I", "slantslant", "'wght' 900", 505, 0, ""},
		{"R", "textextext", "normal", 424, 51.359375, ""},
	})
}

// The font-weight and font-stretch of a text position the wght and wdth axes
// of its @font-face font, within the range that the rule's descriptor gives,
// or the whole axis when it is absent or `auto`. font-variation-settings, the
// property as the descriptor, goes before them. See
// FontCustomPlatformData::GetFontPlatformData (platform/fonts/
// font_custom_platform_data.cc:140-172 and :228-239 @
// feb46ee808abee961e9321277b70b55697d3f8ad). `font-stretch: normal` is `auto`
// in Blink (FontFace::GetFontSelectionCapabilities, core/css/font_face.cc:
// 721-727 @ the same). All values are Chrome 159's.
func TestVariationAxesOfFontSelection(t *testing.T) {
	const r = "textextext"
	var faces strings.Builder
	var samples []variationSample
	for i, tc := range []struct {
		descriptor, style string
		width             float64
	}{
		{"", "font-weight: 50", 344},
		{"", "font-weight: 350", 360},
		{"", "font-weight: 400", 367},
		{"", "font-weight: 650", 437},
		{"", "font-weight: 990", 512},
		{"font-weight: auto", "font-weight: 100", 344},
		{"font-weight: auto", "font-weight: 900", 512},
		{"font-weight: normal", "font-weight: 100", 367},
		{"font-weight: normal", "font-weight: 900", 367},
		{"font-weight: bold", "font-weight: 400", 453},
		{"font-weight: 300 600", "font-weight: 100", 361},
		{"font-weight: 300 600", "font-weight: 900", 423},
		{"", "font-stretch: 50%", 217},
		{"", "font-stretch: 87.5%", 296},
		{"", "font-stretch: 112.5%", 426},
		{"", "font-stretch: 200%", 488},
		{"font-stretch: auto", "font-stretch: 75%", 217},
		{"font-stretch: normal", "font-stretch: 125%", 488},
		{"font-stretch: condensed", "font-stretch: 125%", 217},
		{"font-stretch: 90% 110%", "font-stretch: 75%", 305},
		{"font-stretch: 90% 110%", "font-stretch: 125%", 416},
		{"", "font-weight: 900; font-variation-settings: 'wght' 100", 344},
		{"", "font-weight: 900; font-variation-settings: 'wdth' 75", 410},
		{"font-variation-settings: 'wght' 100", "font-weight: 900", 344},
	} {
		family := fmt.Sprintf("R%d", i)
		faces.WriteString(fontFaceRule(family, robotoVF, tc.descriptor))
		samples = append(samples, variationSample{family, r, "normal", tc.width, 0, "font-optical-sizing: auto; " + tc.style})
	}
	checkVariationSamples(t, faces.String(), samples)
}

// Whether a descriptor gave a range does not tell faces apart: of two faces
// with equal ranges the later one is used, and their unicode-ranges are one
// font's (FontSelectionRange::operator== and UniqueValue, platform/fonts/
// font_selection_types.h:259 and :282 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A weight out of [1, 1000] leaves
// all of its face's descriptors out (core/css/font_face.cc:940-943 @ the
// same). All widths are Chrome 159's, of "xt": 200 in Ahem, 68 in Roboto and
// 128 in one of each.
func TestFacesOfEqualFontSelectionRanges(t *testing.T) {
	const ahem = "Ahem.ttf"
	faces := fontFaceRule("A", robotoVF, "") + fontFaceRule("A", ahem, "font-weight: normal") +
		fontFaceRule("B", ahem, "font-weight: normal") + fontFaceRule("B", robotoVF, "") +
		fontFaceRule("C", ahem, "font-style: normal; unicode-range: U+78") + fontFaceRule("C", robotoVF, "unicode-range: U+74") +
		fontFaceRule("D", robotoVF, "font-weight: calc(2000) 500") +
		fontFaceRule("E", robotoVF, "font-weight: calc(1001); font-stretch: 75%") +
		fontFaceRule("F", robotoVF, "font-weight: heavy")
	var samples []variationSample
	for _, tc := range []struct {
		family, style string
		width         float64
	}{
		{"A", "", 200},
		{"B", "", 68},
		{"C", "", 128},
		{"D", "font-weight: 900", 96},
		{"D", "font-weight: 100", 64},
		{"E", "font-weight: 900", 96},
		{"E", "font-weight: 900; font-stretch: 125%", 125},
		{"F", "font-weight: 900", 96},
	} {
		samples = append(samples, variationSample{tc.family, "xt", "normal", tc.width, 0, "font-optical-sizing: auto; " + tc.style})
	}
	checkVariationSamples(t, faces, samples)
}

// `font-style: italic` puts the ital axis at 1 and any other font-style at 0,
// whatever the descriptor (font_custom_platform_data.cc:174-192 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The font is Inter with its wght
// axis renamed, so that an italic is as wide as its weight of 900.
func TestVariationAxisOfItalicKeyword(t *testing.T) {
	const i = "slantslant"
	file := fontWithItalAxis(t)
	checkVariationSamples(t, fontFaceRule("Auto", file, "")+fontFaceRule("Normal", file, "font-style: normal"), []variationSample{
		{"Auto", i, "normal", 453, 0, "font-style: normal"},
		{"Auto", i, "normal", 505, 0, "font-style: italic"},
		{"Auto", i, "normal", 453, 0, "font-style: oblique"},
		{"Auto", i, "'ital' 0", 453, 0, "font-style: italic"},
		{"Normal", i, "normal", 505, 0, "font-style: italic"},
	})
}

// fontWithItalAxis writes Inter with an axis ital 0..0..1 for its wght
// 100..400..900 and returns its path from the fonts directory.
func fontWithItalAxis(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../fonts/" + interVF)
	if err != nil {
		t.Fatal(err)
	}
	// A fvar axis record starts with the tag and the minimum, default and
	// maximum in 16.16 fixed point.
	wght := []byte("wght\x00\x64\x00\x00\x01\x90\x00\x00\x03\x84\x00\x00")
	if n := bytes.Count(data, wght); n != 1 {
		t.Fatalf("Inter has %d wght axes of 100..400..900, want 1", n)
	}
	data = bytes.Replace(data, wght, []byte("ital\x00\x00\x00\x00\x00\x00\x00\x00\x00\x01\x00\x00"), 1)
	file := filepath.Join(t.TempDir(), "ital.ttf")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	fromFonts, err := filepath.Rel(text.DefaultFontsDir(), file)
	if err != nil {
		t.Fatal(err)
	}
	return fromFonts
}

// font-optical-sizing: auto puts the opsz axis at the font's size, as the
// size-adjust descriptor or font-size-adjust makes it, unless
// font-variation-settings names the axis (font_custom_platform_data.cc:
// 241-255 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// FontDescription::AdjustedSpecifiedSize, platform/fonts/
// font_description.cc:276-282 @ the same). All values are Chrome 159's.
func TestFontOpticalSizing(t *testing.T) {
	const r = "textextext"
	faces := fontFaceRule("R", robotoVF, "") + fontFaceRule("Half", robotoVF, "size-adjust: 50%") +
		fontFaceRule("Large", robotoVF, "font-variation-settings: 'opsz' 144")
	checkVariationSamples(t, faces, []variationSample{
		{"R", r, "normal", 68, 8.1875, "font-optical-sizing: auto; font-size: 16px"},
		{"R", r, "normal", 88, 10.1875, "font-optical-sizing: auto; font-size: 20px"},
		{"R", r, "normal", 192, 23.765625, "font-optical-sizing: auto; font-size: 48px"},
		{"R", r, "normal", 367, 46.875, "font-optical-sizing: auto"},
		{"R", r, "normal", 666, 89.25, "font-optical-sizing: auto; font-size: 200px"},
		{"R", r, "'opsz' 144", 65, 8.921875, "font-optical-sizing: auto; font-size: 20px"},
		{"Large", r, "normal", 65, 8.921875, "font-optical-sizing: auto; font-size: 20px"},
		{"Half", r, "normal", 202, 24.703125, "font-optical-sizing: auto"},
		{"Half", r, "normal", 214, 25.671875, ""},
		// The size, by the aspect value at that optical size, is 61.44px. No
		// width: text is 238.25 wide, not 244, because textshape opens a font
		// at a whole size (so for `font-size: 61.44px`, too).
		{"R", "", "normal", 0, 30, "font-optical-sizing: auto; font-size-adjust: 0.3"},
		{"R", r, "normal", 250, 31.234375, "font-optical-sizing: auto; font-size-adjust: 0.3125"},
	})
}
