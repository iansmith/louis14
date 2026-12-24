package wtf

import (
	"slices"
	"testing"
)

// caseMapTestData is case_map_test_data (platform/wtf/text/
// case_map_test.cc:34-94 @ feb46ee808abee961e9321277b70b55697d3f8ad). The
// maps are in this package's unit, bytes of UTF-8; where Blink's UTF-16 map
// differs it is in the comment.
var caseMapTestData = []struct {
	source, locale                              string
	lowerExpected, upperExpected, titleExpected string
	lowerMap, upperMap, titleMap                []TextOffsetMapEntry
}{
	{source: "", locale: ""},
	// Non-letters.
	{source: "123", lowerExpected: "123", upperExpected: "123", titleExpected: "123"},
	// ASCII lower/uppercases.
	{source: "xyz", lowerExpected: "xyz", upperExpected: "XYZ", titleExpected: "Xyz"},
	{source: "XYZ", lowerExpected: "xyz", upperExpected: "XYZ", titleExpected: "XYZ"},
	{source: "Xyz", lowerExpected: "xyz", upperExpected: "XYZ", titleExpected: "Xyz"},
	{source: "xYz", lowerExpected: "xyz", upperExpected: "XYZ", titleExpected: "XYz"},
	// No break space character.
	{source: "abc\u00a0def", lowerExpected: "abc\u00a0def", upperExpected: "ABC\u00a0DEF", titleExpected: "Abc\u00a0Def"},
	// German eszett. Blink: upper and title {1, 2}; U+00DF, "SS" and "Ss"
	// are all two bytes.
	{source: "\u00df", lowerExpected: "\u00df", upperExpected: "SS", titleExpected: "Ss"},
	{source: "\u00dfz", lowerExpected: "\u00dfz", upperExpected: "SSZ", titleExpected: "Ssz"},
	// Blink: upper {2, 3}.
	{source: "x\u00df", lowerExpected: "x\u00df", upperExpected: "XSS", titleExpected: "X\u00df"},
	{source: "x\u00dfz", lowerExpected: "x\u00dfz", upperExpected: "XSSZ", titleExpected: "X\u00dfz"},
	// Turkish/Azeri. Blink: no map; U+0130 is two bytes and "i" one.
	{source: "\u0130", locale: "tr", lowerExpected: "i", upperExpected: "\u0130", titleExpected: "\u0130",
		lowerMap: entries([2]int{2, 1})},
	// Turkish/Azeri. Lowercasing can make the string shorter. Blink: {2, 1}.
	{source: "I\u0307", locale: "tr", lowerExpected: "i", upperExpected: "I\u0307", titleExpected: "I\u0307",
		lowerMap: entries([2]int{3, 1})},
	// Lithuanian. Uppercasing can make the string shorter. Blink: {2, 1},
	// {2, 1}, {3, 2}, {3, 2}.
	{source: "i\u0307", locale: "lt", lowerExpected: "i\u0307", upperExpected: "I", titleExpected: "I\u0307",
		upperMap: entries([2]int{3, 1})},
	{source: "i\u0307z", locale: "lt", lowerExpected: "i\u0307z", upperExpected: "IZ", titleExpected: "I\u0307z",
		upperMap: entries([2]int{3, 1})},
	{source: "xi\u0307", locale: "lt", lowerExpected: "xi\u0307", upperExpected: "XI", titleExpected: "Xi\u0307",
		upperMap: entries([2]int{4, 2})},
	{source: "xi\u0307z", locale: "lt", lowerExpected: "xi\u0307z", upperExpected: "XIZ", titleExpected: "Xi\u0307z",
		upperMap: entries([2]int{4, 2})},
	// Lithuanian. Lowercasing can make the string longer. Blink: {1, 3}.
	{source: "\u00cc", locale: "lt", lowerExpected: "i\u0307\u0300", upperExpected: "\u00cc", titleExpected: "\u00cc",
		lowerMap: entries([2]int{2, 5})},
	// Dutch.
	{source: "ij", locale: "nl", lowerExpected: "ij", upperExpected: "IJ", titleExpected: "IJ"},
	{source: "ijsland", locale: "nl", lowerExpected: "ijsland", upperExpected: "IJSLAND", titleExpected: "IJsland"},
	{source: "aij", locale: "nl", lowerExpected: "aij", upperExpected: "AIJ", titleExpected: "Aij"},
	// Mix of longer ones and shorter ones. Blink: upper {1, 2}, {3, 3};
	// title {1, 2}.
	{source: "\u00dfi\u0307", locale: "lt", lowerExpected: "\u00dfi\u0307", upperExpected: "SSI", titleExpected: "Ssi\u0307",
		upperMap: entries([2]int{5, 3})},
	// Blink: upper {1, 2}, {4, 4}; title {1, 2}.
	{source: "\u00dfyi\u0307z", locale: "lt", lowerExpected: "\u00dfyi\u0307z", upperExpected: "SSYIZ", titleExpected: "Ssyi\u0307z",
		upperMap: entries([2]int{6, 4})},
	// Blink: upper {2, 1}, {3, 3}.
	{source: "i\u0307\u00df", locale: "lt", lowerExpected: "i\u0307\u00df", upperExpected: "ISS", titleExpected: "I\u0307\u00df",
		upperMap: entries([2]int{3, 1})},
	// Ligatures (not in Blink's table). U+FB01 is three bytes; U+0149 two
	// and U+02BC "N" three; U+01C6 has a title case of its own, U+01C5.
	{source: "\ufb01n", lowerExpected: "\ufb01n", upperExpected: "FIN", titleExpected: "Fin",
		upperMap: entries([2]int{3, 2}), titleMap: entries([2]int{3, 2})},
	{source: "\u0149", lowerExpected: "\u0149", upperExpected: "\u02bcN", titleExpected: "\u02bcN",
		upperMap: entries([2]int{2, 3}), titleMap: entries([2]int{2, 3})},
	{source: "\u01c6a", lowerExpected: "\u01c6a", upperExpected: "\u01c4A", titleExpected: "\u01c5a"},
	// Supplementary-plane letters: Deseret U+10428 and U+10400.
	{source: "\U00010428\U00010428 \U00010400", lowerExpected: "\U00010428\U00010428 \U00010428",
		upperExpected: "\U00010400\U00010400 \U00010400", titleExpected: "\U00010400\U00010428 \U00010400"},
	// Greek: the final sigma, and the accents that uppercasing in Greek
	// drops (U+03AC is two bytes, so no map).
	{source: "\u039f\u0394\u039f\u03a3", locale: "el", lowerExpected: "\u03bf\u03b4\u03bf\u03c2",
		upperExpected: "\u039f\u0394\u039f\u03a3", titleExpected: "\u039f\u0394\u039f\u03a3"},
	{source: "\u03ac\u03bd", locale: "el", lowerExpected: "\u03ac\u03bd", upperExpected: "\u0391\u039d", titleExpected: "\u0386\u03bd"},
	// css/css-text/text-transform/text-transform-upperlower-106.html: the
	// tonos goes and the dialytika stays. Blink: upper {3, 2}.
	{source: "\u0399\u0308\u0301\u03a1", locale: "el", lowerExpected: "\u03b9\u0308\u0301\u03c1",
		upperExpected: "\u0399\u0308\u03a1", titleExpected: "\u0399\u0308\u0301\u03a1",
		upperMap: entries([2]int{6, 4})},
	// Punctuation and digits: a full stop and a colon end a word in ICU's
	// root word rules; an apostrophe between letters and a digit before a
	// letter do not.
	{source: "a.b a:b a'b 1a a1b", lowerExpected: "a.b a:b a'b 1a a1b", upperExpected: "A.B A:B A'B 1A A1B",
		titleExpected: "A.B A:B A'b 1a A1b"},
	// Titlecasing starts at the first letter, number or symbol of a word.
	{source: "(abc) \u00a1def", lowerExpected: "(abc) \u00a1def", upperExpected: "(ABC) \u00a1DEF", titleExpected: "(Abc) \u00a1Def"},
}

func checkCaseMap(t *testing.T, what, source, locale, got, want string, gotMap *TextOffsetMap, wantMap []TextOffsetMapEntry) {
	t.Helper()
	if got != want {
		t.Errorf("%s(%q, locale %q) = %q, want %q", what, source, locale, got, want)
	}
	if !slices.Equal(gotMap.Entries(), wantMap) {
		t.Errorf("%s(%q, locale %q) map = %v, want %v", what, source, locale, gotMap.Entries(), wantMap)
	}
}

// TestCaseMap is CaseMapTest.ToLower / ToUpper / ToTitle
// (case_map_test.cc:124-152 @ the same SHA).
func TestCaseMap(t *testing.T) {
	for _, data := range caseMapTestData {
		caseMap := NewCaseMap(NewCaseMapLocale(data.locale))
		var lowerMap, upperMap, titleMap TextOffsetMap
		lower := caseMap.ToLower(data.source, &lowerMap)
		checkCaseMap(t, "ToLower", data.source, data.locale, lower, data.lowerExpected, &lowerMap, data.lowerMap)
		upper := caseMap.ToUpper(data.source, &upperMap)
		checkCaseMap(t, "ToUpper", data.source, data.locale, upper, data.upperExpected, &upperMap, data.upperMap)
		title := caseMap.ToTitle(data.source, &titleMap, ' ')
		checkCaseMap(t, "ToTitle", data.source, data.locale, title, data.titleExpected, &titleMap, data.titleMap)
		// Without a map (CaseMapTest.To*WithoutOffset, :100-122).
		if got := caseMap.ToUpper(data.source, nil); got != data.upperExpected {
			t.Errorf("ToUpper(%q) without a map = %q, want %q", data.source, got, data.upperExpected)
		}
	}
}

const (
	turkicInput     = "isI\u0130 \u0131s\u0130I"
	greekInput      = "\u039f\u0394\u038c\u03a3 \u039f\u03b4\u03cc\u03c2 \u03a3\u03bf \u03a3\u039f o\u03a3 \u039f\u03a3 \u03c3 \u1f15\u03be"
	lithuanianInput = "I \u00cf J J\u0308 \u012e \u012e\u0308 \u00cc \u00cd \u0128 xi\u0307\u0308 xj\u0307\u0308 x\u012f\u0307\u0308 " +
		"xi\u0307\u0300 xi\u0307\u0301 xi\u0307\u0303 XI X\u00cf XJ XJ\u0308 X\u012e X\u012e\u0308"
)

var (
	turkicLocales        = []string{"tr", "tr-TR", "tr_TR", "tr@foo=bar", "tr-US", "TR", "tr-tr", "tR", "az", "az-AZ", "az_AZ", "az@foo=bar", "az-US", "Az", "AZ-AZ"}
	nonTurkicLocales     = []string{"en", "en-US", "en_US", "en@foo=bar", "EN", "En", "ja", "el", "fil", "fi", "lt"}
	greekLocales         = []string{"el", "el-GR", "el_GR", "el@foo=bar", "el-US", "EL", "el-gr", "eL"}
	nonGreekLocales      = []string{"en", "en-US", "en_US", "en@foo=bar", "EN", "En", "ja", "tr", "az", "fil", "fi", "lt"}
	lithuanianLocales    = []string{"lt", "lt-LT", "lt_LT", "lt@foo=bar", "lt-US", "LT", "lt-lt", "lT"}
	nonLithuanianLocales = []string{"en", "en-US", "en_US", "en@foo=bar", "EN", "En", "ja", "fil", "fi", "el"}
)

type caseFoldingTestData struct {
	description, source string
	locales             []string
	expected            string
}

func checkLocales(t *testing.T, what string, tests []caseFoldingTestData, convert func(CaseMap, string) string) {
	t.Helper()
	for _, tt := range tests {
		for _, locale := range tt.locales {
			if got := convert(NewCaseMap(NewCaseMapLocale(locale)), tt.source); got != tt.expected {
				t.Errorf("%s, %s; locale=%s:\n got %q\nwant %q", what, tt.description, locale, got, tt.expected)
			}
		}
	}
}

// TestCaseMap_ToUpperLocale is CaseMapTest.ToUpperLocale
// (case_map_test.cc:232-296 @ the same SHA).
func TestCaseMap_ToUpperLocale(t *testing.T) {
	checkLocales(t, "ToUpper", []caseFoldingTestData{
		{"Turkic input", turkicInput, turkicLocales, "\u0130SI\u0130 IS\u0130I"},
		{"Turkic input", turkicInput, nonTurkicLocales, "ISI\u0130 IS\u0130I"},
		{"Greek input", greekInput, greekLocales,
			"\u039f\u0394\u039f\u03a3 \u039f\u0394\u039f\u03a3 \u03a3\u039f \u03a3\u039f O\u03a3 \u039f\u03a3 \u03a3 \u0395\u039e"},
		{"Greek input", greekInput, nonGreekLocales,
			"\u039f\u0394\u038c\u03a3 \u039f\u0394\u038c\u03a3 \u03a3\u039f \u03a3\u039f O\u03a3 \u039f\u03a3 \u03a3 \u1f1d\u039e"},
		{"Lithuanian input", lithuanianInput, lithuanianLocales,
			"I \u00cf J J\u0308 \u012e \u012e\u0308 \u00cc \u00cd \u0128 XI\u0308 XJ\u0308 X\u012e\u0308 XI\u0300 XI\u0301 XI\u0303 XI X\u00cf XJ XJ\u0308 X\u012e X\u012e\u0308"},
		{"Lithuanian input", lithuanianInput, nonLithuanianLocales,
			"I \u00cf J J\u0308 \u012e \u012e\u0308 \u00cc \u00cd \u0128 XI\u0307\u0308 XJ\u0307\u0308 X\u012e\u0307\u0308 XI\u0307\u0300 XI\u0307\u0301 XI\u0307\u0303 XI X\u00cf XJ XJ\u0308 X\u012e X\u012e\u0308"},
	}, func(m CaseMap, s string) string { return m.ToUpper(s, nil) })
}

// TestCaseMap_ToLowerLocale is CaseMapTest.ToLowerLocale
// (case_map_test.cc:298-366 @ the same SHA).
func TestCaseMap_ToLowerLocale(t *testing.T) {
	const greekLower = "\u03bf\u03b4\u03cc\u03c2 \u03bf\u03b4\u03cc\u03c2 \u03c3\u03bf \u03c3\u03bf o\u03c2 \u03bf\u03c2 \u03c3 \u1f15\u03be"
	checkLocales(t, "ToLower", []caseFoldingTestData{
		{"Turkic input", turkicInput, turkicLocales, "is\u0131i \u0131si\u0131"},
		// U+0130 is lowercased to U+0069 followed by U+0307.
		{"Turkic input", turkicInput, nonTurkicLocales, "isii\u0307 \u0131si\u0307i"},
		{"Greek input", greekInput, greekLocales, greekLower},
		{"Greek input", greekInput, nonGreekLocales, greekLower},
		{"Lithuanian input", lithuanianInput, lithuanianLocales,
			"i \u00ef j j\u0307\u0308 \u012f \u012f\u0307\u0308 i\u0307\u0300 i\u0307\u0301 i\u0307\u0303 xi\u0307\u0308 xj\u0307\u0308 x\u012f\u0307\u0308 " +
				"xi\u0307\u0300 xi\u0307\u0301 xi\u0307\u0303 xi x\u00ef xj xj\u0307\u0308 x\u012f x\u012f\u0307\u0308"},
		{"Lithuanian input", lithuanianInput, nonLithuanianLocales,
			"i \u00ef j j\u0308 \u012f \u012f\u0308 \u00ec \u00ed \u0129 xi\u0307\u0308 xj\u0307\u0308 x\u012f\u0307\u0308 " +
				"xi\u0307\u0300 xi\u0307\u0301 xi\u0307\u0303 xi x\u00ef xj xj\u0308 x\u012f x\u012f\u0308"},
	}, func(m CaseMap, s string) string { return m.ToLower(s, nil) })
}

// TestCaseMap_ToTitleLocale is CaseMapTest.ToTitleLocale
// (case_map_test.cc:368-426 @ the same SHA).
func TestCaseMap_ToTitleLocale(t *testing.T) {
	const greekTitle = "\u039f\u0394\u038c\u03a3 \u039f\u03b4\u03cc\u03c2 \u03a3\u03bf \u03a3\u039f O\u03a3 \u039f\u03a3 \u03a3 \u1f1d\u03be"
	const lithuanianTitle = "I \u00cf J J\u0308 \u012e \u012e\u0308 \u00cc \u00cd \u0128 Xi\u0307\u0308 Xj\u0307\u0308 X\u012f\u0307\u0308 " +
		"Xi\u0307\u0300 Xi\u0307\u0301 Xi\u0307\u0303 XI X\u00cf XJ XJ\u0308 X\u012e X\u012e\u0308"
	checkLocales(t, "ToTitle", []caseFoldingTestData{
		{"Turkic input", turkicInput, turkicLocales, "\u0130sI\u0130 Is\u0130I"},
		{"Turkic input", turkicInput, nonTurkicLocales, "IsI\u0130 Is\u0130I"},
		{"Greek input", greekInput, greekLocales, greekTitle},
		{"Greek input", greekInput, nonGreekLocales, greekTitle},
		{"Lithuanian input", lithuanianInput, lithuanianLocales, lithuanianTitle},
		{"Lithuanian input", lithuanianInput, nonLithuanianLocales, lithuanianTitle},
	}, func(m CaseMap, s string) string { return m.ToTitle(s, nil, ' ') })
}

// TestCaseMap_ToTitleWithPreviousCharacter is
// CaseMapTest.ToTitleWithPreviousCharacter (case_map_test.cc:428-477 @ the
// same SHA).
func TestCaseMap_ToTitleWithPreviousCharacter(t *testing.T) {
	tests := []struct {
		locale, input string
		previous      rune
		want          string
	}{
		{"en", "bc def", 'a', "bc Def"},
		{"en", "bc", 'a', "bc"},
		{"en", "abc", '@', "Abc"},
		{"de", "\u00df", 'a', "\u00df"},
		{"de", "abc", '\u00df', "abc"},
		{"nl", "ja", 'i', "ja"},
		// U+10300 is a supplementary ALetter.
		{"en", "bc def", 0x10300, "bc Def"},
		// U+20000 is alphabetic but not an ALetter.
		{"en", "bc def", 0x20000, "Bc Def"},
		// U+4E00 is a BMP alphabetic ideograph.
		{"en", "bc def", 0x4e00, "bc Def"},
		// Not in Blink's test: a digit and a no-break space are no letters.
		{"en", "bc", '1', "Bc"},
		{"en", "bc", '\u00a0', "Bc"},
	}
	for _, tt := range tests {
		got := NewCaseMap(NewCaseMapLocale(tt.locale)).ToTitle(tt.input, nil, tt.previous)
		if got != tt.want {
			t.Errorf("ToTitle(%q, previous %U, locale %s) = %q, want %q", tt.input, tt.previous, tt.locale, got, tt.want)
		}
	}
}

// TestCaseMap_ToTitleWithPreviousCharacterMap: the letter put before the
// text to continue a word is not in the map (DecreaseFirstEditLength,
// case_map.cc:46-66 @ the same SHA).
func TestCaseMap_ToTitleWithPreviousCharacterMap(t *testing.T) {
	var offsetMap TextOffsetMap
	got := NewCaseMap(NewCaseMapLocale("")).ToTitle("b \ufb01n", &offsetMap, 'a')
	if got != "b Fin" {
		t.Errorf("title = %q, want %q", got, "b Fin")
	}
	// Blink: {3, 4}. U+FB01 is three bytes and "Fi" two.
	if want := entries([2]int{5, 4}); !slices.Equal(offsetMap.Entries(), want) {
		t.Errorf("map = %v, want %v", offsetMap.Entries(), want)
	}
}

// TestCaseMap_DutchIJ: ustrcase.cpp maybeTitleDutchIJ (ICU 78).
func TestCaseMap_DutchIJ(t *testing.T) {
	tests := []struct{ locale, input, want string }{
		{"nl", "ijssel", "IJssel"},
		{"nl", "IJssel", "IJssel"},
		{"nl", "Ijssel", "IJssel"},
		{"nl", "i\u0301j\u0301", "I\u0301J\u0301"},
		{"nl", "\u00edj\u0301", "\u00cdJ\u0301"},
		// Only one of the two has the acute: no IJ.
		{"nl", "i\u0301j", "I\u0301j"},
		// Another mark after the j: no IJ.
		{"nl", "ij\u0308", "Ij\u0308"},
		{"nl-BE", "ijs", "IJs"},
		{"en", "ijssel", "Ijssel"},
		{"", "ijssel", "Ijssel"},
	}
	for _, tt := range tests {
		got := NewCaseMap(NewCaseMapLocale(tt.locale)).ToTitle(tt.input, nil, ' ')
		if got != tt.want {
			t.Errorf("ToTitle(%q, locale %q) = %q, want %q", tt.input, tt.locale, got, tt.want)
		}
	}
}

// TestCaseMap_GreekUpper: ustrcase.cpp GreekUpper::toUpper (ICU 78).
func TestCaseMap_GreekUpper(t *testing.T) {
	tests := []struct{ input, want string }{
		// The accent of a vowel goes; the iota and the upsilon that follow
		// a vowel that had one get a dialytika in its place.
		{"\u03ac\u03ad\u03ae\u03af\u03cc\u03cd\u03ce", "\u0391\u0395\u0397\u03aa\u039f\u03ab\u03a9"},
		{"\u03ac \u03ad \u03af \u03cc \u03cd \u03ce", "\u0391 \u0395 \u0399 \u039f \u03a5 \u03a9"},
		// An iota or upsilon after an accented vowel gets a dialytika.
		{"\u03ac\u03b9", "\u0391\u03aa"},
		{"\u03cc\u03c5", "\u039f\u03ab"},
		// The disjunctive eta keeps its tonos.
		{"\u03ae", "\u0389"},
		{"\u03b7\u0301", "\u0397\u0301"},
		{"\u03ae\u03bb\u03b9\u03bf\u03c2", "\u0397\u039b\u0399\u039f\u03a3"},
		// The ypogegrammeni becomes a capital iota.
		{"\u1f80", "\u0391\u0399"},
		{"\u03b1\u0345", "\u0391\u0399"},
		// A precomposed dialytika with tonos keeps the dialytika.
		{"\u0390", "\u03aa"},
		{"\u03b0", "\u03ab"},
		// The ohm sign.
		{"\u2126", "\u03a9"},
		// Not Greek: the full mappings of the root.
		{"stra\u00dfe \ufb01", "STRASSE FI"},
	}
	caseMap := NewCaseMap(NewCaseMapLocale("el"))
	for _, tt := range tests {
		if got := caseMap.ToUpper(tt.input, nil); got != tt.want {
			t.Errorf("ToUpper(%q, el) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// TestCaseMap_FinalSigma: ucase.cpp ucase_toFullLower (ICU 78).
func TestCaseMap_FinalSigma(t *testing.T) {
	tests := []struct{ input, want string }{
		{"\u03a3", "\u03c3"},
		{"\u0391\u03a3", "\u03b1\u03c2"},
		{"\u0391\u03a3\u0391", "\u03b1\u03c3\u03b1"},
		// A case-ignorable character between is skipped.
		{"\u0391\u03a3.", "\u03b1\u03c2."},
		{"\u0391\u0301\u03a3", "\u03b1\u0301\u03c2"},
		{"\u0391\u03a3'\u0391", "\u03b1\u03c3'\u03b1"},
		{"A\u03a3 B", "a\u03c2 b"},
	}
	caseMap := NewCaseMap(NewCaseMapLocale(""))
	for _, tt := range tests {
		if got := caseMap.ToLower(tt.input, nil); got != tt.want {
			t.Errorf("ToLower(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

// TestCaseMapLocale is CaseMap::Locale::Locale (case_map.cc @ the same
// SHA): only tr, az, el, lt and nl have a case mapping of their own.
func TestCaseMapLocale(t *testing.T) {
	root := NewCaseMapLocale("")
	for _, locale := range []string{"en", "hy", "de", "trk", "ell", "nlx", "t", "l"} {
		if NewCaseMapLocale(locale) != root {
			t.Errorf("locale %q is not the root locale", locale)
		}
	}
	if NewCaseMapLocale("az") != NewCaseMapLocale("tr-TR") {
		t.Error("az and tr-TR differ")
	}
	for _, locale := range []string{"tr", "el", "lt", "nl"} {
		if NewCaseMapLocale(locale) == root {
			t.Errorf("locale %q is the root locale", locale)
		}
	}
}
