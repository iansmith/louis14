package text

import (
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"unicode"

	"louis14/pkg/css"
)

// Chromium sources named in this file are @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b: Blink's under
// third_party/blink/renderer/platform/fonts/, and ui/gfx/. A bare :line is of
// font_fallback_iterator.cc.

// fallbackStage is FontFallbackIterator::FallbackStage
// (font_fallback_iterator.h:72-80). Not ported: kPreferencesFonts, which
// Blink itself never enters.
type fallbackStage int

const (
	kFontGroupFonts fallbackStage = iota
	kSegmentedFace
	kFallbackPriorityFonts
	kSystemFonts
	kFirstCandidateForNotdefGlyph
	kOutOfLuck
)

// FontFallbackIterator hands HarfBuzzShaper the fonts of a FontFallbackList
// one at a time, then the fallback fonts that have the characters still
// unshaped, then the last resort font, and at last the first font again to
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
	fontFallbackPriority               FontFallbackPriority
}

func newFontFallbackIterator(list *FontFallbackList, fallbackPriority FontFallbackPriority) *FontFallbackIterator {
	return &FontFallbackIterator{
		fontFallbackList:                   list,
		fontFallbackPriority:               fallbackPriority,
		previouslyAskedFor:                 map[rune]struct{}{},
		uniqueFontDataForRangeSetsReturned: map[string]struct{}{},
	}
}

// Reset starts over with the first font of the list, for a second pass over
// the same text (FontFallbackIterator::Reset, :28-36).
func (it *FontFallbackIterator) Reset() {
	*it = *newFontFallbackIterator(it.fontFallbackList, it.fontFallbackPriority)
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
	case kFallbackPriorityFonts:
		// Only one: system fallback for each character is next.
		it.fallbackStage = kSystemFonts
		return it.uniqueOrNext(FontDataForRangeSet{fontPath: it.fallbackPriorityFont(hintList[0])}, hintList)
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
		if isNonTextFallbackPriority(it.fontFallbackPriority) {
			it.fallbackStage = kFallbackPriorityFonts
		}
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

// fallbackPriorityFont returns the fallback font for hint in the
// presentation the segment asks for, "" when there is none
// (FontFallbackIterator::FallbackPriorityFont, :232-239).
func (it *FontFallbackIterator) fallbackPriorityFont(hint rune) string {
	return it.fontFallbackList.fallbackFontForCharacter(hint, it.fontFallbackPriority)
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
	return it.fontFallbackList.fallbackFontForCharacter(hint, FontFallbackPriorityText)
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
// system fallback has a glyph, in the list's last face: Blink's
// FontCache::GetLastResortFallbackFont (skia/font_cache_skia.cc:148-174 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :146-172 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is the font of the fallback
// family of the description's generic family (getFallbackFontFamily), so a
// list that ends in serif has the serif font and one that ends in monospace
// the fixed one. Without a generic family, and for one no bundled font
// stands for (cursive, fantasy), it is the font of "Sans" and Arial, which
// Blink asks for next and fontconfig binds to Liberation Sans on the wpt.fyi
// runners (resolveBuiltinFamily).
//
// no Blink analog: without a generic family Blink first asks Skia for the
// font of no family at all (FontCache::CreateTypeface,
// skia/font_cache_skia.cc:308-309 @
// feb46ee808abee961e9321277b70b55697d3f8ad), which is fontconfig's default;
// louis14 has no font manager, and "Sans" stands for it.
func (l *FontFallbackList) getLastResortFallbackFont() string {
	bold, italic := l.lastFontFace()
	if family := getFallbackFontFamily(l.genericFamily); family != "" {
		if path := l.fc.resolveBuiltinFamily(family, bold, italic); path != "" {
			return path
		}
	}
	return l.fc.resolveBuiltinFamily("sans-serif", bold, italic)
}

// scriptFontFamilies is a row of fallbackFonts: the scripts it is the row
// of and their font, Blink's GenericFontFamilySettings::Standard for a
// script. standard is a family name resolveBuiltinFamily knows. languages
// are the content languages fontconfig knows the row's font as a font of,
// as language subtags in lower case: see fallbackFontsForLocale.
//
// There is no fixed font beside the standard one: system fallback is asked
// with the character and the description's locale, not with its generic
// family (FontCache::PlatformFallbackFontForCharacter,
// linux/font_cache_linux.cc:68-114 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :66-94 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a monospace text has the
// font any other text has. GenericFontFamilySettings::Fixed is read for the
// entry monospace of font-family alone (familyNameFromSettings).
type scriptFontFamilies struct {
	scripts   []string
	languages []string
	standard  string
}

// fallbackFonts holds the fonts system fallback has, in the order they are
// asked for a character after the row of the content language
// (fallbackFontsForLocale) and the row of the character's script: the place
// of fontconfig's font set sorted for the locale (gfx::CachedFontSet,
// ui/gfx/font_fallback_linux.cc:454-479). The first row is the row of
// Common. A font bundled for another script gets its row here.
var fallbackFonts = []scriptFontFamilies{
	// The standard font is Chrome's default, Times New Roman, which the
	// bundled Liberation Serif stands for.
	{scripts: []string{kScriptCommon}, standard: css.StandardFontFamily},
	// The wpt.fyi runners have Noto Sans CJK from fonts-noto (wpt
	// tools/docker/Dockerfile). This row has the Simplified Chinese face
	// for every content language: choosing the fallback face by the
	// content language is not done (LOU-1275), though the faces of the
	// other regions are bundled and found by their names. The content
	// language does put the row before Liberation: the face has the
	// characters of Japanese, Korean and Chinese, and is a font of those
	// languages to fontconfig, and of the Chinese languages fontconfig has
	// an orthography for: cmn, hak and lzh have zh_tw's, yue has zh_hk's
	// and nan has zh_tw's and en's (third_party/fontconfig/src/fc-lang/*.orth
	// @ fontconfig d62c2ab2). It has every character of ja.orth, ko.orth,
	// zh_cn.orth, zh_tw.orth, zh_hk.orth and en.orth (checked with
	// fontCoverage), and its OS/2 table names more than one CJK code page,
	// so fontconfig holds it to no single one of these languages
	// (FcLangSetFromCharSet, src/fclang.c:95-170; FcLangIsExclusiveFromOs2,
	// :1028-1058, @ the same revision).
	{
		scripts:   []string{"Han", "Hiragana", "Katakana", "Hangul"},
		languages: []string{"ja", "ko", "zh", "cmn", "hak", "lzh", "nan", "yue"},
		standard:  "Noto Sans CJK SC",
	},
	// A script each, with the font fontconfig sorts first of those with its
	// letters, on the wpt.fyi runners. The languages are those the font is
	// sorted before all others for, of the languages fontconfig has an
	// orthography for (fc-lang/*.orth); Tai Nüa (tdd) has none. The runners'
	// image is Ubuntu 22.04, whose fonts-noto is 20201225 (wpt
	// tools/docker/Dockerfile). The order was worked out with fontconfig
	// 2.15 over those fonts alone, not with the revision Chromium bundles,
	// d62c2ab2. DejaVu Sans, which the runners have too, has its row below.
	{
		scripts:   []string{"Devanagari"},
		languages: []string{"bh", "bho", "hi", "kok", "mr", "ne", "sa", "hne", "mai", "brx", "sat", "doi", "anp", "bhb", "hif", "mag", "raj", "the"},
		standard:  "Noto Sans Devanagari",
	},
	{scripts: []string{"Thai"}, languages: []string{"th"}, standard: "Noto Sans Thai"},
	{scripts: []string{"Lao"}, languages: []string{"lo"}, standard: "Noto Sans Lao"},
	{scripts: []string{"Myanmar"}, languages: []string{"my", "mnw", "shn"}, standard: "Noto Sans Myanmar"},
	{scripts: []string{"Khmer"}, languages: []string{"km"}, standard: "Noto Sans Khmer"},
	{scripts: []string{"Tai_Le"}, standard: "Noto Sans Tai Le"},
	{scripts: []string{"Bengali"}, languages: []string{"bn", "as", "mni"}, standard: "Noto Sans Bengali"},
	{scripts: []string{"Tibetan"}, languages: []string{"bo", "dz"}, standard: "Noto Serif Tibetan"},
	// Liberation Sans is installed on the wpt.fyi runners (fonts-liberation)
	// and so is in fontconfig's set as every installed font is. It has a
	// few characters no font before it has (U+263F MERCURY). Its place in the
	// sorted set was not worked out: it is after the rows above, the row of no
	// script and no language.
	{standard: "sans-serif"},
	// DejaVu Sans is the font of Arabic on the wpt.fyi runners, and of the
	// other characters no font above has, Ogham and Canadian Aboriginal
	// syllables among them. That is what Chrome's screenshots on wpt.fyi show:
	// drawn with it, the Arabic of css-text/boundary-shaping/
	// boundary-shaping-009, the syllables of css-text/hyphens/i18n/
	// hyphens-i18n-auto-006 and the Ogham of css-text/white-space/
	// trailing-ogham-001 are theirs pixel by pixel. It is after every other
	// row, so that it takes no character from a font that was there before it.
	//
	// The languages are those whose orthography in fc-lang it has every
	// character of and that no font above is sorted before it for. Kurdish and
	// Azerbaijani are left out, as they are written in Latin letters too, and
	// Kashmiri, which has letters neither this font nor the next has.
	{
		scripts:   []string{"Arabic"},
		languages: []string{"ar", "fa", "pes", "prs", "ug", "ota", "sd", "ckb"},
		standard:  "DejaVu Sans",
	},
	// Urdu and Lahnda have two letters DejaVu Sans lacks, U+06C3 and U+06D2, so
	// their font is Noto Kufi Arabic, from fonts-noto. It is that of Pashto in
	// Afghanistan (ps-AF) and Punjabi in Pakistan (pa-PK) as well, but not of
	// ps and pa, which a row cannot tell from them (fallbackFontsForLocale).
	{languages: []string{"ur", "lah"}, standard: "Noto Kufi Arabic"},
}

// fallbackFontsForLocale returns the row of fallbackFonts whose font is a
// font of the content language locale, nil when none is: the row system
// fallback asks first. Blink hands the description's locale to fontconfig
// as FC_LANG (font_description.LocaleOrDefault(),
// linux/font_cache_linux.cc:89-97; CachedFontSet::CreateFcFontSetForLocale,
// ui/gfx/font_fallback_linux.cc:454-479), and FcFontSort puts the fonts
// that have the language before every font that has not, ahead of the
// order of the default families: PRI_LANG is before PRI_FAMILY_WEAK
// (third_party/fontconfig/src/src/fcmatch.c:321-335 @ fontconfig d62c2ab2,
// the revision of DEPS:2179-2180 @ the SHA above). A font has the language
// whatever follows the language subtag of the locale, which ends at "-"
// alone, and "und" is no language (FcLangCompare, src/fclang.c:326-363 @
// the same revision): Blink hands the tag over as the content wrote it, so
// ja_JP is no language here, though LocaleToScriptCodeForFontSelection
// reads it as Japanese.
// Liberation is no font of Japanese, Chinese or Korean; Noto Sans CJK is.
// A language both have (English: the default locale, when the content has
// none) or neither has (Thai) leaves the rows in their order, the row of
// Common first.
//
// The pattern has the language alone, no family and no spacing: a
// monospace text has the same font.
func fallbackFontsForLocale(locale string) *scriptFontFamilies {
	language, _, _ := strings.Cut(locale, "-")
	language = strings.ToLower(language)
	for i := range fallbackFonts {
		if slices.Contains(fallbackFonts[i].languages, language) {
			return &fallbackFonts[i]
		}
	}
	return nil
}

// genericFontFamilySettings is the per-script fallback family table, the
// rows of fallbackFonts by Unicode script name: Blink's
// GenericFontFamilySettings (platform/fonts/generic_font_family_settings.h),
// the per-script font preferences FontSelector::FamilyNameFromSettings
// reads (font_selector.cc:72-87). A script without a row has the rows of
// fallbackFonts in their order, the row of Common first after the content
// language's (fallbackFontsForLocale), as a script without a setting has
// USCRIPT_COMMON's.
var genericFontFamilySettings = func() map[string]*scriptFontFamilies {
	settings := map[string]*scriptFontFamilies{}
	for i := range fallbackFonts {
		for _, script := range fallbackFonts[i].scripts {
			settings[script] = &fallbackFonts[i]
		}
	}
	return settings
}()

// font returns the path of the row's font for l: the standard one, in the
// list's last face; "" when that file is not in this checkout, as fontconfig's
// set has the installed fonts alone.
func (f *scriptFontFamilies) font(l *FontFallbackList) string {
	bold, italic := l.lastFontFace()
	fontPath := l.fc.resolveBuiltinFamily(f.standard, bold, italic)
	if !isFontInstalled(fontPath) {
		return ""
	}
	return fontPath
}

// isFontInstalled reports whether there is a file at fontPath, looked for once.
// The fonts are not in the repository: that one is missing is logged.
func isFontInstalled(fontPath string) bool {
	if installed, ok := fontInstalledCache.Load(fontPath); ok {
		return installed.(bool)
	}
	_, err := os.Stat(fontPath)
	if _, looked := fontInstalledCache.LoadOrStore(fontPath, err == nil); !looked && err != nil {
		log.Printf("[font] %v: system fallback goes on without it", err)
	}
	return err == nil
}

// fontInstalledCache holds isFontInstalled's answers by path.
var fontInstalledCache sync.Map

// kFallbackCoverageFontSize is the size a font of fallbackFonts is opened
// at to ask whether it has a glyph: coverage does not depend on the size,
// and one size takes one font slot per font (openFont).
const kFallbackCoverageFontSize = 16

type fontCoverageKey struct {
	fontPath string
	c        rune
}

// fontCoverageCache holds fontCoverage's known answers. The fonts are
// bundled files, whose glyphs do not change, and a new layout has the
// glyph provider of the one before it (SetTextLayout).
var fontCoverageCache sync.Map

// fontContainsCharacter reports whether the font at fontPath has a glyph
// for c: the charset test of fontconfig's fallback (FcCharSetHasChar,
// ui/gfx/font_fallback_linux.cc:413-415). fontconfig reads the font's
// character map; louis14 shapes c alone, as GlyphForCharacter does, and
// the font has c when no glyph of the result is .notdef: a lone mark is
// set on a dotted circle the font may have without the mark. The space
// glyph HarfBuzz sets U+3000 with in a font without it is no glyph either,
// as in HarfBuzzShaper::ExtractShapeResults
// (shaping/harfbuzz_shaper.cc:683-690). HarfBuzz's other substitutes, for
// the spaces U+2000 to U+200A, U+202F and U+205F and for U+2011, still
// count as the font's glyphs.
//
// A font that does not open (openFont; for want of a font slot, say) or
// does not shape has a coverage nobody knows: it is taken to have c, so
// that it is handed out and shaping with it finds out, as with a font of
// the list.
func fontContainsCharacter(fontPath string, c rune) bool {
	contains, known := fontCoverage(fontPath, c)
	return contains || !known
}

// fontCoverage is whether the font has c and whether that is known: a
// font of unknown coverage is not said to have c. An unknown answer is not
// kept: it is not a fact of the font file, as the
// kept ones are. No font, "", has no character.
func fontCoverage(fontPath string, c rune) (contains, known bool) {
	if fontPath == "" {
		return false, true
	}
	key := fontCoverageKey{fontPath, c}
	if v, ok := fontCoverageCache.Load(key); ok {
		return v.(bool), true
	}
	shape := horizontalGlyphShaper(kFallbackCoverageFontSize, nil).shape
	glyphs, ok := shape(fontPath, string(c), false)
	if !ok {
		return false, false
	}
	contains = len(glyphs) > 0 && !slices.ContainsFunc(glyphs, func(g ShapeResultGlyph) bool { return g.Glyph == 0 })
	if contains && c == kIdeographicSpace {
		space, _ := shape(fontPath, string(kSpace), false)
		contains = len(space) == 0 || glyphs[0].Glyph != space[0].Glyph
	}
	fontCoverageCache.Store(key, contains)
	return contains, true
}

// isPrivateUse is Character::IsPrivateUse: the general category Co.
func isPrivateUse(c rune) bool { return unicode.Is(unicode.Co, c) }

// isNonCharacter is Character::IsNonCharacter (ICU's U_IS_UNICODE_NONCHAR):
// U+FDD0 to U+FDEF and the last two code points of each plane.
func isNonCharacter(c rune) bool {
	return c >= 0xFDD0 && (c <= 0xFDEF || c&0xFFFE == 0xFFFE) && c <= unicode.MaxRune
}

// fallbackFontForCharacter returns the path of the fallback font for c
// after the fonts of font-family: the first font that has a glyph for c,
// of the row of the content language (fallbackFontsForLocale), of the row
// genericFontFamilySettings has for c's script and then of the rows of
// fallbackFonts in their order, and the colour emoji font last; "" when none
// has, and for a private use character or a noncharacter
// (FontCache::FallbackFontForCharacter, font_cache.cc:242-244). After ""
// the iterator has the last resort font left (Next,
// font_fallback_iterator.cc:136-157).
//
// It stands where Blink has FontCache::FallbackFontForCharacter
// (UniqueSystemFontForHintList, :279-281), which on Linux asks fontconfig
// for the first font, of those sorted for the description's locale, whose
// charset has the character (FontCache::PlatformFallbackFontForCharacter,
// linux/font_cache_linux.cc:66-97; gfx::CachedFontSet::GetFallbackFontForChar,
// ui/gfx/font_fallback_linux.cc:441-451). louis14 has no font manager, only
// bundled files: the row of the content language first, then the row of
// the character's script, stand for the locale's sort. So in Japanese text
// a character Liberation has too, U+25CF, comes from the CJK font, as a
// Latin letter the list has no glyph for does. CJK punctuation is of the
// Common script and only the CJK font has it; a script without a font,
// Thai, has none (LOU-1203).
//
// For an emoji presentation the character asked for is U+1F46A FAMILY,
// whatever c is, in the hope of an emoji font
// (linux/font_cache_linux.cc:71-77), and the locale is und-Zsye (:91-94;
// kColorEmojiLocale, font_cache.cc:82), for which fontconfig has the colour
// emoji font first.
//
// Not ported: the regular face of the description's own family tried first
// for a bold or italic description (FallbackOnStandardFontStyle,
// linux/font_cache_linux.cc:79-87), and the synthetic bold of the font
// found (linux/font_cache_linux.cc:104-136): a bold description has the
// font's bold face here, which Blink at this SHA has only when fontconfig
// finds it. Its synthetic italic is paint's (SyntheticItalic).
func (l *FontFallbackList) fallbackFontForCharacter(c rune, fallbackPriority FontFallbackPriority) string {
	if isPrivateUse(c) || isNonCharacter(c) {
		return ""
	}
	if isEmojiPresentationEmoji(fallbackPriority) {
		c = kFamily
		if font := colorEmojiFontFor(c); font != "" {
			return font
		}
	}
	// The row of the content language is ahead of the others for what
	// its font is known to have: a font of unknown coverage has its turn
	// in the order below, where it does not take the character from a
	// font known to have it that was first before.
	if row := fallbackFontsForLocale(l.fc.locale); row != nil {
		font := row.font(l)
		if contains, _ := fontCoverage(font, c); contains {
			return font
		}
	}
	scriptRow := genericFontFamilySettings[scriptOf(c)]
	if scriptRow != nil {
		if font := scriptRow.font(l); fontContainsCharacter(font, c) {
			return font
		}
	}
	for i := range fallbackFonts {
		row := &fallbackFonts[i]
		if row == scriptRow {
			continue
		}
		if font := row.font(l); fontContainsCharacter(font, c) {
			return font
		}
	}
	// Last, as the font of no language: fontconfig's order has colour fonts
	// too (CreateFcFontSetForLocale, ui/gfx/font_fallback_linux.cc:454-479).
	return colorEmojiFontFor(c)
}

// kFamily is uchar::kFamily, U+1F46A FAMILY (its use:
// linux/font_cache_linux.cc:76).
const kFamily rune = 0x1F46A

// colorEmojiFontFor returns the path of the bundled Noto Color Emoji, "" when
// it has no glyph for c, is not in this checkout or cannot be opened. Its
// character map is asked first: the file is large, and most characters no
// other font has are not in it.
func colorEmojiFontFor(c rune) string {
	fontPath, data := bundledColorEmojiFont()
	if data == nil {
		return ""
	}
	if _, ok := data.nominalGlyph(c); !ok || registerColorEmojiFont() != nil {
		return ""
	}
	return fontPath
}

// bundledColorEmojiFont returns the path and the data of the Noto Color Emoji
// of the fonts directory, looked for once.
var bundledColorEmojiFont = sync.OnceValues(func() (fontPath string, data *harfBuzzFontData) {
	fontPath = filepath.Join(defaultFontsDir(), "NotoColorEmoji-Regular.ttf")
	return fontPath, readColorEmojiFont(fontPath)
})

// readColorEmojiFont returns the data of the font at fontPath. The font is not
// in the repository: when it cannot be read that is logged, and nil returned.
func readColorEmojiFont(fontPath string) *harfBuzzFontData {
	data := harfBuzzFontDataForPath(nil, fontPath)
	if data == nil {
		log.Printf("[font] %s cannot be read: emoji have no fallback font", fontPath)
	}
	return data
}

// registerColorEmojiFont registers bundledColorEmojiFont with the
// GlyphProvider, once: the provider opens a font by its family, and of the
// files finds only those fonts/fonts.csv lists.
var registerColorEmojiFont = sync.OnceValue(func() error {
	fontPath, _ := bundledColorEmojiFont()
	data, err := os.ReadFile(fontPath)
	if err == nil {
		family, variant := FontPathToFamilyVariant(fontPath)
		err = registerFontBuffer(CurrentProvider(), family, variant, data)
	}
	if err != nil {
		log.Printf("[font] %s: %v", fontPath, err)
	}
	return err
})
