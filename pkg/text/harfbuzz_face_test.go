package text

import (
	"louis14/pkg/css"
	"path/filepath"
	"testing"
)

// TestHarfBuzzFace_ReRegisterReplacesVerticalData (LOU-424): registering an
// @font-face under a family and variant that already have another file
// gives the vertical data of the new face, and leaves the first face its
// own. Each file has its own synthetic font path (registeredFontFamily), so
// vertical data cached by path cannot keep one face's tables for another
// and leak them across reftests that reuse a family name.
func TestHarfBuzzFace_ReRegisterReplacesVerticalData(t *testing.T) {
	hasVerticalMetrics := func(path string) bool {
		return fontPlatformData{fontPath: path, size: 20}.GetHarfBuzzFace().VerticalData().HasVerticalMetrics()
	}
	fr := NewFontRegistry()
	first := registerTestFace(t, fr, "LOU424-Swap", "ExTest.woff", fetchCSSValuesResource)
	if hasVerticalMetrics(first) {
		t.Fatal("ExTest: HasVerticalMetrics = true, want false")
	}
	second := registerTestFace(t, fr, "LOU424-Swap", "ChTestShortZero.woff", fetchCSSValuesResource)
	if second == first {
		t.Fatalf("re-registration with another file kept the path %q", first)
	}
	if !hasVerticalMetrics(second) {
		t.Error("after re-registering ChTestShortZero: HasVerticalMetrics = false, want true")
	}
	if hasVerticalMetrics(first) {
		t.Error("ExTest after ChTestShortZero was registered under its family: HasVerticalMetrics = true, want false")
	}
}

// TestHarfBuzzFace_VerticalDataIgnoresAscentOverride (LOU-424): the height
// fallback of a font with no vmtx is FontMetrics::Height() of the font's own
// metrics — HarfBuzzFontData::UpdateFallbackMetricsAndScale calls
// AscentDescentWithHacks with no ascent/descent override (platform/fonts/
// shaping/harfbuzz_font_data.h:62-69 @
// 5992657f556bcd9d207a4aca187488462f027cab) — so an @font-face
// ascent-override does not change the upright "0" advance. Liberation Serif
// (no vmtx) is registered as an @font-face so it can carry an override; its
// native Height at 20px differs from 1em, so the assertion also discriminates
// the old 1em stand-in.
func TestHarfBuzzFace_VerticalDataIgnoresAscentOverride(t *testing.T) {
	fr := NewFontRegistry()
	ascent := 1.5
	p, err := fr.RegisterFontFace(css.FontFaceRule{Family: "LOU424-Override", AscentOverride: &ascent}, "LiberationSerif-Regular.ttf", fetchTestFont)
	if err != nil {
		t.Fatal(err)
	}
	// The native height fallback at 20px: 18 + 4 = 22 (hhea 1825/-443 at
	// upem 2048, TestAscentDescentWithHacks_HeightFallback).
	const want = 22.0
	if overridden := FontAscentFromFont(20, p, fr) + FontDescentFromFont(20, p, fr); overridden == want {
		t.Fatalf("fixture: the ascent-override must change the registry ascent (%v)", overridden)
	}
	f := createFontWith(NewCSSFontSelector(configWithRegistry(fr)), "20px", "LOU424-Override",
		"writing-mode", "vertical-rl", "text-orientation", "upright")
	if f.ZeroWidth != want {
		t.Errorf("upright ZeroWidth = %v, want the native Height %v (no ascent-override)", f.ZeroWidth, want)
	}
}

// The line and paragraph separators are shaped as a space, whatever glyph
// the font has for them (HarfBuzzGetGlyph, platform/fonts/shaping/
// harfbuzz_face.cc:103-113 @ a9f50e52; WPT css-fonts/separators.html).
func TestLineAndParagraphSeparatorsShapeAsSpace(t *testing.T) {
	fonts := DefaultFontConfig()
	for _, path := range []string{fonts.Regular, fonts.Ahem} {
		space, _ := MeasureText("V O", 30, path, nil)
		for _, sep := range "\u2028\u2029" {
			if got, _ := MeasureText("V"+string(sep)+"O", 30, path, nil); got != space {
				t.Errorf("%s: V%UO is %v wide, want the %v of \"V O\"", filepath.Base(path), sep, got, space)
			}
		}
	}
}
