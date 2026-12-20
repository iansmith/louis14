package css

import "testing"

// TestGridTrackLengths_FontRelativeUnits (LOU-1167): a track breadth resolves
// font-relative and viewport units against the element's own font metrics and
// viewport, like Style.GetLength. Blink converts every breadth at
// style-building time with the element's conversion data:
// ConvertGridTrackList / ConvertGridTrackSizeList → ConvertGridTrackSize →
// ConvertGridTrackBreadth → ConvertLengthOrAuto → ConvertLength, which calls
// ConvertToLength(state.CssToLengthConversionData())
// (core/css/resolver/style_builder_converter.cc:122-142, :1629-1646,
// :1671-1691, :1693-1833, :2061-2065 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestGridTrackLengths_FontRelativeUnits(t *testing.T) {
	newStyle := func(prop, val string) *Style {
		s := NewStyle()
		s.Set("font-size", "20px")
		s.SetZeroWidth(12)
		s.XHeight = 9
		s.CapHeight = 14
		s.LhSize = 30
		s.IcWidth, s.HasIdeographicInlineSize = 18, true
		s.remFontSize = optionalFloat{value: 10, ok: true}
		s.ViewportWidth, s.ViewportHeight = 800, 600
		s.Set(prop, val)
		return s
	}
	first := func(tracks []GridTrack) GridTrack {
		if len(tracks) == 0 {
			return GridTrack{}
		}
		return tracks[0]
	}
	templateColumns := func(s *Style) GridTrack { return first(s.GetGridTemplateColumns()) }
	size := func(tr GridTrack) float64 { return tr.Size }

	// Every unit, in a plain track of grid-template-columns.
	for _, tc := range []struct {
		val  string
		want float64
	}{
		{"3ch", 36},
		{"2em", 40},
		{"2rem", 20},
		{"2ex", 18},
		{"2cap", 28},
		{"2lh", 60},
		{"2ic", 36},
		{"10vw", 80},
		{"10vh", 60},
		{"10vi", 80},
		{"10vb", 60},
		{"calc(1ch + 1em)", 32},
		// Guard: an absolute length needs no context.
		{"25px", 25},
	} {
		if got := templateColumns(newStyle("grid-template-columns", tc.val)).Size; got != tc.want {
			t.Errorf("grid-template-columns: %s = %v, want %v", tc.val, got, tc.want)
		}
	}

	// The inline and block viewport units follow the element's writing mode.
	for _, tc := range []struct {
		val  string
		want float64
	}{
		{"10vi", 60},
		{"10vb", 80},
	} {
		s := newStyle("grid-template-rows", tc.val)
		s.Set("writing-mode", "vertical-rl")
		if got := first(s.GetGridTemplateRows()).Size; got != tc.want {
			t.Errorf("vertical-rl grid-template-rows: %s = %v, want %v", tc.val, got, tc.want)
		}
	}

	// Every property and every place a breadth can stand.
	for _, tc := range []struct {
		prop, val string
		get       func(*Style) GridTrack
		field     func(GridTrack) float64
		want      float64
	}{
		{"grid-template-rows", "3ch", func(s *Style) GridTrack { return first(s.GetGridTemplateRows()) }, size, 36},
		{"grid-template-columns", "[a] 3ch [b]", func(s *Style) GridTrack {
			tracks, _ := s.GetGridTemplateColumnsWithNames()
			return first(tracks)
		}, size, 36},
		{"grid-template-rows", "[a] 3ch [b]", func(s *Style) GridTrack {
			tracks, _ := s.GetGridTemplateRowsWithNames()
			return first(tracks)
		}, size, 36},
		{"grid-auto-columns", "3ch", func(s *Style) GridTrack { return *s.GetGridAutoColumns() }, size, 36},
		{"grid-auto-rows", "3ch", func(s *Style) GridTrack { return *s.GetGridAutoRows() }, size, 36},
		{"grid-template-columns", "minmax(2ch, 3ch)", templateColumns, func(tr GridTrack) float64 { return tr.MinSize }, 24},
		{"grid-template-columns", "minmax(2ch, 3ch)", templateColumns, func(tr GridTrack) float64 { return tr.MaxSize }, 36},
		{"grid-template-columns", "fit-content(3ch)", templateColumns, func(tr GridTrack) float64 { return tr.FitContentMax }, 36},
		{"grid-template-columns", "repeat(2, 3ch)", templateColumns, size, 36},
		{"grid-template-columns", "repeat(auto-fill, 3ch)", templateColumns, func(tr GridTrack) float64 { return first(tr.AutoTemplate).Size }, 36},
		{"grid-template-columns", "repeat(auto-fit, minmax(2ch, 1fr))", templateColumns, func(tr GridTrack) float64 { return first(tr.AutoTemplate).MinSize }, 24},
	} {
		if got := tc.field(tc.get(newStyle(tc.prop, tc.val))); got != tc.want {
			t.Errorf("%s: %s = %v, want %v", tc.prop, tc.val, got, tc.want)
		}
	}
}
