package text

import (
	"reflect"
	"testing"
	"unicode"
)

// OrientationIterator cuts text where the orientation of its characters
// under text-orientation: mixed changes, never before a grapheme extender
// (platform/fonts/orientation_iterator.cc:19-48 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestOrientationIterator(t *testing.T) {
	type run = orientationRunCase
	const keep, rotate = OrientationKeep, OrientationRotateSideways
	for _, want := range [][]run{
		nil,
		{{"ab c", rotate}},
		{{"a", rotate}, {"あ", keep}, {"b", rotate}},
		{{"あ\u3099い", keep}},
		{{"A\u0301", rotate}},
		{{"A\u20DD", rotate}}, // an extender that is upright itself
		{{"「漢」、。", keep}},     // Tr, U, Tr, Tu, Tu
		{{"Ａ１©", keep}, {"x", rotate}},
		{{"ｱｲ", rotate}}, // halfwidth Katakana
		{{"\u1820", rotate}, {"𠀀", keep}},
		// Grapheme_Extend of Unicode 17: new characters, one that was none in
		// Unicode 15, and one that no longer is.
		{{"国\u1ACF国\u1AE0国\u1B44", keep}, {"\U0001171E", rotate}},
	} {
		checkRuns(t, want, consumeOrientation)
	}
}

type orientationRunCase = textRun[RenderOrientation]

func consumeOrientation(text string) consumer[RenderOrientation] {
	return NewOrientationIterator(text).Consume
}

// The cases of OrientationIteratorTest, under Blink's names
// (platform/fonts/orientation_iterator_test.cc:62-203 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestOrientationIteratorBlinkCases(t *testing.T) {
	for _, tc := range []struct {
		name string
		runs []orientationRunCase
	}{
		{"Empty", nil},
		{"OneCharLatin", []orientationRunCase{
			{"A", OrientationRotateSideways},
		}},
		{"OneAceOfSpades", []orientationRunCase{
			{"🂡", OrientationKeep},
		}},
		{"CombiningCircle", []orientationRunCase{
			{"◌\u0301◌\u0300◌\u0308◌\u0302◌\u0304◌\u030A", OrientationKeep},
		}},
		{"OneEthiopicSyllable", []orientationRunCase{
			{"ጀ", OrientationRotateSideways},
		}},
		{"JapaneseLetterlikeEnd", []orientationRunCase{
			{"いろは", OrientationKeep},
			{"ℐℒℐℒℐℒℐℒℐℒℐℒℐℒ", OrientationRotateSideways},
		}},
		{"LetterlikeJapaneseEnd", []orientationRunCase{
			{"ℐ", OrientationRotateSideways},
			{"いろは", OrientationKeep},
		}},
		{"OneCharJapanese", []orientationRunCase{
			{"い", OrientationKeep},
		}},
		{"Japanese", []orientationRunCase{
			{"いろはにほへと", OrientationKeep},
		}},
		{"Ivs", []orientationRunCase{
			{"愉\U000E0101", OrientationKeep},
		}},
		// Unicode General Category M should be combined with the previous base
		// character, but they have their own orientation if they appear at the
		// beginning of a run.
		// http://www.unicode.org/reports/tr50/#grapheme_clusters
		// https://drafts.csswg.org/css-writing-modes-3/#vertical-orientations
		// U+0300 COMBINING GRAVE ACCENT is Mn (Mark, Nonspacing) with Rotated.
		{"MarkAtFirstCharRotated", []orientationRunCase{
			{"\u0300", OrientationRotateSideways},
		}},
		// U+20DD COMBINING ENCLOSING CIRCLE is Me (Mark, Enclosing) with Upright.
		{"MarkAtFirstCharUpright", []orientationRunCase{
			{"\u20DD", OrientationKeep},
		}},
		// U+20DD COMBINING ENCLOSING CIRCLE is Me (Mark, Enclosing) with Upright.
		// U+0300 COMBINING GRAVE ACCENT is Mn (Mark, Nonspacing) with Rotated.
		{"MarksAtFirstCharUpright", []orientationRunCase{
			{"\u20DD\u0300", OrientationKeep},
		}},
		// U+20DD COMBINING ENCLOSING CIRCLE is Me (Mark, Enclosing) with Upright.
		// U+0300 COMBINING GRAVE ACCENT is Mn (Mark, Nonspacing) with Rotated.
		{"MarksAtFirstCharUprightThenBase", []orientationRunCase{
			{"\u20DD\u0300", OrientationKeep},
			{"ABC\u20DD", OrientationRotateSideways},
		}},
		{"JapaneseLatinMixedInside", []orientationRunCase{
			{"いろはに", OrientationKeep},
			{"Abc", OrientationRotateSideways},
			{"ほへと", OrientationKeep},
		}},
		{"PunctuationJapanese", []orientationRunCase{
			{".…¡", OrientationRotateSideways},
			{"ほへと", OrientationKeep},
		}},
		{"JapaneseLatinMixedOutside", []orientationRunCase{
			{"Abc", OrientationRotateSideways},
			{"ほへと", OrientationKeep},
			{"Xyz", OrientationRotateSideways},
		}},
		// U+200D ZERO WIDTH JOINER is Rotated in UAX #50, but it joins the
		// surrounding Extended_Pictographic characters into one grapheme cluster,
		// whose orientation is decided by the cluster's first character.
		{"EmojiZwjSequence", []orientationRunCase{
			{"👩\u200D👩\u200D👧\u200D👦", OrientationKeep},
		}},
		{"EmojiZwjSequenceBetweenLatin", []orientationRunCase{
			{"ab", OrientationRotateSideways},
			{"👩\u200D❤\uFE0F\u200D💋\u200D👨", OrientationKeep},
			{"cd", OrientationRotateSideways},
		}},
		// A ZWJ that does not join two Extended_Pictographic characters keeps its
		// own Rotated orientation.
		{"ZeroWidthJoinerBetweenLatin", []orientationRunCase{
			{"a\U0000200Db", OrientationRotateSideways},
		}},
		// The ZWJ is part of the emoji's cluster, but the following "b" is not
		// Extended_Pictographic and therefore starts a new cluster.
		{"ZeroWidthJoinerAfterEmojiThenLatin", []orientationRunCase{
			{"👩\U0000200D", OrientationKeep},
			{"b", OrientationRotateSideways},
		}},
		{"JapaneseMahjonggMixed", []orientationRunCase{
			{"いろはに🀤ほへと", OrientationKeep},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) { checkRuns(t, tc.runs, consumeOrientation) })
	}

	t.Run("EmojiZwjSequenceKillSwitch", func(t *testing.T) {
		checkRuns(t, []orientationRunCase{
			{"👩", OrientationKeep}, {"\u200D", OrientationRotateSideways}, {"👦", OrientationKeep},
		}, func(text string) consumer[RenderOrientation] {
			return newOrientationIterator(text, false).Consume
		})
	})
}

// Layout still gets the runs it had: those of Blink with
// EmojiZWJVerticalOrientation disabled, by the extenders of Go's Unicode
// version. Temporary: this test goes when the shaper takes its runs from
// RunSegmenter.
func TestOrientationRunsOfLayout(t *testing.T) {
	tests := map[string][]OrientationRun{
		"👩\u200D👦": {{0, 4, OrientationKeep}, {4, 7, OrientationRotateSideways}, {7, 11, OrientationKeep}},
		"国\u1ACE国": {{0, 9, OrientationKeep}},
		"国\u1ACF国": {{0, 9, OrientationKeep}},
	}
	if !unicode.Is(unicode.Mn, 0x1ACF) { // not yet in the Unicode 15 of Go 1.26
		tests["国\u1ACF国"] = []OrientationRun{{0, 3, OrientationKeep}, {3, 6, OrientationRotateSideways}, {6, 9, OrientationKeep}}
	}
	for text, want := range tests {
		if got := OrientationRuns(text); !reflect.DeepEqual(got, want) {
			t.Errorf("%+q: got %v, want %v", text, got, want)
		}
	}
}
