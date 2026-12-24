package wtf

import "strings"

// CaseMapLocale is CaseMap::Locale (platform/wtf/text/case_map.h and
// case_map.cc:214-236 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :168 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the case mapping
// rules of a language. Only Turkish and Azeri, Greek, Lithuanian and Dutch
// have rules of their own.
type CaseMapLocale struct {
	caseLocale caseLocale
}

// localeIDMatchesLang is LocaleIdMatchesLang (case_map.cc:28-42 @ feb46ee8; :26 @
// a9f50e52).
func localeIDMatchesLang(localeID, lang string) bool {
	if len(localeID) < len(lang) || !strings.EqualFold(localeID[:len(lang)], lang) {
		return false
	}
	if len(localeID) == len(lang) {
		return true
	}
	delimiter := localeID[len(lang)]
	return delimiter == '-' || delimiter == '_' || delimiter == '@'
}

// NewCaseMapLocale is CaseMap::Locale::Locale (case_map.cc:214-236 @
// feb46ee8).
func NewCaseMapLocale(locale string) CaseMapLocale {
	switch {
	case localeIDMatchesLang(locale, "tr"), localeIDMatchesLang(locale, "az"):
		return CaseMapLocale{caseLocaleTurkish}
	case localeIDMatchesLang(locale, "el"):
		return CaseMapLocale{caseLocaleGreek}
	case localeIDMatchesLang(locale, "lt"):
		return CaseMapLocale{caseLocaleLithuanian}
	case localeIDMatchesLang(locale, "nl"):
		return CaseMapLocale{caseLocaleDutch}
	}
	return CaseMapLocale{caseLocaleRoot}
}

// CaseMap is Blink's CaseMap (platform/wtf/text/case_map.cc @ feb46ee8;
// case_map.cc @ a9f50e52): the case mappings of a locale, as ICU's
// icu::CaseMap makes them. The offset map, if not nil, must be empty; it
// gets an entry for every piece whose length in bytes the mapping changed.
type CaseMap struct {
	locale CaseMapLocale
}

// NewCaseMap is CaseMap::CaseMap(const Locale&).
func NewCaseMap(locale CaseMapLocale) CaseMap { return CaseMap{locale} }

// ToLower is CaseMap::ToLower (case_map.cc:459-465 @ feb46ee8; :413 @ a9f50e52).
func (m CaseMap) ToLower(source string, offsetMap *TextOffsetMap) string {
	w := newCaseMapWriter(source, offsetMap)
	w.toLower(m.locale.caseLocale)
	return w.result()
}

// ToUpper is CaseMap::ToUpper (case_map.cc:467-473 @ feb46ee8; :421 @ a9f50e52).
func (m CaseMap) ToUpper(source string, offsetMap *TextOffsetMap) string {
	w := newCaseMapWriter(source, offsetMap)
	if m.locale.caseLocale == caseLocaleGreek {
		w.greekToUpper()
	} else {
		w.toUpper(m.locale.caseLocale)
	}
	return w.result()
}

// ShouldUseLetterSentinel is ShouldUseLetterSentinel (case_map.cc:88-99 @
// feb46ee8): whether a text that follows previousCharacter goes on with the
// word that character is in. It is all that ToTitle asks of the character.
func ShouldUseLetterSentinel(previousCharacter rune) bool {
	if previousCharacter <= 0xffff {
		return isAlpha(previousCharacter)
	}
	return inRanges(supplementaryALetterRanges, previousCharacter)
}

// letterSentinel stands for the character before a text that goes on with
// a word: a letter that is in title case already.
const letterSentinel = "A"

// ToTitle is CaseMap::ToTitle(const String&, TextOffsetMap*, UChar32)
// (case_map.cc:487-494 @ feb46ee8) with the kTitle arm of CaseConvert
// (case_map.cc:134-180 @ feb46ee8; :99-134 @ a9f50e52): the first letter of every word of source
// in title case and the rest as it is. previousCharacter is the character
// before source; after a letter, source starts inside a word.
func (m CaseMap) ToTitle(source string, offsetMap *TextOffsetMap, previousCharacter rune) string {
	// The sentinel is before the text for the mapping and is not in the
	// result or in the map (DecreaseFirstEditLength, case_map.cc:46-66 @
	// feb46ee8).
	sentinel := ""
	if ShouldUseLetterSentinel(previousCharacter) {
		sentinel = letterSentinel
	}
	w := newCaseMapWriter(sentinel+source, offsetMap)
	w.skip = len(sentinel)
	w.toTitle(m.locale.caseLocale)
	if !w.changed() {
		return source
	}
	return w.result()[len(sentinel):]
}
