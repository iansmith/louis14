package text

import (
	"cmp"
	"slices"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/language"
)

const (
	// maxUnicodeScriptExtensions is the most scripts Script_Extensions gives a
	// character, and maxScriptCount leaves room for its own script. Mirrors
	// ScriptRunIterator::kMaxUnicodeScriptExtensions and kMaxScriptCount
	// (platform/fonts/script_run_iterator.h:41-42 @
	// feb46ee808abee961e9321277b70b55697d3f8ad and
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	maxUnicodeScriptExtensions = 23
	maxScriptCount             = maxUnicodeScriptExtensions + 1

	// maxBrackets is how many open brackets a ScriptRunIterator remembers.
	// Mirrors ScriptRunIterator::kMaxBrackets
	// (platform/fonts/script_run_iterator.h:67 @
	// feb46ee808abee961e9321277b70b55697d3f8ad and
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	maxBrackets = 32

	// firstSurrogate bounds the characters of a unicodeBitSet. Mirrors
	// ScriptData::kFirstSurrogate (platform/fonts/script_run_iterator.h:121 @
	// feb46ee808abee961e9321277b70b55697d3f8ad; 118 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	firstSurrogate = 0xD800
)

// pairedBracketType mirrors ScriptData::PairedBracketType
// (platform/fonts/script_run_iterator.h:103 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type pairedBracketType uint8

const (
	bracketTypeNone pairedBracketType = iota
	bracketTypeOpen
	bracketTypeClose
)

// unicodeBitSet is a set of characters below firstSurrogate. Mirrors
// ScriptData::UnicodeBitSet (platform/fonts/script_run_iterator.h:122 @
// feb46ee808abee961e9321277b70b55697d3f8ad; 119 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A nil set is empty.
type unicodeBitSet [firstSurrogate / 64]uint64

func (s *unicodeBitSet) set(ch rune) { s[ch/64] |= 1 << (ch % 64) }

func (s *unicodeBitSet) clear(ch rune) { s[ch/64] &^= 1 << (ch % 64) }

// has mirrors IsSet (platform/fonts/script_run_iterator.cc:315-318 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *unicodeBitSet) has(ch rune) bool {
	return s != nil && ch < firstSurrogate && s[ch/64]&(1<<(ch%64)) != 0
}

// runExtensionLookups mirrors ScriptData::RunExtensionLookups
// (platform/fonts/script_run_iterator.h:140 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type runExtensionLookups struct {
	// canRemainInScript holds characters that change nothing in a run of the
	// script, unless the next one is in inheritedNotCommonChars. Nil if the
	// scriptData does not know them.
	canRemainInScript *unicodeBitSet
	// inheritedNotCommonChars holds the Inherited characters with scripts of
	// their own, which they give to a Common character before them.
	inheritedNotCommonChars *unicodeBitSet
}

// scriptData is what a ScriptRunIterator knows of characters; tests replace
// it. Mirrors ScriptData (platform/fonts/script_run_iterator.h:92 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type scriptData interface {
	// getScripts appends the scripts of ch to dst, which is empty: at least
	// one, the one of highest priority first. Common and Inherited are only
	// ever the first.
	getScripts(ch rune, dst []language.Script) []language.Script
	// getPairedBracket returns the bracket that ch forms a pair with, or ch.
	getPairedBracket(ch rune) rune
	getPairedBracketType(ch rune) pairedBracketType
	getSafeToExtendExistingRun(script language.Script) runExtensionLookups
}

// icuScriptData is the scriptData of Unicode. Mirrors IcuScriptData
// (platform/fonts/script_run_iterator.h:151 @
// feb46ee808abee961e9321277b70b55697d3f8ad), with the tables of go-text and
// of run_segmenter_tables.go for ICU's.
type icuScriptData struct {
	bitsCache sync.Map // of language.Script to *unicodeBitSet
}

// icuScriptDataInstance mirrors IcuScriptData::Instance
// (platform/fonts/script_run_iterator.cc:228-232 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var icuScriptDataInstance icuScriptData

// scriptForOpenType returns the script of ch, with Hiragana for Katakana:
// both are one script in OpenType. Mirrors GetScriptForOpenType
// (platform/fonts/script_run_iterator.cc:26-36 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func scriptForOpenType(ch rune) language.Script {
	return openTypeScript(language.LookupScript(ch))
}

func openTypeScript(script language.Script) language.Script {
	if script == language.Katakana || script == language.Katakana_Or_Hiragana {
		return language.Hiragana
	}
	return script
}

// scriptExtensionsRange is an entry of scriptExtensionsRanges: characters and
// the index of their scripts in scriptExtensionsLists.
type scriptExtensionsRange struct {
	lo, hi rune
	list   uint8
}

// pairedBracketEntry is an entry of pairedBrackets: a character, its
// Bidi_Paired_Bracket and its Bidi_Paired_Bracket_Type.
type pairedBracketEntry struct {
	ch, paired  rune
	bracketType pairedBracketType
}

// scriptExtensions returns the scripts that ScriptExtensions.txt gives ch, in
// the order of ICU's UScriptCode; nil if it does not list ch, whose only
// script is then its own.
func scriptExtensions(ch rune) []language.Script {
	if ch < scriptExtensionsRanges[0].lo {
		return nil
	}
	i, ok := slices.BinarySearchFunc(scriptExtensionsRanges[:], ch, func(r scriptExtensionsRange, ch rune) int {
		switch {
		case r.hi < ch:
			return -1
		case r.lo > ch:
			return 1
		}
		return 0
	})
	if !ok {
		return nil
	}
	return scriptExtensionsLists[scriptExtensionsRanges[i].list]
}

// getScripts mirrors IcuScriptData::GetScripts
// (platform/fonts/script_run_iterator.cc:120-217 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (*icuScriptData) getScripts(ch rune, dst []language.Script) []language.Script {
	primary := scriptForOpenType(ch)
	extensions := scriptExtensions(ch)
	if primary == language.Hiragana || len(extensions) == 0 {
		return append(dst, primary)
	}

	switch primary {
	case language.Common:
		if len(extensions) == 1 {
			// Common with a preferred script. Keep common at head.
			return append(dst, language.Common, extensions[0])
		}
		// Ignore common.
		dst = append(dst, extensions...)
		putPreferredFirst(dst, extensions)
	case language.Inherited:
		// Inherited, the preferred script, and then the others. The first
		// extension leaves its place to inherited and goes to the end.
		dst = append(dst, language.Inherited)
		dst = append(dst, extensions[1:]...)
		dst = append(dst, extensions[0])
		putPreferredFirst(dst[1:], extensions)
	default:
		dst = append(dst, extensions...)
		i := slices.Index(dst, primary)
		if i < 0 {
			i = len(dst)
			dst = append(dst, primary)
		}
		dst[0], dst[i] = dst[i], dst[0]
	}
	return dst
}

// putPreferredFirst swaps the preferred one of scripts to the front: the one
// that comes first in order, which holds them in the order of ICU's
// UScriptCode, but Latin only if it is the last to be looked at. Mirrors the
// loops of IcuScriptData::GetScripts
// (platform/fonts/script_run_iterator.cc:196-200, 212-216 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func putPreferredFirst(scripts, order []language.Script) {
	for i := 1; i < len(scripts); i++ {
		if scripts[0] == language.Latin ||
			slices.Index(order, scripts[i]) < slices.Index(order, scripts[0]) {
			scripts[0], scripts[i] = scripts[i], scripts[0]
		}
	}
}

func (*icuScriptData) getPairedBracket(ch rune) rune {
	return findPairedBracket(ch).paired
}

func (*icuScriptData) getPairedBracketType(ch rune) pairedBracketType {
	return findPairedBracket(ch).bracketType
}

// findPairedBracket returns the entry of ch, which is its own pair if it is no
// bracket.
func findPairedBracket(ch rune) pairedBracketEntry {
	i, ok := slices.BinarySearchFunc(pairedBrackets[:], ch, func(b pairedBracketEntry, ch rune) int {
		return cmp.Compare(b.ch, ch)
	})
	if !ok {
		return pairedBracketEntry{ch, ch, bracketTypeNone}
	}
	return pairedBrackets[i]
}

// getSafeToExtendExistingRun mirrors IcuScriptData::GetSafeToExtendExistingRun
// (platform/fonts/script_run_iterator.cc:234-291 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *icuScriptData) getSafeToExtendExistingRun(script language.Script) runExtensionLookups {
	bits, ok := d.bitsCache.Load(script)
	if !ok {
		bits, _ = d.bitsCache.LoadOrStore(script, canRemainInScript(script))
	}
	return runExtensionLookups{bits.(*unicodeBitSet), inheritedNotCommonChars()}
}

// canRemainInScript returns the characters, without the brackets, that can be
// in a run of script and change nothing in it. It fills the ranges of the
// tables, where Blink asks for each character. The characters without a script
// are in no range and so are left out for the script Unknown: Consume then
// looks at each of them.
func canRemainInScript(script language.Script) *unicodeBitSet {
	bits := &unicodeBitSet{}
	for _, r := range language.ScriptRanges {
		if primary := openTypeScript(r.Script); primary == script || !primary.Strong() {
			for ch := r.Start; ch <= r.End && ch < firstSurrogate; ch++ {
				bits.set(ch)
			}
		}
	}
	for _, r := range scriptExtensionsRanges {
		extensions := scriptExtensionsLists[r.list]
		for ch := r.lo; ch <= r.hi && ch < firstSurrogate; ch++ {
			primary := scriptForOpenType(ch)
			if primary != script && !slices.Contains(extensions, script) &&
				!(primary == language.Common && len(extensions) == 1) {
				bits.clear(ch)
			} else {
				bits.set(ch)
			}
		}
	}
	for _, b := range pairedBrackets {
		if b.ch < firstSurrogate {
			bits.clear(b.ch)
		}
	}
	return bits
}

// inheritedNotCommonChars mirrors IcuScriptData::inherited_not_common_chars_
// (platform/fonts/script_run_iterator.h:191 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var inheritedNotCommonChars = sync.OnceValue(func() *unicodeBitSet {
	bits := &unicodeBitSet{}
	for _, r := range scriptExtensionsRanges {
		for ch := r.lo; ch <= r.hi && ch < firstSurrogate; ch++ {
			if language.LookupScript(ch) == language.Inherited {
				bits.set(ch)
			}
		}
	}
	return bits
})

// isHanScript mirrors IsHanScript (platform/fonts/script_run_iterator.cc:38-41
// @ feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isHanScript(script language.Script) bool {
	return script == language.Han || script == language.Hiragana || script == language.Bopomofo
}

// fixScriptsByEastAsianWidth replaces the set of a character that is only
// Common with the scripts of East Asian punctuation, those of U+300C, if its
// East_Asian_Width says it is East Asian: fullwidth and halfwidth forms have
// the properties of the characters they stand for. Mirrors
// FixScriptsByEastAsianWidth (platform/fonts/script_run_iterator.cc:83-112 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func fixScriptsByEastAsianWidth(ch rune, set []language.Script) []language.Script {
	if len(set) == 1 && set[0] == language.Common && unicode.Is(eastAsianWide, ch) {
		return append(set[:0], scriptExtensions('「')...)
	}
	return set
}

// bracketRec is an open bracket and the script of its run, Common until the
// run ends. Mirrors ScriptRunIterator::BracketRec
// (platform/fonts/script_run_iterator.h:46 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type bracketRec struct {
	ch     rune
	script language.Script
}

// ScriptRunIterator cuts text into runs of one script. A character with
// several scripts (Script_Extensions) takes the one of its neighbors, and a
// closing bracket the one of the bracket it closes. Mirrors ScriptRunIterator
// (platform/fonts/script_run_iterator.h:25 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with byte offsets into UTF-8
// for the offsets into UTF-16. An invalid byte is one U+FFFD.
type ScriptRunIterator struct {
	text string
	data scriptData

	// currentSet holds the scripts the current run can still have, the one of
	// highest priority first. Empty at the end of the text.
	currentSet []language.Script
	// nextSet is the set of the character Consume looks at, and aheadSet of
	// the one after it, aheadCharacter.
	nextSet, aheadSet []language.Script
	storage           [3][maxScriptCount]language.Script // of the three sets
	// commonPreferred is the script of a run of only Common characters: the
	// first extension one of them has.
	commonPreferred language.Script

	aheadCharacter rune
	aheadWidth     int // of aheadCharacter, in bytes
	// aheadPos is the end of aheadCharacter, or len(text)+1 once that has been
	// fetched too.
	aheadPos int

	brackets []bracketRec // at most maxBrackets, the innermost last
	// bracketsFixupDepth is how many of the last brackets were opened in the
	// current run, whose script is not known yet.
	bracketsFixupDepth int
}

// NewScriptRunIterator returns an iterator over the runs of text.
func NewScriptRunIterator(text string) *ScriptRunIterator {
	return newScriptRunIterator(text, &icuScriptDataInstance)
}

// newScriptRunIterator mirrors ScriptRunIterator::ScriptRunIterator
// (platform/fonts/script_run_iterator.cc:293-310 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func newScriptRunIterator(text string, data scriptData) *ScriptRunIterator {
	it := &ScriptRunIterator{}
	it.init(text, data)
	return it
}

// init makes the zero iterator one over text. The iterator must not be copied
// afterwards: its sets are slices of its own storage.
func (it *ScriptRunIterator) init(text string, data scriptData) {
	it.text, it.data, it.commonPreferred = text, data, language.Common
	if text == "" {
		return
	}
	// Common, so that the first call of mergeSets takes the scripts of the
	// first character.
	it.currentSet = append(it.storage[0][:0], language.Common)
	it.nextSet = it.storage[1][:0]
	it.aheadSet = it.storage[2][:0]
	it.decodeAhead()
}

// Consume returns the end of the next run, a byte offset, and its script; ok
// is false at the end of the text. Mirrors ScriptRunIterator::Consume
// (platform/fonts/script_run_iterator.cc:320-424 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *ScriptRunIterator) Consume() (limit int, script language.Script, ok bool) {
	if len(it.currentSet) == 0 {
		return 0, 0, false
	}

	var lookups runExtensionLookups
	for {
		pos, ch, ok := it.fetch()
		if !ok {
			break
		}
		bracketType := it.data.getPairedBracketType(ch)
		switch bracketType {
		case bracketTypeOpen:
			it.openBracket(ch)
		case bracketTypeClose:
			it.closeBracket(ch)
		}
		if !it.mergeSets() {
			script := it.resolveCurrentScript()
			// An open bracket that starts the next run gets the script of that
			// one.
			it.fixupStack(script, bracketType == bracketTypeOpen)
			it.currentSet = append(it.currentSet[:0], it.nextSet...)
			return pos, script, true
		}

		// Once the run can have only one script, a character that can be in a
		// run of that script changes nothing: skip those. No bracket is among
		// them.
		if lookups.canRemainInScript == nil && len(it.currentSet) == 1 && it.currentSet[0].Strong() {
			lookups = it.data.getSafeToExtendExistingRun(it.currentSet[0])
		}
		if it.aheadPos <= len(it.text) && lookups.canRemainInScript.has(it.aheadCharacter) {
			it.skipAhead(lookups)
		}
	}

	script = it.resolveCurrentScript()
	it.currentSet = it.currentSet[:0]
	return len(it.text), script, true
}

// skipAhead moves past aheadCharacter and the characters after it that
// lookups has. It is the inner loop of ScriptRunIterator::Consume
// (platform/fonts/script_run_iterator.cc:369-417 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *ScriptRunIterator) skipAhead(lookups runExtensionLookups) {
	previous := it.aheadPos - it.aheadWidth
	for pos := it.aheadPos; pos < len(it.text); {
		ch, width := utf8.DecodeRuneInString(it.text[pos:])
		if !lookups.canRemainInScript.has(ch) {
			it.aheadPos = pos
			if ch >= firstSurrogate || lookups.inheritedNotCommonChars.has(ch) {
				// ch may give its scripts to the character before it, so fetch
				// has to see that one too.
				it.aheadPos = previous
			}
			it.fetchNextCharacter()
			return
		}
		previous = pos
		pos += width
	}
	it.aheadPos = len(it.text) + 1
}

// openBracket mirrors ScriptRunIterator::OpenBracket
// (platform/fonts/script_run_iterator.cc:426-436 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *ScriptRunIterator) openBracket(ch rune) {
	if it.brackets == nil {
		it.brackets = make([]bracketRec, 0, maxBrackets)
	}
	if len(it.brackets) == maxBrackets {
		// Forget the outermost bracket.
		it.brackets = slices.Delete(it.brackets, 0, 1)
		it.bracketsFixupDepth = min(it.bracketsFixupDepth, len(it.brackets))
	}
	it.nextSet = fixScriptsByEastAsianWidth(ch, it.nextSet)
	it.brackets = append(it.brackets, bracketRec{ch, language.Common})
	it.bracketsFixupDepth++
}

// closeBracket gives the closing bracket ch the script of the bracket it
// closes, and forgets the brackets opened after that one. Mirrors
// ScriptRunIterator::CloseBracket
// (platform/fonts/script_run_iterator.cc:438-474 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *ScriptRunIterator) closeBracket(ch rune) {
	target := it.data.getPairedBracket(ch)
	for i := len(it.brackets) - 1; i >= 0; i-- {
		if it.brackets[i].ch != target {
			continue
		}
		script := it.brackets[i].script
		// Font features apply to consecutive Han punctuation: stay in the
		// current run if that can have a Han script too.
		if isHanScript(script) {
			if h := slices.IndexFunc(it.currentSet, isHanScript); h >= 0 {
				script = it.currentSet[h]
			}
		}
		if script != language.Common {
			it.nextSet = append(it.nextSet[:0], script)
		}
		popped := len(it.brackets) - 1 - i
		it.brackets = it.brackets[:i+1]
		it.bracketsFixupDepth = max(0, it.bracketsFixupDepth-popped)
		return
	}
}

// mergeSets keeps the scripts of currentSet that are in nextSet too. It
// returns false, and leaves currentSet as it is, if there are none. The
// script of highest priority of currentSet stays the first if it is kept,
// else that of nextSet. Mirrors ScriptRunIterator::MergeSets
// (platform/fonts/script_run_iterator.cc:486-560 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *ScriptRunIterator) mergeSets() bool {
	current, next := it.currentSet, it.nextSet
	priority := current[0]

	// A Common or Inherited character can be in any run.
	if !next[0].Strong() {
		if len(next) == 2 && !priority.Strong() && it.commonPreferred == language.Common {
			it.commonPreferred = next[1]
		}
		return true
	}
	if !priority.Strong() {
		it.currentSet = append(current[:0], next...)
		return true
	}

	havePriority := slices.Contains(next, priority)
	if len(current) == 1 {
		return havePriority
	}
	rest := current[1:]
	if !havePriority {
		priority, next = next[0], next[1:]
		havePriority = slices.Contains(rest, priority)
	}

	// The kept scripts overwrite current, never past the one being read.
	kept := current[:0]
	if havePriority {
		kept = append(kept, priority)
	}
	for _, script := range rest {
		if slices.Contains(next, script) {
			kept = append(kept, script)
		}
	}
	if len(kept) == 0 {
		return false
	}
	it.currentSet = kept
	return true
}

// fixupStack gives the brackets opened in the run that ends its script, but
// not the last one if excludeLast. Mirrors ScriptRunIterator::FixupStack
// (platform/fonts/script_run_iterator.cc:569-590 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *ScriptRunIterator) fixupStack(script language.Script, excludeLast bool) {
	opened := it.brackets[len(it.brackets)-it.bracketsFixupDepth:]
	it.bracketsFixupDepth = 0
	if excludeLast {
		opened = opened[:len(opened)-1]
		it.bracketsFixupDepth = 1
	}
	for i := range opened {
		opened[i].script = script
	}
}

// fetch returns the next character and its position, and leaves its scripts
// in nextSet; ok is false at the end of the text. Mirrors
// ScriptRunIterator::Fetch (platform/fonts/script_run_iterator.cc:592-608 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *ScriptRunIterator) fetch() (pos int, ch rune, ok bool) {
	if it.aheadPos > len(it.text) {
		return 0, 0, false
	}
	pos, ch = it.aheadPos-it.aheadWidth, it.aheadCharacter
	it.nextSet, it.aheadSet = it.aheadSet, it.nextSet
	if it.aheadPos == len(it.text) {
		// The last character: the next call ends.
		it.aheadPos++
	} else {
		it.fetchNextCharacter()
	}
	return pos, ch, true
}

// fetchNextCharacter reads the character at aheadPos. If it is Inherited with
// scripts of its own, it gives them to a Common character before it, whose
// set is nextSet, and is only Inherited from here on. Mirrors
// ScriptRunIterator::FetchNextCharacter
// (platform/fonts/script_run_iterator.cc:610-632 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *ScriptRunIterator) fetchNextCharacter() {
	it.decodeAhead()
	if it.aheadSet[0] == language.Inherited && len(it.aheadSet) > 1 {
		if it.nextSet[0] == language.Common {
			it.nextSet = append(it.nextSet[:0], it.aheadSet[1:]...)
		}
		it.aheadSet = it.aheadSet[:1]
	}
}

func (it *ScriptRunIterator) decodeAhead() {
	it.aheadCharacter, it.aheadWidth = utf8.DecodeRuneInString(it.text[it.aheadPos:])
	it.aheadPos += it.aheadWidth
	it.aheadSet = it.data.getScripts(it.aheadCharacter, it.aheadSet[:0])
}

// resolveCurrentScript mirrors ScriptRunIterator::ResolveCurrentScript
// (platform/fonts/script_run_iterator.cc:634-637 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *ScriptRunIterator) resolveCurrentScript() language.Script {
	if it.currentSet[0] == language.Common {
		return it.commonPreferred
	}
	return it.currentSet[0]
}
