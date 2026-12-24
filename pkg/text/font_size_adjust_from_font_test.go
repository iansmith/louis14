package text

import (
	"math"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// The families of sizeAdjustFamilies. The x-height of ahem-ex-500 is 0.5em
// and that of ahem-ex-250 0.25em (WPT fonts, css-fonts).
const (
	ex500Space = "LOU1389-Ex500Space" // ahem-ex-500 for U+0020 only
	ex500      = "LOU1389-Ex500"
	ex250      = "LOU1389-Ex250"
	zeroChWide = "LOU1389-ZeroCh" // a "0" with no advance, U+0020-U+0030
)

func sizeAdjustFamilies(t *testing.T) *FontRegistry {
	fr := NewFontRegistry()
	space := css.UnicodeRange{From: 0x20, To: 0x20}
	registerTestFace(t, fr, ex500Space, "ahem-ex-500.otf", fetchTestFont, space)
	registerTestFace(t, fr, ex500, "ahem-ex-500.otf", fetchTestFont)
	registerTestFace(t, fr, ex250, "ahem-ex-250.otf", fetchTestFont)
	registerTestFace(t, fr, zeroChWide, "ChTestZeroWidthZero.woff", fetchCSSValuesResource,
		css.UnicodeRange{From: 0x20, To: 0x30})
	return fr
}

// styleWithBuiltFont returns a style with the font properties, its font
// built as the cascade builds it.
func styleWithBuiltFont(fc FontConfig, family, adjust string) *css.Style {
	return styleWithBuiltFontAt(fc, "50px", family, adjust)
}

// styleWithBuiltFontAt is styleWithBuiltFont at the font size size.
func styleWithBuiltFontAt(fc FontConfig, size, family, adjust string) *css.Style {
	s := styleWith("font-size", size, "font-family", family, "font-size-adjust", adjust)
	s.UpdateFont(NewCSSFontSelector(fc))
	return s
}

// fontOfStyle is the Font layout and paint shape s's text with.
func fontOfStyle(fc FontConfig, s *css.Style) *Font {
	family, _ := s.Get("font-family")
	return fontOfFamily(fc.WithFontSizeAdjust(s.GetFontSizeAdjust(), s.GetFontSize(), s.UsedFontSize, s.ComputeFontOrientation()), family, fontselection.NormalRequest)
}

// sizeOfCharacter is the size the font that draws c is instantiated at.
func sizeOfCharacter(fc FontConfig, s *css.Style, c rune) float64 {
	return EffectiveFontSize(fontOfStyle(fc, s).FontPathForCharacter(c), s.GetUsedFontSize())
}

// TestFontSizeAdjustFromFontComputedValue: from-font computes to the aspect
// value of the primary font (FontBuilder::UpdateAdjustedSize, core/css/
// resolver/font_builder.cc:378 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :379 @ feb46ee808abee961e9321277b70b55697d3f8ad), 1 for a font without
// the metric (FontSizeFunctions' AspectValue, font_size_functions.cc:126-169
// @ both), and the primary font keeps the computed size. A metric that
// measures 0 resolves to nothing: the style keeps from-font, so a child
// reads its own font. Building the font again reads no aspect value from the
// adjusted font.
func TestFontSizeAdjustFromFontComputedValue(t *testing.T) {
	fc := configWithRegistry(sizeAdjustFamilies(t))
	for _, tc := range []struct {
		family, adjust, want string
	}{
		{ex500, "from-font", "0.5"},
		{ex250, "ex-height from-font", "0.25"},
		{ex500Space + ", " + ex250, "from-font", "0.5"},
		{"Ahem", "cap-height from-font", "cap-height 0.8"},
		{"serif", "ic-width from-font", "ic-width 1"},
		{zeroChWide, "ch-width from-font", "ch-width from-font"},
		{ex500, "none", "none"},
	} {
		s := styleWithBuiltFont(fc, tc.family, tc.adjust)
		for build := 1; build <= 2; build++ {
			got, _ := s.Get("font-size-adjust")
			if got != tc.want || s.GetUsedFontSize() != 50 {
				t.Errorf("%s / %s, build %d: font-size-adjust = %q at %vpx, want %q at 50px",
					tc.family, tc.adjust, build, got, s.GetUsedFontSize(), tc.want)
			}
			s.UpdateFont(nil)
		}
	}
}

// TestFontSizeAdjustAspectValueDoesNotDependOnTheSize: the aspect value is a
// ratio of the font's metric to the size the metric is measured at (AspectValue,
// core/css/font_size_functions.cc:126-169 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
// feb46ee808abee961e9321277b70b55697d3f8ad), so from-font computes to one value
// at a fractional computed size as at any other.
func TestFontSizeAdjustAspectValueDoesNotDependOnTheSize(t *testing.T) {
	fc := configWithRegistry(sizeAdjustFamilies(t))
	for _, tc := range []struct {
		family, adjust string
		want           float64
	}{
		{ex500, "from-font", 0.5},
		{"Ahem", "cap-height from-font", 0.8},
	} {
		for _, size := range []string{"12.6px", "13.333px"} {
			s := styleWithBuiltFontAt(fc, size, tc.family, tc.adjust)
			if got := s.GetFontSizeAdjust(); got.FromFont || math.Abs(got.Value-tc.want) > 0.003 {
				value, _ := s.Get("font-size-adjust")
				t.Errorf("%s / %s at %s computes to %q, want %v", tc.family, tc.adjust, size, value, tc.want)
			}
		}
	}
}

// TestFontSizeAdjustSizesEachFontOfTheList: an @font-face face
// (CSSFontFace::GetFontData, core/css/css_font_face.cc:174-184 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :178 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and a generic family
// (CSSFontSelector::GetFontData, css_font_selector.cc:247-266 @ both),
// the standard font after the list among them, are sized by their own aspect
// value: value / aspect x computed size (FontSizeFunctions'
// MetricsMultiplierAdjustedFontSize, font_size_functions.cc:281-301 @
// both). A family named by name, the system's fallback font and a font whose
// aspect value is 0 are instantiated at the primary font's used size
// (FontFallbackList::GetFontData, platform/fonts/font_fallback_list.cc:
// 168-174 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFontSizeAdjustSizesEachFontOfTheList(t *testing.T) {
	fc := configWithRegistry(sizeAdjustFamilies(t))
	serif := fc.resolveBuiltinFamily("serif", false, false)
	serifEx := FontXHeightFromFont(50, serif) / 50
	ownSerif := 0.5 / serifEx * 50 // 54.5px
	for _, tc := range []struct {
		name, family, adjust string
		c                    rune
		want                 float64
	}{
		{"generic family", ex500Space + ", serif", "from-font", 'a', ownSerif},
		{"generic family, a number", ex500Space + ", serif", "0.5", 'a', ownSerif},
		{"the primary font", ex500Space + ", serif", "from-font", ' ', 50},
		{"standard font after the list", ex500Space, "from-font", 'a', ownSerif},
		{"second @font-face", ex500Space + ", " + ex250, "from-font", 'X', 100},
		{"second @font-face, a number", ex500Space + ", " + ex250, "1", 'X', 200},
		{"named family", ex500Space + ", Liberation Serif", "from-font", 'a', 50},
		{"quoted generic keyword", ex500Space + `, "serif"`, "from-font", 'a', 50},
		{"named family, a number", ex500Space + ", Liberation Serif", "1", 'a', 100},
		{"primary without the metric measured", zeroChWide + ", serif", "ch-width 1", 'a', 100},
		{"primary without the metric measured, from-font", zeroChWide + ", serif", "ch-width from-font", 'a', 50},
		{"none", ex500Space + ", serif", "none", 'a', 50},
	} {
		s := styleWithBuiltFont(fc, tc.family, tc.adjust)
		if got := sizeOfCharacter(fc, s, tc.c); math.Abs(got-tc.want) > 1e-3 {
			t.Errorf("%s (%s / %s): %q at %vpx, want %vpx", tc.name, tc.family, tc.adjust, tc.c, got, tc.want)
		}
	}

	// The system's fallback font for a character no font of the list has stays
	// at the primary font's used size. Only shaping reaches it.
	fallback := styleWithBuiltFont(fc, ex500Space+", serif", "from-font")
	run := fontOfStyle(fc, fallback).Shape("水", nil, fallback.GetUsedFontSize(), nil).Runs[0]
	if size := EffectiveFontSize(run.FontPath, fallback.GetUsedFontSize()); run.FontPath == unsizedFontPath(serif) || size != 50 {
		t.Errorf("system fallback: %s at %vpx, want a font other than serif at 50px", run.FontPath, size)
	}

	// A fallback face whose aspect value is 0 keeps the primary font's size.
	s := styleWithBuiltFont(fc, ex500Space+", "+zeroChWide, "ch-width 1")
	if got, want := sizeOfCharacter(fc, s, '0'), s.GetUsedFontSize(); got != want {
		t.Errorf("fallback with a zero aspect: %vpx, want the primary font's %vpx", got, want)
	}

	// The shaper shapes each character at its font's size.
	s = styleWithBuiltFont(fc, ex500Space+", serif", "from-font")
	got := fontOfStyle(fc, s).Shape("aaaa", nil, s.GetUsedFontSize(), nil).Width
	want := fontOfFamily(fc, "serif", fontselection.NormalRequest).Shape("aaaa", nil, ownSerif, nil).Width
	if math.Abs(got-want) > 1e-3 {
		t.Errorf("shaped width = %v, want %v, serif at %vpx", got, want, ownSerif)
	}
}

// TestFontSizeAdjustFontsKeyedByValueAndMetric: two lists that differ in
// their metric, or in being adjusted at all, do not share shape results.
func TestFontSizeAdjustFontsKeyedByValueAndMetric(t *testing.T) {
	fc := configWithRegistry(sizeAdjustFamilies(t))
	seen := map[uint32]string{}
	for _, adjust := range []string{"none", "ex-height 0.5", "ch-width 0.5"} {
		key := fontOfStyle(fc, styleWithBuiltFont(fc, ex500Space+", serif", adjust)).cacheKeyID()
		if other, ok := seen[key]; ok {
			t.Errorf("font-size-adjust %q and %q have one cache key", other, adjust)
		}
		seen[key] = adjust
	}
}
