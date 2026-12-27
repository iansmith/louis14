package text

import (
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// notoScriptFaces are the Noto families bundled for one script each: those
// Chrome's system fallback finds for the script on the wpt.fyi runners, whose
// image has fonts-noto (wpt tools/docker/Dockerfile). text is of the script,
// and languages are content languages the fonts are fonts of to fontconfig.
var notoScriptFaces = []struct {
	family, regular, bold string
	text                  string
	languages             []string
}{
	{"Noto Kufi Arabic", "NotoKufiArabic-Regular.ttf", "NotoKufiArabic-Bold.ttf", "التدويل", []string{"ar", "fa", "ur"}},
	{"Noto Sans Devanagari", "NotoSansDevanagari-Regular.ttf", "NotoSansDevanagari-Bold.ttf", "हिन्दी", []string{"hi", "mr", "ne"}},
	{"Noto Sans Bengali", "NotoSansBengali-Regular.ttf", "NotoSansBengali-Bold.ttf", "বাংলা", []string{"bn", "as", "mni"}},
	{"Noto Serif Tibetan", "NotoSerifTibetan-Regular.ttf", "NotoSerifTibetan-Bold.ttf", "ལྷ་སའི་སྐད་", []string{"bo", "dz"}},
	{"Noto Sans Thai", "NotoSansThai-Regular.ttf", "NotoSansThai-Bold.ttf", "ภาษาไทย", []string{"th"}},
	{"Noto Sans Lao", "NotoSansLao-Regular.ttf", "NotoSansLao-Bold.ttf", "ພາສາລາວ", []string{"lo"}},
	{"Noto Sans Khmer", "NotoSansKhmer-Regular.ttf", "NotoSansKhmer-Bold.ttf", "ភាសាខ្មែរ", []string{"km"}},
	{"Noto Sans Myanmar", "NotoSansMyanmar-Regular.ttf", "NotoSansMyanmar-Bold.ttf", "မြန်မာစာ", []string{"my", "shn"}},
	// The family has one face, and fontconfig has no orthography of Tai Nüa
	// (tdd), so its font is no font of that language.
	{"Noto Sans Tai Le", "NotoSansTaiLe-Regular.ttf", "NotoSansTaiLe-Regular.ttf", "ᥖᥭᥰᥖᥬᥳ", nil},
}

// notoFamiliesWithoutRow are the families of notoScriptFaces that have no row
// of fallbackFonts yet, for the reasons its comment gives: a family leaves this
// list when its row is added.
var notoFamiliesWithoutRow = []string{"Noto Kufi Arabic", "Noto Serif Tibetan", "Noto Sans Khmer"}

// A Noto family of one script is found by its name, in the face of the
// request's weight, as fontconfig matches it (FontCache::CreateTypeface,
// third_party/blink/renderer/platform/fonts/skia/font_cache_skia.cc:293-295 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). None has an italic face: an
// italic request keeps the upright face. The faces open and have the glyphs
// of their script.
func TestNotoScriptFaces(t *testing.T) {
	fc := DefaultFontConfig()
	for _, tc := range notoScriptFaces {
		checkUprightFacesByWeight(t, fc, tc.family, tc.regular, tc.bold)
		for _, file := range []string{tc.regular, tc.bold} {
			if openFont(bundled(file), kFallbackCoverageFontSize).FontID < 0 {
				t.Errorf("%s does not open: the file is missing from fonts/, or its row from fonts/fonts.csv", file)
				continue
			}
			for _, c := range tc.text {
				if contains, _ := fontCoverage(bundled(file), c); !contains {
					t.Errorf("%s has no glyph for %U", file, c)
				}
			}
		}
	}
}

// Text of these scripts in a font without them is drawn in the script's Noto
// font: the first font of fontconfig's sorted set whose charset has the
// character (gfx::CachedFontSet::GetFallbackFontForChar,
// ui/gfx/font_fallback_linux.cc:441-451 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whatever the content language.
// The face follows the weight, and a monospace text has the same font.
// Text of a script whose family has no row yet has no fallback font for now.
func TestFallbackFontForCharacterNotoScripts(t *testing.T) {
	for _, tc := range notoScriptFaces {
		for _, locale := range append([]string{"", "en", "ja"}, tc.languages...) {
			if slices.Contains(notoFamiliesWithoutRow, tc.family) {
				checkFallbackFonts(t, locale, tc.text, "", "")
				continue
			}
			checkFallbackFonts(t, locale, tc.text, bundled(tc.regular), bundled(tc.bold))
			fc := DefaultFontConfig().WithLocale(locale)
			f := fc.NewFont("sans-serif", fontselection.NormalRequest, false, false, true, css.FontSynthesisStyleAuto)
			r := f.Shape(tc.text, nil, 36, nil)
			if got, want := runFonts(r), []string{bundled(tc.regular)}; !slices.Equal(got, want) {
				t.Errorf("locale %q: run fonts of %q = %v, want %v", locale, tc.text, got, want)
			}
			if ids := glyphIDs(r); slices.Contains(ids, 0) {
				t.Errorf("locale %q: %q has a .notdef glyph: %v", locale, tc.text, ids)
			}
		}
	}
}

// In a language one of the fonts with a row is a font of, system fallback asks that
// font before Liberation Serif (see TestFallbackFontForCharacterByLocale):
// each has U+25CC, as Liberation Serif does. fontconfig matches Pashto,
// Azerbaijani and Kurdish with another font than the Arabic one first, which
// guards the languages of the Arabic row when it is added, and has no Tai Nüa.
func TestFallbackFontForCharacterNotoScriptsByLocale(t *testing.T) {
	const dottedCircle = "\u25CC"
	for _, tc := range notoScriptFaces {
		if slices.Contains(notoFamiliesWithoutRow, tc.family) {
			continue
		}
		for _, locale := range tc.languages {
			checkFallbackFonts(t, locale, dottedCircle, bundled(tc.regular), bundled(tc.bold))
		}
	}
	for _, locale := range []string{"", "en", "ps", "az", "ku", "tdd"} {
		checkFallbackFonts(t, locale, dottedCircle, bundled("LiberationSerif-Regular.ttf"), bundled("LiberationSerif-Bold.ttf"))
	}
}
