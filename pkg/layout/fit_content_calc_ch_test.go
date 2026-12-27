package layout

import (
	"testing"

	"louis14/pkg/css"
)

// TestResolveInlineSize_PercentMathUsesElementCh (LOU-454): the ch term of a
// math function with a percentage is the element's font ("0" advance), not a
// fixed 0.5em. Blink resolves the calc length through the element's
// CSSToLengthConversionData, whose FontSizes::Ch reads
// PrimaryFontWithDigitZero()->GetFontMetrics().ZeroWidth()
// (core/css/css_to_length_conversion_data.cc:117-126 @
// 5992657f556bcd9d207a4aca187488462f027cab). Ahem's "0" is 1em.
func TestResolveInlineSize_PercentMathUsesElementCh(t *testing.T) {
	space := definiteSpace(100, 100)
	for _, value := range []string{"calc(10% + 2ch)", "max(50%, 2ch)"} {
		s := css.NewStyle()
		s.Set("font-size", "20px")
		s.SetZeroWidth(20)
		s.Set("width", value)
		got, ok := ResolveInlineSize(s, space.WritingDirection, space, ComputeFragmentGeometry(s, space.WritingDirection))
		if !ok || got.Float64() != 50 {
			t.Errorf("width: %s of 100 = %v, %v; want 50, true", value, got.Float64(), ok)
		}
	}
}

// TestFitContentFunctionIsNoSize: a size of fit-content(<length-percentage>)
// is dropped and the declaration before it stays, as in Chrome 159
// (ConsumeWidthOrHeight, core/css/properties/css_parsing_utils.cc:8898 @
// feb46ee808abee961e9321277b70b55697d3f8ad). TestSizingKeywords in package css
// has more arguments.
func TestFitContentFunctionIsNoSize(t *testing.T) {
	for style, want := range map[string]float64{
		"width: 33px; width: fit-content(calc(10% + 2ch))":                      33,
		"width: 60px; max-width: 40px; max-width: fit-content(calc(10% + 2ch))": 40,
		"width: 10px; min-width: 20px; min-width: fit-content(calc(10% + 2ch))": 20,
		"width: fit-content(calc(10% + 2ch))":                                   100,
	} {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="width:100px">`+
			`<div id=d style="`+style+`"><div style="width:30px;height:10px"></div></div></div></body>`, nil)
		if d := findBox(fl.root, byID("d")); d == nil || d.Width != want {
			t.Errorf("%s: %s, want %v wide", style, boxDims(d), want)
		}
	}
}

// TestTableLengths_UseElementConversionData (LOU-454): border-spacing and
// collapsed border widths resolve through the table/cell style's conversion
// data, so ch is the font's "0" advance (Ahem: 1em), not 0.5em.
func TestTableLengths_UseElementConversionData(t *testing.T) {
	s := css.NewStyle()
	s.Set("font-size", "20px")
	s.SetZeroWidth(20)
	s.Set("border-spacing", "1ch 2ch")
	s.Set("border-top-style", "solid")
	s.Set("border-top-width", "1ch")
	tla := &TableLayoutAlgorithm{style: s}
	if i, b := tla.logicalBorderSpacing(); i != 20 || b != 40 {
		t.Errorf("border-spacing 1ch 2ch = %v, %v; want 20, 40", i, b)
	}
	if got := TableBordersBorderWidth(s, TableBordersEdgeSideTop); got != 20 {
		t.Errorf("border-top-width 1ch = %v, want 20", got)
	}
}
