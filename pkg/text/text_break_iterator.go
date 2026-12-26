package text

import (
	"fmt"
	"slices"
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
	// LineBreakPhrase is word-break: auto-phrase: Japanese breaks between
	// phrases. Blink asks for ICU's line break iterator of the locale with
	// the keyword "lw=phrase", which is that of LineBreakNormal for a
	// language other than Japanese and Korean (see lineBreakPhrase).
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

// firstOfLineBreakClass returns the first character of class, which must
// have characters.
func firstOfLineBreakClass(class lineBreakClass) rune {
	i := slices.IndexFunc(lineBreakClassRanges, func(r lineBreakClassRange) bool {
		return r.class == class
	})
	if i < 0 {
		panic(fmt.Sprintf("text: no character of line break class %d", class))
	}
	return lineBreakClassRanges[i].lo
}

// firstCJCharacter is the first character of line break class CJ. Comparing
// with it first spares most text the search of lineBreakClassOf.
var firstCJCharacter = firstOfLineBreakClass(lineBreakCJ)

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
	// SoftHyphen is invisible but where a line breaks after it.
	SoftHyphen = '\u00AD'
	// Hyphen is U+2010, which hyphenate-character: auto shows where the font
	// has it.
	Hyphen = '\u2010'
	enDash = '\u2013'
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
		if disableSoftHyphen && lastCh == SoftHyphen {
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
// here the go-text segmenter applies them. See lineBreakRules,
// tailoredLineBreakCharacter and applyLineBreakSetRules for how ICU's
// tailorings are had, and addDictionaryLineBreaks for the scripts it breaks
// by dictionary and for the phrases of Japanese.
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

	// phraseStartOffset is where the phrases start (SetPhraseStartOffset),
	// and phrasesFrom where those of lineBreaks do: restartPhrases changed
	// the entries restartedLineBreaks of it, which it found by ruleBreaks,
	// the breaks of the rules alone, that only an iterator between phrases
	// has.
	phraseStartOffset   int
	phrasesFrom         int
	restartedLineBreaks []int
	ruleBreaks          []bool
}

// NewLazyLineBreakIterator returns an iterator over text. The locale is a
// BCP 47 language tag, or empty.
func NewLazyLineBreakIterator(text, locale string, breakType LineBreakType) *LazyLineBreakIterator {
	return &LazyLineBreakIterator{text: text, locale: locale, breakType: breakType}
}

// StartOffset returns the offset the text before which is disregarded.
func (it *LazyLineBreakIterator) StartOffset() int { return it.startOffset }

// SetStartOffset makes the iterator disregard the text before offset: no
// rule looks back past it. It also bounds the text the UAX #14 rules and the
// dictionaries are run over, which is all of it from the start offset.
func (it *LazyLineBreakIterator) SetStartOffset(offset int) {
	if offset < 0 || offset > len(it.text) {
		panic("text: LazyLineBreakIterator start offset out of range")
	}
	it.startOffset = offset
	it.releaseIterator()
}

// SetPhraseStartOffset has the phrases after offset be those of an iterator
// that starts there, whose model reads no text before it, while the rules
// still look back past it and the table of breaks is kept. It is for the
// start of a line: Blink's iterator starts with each line, and with each
// word of min-content (break_iterator_.SetStartOffset in the constructor of
// LineBreaker and in LineBreaker::HandleTextForFastMinContent,
// core/layout/inline/line_breaker.cc:550, :1922 @ a9f50e52, :557, :1963 @
// feb46ee8), which SetStartOffset is too slow for. An offset at or before
// the start offset has no effect.
func (it *LazyLineBreakIterator) SetPhraseStartOffset(offset int) {
	if offset < 0 || offset > len(it.text) {
		panic("text: LazyLineBreakIterator phrase start offset out of range")
	}
	it.phraseStartOffset = offset
}

// restartPhrases makes lineBreaks, of an iterator between phrases, have the
// phrases of the text from start, an offset at or after the start offset,
// for phrasesFrom.
func (it *LazyLineBreakIterator) restartPhrases(start int) {
	for _, i := range it.restartedLineBreaks {
		it.lineBreaks[i] = !it.lineBreaks[i]
	}
	it.restartedLineBreaks = it.restartedLineBreaks[:0]
	it.phrasesFrom = start
	offsets, breakBefore := phraseBreaksFromStart(it.text[it.startOffset:], start-it.startOffset, it.ruleBreaks)
	for i, offset := range offsets {
		if it.lineBreaks[offset] != breakBefore[i] {
			it.lineBreaks[offset] = breakBefore[i]
			it.restartedLineBreaks = append(it.restartedLineBreaks, offset)
		}
	}
}

func (it *LazyLineBreakIterator) Locale() string { return it.locale }

func (it *LazyLineBreakIterator) SetLocale(locale string) {
	if locale != it.locale {
		it.locale = locale
		it.lineBreaks = nil
	}
}

func (it *LazyLineBreakIterator) BreakType() LineBreakType { return it.breakType }

// SetBreakType is LazyLineBreakIterator::SetBreakType
// (text_break_iterator.h:297-305 @ a9f50e52, :289-297 @ feb46ee8): the
// rules are others to and from LineBreakPhrase alone.
func (it *LazyLineBreakIterator) SetBreakType(breakType LineBreakType) {
	if (breakType == LineBreakPhrase) != (it.breakType == LineBreakPhrase) {
		it.lineBreaks = nil
	}
	it.breakType = breakType
}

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
// is none before it (Blink's NextBreakOpportunity(offset, len)). The offset
// is at most length, and length at most the length of the text. As in
// Blink, LineBreakBreakCharacter does not look at length.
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
// NextBreakablePosition (text_break_iterator.cc:270-387, :390-447 @
// a9f50e52, :289-406, :409-467 @ feb46ee8).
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
			if context.last.isSpace || IsOtherSpaceSeparator(context.last.ch) {
				return i
			}
			if (context.current.isSpace || IsOtherSpaceSeparator(context.current.ch)) &&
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
				(context.current.ch == Hyphen || context.current.ch == enDash) &&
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
		it.lineBreaks, it.ruleBreaks = uax14LineBreaks(it.text[it.startOffset:], it.lineBreakRules())
		it.restartedLineBreaks = it.restartedLineBreaks[:0]
		it.phrasesFrom = it.startOffset
	}
	if start := max(it.phraseStartOffset, it.startOffset); it.ruleBreaks != nil && start != it.phrasesFrom {
		it.restartPhrases(start)
	}
	for ; i < len(it.text); i++ {
		if !it.lineBreaks[i-it.startOffset] {
			continue
		}
		if it.disableSoftHyphen && strings.HasSuffix(it.text[:i], string(SoftHyphen)) {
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

// lineBreakRules is a set of line break rules of ICU, as the ways it
// differs from the strict rules (line.txt), which are those of UAX #14 as
// the go-text segmenter has them. Blink asks for the line break iterator of
// the locale with the keyword of the strictness, "ja@lb=strict"
// (LazyLineBreakIterator::LocaleWithKeyword, text_break_iterator.h:274-288;
// LayoutLocale::LocaleWithBreakKeyword, platform/text/layout_locale.cc
// :368-429 @ a9f50e52), and ICU's data names the rule file for it. For
// LineBreakPhrase the keyword "lw=phrase" comes with it, "ja@lw=phrase" or
// "ja@lb=strict;lw=phrase" (text_break_iterator.h:264-280, layout_locale.cc
// :378-436 @ feb46ee808abee961e9321277b70b55697d3f8ad).
//
// The rule files are those of Chromium's ICU, chromium/deps/icu
// source/data/brkitr/rules @ d578f2e8b7bd5938e21cfb6bf15c079e0aa5b738, the
// revision DEPS names at Chromium a9f50e52.
type lineBreakRules uint16

const (
	// Class CJ breaks as ID and not as NS (line_normal.txt:52-61,
	// line_loose.txt:56-66 and the cj files).
	lineBreakCJAsID lineBreakRules = 1 << iota
	// U+201C is opening punctuation and U+201D closing punctuation, so a
	// line may break before the one and after the other (line_cj.txt
	// :39-65, line_normal_cj.txt:42-69, line_loose_cj.txt:52-82).
	lineBreakCJQuotes
	// A break before U+301C and U+30A0 (line_normal_cj.txt:63-64,
	// line_loose_cj.txt:74-75).
	lineBreakBeforeWaveDash
	// A break before the iteration marks (line_loose.txt:65-66,
	// line_loose_cj.txt:74-75).
	lineBreakBeforeIterationMarks
	// A break before the centered punctuation: that of class NS
	// (line_loose_cj.txt:74-75), and U+FF01 and U+FF1F, taken out of
	// class EX (:58-59).
	lineBreakBeforeCenteredPunctuation
	// A break between two characters of class IN (line_loose.txt:346,
	// line_loose_cj.txt:359).
	lineBreakBetweenInseparables
	// A break between an ideograph and a hyphen of class HH, as U+2010
	// and U+2013 (line_loose_cj.txt:338-339), nor, after a break, between
	// such a hyphen and the letter after it (:319).
	lineBreakIdeographHyphen
	// A break before the East Asian postfixes and after the East Asian
	// prefixes (line_loose_cj.txt:78-81).
	lineBreakAroundEastAsianAffixes
	// Japanese breaks between phrases and not between any two characters:
	// the rules have kana, ideographs and the syllables of Hangul among the
	// letters, and ask a dictionary about the first two
	// (line_phrase_cj.txt:93-101, :111-113; isPhraseLetter and
	// addDictionaryLineBreaks). The phrase files differ from the "cj" file
	// of their strictness in those lines alone.
	lineBreakPhrase

	lineBreakRulesStrict   lineBreakRules = 0
	lineBreakRulesStrictCJ                = lineBreakCJQuotes
	lineBreakRulesNormal                  = lineBreakCJAsID
	lineBreakRulesNormalCJ                = lineBreakRulesNormal | lineBreakCJQuotes | lineBreakBeforeWaveDash
	lineBreakRulesLoose                   = lineBreakCJAsID | lineBreakBeforeIterationMarks |
		lineBreakBetweenInseparables
	lineBreakRulesLooseCJ = lineBreakRulesNormalCJ | lineBreakRulesLoose |
		lineBreakBeforeCenteredPunctuation | lineBreakIdeographHyphen |
		lineBreakAroundEastAsianAffixes
)

// lineBreakRules returns the rules of the locale and strictness, as the
// break iterator data of Chromium's ICU names them (chromium/deps/icu
// source/data/brkitr/root.txt:8-11, ja.txt:6-13, ko.txt:6-13, zh.txt:6-9 @
// d578f2e8b7bd5938e21cfb6bf15c079e0aa5b738): everywhere the default is
// line_normal, not the strict rules of plain UAX #14; Chinese has the "cj"
// rules by default, Japanese and Korean when asked for normal or loose,
// and strict Korean keeps the quotation marks of the "cj" rules. The phrase
// rules of Japanese and Korean are "cj" rules at every strictness, the
// strict ones by default.
func (it *LazyLineBreakIterator) lineBreakRules() lineBreakRules {
	// ICU reads "zh_CN" as it reads "zh-CN".
	language := strings.ToLower(it.locale)
	if i := strings.IndexAny(language, "-_"); i >= 0 {
		language = language[:i]
	}
	if language == "" {
		// No locale: no keyword either, and the iterator of the default
		// locale (LocaleWithKeyword; LineBreakIteratorPool::Take,
		// platform/text/text_break_iterator_icu.cc:59-94 @ a9f50e52).
		return lineBreakRulesNormal
	}
	// "lw=phrase is only supported in Japanese and Korean"
	// (BreakIterator::makeInstance, common/brkiter.cpp:433-452 @ d578f2e8),
	// and line_phrase and line_strict_phrase are one file.
	if it.breakType == LineBreakPhrase && (language == "ja" || language == "ko") {
		switch it.strictness {
		case LineBreakStrictnessLoose:
			return lineBreakRulesLooseCJ | lineBreakPhrase
		case LineBreakStrictnessNormal:
			return lineBreakRulesNormalCJ | lineBreakPhrase
		}
		return lineBreakRulesStrictCJ | lineBreakPhrase
	}
	cj := language == "zh" || language == "ja" || language == "ko"
	switch it.strictness {
	case LineBreakStrictnessStrict:
		if language == "ko" {
			return lineBreakRulesStrictCJ
		}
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

// Characters that stand for their class in uax14LineBreaks. The rules
// about quotation marks and opening punctuation (LB19a, LB30) tell the
// East Asian characters (East_Asian_Width F, W or H) from the others, so
// each stands for characters of its own kind: the braces and the tile are
// not East Asian, the kana is.
const (
	representativeID        = '\u3042'     // HIRAGANA LETTER A
	representativeNeutralID = '\U0001F000' // MAHJONG TILE EAST WIND
	representativeOP        = '{'
	representativeCL        = '}'
	// A letter that is East Asian: HALFWIDTH FORMS LIGHT VERTICAL.
	representativeEastAsianAL = '\uFFE8'
)

// lineBreakSet is a set of characters that the tailored rule files take out
// of their Line_Break class, and so name apart from it in their rules.
type lineBreakSet uint8

const (
	lineBreakSetNone lineBreakSet = iota
	// $NSX and $EXX, which no rule names (line_loose_cj.txt:58-59,
	// :74-75).
	lineBreakSetNSX
	// $PRX, which only the end of a number names (:80, :388-389).
	lineBreakSetPRX
	// $POX, which the rules name as $PO but for LB23a, the end of LB25 and
	// LB27 (:78, :372-373, :388-389, :398-399).
	lineBreakSetPOX
)

// tailoredLineBreakCharacter returns the character that the strict rules
// break around as the given rules break around r, and the set the rules put
// r in. ICU's tailored rule files differ from line.txt by moving characters
// from one class to another, so the untailored engine gives their answers on
// a text where each such character is replaced by one of its new class.
//
// Where no class of line.txt is what the files make of a character, its set
// says so, and applyLineBreakSetRules has the rules that the stand-in does
// not give: a character of $NSX or $PRX stands as ID, one of $POX as itself.
//
// All line numbers are of the files at d578f2e8.
func tailoredLineBreakCharacter(r rune, rules lineBreakRules) (rune, lineBreakSet) {
	// U+00A4 CURRENCY SIGN is the first character the rules tailor.
	if rules == lineBreakRulesStrict || r < 0x00A4 {
		return r, lineBreakSetNone
	}
	switch r {
	case '\u201C':
		if rules&lineBreakCJQuotes != 0 {
			return representativeOP, lineBreakSetNone
		}
	case '\u201D':
		if rules&lineBreakCJQuotes != 0 {
			return representativeCL, lineBreakSetNone
		}
	case '\u301C', '\u30A0':
		if rules&lineBreakBeforeWaveDash != 0 {
			return representativeID, lineBreakSetNSX
		}
	case '\u3005', '\u303B', '\u309D', '\u309E', '\u30FD', '\u30FE':
		if rules&lineBreakBeforeIterationMarks != 0 {
			return representativeID, lineBreakSetNSX
		}
	case '\u203C', '\u2047', '\u2048', '\u2049':
		if rules&lineBreakBeforeCenteredPunctuation != 0 {
			return representativeNeutralID, lineBreakSetNSX
		}
	case '\u30FB', '\uFF01', '\uFF1A', '\uFF1B', '\uFF1F', '\uFF65':
		if rules&lineBreakBeforeCenteredPunctuation != 0 {
			return representativeID, lineBreakSetNSX
		}
	case '\u00A4', '\u00B1', '\u20AC', '\u2116', '\uFE69', '\uFF04', '\uFFE1', '\uFFE5', '\uFFE6':
		if rules&lineBreakAroundEastAsianAffixes != 0 {
			if unicode.Is(eastAsianWide, r) {
				return representativeID, lineBreakSetPRX
			}
			return representativeNeutralID, lineBreakSetPRX
		}
	case '\u00B0', '\u2030', '\u2032', '\u2033', '\u2035', '\u2103', '\u2109', '\uFE6A', '\uFF05', '\uFFE0':
		if rules&lineBreakAroundEastAsianAffixes != 0 {
			return r, lineBreakSetPOX
		}
	default:
		if rules&lineBreakCJAsID != 0 && r >= firstCJCharacter && lineBreakClassOf(r) == lineBreakCJ {
			return representativeID, lineBreakSetNone
		}
	}
	return r, lineBreakSetNone
}

// lineBreakBaseAt returns the index of the character that the one at i is
// part of: i itself, or that of the character a combining mark is attached
// to (LB9).
func lineBreakBaseAt(runes []rune, i int) int {
	for i > 0 && IsLineBreakCombiningMark(runes[i]) {
		i--
	}
	return i
}

// endsLineBreakNumber says whether the characters up to the one at i, which
// is no combining mark, end a number as LB25 reads it:
// NU (NU | SY | IS)* (CL | CP)?.
func endsLineBreakNumber(runes []rune, i int) bool {
	if class := lineBreakClassOf(runes[i]); class == lineBreakCL || class == lineBreakCP {
		i--
	}
	for ; i >= 0; i-- {
		i = lineBreakBaseAt(runes, i)
		switch lineBreakClassOf(runes[i]) {
		case lineBreakNU:
			return true
		case lineBreakSY, lineBreakIS:
		default:
			return false
		}
	}
	return false
}

// applyLineBreakSetRules sets breakBefore, the answers of the strict rules
// on the stand-ins, to those of the tailored files where the two differ:
// between two characters of which the files name one apart from the class
// its stand-in has, or a pair that one of line.txt and they keeps and the
// other does not. runes and sets are what tailoredLineBreakCharacter
// returned for the text.
func applyLineBreakSetRules(runes []rune, sets []lineBreakSet, rules lineBreakRules, breakBefore []bool) {
	// An ID of no set: an ideograph, not a stand-in for something else.
	isIdeograph := func(i int) bool {
		return sets[i] == lineBreakSetNone && lineBreakClassOf(runes[i]) == lineBreakID
	}
	// Stood as ID, but not one: LB23a does not hold for it.
	standsAsIdeograph := func(i int) bool {
		return sets[i] == lineBreakSetNSX || sets[i] == lineBreakSetPRX
	}
	for i := 1; i < len(runes); i++ {
		// No break after a joiner (LB8a), nor before a combining mark.
		if runes[i-1] == zeroWidthJoiner || IsLineBreakCombiningMark(runes[i]) {
			continue
		}
		before := lineBreakBaseAt(runes, i-1)
		last, class := lineBreakClassOf(runes[before]), lineBreakClassOf(runes[i])
		switch {
		case rules&lineBreakBetweenInseparables != 0 && last == lineBreakIN && class == lineBreakIN:
			breakBefore[i] = true
		case rules&lineBreakIdeographHyphen != 0 && class == lineBreakHH && isIdeograph(before):
			breakBefore[i] = true
		// ^($HY | $HH) $CM* ($ALPlus | $HL) (line_loose_cj.txt:319 @ d578f2e8)
		// applies wherever a match can start, so a hyphen that follows a break
		// keeps the letter after it.
		case rules&lineBreakIdeographHyphen != 0 && last == lineBreakHH && breakBefore[before] &&
			slices.Contains([]lineBreakClass{lineBreakAL, lineBreakAI, lineBreakSG, lineBreakXX,
				lineBreakSA, lineBreakHL}, class):
			breakBefore[i] = false
		// $PR $CM* ($ID | $EB | $EM) and ($ID | $EB | $EM) $CM* $PO
		// (line_loose_cj.txt:372-373 @ d578f2e8) do not keep what only stands
		// as ID.
		case last == lineBreakPR && standsAsIdeograph(i),
			class == lineBreakPO && standsAsIdeograph(before):
			breakBefore[i] = true
		// LB25 (line_loose_cj.txt:388-389 @ d578f2e8).
		case sets[i] == lineBreakSetPRX && endsLineBreakNumber(runes, before):
			breakBefore[i] = false
		case sets[i] == lineBreakSetPOX && (isIdeograph(before) || // LB23a
			slices.Contains([]lineBreakClass{lineBreakEB, lineBreakEM, // LB23a
				lineBreakJL, lineBreakJV, lineBreakJT, lineBreakH2, lineBreakH3}, last) || // LB27
			endsLineBreakNumber(runes, before)): // LB25
			breakBefore[i] = true
		}
	}
}

const zeroWidthJoiner = '\u200D'

// IsLineBreakCombiningMark says whether the rules attach r to the
// character before it (LB9): class CM, the joiner, and the marks of class
// SA (LB1).
func IsLineBreakCombiningMark(r rune) bool {
	switch lineBreakClassOf(r) {
	case lineBreakCM, lineBreakZWJ:
		return true
	case lineBreakSA:
		return unicode.In(r, unicode.Mn, unicode.Mc)
	}
	return false
}

// uax14LineBreaks returns, for each byte offset of text and for its
// length, whether the rules allow a line break before it. It stands for
// ICU's line break iterator over the text (AcquireLineBreakIterator,
// platform/text/text_break_iterator_icu.cc:735-810 @ a9f50e52): the first
// offset is never a break and the last always is.
//
// UAX #14 alone treats the letters of the scripts written without spaces
// between words (class SA) as any others; addDictionaryLineBreaks has the
// breaks between the words of those ICU has a dictionary for: Thai, Lao,
// Khmer and Myanmar. With lineBreakPhrase it has those between the phrases
// of Japanese too.
//
// With lineBreakPhrase it returns the breaks of the rules alone too, which
// are where the model's text ends (phraseBreaksFromStart).
func uax14LineBreaks(text string, rules lineBreakRules) (breaks, ruleBreaks []bool) {
	runes := []rune(text)
	isPhraseBreaking := rules&lineBreakPhrase != 0
	breakBefore := ruleLineBreaks(runes, rules&^lineBreakPhrase)
	// The phrase rules have a character of isPhraseLetter both in the class
	// it is of and among the letters, so they keep together what the rules
	// for either keep together.
	if isPhraseBreaking && slices.ContainsFunc(runes, isPhraseLetter) {
		for i, asLetters := range ruleLineBreaks(runes, rules) {
			breakBefore[i] = breakBefore[i] && asLetters
		}
	}
	if isPhraseBreaking {
		ruleBreaks = lineBreaksByOffset(text, breakBefore)
	}
	addDictionaryLineBreaks(runes, breakBefore, isPhraseBreaking)
	return lineBreaksByOffset(text, breakBefore), ruleBreaks
}

// lineBreaksByOffset returns breakBefore, which is by character of text and
// has its end, by byte offset.
func lineBreaksByOffset(text string, breakBefore []bool) []bool {
	breaks := make([]bool, len(text)+1)
	i := 0
	for offset := range text {
		breaks[offset] = breakBefore[i]
		i++
	}
	breaks[len(text)] = true
	return breaks
}

// ruleLineBreaks returns, for each character of runes and for their end,
// whether the rules allow a line break before it. With lineBreakPhrase each
// character of isPhraseLetter stands as a letter, and as nothing else.
func ruleLineBreaks(runes []rune, rules lineBreakRules) []bool {
	phraseLetters := rules&lineBreakPhrase != 0
	standIns := make([]rune, len(runes))
	sets := make([]lineBreakSet, len(runes))
	// Whether applyLineBreakSetRules can change an answer: its rules for
	// inseparables and hyphens are about classes alone, the others about a
	// character in a set.
	setRules := rules&(lineBreakBetweenInseparables|lineBreakIdeographHyphen) != 0
	for i, r := range runes {
		if phraseLetters && isPhraseLetter(r) {
			standIns[i] = representativeEastAsianAL
			continue
		}
		standIns[i], sets[i] = tailoredLineBreakCharacter(r, rules)
		setRules = setRules || sets[i] != lineBreakSetNone
	}
	var seg segmenter.Segmenter
	seg.Init(standIns)
	breakBefore := make([]bool, len(runes)+1)
	for lines := seg.LineIterator(); lines.Next(); {
		line := lines.Line()
		breakBefore[line.Offset+len(line.Text)] = true
	}
	if setRules {
		applyLineBreakSetRules(standIns, sets, rules, breakBefore)
	}
	return breakBefore
}

// isPhraseLetter says whether the phrase rules add r to the letters, $ALPlus:
// the fullwidth digits and letters, $FW_alphanum, and the characters they
// have a dictionary asked about, $dictionaryCJK, that are no marks: kana,
// ideographs and the syllables of Hangul (line_phrase_cj.txt:93-101,
// :111-113 @ d578f2e8; the two other phrase files have the same lines). The
// characters of class SA are letters in every rule file.
func isPhraseLetter(r rune) bool {
	switch {
	case r >= '\uFF10' && r <= '\uFF19', r >= '\uFF21' && r <= '\uFF3A', r >= '\uFF41' && r <= '\uFF5A':
		return true
	case r >= '\uAC00' && r <= '\uD7A3':
		return true
	}
	return isKanaKanji(r) && !unicode.In(r, unicode.Mn, unicode.Mc)
}

// hyphenationLanguages are the languages Chromium has a hyphenation
// dictionary for, by the language subtag alone: the hyph-<locale>.hyb files
// of its hyphen-data component, and the languages HyphenationMinikin maps to
// one (CreateLocaleFallbackMap, platform/text/hyphenation/
// hyphenation_minikin.cc:197-265 @ a9f50e52), as "no" to nb and "am" to
// und-ethi.
var hyphenationLanguages = strings.Fields(`af am as be bg bn byn cs cu cy da de el
	en es et eu fr ga gez gl gu hi hr hu hy it ka kn la lt lv ml mn mr nb nl
	nn no or pa pt ru sk sl sq sv ta te ti tk uk wal`)

// hyphenationScripts are the scripts with a dictionary for text of an
// undetermined language, "und-Deva".
var hyphenationScripts = strings.Fields("beng deva ethi gujr guru knda mlym orya taml telu")

// HasHyphenation reports whether text of locale is hyphenated under hyphens:
// auto: whether LayoutLocale::GetHyphenation is not null, which is whether
// HyphenationMinikin::MapLocale gives a locale with a dictionary
// (platform/text/hyphenation/hyphenation_minikin.cc:268-299 @ a9f50e52;
// :269-300 @ feb46ee8). It drops subtags from the end until it finds a
// mapped locale or one subtag is left.
func HasHyphenation(locale string) bool {
	language, rest, _ := strings.Cut(strings.ToLower(locale), "-")
	if language == "und" {
		script, _, _ := strings.Cut(rest, "-")
		return slices.Contains(hyphenationScripts, script)
	}
	return slices.Contains(hyphenationLanguages, language)
}
