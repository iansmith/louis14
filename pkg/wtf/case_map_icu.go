package wtf

import (
	"unicode/utf8"
)

// The case mapping of ICU 78 (source/common/ucase.cpp and ustrcase.cpp,
// third_party/icu @ d3c612f4414600bd06a68db89944df130b5bc248 in the DEPS of
// chromium feb46ee808abee961e9321277b70b55697d3f8ad), which Blink's CaseMap
// calls through icu::CaseMap. ICU maps UTF-16 and this file UTF-8: an index
// is a byte offset, and so is a length in the offset map.

// caseLocale is ICU's UCASE_LOC_ value of a locale (ucase.h), for the
// locales Blink's CaseMap::Locale tells apart.
type caseLocale uint8

const (
	caseLocaleRoot caseLocale = iota
	caseLocaleTurkish
	caseLocaleLithuanian
	caseLocaleGreek
	caseLocaleDutch
)

// caseMapWriter builds the result of one case mapping and its edits, as
// ICU's appendResult / appendUnchanged and icu::Edits do. The text that
// does not change is copied only once something has changed.
type caseMapWriter struct {
	source    string
	offsetMap *TextOffsetMap
	// skip is the number of bytes at the start of source, unchanged by the
	// mapping, that the offsets of the map do not count.
	skip int
	// dest holds the result up to the source index flushed; nil until
	// something changes.
	dest    []byte
	flushed int
}

// changed reports whether the mapping has changed the text so far.
func (w *caseMapWriter) changed() bool { return w.dest != nil }

func newCaseMapWriter(source string, offsetMap *TextOffsetMap) *caseMapWriter {
	return &caseMapWriter{source: source, offsetMap: offsetMap}
}

// flush copies the unchanged text before the source index start.
func (w *caseMapWriter) flush(start int) {
	if w.dest == nil {
		w.dest = make([]byte, 0, len(w.source)+utf8.UTFMax)
	}
	w.dest = append(w.dest, w.source[w.flushed:start]...)
}

// replaced ends the replacement of source[start:end], which is now at the
// end of dest: an edit whose two lengths differ is an entry of the map
// (TextOffsetMap::Append(const icu::Edits&), text_offset_map.cc:84-97 @
// feb46ee8).
func (w *caseMapWriter) replaced(start, end, destStart int) {
	w.flushed = end
	if w.offsetMap != nil && end-start != len(w.dest)-destStart {
		w.offsetMap.Append(end-w.skip, len(w.dest)-w.skip)
	}
}

// replace is icu::Edits::addReplace with the text of the replacement.
func (w *caseMapWriter) replace(start, end int, replacement string) {
	w.flush(start)
	destStart := len(w.dest)
	w.dest = append(w.dest, replacement...)
	w.replaced(start, end, destStart)
}

func (w *caseMapWriter) replaceRune(start, end int, replacement rune) {
	w.flush(start)
	destStart := len(w.dest)
	w.dest = utf8.AppendRune(w.dest, replacement)
	w.replaced(start, end, destStart)
}

// result returns the mapped text: source itself where nothing changed
// (CaseConvert, case_map.cc:182-184 @ feb46ee8).
func (w *caseMapWriter) result() string {
	if !w.changed() {
		return w.source
	}
	return string(append(w.dest, w.source[w.flushed:]...))
}

// isFollowedByCasedLetter is ICU's isFollowedByCasedLetter with dir 1
// (ucase.cpp:1000-1021): whether a cased letter follows index i, with only
// case-ignorable characters between.
func isFollowedByCasedLetter(s string, i int) bool {
	for i < len(s) {
		c, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if !isCaseIgnorable(c) {
			return isCased(c)
		}
	}
	return false
}

// isPrecededByCasedLetter is isFollowedByCasedLetter with dir -1.
func isPrecededByCasedLetter(s string, i int) bool {
	for i > 0 {
		c, size := utf8.DecodeLastRuneInString(s[:i])
		i -= size
		if !isCaseIgnorable(c) {
			return isCased(c)
		}
	}
	return false
}

// isPrecededBySoftDotted is ucase.cpp:1023-1040: the condition
// After_Soft_Dotted of SpecialCasing.txt.
func isPrecededBySoftDotted(s string, i int) bool {
	for i > 0 {
		c, size := utf8.DecodeLastRuneInString(s[:i])
		i -= size
		switch dotTypeOf(c) {
		case dotSoftDotted:
			return true
		case dotOtherAccent:
		default:
			return false
		}
	}
	return false
}

// isPrecededByI is isPrecededBy_I (ucase.cpp:1075-1094): the condition
// After_I.
func isPrecededByI(s string, i int) bool {
	for i > 0 {
		c, size := utf8.DecodeLastRuneInString(s[:i])
		i -= size
		if c == 'I' {
			return true
		}
		if dotTypeOf(c) != dotOtherAccent {
			return false
		}
	}
	return false
}

// isFollowedByMoreAbove is ucase.cpp:1096-1113: the condition More_Above.
func isFollowedByMoreAbove(s string, i int) bool {
	for i < len(s) {
		c, size := utf8.DecodeRuneInString(s[i:])
		i += size
		switch dotTypeOf(c) {
		case dotAbove:
			return true
		case dotOtherAccent:
		default:
			return false
		}
	}
	return false
}

// isFollowedByDotAbove is ucase.cpp:1115-1147: the opposite of the
// condition Not_Before_Dot.
func isFollowedByDotAbove(s string, i int) bool {
	for i < len(s) {
		c, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if c == 0x0307 {
			return true
		}
		if dotTypeOf(c) != dotOtherAccent {
			return false
		}
	}
	return false
}

// fullLower is the part of ucase_toFullLower (ucase.cpp:1150-1297) that
// gives something other than the simple mapping of c, which is
// s[start:end]: the mappings of SpecialCasing.txt that have a condition,
// which are code in ICU too, and the full mapping. It answers false where
// the simple mapping holds.
func fullLower(c rune, s string, start, end int, locale caseLocale) (string, bool) {
	switch {
	case locale == caseLocaleLithuanian && (c == 'I' || c == 'J' || c == 0x012e) && isFollowedByMoreAbove(s, end):
		// A capital with an accent above keeps its dot in lower case.
		switch c {
		case 'I':
			return "i\u0307", true
		case 'J':
			return "j\u0307", true
		}
		return "\u012f\u0307", true
	case locale == caseLocaleLithuanian && c == 0x00cc:
		return "i\u0307\u0300", true
	case locale == caseLocaleLithuanian && c == 0x00cd:
		return "i\u0307\u0301", true
	case locale == caseLocaleLithuanian && c == 0x0128:
		return "i\u0307\u0303", true
	case locale == caseLocaleTurkish && c == 0x0130:
		return "i", true
	case locale == caseLocaleTurkish && c == 0x0307 && isPrecededByI(s, start):
		// The dot of "I" + U+0307, which is the dotted capital.
		return "", true
	case locale == caseLocaleTurkish && c == 'I' && !isFollowedByDotAbove(s, end):
		return "\u0131", true
	case c == 0x03a3 && !isFollowedByCasedLetter(s, end) && isPrecededByCasedLetter(s, start):
		// The final sigma.
		return "\u03c2", true
	}
	if full, ok := fullCaseMappings[c]; ok && full.lower != "" {
		return full.lower, true
	}
	return "", false
}

// fullUpperOrTitle is the same part of ICU's toUpperOrTitle
// (ucase.cpp:1301-1409).
func fullUpperOrTitle(c rune, s string, start int, locale caseLocale, upperNotTitle bool) (string, bool) {
	switch {
	case locale == caseLocaleTurkish && c == 'i':
		return "\u0130", true
	case locale == caseLocaleLithuanian && c == 0x0307 && isPrecededBySoftDotted(s, start):
		// The dot that a lower case letter with an accent above keeps.
		return "", true
	}
	if full, ok := fullCaseMappings[c]; ok {
		if upperNotTitle && full.upper != "" {
			return full.upper, true
		}
		if !upperNotTitle && full.title != "" {
			return full.title, true
		}
	}
	return "", false
}

// toLower is ICU's toLower (ustrcase.cpp:208-302) over the whole text.
func (w *caseMapWriter) toLower(locale caseLocale) {
	s := w.source
	for i := 0; i < len(s); {
		c, size := utf8.DecodeRuneInString(s[i:])
		if c < utf8.RuneSelf && locale != caseLocaleTurkish && locale != caseLocaleLithuanian {
			// No mapping of an ASCII character has a condition in the
			// other locales.
			if 'A' <= c && c <= 'Z' {
				w.replaceRune(i, i+size, c+('a'-'A'))
			}
		} else if full, ok := fullLower(c, s, i, i+size, locale); ok {
			w.replace(i, i+size, full)
		} else if lower := simpleLower(c); lower != c {
			w.replaceRune(i, i+size, lower)
		}
		i += size
	}
}

// upperOrTitle maps the one code point c, which is s[start:end], as
// ucase_toFullUpper or ucase_toFullTitle does, and returns the code point
// it is now where that is one code point, c itself where it did not
// change, and -1 where it is a string.
func (w *caseMapWriter) upperOrTitle(c rune, start, end int, locale caseLocale, upperNotTitle bool) rune {
	if c < utf8.RuneSelf && (c != 'i' || locale != caseLocaleTurkish) {
		if 'a' <= c && c <= 'z' {
			c -= 'a' - 'A'
			w.replaceRune(start, end, c)
		}
		return c
	}
	if full, ok := fullUpperOrTitle(c, w.source, start, locale, upperNotTitle); ok {
		w.replace(start, end, full)
		return -1
	}
	mapped := simpleTitle(c)
	if upperNotTitle {
		mapped = simpleUpper(c)
	}
	if mapped != c {
		w.replaceRune(start, end, mapped)
	}
	return mapped
}

// toUpper is ICU's toUpper (ustrcase.cpp:307-394) over the whole text, for
// a locale that is not Greek.
func (w *caseMapWriter) toUpper(locale caseLocale) {
	s := w.source
	for i := 0; i < len(s); {
		c, size := utf8.DecodeRuneInString(s[i:])
		w.upperOrTitle(c, i, i+size, locale, true)
		i += size
	}
}

// The flags of ICU's GreekUpper (ucasemap_imp.h:250-267): the low bits of
// a table entry are the capital letter.
const (
	greekUpperMask             = 0x3ff
	greekHasVowel              = 0x1000
	greekHasYpogegrammeni      = 0x2000
	greekHasAccent             = 0x4000
	greekHasDialytika          = 0x8000
	greekHasCombiningDialytika = 0x10000
	greekHasOtherDiacritic     = 0x20000

	greekHasVowelAndAccent             = greekHasVowel | greekHasAccent
	greekHasVowelAndAccentAndDialytika = greekHasVowelAndAccent | greekHasDialytika
	greekHasEitherDialytika            = greekHasDialytika | greekHasCombiningDialytika
)

// The states of GreekUpper::toUpper.
const (
	greekAfterCased = 1 << iota
	greekAfterVowelWithCombiningAccent
	greekAfterVowelWithPrecomposedAccent
)

// greekLetterData is GreekUpper::getLetterData (ustrcase.cpp:1042-1054).
func greekLetterData(c rune) uint32 {
	switch {
	case 0x0370 <= c && c <= 0x03ff:
		return uint32(greekUpperData0370[c-0x0370])
	case 0x1f00 <= c && c <= 0x1fff:
		return uint32(greekUpperData1F00[c-0x1f00])
	case c == 0x2126:
		// The ohm sign (data2126, ustrcase.cpp:1040).
		return 0x03a9 | greekHasVowel
	}
	return 0
}

// greekDiacriticData is GreekUpper::getDiacriticData
// (ustrcase.cpp:1056-1080).
func greekDiacriticData(c rune) uint32 {
	switch c {
	case 0x0300, // varia
		0x0301, // tonos = oxia
		0x0342, // perispomeni
		0x0302, // circumflex can look like perispomeni
		0x0303, // tilde can look like perispomeni
		0x0311: // inverted breve can look like perispomeni
		return greekHasAccent
	case 0x0308: // dialytika = diaeresis
		return greekHasCombiningDialytika
	case 0x0344: // dialytika tonos
		return greekHasCombiningDialytika | greekHasAccent
	case 0x0345: // ypogegrammeni = iota subscript
		return greekHasYpogegrammeni
	case 0x0304, // macron
		0x0306, // breve
		0x0313, // comma above
		0x0314, // reversed comma above
		0x0343: // koronis
		return greekHasOtherDiacritic
	}
	return 0
}

// greekToUpper is GreekUpper::toUpper (ustrcase.cpp:1104-1250): upper case
// as Greek writes it, without the accents, with a state for what came
// before.
func (w *caseMapWriter) greekToUpper() {
	s := w.source
	var state uint32
	var piece [16]byte
	for i := 0; i < len(s); {
		c, size := utf8.DecodeRuneInString(s[i:])
		next := i + size
		var nextState uint32
		if isCaseIgnorable(c) {
			nextState |= state & greekAfterCased
		} else if isCased(c) {
			nextState |= greekAfterCased
		}
		data := greekLetterData(c)
		if data == 0 {
			// ICU gives this mapping no context: no condition of the
			// Greek locale needs one.
			w.upperOrTitle(c, i, next, caseLocaleGreek, true)
			i = next
			state = nextState
			continue
		}
		upper := rune(data & greekUpperMask)
		// Add a dialytika to this iota or ypsilon vowel if we removed a
		// tonos from the previous vowel, and that previous vowel did not
		// also have (or gain) a dialytika.
		if data&greekHasVowel != 0 &&
			state&(greekAfterVowelWithPrecomposedAccent|greekAfterVowelWithCombiningAccent) != 0 &&
			(upper == 0x0399 || upper == 0x03a5) {
			if state&greekAfterVowelWithPrecomposedAccent != 0 {
				data |= greekHasDialytika
			} else {
				data |= greekHasCombiningDialytika
			}
		}
		// Each ypogegrammeni becomes a capital iota after the letter.
		numYpogegrammeni := 0
		if data&greekHasYpogegrammeni != 0 {
			numYpogegrammeni = 1
		}
		hasPrecomposedAccent := data&greekHasAccent != 0
		// Skip combining diacritics after this Greek letter.
		for next < len(s) {
			diacritic, diacriticSize := utf8.DecodeRuneInString(s[next:])
			diacriticData := greekDiacriticData(diacritic)
			if diacriticData == 0 {
				break
			}
			data |= diacriticData
			if diacriticData&greekHasYpogegrammeni != 0 {
				numYpogegrammeni++
			}
			next += diacriticSize
		}
		if data&greekHasVowelAndAccentAndDialytika == greekHasVowelAndAccent {
			if hasPrecomposedAccent {
				nextState |= greekAfterVowelWithPrecomposedAccent
			} else {
				nextState |= greekAfterVowelWithCombiningAccent
			}
		}
		addTonos := false
		if upper == 0x0397 && data&greekHasAccent != 0 && numYpogegrammeni == 0 &&
			state&greekAfterCased == 0 && !isFollowedByCasedLetter(s, next) {
			// Keep the disjunctive "or" with (only) a tonos: the same
			// word boundary conditions as for the final sigma.
			if hasPrecomposedAccent {
				upper = 0x0389
			} else {
				addTonos = true
			}
		} else if data&greekHasDialytika != 0 {
			// Preserve a vowel with dialytika in precomposed form.
			switch upper {
			case 0x0399:
				upper = 0x03aa
				data &^= greekHasEitherDialytika
			case 0x03a5:
				upper = 0x03ab
				data &^= greekHasEitherDialytika
			}
		}
		mapped := utf8.AppendRune(piece[:0], upper)
		if data&greekHasEitherDialytika != 0 {
			mapped = utf8.AppendRune(mapped, 0x0308)
		}
		if addTonos {
			mapped = utf8.AppendRune(mapped, 0x0301)
		}
		for ; numYpogegrammeni > 0; numYpogegrammeni-- {
			mapped = utf8.AppendRune(mapped, 0x0399)
		}
		// ICU finds out whether it changes the text unit by unit; the
		// text has changed where the letter with its diacritics is not
		// what is written for it.
		if s[i:next] != string(mapped) {
			w.replace(i, next, string(mapped))
		}
		i = next
		state = nextState
	}
}

// maybeTitleDutchIJ is ICU's maybeTitleDutchIJ (ustrcase.cpp:416-489). c
// is the first letter of a word, in title case: a letter I with or without
// an acute accent. start is the index after it and is before segmentLimit.
// If a plain I is followed by a plain j or J, or an I with an acute
// (precomposed or not) by a j or J with an acute, the j is a capital too.
// It returns the index after the IJ, start if there is none.
func (w *caseMapWriter) maybeTitleDutchIJ(c rune, start, segmentLimit int) int {
	const acute = 0x0301
	s := w.source[:segmentLimit]
	index := start
	next := func() rune {
		r, size := utf8.DecodeRuneInString(s[index:])
		index += size
		return r
	}
	withAcute := false
	// The next character after the first letter.
	c2 := next()
	// Is the first letter an i/I with accent?
	if c == 'I' {
		if c2 == acute {
			withAcute = true
			if index == len(s) {
				return start
			}
			c2 = next()
		}
	} else { // Í
		withAcute = true
	}
	// Is the next character a j/J?
	jStart := index - 1
	if c2 != 'j' && c2 != 'J' {
		return start
	}
	// A plain i/I must be followed by a plain j/J. An i/I with acute must
	// be followed by a j/J with acute.
	if withAcute {
		if index == len(s) || next() != acute {
			return start
		}
	}
	// There must not be another combining mark.
	if index < len(s) {
		if r, _ := utf8.DecodeRuneInString(s[index:]); IsGcMark(r) {
			return start
		}
	}
	if c2 == 'j' {
		w.replaceRune(jStart, jStart+1, 'J')
	}
	return index
}

// toTitle is ustrcase_internalToTitle (ustrcase.cpp:494-621) with the
// option U_TITLECASE_NO_LOWERCASE and the word break iterator of the root
// locale, as Blink calls it (case_map.cc:134-180 @ feb46ee8): the first
// letter, number, symbol or private use character of every word in title
// case, and all the rest as it is.
func (w *caseMapWriter) toTitle(locale caseLocale) {
	s := w.source
	if s == "" {
		return
	}
	// The word rules are over code points; offsets holds the byte offset
	// of each one, and the length of the text at the end.
	text := make([]rune, 0, len(s))
	offsets := make([]int, 0, len(s)+1)
	for i, c := range s {
		text = append(text, c)
		offsets = append(offsets, i)
	}
	offsets = append(offsets, len(s))
	prev := 0
	for _, boundary := range wordBoundaries(text) {
		index := offsets[boundary]
		// The segment [prev, index) is the characters skipped, copied as
		// they are; the first letter, in title case; and the rest.
		for titleStart := prev; titleStart < index; {
			c, size := utf8.DecodeRuneInString(s[titleStart:])
			titleLimit := titleStart + size
			if !isLNS(c) {
				titleStart = titleLimit
				continue
			}
			titled := w.upperOrTitle(c, titleStart, titleLimit, locale, false)
			// Special case Dutch IJ titlecasing.
			if locale == caseLocaleDutch && titleLimit < index && (titled == 'I' || titled == 0x00cd) {
				w.maybeTitleDutchIJ(titled, titleLimit, index)
			}
			break
		}
		prev = index
	}
}
