package text

import (
	_ "embed"
	"slices"
	"sort"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/language"
	"golang.org/x/text/unicode/norm"
)

// ICU sources named in this file are chromium/deps/icu @
// d578f2e8b7bd5938e21cfb6bf15c079e0aa5b738, under source/. A bare :line is of
// common/dictbe.cpp. That revision is the one Chromium ships with, without
// ICU's LSTM models (patches/lstm.patch), so the dictionaries serve Thai and
// Burmese too.

// The word lists, made by gen_brkitr_dictionaries.go, which describes the
// form of the files. brkitr/LICENSE is ICU's licence, with the notices of the
// Lao and Burmese lists.
var (
	//go:embed brkitr/thaidict.dict
	thaiDictionary string
	//go:embed brkitr/laodict.dict
	laoDictionary string
	//go:embed brkitr/khmerdict.dict
	khmerDictionary string
	//go:embed brkitr/burmesedict.dict
	burmeseDictionary string
)

// dictionaryMatcher finds the words of a dictionary at the start of a text:
// ICU's BytesDictionaryMatcher (common/dictionarydata.cpp:89-154).
type dictionaryMatcher struct {
	trie   string // two bytes a node: character, children<<1 | isWord
	offset rune   // of the transform: the character byte 0 stands for
	// firstChild[n] is the node of the first child of node n; the others
	// follow it, by character.
	firstChild []uint32
}

func newDictionaryMatcher(trie string) *dictionaryMatcher {
	// The root, which has no character, has the offset instead.
	d := &dictionaryMatcher{trie: trie, offset: rune(trie[0]) << 7, firstChild: make([]uint32, len(trie)/2)}
	next := uint32(1)
	for n := range d.firstChild {
		d.firstChild[n] = next
		next += uint32(d.childCount(uint32(n)))
	}
	return d
}

func (d *dictionaryMatcher) char(node uint32) byte      { return d.trie[2*node] }
func (d *dictionaryMatcher) childCount(node uint32) int { return int(d.trie[2*node+1] >> 1) }
func (d *dictionaryMatcher) isWord(node uint32) bool    { return d.trie[2*node+1]&1 != 0 }

// child returns the child of node for the character c. The byte of c is its
// distance from offset (BytesDictionaryMatcher::transform,
// dictionarydata.cpp:93-107); those of the two joiners, which some words
// have, are not looked for: no engine handles a joiner, so none is in a text
// that comes here.
func (d *dictionaryMatcher) child(node uint32, c rune) (uint32, bool) {
	char := c - d.offset
	if char < 0 || char > 0xFD {
		return 0, false
	}
	first, count := d.firstChild[node], d.childCount(node)
	i := sort.Search(count, func(i int) bool { return rune(d.char(first+uint32(i))) >= char })
	child := first + uint32(i)
	return child, i < count && rune(d.char(child)) == char
}

// matches puts the lengths of the words that text starts with into lengths,
// shortest first, and returns their number, and the number of characters
// looked at: those of the longest prefix text shares with a word and, when
// text goes on, the one that is not in it
// (BytesDictionaryMatcher::matches, dictionarydata.cpp:113-154).
func (d *dictionaryMatcher) matches(text []rune, lengths *[possibleWordListMax]int) (count, prefix int) {
	node := uint32(0)
	for i, c := range text {
		prefix = i + 1
		var ok bool
		if node, ok = d.child(node, c); !ok {
			break
		}
		if d.isWord(node) && count < len(lengths) {
			lengths[count] = i + 1
			count++
		}
		if d.childCount(node) == 0 {
			break
		}
	}
	return count, prefix
}

// possibleWordListMax is POSSIBLE_WORD_LIST_MAX (:96-98): the most words of
// a dictionary that start with one another.
const possibleWordListMax = 20

// possibleWord is ICU's PossibleWord (:100-171): the words of the dictionary
// at one position of the text. Where ICU's methods move the text, these
// return the position to move to.
type possibleWord struct {
	offset  int // of the candidates in the text; -1 before there are any
	lengths [possibleWordListMax]int
	count   int // of lengths
	prefix  int // characters shared with a word: see dictionaryMatcher.matches
	mark    int // the preferred candidate
	current int // the candidate being looked at
}

// candidates finds the words at pos in text, whose end is that of the range,
// and selects the longest. It returns their number and the position after the
// longest, pos when there is none (:138-155).
func (w *possibleWord) candidates(text []rune, pos int, dictionary *dictionaryMatcher) (count, after int) {
	if pos != w.offset {
		w.offset = pos
		w.count, w.prefix = dictionary.matches(text[pos:], &w.lengths)
	}
	w.current = w.count - 1
	w.mark = w.current
	if w.count > 0 {
		pos += w.lengths[w.current]
	}
	return w.count, pos
}

// backUp selects the next shorter candidate, if there is one, and returns
// the position after it (:164-171).
func (w *possibleWord) backUp() (after int, ok bool) {
	if w.current <= 0 {
		return 0, false
	}
	w.current--
	return w.offset + w.lengths[w.current], true
}

// markCurrent marks the selected candidate as the preferred one (:131).
func (w *possibleWord) markCurrent() { w.mark = w.current }

// markedLength is the length of the preferred candidate (:134, :157-161).
func (w *possibleWord) markedLength() int { return w.lengths[w.mark] }

const (
	thaiPaiyannoi = '\u0E2F' // THAI_PAIYANNOI (:189)
	thaiMaiyamok  = '\u0E46' // THAI_MAIYAMOK (:192)
)

// dictionaryBreakEngine finds the word boundaries of a script written
// without spaces between words: ICU's DictionaryBreakEngine and its
// subclasses ThaiBreakEngine, LaoBreakEngine, BurmeseBreakEngine and
// KhmerBreakEngine, which differ in these fields alone. The dictionary is
// read when a text first needs it.
type dictionaryBreakEngine struct {
	dictionary func() *dictionaryMatcher
	// beginWord has the characters a word may begin with (fBeginWordSet),
	// notEndWord those of the engine's characters that end none (the ones
	// not in fEndWordSet).
	beginWord, notEndWord *unicode.RangeTable
	// A word shorter than rootCombineThreshold is combined with what follows
	// it when that is no word and shares less than prefixCombineThreshold
	// characters with one.
	rootCombineThreshold, prefixCombineThreshold int
	// minRange is the length of the shortest range that is divided.
	minRange int
	// suffixes says that PAIYANNOI and MAIYAMOK belong to the word before
	// them (fSuffixSet).
	suffixes bool
}

// dictionaryBreakEngines are the engines by script, as
// ICULanguageBreakFactory::loadEngineFor makes them (common/brkeng.cpp:163-242),
// with the parameters of :178-228 (Thai), :428-466 (Lao), :625-659 (Burmese)
// and :818-863 (Khmer; Chromium's thresholds for its shorter dictionary,
// patches/khmer-dictbe.patch), and the dictionaries of
// data/brkitr/root.txt. ICU has no dictionary for the other scripts of class
// SA, Tai Le among them.
//
// ThaiBreakEngine wants more than two words of the shortest length (:241-244),
// the others two (:480, :673, :879).
var dictionaryBreakEngines = map[language.Script]*dictionaryBreakEngine{
	language.Thai: {
		dictionary:             lazyDictionary(thaiDictionary),
		beginWord:              rangeTable(0x0E01, 0x0E2E, 0x0E40, 0x0E44),
		notEndWord:             rangeTable(0x0E31, 0x0E31, 0x0E40, 0x0E44),
		rootCombineThreshold:   3,
		prefixCombineThreshold: 3,
		minRange:               5,
		suffixes:               true,
	},
	language.Lao: {
		dictionary:             lazyDictionary(laoDictionary),
		beginWord:              rangeTable(0x0E81, 0x0EAE, 0x0EC0, 0x0EC4, 0x0EDC, 0x0EDD),
		notEndWord:             rangeTable(0x0EC0, 0x0EC4),
		rootCombineThreshold:   3,
		prefixCombineThreshold: 3,
		minRange:               4,
	},
	language.Khmer: {
		dictionary:             lazyDictionary(khmerDictionary),
		beginWord:              rangeTable(0x1780, 0x17B3),
		notEndWord:             rangeTable(0x17D2, 0x17D2),
		rootCombineThreshold:   10,
		prefixCombineThreshold: 5,
		minRange:               4,
	},
	language.Myanmar: {
		dictionary:             lazyDictionary(burmeseDictionary),
		beginWord:              rangeTable(0x1000, 0x102A),
		notEndWord:             rangeTable(),
		rootCombineThreshold:   3,
		prefixCombineThreshold: 3,
		minRange:               4,
	},
}

func lazyDictionary(trie string) func() *dictionaryMatcher {
	return sync.OnceValue(func() *dictionaryMatcher { return newDictionaryMatcher(trie) })
}

// rangeTable returns the set of the characters from bounds[0] to bounds[1],
// from bounds[2] to bounds[3] and so on.
func rangeTable(bounds ...uint16) *unicode.RangeTable {
	table := &unicode.RangeTable{}
	for i := 0; i < len(bounds); i += 2 {
		table.R16 = append(table.R16, unicode.Range16{Lo: bounds[i], Hi: bounds[i+1], Stride: 1})
	}
	return table
}

// firstSACharacter is the first character of line break class SA. Comparing
// with it first spares most text the search of lineBreakClassOf.
var firstSACharacter = firstOfLineBreakClass(lineBreakSA)

// dictionaryBreakEngineFor returns the engine that handles c, nil for a
// character that needs no dictionary or whose script has none
// (RuleBasedBreakIterator::getLanguageBreakEngine, common/rbbi.cpp:1207; its
// UnhandledEngine, which finds no breaks, is nil here). The characters of an
// engine are those of its script that are of line break class SA, as each
// engine's setCharacters has them (:206-208, :449-451, :647-651, :839-841).
func dictionaryBreakEngineFor(c rune) *dictionaryBreakEngine {
	if c < firstSACharacter || lineBreakClassOf(c) != lineBreakSA {
		return nil
	}
	return dictionaryBreakEngines[language.LookupScript(c)]
}

// firstKanaKanji is the first character of isKanaKanji, U+2E80 CJK RADICAL
// REPEAT. Comparing with it first spares most text the search for the script.
const firstKanaKanji = '\u2E80'

// isKanaKanji says whether c is in $KanaKanji of the phrase rules,
// [[:Han:][:Hiragana:][:Katakana:]\u30fc] (data/brkitr/rules/
// line_phrase_cj.txt:98): the characters of $dictionary that ICU's
// CjkBreakEngine of Chinese and Japanese handles, so those a range of it
// starts at.
//
// ICU has that engine handle U+30FC, whose script is Common, once a text has
// made it for a character of one of the three scripts
// (ICULanguageBreakFactory::getEngineFor, common/brkeng.cpp:135-161); here it
// always does.
func isKanaKanji(c rune) bool {
	if c < firstKanaKanji {
		return false
	}
	if c == '\u30FC' {
		return true
	}
	switch language.LookupScript(c) {
	case language.Han, language.Hiragana, language.Katakana:
		return true
	}
	return false
}

// isCJCharacter says whether c is one of the characters of the engine, cjSet:
// those of isKanaKanji and the halfwidth sound marks (:1078).
func isCJCharacter(c rune) bool {
	return isKanaKanji(c) || c == '\uFF70' || c == '\uFF9E' || c == '\uFF9F'
}

// addDictionaryLineBreaks sets breakBefore at the boundaries of the words the
// dictionaries find in text, beside the breaks of the rules it has:
// RuleBasedBreakIterator::DictionaryCache::populateDictionary
// (common/rbbi_cache.cpp:120-201), which looks for them between two breaks of
// the rules. With isPhraseBreaking (RuleBasedBreakIterator::fIsPhraseBreaking)
// the rules name Japanese among the text of a dictionary too, and the
// boundaries of that are those of its phrases.
func addDictionaryLineBreaks(text []rune, breakBefore []bool, isPhraseBreaking bool) {
	for start := 0; start < len(text); {
		end := start + 1
		// DictionaryBreakEngine::findBreaks (:49-79).
		if engine := dictionaryBreakEngineFor(text[start]); engine != nil {
			for end < len(text) && !breakBefore[end] && dictionaryBreakEngineFor(text[end]) == engine {
				end++
			}
			engine.divideUpDictionaryRange(text[:end], start, breakBefore)
		} else if isPhraseBreaking && isKanaKanji(text[start]) {
			for end < len(text) && !breakBefore[end] && isCJCharacter(text[end]) {
				end++
			}
			divideUpPhraseRange(text, start, end, breakBefore)
		}
		start = end
	}
}

// divideUpPhraseRange sets breakBefore at the boundaries between the phrases
// of text from rangeStart to rangeEnd, all characters of isCJCharacter:
// CjkBreakEngine::divideUpDictionaryRange when it breaks phrases
// (:1134-1272), which has MlBreakEngine find them in the text in
// normalization form KC.
func divideUpPhraseRange(text []rune, rangeStart, rangeEnd int, breakBefore []bool) {
	inString := text[rangeStart:rangeEnd]
	var inputMap []int
	if !norm.NFKC.IsNormalString(string(inString)) {
		// Each part that is normalized by itself, and every position in what
		// it becomes is that of its start (:1189-1235).
		normalizedInput := make([]rune, 0, len(inString))
		inputMap = make([]int, 0, len(inString)+1)
		var fragment []byte
		for src := 0; src < len(inString); {
			fragmentStart := src
			for src++; src < len(inString) && !norm.NFKC.PropertiesString(string(inString[src])).BoundaryBefore(); src++ {
			}
			fragment = norm.NFKC.AppendString(fragment[:0], string(inString[fragmentStart:src]))
			for _, c := range string(fragment) {
				normalizedInput = append(normalizedInput, c)
				inputMap = append(inputMap, rangeStart+fragmentStart)
			}
		}
		inputMap = append(inputMap, rangeEnd)
		inString = normalizedInput
	}
	theMLBreakEngine().divideUpRange(text, rangeStart, rangeEnd, breakBefore, inString, inputMap)
}

// phraseBreaksFromStart returns the offsets in text, after start, where an
// iterator that starts at start may not have the phrase boundaries of one
// over all of text, and whether it has a boundary before each: ICU then
// gives the model the text of the range from start
// (RuleBasedBreakIterator::DictionaryCache::populateDictionary,
// common/rbbi_cache.cpp:120-201), so the boundaries with fewer than
// phraseBoundaryContext characters between start and them have others to
// read. ruleBreaks are the breaks of the rules, by offset, which end a range.
//
// The model reads the text in normalization form KC, where a character is at
// least one of the parts divideUpPhraseRange normalizes: the boundaries
// asked about are those up to the start of the fourth part, and three more
// parts are what the last of them reads. Whether the text needs normalizing
// is found in those parts, not in the whole range as ICU does.
func phraseBreaksFromStart(text string, start int, ruleBreaks []bool) (offsets []int, breakBefore []bool) {
	// The characters addDictionaryLineBreaks passes over before a range are
	// in none from start: the breaks after them are those of the rules.
	for start < len(text) {
		c, size := utf8.DecodeRuneInString(text[start:])
		if isKanaKanji(c) || !isCJCharacter(c) {
			break
		}
		start += size
		offsets = append(offsets, start)
		breakBefore = append(breakBefore, ruleBreaks[start])
	}
	// Where a range starts at start anyway, there is nothing before it to
	// read.
	if start == 0 || start == len(text) || ruleBreaks[start] {
		return offsets, breakBefore
	}
	if previous, _ := utf8.DecodeLastRuneInString(text[:start]); !isCJCharacter(previous) {
		return offsets, breakBefore
	}
	first, size := utf8.DecodeRuneInString(text[start:])
	if !isKanaKanji(first) {
		return offsets, breakBefore
	}
	inRange := make([]rune, 1, 2*phraseBoundaryContext+2)
	inRange[0] = first
	offsets = slices.Grow(offsets, cap(inRange))
	parts, last := 0, 0
	for offset := start + size; offset < len(text) && !ruleBreaks[offset]; offset += size {
		var c rune
		c, size = utf8.DecodeRuneInString(text[offset:])
		if !isCJCharacter(c) {
			break
		}
		if norm.NFKC.PropertiesString(text[offset:]).BoundaryBefore() {
			parts++
			if parts == phraseBoundaryContext {
				last = len(inRange)
			}
			if parts == 2*phraseBoundaryContext {
				break
			}
		}
		inRange = append(inRange, c)
		offsets = append(offsets, offset)
	}
	if last == 0 {
		last = len(inRange) - 1
	}
	inRangeBreaks := make([]bool, len(inRange)+1)
	divideUpPhraseRange(inRange, 0, len(inRange), inRangeBreaks)
	breakBefore = append(breakBefore, inRangeBreaks[1:last+1]...)
	return offsets[:len(breakBefore)], breakBefore
}

// divideUpDictionaryRange sets breakBefore at the boundaries between the
// words of text from rangeStart to its end, all characters of the engine
// (:232-420 ThaiBreakEngine, :472-617 Lao, :665-810 Burmese, :871-1048
// Khmer). At each position it takes the word that lets the most words follow,
// three at most, and combines what is in no word with the word before it.
func (e *dictionaryBreakEngine) divideUpDictionaryRange(text []rune, rangeStart int, breakBefore []bool) {
	rangeEnd := len(text)
	if rangeEnd-rangeStart < e.minRange {
		return // not enough characters for two words
	}
	dictionary := e.dictionary()
	words := [3]possibleWord{{offset: -1}, {offset: -1}, {offset: -1}}
	wordsFound := 0
	// word is the possible word i words after the last one found.
	word := func(i int) *possibleWord { return &words[(wordsFound+i)%len(words)] }

	for current := rangeStart; current < rangeEnd; {
		wordLength := 0
		if candidates, after := word(0).candidates(text, current, dictionary); candidates > 0 {
			if candidates > 1 && after < rangeEnd {
				markBestWord(text, dictionary, word(0), word(1), word(2), after)
			}
			wordLength = word(0).markedLength()
			wordsFound++
		}
		pos := current + wordLength

		// What follows, if it is no word, is combined with the word found,
		// unless that is long or what follows looks like a word.
		if pos < rangeEnd && wordLength < e.rootCombineThreshold {
			if candidates, _ := word(0).candidates(text, pos, dictionary); candidates == 0 &&
				(wordLength == 0 || word(0).prefix < e.prefixCombineThreshold) {
				// Look for a plausible word boundary.
				for pos++; pos < rangeEnd; pos++ {
					if unicode.Is(e.notEndWord, text[pos-1]) || !unicode.Is(e.beginWord, text[pos]) {
						continue
					}
					if candidates, _ := word(1).candidates(text, pos, dictionary); candidates > 0 {
						break
					}
				}
				if wordLength == 0 {
					wordsFound++
				}
			}
		}

		// Never stop before a combining mark (fMarkSet).
		for pos < rangeEnd && unicode.Is(unicode.M, text[pos]) {
			pos++
		}

		// ICU looks for the suffixes after the marks (:360-365, then
		// :371-405), so a mark after a suffix has a break before it:
		// TestDictionaryLineBreaksBeforeMarkAfterThaiSuffix.
		if e.suffixes && pos < rangeEnd {
			if candidates, _ := word(0).candidates(text, pos, dictionary); candidates == 0 {
				pos = skipThaiSuffixes(text, pos)
			}
		}

		// The end of the range is no boundary of the dictionary's.
		if pos < rangeEnd {
			breakBefore[pos] = true
		}
		current = pos
	}
}

// markBestWord marks, of the candidates of first, the longest that two words
// can follow, else the shortest that one can, else the longest (:275-296).
// second and third are the possible words after it, and pos is the position
// after the longest candidate of first, which is before the end of text.
func markBestWord(text []rune, dictionary *dictionaryMatcher, first, second, third *possibleWord, pos int) {
	for ok := true; ok; pos, ok = first.backUp() {
		candidates, after := second.candidates(text, pos, dictionary)
		if candidates == 0 {
			continue
		}
		first.markCurrent()
		if after >= len(text) {
			return
		}
		for ok := true; ok; after, ok = second.backUp() {
			if candidates, _ := third.candidates(text, after, dictionary); candidates > 0 {
				return
			}
		}
	}
}

// skipThaiSuffixes returns the position after a PAIYANNOI, a MAIYAMOK or
// both at pos, which belong to the word before them, unless that ends with
// such a character itself (:371-405).
func skipThaiSuffixes(text []rune, pos int) int {
	if text[pos] == thaiPaiyannoi && text[pos-1] != thaiPaiyannoi && text[pos-1] != thaiMaiyamok {
		pos++
	}
	if pos < len(text) && text[pos] == thaiMaiyamok && text[pos-1] != thaiMaiyamok {
		pos++
	}
	return pos
}
