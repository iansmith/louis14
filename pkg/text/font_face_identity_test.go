package text

import (
	"louis14/pkg/text/fontselection"
	"os"
	"testing"

	"louis14/pkg/css"
)

// A registered face is identified by its bytes, not by its family name: two
// @font-face rules that give one family different font files, in one
// document after another or in two documents of one process, each get the
// face their own file holds. No Blink analog for the name: a Blink FontFace
// owns its font data and the FontFaceCache is keyed by the rule
// (ScopedStyleResolver::AddFontFaceRules,
// third_party/blink/renderer/core/css/resolver/scoped_style_resolver.cc:83-105
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14's GlyphProvider keys
// its buffers and its opened fonts by (family, variant).
func TestRegisterFontFaceIdentifiesFaceByBytes(t *testing.T) {
	ahem, err := os.ReadFile(DefaultFontConfig().Ahem)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.ReadFile(DefaultFontConfig().Bold)
	if err != nil {
		t.Fatal(err)
	}
	fetcher := func(url string) ([]byte, error) {
		if url == "ahem.ttf" {
			return ahem, nil
		}
		return other, nil
	}
	// width is the advance of a 40px "X" in the font at path.
	width := func(path string) float64 {
		w, _ := MeasureText("X", 40, path, nil)
		return w.Float64()
	}
	register := func(t *testing.T, family, url string) string {
		t.Helper()
		registry := NewFontRegistry()
		path, err := registry.RegisterFontFace(css.FontFaceRule{Family: family}, url, fetcher)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	otherWidth := width(DefaultFontConfig().Bold)
	if otherWidth == 40 {
		t.Fatal("the second font's X is 40px wide like Ahem's: the test cannot tell the faces apart")
	}

	for _, order := range [][2]string{{"ahem.ttf", "other.ttf"}, {"other.ttf", "ahem.ttf"}} {
		family := "IdentityFace-" + order[0]
		want := map[string]float64{"ahem.ttf": 40, "other.ttf": otherWidth}
		firstPath := register(t, family, order[0])
		if got := width(firstPath); got != want[order[0]] {
			t.Fatalf("%s: X is %vpx wide, want %v", order[0], got, want[order[0]])
		}
		secondPath := register(t, family, order[1])
		if got := width(secondPath); got != want[order[1]] {
			t.Errorf("%s registered after %s under the same family: X is %vpx wide, want %v", order[1], order[0], got, want[order[1]])
		}
		// The first document's face is still its own.
		if got := width(firstPath); got != want[order[0]] {
			t.Errorf("%s after %s was registered under the same family: X is %vpx wide, want %v", order[0], order[1], got, want[order[0]])
		}
	}
}

// Among a family's faces with the same width, slope and weight
// capabilities, the one declared last wins, and among those whose
// unicode-range covers the character the last of them:
// CSSSegmentedFontFace::GetFontData takes the faces of equal capabilities
// in reverse order ("later defined unicode-range faces override previously
// defined ones", core/css/css_segmented_font_face.cc:125-136, :161-163 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestLookupLastDeclaredOfEqualFacesWins(t *testing.T) {
	ahem, err := os.ReadFile(DefaultFontConfig().Ahem)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.ReadFile(DefaultFontConfig().Bold)
	if err != nil {
		t.Fatal(err)
	}
	fetcher := func(url string) ([]byte, error) {
		if url == "ahem.ttf" {
			return ahem, nil
		}
		return other, nil
	}
	register := func(t *testing.T, registry *FontRegistry, family, url string, ranges ...css.UnicodeRange) string {
		t.Helper()
		path, err := registry.RegisterFontFace(css.FontFaceRule{Family: family, UnicodeRanges: ranges}, url, fetcher)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}

	for _, order := range [][2]string{{"ahem.ttf", "other.ttf"}, {"other.ttf", "ahem.ttf"}} {
		registry := NewFontRegistry()
		register(t, registry, "EqualFaces", order[0])
		last := register(t, registry, "EqualFaces", order[1])
		if got := registry.Lookup("EqualFaces", fontselection.NormalRequest); got != last {
			t.Errorf("%s then %s: Lookup gives %q, want the last declared %q", order[0], order[1], got, last)
		}
		if got := registry.LookupForCodepoint("EqualFaces", 'X', fontselection.NormalRequest, css.FontSynthesisStyleAuto); got != last {
			t.Errorf("%s then %s: LookupForCodepoint gives %q, want the last declared %q", order[0], order[1], got, last)
		}
	}

	// The last declared face covers only "A": it wins for "A", the first
	// for every other character.
	registry := NewFontRegistry()
	first := register(t, registry, "EqualFaces", "ahem.ttf")
	last := register(t, registry, "EqualFaces", "other.ttf", css.UnicodeRange{From: 'A', To: 'A'})
	if got := registry.LookupForCodepoint("EqualFaces", 'A', fontselection.NormalRequest, css.FontSynthesisStyleAuto); got != last {
		t.Errorf("character in the last face's range: %q, want the last declared %q", got, last)
	}
	if got := registry.LookupForCodepoint("EqualFaces", 'X', fontselection.NormalRequest, css.FontSynthesisStyleAuto); got != first {
		t.Errorf("character outside the last face's range: %q, want the first declared %q", got, first)
	}
}

// A face whose source is fetched but is not a font is not one of the
// family's faces: CSSSegmentedFontFace::GetFontData skips a face that is
// not IsValid (core/css/css_segmented_font_face.cc:127-129 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Declared last, it must not
// win over the valid face before it.
func TestLookupSkipsFaceThatDidNotParse(t *testing.T) {
	ahem, err := os.ReadFile(DefaultFontConfig().Ahem)
	if err != nil {
		t.Fatal(err)
	}
	fetcher := func(url string) ([]byte, error) {
		if url == "ahem.ttf" {
			return ahem, nil
		}
		return []byte("this is not a font file"), nil
	}
	registry := NewFontRegistry()
	valid, err := registry.RegisterFontFace(css.FontFaceRule{Family: "UnparsedLast"}, "ahem.ttf", fetcher)
	if err != nil {
		t.Fatal(err)
	}
	if path, err := registry.RegisterFontFace(css.FontFaceRule{Family: "UnparsedLast"}, "garbage.ttf", fetcher); err == nil {
		t.Fatalf("registering bytes that are not a font succeeded with path %q", path)
	}
	if got := registry.Lookup("UnparsedLast", fontselection.NormalRequest); got != valid {
		t.Errorf("Lookup gives %q, want the valid face %q", got, valid)
	}
	if got := registry.LookupForCodepoint("UnparsedLast", 'X', fontselection.NormalRequest, css.FontSynthesisStyleAuto); got != valid {
		t.Errorf("LookupForCodepoint gives %q, want the valid face %q", got, valid)
	}
	if m := openFont(registry.Lookup("UnparsedLast", fontselection.NormalRequest), 40); m.FontID < 0 {
		t.Errorf("the family's font does not open (FontID %d)", m.FontID)
	}
}

// A lookup without a character asks for the family's primary font, which
// Blink determines with a space (FontFallbackList::
// PrimarySimpleFontDataWithSpace, platform/fonts/font_fallback_list.h:73-83
// → DeterminePrimarySimpleFontDataCore → SegmentedFontData::
// FontDataForCharacter, font_fallback_list.cc:88-115,
// segmented_font_data.cc:33-40 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// the last declared face whose unicode-range contains U+0020. A later face
// restricted to other characters is not it.
func TestLookupWithoutCharacterIsPrimaryFont(t *testing.T) {
	ahem, err := os.ReadFile(DefaultFontConfig().Ahem)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.ReadFile(DefaultFontConfig().Bold)
	if err != nil {
		t.Fatal(err)
	}
	fetcher := func(url string) ([]byte, error) {
		if url == "ahem.ttf" {
			return ahem, nil
		}
		return other, nil
	}
	registry := NewFontRegistry()
	whole, err := registry.RegisterFontFace(css.FontFaceRule{Family: "PrimaryFace"}, "ahem.ttf", fetcher)
	if err != nil {
		t.Fatal(err)
	}
	onlyARanges := []css.UnicodeRange{{From: 'A', To: 'A'}}
	onlyA, err := registry.RegisterFontFace(css.FontFaceRule{Family: "PrimaryFace", UnicodeRanges: onlyARanges}, "other.ttf", fetcher)
	if err != nil {
		t.Fatal(err)
	}

	if got := registry.Lookup("PrimaryFace", fontselection.NormalRequest); got != whole {
		t.Errorf("Lookup gives %q, want the face containing a space %q", got, whole)
	}
	if got := registry.LookupForCodepoint("PrimaryFace", 0, fontselection.NormalRequest, css.FontSynthesisStyleAuto); got != whole {
		t.Errorf("LookupForCodepoint without a character gives %q, want %q", got, whole)
	}
	if got := registry.LookupForCodepoint("PrimaryFace", 'A', fontselection.NormalRequest, css.FontSynthesisStyleAuto); got != onlyA {
		t.Errorf("LookupForCodepoint for A gives %q, want the later face for A %q", got, onlyA)
	}

	// No face of the family contains a space: this lookup has no coverage
	// gate, so the family still answers, with its last declared face.
	registry = NewFontRegistry()
	for _, url := range []string{"ahem.ttf", "other.ttf"} {
		path, err := registry.RegisterFontFace(css.FontFaceRule{Family: "NoSpaceFace", UnicodeRanges: onlyARanges}, url, fetcher)
		if err != nil {
			t.Fatal(err)
		}
		onlyA = path
	}
	if got := registry.Lookup("NoSpaceFace", fontselection.NormalRequest); got != onlyA {
		t.Errorf("no face contains a space: Lookup gives %q, want the last declared %q", got, onlyA)
	}
}
