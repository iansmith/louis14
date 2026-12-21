package text

import (
	"path/filepath"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// A face that is not italic, chosen for an italic request, is drawn
// slanted unless font-synthesis-style forbids it
// (FontCache::CreateFontPlatformData, platform/fonts/skia/
// font_cache_skia.cc:341-345 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSyntheticItalic(t *testing.T) {
	fc := DefaultFontConfig()
	normal, italic := slopeRequest(false), slopeRequest(true)
	boldItalic := italic
	boldItalic.Weight = fontselection.BoldWeightValue
	steeper := normal
	steeper.Slope = fontselection.NewFontSelectionValue(30)
	cjk := fc.FontPathForFamily("Noto Sans CJK JP", italic, false, false)
	cjkBold := fc.FontPathForFamily("Noto Sans CJK JP", boldItalic, false, false)
	serifItalic := fc.FontPathForFamily("serif", italic, false, false)
	for _, tc := range []struct {
		name    string
		path    string
		request fontselection.FontSelectionRequest
		synth   css.FontSynthesisStyleValue
		want    bool
	}{
		{"italic of a family without an italic face", cjk, italic, css.FontSynthesisStyleAuto, true},
		{"bold italic of that family", cjkBold, boldItalic, css.FontSynthesisStyleAuto, true},
		{"not italic", cjk, normal, css.FontSynthesisStyleAuto, false},
		{"font-synthesis-style: none", cjk, italic, css.FontSynthesisStyleNone, false},
		{"font-synthesis-style: oblique-only", cjk, italic, css.FontSynthesisStyleObliqueOnly, false},
		{"an oblique angle that is not italic's", cjk, steeper, css.FontSynthesisStyleAuto, false},
		{"an italic face", serifItalic, italic, css.FontSynthesisStyleAuto, false},
		{"an italic face of monospace", fc.FontPathForFamily("monospace", italic, true, false), italic, css.FontSynthesisStyleAuto, false},
		{"Ahem, which has no italic face", fc.FontPathForFamily("Ahem", italic, false, true), italic, css.FontSynthesisStyleAuto, true},
	} {
		if got := SyntheticItalic(tc.path, tc.request, tc.synth); got != tc.want {
			t.Errorf("%s (%s): synthetic italic %v, want %v", tc.name, filepath.Base(tc.path), got, tc.want)
		}
	}
}
