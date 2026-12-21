package text

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

// LineBreakType is blink::LineBreakType (platform/text/
// text_break_iterator.h:78-100 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type LineBreakType uint8

const (
	LineBreakNormal LineBreakType = iota
	// LineBreakBreakAll is word-break: break-all: breaks between letters
	// and digits, but not before or after certain punctuation.
	LineBreakBreakAll
	// LineBreakBreakCharacter breaks at every grapheme cluster boundary
	// (line-break: anywhere, overflow-wrap: anywhere).
	LineBreakBreakCharacter
	// LineBreakKeepAll is word-break: keep-all: no break between letters
	// and digits, those of scripts that need a dictionary excepted.
	LineBreakKeepAll
	// LineBreakPhrase is word-break: auto-phrase. Blink runs the normal
	// rules with ICU's phrase dictionary (the "@lw=phrase" locale keyword);
	// the UAX #14 engine here has none, so it breaks as LineBreakNormal.
	LineBreakPhrase
)

// BreakSpaceType is blink::BreakSpaceType (platform/text/
// text_break_iterator.h:104-113 @ a9f50e52): where a line may break around
// the collapsible spaces.
type BreakSpaceType uint8

const (
	// BreakAfterSpaceRun breaks after a run of spaces.
	BreakAfterSpaceRun BreakSpaceType = iota
	// BreakAfterEverySpace breaks after every space, leading ones included
	// (white-space: break-spaces).
	BreakAfterEverySpace
)

// LineBreakStrictness is blink::LineBreakStrictness (platform/text/
// layout_locale.h:28 @ a9f50e52), the line-break property's level.
type LineBreakStrictness uint8

const (
	LineBreakStrictnessDefault LineBreakStrictness = iota
	LineBreakStrictnessNormal
	LineBreakStrictnessStrict
	LineBreakStrictnessLoose
)

// lineBreakClass is a Line_Break class of UAX #14, numbered as ICU's
// ULineBreak (icu4c uchar.h): breakAllLineBreakClassTable is indexed by it.
type lineBreakClass uint8

const (
	lineBreakXX lineBreakClass = iota
	lineBreakAI
	lineBreakAL
	lineBreakB2
	lineBreakBA
	lineBreakBB
	lineBreakBK
	lineBreakCB
	lineBreakCL
	lineBreakCM
	lineBreakCR
	lineBreakEX
	lineBreakGL
	lineBreakHY
	lineBreakID
	lineBreakIN
	lineBreakIS
	lineBreakLF
	lineBreakNS
	lineBreakNU
	lineBreakOP
	lineBreakPO
	lineBreakPR
	lineBreakQU
	lineBreakSA
	lineBreakSG
	lineBreakSP
	lineBreakSY
	lineBreakZW
	lineBreakNL
	lineBreakWJ
	lineBreakH2
	lineBreakH3
	lineBreakJL
	lineBreakJT
	lineBreakJV
	lineBreakCP
	lineBreakCJ
	lineBreakHL
	lineBreakRI
	lineBreakEB
	lineBreakEM
	lineBreakZWJ
	lineBreakAK
	lineBreakAP
	lineBreakAS
	lineBreakVF
	lineBreakVI
	lineBreakHH
	lineBreakClassCount
)

// lineBreakClassRange gives the class of the code points lo to hi.
type lineBreakClassRange struct {
	lo, hi rune
	class  lineBreakClass
}

// lineBreakClassOf returns the Line_Break class of a character, unresolved
// (AI, CJ, SA, SG and XX are answered as such), as ICU's
// u_getIntPropertyValue(ch, UCHAR_LINE_BREAK) does for Blink.
func lineBreakClassOf(r rune) lineBreakClass {
	i := sort.Search(len(lineBreakClassRanges), func(i int) bool {
		return lineBreakClassRanges[i].hi >= r
	})
	if i < len(lineBreakClassRanges) && lineBreakClassRanges[i].lo <= r {
		return lineBreakClassRanges[i].class
	}
	return lineBreakXX
}

// breakAllLineBreakClassTable is Blink's kBreakAllLineBreakClassTable
// (platform/text/text_break_iterator.cc:48-110 @ a9f50e52), the break
// opportunities word-break: break-all adds. A row is the class of the
// character before the position; the bit 0x80 >> (class % 8) of byte
// class / 8 is the class of the character after it. A 1 is an added
// opportunity; a 0 leaves the pair to the normal rules, it does not forbid
// a break.
//
//	XX AI AL B2 BA BB BK CB | CL CM CR EX GL HY ID IN | IS LF NS NU OP PO PR QU |
//	SA SG SP SY ZW NL WJ H2 | H3 JL JT JV CP CJ HL RI | EB EM ZWJ AK AP AS VF VI | HH
var breakAllLineBreakClassTable = [lineBreakClassCount][lineBreakClassCount/8 + 1]uint8{
	lineBreakAI: {0b01101000, 0b00000100, 0b00011010, 0b10000000, 0b00000010},
	lineBreakAL: {0b01101000, 0b00000100, 0b00011010, 0b10000000, 0b00000010},
	lineBreakBA: {0b01101000, 0b00000100, 0b00011010, 0b10000000, 0b00000010},
	lineBreakCL: {0b01101000, 0b00000100, 0b00010010, 0b00000000, 0b00000010},
	lineBreakEX: {0b01101000, 0b00000100, 0b00010110, 0b00000000, 0b00000010},
	lineBreakHY: {0b00000000, 0b00000000, 0b00010000, 0b00000000, 0b00000000},
	lineBreakIS: {0b01101000, 0b00000100, 0b00010000, 0b00000000, 0b00000010},
	lineBreakNU: {0b01101000, 0b00000100, 0b00011010, 0b10000000, 0b00000010},
	lineBreakPO: {0b01101000, 0b00000100, 0b00010110, 0b00000000, 0b00000010},
	lineBreakPR: {0b00000000, 0b00000000, 0b00000100, 0b00000000, 0b00000000},
	lineBreakSA: {0b01101000, 0b00000100, 0b00011010, 0b10000000, 0b00000010},
	lineBreakSY: {0b01101000, 0b00000100, 0b00011010, 0b10000000, 0b00000010},
	lineBreakCP: {0b01101000, 0b00000100, 0b00010010, 0b10000000, 0b00000010},
	lineBreakHL: {0b01101000, 0b00000100, 0b00011010, 0b10000000, 0b00000010},
}

const (
	softHyphen = '\u00AD'
	hyphen     = '\u2010'
	enDash     = '\u2013'
)

// lineBreakPropertyValue is Blink's LineBreakPropertyValue
// (text_break_iterator.cc:116-123 @ a9f50e52): the class of a character for
// break-all, where '+' counts as a letter.
func lineBreakPropertyValue(r rune) lineBreakClass {
	if r == '+' {
		return lineBreakAL
	}
	return lineBreakClassOf(r)
}

// shouldBreakAfterBreakAll is Blink's ShouldBreakAfterBreakAll
// (text_break_iterator.cc:125-149 @ a9f50e52): whether break-all adds an
// opportunity between a character of class last and the character r of
// class class.
func shouldBreakAfterBreakAll(last, class lineBreakClass, r rune, strictness LineBreakStrictness) bool {
	if breakAllLineBreakClassTable[last][class/8]&(0x80>>(class%8)) == 0 {
		return false
	}
	// LB21: no break before a Break After character (U+1361 ETHIOPIC
	// WORDSPACE), U+007C excepted, unless line-break: loose relaxes it for
	// hyphens.
	return class != lineBreakBA || r == '|' || strictness == LineBreakStrictnessLoose
}

// isLetterOrNumber16 and isMark16 test the general category of a UTF-16
// code unit, as Blink's u_charType(UChar) does: a character past U+FFFF is
// two surrogates there, which are neither letters, digits nor marks.
func isLetterOrNumber16(r rune) bool {
	return r <= 0xFFFF && (unicode.IsLetter(r) || unicode.IsNumber(r))
}

func isMark16(r rune) bool {
	return r <= 0xFFFF && unicode.IsMark(r)
}

// shouldKeepAfterKeepAll is Blink's ShouldKeepAfterKeepAll
// (text_break_iterator.cc:157-165 @ a9f50e52): word-break: keep-all
// forbids a break between two letters or digits, unless one is of a script
// that breaks by dictionary (class SA). A combining mark stands for the
// character before it.
func shouldKeepAfterKeepAll(lastLast, last, next rune) bool {
	pre := last
	if isMark16(last) {
		pre = lastLast
	}
	return isLetterOrNumber16(pre) && lineBreakClassOf(pre) != lineBreakSA &&
		isLetterOrNumber16(next) && lineBreakClassOf(next) != lineBreakSA
}

// IsBreakableSpace is LazyLineBreakIterator::IsBreakableSpace
// (text_break_iterator.h:203-205 @ a9f50e52).
func IsBreakableSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n'
}

// isOtherSpaceSeparator is Character::IsOtherSpaceSeparator
// (platform/text/character.h:156-158 @ a9f50e52).
func isOtherSpaceSeparator(r rune) bool {
	return r == kIdeographicSpace
}

func isASCIIAlphanumeric(r rune) bool {
	return '0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}

// fastBreakResult is Blink's FastBreakResult (text_break_iterator.cc:167 @
// a9f50e52).
type fastBreakResult uint8

const (
	fastNoBreak fastBreakResult = iota
	fastCanBreak
	fastUnknown
)

// lineBreakContextChar is LazyLineBreakIterator::Context::ContextChar
// (text_break_iterator.cc:174-183 @ a9f50e52).
type lineBreakContextChar struct {
	ch      rune
	isSpace bool
}

// lineBreakContext is LazyLineBreakIterator::Context
// (text_break_iterator.cc:169-265 @ a9f50e52): the character after a
// position and the two before it. Blink's holds UTF-16 code units; this
// holds characters.
type lineBreakContext struct {
	current     lineBreakContextChar
	currentSize int // in bytes
	last        lineBreakContextChar
	lastLastCh  rune
}

// newLineBreakContext reads the characters before index, none of them from
// before startOffset.
func newLineBreakContext(text string, startOffset, index int) lineBreakContext {
	var c lineBreakContext
	if index > startOffset {
		last, size := utf8.DecodeLastRuneInString(text[startOffset:index])
		c.last = lineBreakContextChar{last, IsBreakableSpace(last)}
		if index-size > startOffset {
			c.lastLastCh, _ = utf8.DecodeLastRuneInString(text[startOffset : index-size])
		}
	}
	return c
}

// fetch reads the character at index, and answers false at the end of text.
func (c *lineBreakContext) fetch(text string, index int) bool {
	if index >= len(text) {
		return false
	}
	ch, size := utf8.DecodeRuneInString(text[index:])
	c.current = lineBreakContextChar{ch, IsBreakableSpace(ch)}
	c.currentSize = size
	return true
}

// advance moves to the next position and returns it.
func (c *lineBreakContext) advance(index int) int {
	c.lastLastCh = c.last.ch
	c.last = c.current
	return index + c.currentSize
}

// shouldBreakFast is Context::ShouldBreakFast (text_break_iterator.cc
// :216-260 @ a9f50e52): the answer of the pair table for two characters it
// holds, fastUnknown for the others.
func (c *lineBreakContext) shouldBreakFast(disableSoftHyphen bool) fastBreakResult {
	lastCh, ch := c.last.ch, c.current.ch
	if lastCh < fastLineBreakMinChar || ch < fastLineBreakMinChar {
		return fastNoBreak
	}
	// U+002D HYPHEN-MINUS depends on the context.
	if lastCh == '-' {
		if ch > 0x7F {
			// The Unicode algorithm takes more context into account.
			return fastUnknown
		}
		if '0' <= ch && ch <= '9' {
			// No break between '-' and a digit where the '-' may be a
			// minus sign, but one in "ABCD-1234" and "1234-5678", which
			// long URLs have.
			if isASCIIAlphanumeric(c.lastLastCh) {
				return fastCanBreak
			}
			return fastNoBreak
		}
	}
	if lastCh <= fastLineBreakMaxChar && ch <= fastLineBreakMaxChar {
		ch2 := ch - fastLineBreakMinChar
		if fastLineBreakTable[lastCh-fastLineBreakMinChar][ch2/8]&(1<<(ch2%8)) == 0 {
			return fastNoBreak
		}
		if disableSoftHyphen && lastCh == softHyphen {
			return fastNoBreak
		}
		return fastCanBreak
	}
	return fastUnknown
}

// LazyLineBreakIterator answers where a line may break in a text. It is
// blink::LazyLineBreakIterator (platform/text/text_break_iterator.h:118-272,
// text_break_iterator.cc:267-484 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A position is a byte offset
// into the text, between two characters, and stands for a break before the
// character at it; Blink's positions count UTF-16 code units.
//
// The pair table answers for the characters up to U+00FF, and the rules of
// UAX #14 for the others. Blink asks ICU's line break iterator for those;
// here the go-text segmenter applies them (see uax14LineBreaks for how
// ICU's tailorings are had).
type LazyLineBreakIterator struct {
	text              string
	locale            string
	startOffset       int
	breakType         LineBreakType
	breakSpace        BreakSpaceType
	strictness        LineBreakStrictness
	disableSoftHyphen bool

	// lineBreaks[i] says that UAX #14 allows a break before the byte
	// startOffset+i; graphemeEnds are the ends of the grapheme clusters of
	// text[startOffset:], counted from startOffset. Both are computed when
	// first asked for (Blink's iterator_ and character_iterator_).
	lineBreaks   []bool
	graphemeEnds []int
}

// NewLazyLineBreakIterator returns an iterator over text. The locale is a
// BCP 47 language tag, or empty.
func NewLazyLineBreakIterator(text, locale string, breakType LineBreakType) *LazyLineBreakIterator {
	return &LazyLineBreakIterator{text: text, locale: locale, breakType: breakType}
}

// StartOffset returns the offset the text before which is disregarded.
func (it *LazyLineBreakIterator) StartOffset() int { return it.startOffset }

// SetStartOffset makes the iterator disregard the text before offset: no
// rule looks back past it. It also bounds the text the UAX #14 rules are
// run over, which is all of it from the start offset.
func (it *LazyLineBreakIterator) SetStartOffset(offset int) {
	if offset < 0 || offset > len(it.text) {
		panic("text: LazyLineBreakIterator start offset out of range")
	}
	it.startOffset = offset
	it.releaseIterator()
}

func (it *LazyLineBreakIterator) Locale() string { return it.locale }

func (it *LazyLineBreakIterator) SetLocale(locale string) {
	if locale != it.locale {
		it.locale = locale
		it.lineBreaks = nil
	}
}

func (it *LazyLineBreakIterator) BreakType() LineBreakType { return it.breakType }

func (it *LazyLineBreakIterator) SetBreakType(breakType LineBreakType) { it.breakType = breakType }

func (it *LazyLineBreakIterator) BreakSpace() BreakSpaceType { return it.breakSpace }

func (it *LazyLineBreakIterator) SetBreakSpace(breakSpace BreakSpaceType) {
	it.breakSpace = breakSpace
}

func (it *LazyLineBreakIterator) Strictness() LineBreakStrictness { return it.strictness }

func (it *LazyLineBreakIterator) SetStrictness(strictness LineBreakStrictness) {
	if strictness != it.strictness {
		it.strictness = strictness
		it.lineBreaks = nil
	}
}

// IsSoftHyphenEnabled says whether a line may break at a soft hyphen
// (U+00AD). It may by default.
func (it *LazyLineBreakIterator) IsSoftHyphenEnabled() bool { return !it.disableSoftHyphen }

func (it *LazyLineBreakIterator) EnableSoftHyphen(value bool) { it.disableSoftHyphen = !value }

// releaseIterator is LazyLineBreakIterator::ReleaseIterator
// (text_break_iterator.h:212-215 @ a9f50e52).
func (it *LazyLineBreakIterator) releaseIterator() {
	it.lineBreaks = nil
	it.graphemeEnds = nil
}

// IsBreakable says whether a line may break at pos.
func (it *LazyLineBreakIterator) IsBreakable(pos int) bool {
	// Only the character at pos is needed to tell.
	return it.nextBreakablePosition(pos, it.endOfCharacterAt(pos)) == pos
}

// endOfCharacterAt returns the offset after the character at pos, which is
// pos at the end of the text.
func (it *LazyLineBreakIterator) endOfCharacterAt(pos int) int {
	_, size := utf8.DecodeRuneInString(it.text[pos:])
	return pos + size
}

// NextBreakOpportunity returns the break opportunity at or after offset.
func (it *LazyLineBreakIterator) NextBreakOpportunity(offset int) int {
	return it.nextBreakablePosition(offset, len(it.text))
}

// NextBreakOpportunityUpTo returns the break opportunity at or after
// offset in the first length bytes of the text, which is length when there
// is none before it (Blink's NextBreakOpportunity(offset, len)).
func (it *LazyLineBreakIterator) NextBreakOpportunityUpTo(offset, length int) int {
	return it.nextBreakablePosition(offset, length)
}

// PreviousBreakOpportunity returns the break opportunity at or before
// offset, and min when there is none after it
// (LazyLineBreakIterator::PreviousBreakOpportunity, text_break_iterator.cc
// :460-484 @ a9f50e52).
func (it *LazyLineBreakIterator) PreviousBreakOpportunity(offset, min int) int {
	pos := offset
	if pos > len(it.text) {
		pos = len(it.text)
	}
	// One character past pos, as IsBreakable.
	end := it.endOfCharacterAt(pos)
	for pos > min {
		if it.nextBreakablePosition(pos, end) == pos {
			return pos
		}
		// No break opportunity at pos or after.
		end = pos
		_, size := utf8.DecodeLastRuneInString(it.text[:pos])
		pos -= size
	}
	return min
}

// nextBreakablePosition returns the first position from pos where a line
// may break, looking at the first length bytes of the text only, and
// length when there is none. It is LazyLineBreakIterator::
// NextBreakablePosition (text_break_iterator.cc:267-387, :432-447 @
// a9f50e52).
func (it *LazyLineBreakIterator) nextBreakablePosition(pos, length int) int {
	if it.breakType == LineBreakBreakCharacter {
		return it.nextBreakablePositionBreakCharacter(pos)
	}
	text := it.text[:length]
	context := newLineBreakContext(text, it.startOffset, pos)
	// The next break of the UAX #14 rules, once asked for.
	nextBreak := 0
	var lastLineBreak lineBreakClass
	if it.breakType == LineBreakBreakAll {
		lastLineBreak = lineBreakPropertyValue(context.last.ch)
	}
	for i := pos; context.fetch(text, i); i = context.advance(i) {
		switch it.breakSpace {
		case BreakAfterSpaceRun:
			if context.current.isSpace {
				continue
			}
			if context.last.isSpace {
				return i
			}
		case BreakAfterEverySpace:
			if context.last.isSpace || isOtherSpaceSeparator(context.last.ch) {
				return i
			}
			if (context.current.isSpace || isOtherSpaceSeparator(context.current.ch)) &&
				i+context.currentSize < length {
				return i + context.currentSize
			}
		}

		fastBreak := context.shouldBreakFast(it.disableSoftHyphen)
		if fastBreak == fastCanBreak {
			return i
		}

		switch it.breakType {
		case LineBreakBreakAll:
			// line-break: loose allows a break before the hyphens U+2010
			// and U+2013 after a character of class ID and its like
			// (https://drafts.csswg.org/css-text-4/#line-break-property).
			if it.strictness == LineBreakStrictnessLoose &&
				(context.current.ch == hyphen || context.current.ch == enDash) &&
				(lastLineBreak == lineBreakNU || lastLineBreak == lineBreakAL ||
					lastLineBreak == lineBreakSA || lastLineBreak == lineBreakID) {
				return i
			}
			lineBreak := lineBreakPropertyValue(context.current.ch)
			if shouldBreakAfterBreakAll(lastLineBreak, lineBreak, context.current.ch, it.strictness) {
				return i
			}
			if lineBreak != lineBreakCM {
				lastLineBreak = lineBreak
			}
		case LineBreakKeepAll:
			if shouldKeepAfterKeepAll(context.lastLastCh, context.last.ch, context.current.ch) {
				continue
			}
		}

		if fastBreak == fastNoBreak {
			continue
		}

		if nextBreak < i || nextBreak == 0 {
			// No break at the start of the text the rules see.
			if i <= it.startOffset {
				continue
			}
			nextBreak = it.followingLineBreak(i)
		}
		if i == nextBreak && !context.last.isSpace {
			return i
		}
	}
	return length
}

// followingLineBreak returns the first position from i where UAX #14
// allows a break, the end of the text at the latest. A break after a soft
// hyphen is passed over when soft hyphens are disabled
// (text_break_iterator.cc:350-380 @ a9f50e52).
func (it *LazyLineBreakIterator) followingLineBreak(i int) int {
	if it.lineBreaks == nil {
		it.lineBreaks = uax14LineBreaks(it.text[it.startOffset:], it.lineBreakRules())
	}
	for ; i < len(it.text); i++ {
		if !it.lineBreaks[i-it.startOffset] {
			continue
		}
		if it.disableSoftHyphen && strings.HasSuffix(it.text[:i], string(softHyphen)) {
			continue
		}
		break
	}
	return i
}

// nextBreakablePositionBreakCharacter returns the first grapheme cluster
// boundary from pos that is after the start offset, the end of the text at
// the latest (LazyLineBreakIterator::NextBreakablePositionBreakCharacter,
// text_break_iterator.cc:419-430 @ a9f50e52).
func (it *LazyLineBreakIterator) nextBreakablePositionBreakCharacter(pos int) int {
	if it.graphemeEnds == nil {
		it.graphemeEnds = GraphemeClusterEnds(it.text[it.startOffset:])
		if it.graphemeEnds == nil {
			// Not nil, so that an empty text is not segmented again.
			it.graphemeEnds = []int{}
		}
	}
	i := sort.SearchInts(it.graphemeEnds, pos-it.startOffset)
	if i == len(it.graphemeEnds) {
		return len(it.text)
	}
	return it.graphemeEnds[i] + it.startOffset
}

// lineBreakRules names a set of line break rules of ICU: Blink asks for
// the line break iterator of the locale with the keyword of the
// strictness, "ja@lb=strict" (LazyLineBreakIterator::LocaleWithKeyword,
// text_break_iterator.h:274-288; LayoutLocale::LocaleWithBreakKeyword,
// platform/text/layout_locale.cc:368-429 @ a9f50e52), and ICU's data names
// the rules for it.
type lineBreakRules uint8

const (
	// CSS line-break: strict; class CJ breaks as NS. These are the rules
	// of UAX #14 as the go-text segmenter has them.
	lineBreakRulesStrict lineBreakRules = iota
	// line-break: normal for languages other than Chinese and Japanese:
	// class CJ breaks as ID.
	lineBreakRulesNormal
	// line-break: normal for Chinese and Japanese: also a break before
	// U+301C and U+30A0; U+201C opens and U+201D closes.
	lineBreakRulesNormalCJ
	// line-break: loose for other languages: class CJ breaks as ID, and a
	// break before the iteration marks.
	lineBreakRulesLoose
	// line-break: loose for Chinese and Japanese.
	lineBreakRulesLooseCJ
)

// lineBreakRules returns the rules of the locale and strictness, as the
// break iterator data of Chromium's ICU names them (third_party/icu
// source/data/brkitr/root.txt, ja.txt, zh.txt; read at chromium/deps/icu
// main on 2026-12-21, not at the revision a9f50e52 pins): everywhere the
// default is line_normal, not the strict rules of plain UAX #14; Chinese
// has the "cj" rules by default and Japanese only when asked for normal
// or loose.
func (it *LazyLineBreakIterator) lineBreakRules() lineBreakRules {
	language, _, _ := strings.Cut(strings.ToLower(it.locale), "-")
	if language == "" {
		// No locale: no keyword either, and the iterator of the default
		// locale (LocaleWithKeyword; LineBreakIteratorPool::Take,
		// platform/text/text_break_iterator_icu.cc:59-94 @ a9f50e52).
		return lineBreakRulesNormal
	}
	cj := language == "zh" || language == "ja"
	switch it.strictness {
	case LineBreakStrictnessStrict:
		return lineBreakRulesStrict
	case LineBreakStrictnessLoose:
		if cj {
			return lineBreakRulesLooseCJ
		}
		return lineBreakRulesLoose
	case LineBreakStrictnessNormal:
		if cj {
			return lineBreakRulesNormalCJ
		}
	default:
		if language == "zh" {
			return lineBreakRulesNormalCJ
		}
	}
	return lineBreakRulesNormal
}

// Characters that stand for their class in uax14LineBreaks: none of them
// is East Asian wide but the ideograph, which the rules about quotation
// marks and opening punctuation (LB19a, LB30) tell apart.
const (
	representativeID = '\u3042' // HIRAGANA LETTER A
	representativeOP = '{'
	representativeCL = '}'
)

// tailoredLineBreakCharacter returns the character whose class the rules
// give r: ICU's tailored rule files differ from line.txt by moving
// characters from one class to another, so the untailored engine gives
// their answers on a text where each such character is replaced by one of
// its new class. Applied, from Chromium's ICU source/data/brkitr/rules
// (main on 2026-12-21): line_normal.txt and line_loose.txt (CJ to ID; the
// iteration marks to ID), line_normal_cj.txt and line_loose_cj.txt (also
// U+301C and U+30A0 to ID, U+201C to OP, U+201D to CL, and for loose the
// centered punctuation of class NS to ID).
//
// Not applied, for want of a class to move the characters to: the breaks
// line_loose.txt allows between two characters of class IN, and those
// line_loose_cj.txt allows around U+FF01, U+FF1F, the East Asian PO and PR
// characters, and between an ideograph and a hyphen.
func tailoredLineBreakCharacter(r rune, rules lineBreakRules) rune {
	if rules == lineBreakRulesStrict || r < 0x2000 {
		return r
	}
	cj := rules == lineBreakRulesNormalCJ || rules == lineBreakRulesLooseCJ
	loose := rules == lineBreakRulesLoose || rules == lineBreakRulesLooseCJ
	switch r {
	case '\u201C':
		if cj {
			return representativeOP
		}
	case '\u201D':
		if cj {
			return representativeCL
		}
	case '\u301C', '\u30A0':
		if cj {
			return representativeID
		}
	case '\u3005', '\u303B', '\u309D', '\u309E', '\u30FD', '\u30FE':
		if loose {
			return representativeID
		}
	case '\u203C', '\u2047', '\u2048', '\u2049', '\u30FB', '\uFF1A', '\uFF1B', '\uFF65':
		if rules == lineBreakRulesLooseCJ {
			return representativeID
		}
	default:
		if lineBreakClassOf(r) == lineBreakCJ {
			return representativeID
		}
	}
	return r
}

// uax14LineBreaks returns, for each byte offset of text and for its
// length, whether the rules allow a line break before it. It stands for
// ICU's line break iterator over the text (AcquireLineBreakIterator,
// platform/text/text_break_iterator_icu.cc:735-810 @ a9f50e52): the first
// offset is never a break and the last always is.
func uax14LineBreaks(text string, rules lineBreakRules) []bool {
	runes := make([]rune, 0, len(text))
	for _, r := range text {
		runes = append(runes, tailoredLineBreakCharacter(r, rules))
	}
	breaks := make([]bool, len(text)+1)
	var seg segmenter.Segmenter
	seg.Init(runes)
	end := 0
	for lines := seg.LineIterator(); lines.Next(); {
		end += lengthOfRunes(text[end:], len(lines.Line().Text))
		breaks[end] = true
	}
	breaks[len(text)] = true
	return breaks
}
