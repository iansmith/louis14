package text

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

// The expectations ported from Blink are those of
// platform/text/text_break_iterator_test.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. Blink's positions count UTF-16
// code units and the iterator's count bytes, so the tests keep Blink's
// numbers and utf16Offsets converts them.

// utf16Offsets returns the byte offset in s of each UTF-16 offset.
func utf16Offsets(t *testing.T, s string, positions []int) []int {
	t.Helper()
	at := map[int]int{}
	units := 0
	for i, r := range s {
		at[units] = i
		units += utf16.RuneLen(r)
	}
	at[units] = len(s)
	out := make([]int, len(positions))
	for i, u := range positions {
		b, ok := at[u]
		if !ok {
			t.Fatalf("%q: UTF-16 offset %d is not between two characters", s, u)
		}
		out[i] = b
	}
	return out
}

// isBreakablePositions is TextBreakIteratorTest::TestIsBreakable
// (text_break_iterator_test.cc:38-50 @ a9f50e52): every position between
// two characters that IsBreakable accepts.
func isBreakablePositions(it *LazyLineBreakIterator, s string) []int {
	var got []int
	for i := 0; i <= len(s); i++ {
		if i < len(s) && !utf8.RuneStart(s[i]) {
			continue
		}
		if it.IsBreakable(i) {
			got = append(got, i)
		}
	}
	return got
}

// nextBreakOpportunities is TextBreakIteratorTest::TestNextBreakOpportunity
// (text_break_iterator_test.cc:54-65 @ a9f50e52): the opportunities met by
// stepping from one to the character after it.
func nextBreakOpportunities(it *LazyLineBreakIterator, s string) []int {
	var got []int
	for i := 0; ; {
		i = it.NextBreakOpportunity(i)
		got = append(got, i)
		if i >= len(s) {
			return got
		}
		_, size := utf8.DecodeRuneInString(s[i:])
		i += size
	}
}

// matchLineBreaks is TextBreakIteratorTest::MatchLineBreaks
// (text_break_iterator_test.cc:22-34 @ a9f50e52), breaking after a space
// run, which is the default.
func matchLineBreaks(t *testing.T, s string, positions []int, breakType LineBreakType) {
	t.Helper()
	matchIterator(t, NewLazyLineBreakIterator(s, "", breakType), s, positions)
}

func matchIterator(t *testing.T, it *LazyLineBreakIterator, s string, positions []int) {
	t.Helper()
	want := utf16Offsets(t, s, positions)
	if got := isBreakablePositions(it, s); !slices.Equal(got, want) {
		t.Errorf("%q type %d space %d: IsBreakable at %v, want %v", s, it.BreakType(), it.BreakSpace(), got, want)
	}
	if got := nextBreakOpportunities(it, s); !slices.Equal(got, want) {
		t.Errorf("%q type %d space %d: NextBreakOpportunity gives %v, want %v", s, it.BreakType(), it.BreakSpace(), got, want)
	}
}

var allLineBreakTypes = []LineBreakType{
	LineBreakNormal, LineBreakBreakAll, LineBreakBreakCharacter, LineBreakKeepAll, LineBreakPhrase,
}

// TestLazyLineBreakIteratorBlink ports the MatchLineBreaks cases.
func TestLazyLineBreakIteratorBlink(t *testing.T) {
	const (
		family   = "\U0001F468\u200D\U0001F469\u200D\U0001F467\u200D\U0001F466"
		girls    = "abc \U0001F469\u200D\U0001F469\u200D\U0001F467\u200D\U0001F467 def"
		modifier = "\u261D\U0001F3FB"
		pointing = "abc " + modifier + " def"
	)
	tests := []struct {
		name      string
		text      string
		breakType LineBreakType
		want      []int // UTF-16 offsets, as in Blink
	}{
		{"Basic", "a b  c", LineBreakNormal, []int{2, 5, 6}},
		{"Newline", "a\nb\n\nc\n d", LineBreakNormal, []int{2, 5, 8, 9}},
		{"Tab", "a\tb\t\tc", LineBreakNormal, []int{2, 5, 6}},

		{"LatinPunctuation", "(ab) cd.", LineBreakNormal, []int{5, 8}},
		{"LatinPunctuation", "(ab) cd.", LineBreakBreakAll, []int{2, 5, 6, 8}},
		{"LatinPunctuation", "(ab) cd.", LineBreakBreakCharacter, []int{1, 2, 3, 4, 5, 6, 7, 8}},
		{"LatinPunctuation", "(ab) cd.", LineBreakKeepAll, []int{5, 8}},

		{"Chinese", "標準萬國碼", LineBreakNormal, []int{1, 2, 3, 4, 5}},
		{"Chinese", "標準萬國碼", LineBreakBreakAll, []int{1, 2, 3, 4, 5}},
		{"Chinese", "標準萬國碼", LineBreakBreakCharacter, []int{1, 2, 3, 4, 5}},
		{"Chinese", "標準萬國碼", LineBreakKeepAll, []int{5}},

		{"ChineseMixed", "標（準）萬ab國.碼", LineBreakNormal, []int{1, 4, 5, 7, 9, 10}},
		{"ChineseMixed", "標（準）萬ab國.碼", LineBreakBreakAll, []int{1, 4, 5, 6, 7, 9, 10}},
		{"ChineseMixed", "標（準）萬ab國.碼", LineBreakBreakCharacter, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{"ChineseMixed", "標（準）萬ab國.碼", LineBreakKeepAll, []int{1, 4, 9, 10}},

		{"ChineseSpaces", "標  萬  a  國", LineBreakNormal, []int{3, 6, 9, 10}},
		{"ChineseSpaces", "標  萬  a  國", LineBreakBreakAll, []int{3, 6, 9, 10}},
		{"ChineseSpaces", "標  萬  a  國", LineBreakBreakCharacter, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}},
		{"ChineseSpaces", "標  萬  a  國", LineBreakKeepAll, []int{3, 6, 9, 10}},

		{"KeepEmojiZwjFamilyIsolate", family, LineBreakNormal, []int{11}},
		{"KeepEmojiZwjFamilyIsolate", family, LineBreakBreakAll, []int{11}},
		{"KeepEmojiZwjFamilyIsolate", family, LineBreakBreakCharacter, []int{11}},
		{"KeepEmojiZwjFamilyIsolate", family, LineBreakKeepAll, []int{11}},

		{"KeepEmojiModifierSequenceIsolate", modifier, LineBreakNormal, []int{3}},
		{"KeepEmojiModifierSequenceIsolate", modifier, LineBreakBreakAll, []int{3}},
		{"KeepEmojiModifierSequenceIsolate", modifier, LineBreakBreakCharacter, []int{3}},
		{"KeepEmojiModifierSequenceIsolate", modifier, LineBreakKeepAll, []int{3}},

		{"KeepEmojiZwjSequence", girls, LineBreakNormal, []int{4, 16, 19}},
		{"KeepEmojiZwjSequence", girls, LineBreakBreakAll, []int{1, 2, 4, 16, 17, 18, 19}},
		{"KeepEmojiZwjSequence", girls, LineBreakBreakCharacter, []int{1, 2, 3, 4, 15, 16, 17, 18, 19}},
		{"KeepEmojiZwjSequence", girls, LineBreakKeepAll, []int{4, 16, 19}},

		{"KeepEmojiModifierSequence", pointing, LineBreakNormal, []int{4, 8, 11}},
		{"KeepEmojiModifierSequence", pointing, LineBreakBreakAll, []int{1, 2, 4, 8, 9, 10, 11}},
		{"KeepEmojiModifierSequence", pointing, LineBreakBreakCharacter, []int{1, 2, 3, 4, 7, 8, 9, 10, 11}},
		{"KeepEmojiModifierSequence", pointing, LineBreakKeepAll, []int{4, 8, 11}},

		// U+1361 ETHIOPIC WORDSPACE is class BA: break-all breaks after
		// it, never before it (LB21).
		{"BreakAllEthiopic", "\u1260\u1361\u1260\u1361\u1260", LineBreakBreakAll, []int{2, 4, 5}},

		{"HyphenMinusBeforeHighLatin", "Lorem-úpsum", LineBreakNormal, []int{6, 11}},
		{"HyphenMinusBeforeHighLatin", "Lorem-èpsum", LineBreakNormal, []int{6, 11}},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%s/%d", tt.name, tt.breakType), func(t *testing.T) {
			matchLineBreaks(t, tt.text, tt.want, tt.breakType)
		})
	}
}

// TestLazyLineBreakIteratorEmptyString: BreakTypeTest.EmptyString and
// NextBreakOpportunityAtEnd (text_break_iterator_test.cc:134-144, :234-239
// @ a9f50e52).
func TestLazyLineBreakIteratorEmptyString(t *testing.T) {
	for _, breakType := range allLineBreakTypes {
		it := NewLazyLineBreakIterator("", "", LineBreakNormal)
		it.SetBreakType(breakType)
		if !it.IsBreakable(0) {
			t.Errorf("type %d: the empty string is not breakable at 0", breakType)
		}
		it = NewLazyLineBreakIterator("1", "", breakType)
		if got := it.NextBreakOpportunity(1); got != 1 {
			t.Errorf("type %d: NextBreakOpportunity(1) of %q = %d, want 1", breakType, "1", got)
		}
	}
}

// TestLazyLineBreakIteratorStrictness: TextBreakIteratorTest.Strictness
// (text_break_iterator_test.cc:146-160 @ a9f50e52). U+30FC is class CJ: a
// line may start with it unless line-break is strict.
func TestLazyLineBreakIteratorStrictness(t *testing.T) {
	const text = "あーあ"
	it := NewLazyLineBreakIterator(text, "ja", LineBreakNormal)
	if got, want := it.NextBreakOpportunity(0), len("あ"); got != want {
		t.Errorf("ja: NextBreakOpportunity(0) = %d, want %d", got, want)
	}
	it.SetStrictness(LineBreakStrictnessStrict)
	if got, want := it.NextBreakOpportunity(0), len("あー"); got != want {
		t.Errorf("ja strict: NextBreakOpportunity(0) = %d, want %d", got, want)
	}
	// Without a locale the strictness selects nothing
	// (LazyLineBreakIterator::LocaleWithKeyword, text_break_iterator.h
	// :274-288 @ a9f50e52).
	it.SetLocale("")
	if got, want := it.NextBreakOpportunity(0), len("あ"); got != want {
		t.Errorf("no locale: NextBreakOpportunity(0) = %d, want %d", got, want)
	}
}

// TestLazyLineBreakIteratorBreakAllLooseHyphen:
// TextBreakIteratorTest.BreakAllLooseHyphen (text_break_iterator_test.cc
// :351-360 @ a9f50e52): break-all with line-break: loose breaks before
// U+2010 too.
func TestLazyLineBreakIteratorBreakAllLooseHyphen(t *testing.T) {
	const text = "aa\u2010a"
	it := NewLazyLineBreakIterator(text, "", LineBreakBreakAll)
	it.SetStrictness(LineBreakStrictnessLoose)
	matchIterator(t, it, text, []int{1, 2, 3, 4})

	it.SetStrictness(LineBreakStrictnessDefault)
	matchIterator(t, it, text, []int{1, 3, 4})
}

// TestLazyLineBreakIteratorSoftHyphen: TextBreakIteratorTest.SoftHyphen
// (text_break_iterator_test.cc:362-369 @ a9f50e52), and a soft hyphen next
// to a character past the fast table, which the UAX #14 iterator answers.
func TestLazyLineBreakIteratorSoftHyphen(t *testing.T) {
	const text = "xy\u00ADxy\u00ADxy xy\u00ADxy"
	it := NewLazyLineBreakIterator(text, "", LineBreakNormal)
	if !it.IsSoftHyphenEnabled() {
		t.Errorf("soft hyphens are not enabled by default")
	}
	want := utf16Offsets(t, text, []int{3, 6, 9, 12, 14})
	if got := nextBreakOpportunities(it, text); !slices.Equal(got, want) {
		t.Errorf("soft hyphens on: %v, want %v", got, want)
	}
	it.EnableSoftHyphen(false)
	want = utf16Offsets(t, text, []int{9, 14})
	if got := nextBreakOpportunities(it, text); !slices.Equal(got, want) {
		t.Errorf("soft hyphens off: %v, want %v", got, want)
	}

	const greek = "αβ\u00ADγδ"
	it = NewLazyLineBreakIterator(greek, "", LineBreakNormal)
	matchIterator(t, it, greek, []int{3, 5})
	it.EnableSoftHyphen(false)
	matchIterator(t, it, greek, []int{5})
}

// TestLazyLineBreakIteratorAfterEverySpace: BreakSpaceType::kAfterEverySpace
// (text_break_iterator.cc:292-302 @ a9f50e52), which white-space:
// break-spaces selects: an opportunity after each space of a run, the first
// one included, and after U+3000.
func TestLazyLineBreakIteratorAfterEverySpace(t *testing.T) {
	tests := []struct {
		text string
		want []int
	}{
		{"a b  c", []int{2, 4, 5, 6}},
		{"a  ", []int{2, 3}},
		{"  a", []int{1, 2, 3}},
		{"a\u3000b", []int{2, 3}},
	}
	for _, tt := range tests {
		it := NewLazyLineBreakIterator(tt.text, "", LineBreakNormal)
		it.SetBreakSpace(BreakAfterEverySpace)
		matchIterator(t, it, tt.text, tt.want)
	}
	// By default the same text breaks after the space run only.
	matchLineBreaks(t, "  a", []int{2, 3}, LineBreakNormal)
}

// TestLazyLineBreakIteratorHyphenMinus: U+002D before a digit is an
// opportunity only after an ASCII letter or digit, where it cannot be a
// minus sign (Context::ShouldBreakFast, text_break_iterator.cc:225-240 @
// a9f50e52); the other pairs are LineBreakData::FillAscii's
// (character_property_data_generator.cc:457-495 @ a9f50e52).
func TestLazyLineBreakIteratorHyphenMinus(t *testing.T) {
	tests := []struct {
		text string
		want []int
	}{
		{"ABCD-1234", []int{5, 9}},
		{"1234-5678", []int{5, 9}},
		{"a -1", []int{2, 4}},
		{"-1", []int{2}},
		{"(-1)", []int{4}},
		{"foo-bar", []int{4, 7}},
		{"a-$", []int{3}},
		{"a/b", []int{3}},
		{"a?b", []int{2, 3}},
		{"a?\"", []int{3}},
		{"a(b", []int{3}},
		{")(", []int{1, 2}},
		{"a.b,c;d:e!f", []int{11}},
	}
	for _, tt := range tests {
		matchLineBreaks(t, tt.text, tt.want, LineBreakNormal)
	}
}

// TestLazyLineBreakIteratorStartOffset: text before the start offset is
// disregarded (LazyLineBreakIterator::SetStartOffset, text_break_iterator.h
// :156-163; Context, text_break_iterator.cc:184-198 @ a9f50e52).
func TestLazyLineBreakIteratorStartOffset(t *testing.T) {
	const text = "合联合国"
	it := NewLazyLineBreakIterator(text, "zh", LineBreakNormal)
	at := len("合")
	if !it.IsBreakable(at) {
		t.Errorf("no break after the first ideograph")
	}
	it.SetStartOffset(at)
	if it.StartOffset() != at {
		t.Errorf("StartOffset() = %d, want %d", it.StartOffset(), at)
	}
	if it.IsBreakable(at) {
		t.Errorf("a break at the start offset")
	}
	if got, want := it.NextBreakOpportunity(at), len("合联"); got != want {
		t.Errorf("NextBreakOpportunity(start) = %d, want %d", got, want)
	}
}

// TestLazyLineBreakIteratorPreviousBreakOpportunity:
// LazyLineBreakIterator::PreviousBreakOpportunity (text_break_iterator.cc
// :460-484 @ a9f50e52): the opportunity at or before an offset, no lower
// than min.
func TestLazyLineBreakIteratorPreviousBreakOpportunity(t *testing.T) {
	const text = "ab cd 联合"
	it := NewLazyLineBreakIterator(text, "", LineBreakNormal)
	tests := []struct{ offset, min, want int }{
		{len(text), 0, len(text)},
		{len("ab cd 联"), 0, len("ab cd 联")},
		{len("ab cd "), 0, len("ab cd ")},
		{len("ab cd"), 0, len("ab ")},
		{len("ab c"), 0, len("ab ")},
		{len("ab"), 0, 0},
		{len("ab cd"), len("ab c"), len("ab c")},
	}
	for _, tt := range tests {
		if got := it.PreviousBreakOpportunity(tt.offset, tt.min); got != tt.want {
			t.Errorf("PreviousBreakOpportunity(%d, %d) = %d, want %d", tt.offset, tt.min, got, tt.want)
		}
	}
	if got, want := it.NextBreakOpportunityUpTo(len("ab c"), len("ab cd")), len("ab cd"); got != want {
		t.Errorf("NextBreakOpportunityUpTo = %d, want %d", got, want)
	}
}

// TestLazyLineBreakIteratorKeepAll: word-break: keep-all keeps letters and
// digits together, a combining mark counting as the letter it follows, but
// not the characters of scripts that break without spaces (class SA)
// (ShouldKeepAfterKeepAll, text_break_iterator.cc:157-165 @ a9f50e52).
func TestLazyLineBreakIteratorKeepAll(t *testing.T) {
	const text = "標\u3099準1"
	matchLineBreaks(t, text, []int{2, 3, 4}, LineBreakNormal)
	matchLineBreaks(t, text, []int{4}, LineBreakKeepAll)
}

// TestLazyLineBreakIteratorChineseParagraph is the paragraph of
// css-text-decor/text-emphasis-punctuation-2.html: a line breaks between
// two ideographs, never before closing punctuation and never after opening
// punctuation (UAX #14 LB13, LB14, LB21).
func TestLazyLineBreakIteratorChineseParagraph(t *testing.T) {
	const text = "1948年12月10日，联合国大会通过并颁布《世界人权宣言》。这一具有历史意义的《宣言》颁布后，" +
		"大会要求所有会员国广为宣传，并且“不分国家或领土的政治地位,主要在各级学校和其他教育机构加以传播、" +
		"展示、阅读和阐述。”《宣言》全文如下："
	for _, locale := range []string{"zh", ""} {
		it := NewLazyLineBreakIterator(text, locale, LineBreakNormal)
		breakable := func(before string) bool {
			t.Helper()
			at := strings.Index(text, before)
			if at < 0 {
				t.Fatalf("%q is not in the paragraph", before)
			}
			_, size := utf8.DecodeRuneInString(before)
			return it.IsBreakable(at + size)
		}
		// Each pair is two adjacent characters; the question is the break
		// between them.
		for _, pair := range []string{"联合", "合国", "，联", "。这", "8年", "年1"} {
			if !breakable(pair) {
				t.Errorf("locale %q: no break inside %q", locale, pair)
			}
		}
		for _, pair := range []string{
			"日，", "言》", "》。", "播、", "下：", "述。", "。”", // before closing punctuation
			"《世", "“不", // after opening punctuation
			"19", "位,", // digits; an ASCII comma
		} {
			if breakable(pair) {
				t.Errorf("locale %q: a break inside %q", locale, pair)
			}
		}
	}

	// Chinese and Japanese text may break before U+201C and after U+201D
	// (they are opening and closing punctuation there), and so may any text
	// between East Asian characters (LB19a).
	it := NewLazyLineBreakIterator(text, "zh", LineBreakNormal)
	if at := strings.Index(text, "“"); !it.IsBreakable(at) {
		t.Errorf("zh: no break before U+201C after an ideograph")
	}
	if at := strings.Index(text, "《宣言》全文"); !it.IsBreakable(at) {
		t.Errorf("zh: no break after U+201D before U+300A")
	}
}

// TestIsBreakableSpace: LazyLineBreakIterator::IsBreakableSpace
// (text_break_iterator.h:203-205 @ a9f50e52).
func TestIsBreakableSpace(t *testing.T) {
	for _, r := range " \t\n" {
		if !IsBreakableSpace(r) {
			t.Errorf("IsBreakableSpace(%q) = false", r)
		}
	}
	for _, r := range "\r\u00a0\u3000a" {
		if IsBreakableSpace(r) {
			t.Errorf("IsBreakableSpace(%q) = true", r)
		}
	}
}

// TestLazyLineBreakIteratorLineBreakRules: the tailorings of ICU's rule
// files for the line-break levels and the languages (see lineBreakRules
// and tailoredLineBreakCharacter), and how the tailored characters meet
// the rules about combining marks, the joiner and quotation marks.
func TestLazyLineBreakIteratorLineBreakRules(t *testing.T) {
	type breakCase struct {
		text       string // with a | at the position asked about
		locale     string
		strictness LineBreakStrictness
		want       bool
	}
	tests := []breakCase{
		{"あ|々", "en", LineBreakStrictnessDefault, false},
		{"あ|々", "en", LineBreakStrictnessLoose, true},
		{"あ|々", "ja", LineBreakStrictnessLoose, true},
		{"あ|々", "ja", LineBreakStrictnessStrict, false},
		{"あ|〜", "en", LineBreakStrictnessDefault, false},
		{"あ|〜", "zh-Hans", LineBreakStrictnessDefault, true},
		{"あ|〜", "ja", LineBreakStrictnessDefault, false},
		{"あ|〜", "ja", LineBreakStrictnessNormal, true},
		{"あ|〜", "ja", LineBreakStrictnessStrict, false},
		{"あ|ぁ", "en", LineBreakStrictnessDefault, true},
		{"あ|ぁ", "en", LineBreakStrictnessStrict, false},
		// Korean has the rules of Chinese and Japanese when normal or
		// loose, and their quotation marks even when strict.
		{"あ|〜", "ko", LineBreakStrictnessDefault, false},
		{"あ|〜", "ko", LineBreakStrictnessNormal, true},
		{"あ|々", "ko-KR", LineBreakStrictnessLoose, true},
		{"가|”a", "ko", LineBreakStrictnessDefault, false},
		{"가|”a", "ko", LineBreakStrictnessStrict, false},
		{"”|가", "ko", LineBreakStrictnessStrict, true},
		{"”|가", "ja", LineBreakStrictnessStrict, false},
		{"”|가", "en", LineBreakStrictnessNormal, false},
		// A character taken out of class NS is in no class: it is not an
		// ideograph that a currency or percent sign holds on to.
		{"$|々", "en", LineBreakStrictnessLoose, true},
		{"$|々", "en", LineBreakStrictnessDefault, false},
		{"$|あ", "en", LineBreakStrictnessLoose, false},
		{"々|%", "en", LineBreakStrictnessLoose, true},
		{"あ|%", "en", LineBreakStrictnessLoose, false},
		// A combining mark is part of the character before it; no break
		// after a zero width joiner (LB8a).
		{"々\u3099|%", "en", LineBreakStrictnessLoose, true},
		{"あ\u3099|%", "en", LineBreakStrictnessLoose, false},
		{"$\u0301|々", "en", LineBreakStrictnessLoose, true},
		{"$\u0E31|々", "en", LineBreakStrictnessLoose, true}, // a mark of class SA
		{"$\u200D|々", "en", LineBreakStrictnessLoose, false},
		{"々\u200D|%", "en", LineBreakStrictnessLoose, false},
		// Between East Asian characters a line may break before an opening
		// quotation mark and after a closing one (LB19a); U+203C is not
		// East Asian, in or out of class NS.
		{"あ|‘あ", "zh", LineBreakStrictnessLoose, true},
		{"‼|‘あ", "zh", LineBreakStrictnessLoose, false},
		{"あ’|‼", "zh", LineBreakStrictnessLoose, false},
		{"あ|‼", "zh", LineBreakStrictnessLoose, true},
		{"あ|‼", "zh", LineBreakStrictnessNormal, false},
		{"가”|a", "ko", LineBreakStrictnessStrict, true},
		{"가”|a", "ko", LineBreakStrictnessDefault, false},
		// A locale may be written with an underscore, as ICU reads it.
		{"あ|〜", "zh_CN", LineBreakStrictnessDefault, true},
		{"”|가", "ko_KR", LineBreakStrictnessStrict, true},
		// Loose breaks between two characters of class IN, in every
		// language (line_loose.txt:346, line_loose_cj.txt:359).
		{"…|…", "ja", LineBreakStrictnessLoose, true},
		{"…|…", "en", LineBreakStrictnessLoose, true},
		{"…|…", "ja", LineBreakStrictnessNormal, false},
		{"…|…", "ja", LineBreakStrictnessStrict, false},
		{"‥|‥", "ja", LineBreakStrictnessLoose, true},
		{"‥|‥", "en", LineBreakStrictnessLoose, true},
		{"‥|‥", "ja", LineBreakStrictnessNormal, false},
		{"‥|‥", "ja", LineBreakStrictnessStrict, false},
		{"…\u0301|…", "ja", LineBreakStrictnessLoose, true},
		{"…\u200D|…", "ja", LineBreakStrictnessLoose, false},
		{"あ|…", "ja", LineBreakStrictnessLoose, false},
		{"(|……", "ja", LineBreakStrictnessLoose, false},
		{"……|)", "ja", LineBreakStrictnessLoose, false},
		// Loose Chinese and Japanese take U+FF01 and U+FF1F out of class
		// EX (line_loose_cj.txt:58-59).
		{"！|？", "ja", LineBreakStrictnessLoose, true},
		{"a|！", "ja", LineBreakStrictnessLoose, true},
		{"1|！", "ja", LineBreakStrictnessLoose, true},
		{"$|！", "ja", LineBreakStrictnessLoose, true},
		{"！|%", "ja", LineBreakStrictnessLoose, true},
		{"$\u0301|！", "ja", LineBreakStrictnessLoose, true},
		{"！\u0301|%", "ja", LineBreakStrictnessLoose, true},
		{"あ\u200D|！", "ja", LineBreakStrictnessLoose, false},
		{"(|！", "ja", LineBreakStrictnessLoose, false},
		{"「|！", "ja", LineBreakStrictnessLoose, false},
		{"“|！", "ja", LineBreakStrictnessLoose, false},
		{"！|」", "ja", LineBreakStrictnessLoose, false},
		{"！|)", "ja", LineBreakStrictnessLoose, false},
		// An ideograph lets go of a hyphen of class HH
		// (line_loose_cj.txt:338-339).
		{"ぁ|‐", "ja", LineBreakStrictnessLoose, true},
		{"あ\u3099|‐", "ja", LineBreakStrictnessLoose, true},
		{"あ\u200D|‐", "ja", LineBreakStrictnessLoose, false},
		{"あ|-", "ja", LineBreakStrictnessLoose, false},
		{"a|‐", "ja", LineBreakStrictnessLoose, false},
		{"1|‐", "ja", LineBreakStrictnessLoose, false},
		{"‼|‐", "ja", LineBreakStrictnessLoose, false},
		{"€|‐", "ja", LineBreakStrictnessLoose, false},
		{"“|‐", "ja", LineBreakStrictnessLoose, false},
		// The hyphen it lets go of then follows a break, so it stays with a
		// letter after it (LB20a, line_loose_cj.txt:319).
		{"あ‐|a", "ja", LineBreakStrictnessLoose, false},
		{"漢–|a", "ja", LineBreakStrictnessLoose, false},
		{"あ‐|א", "ja", LineBreakStrictnessLoose, false},
		{"あ‐|ก", "ja", LineBreakStrictnessLoose, false},
		{"あ‐|§", "ja", LineBreakStrictnessLoose, false},
		{"あ‐\u0301|a", "ja", LineBreakStrictnessLoose, false},
		{"あ‐|あ", "ja", LineBreakStrictnessLoose, true},
		{"あ‐|1", "ja", LineBreakStrictnessLoose, true},
		{"あ‐|a", "ja", LineBreakStrictnessNormal, true},
		{"あ‐|a", "en", LineBreakStrictnessLoose, true},
		// The East Asian postfixes are not held by an ideograph, the end of
		// a number or a Hangul syllable (LB23a, LB25, LB27;
		// line_loose_cj.txt:78-79).
		{"1|％", "ja", LineBreakStrictnessLoose, true},
		{"1,|‰", "ja", LineBreakStrictnessLoose, true},
		{"1.5|‰", "ja", LineBreakStrictnessLoose, true},
		{"(1)|‰", "ja", LineBreakStrictnessLoose, true},
		{"1\u0301|‰", "ja", LineBreakStrictnessLoose, true},
		{"1\u200D|‰", "ja", LineBreakStrictnessLoose, false},
		{"€|‰", "ja", LineBreakStrictnessLoose, true},
		{"々|‰", "ja", LineBreakStrictnessLoose, true},
		{"a|‰", "ja", LineBreakStrictnessLoose, false},
		{"‰|a", "ja", LineBreakStrictnessLoose, false},
		{"‰|1", "ja", LineBreakStrictnessLoose, false},
		{"(|‰", "ja", LineBreakStrictnessLoose, false},
		{"“|‰", "ja", LineBreakStrictnessLoose, false},
		{"‰|)", "ja", LineBreakStrictnessLoose, false},
		{"1|%", "ja", LineBreakStrictnessLoose, false},
		{"あ|%", "ja", LineBreakStrictnessLoose, false},
		{"あ|¢", "ja", LineBreakStrictnessLoose, false},
		// Nor do the East Asian prefixes hold what follows them, but they
		// still end a number (line_loose_cj.txt:80-81, :388-389).
		{"€|a", "ja", LineBreakStrictnessLoose, true},
		{"€|(1", "ja", LineBreakStrictnessLoose, true},
		{"€|%", "ja", LineBreakStrictnessLoose, true},
		{"€|！", "ja", LineBreakStrictnessLoose, true},
		{"€|々", "ja", LineBreakStrictnessLoose, true},
		{"€\u0301|あ", "ja", LineBreakStrictnessLoose, true},
		{"€\u200D|あ", "ja", LineBreakStrictnessLoose, false},
		{"1|€", "ja", LineBreakStrictnessLoose, false},
		{"1,|€", "ja", LineBreakStrictnessLoose, false},
		{"(1)|€", "ja", LineBreakStrictnessLoose, false},
		{"1”|€", "ja", LineBreakStrictnessLoose, false},
		{"1\u0301|€", "ja", LineBreakStrictnessLoose, false},
		{"1|￥", "ja", LineBreakStrictnessLoose, false},
		{"(|€", "ja", LineBreakStrictnessLoose, false},
		{"€|)", "ja", LineBreakStrictnessLoose, false},
		{"€|”", "ja", LineBreakStrictnessLoose, false},
		{"$|あ", "ja", LineBreakStrictnessLoose, false},
		{"£|あ", "ja", LineBreakStrictnessLoose, false},
		{"€|가", "ko", LineBreakStrictnessLoose, true},
		{"あ|！", "zh-Hans", LineBreakStrictnessLoose, true},
	}
	// These break under the loose rules of Chinese and Japanese only.
	for _, text := range []string{
		"あ|！", "あ|？", // class EX
		"あ|‐", "漢|–", // hyphens of class HH
		"あ|°", "あ|‰", "あ|′", "あ|％", "あ|￠", "1|‰", "가|‰", // postfixes
		"€|あ", "№|あ", "＄|あ", "￡|あ", "￥|あ", "¤|あ", "±|あ", "€|1", "a|€", // prefixes
	} {
		tests = append(tests,
			breakCase{text, "ja", LineBreakStrictnessLoose, true},
			breakCase{text, "en", LineBreakStrictnessLoose, false},
			breakCase{text, "ja", LineBreakStrictnessNormal, false},
			breakCase{text, "ja", LineBreakStrictnessStrict, false})
	}
	for _, tt := range tests {
		before, after, _ := strings.Cut(tt.text, "|")
		it := NewLazyLineBreakIterator(before+after, tt.locale, LineBreakNormal)
		it.SetStrictness(tt.strictness)
		if got := it.IsBreakable(len(before)); got != tt.want {
			t.Errorf("%q locale %q strictness %d: IsBreakable = %v, want %v", tt.text, tt.locale, tt.strictness, got, tt.want)
		}
	}
}

// TestLineBreakClassOf: the generated Line_Break classes (LineBreak.txt),
// the values of its @missing lines included.
func TestLineBreakClassOf(t *testing.T) {
	tests := []struct {
		r    rune
		want lineBreakClass
	}{
		{'a', lineBreakAL}, {'1', lineBreakNU}, {' ', lineBreakSP}, {'-', lineBreakHY},
		{'|', lineBreakBA}, {'\u00AD', lineBreakBA}, {'\u1361', lineBreakBA},
		{'\u2010', lineBreakHH}, {'\u3042', lineBreakID}, {'\u30FC', lineBreakCJ},
		{'\u0E01', lineBreakSA}, {'\U0001F000', lineBreakID}, {'\u4E00', lineBreakID}, {'\u3099', lineBreakCM},
		{'\u20C1', lineBreakPR},     // unassigned, in the currency block
		{'\U0002FFFD', lineBreakID}, // unassigned, in an ideographic plane
		{'\U000E0080', lineBreakXX}, // unassigned
		{'\U0010FFFF', lineBreakXX},
	}
	for _, tt := range tests {
		if got := lineBreakClassOf(tt.r); got != tt.want {
			t.Errorf("lineBreakClassOf(%U) = %d, want %d", tt.r, got, tt.want)
		}
	}
}
