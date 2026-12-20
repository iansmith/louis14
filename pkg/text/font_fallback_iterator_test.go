package text

import (
	"path/filepath"
	"reflect"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// Blink sources named in this file are
// third_party/blink/renderer/platform/fonts/font_fallback_iterator.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

func bundled(name string) string { return filepath.Join(defaultFontsDir(), name) }

// nextPaths calls Next with hint until the iterator has no font left and
// returns the paths it handed out.
func nextPaths(it *FontFallbackIterator, hint string) []string {
	var paths []string
	for it.HasNext() {
		f := it.Next([]rune(hint))
		if !f.HasFontData() {
			break
		}
		paths = append(paths, f.FontPath())
	}
	return paths
}

// The fonts come in font-family order, then the fallback font of the hint
// character's script, then the last resort font, and at last the first
// font again, to draw .notdef with (Next, :120-230).
func TestFontFallbackIteratorOrder(t *testing.T) {
	fc := DefaultFontConfig()
	it := fc.NewFont("Latin Modern Roman, sans-serif", fontselection.NormalRequest, false, true, true, css.FontSynthesisStyleAuto).CreateFontFallbackIterator()
	got := nextPaths(it, "\u03B1")
	want := []string{
		bundled("lmroman10-regular.otf"),
		bundled("LiberationSans-Regular.ttf"),
		fc.Ahem,                                // the Ahem route ends this list
		bundled("LiberationSerif-Regular.ttf"), // the standard font of the script table; the last resort font was handed out
		bundled("lmroman10-regular.otf"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fonts = %v\nwant    %v", got, want)
	}
	if it.HasNext() {
		t.Error("HasNext after the first candidate came back")
	}
	if f := it.Next([]rune("x")); f.HasFontData() {
		t.Errorf("Next when out of luck = %v, want no font data", f.FontPath())
	}
}

// A font is handed out once: a family naming the file of an earlier one is
// passed over (UniqueOrNext, :76-102).
func TestFontFallbackIteratorSkipsFontsAlreadyReturned(t *testing.T) {
	fc := DefaultFontConfig()
	it := fc.NewFont("serif, Times, sans-serif", fontselection.NormalRequest, false, false, true, css.FontSynthesisStyleAuto).CreateFontFallbackIterator()
	got := nextPaths(it, "\uE000")
	want := []string{
		bundled("LiberationSerif-Regular.ttf"),
		bundled("LiberationSans-Regular.ttf"),
		bundled("LiberationSerif-Regular.ttf"), // first candidate, for .notdef
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fonts = %v\nwant    %v", got, want)
	}
}

// Of an @font-face family, only the faces whose unicode-range contains a
// hint character are handed out, a later declared face first, each with
// its range (:198-229; RangeSetContributesForHint, :47-65).
func TestFontFallbackIteratorSegmentedFaces(t *testing.T) {
	fr := NewFontRegistry()
	fetch := selectionFetcher(t)
	latin := mustRegister(t, fr, css.FontFaceRule{Family: "seg", UnicodeRanges: []css.UnicodeRange{{From: 0x41, To: 0x5A}}}, "ahem.ttf", fetch)
	mustRegister(t, fr, css.FontFaceRule{Family: "seg", UnicodeRanges: []css.UnicodeRange{{From: 0x30, To: 0x39}}}, "digits.ttf", fetch)
	amp := mustRegister(t, fr, css.FontFaceRule{Family: "seg", UnicodeRanges: []css.UnicodeRange{{From: 0x26, To: 0x26}}}, "amp.ttf", fetch)
	fc := DefaultFontConfig()
	fc.Registry = fr

	it := fc.NewFont("seg, serif", fontselection.NormalRequest, false, false, true, css.FontSynthesisStyleAuto).CreateFontFallbackIterator()
	if !it.NeedsHintList() {
		t.Error("NeedsHintList = false before a segmented font")
	}
	first := it.Next([]rune("A&"))
	if first.FontPath() != amp || first.IsEntireRange() || !first.Contains('&') || first.Contains('A') {
		t.Errorf("first face = %v (entire range %v), want the U+26 face %v", first.FontPath(), first.IsEntireRange(), amp)
	}
	if !it.NeedsHintList() {
		t.Error("NeedsHintList = false within a segmented font")
	}
	second := it.Next([]rune("A&"))
	if second.FontPath() != latin {
		t.Errorf("second face = %v, want the U+41-5A face %v (the digits face contains no hint character)", second.FontPath(), latin)
	}
	if it.NeedsHintList() {
		t.Error("NeedsHintList = true after the segmented font's last face")
	}
	if third := it.Next([]rune("A&")); third.FontPath() != bundled("LiberationSerif-Regular.ttf") || !third.IsEntireRange() {
		t.Errorf("third font = %v, want Liberation Serif", third.FontPath())
	}
}

// Fallback is asked once for a hint character: asked again, the shaper has
// tried that font, and the last resort follows
// (UniqueSystemFontForHintList, :264-284).
func TestFontFallbackIteratorAsksFallbackOncePerHint(t *testing.T) {
	fc := DefaultFontConfig()
	it := fc.NewFontForPath(fc.Ahem).CreateFontFallbackIterator()
	if got := it.Next([]rune("\u03B1")).FontPath(); got != fc.Ahem {
		t.Fatalf("first font = %v, want Ahem", got)
	}
	if got := it.Next([]rune("\u03B1")).FontPath(); got != bundled("LiberationSerif-Regular.ttf") {
		t.Fatalf("fallback for U+03B1 = %v, want Liberation Serif", got)
	}
	if got := it.Next([]rune("\u03B1")).FontPath(); got != bundled("LiberationSans-Regular.ttf") {
		t.Errorf("asked again for U+03B1: %v, want the last resort font", got)
	}
	if got := it.Next([]rune("\u03B1")).FontPath(); got != fc.Ahem {
		t.Errorf("after the last resort font: %v, want the first candidate", got)
	}
	if it.HasNext() {
		t.Error("HasNext after the first candidate came back")
	}
}

// With several hint characters system fallback is asked for the first one
// after the first that has a script of its own (ChooseHintIndex, :242-262).
func TestChooseHintIndex(t *testing.T) {
	for _, tc := range []struct {
		hint string
		want int
	}{
		{"a", 0},
		{".", 0},
		{". \u0E01", 2},
		{"ab", 1},
		{"..", 0},
	} {
		if got := chooseHintIndex([]rune(tc.hint)); got != tc.want {
			t.Errorf("chooseHintIndex(%q) = %d, want %d", tc.hint, got, tc.want)
		}
	}
}

// notoSansCJKFile is the bundled file of Noto Sans CJK SC.
const notoSansCJKFile = "NotoSansCJKsc-Regular.otf"

// standardAndFixedLists returns a serif list of normal weight and a bold
// monospace one: the two columns of genericFontFamilySettings.
func standardAndFixedLists() (standard, fixed *FontFallbackList) {
	fc := DefaultFontConfig()
	return fc.newFontFallbackList("serif", fontselection.NormalRequest, false, false, true, css.FontSynthesisStyleAuto),
		fc.newFontFallbackList("monospace", weightOf(700), true, false, true, css.FontSynthesisStyleAuto)
}

// The fallback font is the font the script table has for the character's
// script, the fixed one, Liberation Mono, for a monospace font; a script
// without a row has the row of Common (FontSelector::FamilyNameFromSettings,
// font_selector.cc:72-87 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFallbackFontForCharacter(t *testing.T) {
	standard, fixed := standardAndFixedLists()
	for _, c := range []rune{'a', '\u03B1', '\u2192', '\u0E01'} {
		if got := standard.fallbackFontForCharacter(c); got != bundled("LiberationSerif-Regular.ttf") {
			t.Errorf("fallback for %U = %q, want Liberation Serif", c, got)
		}
		if got := fixed.fallbackFontForCharacter(c); got != bundled("LiberationMono-Bold.ttf") {
			t.Errorf("monospace bold fallback for %U = %q, want bold Liberation Mono", c, got)
		}
	}
}

// A Han, Kana or Hangul character has the row of its script, Noto Sans CJK
// SC, in its one face whatever the weight and for a monospace font too.
func TestFallbackFontForCharacterHanKanaHangul(t *testing.T) {
	standard, fixed := standardAndFixedLists()
	want := bundled(notoSansCJKFile)
	for _, c := range []rune{kCjkWater, '\u3042', '\u30A2', '\uD55C'} {
		if got := standard.fallbackFontForCharacter(c); got != want {
			t.Errorf("fallback for %U = %q, want Noto Sans CJK SC", c, got)
		}
		if got := fixed.fallbackFontForCharacter(c); got != want {
			t.Errorf("monospace bold fallback for %U = %q, want Noto Sans CJK SC", c, got)
		}
	}
}

// A character the font of its script's row has no glyph for has the first
// font of the table that has one, as fontconfig gives Chrome the first font
// of its sorted set whose charset has the character
// (gfx::CachedFontSet::GetFallbackFontForChar, ui/gfx/font_fallback_linux.cc:441-452
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): CJK punctuation is of the
// Common script and Liberation Serif lacks it. A character no font of the
// table has keeps the font of its row.
func TestFallbackFontForCharacterByCoverage(t *testing.T) {
	standard, fixed := standardAndFixedLists()
	want := bundled(notoSansCJKFile)
	for _, c := range []rune{'\uFF0C', '\u300A', '\u3002'} {
		if scriptOf(c) != kScriptCommon {
			t.Fatalf("%U is of script %q, want Common", c, scriptOf(c))
		}
		if got := standard.fallbackFontForCharacter(c); got != want {
			t.Errorf("fallback for %U = %q, want Noto Sans CJK SC", c, got)
		}
		if got := fixed.fallbackFontForCharacter(c); got != want {
			t.Errorf("monospace bold fallback for %U = %q, want Noto Sans CJK SC", c, got)
		}
	}
	if got := standard.fallbackFontForCharacter('\u0E01'); got != bundled("LiberationSerif-Regular.ttf") {
		t.Errorf("fallback for U+0E01 = %q, want Liberation Serif", got)
	}
}

// The list finds a family's font when it is asked for it and not before
// (FontFallbackList::FontDataAt, font_fallback_list.cc:197-224 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFontFallbackListIsLazy(t *testing.T) {
	l := DefaultFontConfig().newFontFallbackList("sans-serif, no such family, monospace", fontselection.NormalRequest, false, false, true, css.FontSynthesisStyleAuto)
	if d := l.FontDataAt(0); d == nil || d.faces[0].fontPath != bundled("LiberationSans-Regular.ttf") {
		t.Fatalf("FontDataAt(0) = %+v, want Liberation Sans", d)
	}
	if l.familyIndex != 1 || len(l.fontList) != 1 {
		t.Errorf("after FontDataAt(0): familyIndex %d, %d fonts; want 1 and 1", l.familyIndex, len(l.fontList))
	}
	if d := l.FontDataAt(1); d == nil || d.faces[0].fontPath != bundled("AtkinsonHyperlegibleMono-Regular.otf") {
		t.Fatalf("FontDataAt(1) = %+v, want the monospace font (the unknown family has none)", d)
	}
	if d := l.FontDataAt(2); d == nil || d.faces[0].fontPath != bundled("LiberationSerif-Regular.ttf") {
		t.Fatalf("FontDataAt(2) = %+v, want the UA initial family's font", d)
	}
	if d := l.FontDataAt(3); d != nil {
		t.Errorf("FontDataAt(3) = %+v, want nil: all families scanned", d)
	}
}

// A family named by @font-face is that family's faces and nothing else: a
// character none of them contains goes on to the next family, not to a
// bundled font of the same name (FontFallbackList::GetFontData asks the
// font cache only when the selector has no font for the family,
// font_fallback_list.cc:168-174 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFontFallbackListFontFaceFamilyHidesBundledFamilyOfItsName(t *testing.T) {
	fr := NewFontRegistry()
	face := mustRegister(t, fr, css.FontFaceRule{Family: "Arial", UnicodeRanges: []css.UnicodeRange{{From: 0x26, To: 0x26}}}, "ahem.ttf", selectionFetcher(t))
	fc := DefaultFontConfig()
	fc.Registry = fr
	f := fc.NewFont("Arial, serif", fontselection.NormalRequest, false, false, true, css.FontSynthesisStyleAuto)
	if got := f.FontPathForCharacter('&'); got != face {
		t.Errorf("font for & = %v, want the face %v", got, face)
	}
	if got := f.FontPathForCharacter('a'); got != bundled("LiberationSerif-Regular.ttf") {
		t.Errorf("font for a = %v, want the next family's Liberation Serif", got)
	}
}
