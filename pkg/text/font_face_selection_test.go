package text

import (
	"os"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// selectionFetcher serves Ahem for "ahem.ttf" and the bundled bold face for
// every other URL.
func selectionFetcher(t *testing.T) FontFetcher {
	t.Helper()
	ahem, err := os.ReadFile(DefaultFontConfig().Ahem)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.ReadFile(DefaultFontConfig().Bold)
	if err != nil {
		t.Fatal(err)
	}
	return func(url string) ([]byte, error) {
		if url == "ahem.ttf" {
			return ahem, nil
		}
		return other, nil
	}
}

func mustRegister(t *testing.T, fr *FontRegistry, rule css.FontFaceRule, url string, fetch FontFetcher) string {
	t.Helper()
	path, err := fr.RegisterFontFace(rule, url, fetch)
	if err != nil {
		t.Fatalf("RegisterFontFace(%+v, %s): %v", rule, url, err)
	}
	return path
}

// ratio is a metric override descriptor's value.
func ratio(v float64) *float64 { return &v }

func weightOf(weight float64) fontselection.FontSelectionRequest {
	r := fontselection.NormalRequest
	r.Weight = fontselection.NewFontSelectionValue(weight)
	return r
}

func widthOf(width float64) fontselection.FontSelectionRequest {
	r := fontselection.NormalRequest
	r.Width = fontselection.NewFontSelectionValue(width)
	return r
}

// A family's face is chosen by FontSelectionAlgorithm over the faces'
// capabilities (FontFaceCache::Get, core/css/font_face_cache.cc:203-213 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whatever order the rules are
// in. Numeric weights are weights: 400 and 500 are different faces, which
// the normal-or-bold matcher this replaces took for equals.
func TestLookupMatchesNumericWeight(t *testing.T) {
	fetch := selectionFetcher(t)
	for _, order := range [][]string{{"400", "500", "700"}, {"700", "500", "400"}} {
		fr := NewFontRegistry()
		paths := map[string]string{}
		for i, w := range order {
			// Every face has its own ascent-override, so every path
			// differs although two faces are one file.
			url := "other.ttf"
			if i == 0 {
				url = "ahem.ttf"
			}
			paths[w] = mustRegister(t, fr, css.FontFaceRule{Family: "Weights", Weight: w, AscentOverride: ratio(float64(i + 1))}, url, fetch)
		}
		for _, c := range []struct {
			request float64
			want    string
		}{
			{400, "400"}, {500, "500"}, {700, "700"},
			// Below 400: lighter weights, then heavier ones.
			{300, "400"},
			// 450 is in [400, 500]: up to 500 first.
			{450, "500"},
			// Above 500: heavier weights first.
			{600, "700"}, {900, "700"},
		} {
			if got := fr.Lookup("Weights", weightOf(c.request)); got != paths[c.want] {
				t.Errorf("declared %v, font-weight %v: %q, want the %s face %q", order, c.request, got, c.want, paths[c.want])
			}
		}
	}
}

// font-stretch chooses among faces by their width, before slope and weight
// (FontSelectionAlgorithm::IsBetterMatchForRequest,
// platform/fonts/font_selection_algorithm.cc:137-159 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestLookupMatchesWidth(t *testing.T) {
	fetch := selectionFetcher(t)
	for _, condensedFirst := range []bool{true, false} {
		fr := NewFontRegistry()
		var condensed, expandedBold string
		register := func(isCondensed bool) {
			if isCondensed {
				condensed = mustRegister(t, fr, css.FontFaceRule{Family: "Widths", Stretch: "condensed"}, "ahem.ttf", fetch)
			} else {
				expandedBold = mustRegister(t, fr, css.FontFaceRule{Family: "Widths", Stretch: "expanded", Weight: "bold"}, "other.ttf", fetch)
			}
		}
		register(condensedFirst)
		register(!condensedFirst)
		for _, c := range []struct {
			request fontselection.FontSelectionRequest
			want    string
			name    string
		}{
			{widthOf(75), condensed, "condensed"},
			{widthOf(125), expandedBold, "expanded"},
			// Normal or narrower: narrower faces first.
			{widthOf(100), condensed, "normal"},
			{widthOf(87.5), condensed, "semi-condensed"},
			// Wider than normal: wider faces first.
			{widthOf(112.5), expandedBold, "semi-expanded"},
			// Width decides before weight: a bold request still takes the
			// regular condensed face.
			{fontselection.FontSelectionRequest{Width: fontselection.NewFontSelectionValue(75), Weight: fontselection.BoldWeightValue}, condensed, "bold condensed"},
		} {
			if got := fr.Lookup("Widths", c.request); got != c.want {
				t.Errorf("condensed first %v, %s: %q, want %q", condensedFirst, c.name, got, c.want)
			}
		}
	}
}

// The family is skipped for a character none of the selected faces covers,
// although a face of other capabilities covers it: the faces of the
// capabilities FontSelectionAlgorithm chose are the family's font for the
// request (CSSSegmentedFontFace, one per capabilities,
// core/css/font_face_cache.cc:227-260), and a character outside all their
// ranges goes to the next family (FontFallbackList::
// DeterminePrimarySimpleFontDataCore skips a segmented face without the
// character, platform/fonts/font_fallback_list.cc:88-115 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestLookupSkipsFamilyWhoseSelectedFacesLackTheCharacter(t *testing.T) {
	fetch := selectionFetcher(t)
	fr := NewFontRegistry()
	regular := mustRegister(t, fr, css.FontFaceRule{Family: "Skipped"}, "ahem.ttf", fetch)
	boldOnlyA := mustRegister(t, fr, css.FontFaceRule{Family: "Skipped", Weight: "bold", UnicodeRanges: []css.UnicodeRange{{From: 'A', To: 'A'}}}, "other.ttf", fetch)

	bold := weightOf(700)
	if got := fr.LookupForCodepoint("Skipped", 'A', bold, css.FontSynthesisStyleAuto); got != boldOnlyA {
		t.Errorf("bold A: %q, want the bold face %q", got, boldOnlyA)
	}
	if got := fr.LookupForCodepoint("Skipped", 'X', bold, css.FontSynthesisStyleAuto); got != "" {
		t.Errorf("bold X: %q, want no face (the bold face does not cover X; the regular face %q is not the request's)", got, regular)
	}
	if got := fr.LookupForCodepoint("Skipped", 'X', fontselection.NormalRequest, css.FontSynthesisStyleAuto); got != regular {
		t.Errorf("regular X: %q, want %q", got, regular)
	}
	// Without a character the lookup is for the family's primary font and
	// never fails for a declared family: none of the bold faces contains
	// a space, so it is the last declared of them.
	if got := fr.Lookup("Skipped", bold); got != boldOnlyA {
		t.Errorf("bold, no character: %q, want %q", got, boldOnlyA)
	}
}

// Two @font-face rules naming the same file are two faces: each keeps its
// own unicode-range, metric overrides and feature settings. Keyed by the
// file's path they overwrote each other. No Blink analog for the paths: a
// Blink FontFace owns its descriptors (core/css/font_face.h).
func TestRegisterFontFaceSameFileKeepsOwnDescriptors(t *testing.T) {
	fetch := selectionFetcher(t)

	t.Run("unicode-range", func(t *testing.T) {
		fr := NewFontRegistry()
		onlyA := mustRegister(t, fr, css.FontFaceRule{Family: "SameFile", UnicodeRanges: []css.UnicodeRange{{From: 'A', To: 'A'}}}, "ahem.ttf", fetch)
		onlyB := mustRegister(t, fr, css.FontFaceRule{Family: "SameFile", UnicodeRanges: []css.UnicodeRange{{From: 'B', To: 'B'}}}, "ahem.ttf", fetch)
		for cp, want := range map[rune]string{'A': onlyA, 'B': onlyB, 'C': ""} {
			if got := fr.LookupForCodepoint("SameFile", cp, fontselection.NormalRequest, css.FontSynthesisStyleAuto); got != want {
				t.Errorf("%c: %q, want %q", cp, got, want)
			}
		}
	})

	t.Run("metric overrides", func(t *testing.T) {
		fr := NewFontRegistry()
		regular := mustRegister(t, fr, css.FontFaceRule{Family: "SameFile", AscentOverride: ratio(0.5)}, "ahem.ttf", fetch)
		bold := mustRegister(t, fr, css.FontFaceRule{Family: "SameFile", Weight: "bold", AscentOverride: ratio(2)}, "ahem.ttf", fetch)
		if regular == bold {
			t.Fatalf("both rules resolve to one path %q", regular)
		}
		if got := fr.MetricsOverrideForPath(regular).Ascent; got == nil || *got != 0.5 {
			t.Errorf("regular face ascent-override %v, want 0.5", got)
		}
		if got := fr.MetricsOverrideForPath(bold).Ascent; got == nil || *got != 2 {
			t.Errorf("bold face ascent-override %v, want 2", got)
		}
	})

	t.Run("font-feature-settings", func(t *testing.T) {
		fr := NewFontRegistry()
		plain := mustRegister(t, fr, css.FontFaceRule{Family: "SameFile"}, "ahem.ttf", fetch)
		liga := mustRegister(t, fr, css.FontFaceRule{Family: "SameFile", Weight: "bold", FeatureSettings: `"liga" 0`}, "ahem.ttf", fetch)
		if plain == liga {
			t.Fatalf("both rules resolve to one path %q", plain)
		}
		if got := fr.FontFeatureSettingsForPath(plain); len(got) != 0 {
			t.Errorf("face without font-feature-settings has %v", got)
		}
		if got := fr.FontFeatureSettingsForPath(liga); len(got) != 1 {
			t.Errorf("face with font-feature-settings \"liga\" 0 has %v", got)
		}
	})
}

// A bundled family has four faces (regular, bold, italic, bold italic) and
// the request chooses among them as it does among @font-face faces: 600 is
// nearer bold than regular by the weight rule, 500 takes the regular face.
func TestBundledFaceFor(t *testing.T) {
	request := func(weight, slope float64) fontselection.FontSelectionRequest {
		return fontselection.FontSelectionRequest{
			Weight: fontselection.NewFontSelectionValue(weight),
			Width:  fontselection.NormalWidthValue,
			Slope:  fontselection.NewFontSelectionValue(slope),
		}
	}
	for _, c := range []struct {
		weight, slope float64
		bold, italic  bool
	}{
		{400, 0, false, false},
		{100, 0, false, false},
		{500, 0, false, false},
		{501, 0, true, false},
		{600, 0, true, false},
		{700, 0, true, false},
		{1000, 0, true, false},
		{400, 14, false, true},
		{700, 14, true, true},
		{400, 20, false, true},
		// A slope below the italic threshold is nearer upright.
		{400, 10, false, false},
		{400, -14, false, false},
	} {
		bold, italic := bundledFaceFor(request(c.weight, c.slope))
		if bold != c.bold || italic != c.italic {
			t.Errorf("weight %v slope %v: bold %v italic %v, want bold %v italic %v", c.weight, c.slope, bold, italic, c.bold, c.italic)
		}
	}
	// font-stretch does not choose among them: none is condensed.
	if bold, italic := bundledFaceFor(fontselection.FontSelectionRequest{Weight: fontselection.BoldWeightValue, Width: fontselection.CondensedWidthValue}); !bold || italic {
		t.Errorf("bold condensed: bold %v italic %v, want the bold face", bold, italic)
	}
}
