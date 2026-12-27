package text

import (
	"encoding/binary"
	"math"
	"testing"

	"louis14/pkg/text/fontselection"
)

// The average is a fraction, and the widest character a whole number, of
// pixels, at the font size in hundredths of one. They come from the tables of
// the font, whose values these are: a variable font has them alike at every
// position, as Chrome 159 sizes text fields.
func TestCharWidths(t *testing.T) {
	fr := NewFontRegistry()
	const testdata = "../pkg/visualtest/testdata/wpt-css3/css-fonts/support/fonts/"
	registerTestFace(t, fr, "LOU1118-Serif", "NotoSerif-VariableFont_wdth,wght.ttf", fetchTestFont)
	registerTestFace(t, fr, "LOU1118-DejaVu", "DejaVuSans.ttf", fetchTestFont)
	registerTestFace(t, fr, "LOU1118-Roboto", testdata+"RobotoExtremo-VF.subset.ttf", fetchTestFont)
	fc := configWithRegistry(fr)
	for _, tc := range []struct {
		family, settings string
		size, avg, max   float64
	}{
		{"Ahem", "normal", 13.3333, 13.09005, 13},
		{"Liberation Serif", "normal", 13.3333, 7.31588, 24},
		{"Liberation Serif", "normal", 20.3, 11.13573, 37},
		{"Liberation Serif", "normal", 33.337, 18.29244, 61},
		{"Liberation Mono", "normal", 20.3, 12.17598, 25},
		{"Liberation Sans", "normal", 15.7, 9.09956, 29},
		{"LOU1118-DejaVu", "normal", 20.3, 10.28370, 57},
		{"LOU1118-Serif", "normal", 20, 11.92, 70},
		{"LOU1118-Serif", "'wdth' 62.5", 20, 11.92, 70},
		{"LOU1118-Serif", "'wght' 900", 20, 11.92, 70},
		{"LOU1118-Roboto", "'wdth' 75", 20, 10.41992, 20},
		{"Ahem", "normal", 0, 0, 0},
	} {
		s := styleWith("font-size", "20px", "font-family", tc.family, "font-variation-settings", tc.settings)
		got := fontOfStyle(fc, s).CharWidths(FontDescription{Size: tc.size})
		if math.Abs(got.Avg-tc.avg) > 0.0001 || got.Max != tc.max {
			t.Errorf("%s at %vpx, %s: (average, max) = (%v, %v), want (%v, %v)",
				tc.family, tc.size, tc.settings, got.Avg, got.Max, tc.avg, tc.max)
		}
	}
}

// A font with an average of 0 has the advance of its "x" for it (Chrome 159
// sizes a text field so).
func TestCharWidths_NoAverage(t *testing.T) {
	data, err := fetchTestFont("LiberationSans-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	for i, n := 0, int(binary.BigEndian.Uint16(data[4:])); i < n; i++ {
		if record := data[12+16*i:]; binary.BigEndian.Uint32(record) == tagOS2 {
			clear(data[int(binary.BigEndian.Uint32(record[8:]))+os2XAvgCharWidthOffset:][:2])
		}
	}
	fr := NewFontRegistry()
	registerTestFace(t, fr, "LOU1118-NoAverage", "noaverage.ttf", func(string) ([]byte, error) { return data, nil })
	fc := configWithRegistry(fr)
	got := fontOfFamily(fc, "LOU1118-NoAverage", fontselection.NormalRequest).CharWidths(FontDescription{Size: 20})
	if got.Avg != 10 || got.Max != 37 {
		t.Errorf("(average, max) = (%v, %v), want (10, 37)", got.Avg, got.Max)
	}
}
