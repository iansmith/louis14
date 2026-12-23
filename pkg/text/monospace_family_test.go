package text

import (
	"testing"

	"louis14/pkg/text/fontselection"
)

// The generic monospace family is Liberation Mono in each of its four faces,
// its advance 0.6em as that of the font Chrome has for monospace on the
// wpt.fyi Linux runners (LOU-1315). Courier New is bound to it there as a
// metric-compatible replacement, and louis14 has no other face of Courier.
func TestMonospaceFamilyIsLiberationMono(t *testing.T) {
	fc := DefaultFontConfig()
	italic := slopeRequest(true)
	boldItalic := italic
	boldItalic.Weight = fontselection.BoldWeightValue
	for _, family := range []string{"monospace", "courier", "courier new", "liberation mono"} {
		for _, face := range []struct {
			request fontselection.FontSelectionRequest
			file    string
		}{
			{fontselection.NormalRequest, "LiberationMono-Regular.ttf"},
			{weightRequest(true), "LiberationMono-Bold.ttf"},
			{italic, "LiberationMono-Italic.ttf"},
			{boldItalic, "LiberationMono-BoldItalic.ttf"},
		} {
			if got := fc.FontPathForFamily(family, face.request, true, false); got != bundled(face.file) {
				t.Errorf("%s %+v: font = %q, want %s", family, face.request, got, face.file)
			}
		}
	}
}

// The monospace font of a list none of whose families exist (FontFallbackList
// ends it with FontConfig.FontPath), and of a caller without a family, is
// Liberation Mono as well.
func TestMonospaceFontPathIsLiberationMono(t *testing.T) {
	fc := DefaultFontConfig()
	for _, tc := range []struct {
		bold bool
		file string
	}{{false, "LiberationMono-Regular.ttf"}, {true, "LiberationMono-Bold.ttf"}} {
		if got := fc.FontPath(tc.bold, false, true, false); got != bundled(tc.file) {
			t.Errorf("FontPath(bold %v, mono) = %q, want %s", tc.bold, got, tc.file)
		}
		if got := fc.FontPathForFamily("menlo", weightRequest(tc.bold), true, false); got != bundled(tc.file) {
			t.Errorf("menlo, bold %v: font = %q, want %s", tc.bold, got, tc.file)
		}
	}
}
