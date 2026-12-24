package text

import (
	"path/filepath"
	"testing"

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
	const (
		regular = "NotoSansCJKsc-Regular.otf"
		bold    = "NotoSansCJKsc-Bold.otf"
	)
	for _, family := range []string{"Noto Sans CJK JP", "Noto Sans CJK KR", "Noto Sans CJK SC", "noto sans cjk tc"} {
		checkUprightFacesByWeight(t, fc, family, regular, bold)
	}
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

// The bold face is one the font provider can open (fonts/fonts.csv lists
// it), and it is not the regular one: its Latin letters are wider.
func TestNotoSansCJKBoldFaceOpens(t *testing.T) {
	fc := DefaultFontConfig()
	regular := fc.FontPathForFamily("Noto Sans CJK SC", weightRequest(false), false, false)
	bold := fc.FontPathForFamily("Noto Sans CJK SC", weightRequest(true), false, false)
	if id := openFont(bold, 40).FontID; id < 0 {
		t.Fatalf("%s does not open", filepath.Base(bold))
	}
	const latin = "Hamburgefonstiv"
	regularWidth, _ := MeasureText(latin, 40, regular, nil)
	boldWidth, _ := MeasureText(latin, 40, bold, nil)
	if boldWidth.LessEqual(regularWidth) {
		t.Errorf("%q at 40px: %v in %s, %v in %s; the bold face is wider", latin, boldWidth, filepath.Base(bold), regularWidth, filepath.Base(regular))
	}
}
