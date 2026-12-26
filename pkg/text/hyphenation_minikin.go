package text

// Portions of this file, the hyphenator, are ported from hyphenator_aosp.cc,
// which is Copyright (C) 2015 The Android Open Source Project, licensed under
// the Apache License, Version 2.0 (the "License"); you may not use them except
// in compliance with the License. You may obtain a copy of the License at
// http://www.apache.org/licenses/LICENSE-2.0. Unless required by applicable law
// or agreed to in writing, software distributed under the License is
// distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY
// KIND, either express or implied. See the License for the specific language
// governing permissions and limitations under the License.

// The dictionaries are Chromium's third_party/hyphenation-patterns @
// feb46ee808abee961e9321277b70b55697d3f8ad, unchanged: the files of its hyb/
// directory, with its LICENSE and README.chromium.
//
// A file:line below is of platform/text/hyphenation/, at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and at
// feb46ee808abee961e9321277b70b55697d3f8ad; hyphenator_aosp.cc and .h have the
// same lines at both.

import (
	"embed"
	"encoding/binary"
	"path"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
)

const hyphenationPatternFiles = "hyphenation-patterns/hyb"

//go:embed hyphenation-patterns/hyb/*.hyb
var hyphenationPatterns embed.FS

// hyphenationDictionaries returns a loader for each dictionary, by its locale.
// A loader reads its file the first time it is called, and returns nil if the
// file is damaged.
var hyphenationDictionaries = sync.OnceValue(func() map[string]func() *hyphenator {
	files, err := hyphenationPatterns.ReadDir(hyphenationPatternFiles)
	if err != nil {
		panic("text: no hyphenation patterns: " + err.Error())
	}
	dictionaries := make(map[string]func() *hyphenator, len(files))
	for _, file := range files {
		name := file.Name()
		locale := strings.TrimSuffix(strings.TrimPrefix(name, "hyph-"), ".hyb")
		dictionaries[locale] = sync.OnceValue(func() *hyphenator {
			// An embedded file that was listed can be read, and no data
			// would give no dictionary.
			data, _ := hyphenationPatterns.ReadFile(path.Join(hyphenationPatternFiles, name))
			return loadHyphenator(data)
		})
	}
	return dictionaries
})

// hyphenatorLocaleData is the locale whose dictionary serves a locale, and,
// where it differs, the one that serves it when it has no further subtags.
type hyphenatorLocaleData struct {
	locale              string
	localeForExactMatch string
}

// hyphenationLocaleFallback is CreateLocaleFallbackMap
// (hyphenation_minikin.cc:197 @ a9f50e52; :198 @ feb46ee8), with the keys in
// lower case.
var hyphenationLocaleFallback = map[string]hyphenatorLocaleData{
	// English locales that fall back to en-US.
	"en-as": {locale: "en-us"},
	"en-gu": {locale: "en-us"},
	"en-mh": {locale: "en-us"},
	"en-mp": {locale: "en-us"},
	"en-pr": {locale: "en-us"},
	"en-um": {locale: "en-us"},
	"en-vi": {locale: "en-us"},
	// All other English locales are en-GB's, except "en" itself.
	"en": {locale: "en-gb", localeForExactMatch: "en-us"},
	// German is assumed to use the 1996 orthography, and Liechtenstein the
	// Swiss rules for the 1901 one.
	"de":         {locale: "de-1996"},
	"de-li-1901": {locale: "de-ch-1901"},
	// Norwegian is very probably Bokmål.
	"no": {locale: "nb"},
	"mn": {locale: "mn-cyrl"},
	// Languages likely to be written in Ethiopic.
	"am":  {locale: "und-ethi"},
	"byn": {locale: "und-ethi"},
	"gez": {locale: "und-ethi"},
	"ti":  {locale: "und-ethi"},
	"wal": {locale: "und-ethi"},
	// The Indic patterns are by script rather than by language.
	"und-beng": {locale: "bn"},
	"und-deva": {locale: "hi"},
	"und-gujr": {locale: "gu"},
	"und-guru": {locale: "pa"},
	"und-knda": {locale: "kn"},
	"und-mlym": {locale: "ml"},
	"und-orya": {locale: "or"},
	"und-taml": {locale: "ta"},
	"und-telu": {locale: "te"},
	// Locales with dictionaries that must not fall back.
	"de-1901":    {locale: "de-1901"},
	"de-1996":    {locale: "de-1996"},
	"de-ch-1901": {locale: "de-ch-1901"},
	"en-gb":      {locale: "en-gb"},
	"en-us":      {locale: "en-us"},
	"mn-cyrl":    {locale: "mn-cyrl"},
	"und-ethi":   {locale: "und-ethi"},
}

// mapHyphenationLocale returns, in lower case, the locale whose dictionary
// serves locale: subtags are dropped from the end until the locale is in the
// fallback map or one subtag is left. It is HyphenationMinikin::MapLocale
// (hyphenation_minikin.cc:268 @ a9f50e52; :269 @ feb46ee8).
func mapHyphenationLocale(locale string) string {
	locale = strings.ToLower(locale)
	for mapped := locale; ; {
		if data, ok := hyphenationLocaleFallback[mapped]; ok {
			if data.localeForExactMatch != "" && mapped == locale {
				return data.localeForExactMatch
			}
			return data.locale
		}
		lastHyphen := strings.LastIndexByte(mapped, '-')
		if lastHyphen <= 0 {
			return mapped
		}
		mapped = mapped[:lastHyphen]
	}
}

// shouldSkipLeadingChar is ShouldSkipLeadingChar (hyphenation_minikin.cc:29):
// spaces, and opening punctuation and quotation marks by line breaking class.
func shouldSkipLeadingChar(c rune) bool {
	if TreatAsSpace(c) {
		return true
	}
	class := lineBreakClassOf(c)
	return class == lineBreakOP || class == lineBreakQU
}

// shouldSkipTrailingChar is ShouldSkipTrailingChar
// (hyphenation_minikin.cc:40 @ a9f50e52; :41 @ feb46ee8): spaces, punctuation
// and control characters.
func shouldSkipTrailingChar(c rune) bool {
	return unicode.In(c, unicode.Zs, unicode.P, unicode.Cc)
}

// wordToHyphenate returns the word within text, and the number of bytes of
// text before it. It is HyphenationMinikin::WordToHyphenate
// (hyphenation_minikin.cc:84 @ a9f50e52; :85 @ feb46ee8).
func wordToHyphenate(text string) (word string, leading int) {
	trimmed := strings.TrimLeftFunc(text, shouldSkipLeadingChar)
	return strings.TrimRightFunc(trimmed, shouldSkipTrailingChar), len(text) - len(trimmed)
}

// The limits of the patterns themselves (hyphenator_aosp.h:75-81), in UTF-16
// units. They apply whatever the limits of a style are.
const (
	hyphenatorMinPrefix = 2
	hyphenatorMinSuffix = 3
	// maxHyphenatedSize is of a word with its start and stop codes.
	maxHyphenatedSize = 64
)

const hybMagic = 0x62ad7968

// hybWords is a run of the little-endian 32-bit words of a .hyb file.
type hybWords []byte

func (w hybWords) len() int        { return len(w) / 4 }
func (w hybWords) at(i int) uint32 { return binary.LittleEndian.Uint32(w[4*i:]) }

// hyphenator is android::Hyphenator over one .hyb file. Its tables are views
// of the file, and nothing changes them.
type hyphenator struct {
	// A version 0 alphabet has the code of each character from minCodepoint
	// on, 0 for one that is not in it. A version 1 alphabet has a sorted
	// entry, character<<11 | code, for each character that is.
	alphabetVersion uint32
	minCodepoint    uint32
	codes           []byte
	entries         hybWords

	charMask, linkShift, linkMask, patternShift uint32
	trie                                        hybWords
	patterns                                    hybWords
	// patternBytes is where the offsets of the pattern entries count from.
	patternBytes []byte
}

// loadHyphenator reads the header of a .hyb file, and returns nil unless every
// offset and index the hyphenator can follow is inside the file. Blink trusts
// the file (hyphenator_aosp.cc:121).
func loadHyphenator(data []byte) *hyphenator {
	// bytesAt returns n bytes of the file from offset, or false if the file
	// ends before them.
	bytesAt := func(offset, n uint64) ([]byte, bool) {
		if offset > uint64(len(data)) || n > uint64(len(data))-offset {
			return nil, false
		}
		return data[offset : offset+n], true
	}
	wordsAt := func(offset, n uint64) (hybWords, bool) {
		b, ok := bytesAt(offset, 4*n)
		return b, ok
	}

	// magic, version, alphabet_offset, trie_offset, pattern_offset, file_size.
	header, ok := wordsAt(0, 6)
	if !ok || header.at(0) != hybMagic || uint64(header.at(5)) != uint64(len(data)) {
		return nil
	}
	alphabetOffset, trieOffset, patternOffset := uint64(header.at(2)), uint64(header.at(3)), uint64(header.at(4))

	h := &hyphenator{}
	var maxCode uint32
	// version, then min_codepoint and max_codepoint, or n_entries.
	alphabet, ok := wordsAt(alphabetOffset, 2)
	if !ok {
		return nil
	}
	switch h.alphabetVersion = alphabet.at(0); h.alphabetVersion {
	case 0:
		limit, ok := wordsAt(alphabetOffset+8, 1)
		if !ok || limit.at(0) < alphabet.at(1) {
			return nil
		}
		h.minCodepoint = alphabet.at(1)
		if h.codes, ok = bytesAt(alphabetOffset+12, uint64(limit.at(0)-h.minCodepoint)); !ok {
			return nil
		}
		if len(h.codes) > 0 {
			maxCode = uint32(slices.Max(h.codes))
		}
	case 1:
		if h.entries, ok = wordsAt(alphabetOffset+8, uint64(alphabet.at(1))); !ok {
			return nil
		}
		for i := range h.entries.len() {
			if i > 0 && h.entries.at(i) < h.entries.at(i-1) {
				return nil
			}
			maxCode = max(maxCode, h.entries.at(i)&0x7ff)
		}
	default:
		return nil
	}

	// version, char_mask, link_shift, link_mask, pattern_shift, n_entries.
	trie, ok := wordsAt(trieOffset, 6)
	if !ok {
		return nil
	}
	h.charMask, h.linkShift, h.linkMask, h.patternShift = trie.at(1), trie.at(2), trie.at(3), trie.at(4)
	if h.trie, ok = wordsAt(trieOffset+24, uint64(trie.at(5))); !ok {
		return nil
	}

	// version, n_entries, pattern_offset, pattern_size.
	pattern, ok := wordsAt(patternOffset, 4)
	if !ok {
		return nil
	}
	if h.patterns, ok = wordsAt(patternOffset+16, uint64(pattern.at(1))); !ok {
		return nil
	}
	bytesOffset := patternOffset + uint64(pattern.at(2))
	if bytesOffset > uint64(len(data)) {
		return nil
	}
	h.patternBytes = data[bytesOffset:]

	// A lookup starts at node 0 and adds a code to a node's index, and the
	// node it goes on to is a link of the entry found there.
	if uint64(maxCode) >= uint64(h.trie.len()) {
		return nil
	}
	for i := range h.trie.len() {
		entry := h.trie.at(i)
		if uint64((entry&h.linkMask)>>h.linkShift)+uint64(maxCode) >= uint64(h.trie.len()) {
			return nil
		}
		if index := entry >> h.patternShift; index != 0 && uint64(index) >= uint64(h.patterns.len()) {
			return nil
		}
	}
	for i := range h.patterns.len() {
		length, _, offset := hybPattern(h.patterns.at(i))
		if offset+length > len(h.patternBytes) {
			return nil
		}
	}
	return h
}

// hybPattern unpacks a pattern entry: the number of its values, the number of
// zeros after them, and where they are (hyphenator_aosp.cc, struct Pattern).
func hybPattern(entry uint32) (length, shift, offset int) {
	return int(entry >> 26), int(entry>>20) & 0x3f, int(entry & 0xfffff)
}

// hyphenate returns, for each UTF-16 unit of word, 1 if the word may be
// hyphenated before it and 0 if not (hyphenator_aosp.cc:127). The patterns
// decide for a word they can read, and its soft hyphens otherwise.
func (h *hyphenator) hyphenate(word []uint16) []uint8 {
	result := make([]uint8, len(word))
	paddedLen := len(word) + 2
	if len(word) >= hyphenatorMinPrefix+hyphenatorMinSuffix && paddedLen <= maxHyphenatedSize {
		var codes [maxHyphenatedSize]uint16
		if h.alphabetLookup(codes[:paddedLen], word) {
			h.hyphenateFromCodes(result, codes[:paddedLen])
			return result
		}
	}
	hyphenateSoft(result, word)
	return result
}

// hyphenateSoft allows a hyphen after each soft hyphen of word
// (hyphenator_aosp.cc:149).
func hyphenateSoft(result []uint8, word []uint16) {
	for i := 1; i < len(result); i++ {
		if word[i-1] == SoftHyphen {
			result[i] = 1
		}
	}
}

// alphabetLookup writes the codes of word between a 0 for its start and one
// for its end, or returns false if a unit of it is not in the alphabet
// (hyphenator_aosp.cc:157). codes is two longer than word and all zeros.
func (h *hyphenator) alphabetLookup(codes, word []uint16) bool {
	for i, c := range word {
		var code uint16
		if h.alphabetVersion == 0 {
			index := int64(c) - int64(h.minCodepoint)
			if index < 0 || index >= int64(len(h.codes)) || h.codes[index] == 0 {
				return false
			}
			code = uint16(h.codes[index])
		} else {
			n := h.entries.len()
			found := sort.Search(n, func(j int) bool { return h.entries.at(j) >= uint32(c)<<11 })
			if found == n || h.entries.at(found)>>11 != uint32(c) {
				return false
			}
			code = uint16(h.entries.at(found) & 0x7ff)
		}
		codes[i+1] = code
	}
	return true
}

// hyphenateFromCodes matches the patterns against every substring of the word,
// keeps the highest value each gives a position, and allows a hyphen where
// that is odd (hyphenator_aosp.cc:217).
func (h *hyphenator) hyphenateFromCodes(result []uint8, codes []uint16) {
	maxOffset := len(codes) - hyphenatorMinSuffix - 1
	for i := 0; i < len(codes)-1; i++ {
		node := uint32(0) // index into the trie
		for j := i; j < len(codes); j++ {
			c := uint32(codes[j])
			entry := h.trie.at(int(node + c))
			if entry&h.charMask != c {
				break
			}
			node = (entry & h.linkMask) >> h.linkShift
			index := h.trie.at(int(node)) >> h.patternShift
			if index == 0 {
				continue
			}
			length, shift, start := hybPattern(h.patterns.at(int(index)))
			values := h.patternBytes[start : start+length]
			// offset is where the first value lines up in result.
			offset := j + 1 - (length + shift)
			for k := max(hyphenatorMinPrefix-offset, 0); k < min(length, maxOffset-offset); k++ {
				result[offset+k] = max(result[offset+k], values[k])
			}
		}
	}
	for i := hyphenatorMinPrefix; i < maxOffset; i++ {
		result[i] &= 1
	}
}
