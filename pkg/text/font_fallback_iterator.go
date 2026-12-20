package text

import (
	"path/filepath"
	"sync"
	"unicode"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// fallbackStage is FontFallbackIterator::FallbackStage
// (font_fallback_iterator.h:72-80). Not ported: kFallbackPriorityFonts
// (emoji and symbol priority fonts) and kPreferencesFonts, which Blink
// itself never enters.
type fallbackStage int

const (
	kFontGroupFonts fallbackStage = iota
	kSegmentedFace
	kSystemFonts
	kFirstCandidateForNotdefGlyph
	kOutOfLuck
)

// FontFallbackIterator hands HarfBuzzShaper the fonts of a FontFallbackList
// one at a time, then the fallback font of the script of the characters
// still unshaped, then the last resort font, and at last the first font again to
// draw .notdef with: Blink's FontFallbackIterator
// (font_fallback_iterator.{h,cc}). It is for a single shaping.
type FontFallbackIterator struct {
	fontFallbackList     *FontFallbackList
	currentFontDataIndex int
	segmentedFaceIndex   int
	fallbackStage        fallbackStage
	previouslyAskedFor   map[rune]struct{}
	// uniqueFontDataForRangeSetsReturned holds the fonts returned for their
	// entire range, by path: Blink keys it by SkTypeface::uniqueID (:87-95).
	uniqueFontDataForRangeSetsReturned map[string]struct{}
	firstCandidate                     *FontDataForRangeSet
}

func newFontFallbackIterator(list *FontFallbackList) *FontFallbackIterator {
	return &FontFallbackIterator{
		fontFallbackList:                   list,
		previouslyAskedFor:                 map[rune]struct{}{},
		uniqueFontDataForRangeSetsReturned: map[string]struct{}{},
	}
}

// HasNext reports whether Next has a font left to return (:37 of the
// header).
func (it *FontFallbackIterator) HasNext() bool { return it.fallbackStage != kOutOfLuck }

// NeedsHintList reports whether the next call of Next needs every unshaped
// character, which it does when the next font is segmented: its faces are
// chosen by the characters they contain
// (FontFallbackIterator::NeedsHintList, font_fallback_iterator.cc:104-118).
func (it *FontFallbackIterator) NeedsHintList() bool {
	if it.fallbackStage == kSegmentedFace {
		return true
	}
	if it.fallbackStage != kFontGroupFonts {
		return false
	}
	data := it.fontFallbackList.FontDataAt(it.currentFontDataIndex)
	return data != nil && data.segmented
}

// uniqueOrNext returns candidate unless it has no font or was returned
// before, in which case the font after it
// (FontFallbackIterator::UniqueOrNext, font_fallback_iterator.cc:76-102). A
// face with a unicode-range may come again: the shaper's result depends on
// the range.
func (it *FontFallbackIterator) uniqueOrNext(candidate FontDataForRangeSet, hintList []rune) FontDataForRangeSet {
	if !candidate.HasFontData() {
		return it.Next(hintList)
	}
	if _, ok := it.uniqueFontDataForRangeSetsReturned[candidate.fontPath]; ok {
		return it.Next(hintList)
	}
	if candidate.IsEntireRange() {
		it.uniqueFontDataForRangeSetsReturned[candidate.fontPath] = struct{}{}
	}
	if it.firstCandidate == nil {
		it.firstCandidate = &candidate
	}
	return candidate
}

// Next returns the next font to shape the characters of hintList with, a
// FontDataForRangeSet without font data when there is none left
// (FontFallbackIterator::Next, font_fallback_iterator.cc:120-230).
//
// Not ported: fonts still loading (:186, :221-226; louis14 loads @font-face
// synchronously) and with them RangeSetContributesForHint's pending custom
// font test (:57-59).
func (it *FontFallbackIterator) Next(hintList []rune) FontDataForRangeSet {
	switch it.fallbackStage {
	case kOutOfLuck:
		return FontDataForRangeSet{}
	case kSystemFonts:
		if systemFont := it.uniqueSystemFontForHintList(hintList); systemFont != "" {
			return it.uniqueOrNext(FontDataForRangeSet{fontPath: systemFont}, hintList)
		}
		it.fallbackStage = kFirstCandidateForNotdefGlyph
		return it.uniqueOrNext(FontDataForRangeSet{fontPath: it.fontFallbackList.getLastResortFallbackFont()}, hintList)
	case kFirstCandidateForNotdefGlyph:
		it.fallbackStage = kOutOfLuck
		if it.firstCandidate == nil {
			// Blink crashes here (:161-162): no font at all.
			return FontDataForRangeSet{}
		}
		return *it.firstCandidate
	}

	data := it.fontFallbackList.FontDataAt(it.currentFontDataIndex)
	if data == nil {
		it.fallbackStage = kSystemFonts
		return it.Next(hintList)
	}
	if !data.segmented {
		it.currentFontDataIndex++
		return it.uniqueOrNext(data.faces[0], hintList)
	}

	if it.fallbackStage != kSegmentedFace {
		it.segmentedFaceIndex = 0
		it.fallbackStage = kSegmentedFace
	}
	currentSegmentedFace := data.faces[it.segmentedFaceIndex]
	it.segmentedFaceIndex++
	if it.segmentedFaceIndex == len(data.faces) {
		it.fallbackStage = kFontGroupFonts
		it.currentFontDataIndex++
	}
	if rangeSetContributesForHint(hintList, currentSegmentedFace) {
		return it.uniqueOrNext(currentSegmentedFace, hintList)
	}
	return it.Next(hintList)
}

// rangeSetContributesForHint reports whether segmentedFace contains one of
// the characters of hintList
// (FontFallbackIterator::RangeSetContributesForHint,
// font_fallback_iterator.cc:47-65).
func rangeSetContributesForHint(hintList []rune, segmentedFace FontDataForRangeSet) bool {
	for _, hint := range hintList {
		if segmentedFace.Contains(hint) {
			return true
		}
	}
	return false
}

// chooseHintIndex picks the character of hintList to ask system fallback
// with: the first one after the first with a script of its own, when there
// are several, else the first (FontFallbackIterator::ChooseHintIndex,
// font_fallback_iterator.cc:242-262).
func chooseHintIndex(hintList []rune) int {
	for i := 1; i < len(hintList); i++ {
		if hasLikelyScript(hintList[i]) {
			return i
		}
	}
	return 0
}

// uniqueSystemFontForHintList returns the fallback font for the hint
// character of hintList (fallbackFontForCharacter), "" when there is none
// or the character was asked for before: the shaper has tried that font
// (FontFallbackIterator::UniqueSystemFontForHintList,
// font_fallback_iterator.cc:264-284).
func (it *FontFallbackIterator) uniqueSystemFontForHintList(hintList []rune) string {
	if len(hintList) == 0 {
		return ""
	}
	hint := hintList[chooseHintIndex(hintList)]
	if hint == 0 {
		return ""
	}
	if _, ok := it.previouslyAskedFor[hint]; ok {
		return ""
	}
	it.previouslyAskedFor[hint] = struct{}{}
	return it.fontFallbackList.fallbackFontForCharacter(hint)
}

// scriptOf returns the name of c's Unicode script, "" for a character
// without one (Blink's USCRIPT_UNKNOWN).
func scriptOf(c rune) string {
	if v, ok := scriptCache.Load(c); ok {
		return v.(string)
	}
	script := ""
	for name, table := range unicode.Scripts {
		if unicode.Is(table, c) {
			script = name
			break
		}
	}
	scriptCache.Store(c, script)
	return script
}

// scriptCache holds scriptOf's answers: unicode.Scripts is a map of some
// 170 tables.
var scriptCache sync.Map

// kScriptCommon is the name of USCRIPT_COMMON, the script of the default
// row of genericFontFamilySettings.
const kScriptCommon = "Common"

// isCommonOrInheritedScript is Character::IsCommonOrInheritedScript: the
// character belongs to no one script.
func isCommonOrInheritedScript(c rune) bool {
	return unicode.In(c, unicode.Common, unicode.Inherited)
}

// hasLikelyScript is Character::HasLikelyScript: the character has a script
// other than Common, Inherited and Unknown.
func hasLikelyScript(c rune) bool {
	return !isCommonOrInheritedScript(c) && scriptOf(c) != ""
}

// getLastResortFallbackFont is the font tried when neither the list nor
// script fallback has a glyph: sans-serif in the list's last face. Blink's
// FontCache::GetLastResortFallbackFont (skia/font_cache_skia.cc:146-172)
// takes the fallback family of the description and then "Sans" and Arial,
// which fontconfig binds to Liberation Sans on the wpt.fyi runners
// (resolveBuiltinFamily).
func (l *FontFallbackList) getLastResortFallbackFont() string {
	bold, italic := l.lastFontFace()
	return l.fc.resolveBuiltinFamily("sans-serif", bold, italic)
}

// scriptFontFamilies are the fonts of some scripts in
// genericFontFamilySettings, bundled files by weight and slope: Blink's
// GenericFontFamilySettings::Standard and ::Fixed for a script.
type scriptFontFamilies struct {
	scripts  []string
	standard func(bold, italic bool) string
	fixed    func(bold, italic bool) string
}

// font returns the path of the row's font for l: the fixed one for a
// monospace font, else the standard one, FontSelector::FamilyNameFromSettings'
// choice by the description's generic family (font_selector.cc:73-87), in
// the list's last face.
func (f *scriptFontFamilies) font(l *FontFallbackList) string {
	bold, italic := l.lastFontFace()
	if l.mono {
		return f.fixed(bold, italic)
	}
	return f.standard(bold, italic)
}

// notoSansCJKFile is the one bundled face of Noto Sans CJK SC.
const notoSansCJKFile = "NotoSansCJKsc-Regular.otf"

// notoSansCJKPath is the bundled face of Noto Sans CJK SC, the regular one
// whatever the weight and slope: the face fontconfig gives Chrome for a
// bold or italic character too, which Blink then draws with synthetic bold
// and italic (FontCache::PlatformFallbackFontForCharacter,
// linux/font_cache_linux.cc:101-118). louis14 has no synthetic bold or
// oblique.
func notoSansCJKPath(bool, bool) string {
	return filepath.Join(defaultFontsDir(), notoSansCJKFile)
}

// fallbackFonts holds the rows of the per-script fallback family table, in
// the order their fonts are asked for a character the font of its script
// has no glyph for: the place of fontconfig's sorted font set
// (gfx::CachedFontSet, ui/gfx/font_fallback_linux.cc:454-476). The first
// row is the row of Common. A font bundled for another script gets its row
// here.
var fallbackFonts = []scriptFontFamilies{
	// The standard font is Chrome's default, Times New Roman, which the
	// bundled Liberation Serif stands for. The fixed font is Liberation
	// Mono: the "monospace" family is Atkinson Hyperlegible Mono here, the
	// font a monospace text is in already, which has Latin alone;
	// Liberation Mono is the monospace font fontconfig gives Chrome on the
	// wpt.fyi runners for a Greek, Cyrillic or Hebrew character, at the
	// same advance.
	{
		scripts: []string{kScriptCommon},
		standard: func(bold, italic bool) string {
			return liberationPath(defaultFontsDir(), "Serif", bold, italic)
		},
		fixed: func(bold, italic bool) string {
			return liberationPath(defaultFontsDir(), "Mono", bold, italic)
		},
	},
	// Noto Sans CJK SC, for a monospace font too: the wpt.fyi runners have
	// Noto Sans CJK from fonts-noto (wpt tools/docker/Dockerfile). The one
	// bundled face is the Simplified Chinese one, so the locale Blink hands
	// fontconfig to choose among the CJK faces with
	// (font_description.LocaleOrDefault(), linux/font_cache_linux.cc:88-95)
	// has nothing to choose here.
	{
		scripts:  []string{"Han", "Hiragana", "Katakana", "Hangul"},
		standard: notoSansCJKPath,
		fixed:    notoSansCJKPath,
	},
}

// genericFontFamilySettings is the per-script fallback family table, the
// rows of fallbackFonts by Unicode script name: Blink's
// GenericFontFamilySettings (platform/fonts/generic_font_family_settings.h),
// the per-script font preferences FontSelector::FamilyNameFromSettings
// reads (font_selector.cc:72-87). A script without a row has the row of
// Common, as a script without a setting has USCRIPT_COMMON's.
var genericFontFamilySettings = func() map[string]*scriptFontFamilies {
	settings := map[string]*scriptFontFamilies{}
	for i := range fallbackFonts {
		for _, script := range fallbackFonts[i].scripts {
			settings[script] = &fallbackFonts[i]
		}
	}
	return settings
}()

// kFallbackCoverageFontSize is the size the fonts of the table are opened
// at to ask whether they have a glyph: coverage does not depend on the
// size, and one size takes one font slot per font (openFont).
const kFallbackCoverageFontSize = 16

type fontCoverageKey struct {
	fontPath string
	c        rune
}

// fontCoverageCache holds fontContainsCharacter's answers, for the layout
// they were asked of (SetTextLayout).
var fontCoverageCache sync.Map

// fontContainsCharacter reports whether the font at fontPath has a glyph
// for c: FontPlatformData::FontContainsCharacter, here for the charset test
// of fontconfig's fallback (FcCharSetHasChar,
// ui/gfx/font_fallback_linux.cc:414).
func fontContainsCharacter(fontPath string, c rune) bool {
	key := fontCoverageKey{fontPath, c}
	if v, ok := fontCoverageCache.Load(key); ok {
		return v.(bool)
	}
	contains := GlyphForCharacter(fontPath, kFallbackCoverageFontSize, c) != 0
	fontCoverageCache.Store(key, contains)
	return contains
}

// fallbackFontForCharacter returns the path of the fallback font for c
// after the fonts of font-family: the font genericFontFamilySettings has
// for c's script or, when that font has no glyph for c, the first font of
// fallbackFonts that has one — CJK punctuation is of the Common script and
// only the CJK font has it. A character none of them has keeps the font of
// its script.
//
// It stands where Blink has FontCache::FallbackFontForCharacter
// (UniqueSystemFontForHintList, :279-281), which on Linux asks fontconfig
// for the first font, of those sorted for the description's locale, whose
// charset has the character (FontCache::PlatformFallbackFontForCharacter,
// linux/font_cache_linux.cc:66-97; gfx::CachedFontSet::GetFallbackFontForChar,
// ui/gfx/font_fallback_linux.cc:441-452). louis14 has no font manager, only
// bundled files, and by Ian's decision of 2026-12-20 (LOU-1126) picks the
// family by the character's script from this table first.
func (l *FontFallbackList) fallbackFontForCharacter(c rune) string {
	families, ok := genericFontFamilySettings[scriptOf(c)]
	if !ok {
		families = genericFontFamilySettings[kScriptCommon]
	}
	scriptFont := families.font(l)
	if fontContainsCharacter(scriptFont, c) {
		return scriptFont
	}
	for i := range fallbackFonts {
		if font := fallbackFonts[i].font(l); fontContainsCharacter(font, c) {
			return font
		}
	}
	return scriptFont
}
