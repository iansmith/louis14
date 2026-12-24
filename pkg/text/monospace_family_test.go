package text

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// The generic monospace family, and Courier and Courier New with it, is
// Liberation Mono in each of its four faces (LOU-1210; see
// resolveBuiltinFamily).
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

// The monospace font of a caller without a family is Liberation Mono as
// well. A list none of whose families exist has the standard font, whatever
// the caller says of the family: FontFallbackList ends every list with it
// (TestFontFallbackListEndsWithTheStandardFont).
func TestMonospaceFontPathIsLiberationMono(t *testing.T) {
	fc := DefaultFontConfig()
	for _, tc := range []struct {
		bold           bool
		file, standard string
	}{
		{false, "LiberationMono-Regular.ttf", "LiberationSerif-Regular.ttf"},
		{true, "LiberationMono-Bold.ttf", "LiberationSerif-Bold.ttf"},
	} {
		if got := fc.FontPath(tc.bold, false, true, false); got != bundled(tc.file) {
			t.Errorf("FontPath(bold %v, mono) = %q, want %s", tc.bold, got, tc.file)
		}
		if got := fc.FontPathForFamily("menlo", weightRequest(tc.bold), true, false); got != bundled(tc.standard) {
			t.Errorf("menlo, bold %v: font = %q, want %s", tc.bold, got, tc.standard)
		}
	}
}

// Which face a family list loads is the matching of its names, apart from
// whether the list is the lone generic monospace
// (css.Style.IsMonospaceFamily): a name that only contains "mono" is a
// missing family, which leaves the standard font, as
// standard-font-family.html has it (LOU-1176).
func TestMonospaceFaceIsMatchedByName(t *testing.T) {
	fc := DefaultFontConfig()
	for _, tc := range []struct{ family, file string }{
		{`monospace`, "LiberationMono-Regular.ttf"},
		{`monospace, serif`, "LiberationMono-Regular.ttf"},
		{`monospace, monospace`, "LiberationMono-Regular.ttf"},
		{`"Courier New"`, "LiberationMono-Regular.ttf"},
		{`"Some Mono Face", monospace`, "LiberationMono-Regular.ttf"},
		{`serif, monospace`, "LiberationSerif-Regular.ttf"},
		{`".SF NS Mono"`, "LiberationSerif-Regular.ttf"},
		{`".SF UI Mono"`, "LiberationSerif-Regular.ttf"},
		{`Consolas`, "LiberationSerif-Regular.ttf"},
		{`"My Monospace Face", sans-serif`, "LiberationSans-Regular.ttf"},
	} {
		style := css.NewStyle()
		style.Set("font-family", tc.family)
		got := fc.FontPathForFamily(tc.family, fontselection.NormalRequest, style.IsMonospaceFamily(), false)
		if got != bundled(tc.file) {
			t.Errorf("font-family: %s: font = %q, want %s", tc.family, got, tc.file)
		}
	}
}
