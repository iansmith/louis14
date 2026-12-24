package wtf

// The word boundaries that titlecasing uses: those of ICU's root word
// rules (icu4c/source/data/brkitr/rules/word.txt of ICU 78, third_party/icu
// @ d3c612f4414600bd06a68db89944df130b5bc248 in the DEPS of chromium
// feb46ee808abee961e9321277b70b55697d3f8ad), which is the iterator that
// CaseMap::ToTitle hands to ICU (GetThreadLocalWordBreakIteratorForTitleCasing,
// platform/wtf/text/case_map.cc:68-86 @ feb46ee8).
//
// The rules are those of UAX #29 with these changes. All but the direct
// following of the third are in the classes that gen_unicode_data.go gives
// the characters in wordBreakRanges:
//   - a full stop is MidNum, not MidNumLet, and a colon is not MidLetter;
//   - a Han character is never Extend;
//   - Han, Hiragana and Katakana characters (wbKanaKanji, wbKatakana) and
//     Hangul syllables (wbHangulSyllable) are no ALetter: such characters go
//     together only when one directly follows the other;
//   - the characters of Line_Break SA are ALetter.
//
// ICU then divides a run of Line_Break SA, Han or kana characters with a
// dictionary. That step is not here: it puts boundaries only inside such a
// run, never at its end, and no character of those scripts has a case.

func isExtendOrFormat(class wordBreakClass) bool {
	return class == wbExtend || class == wbFormat || class == wbZWJ
}

func isLetterClass(class wordBreakClass) bool {
	return class == wbALetter || class == wbHebrewLetter
}

func isKanaKanji(class wordBreakClass) bool {
	return class == wbKanaKanji || class == wbKatakana
}

// wordBoundaries returns the index after each segment of text between two
// boundaries of the word rules, the last being len(text).
func wordBoundaries(text []rune) []int {
	if len(text) == 0 {
		return nil
	}
	classes := make([]wordBreakClass, len(text))
	for i, c := range text {
		classes[i] = classOf(wordBreakRanges, c)
	}

	var boundaries []int
	segment := newWordSegment(classes[0])
	for i := 1; i < len(text); i++ {
		class := classes[i]
		if wordBreakBetween(segment, text, classes, i) {
			boundaries = append(boundaries, i)
			segment = newWordSegment(class)
			continue
		}
		if isExtendOrFormat(class) {
			continue
		}
		segment.detached = false
		segment.basePrev, segment.base = segment.base, class
		if class == wbRegionalIndicator {
			segment.indicators++
		}
	}
	return append(boundaries, len(text))
}

// wordSegment is the state of the segment between two boundaries that
// holds the character before the one looked at.
type wordSegment struct {
	// base is the class of the segment's last character that is not
	// Extend, Format or ZWJ (those go with the character before them), and
	// basePrev the class of the one before that.
	base, basePrev wordBreakClass
	// detached: the segment is a run of Extend, Format and ZWJ that has no
	// character to go with ("^$ExFm+").
	detached bool
	// indicators is how many regional indicators the segment holds.
	indicators int
}

// newWordSegment is the segment that starts with a character of class.
func newWordSegment(class wordBreakClass) wordSegment {
	segment := wordSegment{base: class, detached: isExtendOrFormat(class)}
	if class == wbRegionalIndicator {
		segment.indicators = 1
	}
	return segment
}

// nextBaseClass is the class of the first character after index i that is
// not Extend, Format or ZWJ.
func nextBaseClass(classes []wordBreakClass, i int) wordBreakClass {
	for i++; i < len(classes); i++ {
		if !isExtendOrFormat(classes[i]) {
			return classes[i]
		}
	}
	return wbOther
}

// wordBreakBetween reports whether a boundary is between text[i-1], the
// last character of segment so far, and text[i], by the rules of word.txt
// in their order.
func wordBreakBetween(segment wordSegment, text []rune, classes []wordBreakClass, i int) bool {
	previous, class := classes[i-1], classes[i]
	base, basePrev := segment.base, segment.basePrev
	isNewline := func(class wordBreakClass) bool {
		return class == wbCR || class == wbLF || class == wbNewline
	}
	switch {
	// $CR $LF;
	case previous == wbCR && class == wbLF:
		return false
	case isNewline(previous) || isNewline(class):
		return true
	// $ZWJ $Extended_Pict;
	case previous == wbZWJ && inRanges(extendedPictographicRanges, text[i]):
		return false
	// $WSegSpace $WSegSpace;
	case previous == wbWSegSpace && class == wbWSegSpace:
		return false
	// [^$CR $LF $Newline $ExFm] $ExFm*; and ^$ExFm+;
	case isExtendOrFormat(class):
		return false
	case segment.detached:
		return true
	// $HangulSyllable $HangulSyllable; $KanaKanji $KanaKanji; with nothing
	// between the two.
	case previous == wbHangulSyllable && class == wbHangulSyllable:
		return false
	case isKanaKanji(previous) && isKanaKanji(class):
		return false
	}
	// The other rules have $ExFm* after each of their characters.
	isMidLetter := func(class wordBreakClass) bool {
		return class == wbMidLetter || class == wbMidNumLet || class == wbSingleQuote
	}
	isMidNum := func(class wordBreakClass) bool {
		return class == wbMidNum || class == wbMidNumLet || class == wbSingleQuote
	}
	switch {
	// ($ALetterPlus | $Hebrew_Letter) $ExFm* ($ALetterPlus | $Hebrew_Letter);
	case isLetterClass(base) && isLetterClass(class):
		return false
	// ($ALetterPlus | $Hebrew_Letter) $ExFm* ($MidLetter | $MidNumLet |
	// $Single_Quote) $ExFm* ($ALetterPlus | $Hebrew_Letter);
	case isLetterClass(base) && isMidLetter(class) && isLetterClass(nextBaseClass(classes, i)):
		return false
	case isMidLetter(base) && isLetterClass(basePrev) && isLetterClass(class):
		return false
	// $Hebrew_Letter $ExFm* $Single_Quote;
	case base == wbHebrewLetter && class == wbSingleQuote:
		return false
	// $Hebrew_Letter $ExFm* $Double_Quote $ExFm* $Hebrew_Letter;
	case base == wbHebrewLetter && class == wbDoubleQuote && nextBaseClass(classes, i) == wbHebrewLetter:
		return false
	case base == wbDoubleQuote && basePrev == wbHebrewLetter && class == wbHebrewLetter:
		return false
	// $Numeric $ExFm* $Numeric; and the two rules of a letter and a number.
	case base == wbNumeric && (class == wbNumeric || isLetterClass(class)):
		return false
	case isLetterClass(base) && class == wbNumeric:
		return false
	// $Numeric $ExFm* ($MidNum | $MidNumLet | $Single_Quote) $ExFm* $Numeric;
	case base == wbNumeric && isMidNum(class) && nextBaseClass(classes, i) == wbNumeric:
		return false
	case isMidNum(base) && basePrev == wbNumeric && class == wbNumeric:
		return false
	// $Katakana $ExFm* $Katakana;
	case base == wbKatakana && class == wbKatakana:
		return false
	// (13a) and (13b): $ExtendNumLet.
	case class == wbExtendNumLet && (isLetterClass(base) || base == wbNumeric || base == wbKatakana || base == wbExtendNumLet):
		return false
	case base == wbExtendNumLet && (isLetterClass(class) || class == wbNumeric || class == wbKatakana):
		return false
	// ^$Regional_Indicator $ExFm* $Regional_Indicator; a third indicator
	// starts a segment.
	case base == wbRegionalIndicator && class == wbRegionalIndicator && segment.indicators == 1:
		return false
	}
	return true
}
