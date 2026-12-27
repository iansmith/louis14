package text

import (
	"log"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
	"mazarin/textshape"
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
	it := fc.NewFont("Latin Modern Roman, sans-serif", fontselection.NormalRequest, false, true, true, css.FontSynthesisStyleAuto).CreateFontFallbackIterator(FontFallbackPriorityText)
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
	it := newTestFont(fc, "serif, Times, sans-serif").CreateFontFallbackIterator(FontFallbackPriorityText)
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

	it := newTestFont(fc, "seg, serif").CreateFontFallbackIterator(FontFallbackPriorityText)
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
	it := fc.NewFontForPath(fc.Ahem).CreateFontFallbackIterator(FontFallbackPriorityText)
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

// standardAndFixedLists returns a serif list of normal weight and a bold
// monospace one: system fallback has the same fonts for both, each in its
// own face.
func standardAndFixedLists() (standard, fixed *FontFallbackList) {
	return standardAndFixedListsOf(DefaultFontConfig())
}

// standardAndFixedListsOf returns standardAndFixedLists' lists for fc.
func standardAndFixedListsOf(fc FontConfig) (standard, fixed *FontFallbackList) {
	return fontOfFamily(fc, "serif", fontselection.NormalRequest).fontFallbackList,
		fontOfFamily(fc, "monospace", weightOf(700)).fontFallbackList
}

// checkFallbackFonts checks the fallback font for each character of text in
// content of the locale: standard in the list of normal weight, fixed in the
// bold monospace one.
func checkFallbackFonts(t *testing.T, locale, text, standard, fixed string) {
	t.Helper()
	standardList, fixedList := standardAndFixedListsOf(DefaultFontConfig().WithLocale(locale))
	for _, c := range text {
		if got := standardList.fallbackFontForCharacter(c, FontFallbackPriorityText); got != standard {
			t.Errorf("locale %q: fallback for %U = %q, want %q", locale, c, got, standard)
		}
		if got := fixedList.fallbackFontForCharacter(c, FontFallbackPriorityText); got != fixed {
			t.Errorf("locale %q: monospace bold fallback for %U = %q, want %q", locale, c, got, fixed)
		}
	}
}

// noFontCharacter is a character no bundled font has a glyph for: Gujarati ka.
const noFontCharacter = '\u0A95'

// A character the font of the Common row has a glyph for falls back to it,
// for a monospace font too: the row of the character's script comes first,
// a script without a row has the row of Common
// (TestSystemFallbackHasNoGenericFamily).
func TestFallbackFontForCharacter(t *testing.T) {
	standard, fixed := standardAndFixedLists()
	for _, c := range []rune{'a', '\u03B1', '\u2192'} {
		if got := standard.fallbackFontForCharacter(c, FontFallbackPriorityText); got != bundled("LiberationSerif-Regular.ttf") {
			t.Errorf("fallback for %U = %q, want Liberation Serif", c, got)
		}
		if got := fixed.fallbackFontForCharacter(c, FontFallbackPriorityText); got != bundled("LiberationSerif-Bold.ttf") {
			t.Errorf("monospace bold fallback for %U = %q, want bold Liberation Serif", c, got)
		}
	}
}

// The fallback font is the first font of the table that has a glyph for
// the character, as fontconfig gives Chrome the first font of its sorted
// set whose charset has it (gfx::CachedFontSet::GetFallbackFontForChar,
// ui/gfx/font_fallback_linux.cc:441-451 @ a9f50e52): CJK punctuation and
// fullwidth Latin are of the Common and Latin scripts, Bopomofo has no row,
// and Liberation has none of them. U+3000 is not in Liberation either,
// though HarfBuzz shapes it there with the space glyph. The face
// follows the list's weight (LOU-1245).
func TestFallbackFontForCharacterByCoverage(t *testing.T) {
	standard, fixed := standardAndFixedLists()
	want, wantBold := bundled("NotoSansCJKsc-Regular.otf"), bundled("NotoSansCJKsc-Bold.otf")
	for _, c := range []rune{'\uFF0C', '\u300A', '\uFF21', '\u3105', kIdeographicSpace} {
		if got := standard.fallbackFontForCharacter(c, FontFallbackPriorityText); got != want {
			t.Errorf("fallback for %U = %q, want Noto Sans CJK SC", c, got)
		}
		if got := fixed.fallbackFontForCharacter(c, FontFallbackPriorityText); got != wantBold {
			t.Errorf("monospace bold fallback for %U = %q, want bold Noto Sans CJK SC", c, got)
		}
	}
}

// A character no bundled font has a glyph for has no fallback font: there
// is no Gujarati font. Nor has a private use character or a noncharacter
// (FontCache::FallbackFontForCharacter, font_cache.cc:242-244 @ a9f50e52),
// whatever the fonts have at it.
func TestFallbackFontForCharacterNoFont(t *testing.T) {
	standard, fixed := standardAndFixedLists()
	for _, c := range []rune{noFontCharacter, '\uE000', '\U000F0000', '\uFFFE', '\uFDD0'} {
		if got := standard.fallbackFontForCharacter(c, FontFallbackPriorityText); got != "" {
			t.Errorf("fallback for %U = %q, want none", c, got)
		}
		if got := fixed.fallbackFontForCharacter(c, FontFallbackPriorityText); got != "" {
			t.Errorf("monospace bold fallback for %U = %q, want none", c, got)
		}
	}
}

// A font that does not open is taken to have the character, and the answer
// is not kept: its coverage is not known, so it is handed out and shaping
// with it finds out, as with a font of the list. Only what is known of the
// font file is kept.
func TestFontContainsCharacterUnknownForFontThatDoesNotOpen(t *testing.T) {
	missing := bundled("NoSuchFont-Regular.ttf")
	if openFont(missing, kFallbackCoverageFontSize).FontID >= 0 {
		t.Fatal("test premise: the font does not open")
	}
	if !fontContainsCharacter(missing, 'a') {
		t.Error("a font that does not open has no glyph for a, want unknown: taken to have it")
	}
	// The row of the content language is asked before the others only for
	// what its font is known to have, so that a font that does not open
	// does not take every character of the text from the font after it.
	if _, known := fontCoverage(missing, 'a'); known {
		t.Error("the coverage of a font that does not open is known")
	}
	serif := bundled("LiberationSerif-Regular.ttf")
	if contains, known := fontCoverage(serif, 'a'); !contains || !known {
		t.Errorf("coverage of Liberation Serif for a = %t, known %t, want both", contains, known)
	}
	if contains, known := fontCoverage(serif, '\u4EBA'); contains || !known {
		t.Errorf("coverage of Liberation Serif for U+4EBA = %t, known %t, want known not to have it", contains, known)
	}
	if _, kept := fontCoverageCache.Load(fontCoverageKey{missing, 'a'}); kept {
		t.Error("the answer for a font that does not open is kept")
	}
}

// A font has a character when shaping it alone gives no .notdef glyph: a
// lone Khmer vowel sign is set on a dotted circle, which Liberation Serif
// has, with .notdef for the sign, which it has not.
func TestFontContainsCharacterEveryGlyph(t *testing.T) {
	serif := bundled("LiberationSerif-Regular.ttf")
	if GlyphForCharacter(serif, kFallbackCoverageFontSize, '\u25CC') == 0 {
		t.Fatal("test premise: Liberation Serif has U+25CC")
	}
	if fontContainsCharacter(serif, '\u17B6') {
		t.Error("Liberation Serif has U+17B6, want not: it has no Khmer")
	}
}

// CJK punctuation is set in the CJK font, on its own and before an
// ideograph: on its own it is the hint character, and only the CJK font
// has it; before an ideograph the ideograph is the hint (ChooseHintIndex,
// :242-262).
func TestFontShapeCJKPunctuationFallsBackByCoverage(t *testing.T) {
	f := newTestFont(DefaultFontConfig(), "serif")
	noto := bundled("NotoSansCJKsc-Regular.otf")
	for _, s := range []string{"\uFF0C", "\uFF0C\u4EBA"} {
		r := f.Shape(s, nil, 20, nil)
		if got, want := runFonts(r), []string{noto}; !slices.Equal(got, want) {
			t.Errorf("run fonts of %q = %v, want %v", s, got, want)
		}
		if ids := glyphIDs(r); slices.Contains(ids, 0) {
			t.Errorf("%q has a .notdef glyph: %v", s, ids)
		}
	}
}

// The hint character of a Gujarati character and a reference mark, which is of
// no script and so in the same segment, is the Gujarati one, the first with a
// script of its own (HarfBuzzShaper::CollectFallbackHintChars stops there,
// shaping/harfbuzz_shaper.cc:837-840 @ a9f50e52). No font has it, so system
// fallback is over for this segment: the last resort font follows and then
// the first font again (Next, :136-157), and the reference mark is .notdef
// too, though the CJK font has it. That is Blink's behaviour where no Gujarati
// font is installed, and louis14's before the fallback font was chosen by
// coverage: this test keeps it so. The last resort font is the font of the
// list's generic family (TestLastResortFallbackFontFollowsTheGenericFamily):
// for serif that is the list's own font, which is not handed out twice.
//
// An ideograph is a segment of its own, with its own iterator (ShapeSegment,
// shaping/harfbuzz_shaper.cc:893 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// so the Gujarati character does not keep it from its font.
func TestFontShapeNoFallbackFontForHintEndsSystemFallback(t *testing.T) {
	serif := bundled("LiberationSerif-Regular.ttf")
	for _, tc := range []struct {
		family string
		want   []string
	}{
		{"Times New Roman", []string{
			serif,
			bundled("LiberationSans-Regular.ttf"), // the last resort font
			serif,                                 // first candidate, for .notdef
		}},
		{"serif", []string{serif, serif}},
	} {
		it := newTestFont(DefaultFontConfig(), tc.family).CreateFontFallbackIterator(FontFallbackPriorityText)
		if got := nextPaths(it, string(noFontCharacter)); !slices.Equal(got, tc.want) {
			t.Errorf("font-family: %s: fonts = %v\nwant    %v", tc.family, got, tc.want)
		}
	}
	f := newTestFont(DefaultFontConfig(), "serif")
	const referenceMark = '\u203B'
	cjk := bundled("NotoSansCJKsc-Regular.otf")
	if GlyphForCharacter(cjk, 20, referenceMark) == 0 {
		t.Fatalf("%s has no glyph for %U", filepath.Base(cjk), referenceMark)
	}
	r := f.Shape(string(noFontCharacter)+string(referenceMark), nil, 20, nil)
	if got, want := runFonts(r), []string{serif}; !slices.Equal(got, want) {
		t.Errorf("run fonts = %v, want %v", got, want)
	}
	if got, want := glyphIDs(r), []uint32{0, 0}; !slices.Equal(got, want) {
		t.Errorf("glyphs = %v, want .notdef twice", got)
	}

	r = f.Shape(string(noFontCharacter)+"\u4EBA", nil, 20, nil)
	if got, want := runFonts(r), []string{serif, cjk}; !slices.Equal(got, want) {
		t.Errorf("run fonts of two segments = %v, want %v", got, want)
	}
	if got := glyphIDs(r); len(got) != 2 || got[0] != 0 || got[1] == 0 {
		t.Errorf("glyphs of two segments = %v, want .notdef and the ideograph", got)
	}
}

// A Han, Kana or Hangul character has the row of its script, Noto Sans CJK
// SC, in the face of the list's weight (LOU-1245) and for a monospace font
// too, and the bundled files have the glyph.
func TestFallbackFontForCharacterHanKanaHangul(t *testing.T) {
	standard, fixed := standardAndFixedLists()
	want, wantBold := bundled("NotoSansCJKsc-Regular.otf"), bundled("NotoSansCJKsc-Bold.otf")
	for _, c := range []rune{kCjkWater, '\u3042', '\u30A2', '\uD55C'} {
		if got := standard.fallbackFontForCharacter(c, FontFallbackPriorityText); got != want {
			t.Errorf("fallback for %U = %q, want Noto Sans CJK SC", c, got)
		}
		if got := fixed.fallbackFontForCharacter(c, FontFallbackPriorityText); got != wantBold {
			t.Errorf("monospace bold fallback for %U = %q, want bold Noto Sans CJK SC", c, got)
		}
		for _, path := range []string{want, wantBold} {
			if GlyphForCharacter(path, 16, c) == 0 {
				t.Errorf("the bundled %s has no glyph for %U", filepath.Base(path), c)
			}
		}
	}
}

// The list finds a family's font when it is asked for it and not before
// (FontFallbackList::FontDataAt, font_fallback_list.cc:197-224 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFontFallbackListIsLazy(t *testing.T) {
	l := newTestFont(DefaultFontConfig(), "sans-serif, no such family, monospace").fontFallbackList
	if d := l.FontDataAt(0); d == nil || d.faces[0].fontPath != bundled("LiberationSans-Regular.ttf") {
		t.Fatalf("FontDataAt(0) = %+v, want Liberation Sans", d)
	}
	if l.familyIndex != 1 || len(l.fontList) != 1 {
		t.Errorf("after FontDataAt(0): familyIndex %d, %d fonts; want 1 and 1", l.familyIndex, len(l.fontList))
	}
	if d := l.FontDataAt(1); d == nil || d.faces[0].fontPath != bundled("LiberationMono-Regular.ttf") {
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
	f := newTestFont(fc, "Arial, serif")
	if got := f.FontPathForCharacter('&'); got != face {
		t.Errorf("font for & = %v, want the face %v", got, face)
	}
	if got := f.FontPathForCharacter('a'); got != bundled("LiberationSerif-Regular.ttf") {
		t.Errorf("font for a = %v, want the next family's Liberation Serif", got)
	}
}

// System fallback asks the fonts in fontconfig's order for the content
// language: Blink hands the description's locale to fontconfig as FC_LANG
// (FontCache::PlatformFallbackFontForCharacter,
// linux/font_cache_linux.cc:89-97 @ a9f50e52; CachedFontSet::CreateFcFontSetForLocale,
// ui/gfx/font_fallback_linux.cc:454-479 @ a9f50e52), and FcFontSort puts
// the fonts of that language before the others. So in Japanese, Chinese or
// Korean text a character Liberation has too, U+25CF or a Latin letter,
// comes from the CJK font; without a language, or in English, it stays
// Liberation's (LOU-1203). fontconfig compares the language subtag alone
// (FcLangCompare, third_party/fontconfig/src/src/fclang.c:329-363 @
// fontconfig d62c2ab2, the revision of DEPS:2179-2180 @ a9f50e52): a script
// or region subtag changes nothing, and "und" is no language. The pattern
// has no family, so a monospace text has the same font.
func TestFallbackFontForCharacterByLocale(t *testing.T) {
	cjk, cjkBold := bundled("NotoSansCJKsc-Regular.otf"), bundled("NotoSansCJKsc-Bold.otf")
	liberation, liberationBold := bundled("LiberationSerif-Regular.ttf"), bundled("LiberationSerif-Bold.ttf")
	for _, tc := range []struct {
		locale string
		cjk    bool
	}{
		{"ja", true}, {"ja-JP", true}, {"JA-Latn", true}, {"zh", true}, {"zh-TW", true}, {"zh-Hani", true}, {"ko", true}, {"yue", true},
		// The Thai font, asked first for "th", has neither character.
		{"", false}, {"en", false}, {"th", false}, {"und-Hani", false}, {"wuu", false},
		// FcLangCompare ends a subtag at "-" alone: ja_JP is no language
		// fontconfig knows, though it is Japanese to
		// LocaleToScriptCodeForFontSelection.
		{"ja_JP", false},
	} {
		want, wantFixed := liberation, liberationBold
		if tc.cjk {
			want, wantFixed = cjk, cjkBold
		}
		checkFallbackFonts(t, tc.locale, "\u25CFa", want, wantFixed)
	}
	// A character the language's font lacks still has the next font's.
	standard, _ := standardAndFixedListsOf(DefaultFontConfig().WithLocale("ja"))
	if got := standard.fallbackFontForCharacter('\u05D0', FontFallbackPriorityText); got != liberation {
		t.Errorf("locale ja: fallback for U+05D0 = %q, want Liberation Serif", got)
	}
}

// The row of the content language is ahead of the others only for what its
// font is known to have. A font that does not open is of unknown coverage
// and has its turn in the old order: in Japanese text it does not take a
// Latin letter from Liberation Serif, the font known to have it, and it is
// still handed out for an ideograph, the row of whose script it is.
//
// The font that does not open is the bold face of the CJK row, for the
// time of the test: the cache of opened fonts says so, and what is known
// of its coverage is forgotten.
func TestFallbackFontForCharacterLocaleFontOfUnknownCoverage(t *testing.T) {
	if genericFontFamilySettings["Han"] != fallbackFontsForLocale("ja") {
		t.Fatal("test premise: the row of Han is the row of ja")
	}
	missing := bundled("NotoSansCJKsc-Bold.otf")
	key := fontIDKey{path: missing, size: kFallbackCoverageFontSize}
	fontIDCacheMu.Lock()
	was, opened := fontIDCache[key]
	fontIDCache[key] = textshape.FontMetrics{FontID: -1}
	fontIDCacheMu.Unlock()
	defer func() {
		fontIDCacheMu.Lock()
		defer fontIDCacheMu.Unlock()
		delete(fontIDCache, key)
		if opened {
			fontIDCache[key] = was
		}
	}()
	for _, c := range []rune{'a', '\u4EBA'} {
		fontCoverageCache.Delete(fontCoverageKey{missing, c})
	}
	if _, known := fontCoverage(missing, 'a'); known {
		t.Fatal("test premise: the coverage of the font is not known")
	}

	_, bold := standardAndFixedListsOf(DefaultFontConfig().WithLocale("ja"))
	if got, want := bold.fallbackFontForCharacter('a', FontFallbackPriorityText), bundled("LiberationSerif-Bold.ttf"); got != want {
		t.Errorf("fallback for a = %q, want %q: the font known to have it", got, want)
	}
	if got := bold.fallbackFontForCharacter('\u4EBA', FontFallbackPriorityText); got != missing {
		t.Errorf("fallback for U+4EBA = %q, want the font that does not open: taken to have it", got)
	}
}

// The emphasis mark U+25CF of Japanese text in Ahem, which has no glyph for
// it, is shaped in the CJK font, and in Liberation Serif in English text:
// the path from the list through system fallback to the run's font.
func TestFontShapeFallsBackByLocale(t *testing.T) {
	for locale, want := range map[string]string{
		"ja": bundled("NotoSansCJKsc-Regular.otf"),
		"en": bundled("LiberationSerif-Regular.ttf"),
	} {
		fc := DefaultFontConfig().WithLocale(locale)
		r := fc.NewFontForPath(fc.Ahem).Shape("\u25CF", nil, 20, nil)
		if got := runFonts(r); !slices.Equal(got, []string{want}) {
			t.Errorf("locale %q: run fonts of U+25CF = %v, want %v", locale, got, want)
		}
	}
}

// After the list, a segment in emoji presentation has the colour emoji font
// before the ordinary fallback fonts (kFallbackPriorityFonts, :124-134,
// :171-179; PlatformFallbackFontForCharacter, linux/font_cache_linux.cc:71-97).
// The list is one of a family name, whose last resort font is another font
// than its own (TestLastResortFallbackFontFollowsTheGenericFamily).
func TestFontFallbackIteratorPriorityFonts(t *testing.T) {
	f := newTestFont(DefaultFontConfig(), "Times New Roman")
	serif, sans := bundled("LiberationSerif-Regular.ttf"), bundled("LiberationSans-Regular.ttf")
	colorEmoji := bundled("NotoColorEmoji-Regular.ttf")
	for _, tc := range []struct {
		priority FontFallbackPriority
		want     []string
	}{
		{FontFallbackPriorityText, []string{serif, sans, serif}},
		{FontFallbackPriorityEmojiTextWithVs, []string{serif, sans, serif}},
		{FontFallbackPriorityEmojiEmoji, []string{serif, colorEmoji, sans, serif}},
		{FontFallbackPriorityEmojiEmojiWithVs, []string{serif, colorEmoji, sans, serif}},
	} {
		if got := nextPaths(f.CreateFontFallbackIterator(tc.priority), "1"); !slices.Equal(got, tc.want) {
			t.Errorf("priority %d: fonts = %v\nwant    %v", tc.priority, got, tc.want)
		}
	}
}

// Reset starts the iterator over: it hands out the same fonts again (:28-36).
func TestFontFallbackIteratorReset(t *testing.T) {
	f := newTestFont(DefaultFontConfig(), "serif, sans-serif")
	it := f.CreateFontFallbackIterator(FontFallbackPriorityEmojiEmoji)
	first := nextPaths(it, "\u4EBA")
	it.Reset()
	if again := nextPaths(it, "\u4EBA"); len(first) == 0 || !slices.Equal(again, first) {
		t.Errorf("fonts after Reset = %v\nwant    %v", again, first)
	}
}

// A character only the colour emoji font has comes from it in text
// presentation too: Blink's fontconfig pattern does not leave colour fonts
// out (CreateFcFontSetForLocale, ui/gfx/font_fallback_linux.cc:454-479).
func TestFallbackFontForCharacterColorEmojiFontIsLast(t *testing.T) {
	l, _ := standardAndFixedLists()
	if got, want := l.fallbackFontForCharacter(0x1FAE8, FontFallbackPriorityText), bundled("NotoColorEmoji-Regular.ttf"); got != want {
		t.Errorf("fallback font of U+1FAE8 = %q, want %q", got, want)
	}
	if got, want := l.fallbackFontForCharacter('1', FontFallbackPriorityText), bundled("LiberationSerif-Regular.ttf"); got != want {
		t.Errorf("fallback font of 1 = %q, want %q", got, want)
	}
}

// newTestFont is a Font of a font-family list, regular and upright.
func newTestFont(fc FontConfig, family string) *Font {
	return fontOfFamily(fc, family, fontselection.NormalRequest)
}

// The colour emoji font is not in the repository: a checkout without it says
// so.
func TestReadColorEmojiFontLogsMissingFile(t *testing.T) {
	var out strings.Builder
	defer log.SetOutput(log.Writer())
	log.SetOutput(&out)
	missing := filepath.Join(t.TempDir(), "NotoColorEmoji-Regular.ttf")
	if readColorEmojiFont(missing) != nil {
		t.Error("a missing file has data")
	}
	if !strings.Contains(out.String(), missing) {
		t.Errorf("log = %q, want the path %s", out.String(), missing)
	}
}
