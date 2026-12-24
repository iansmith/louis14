package text

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/language"
)

type scriptRunCase = textRun[language.Script]

func checkScriptRuns(t *testing.T, want []scriptRunCase) {
	t.Helper()
	checkRuns(t, want, func(text string) consumer[language.Script] { return NewScriptRunIterator(text).Consume })
}

// The cases of ScriptRunIteratorTest that use CHECK_SCRIPT_RUNS, under
// Blink's names (platform/fonts/script_run_iterator_test.cc:349-798 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestScriptRunIterator(t *testing.T) {
	for _, tc := range []struct {
		name string
		runs []scriptRunCase
	}{
		{"Empty", nil},
		{"Whitespace", []scriptRunCase{
			{" \t ", language.Common},
		}},
		{"Common", []scriptRunCase{
			{" ... !?", language.Common},
		}},
		{"CombiningCircle", []scriptRunCase{
			{"◌\u0301◌\u0300◌\u0308◌\u0302◌\u0304◌\u030A", language.Latin},
		}},
		{"Latin", []scriptRunCase{
			{"latin", language.Latin},
		}},
		{"Chinese", []scriptRunCase{
			{"萬國碼", language.Han},
		}},
		// Close bracket without matching open is ignored
		{"UnbalancedParens1", []scriptRunCase{
			{"(萬", language.Han},
			{"a]", language.Latin},
			{")", language.Han},
		}},
		// Open bracket without matching close is popped when inside
		// matching close brackets, so doesn't match later close.
		{"UnbalancedParens2", []scriptRunCase{
			{"(萬", language.Han},
			{"a[", language.Latin},
			{")]", language.Han},
		}},
		// space goes with leading script
		{"LatinHan", []scriptRunCase{
			{"Unicode ", language.Latin},
			{"萬國碼", language.Han},
		}},
		// space goes with leading script
		{"HanLatin", []scriptRunCase{
			{"萬國碼 ", language.Han},
			{"Unicode", language.Latin},
		}},
		{"ParenEmptyParen", []scriptRunCase{
			{"()", language.Common},
		}},
		{"ParenChineseParen", []scriptRunCase{
			{"(萬國碼)", language.Han},
		}},
		{"ParenLatinParen", []scriptRunCase{
			{"(Unicode)", language.Latin},
		}},
		// open paren gets leading script
		{"LatinParenChineseParen", []scriptRunCase{
			{"Unicode (", language.Latin},
			{"萬國碼", language.Han},
			{")", language.Latin},
		}},
		// open paren gets first trailing script if no leading script
		{"ParenChineseParenLatin", []scriptRunCase{
			{"(萬國碼) ", language.Han},
			{"Unicode", language.Latin},
		}},
		// leading common and open paren get first trailing script.
		// TODO(dougfelt): we don't do quote matching, but probably should figure out
		// something better then doing nothing.
		{"QuoteParenChineseParenLatinQuote", []scriptRunCase{
			{"\"(萬國碼) ", language.Han},
			{"Unicode\"", language.Latin},
		}},
		{"CjkConsecutiveParens1", []scriptRunCase{
			{"「あ", language.Hiragana},
			// The consecutive punctuation should not be split.
			{"国。」", language.Han},
		}},
		{"CjkConsecutiveParens2", []scriptRunCase{
			{"あ「あ", language.Hiragana},
			// The consecutive punctuation should not be split.
			{"国（国）」", language.Han},
		}},
		{"CjkConsecutiveParens3", []scriptRunCase{
			{"国「国", language.Han},
			{"ア（", language.Hiragana},
			{"A", language.Latin},
			// The consecutive punctuation should not be split.
			{"）」", language.Hiragana},
		}},
		{"CjkConsecutiveParens4", []scriptRunCase{
			{"A", language.Latin},
			// CJK puncutuation after non-CJK resolves to Bopomofo,
			// because it's the first script extension in the Unicode
			// data. It's not correct but ok because GPOS/GSUB in CJK
			// fonts usually include the same features for all CJK
			// scripts including Bopomofo, even when they are not
			// intended for Traditional Chinese.
			{"「", language.Bopomofo},
			{"A", language.Latin},
			{"あ（", language.Hiragana},
			// The consecutive punctuation should not be split.
			{"国）」", language.Han},
		}},
		{"CjkConsecutiveParens5", []scriptRunCase{
			{"「あ", language.Hiragana},
			{"国", language.Han},
			{"A", language.Latin},
			{"」", language.Hiragana},
		}},
		{"CjkConsecutiveParens6", []scriptRunCase{
			{"A", language.Latin},
			{"「", language.Bopomofo},
			// See CjkConsecutiveParens4
			{"A", language.Latin},
			{"あ（", language.Hiragana},
			{"国）", language.Han},
			{"A", language.Latin},
			{"」", language.Bopomofo},
		}},
		{"CjkConsecutiveParens7", []scriptRunCase{
			{"「あ", language.Hiragana},
			{"国1」", language.Han},
		}},
		{"CjkConsecutiveParens8", []scriptRunCase{
			{"A", language.Latin},
			{"「", language.Bopomofo},
			// See CjkConsecutiveParens4
			{"A", language.Latin},
			{"あ（", language.Hiragana},
			{"国）1」", language.Han},
		}},
		{"CjkConsecutiveParens9", []scriptRunCase{
			{"「あ", language.Hiragana},
			{"国", language.Han},
			{"A1", language.Latin},
			{"」", language.Hiragana},
		}},
		{"CjkConsecutiveParens10", []scriptRunCase{
			{"A", language.Latin},
			{"「", language.Bopomofo},
			// See CjkConsecutiveParens4
			{"A", language.Latin},
			{"あ（", language.Hiragana},
			{"国）", language.Han},
			{"A1", language.Latin},
			{"」", language.Bopomofo},
		}},
		{"CjkConsecutiveParensLatin1", []scriptRunCase{
			{"「", language.Bopomofo},
			// See CjkConsecutiveParens4
			{"A", language.Latin},
			{"「", language.Bopomofo},
			{"A", language.Latin},
			{"」」", language.Bopomofo},
		}},
		{"CjkConsecutiveParensLatin2", []scriptRunCase{
			{"「", language.Bopomofo},
			// See CjkConsecutiveParens4
			{"A", language.Latin},
			{"（", language.Bopomofo},
			{"A", language.Latin},
			{"）」", language.Bopomofo},
		}},
		{"CjkConsecutiveParensLatin3", []scriptRunCase{
			{"「", language.Bopomofo},
			// See CjkConsecutiveParens4
			{"A", language.Latin},
			{"（国）」", language.Han},
		}},
		// Emojies are resolved to the leading script.
		{"EmojiCommon", []scriptRunCase{
			{"百家姓🌱🌲🌳🌴", language.Han},
		}},
		// Unmatched close brace gets leading context
		{"UnmatchedClose", []scriptRunCase{
			{"Unicode (", language.Latin},
			{"萬國碼] ", language.Han},
			{") Unicode\"", language.Latin},
		}},
		// Match up to 32 bracket pairs
		{"Match32Brackets", []scriptRunCase{
			{"[萬國碼 ", language.Han},
			{"Unicode (((((((((((((((((((((((((((((((!" +
				")))))))))))))))))))))))))))))))", language.Latin},
			{"]", language.Han},
		}},
		// Matches 32 most recent bracket pairs. More than that, and we revert to
		// surrounding script.
		{"Match32MostRecentBrackets", []scriptRunCase{
			{"((([萬國碼 ", language.Han},
			{"Unicode (((((((((((((((((((((((((((((((", language.Latin},
			{"萬國碼!", language.Han},
			{")))))))))))))))))))))))))))))))", language.Latin},
			{"]", language.Han},
			{"But )))", language.Latin},
		}},
		// UDatta (\xE0\xA5\x91) is inherited with LATIN, DEVANAGARI, BENGALI and
		// other Indic scripts. Since it has LATIN, and the
		// dotted circle U+25CC (\xE2\x97\x8C) is COMMON and has adopted the
		// preceding LATIN, it gets the LATIN. This is standard.
		{"LatinDottedCircleUdatta", []scriptRunCase{
			{"Latin \xE2\x97\x8C\xE0\xA5\x91", language.Latin},
		}},
		// In this situation, UDatta U+0951 (\xE0\xA5\x91) doesn't share a script
		// with the value inherited by the dotted circle U+25CC (\xE2\x97\x8C).
		// It captures the preceding dotted circle and breaks it from the run it would
		// normally have been in. U+0951 is used in multiple scripts (DEVA, BENG, LATN,
		// etc) and has multiple values for Script_Extension property. At the moment,
		// getScripts() treats the script with the lowest script code as 'true' primary,
		// and BENG comes before DEVA in the script enum so that we get BENGALI.
		// Taking into account a Unicode block and returning DEVANAGARI would be
		// slightly better.
		{"HanDottedCircleUdatta", []scriptRunCase{
			{"萬國碼 ", language.Han},
			{"\xE2\x97\x8C\xE0\xA5\x91", language.Bengali},
		}},
		// Tatweel is \xD9\x80 Lm, Fathatan is \xD9\x8B Mn. The script of tatweel is
		// common, that of Fathatan is inherited.  The script extensions for Fathatan
		// are Arabic and Syriac. The Syriac script is 34 in ICU, Arabic is 2. So the
		// preferred script for Fathatan is Arabic, according to Behdad's
		// heuristic. This is exactly analogous to the Udatta tests above, except
		// Tatweel is Lm. But we don't take properties into account, only scripts.
		{"LatinTatweelFathatan", []scriptRunCase{
			{"Latin ", language.Latin},
			{"\xD9\x80\xD9\x8B", language.Arabic},
		}},
		// Another case where if the mark accepts a script that was inherited by the
		// preceding common-script character, they both continue in that script.
		// SYRIAC LETTER NUN \xDC\xA2
		// ARABIC TATWEEL \xD9\x80
		// ARABIC FATHATAN \xD9\x82
		{"SyriacTatweelFathatan", []scriptRunCase{
			{"\xDC\xA2\xD9\x80\xD9\x8B", language.Syriac},
		}},
		// The Udatta (\xE0\xA5\x91) is inherited, so will share runs with anything that
		// is not common.
		{"HanUdatta", []scriptRunCase{
			{"萬國碼\xE0\xA5\x91", language.Han},
		}},
		// The Udatta U+0951 (\xE0\xA5\x91) is inherited, and will capture the space
		// and turn it into Bengali because SCRIPT_BENAGLI is 4 and SCRIPT_DEVANAGARI
		// is 10. See TODO comment for |getScripts| and HanDottedCircleUdatta.
		{"HanSpaceUdatta", []scriptRunCase{
			{"萬國碼", language.Han},
			{" \xE0\xA5\x91", language.Bengali},
		}},
		// Corresponds to one test in RunSegmenter, where orientation of the
		// space character is sidesways in vertical.
		{"Hangul", []scriptRunCase{
			{"키스의 고유조건은", language.Hangul},
		}},
		// Corresponds to one test in RunSegmenter, which tests that the punctuation
		// characters mixed in are actually sideways in vertical. The ScriptIterator
		// should report one run, but the RunSegmenter should report three, with the
		// middle one rotated sideways.
		{"HiraganaMixedPunctuation", []scriptRunCase{
			{"いろはに.…¡ほへと", language.Hiragana},
		}},
		// DEVANAGARI STRESS SIGN UDATTA \xE0\xA5\x91
		{"LeadingInheritedHan", []scriptRunCase{
			{"\xE0\xA5\x91萬國碼", language.Han},
		}},
		// DEVANAGARI STRESS SIGN UDATTA \xE0\xA5\x91
		// ARABIC FATHATAN \xD9\x8B
		{"LeadingInheritedHan2", []scriptRunCase{
			{"\xE0\xA5\x91\xD9\x8B萬國碼", language.Han},
		}},
		{"OddLatinString", []scriptRunCase{
			{"c\u0327\u0308", language.Latin},
		}},
		{"CommonMalayalam", []scriptRunCase{
			{"100-\u0D3E\u0D02", language.Malayalam},
		}},
		{"IdeographicCommaDoesNotCountAsLatin", []scriptRunCase{
			{"也：", language.Han},
			{"ABC", language.Latin},
			{"、", language.Bopomofo},
			{"DEF", language.Latin},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) { checkScriptRuns(t, tc.runs) })
	}
}

// JapaneseMixedScriptTest
// (platform/fonts/script_run_iterator_test.cc:392-438 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestScriptRunIteratorJapaneseMixedScript(t *testing.T) {
	const hiragana, katakana = "か", "カ"
	for _, tc := range []struct {
		text string
		// The script expected when text is evaluated alone.
		script language.Script
	}{
		{"あ", language.Hiragana},
		// Katakana should be normalized to Hiragana
		{"ア", language.Hiragana},
		// Script_Extensions=Hira Kana
		{"\u30FC", language.Hiragana},
		// Script_Extensions=Hani Hira Kana
		{"\u303C", language.Han},
		// Script_Extensions=Bopo Hang Hani Hira Kana
		{"\u3003", language.Bopomofo},
		// Script_Extensions=Bopo Hang Hani Hira Kana Yiii
		{"\u3001", language.Bopomofo},
	} {
		checkScriptRuns(t, []scriptRunCase{{tc.text, tc.script}})

		// If the text follows Hiragana or Katakana, or is followed by Hiragana
		// or Katakana, it should be normalized as Hiragana.
		for _, text := range []string{
			hiragana + tc.text, tc.text + hiragana,
			katakana + tc.text, tc.text + katakana,
			hiragana + tc.text + katakana, katakana + tc.text + hiragana,
		} {
			checkScriptRuns(t, []scriptRunCase{{text, language.Hiragana}})
		}
	}
}

// mockScriptData is Blink's MockScriptData
// (platform/fonts/script_run_iterator_test.cc:43-306 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The properties of a character
// are the bits of its offset from mockCharMin.
type mockScriptData struct{}

const (
	mockCharMin = 0xE000

	mockCodeListIndexMask    = 0xF // index into mockScriptLists
	mockCodeSpecialMask      = 0x30
	mockCodeSpecialCommon    = 0x10
	mockCodeSpecialInherited = 0x20
	mockCodeBracketCloseBit  = 0x40 // also the distance between paired brackets
	mockCodeBracketBit       = 0x80
	mockCodeSquareBracketBit = 0x100
)

// mockScriptLists is kTable: every list of l, h and g in every order.
var mockScriptLists = [16]string{
	"", "l", "h", "g",
	"hl", "gl", "lh", "gh", "lg", "hg",
	"ghl", "hgl", "glh", "lgh", "hlg", "lhg",
}

var mockScripts = map[rune]language.Script{'l': language.Latin, 'h': language.Han, 'g': language.Greek}

func (mockScriptData) getScripts(ch rune, dst []language.Script) []language.Script {
	code := ch - mockCharMin
	switch code & mockCodeSpecialMask {
	case mockCodeSpecialCommon:
		dst = append(dst, language.Common)
	case mockCodeSpecialInherited:
		dst = append(dst, language.Inherited)
	}
	for _, s := range mockScriptLists[code&mockCodeListIndexMask] {
		dst = append(dst, mockScripts[s])
	}
	if len(dst) == 0 {
		dst = append(dst, language.Unknown)
	}
	return dst
}

func (d mockScriptData) getPairedBracket(ch rune) rune {
	switch d.getPairedBracketType(ch) {
	case bracketTypeClose:
		return ch - mockCodeBracketCloseBit
	case bracketTypeOpen:
		return ch + mockCodeBracketCloseBit
	}
	return ch
}

func (mockScriptData) getPairedBracketType(ch rune) pairedBracketType {
	code := ch - mockCharMin
	switch {
	case code&mockCodeBracketBit == 0:
		return bracketTypeNone
	case code&mockCodeBracketCloseBit != 0:
		return bracketTypeClose
	}
	return bracketTypeOpen
}

func (mockScriptData) getSafeToExtendExistingRun(language.Script) runExtensionLookups {
	return runExtensionLookups{}
}

// mockText is ToTestString: a letter or bracket of spec is one character
// (l, h, g: Latin, Han, Greek; c, i: Common, Inherited; ?: Unknown; a
// bracket is Common), and <...> is one character with all the properties
// between the angle brackets.
func mockText(t *testing.T, spec string) string {
	t.Helper()
	var b strings.Builder
	code, list, inSet := 0, "", false
	for _, c := range spec {
		switch c {
		case '<':
			code, list, inSet = 0, "", true
			continue
		case '(':
			code |= mockCodeBracketBit
		case '[':
			code |= mockCodeBracketBit | mockCodeSquareBracketBit
		case ')':
			code |= mockCodeBracketBit | mockCodeBracketCloseBit
		case ']':
			code |= mockCodeBracketBit | mockCodeSquareBracketBit | mockCodeBracketCloseBit
		case 'c':
			code |= mockCodeSpecialCommon
		case 'i':
			code |= mockCodeSpecialInherited
		case 'l', 'h', 'g':
			list += string(c)
		case '>':
			inSet = false
		case '?':
		default:
			t.Fatalf("mock text %q: illegal character %q", spec, c)
		}
		if inSet {
			continue
		}
		if strings.ContainsRune("()[]", c) {
			code |= mockCodeSpecialCommon
		}
		index := slices.Index(mockScriptLists[:], list)
		if index < 0 {
			t.Fatalf("mock text %q: illegal list %q", spec, list)
		}
		b.WriteRune(rune(mockCharMin + code + index))
		code, list = 0, ""
	}
	return b.String()
}

// The cases of ScriptRunIteratorTest that use CHECK_MOCK_SCRIPT_RUNS, under
// Blink's names (platform/fonts/script_run_iterator_test.cc:633-770 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestScriptRunIteratorMockScriptData(t *testing.T) {
	for _, tc := range []struct {
		name string
		runs []scriptRunCase
	}{
		// A char with multiple scripts that match both leading and trailing context
		// gets the leading context.
		{"ExtensionsPreferLeadingContext", []scriptRunCase{
			{"h<lh>", language.Han},
			{"l", language.Latin},
		}},
		// A char with multiple scripts that only match trailing context gets the
		// trailing context.
		{"ExtensionsMatchTrailingContext", []scriptRunCase{
			{"h", language.Han},
			{"<gl>l", language.Latin},
		}},
		// Retain first established priority script.  <lhg><gh> produce the script <gh>
		// with g as priority, because of the two priority scripts l and g, only g
		// remains.  Then <gh><hgl> retains g as priority, because of the two priority
		// scripts g and h that remain, g was encountered first.
		{"ExtensionsRetainFirstPriorityScript", []scriptRunCase{
			{"<lhg><gh><hgl>", language.Greek},
		}},
		// Parens can have scripts that break script runs.
		{"ExtensionsParens", []scriptRunCase{
			{"<gl><(lg>", language.Greek},
			{"h<[hl>", language.Han},
			{"l", language.Latin},
			{"<]hl>", language.Han},
			{"<)lg>", language.Greek},
		}},
		// The close paren might be encountered before we've established the open
		// paren's script, but when this is the case the current set is still valid, so
		// this doesn't affect it nor break the run.
		{"ExtensionsParens2", []scriptRunCase{
			{"<(lhg><gh><)lhg>", language.Greek},
		}},
		// A common script with a single extension should be treated as common, but
		// with the extended script as a default.  If we encounter anything other than
		// common, that takes priority.  If we encounter other common scripts with a
		// single extension, the current priority remains.
		{"CommonWithPriority", []scriptRunCase{
			{"<ch>", language.Han},
		}},
		{"CommonWithPriority2", []scriptRunCase{
			{"<ch><lh>", language.Latin},
		}},
		{"CommonWithPriority3", []scriptRunCase{
			{"<ch><cl><cg>", language.Han},
		}},
		// Make sure Mock code works too.
		{"MockHanInheritedGL", []scriptRunCase{
			{"h<igl>", language.Han},
		}},
		{"MockHanCommonInheritedGL", []scriptRunCase{
			{"h", language.Han},
			{"c<igl>", language.Greek},
		}},
		// Leading inherited just act like common, except there's no preferred script.
		{"MockLeadingInherited", []scriptRunCase{
			{"<igl>", language.Common},
		}},
		// Leading inherited just act like common, except there's no preferred script.
		{"MockLeadingInherited2", []scriptRunCase{
			{"<igl><ih>", language.Common},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var want []scriptRunCase
			for _, r := range tc.runs {
				want = append(want, scriptRunCase{mockText(t, r.text), r.property})
			}
			checkRuns(t, want, func(text string) consumer[language.Script] {
				return newScriptRunIterator(text, mockScriptData{}).Consume
			})
		})
	}
}

// Lists of Script_Extensions fit the sets of the iterator, and only a Common
// character with one of them keeps Common in front of it. Ports
// MaxUnicodeScriptExtensions, ValidateIcuMaxScriptExtensions,
// IcuDataGetScriptsReturnsAllExtensions and CommonHaveNoMoreThanOneExtension
// (platform/fonts/script_run_iterator_test.cc:812-872 @
// feb46ee808abee961e9321277b70b55697d3f8ad), for every character.
func TestIcuScriptData(t *testing.T) {
	data := &icuScriptData{}
	longest := 0
	var scripts, want []language.Script
	for ch := rune(0); ch <= unicode.MaxRune; ch++ {
		if !utf8.ValidRune(ch) {
			continue
		}
		extensions := scriptExtensions(ch)
		longest = max(longest, len(extensions))
		scripts = data.getScripts(ch, scripts[:0])
		if len(scripts) > maxScriptCount {
			t.Fatalf("U+%04X: %d scripts", ch, len(scripts))
		}

		want = append(want[:0], extensions...)
		switch primary := language.LookupScript(ch); {
		case primary == language.Hiragana || primary == language.Katakana:
			want = append(want[:0], language.Hiragana)
		case primary == language.Common && len(extensions) > 1:
		case !slices.Contains(want, primary):
			want = append(want, primary)
		}
		slices.Sort(want)
		slices.Sort(scripts)
		if !slices.Equal(scripts, want) {
			t.Fatalf("U+%04X: got the scripts %v, want %v", ch, scripts, want)
		}
	}
	// Equal, so that a new version of Unicode does not leave a stale limit.
	if longest != maxUnicodeScriptExtensions {
		t.Errorf("a character has %d script extensions, maxUnicodeScriptExtensions is %d", longest, maxUnicodeScriptExtensions)
	}
}

// GetPairedBracket pairs each opening bracket with one closing bracket, and
// every other character with itself.
func TestIcuScriptDataPairedBrackets(t *testing.T) {
	data := &icuScriptData{}
	count := 0
	for ch := rune(0); ch <= unicode.MaxRune; ch++ {
		paired := data.getPairedBracket(ch)
		switch data.getPairedBracketType(ch) {
		case bracketTypeNone:
			if paired != ch {
				t.Fatalf("U+%04X is no bracket, but its pair is U+%04X", ch, paired)
			}
			continue
		case bracketTypeOpen:
			count++
			if data.getPairedBracketType(paired) != bracketTypeClose {
				t.Fatalf("U+%04X opens, but its pair U+%04X does not close", ch, paired)
			}
		}
		if data.getPairedBracket(paired) != ch {
			t.Fatalf("U+%04X: its pair is U+%04X, whose pair is U+%04X", ch, paired, data.getPairedBracket(paired))
		}
	}
	if count != 64 { // the entries of type o in BidiBrackets.txt
		t.Errorf("%d pairs of brackets", count)
	}
}

// The order GetScripts gives the scripts of a character
// (platform/fonts/script_run_iterator.cc:120-217 @
// feb46ee808abee961e9321277b70b55697d3f8ad): a run that can have several
// scripts takes the first one it still can.
func TestIcuScriptDataOrder(t *testing.T) {
	for _, tc := range []struct {
		ch   rune
		want []language.Script
	}{
		{'a', []language.Script{language.Latin}},
		{'ア', []language.Script{language.Hiragana}},
		{0x0378, []language.Script{language.Unknown}},
		// The script of the character goes before its extensions.
		{0x0375, []language.Script{language.Greek, language.Coptic}},
		{0xA8F1, []language.Script{language.Devanagari, language.Bengali, language.Tulu_Tigalari}},
		// Common and one extension: Common stays in front.
		{0x3006, []language.Script{language.Common, language.Han}},
		// Common and more extensions: the lowest UScriptCode that is not Latin.
		{0x3001, []language.Script{language.Bopomofo, language.Han, language.Hangul, language.Hiragana, language.Katakana, language.Mongolian, language.Yi}},
		{0x02D7, []language.Script{language.Thai, language.Latin}},
		// Inherited: it stays in front. Of its extensions the lowest UScriptCode goes
		// first, Latin too, and the second lowest last.
		{0x0303, []language.Script{language.Inherited, language.Latin, language.Thai, language.Glagolitic, language.Sunuwar, language.Syriac}},
		{0x0305, []language.Script{language.Inherited, language.Coptic, language.Katakana, language.Latin, language.Glagolitic, language.Elbasan, language.Gothic}},
		{0x0309, []language.Script{language.Inherited, language.Latin, language.Tifinagh}},
		{0x064B, []language.Script{language.Inherited, language.Arabic, language.Syriac}},
	} {
		if got := (&icuScriptData{}).getScripts(tc.ch, nil); !slices.Equal(got, tc.want) {
			t.Errorf("U+%04X: got %v, want %v", tc.ch, got, tc.want)
		}
	}
}

// A Common character takes the first script of the combining mark after it,
// and a run of several of them the first one that all can have.
func TestScriptRunIteratorMarksOnCommon(t *testing.T) {
	for _, run := range []scriptRunCase{
		{"-\u0303", language.Latin},
		{"1\u0309", language.Latin},
		{"◌\u0307◌\u0308", language.Latin},
		{"◌\u0331◌\u0308", language.Latin},
		{"◌\u0323◌\u0305", language.Latin},
		{"◌\u0308◌\u0300", language.Greek},
	} {
		checkScriptRuns(t, []scriptRunCase{run})
	}
}

// slowScriptData is icuScriptData without the fast path of Consume.
type slowScriptData struct{ icuScriptData }

func (*slowScriptData) getSafeToExtendExistingRun(language.Script) runExtensionLookups {
	return runExtensionLookups{}
}

// The fast path of Consume over the characters that cannot end a run
// (platform/fonts/script_run_iterator.cc:369-417 @
// feb46ee808abee961e9321277b70b55697d3f8ad) changes no run, in text of
// characters of every width and in invalid UTF-8.
func TestScriptRunIteratorFastPath(t *testing.T) {
	data := &icuScriptData{}
	if !data.getSafeToExtendExistingRun(language.Latin).canRemainInScript.has('a') {
		t.Error("the fast path does not take a Latin letter")
	}
	for _, text := range segmentationTexts() {
		got := consumeRuns(t, text, newScriptRunIterator(text, data).Consume)
		want := consumeRuns(t, text, newScriptRunIterator(text, &slowScriptData{}).Consume)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%+q: got %+v, without the fast path %+v", text, got, want)
		}
	}
}

// An invalid byte is one U+FFFD, a Common character.
func TestScriptRunIteratorInvalidUTF8(t *testing.T) {
	checkScriptRuns(t, []scriptRunCase{{"\xFF\x80", language.Common}})
	checkScriptRuns(t, []scriptRunCase{{"a\xFFb\xE3\x81", language.Latin}, {"国\xED\xA0\x80", language.Han}})
}

// Brackets nested deeper than maxBrackets: only the innermost ones are
// remembered, and a bracket that closes another goes to the run around it.
func TestScriptRunIteratorDeepBrackets(t *testing.T) {
	inner := strings.Repeat("[", maxBrackets-1)
	checkScriptRuns(t, []scriptRunCase{{"a(", language.Latin}, {"国" + inner, language.Han}, {")", language.Latin}})
	checkScriptRuns(t, []scriptRunCase{{"a(", language.Latin}, {"国[" + inner + ")", language.Han}})

	const depth = 100000
	open, closing := strings.Repeat("(", depth), strings.Repeat(")", depth)
	checkScriptRuns(t, []scriptRunCase{{open + "国" + closing, language.Han}})
	checkScriptRuns(t, []scriptRunCase{
		{"a" + open, language.Latin}, {"国", language.Han}, {closing, language.Latin},
	})
}
