package text

import (
	"louis14/pkg/css"
	"os"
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

// glyphKind is what harfBuzzGetGlyph answers.
type glyphKind string

const (
	none      glyphKind = "none"      // false: the font has no glyph
	found     glyphKind = "found"     // the font's glyph
	unmatched glyphKind = "unmatched" // kUnmatchedVsGlyphId
)

func glyphKindOf(data *harfBuzzFontData, c, vs rune, mode variationSelectorMode) glyphKind {
	switch glyph, ok := data.harfBuzzGetGlyph(c, vs, mode); {
	case !ok || glyph == 0:
		return none
	case glyph == kUnmatchedVsGlyphId:
		return unmatched
	}
	return found
}

// Each branch of HarfBuzzGetGlyph (platform/fonts/shaping/harfbuzz_face.cc:
// 88-229), after the cases of harfbuzz_face_test.cc:104-250 beside it, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestHarfBuzzGetGlyph(t *testing.T) {
	const noVs = 0
	for _, tc := range []struct {
		name string
		file string
		c    string
		vs   rune
		mode variationSelectorMode
		want glyphKind
	}{
		{"sequence in cmap 14", cjkFontWithVs, mugwort, 0xFE00, kUseSpecifiedVariationSelector, found},
		{"sequence in cmap 14, selectors ignored", cjkFontWithVs, mugwort, 0xFE00, kIgnoreVariationSelector, found},
		{"ideographic sequence with the default glyph", cjkFontWithVs, mugwort, 0xE0100, kUseSpecifiedVariationSelector, found},
		{"math sequence in cmap 14", mathFontWithVs, emptySet, 0xFE00, kUseSpecifiedVariationSelector, found},
		{"base character only", cjkFontWithBaseCharOnly, mugwort, 0xFE00, kUseSpecifiedVariationSelector, unmatched},
		{"base character only, ideographic", cjkFontWithBaseCharOnly, mugwort, 0xE0101, kUseSpecifiedVariationSelector, unmatched},
		{"base character only, math", mathFontWithBaseCharOnly, emptySet, 0xFE00, kUseSpecifiedVariationSelector, unmatched},
		{"base character only, selectors ignored", cjkFontWithBaseCharOnly, mugwort, 0xFE00, kIgnoreVariationSelector, none},
		{"base character only, no selector", cjkFontWithBaseCharOnly, mugwort, noVs, kUseSpecifiedVariationSelector, found},
		{"no sequence", cjkFontWithBaseCharOnly, mugwort, 0xFE05, kUseSpecifiedVariationSelector, none},
		{"no base character", mathFontWithVs, "\uFF01", 0xFE01, kUseSpecifiedVariationSelector, none},

		{"emoji forced on a monochrome font", monoEmojiFont, shakingFace, noVs, kForceVariationSelector16, unmatched},
		{"emoji forced on a colour font", colorEmojiFont, shakingFace, noVs, kForceVariationSelector16, found},
		{"text forced on a monochrome font", monoEmojiFont, shakingFace, noVs, kForceVariationSelector15, found},
		{"text forced on a colour font", colorEmojiFont, shakingFace, noVs, kForceVariationSelector15, unmatched},
		{"default emoji on a monochrome font", monoEmojiFont, shakingFace, noVs, kUseUnicodeDefaultPresentation, unmatched},
		{"default emoji on a colour font", colorEmojiFont, shakingFace, noVs, kUseUnicodeDefaultPresentation, found},
		{"default text on a monochrome font", monoEmojiFont, infoSource, noVs, kUseUnicodeDefaultPresentation, found},
		{"default text on a colour font", colorEmojiFont, infoSource, noVs, kUseUnicodeDefaultPresentation, unmatched},
		{"no selector on a colour font", colorEmojiFont, infoSource, noVs, kUseSpecifiedVariationSelector, found},

		{"selector before the property, monochrome", monoEmojiFont, shakingFace, variationSelector15, kForceVariationSelector16, found},
		{"selector before the property, colour", colorEmojiFont, shakingFace, variationSelector15, kForceVariationSelector16, unmatched},

		// Without a cmap 14 the colour tables tell the presentation.
		{"right presentation without cmap 14", emojiFontWithBaseCharOnly, shakingFace, variationSelector15, kUseSpecifiedVariationSelector, found},
		{"wrong presentation without cmap 14", emojiFontWithBaseCharOnly, shakingFace, variationSelector16, kUseSpecifiedVariationSelector, unmatched},
	} {
		_, paths, fc := variationSequenceFonts(t, tc.file)
		data := harfBuzzFontDataForPath(fc.Registry, paths[0])
		if data == nil {
			t.Fatalf("%s: no font data", tc.file)
		}
		got := glyphKindOf(data, []rune(tc.c)[0], tc.vs, tc.mode)
		if got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

// Letters, spaces and the separators are no emoji, so the property leaves
// them; a digit is an emoji character, so Blink looks it up with the forced
// selector too (Character::IsEmoji, harfbuzz_face.cc:138-141 @ the same SHA).
func TestHarfBuzzGetGlyphOfTextWithFontVariantEmoji(t *testing.T) {
	data := harfBuzzFontDataForPath(nil, bundled("LiberationSerif-Regular.ttf"))
	if data == nil {
		t.Fatal("no font data")
	}
	for _, mode := range []variationSelectorMode{kUseSpecifiedVariationSelector, kForceVariationSelector15, kForceVariationSelector16, kUseUnicodeDefaultPresentation} {
		for _, c := range "a \u03B1\u2028" {
			if got := glyphKindOf(data, c, 0, mode); got != found {
				t.Errorf("mode %d: glyph of %U %s, want found", mode, c, got)
			}
		}
		want := found
		if mode == kForceVariationSelector16 {
			want = unmatched
		}
		if got := glyphKindOf(data, '1', 0, mode); got != want {
			t.Errorf("mode %d: glyph of 1 %s, want %s", mode, got, want)
		}
	}
}

// A file that is no font is read once; one that is not there may be another
// registry's font, so that is not remembered.
func TestHarfBuzzFontDataForPathRemembersUnreadableFont(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "Broken-Regular.ttf")
	if harfBuzzFontDataForPath(nil, broken) != nil {
		t.Error("a missing file has data")
	}
	if _, ok := harfBuzzFontDataByPath.Load(broken); ok {
		t.Error("a missing file is remembered")
	}
	if err := os.WriteFile(broken, []byte("no font"), 0o644); err != nil {
		t.Fatal(err)
	}
	if harfBuzzFontDataForPath(nil, broken) != nil {
		t.Error("a file that is no font has data")
	}
	if _, ok := harfBuzzFontDataByPath.Load(broken); !ok {
		t.Error("a file that is no font is not remembered")
	}
}
