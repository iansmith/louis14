package text

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"
)

// Blink's HyphenationTest.MapLocale (platform/text/hyphenation_test.cc:124-149
// @ feb46ee808abee961e9321277b70b55697d3f8ad) and the rest of the fallback map
// (hyphenation/hyphenation_minikin.cc:198-266 @ feb46ee8).
func TestMapHyphenationLocale(t *testing.T) {
	for locale, want := range map[string]string{
		"de-de": "de-1996", "de-de-xyz": "de-1996", "de-li": "de-1996",
		"de-li-1901": "de-ch-1901", "en": "en-us", "en-gu": "en-us",
		"en-gu-xyz": "en-us", "en-xyz": "en-gb", "en-xyz-xyz": "en-gb",
		"fr-ca": "fr", "fr-fr": "fr", "fr-fr-xyz": "fr", "mn-xyz": "mn-cyrl",
		"und-deva-xyz": "hi", "en-us": "en-us", "fr": "fr",

		"EN": "en-us", "En-Us": "en-us", "de-DE": "de-1996", "EN-GB": "en-gb",
		"en-as": "en-us", "en-mh": "en-us", "en-mp": "en-us", "en-pr": "en-us",
		"en-um": "en-us", "en-vi": "en-us", "en-au": "en-gb",
		"de": "de-1996", "de-1901": "de-1901", "de-1996": "de-1996",
		"de-ch-1901": "de-ch-1901", "no": "nb", "mn": "mn-cyrl",
		"am": "und-ethi", "byn": "und-ethi", "gez": "und-ethi",
		"ti": "und-ethi", "wal": "und-ethi", "und-ethi": "und-ethi",
		"und-beng": "bn", "und-gujr": "gu", "und-guru": "pa",
		"und-knda": "kn", "und-mlym": "ml", "und-orya": "or",
		"und-taml": "ta", "und-telu": "te",
		"mul-ethi": "mul", "": "", "en_us": "en_us", "-x": "-x",
	} {
		if got := mapHyphenationLocale(locale); got != want {
			t.Errorf("mapHyphenationLocale(%q) = %q, want %q", locale, got, want)
		}
	}
}

// Blink's HyphenationTest.WordToHyphenate (hyphenation_test.cc:196-204 @
// feb46ee8), with the leading characters counted in bytes.
func TestWordToHyphenate(t *testing.T) {
	for _, c := range []struct {
		text, word string
		leading    int
	}{
		{"word", "word", 0},
		{" word", "word", 1},
		{"  word", "word", 2},
		{"  word..", "word", 2},
		{" ( word. ).", "word", 3},
		{" ( \u3042. ).", "\u3042", 3},
		{" ( \U00020B9F. ).", "\U00020B9F", 3},
		{"\u201Cword\u201D", "word", 3},
		{"\t\n\u00A0word\u3000\t", "word", 4},
		// A hyphen is punctuation behind the word, but is neither OP nor QU.
		{"-word-", "-word", 0},
		// The full stop is not skipped from the front, but is from the back.
		{" ((. ", "", 3},
		{"", "", 0},
	} {
		word, leading := wordToHyphenate(c.text)
		if word != c.word || leading != c.leading {
			t.Errorf("wordToHyphenate(%q) = %q, %d, want %q, %d", c.text, word, leading, c.word, c.leading)
		}
	}
}

func TestHyphenationDictionariesLoad(t *testing.T) {
	dictionaries := hyphenationDictionaries()
	// The files of third_party/hyphenation-patterns/hyb @ feb46ee8.
	if len(dictionaries) != 52 {
		t.Fatalf("%d dictionaries, want 52", len(dictionaries))
	}
	// Reftests lay pages out in parallel: the first uses of a dictionary may
	// come at once, and it is still read once.
	var wg sync.WaitGroup
	for locale, load := range dictionaries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			first := make(chan *hyphenator)
			go func() { first <- load() }()
			second := load()
			if got := <-first; got == nil || got != second {
				t.Errorf("dictionary %q: two loads give %p and %p", locale, got, second)
			}
		}()
	}
	wg.Wait()
}

// A damaged file gives no dictionary, or a dictionary that hyphenates something
// else; it never panics.
func TestDamagedHyphenationDictionary(t *testing.T) {
	// en-us has a version 0 alphabet, de-1996 a version 1 alphabet.
	for locale, word := range map[string]string{"en-us": "implementation", "de-1996": "Donaudampfschifffahrt"} {
		data, err := os.ReadFile(filepath.Join(hyphenationPatternFiles, "hyph-"+locale+".hyb"))
		if err != nil {
			t.Fatal(err)
		}
		units := utf16.Encode([]rune(word))
		use := func(damaged []byte) {
			if h := loadHyphenator(damaged); h != nil {
				h.hyphenate(units)
			}
		}
		if loadHyphenator(data) == nil {
			t.Fatalf("%s does not load", locale)
		}
		for n := 0; n < len(data); n += 97 {
			if loadHyphenator(data[:n]) != nil {
				t.Errorf("%s loads when truncated to %d bytes", locale, n)
			}
		}
		damaged := slices.Clone(data)
		// Every byte of the header and the start of each table, then a
		// sample of the rest.
		for i := 0; i < len(data); i++ {
			if i >= 4096 && i%37 != 0 {
				continue
			}
			for _, b := range []byte{0x00, 0xff, data[i] ^ 0x40} {
				if b != data[i] {
					damaged[i] = b
					use(damaged)
				}
			}
			damaged[i] = data[i]
		}
	}
}

// Hyphenator::hyphenate uses soft hyphens alone for a word shorter than 5 or
// longer than 62 UTF-16 units, or with a character outside the alphabet
// (hyphenation/hyphenator_aosp.cc:127-155 @ feb46ee8).
func TestHyphenationWithoutPatterns(t *testing.T) {
	for _, c := range []struct {
		locale, word string
		want         []int
	}{
		{"en-us", "exam\u00ADple", []int{6}},
		{"de-1996", "Donau\u00ADdampf", []int{7}},
		{"en-us", "B\u00E4chlein", nil},
		// A character of two UTF-16 units before the soft hyphen.
		{"en-us", "\U0001D51Ebc\u00ADde", []int{8}},
		{"en-us", strings.Repeat("example", 9), nil},
		{"en-us", strings.Repeat("example", 8) + "\u00ADexamp", []int{58}},
	} {
		h := hyphenationOf(t, c.locale)
		if got := h.HyphenLocations(c.word); !slices.Equal(got, c.want) {
			t.Errorf("%s HyphenLocations(%q) = %v, want %v", c.locale, c.word, got, c.want)
		}
	}
	// 62 units are still looked up.
	if got := hyphenationOf(t, "en-us").HyphenLocations(strings.Repeat("example", 8) + "exampl"); len(got) == 0 {
		t.Error("a word of 62 characters is not hyphenated")
	}
}
