package css

import (
	"testing"

	"louis14/pkg/text/fontselection"
)

func selectionValue(x float64) fontselection.FontSelectionValue {
	return fontselection.NewFontSelectionValue(x)
}

func selectionRange(from, to float64) fontselection.FontSelectionRange {
	return fontselection.FontSelectionRange{Minimum: selectionValue(from), Maximum: selectionValue(to)}
}

// The computed font-weight, font-stretch and font-style as a
// FontSelectionRequest (StyleBuilderConverterBase::ConvertFontWeight,
// ConvertFontStretch, ConvertFontStyle).
func TestStyleGetFontSelectionRequest(t *testing.T) {
	for _, c := range []struct {
		name                 string
		weight, stretch, sty string
		want                 fontselection.FontSelectionRequest
	}{
		{name: "nothing set", want: fontselection.NormalRequest},
		{name: "keywords", weight: "bold", stretch: "condensed", sty: "italic",
			want: fontselection.FontSelectionRequest{Weight: selectionValue(700), Width: selectionValue(75), Slope: selectionValue(14)}},
		{name: "numbers", weight: "450", stretch: "62.5%", sty: "oblique 20deg",
			want: fontselection.FontSelectionRequest{Weight: selectionValue(450), Width: selectionValue(62.5), Slope: selectionValue(20)}},
		{name: "oblique without an angle", sty: "oblique",
			want: fontselection.FontSelectionRequest{Weight: selectionValue(400), Width: selectionValue(100), Slope: selectionValue(14)}},
		{name: "negative oblique angle in grad", sty: "oblique -20grad",
			want: fontselection.FontSelectionRequest{Weight: selectionValue(400), Width: selectionValue(100), Slope: selectionValue(-18)}},
		{name: "case", weight: "BOLD", stretch: "Ultra-Expanded", sty: "ITALIC",
			want: fontselection.FontSelectionRequest{Weight: selectionValue(700), Width: selectionValue(200), Slope: selectionValue(14)}},
		{name: "weight ends of the range", weight: "1000", stretch: "0%",
			want: fontselection.FontSelectionRequest{Weight: selectionValue(1000)}},
		{name: "weight above 1000 is not a value", weight: "1001", want: fontselection.NormalRequest},
		{name: "weight below 1 is not a value", weight: "0.5", want: fontselection.NormalRequest},
		// Values the property grammar does not accept are the initial
		// value.
		{name: "not values", weight: "heavy", stretch: "-10%", sty: "oblique 100deg", want: fontselection.NormalRequest},
		{name: "two percentages are a descriptor range, not a property value", stretch: "50% 90%", want: fontselection.NormalRequest},
		{name: "two angles are a descriptor range, not a property value", sty: "oblique 10deg 20deg", want: fontselection.NormalRequest},
		// bolder and lighter are not resolved against the parent.
		{name: "bolder", weight: "bolder", want: fontselection.NormalRequest},
	} {
		s := NewStyle()
		for prop, v := range map[string]string{"font-weight": c.weight, "font-stretch": c.stretch, "font-style": c.sty} {
			if v != "" {
				s.Set(prop, v)
			}
		}
		if got := s.GetFontSelectionRequest(); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// An @font-face rule's descriptors as FontSelectionCapabilities
// (FontFace::GetFontSelectionCapabilities).
func TestFontFaceRuleGetFontSelectionCapabilities(t *testing.T) {
	normal := fontselection.NormalCapabilities
	with := func(set func(*fontselection.FontSelectionCapabilities)) fontselection.FontSelectionCapabilities {
		c := normal
		set(&c)
		return c
	}
	for _, c := range []struct {
		name string
		rule FontFaceRule
		want fontselection.FontSelectionCapabilities
	}{
		{"no descriptors", FontFaceRule{}, normal},
		{"normal and auto", FontFaceRule{Weight: "normal", Style: "auto", Stretch: "auto"}, normal},
		{"stretch keyword", FontFaceRule{Stretch: "extra-condensed"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Width = selectionRange(62.5, 62.5) })},
		{"stretch percentage", FontFaceRule{Stretch: "80%"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Width = selectionRange(80, 80) })},
		{"stretch range", FontFaceRule{Stretch: "50% 200%"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Width = selectionRange(50, 200) })},
		{"stretch range written backwards is swapped", FontFaceRule{Stretch: "200% 50%"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Width = selectionRange(50, 200) })},
		{"stretch: a keyword is not a range end", FontFaceRule{Stretch: "condensed expanded"}, normal},
		{"stretch: negative percentage", FontFaceRule{Stretch: "-5%"}, normal},
		{"weight bold", FontFaceRule{Weight: "bold"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Weight = selectionRange(700, 700) })},
		{"weight number", FontFaceRule{Weight: "500"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Weight = selectionRange(500, 500) })},
		{"weight range", FontFaceRule{Weight: "300 600"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Weight = selectionRange(300, 600) })},
		{"weight range written backwards is swapped", FontFaceRule{Weight: "600 300"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Weight = selectionRange(300, 600) })},
		{"weight out of [1, 1000]", FontFaceRule{Weight: "1001"}, normal},
		{"weight: bolder is not a descriptor value", FontFaceRule{Weight: "bolder"}, normal},
		{"style italic", FontFaceRule{Style: "italic"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Slope = selectionRange(14, 14) })},
		{"style oblique is the italic slope", FontFaceRule{Style: "oblique"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Slope = selectionRange(14, 14) })},
		{"style oblique with an angle", FontFaceRule{Style: "oblique 30deg"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Slope = selectionRange(30, 30) })},
		{"style oblique with a range", FontFaceRule{Style: "oblique 10deg 30deg"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Slope = selectionRange(10, 30) })},
		{"style oblique range written backwards is swapped", FontFaceRule{Style: "oblique 30deg 10deg"},
			with(func(c *fontselection.FontSelectionCapabilities) { c.Slope = selectionRange(10, 30) })},
		{"style oblique beyond 90deg", FontFaceRule{Style: "oblique 91deg"}, normal},
		{"all three", FontFaceRule{Stretch: "condensed", Style: "italic", Weight: "700"},
			fontselection.FontSelectionCapabilities{Width: selectionRange(75, 75), Slope: selectionRange(14, 14), Weight: selectionRange(700, 700)}},
	} {
		if got := c.rule.GetFontSelectionCapabilities(); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Italic and oblique descriptors stay apart for font-synthesis-style:
// oblique-only although their capabilities are equal. The inputs are those
// of text.normalizeStyleVerbatim's test, which this replaces.
func TestFontFaceRuleIsObliqueStyle(t *testing.T) {
	for style, want := range map[string]bool{
		"normal": false, "italic": false, "oblique": true, "oblique 30deg": true,
		"ITALIC": false, "Oblique": true, "": false, "garbage": false,
	} {
		rule := FontFaceRule{Style: style}
		if got := rule.IsObliqueStyle(); got != want {
			t.Errorf("font-style: %q: IsObliqueStyle = %v, want %v", style, got, want)
		}
	}
	italic, oblique := FontFaceRule{Style: "italic"}, FontFaceRule{Style: "oblique"}
	if italic.GetFontSelectionCapabilities() != oblique.GetFontSelectionCapabilities() {
		t.Errorf("italic and oblique descriptors must have equal capabilities")
	}
}

// The font-stretch descriptor reaches the rule, and the property is
// inherited, initially normal, and set or reset by the font shorthand.
func TestFontStretchPropertyAndDescriptor(t *testing.T) {
	sheet, err := ParseStylesheet(`@font-face { font-family: f; src: url(f.ttf); font-stretch: 50% 90% }`, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(sheet.FontFaces) != 1 || sheet.FontFaces[0].Stretch != "50% 90%" {
		t.Fatalf("font-stretch descriptor not on the rule: %+v", sheet.FontFaces)
	}

	for _, c := range []struct{ font, want string }{
		{"condensed 12px serif", "condensed"},
		{"italic bold ultra-expanded 12px/1 serif", "ultra-expanded"},
		{"12px serif", "normal"},
	} {
		s := NewStyle()
		s.Set("font-stretch", "expanded")
		expandFontProperty(s, c.font)
		if got, _ := s.Get("font-stretch"); got != c.want {
			t.Errorf("font: %s: font-stretch %q, want %q", c.font, got, c.want)
		}
		if got, _ := s.Get("font-size"); got != "12px" {
			t.Errorf("font: %s: font-size %q, want 12px", c.font, got)
		}
	}
}
