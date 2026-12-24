package text

import (
	_ "embed"
	"sync"
	"unicode"
	"unicode/utf8"
)

// ICU sources named in this file are chromium/deps/icu @
// d578f2e8b7bd5938e21cfb6bf15c079e0aa5b738, under source/. A bare :line is of
// common/mlbe.cpp. Chromium builds ICU with UCONFIG_USE_ML_PHRASE_BREAKING
// (BUILD.gn:82) and ships the model (filters_common.json:172-174).

// mlModel is ICU's model of the phrases of Japanese
// (data/brkitr/adaboost/jaml.txt), made by gen_brkitr_dictionaries.go, which
// describes the form of the file. brkitr/LICENSE is ICU's licence.
//
//go:embed brkitr/jaml.model
var mlModel string

// The tables of the model: those of one character before those of two and
// those of three (ModelIndex, :21).
const (
	modelIndexUWStart = 0
	modelIndexBWStart = 6
	modelIndexTWStart = 9
)

// modelKey is a feature of the model: the characters of a key, in the table
// it is of. A key of fewer than three characters ends with zeros.
type modelKey struct {
	table uint8
	chars [3]rune
}

// mlBreakEngine finds the boundaries between the phrases of a Japanese text:
// ICU's MlBreakEngine, the model of BudouX.
type mlBreakEngine struct {
	model       map[modelKey]int32 // fModel
	negativeSum int32              // fNegativeSum
}

// theMLBreakEngine is the engine, whose model is read when a text first needs
// it: a page without word-break: auto-phrase never does.
var theMLBreakEngine = sync.OnceValue(loadMLModel)

// loadMLModel reads the model (MlBreakEngine::loadMLModel, :204-234, and
// initKeyValue, :236-265).
func loadMLModel() *mlBreakEngine {
	e := &mlBreakEngine{model: make(map[modelKey]int32)}
	data := mlModel
	number := func() uint16 {
		n := uint16(data[0])<<8 | uint16(data[1])
		data = data[2:]
		return n
	}
	for table := uint8(0); data != ""; table++ {
		keyLength := int(data[0])
		data = data[1:]
		for entries := number(); entries > 0; entries-- {
			key := modelKey{table: table}
			for i := 0; i < keyLength; i++ {
				c, size := utf8.DecodeRuneInString(data)
				key.chars[i] = c
				data = data[size:]
			}
			value := int32(int16(number()))
			e.negativeSum -= value
			e.model[key] = value
		}
	}
	e.negativeSum /= 2
	return e
}

// isDigitOrOpenPunctuationOrAlphabet is fDigitOrOpenPunctuationOrAlphabetSet,
// [[:Nd:][:Pi:][:Ps:][:Alphabetic:]] (common/dictbe.cpp:1066-1067).
func isDigitOrOpenPunctuationOrAlphabet(c rune) bool {
	return unicode.In(c, unicode.Nd, unicode.Pi, unicode.Ps, unicode.L, unicode.Nl, unicode.Other_Alphabetic)
}

// isClosePunctuation is fClosePunctuationSet, [[:Pc:][:Pd:][:Pe:][:Pf:][:Po:]]
// (common/dictbe.cpp:1069).
func isClosePunctuation(c rune) bool {
	return unicode.In(c, unicode.Pc, unicode.Pd, unicode.Pe, unicode.Pf, unicode.Po)
}

// divideUpRange sets breakBefore at the boundaries between the phrases of
// text from rangeStart to rangeEnd (MlBreakEngine::divideUpRange, :36-130).
// inString is that range as the model reads it, and inputMap, when the two
// differ, has the position in text of each character of inString and of its
// end.
//
// The start of the range is a boundary after closing punctuation alone, and
// its end before a digit, opening punctuation or a letter alone.
func (e *mlBreakEngine) divideUpRange(text []rune, rangeStart, rangeEnd int, breakBefore []bool, inString []rune, inputMap []int) {
	prevTextPos := -1
	// boundary is ICU's loop over the boundaries the model found (:92-127).
	boundary := func(pos int) {
		textPos := pos + rangeStart
		if inputMap != nil {
			textPos = inputMap[pos]
		}
		// Two boundaries in what one character of the text became are one.
		if textPos <= prevTextPos {
			return
		}
		prevTextPos = textPos
		switch textPos {
		case rangeStart:
			if textPos == 0 || !isClosePunctuation(text[textPos-1]) {
				return
			}
		case rangeEnd:
			if rangeEnd == len(text) || !isDigitOrOpenPunctuationOrAlphabet(text[rangeEnd]) {
				return
			}
		}
		breakBefore[textPos] = true
	}

	boundary(0)
	for idx := 0; idx+1 < len(inString); idx++ {
		if e.evaluateBreakpoint(inString, idx) {
			boundary(idx + 1)
		}
	}
	boundary(len(inString))
}

// phraseBoundaryContext is how many characters before a boundary, and how
// many after it, the model reads.
const phraseBoundaryContext = 3

// evaluateBreakpoint says whether a phrase ends after the character of
// inString at startIdx: whether the scores of the features of the six
// characters around the position, three before it and three after, come to
// more than nothing (MlBreakEngine::evaluateBreakpoint, :132-174). ICU's
// indexList has the offsets of those characters; here window has the
// characters, -1 where the text has none.
func (e *mlBreakEngine) evaluateBreakpoint(inString []rune, startIdx int) bool {
	var window [2 * phraseBoundaryContext]rune
	for i := range window {
		window[i] = -1
		if at := startIdx + 1 - phraseBoundaryContext + i; at >= 0 && at < len(inString) {
			window[i] = inString[at]
		}
	}
	score := e.negativeSum
	// UW1 to UW6.
	for i := range window {
		if window[i] != -1 {
			score += e.model[modelKey{uint8(modelIndexUWStart + i), [3]rune{window[i]}}]
		}
	}
	// BW1 to BW3.
	for i := 0; i < 3; i++ {
		if window[i+1] != -1 && window[i+2] != -1 {
			score += e.model[modelKey{uint8(modelIndexBWStart + i), [3]rune{window[i+1], window[i+2]}}]
		}
	}
	// TW1 to TW4.
	for i := 0; i < 4; i++ {
		if window[i] != -1 && window[i+1] != -1 && window[i+2] != -1 {
			score += e.model[modelKey{uint8(modelIndexTWStart + i), [3]rune{window[i], window[i+1], window[i+2]}}]
		}
	}
	return score > 0
}
