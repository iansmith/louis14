package text

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"louis14/pkg/css"

	"github.com/go-text/typesetting/font/opentype"
	"mazarin/textshape"
)

// The axes are those of the font's fvar table, a font without one has none.
func TestGetVariationAxes(t *testing.T) {
	for _, tc := range []struct {
		file string
		want []variationAxis
	}{
		{"NotoSerif-VariableFont_wdth,wght.ttf", []variationAxis{
			{opentype.MustNewTag("wght"), 100, 900, 400}, {opentype.MustNewTag("wdth"), 62.5, 100, 100}}},
		{"Ahem.ttf", nil},
	} {
		data, err := fetchTestFont(tc.file)
		if err != nil {
			t.Fatal(err)
		}
		if got := newRegisteredTypeface(data).axes; !slices.Equal(got, tc.want) {
			t.Errorf("%s: axes %v, want %v", tc.file, got, tc.want)
		}
	}
}

// A varied path holds the position on every axis: the last setting of a tag,
// within the axis' range, and the default where there is none.
func TestVariedFontPath(t *testing.T) {
	const path = "/fonts/F.ttf"
	odd := opentype.MustNewTag("a/ 1")
	axes := []variationAxis{{opentype.MustNewTag("wght"), 100, 900, 400}, {odd, -10, 0, 0}}
	at := func(wght, second float32) []textshape.FontVariation {
		return []textshape.FontVariation{{Tag: [4]byte{'w', 'g', 'h', 't'}, Value: wght}, {Tag: [4]byte{'a', '/', ' ', '1'}, Value: second}}
	}
	for _, tc := range []struct {
		settings []css.FontVariationAxis
		want     []textshape.FontVariation
	}{
		{nil, at(400, 0)},
		{[]css.FontVariationAxis{{Tag: "XXXX", Value: 7}}, at(400, 0)},
		{[]css.FontVariationAxis{{Tag: "wght", Value: 600.7}}, at(600.7, 0)},
		{[]css.FontVariationAxis{{Tag: "wght", Value: 100}, {Tag: "wght", Value: 200}}, at(200, 0)},
		{[]css.FontVariationAxis{{Tag: "wght", Value: 5000}, {Tag: "a/ 1", Value: -2.5}}, at(900, -2.5)},
		{[]css.FontVariationAxis{{Tag: "a/ 1", Value: -1e9}}, at(400, -10)},
	} {
		varied := variedFontPath(path, axes, tc.settings)
		sized := sizedFontPath(varied, 20, 30)
		if got := fontVariationsOfPath(varied); !slices.Equal(got, tc.want) {
			t.Errorf("%v: position %v, want %v", tc.settings, got, tc.want)
		}
		if !isVariedFontPath(sized) || UnsizedFontPath(sized) != varied || baseFontPath(sized) != path || baseFontPath(varied) != path {
			t.Errorf("%v: %q does not lead back to %q and %q", tc.settings, sized, varied, path)
		}
	}
	if got := variedFontPath(path, nil, []css.FontVariationAxis{{Tag: "wght", Value: 900}}); got != path {
		t.Errorf("a font without axes: path %q, want its own %q", got, path)
	}
}

const underlineTestVF = "../pkg/visualtest/testdata/wpt-css3/css-text-decor/resources/UnderlineTest-VF.ttf"

// The ascent and descent of a variable font follow the MVAR table's hasc and
// hdsc, in font units and before they are scaled and rounded. The font is
// UnderlineTest-VF with its undo and unds records (the only font with MVAR
// metrics other than xhgt) made hasc and hdsc; the values are what Chrome 159
// gives for it at 100px. HarfBuzzFace's ascender, which vertical text uses, is
// at the same position.
func TestFontVariationsOfAscentAndDescent(t *testing.T) {
	fr := NewFontRegistry()
	path := registerTestFace(t, fr, "LOU1024-MVAR", underlineTestVF, func(url string) ([]byte, error) {
		data, err := fetchTestFont(url)
		data = bytes.Replace(data, []byte("undo"), []byte("hasc"), 1)
		return bytes.Replace(data, []byte("unds"), []byte("hdsc"), 1), err
	})
	for _, tc := range []struct {
		settings        []css.FontVariationAxis
		ascent, descent float64
	}{
		{nil, 93, 24},
		{[]css.FontVariationAxis{{Tag: "UNDO", Value: 1000}}, 85, 24},
		{[]css.FontVariationAxis{{Tag: "UNDS", Value: 1000}}, 93, 20},
	} {
		varied := variedFontPath(path, typefaceForPath(path).axes, tc.settings)
		if ascent, descent := FontAscentFromFont(100, varied, nil), FontDescentFromFont(100, varied, nil); ascent != tc.ascent || descent != tc.descent {
			t.Errorf("%v: ascent %v, descent %v, want %v, %v", tc.settings, ascent, descent, tc.ascent, tc.descent)
		}
		face := typefaceForPath(varied)
		scale := 100 / float64(face.upem)
		if ascent, descent := math.Round(float64(face.ascender)*scale), math.Round(float64(face.descender)*scale); ascent != tc.ascent || -descent != tc.descent {
			t.Errorf("%v: typeface ascender %v, descender %v, want %v, %v", tc.settings, ascent, descent, tc.ascent, -tc.descent)
		}
	}
}

// The advances of a font's variation position are the ones its text is shaped
// with, and the position of one path does not change another's.
func TestAdvanceWidthUnitsOfClone(t *testing.T) {
	data, err := fetchTestFont("NotoSerif-VariableFont_wdth,wght.ttf")
	if err != nil {
		t.Fatal(err)
	}
	base := newRegisteredTypeface(data)
	at := func(wght, wdth float32) *typeface {
		return base.makeClone([]textshape.FontVariation{{Tag: [4]byte([]byte("wght")), Value: wght}, {Tag: [4]byte([]byte("wdth")), Value: wdth}})
	}
	regular, black, condensed := at(400, 100), at(900, 100), at(400, 62.5)
	zero, _ := base.variable.NominalGlyph('0')
	advance := func(face *typeface) float64 {
		return math.Round(face.advanceWidthUnits(Glyph(zero)) * 100 / float64(face.upem))
	}
	// Chrome 159's ch at 100px.
	for range 2 {
		if r, b, c := advance(regular), advance(black), advance(condensed); r != 56 || b != 57 || c != 44 {
			t.Errorf(`the advance of "0" is %v, %v and %v, want 56, 57 and 44`, r, b, c)
		}
	}
}
