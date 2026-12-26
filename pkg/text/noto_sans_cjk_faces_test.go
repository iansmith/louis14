package text

import (
	"path/filepath"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// A bold request for a Noto Sans CJK family takes the family's bold face,
// as fontconfig matches the bold face of the family it matched
// (FontCache::CreateTypeface hands the request's SkFontStyle to
// SkFontMgr::legacyMakeTypeface,
// third_party/blink/renderer/platform/fonts/skia/font_cache_skia.cc:279-285 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The family has no italic face:
// an italic request keeps the upright face of its weight.
func TestNotoSansCJKFaceByWeight(t *testing.T) {
	fc := DefaultFontConfig()
	for _, face := range notoSansCJKTestFaces {
		checkUprightFacesByWeight(t, fc, face.family, face.regular, face.bold)
	}
}

// notoSansCJKTestFaces are the four Noto Sans CJK families, their files and
// a content language of each. Each region has its own glyph shapes and places
// its punctuation and emphasis marks its own way.
var notoSansCJKTestFaces = []struct{ family, locale, regular, bold string }{
	{"Noto Sans CJK JP", "ja", "NotoSansCJKjp-Regular.otf", "NotoSansCJKjp-Bold.otf"},
	{"Noto Sans CJK KR", "ko", "NotoSansCJKkr-Regular.otf", "NotoSansCJKkr-Bold.otf"},
	{"Noto Sans CJK SC", "zh-CN", "NotoSansCJKsc-Regular.otf", "NotoSansCJKsc-Bold.otf"},
	{"noto sans cjk tc", "zh-TW", "NotoSansCJKtc-Regular.otf", "NotoSansCJKtc-Bold.otf"},
}

// checkUprightFacesByWeight checks the faces of a family that has no italic
// one: the regular and the bold file, for an italic request too.
func checkUprightFacesByWeight(t *testing.T, fc FontConfig, family, regular, bold string) {
	t.Helper()
	italic := func(request fontselection.FontSelectionRequest) fontselection.FontSelectionRequest {
		request.Slope = slopeRequest(true).Slope
		return request
	}
	for _, tc := range []struct {
		name    string
		request fontselection.FontSelectionRequest
		want    string
	}{
		{"normal", weightRequest(false), regular},
		{"bold", weightRequest(true), bold},
		{"italic", italic(weightRequest(false)), regular},
		{"bold italic", italic(weightRequest(true)), bold},
	} {
		if got := filepath.Base(fc.FontPathForFamily(family, tc.request, false, false)); got != tc.want {
			t.Errorf("%s, %s: %s, want %s", family, tc.name, got, tc.want)
		}
	}
}

// Each face is one the font provider can open (fonts/fonts.csv lists it),
// and the bold one is not the regular one: its Latin letters are wider.
func TestNotoSansCJKFacesOpen(t *testing.T) {
	fc := DefaultFontConfig()
	const latin = "Hamburgefonstiv"
	for _, face := range notoSansCJKTestFaces {
		regular := fc.FontPathForFamily(face.family, weightRequest(false), false, false)
		bold := fc.FontPathForFamily(face.family, weightRequest(true), false, false)
		for _, path := range []string{regular, bold} {
			if id := openFont(path, 40).FontID; id < 0 {
				t.Errorf("%s: %s does not open", face.family, filepath.Base(path))
			}
		}
		regularWidth, _ := MeasureText(latin, 40, regular, nil)
		boldWidth, _ := MeasureText(latin, 40, bold, nil)
		if boldWidth.LessEqual(regularWidth) {
			t.Errorf("%q at 40px: %v in %s, %v in %s; the bold face is wider", latin, boldWidth, filepath.Base(bold), regularWidth, filepath.Base(regular))
		}
	}
}

// The standard font and sans-serif of Japanese, Korean and Chinese text are
// the Noto Sans CJK face of the content language's script, bold included
// (FontSelector::FamilyNameFromSettings,
// third_party/blink/renderer/platform/fonts/font_selector.cc:72-82 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestGenericFamilyCJKFaceByContentLanguage(t *testing.T) {
	for _, face := range notoSansCJKTestFaces {
		t.Run(face.locale, func(t *testing.T) {
			fc := DefaultFontConfig().WithLocale(face.locale)
			for _, family := range []string{css.InitialFontFamily, "sans-serif"} {
				checkUprightFacesByWeight(t, fc, family, face.regular, face.bold)
			}
		})
	}
}
