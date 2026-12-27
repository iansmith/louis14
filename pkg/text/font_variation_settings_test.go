package text

import (
	"math"
	"testing"
)

// The font that a style's units are measured in (ex, ch, cap) is the instance
// at the style's font-variation-settings. The values are Chrome 159's at
// 100px; Chrome rounds the advance of "0" to whole pixels.
func TestCSSFontSelector_FontVariationSettings(t *testing.T) {
	fr := NewFontRegistry()
	const testdata = "../pkg/visualtest/testdata/wpt-css3/css-fonts/support/fonts/"
	registerTestFace(t, fr, "LOU1024-Serif", "NotoSerif-VariableFont_wdth,wght.ttf", fetchTestFont)
	registerTestFace(t, fr, "LOU1024-Roboto", testdata+"RobotoExtremo-VF.subset.ttf", fetchTestFont)
	registerTestFace(t, fr, "LOU1024-Ahem", "Ahem.ttf", fetchTestFont)
	sel := NewCSSFontSelector(configWithRegistry(fr))

	for _, tc := range []struct {
		family, settings string
		ex, ch, cap      float64
	}{
		{"LOU1024-Serif", "normal", 53.59375, 56, 71.390625},
		{"LOU1024-Serif", "'wght' 900", 53.59375, 57, 71.390625},
		{"LOU1024-Serif", "'wdth' 62.5", 53.59375, 44, 71.390625},
		{"LOU1024-Roboto", "normal", 51.359375, 50, 71.09375},
		{"LOU1024-Roboto", "'wght' 900", 52.671875, 50, 71.09375},
		{"LOU1024-Roboto", "'opsz' 144", 44.625, 50, 71.09375},
		// A font without axes.
		{"LOU1024-Ahem", "'wght' 900", 80, 100, 80},
	} {
		f := createFontWith(sel, "100px", tc.family, "font-variation-settings", tc.settings, "font-optical-sizing", "none")
		if math.Abs(f.XHeight-tc.ex) > 1.0/64 || math.Round(f.ZeroWidth) != tc.ch || math.Abs(f.CapHeight-tc.cap) > 1.0/64 {
			t.Errorf("%s at %s: (ex, ch, cap) = (%v, %v, %v), want (%v, %v, %v)",
				tc.family, tc.settings, f.XHeight, f.ZeroWidth, f.CapHeight, tc.ex, tc.ch, tc.cap)
		}
	}
}
