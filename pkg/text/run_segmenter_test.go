package text

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"louis14/pkg/css"

	"github.com/go-text/typesetting/language"
)

// textRun is a run of the text of a test and its property.
type textRun[P any] struct {
	text     string
	property P
}

// consumer is the method Consume of an iterator.
type consumer[P any] = func() (limit int, property P, ok bool)

// consumeRuns returns the runs consume cuts text into. It fails the test
// unless each ends on a character past the one before it, and the last one at
// the end of the text.
func consumeRuns[P any](t *testing.T, text string, consume consumer[P]) []textRun[P] {
	t.Helper()
	var runs []textRun[P]
	start := 0
	for {
		limit, property, ok := consume()
		if !ok {
			if start != len(text) {
				t.Fatalf("%+.100q: the last run ends at %d of %d", text, start, len(text))
			}
			return runs
		}
		end := start
		for end < limit && end < len(text) {
			_, width := utf8.DecodeRuneInString(text[end:])
			end += width
		}
		if limit <= start || limit != end {
			t.Fatalf("%+.100q: a run ends at %d after one that ends at %d", text, limit, start)
		}
		runs = append(runs, textRun[P]{text[start:limit], property})
		start = limit
	}
}

// checkRuns checks that the iterator of newConsume cuts the text of want into
// want.
func checkRuns[P any](t *testing.T, want []textRun[P], newConsume func(text string) consumer[P]) {
	t.Helper()
	var b strings.Builder
	for _, r := range want {
		b.WriteString(r.text)
	}
	text := b.String()
	if got := consumeRuns(t, text, newConsume(text)); !reflect.DeepEqual(got, want) {
		t.Errorf("%+.100q: got %.2000s, want %.2000s", text, fmt.Sprintf("%+v", got), fmt.Sprintf("%+v", want))
	}
}

// segmenterRunCase is a run of the text of a test and the properties expected
// of it.
type segmenterRunCase struct {
	text        string
	script      language.Script
	orientation RenderOrientation
	priority    FontFallbackPriority
}

func segmenterRuns(t *testing.T, text string, orientation css.FontOrientation) []segmenterRunCase {
	t.Helper()
	segmenter := NewRunSegmenter(text, orientation)
	end := 0
	var runs []segmenterRunCase
	for _, run := range consumeRuns(t, text, func() (int, RunSegmenterRange, bool) {
		r, ok := segmenter.Consume()
		if ok && r.Start != end {
			t.Fatalf("%+q: a run starts at %d after one that ends at %d", text, r.Start, end)
		}
		end = r.End
		return r.End, r, ok
	}) {
		r := run.property
		runs = append(runs, segmenterRunCase{run.text, r.Script, r.RenderOrientation, r.FontFallbackPriority})
	}
	return runs
}

// The cases of RunSegmenterTest, under Blink's names
// (platform/fonts/shaping/run_segmenter_test.cc:88-315 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestRunSegmenter(t *testing.T) {
	const mixed, horizontal = css.FontOrientationVerticalMixed, css.FontOrientationHorizontal
	for _, tc := range []struct {
		name        string
		orientation css.FontOrientation
		runs        []segmenterRunCase
	}{
		{"Empty", mixed, nil},
		{"LatinPunctuationSideways", mixed, []segmenterRunCase{
			{"Abc.;?Xyz", language.Latin, OrientationRotateSideways, FontFallbackPriorityText},
		}},
		{"OneSpace", mixed, []segmenterRunCase{
			{" ", language.Common, OrientationRotateSideways, FontFallbackPriorityText},
		}},
		{"ArabicHangul", mixed, []segmenterRunCase{
			{"نص", language.Arabic, OrientationRotateSideways, FontFallbackPriorityText},
			{"키스의", language.Hangul, OrientationKeep, FontFallbackPriorityText},
		}},
		{"JapaneseHindiEmojiMix", mixed, []segmenterRunCase{
			{"百家姓", language.Han, OrientationKeep, FontFallbackPriorityText},
			{"ऋष\u093Fय\u094B\u0902", language.Devanagari, OrientationRotateSideways, FontFallbackPriorityText},
			{"🌱🌲🌳🌴", language.Devanagari, OrientationKeep, FontFallbackPriorityEmojiEmoji},
			{"百家姓", language.Han, OrientationKeep, FontFallbackPriorityText},
			{"🌱🌲", language.Han, OrientationKeep, FontFallbackPriorityEmojiEmoji},
		}},
		{"CombiningCircle", horizontal, []segmenterRunCase{
			{"◌\u0301◌\u0300◌\u0308◌\u0302◌\u0304◌\u030A", language.Latin, OrientationKeep, FontFallbackPriorityText},
		}},
		{"HangulSpace", mixed, []segmenterRunCase{
			{"키스의", language.Hangul, OrientationKeep, FontFallbackPriorityText},
			{" ", language.Hangul, OrientationRotateSideways, FontFallbackPriorityText},
			{"고유조건은", language.Hangul, OrientationKeep, FontFallbackPriorityText},
		}},
		{"TechnicalCommonUpright", mixed, []segmenterRunCase{
			{"⌀⌁⌂", language.Common, OrientationKeep, FontFallbackPriorityText},
		}},
		{"PunctuationCommonSideways", mixed, []segmenterRunCase{
			{".…¡", language.Common, OrientationRotateSideways, FontFallbackPriorityText},
		}},
		{"JapanesePunctuationMixedInside", mixed, []segmenterRunCase{
			{"いろはに", language.Hiragana, OrientationKeep, FontFallbackPriorityText},
			{".…¡", language.Hiragana, OrientationRotateSideways, FontFallbackPriorityText},
			{"ほへと", language.Hiragana, OrientationKeep, FontFallbackPriorityText},
		}},
		{"JapanesePunctuationMixedInsideHorizontal", horizontal, []segmenterRunCase{
			{"いろはに.…¡ほへと", language.Hiragana, OrientationKeep, FontFallbackPriorityText},
		}},
		{"PunctuationDevanagariCombining", horizontal, []segmenterRunCase{
			{"क+\u0947", language.Devanagari, OrientationKeep, FontFallbackPriorityText},
		}},
		{"EmojiZwjSequences", horizontal, []segmenterRunCase{
			{"👩\u200D👩\u200D👧\u200D👦👩\u200D❤\uFE0F\u200D💋\u200D👨", language.Latin, OrientationKeep, FontFallbackPriorityEmojiEmoji},
			{"abcd", language.Latin, OrientationKeep, FontFallbackPriorityText},
			{"👩\u200D👩", language.Latin, OrientationKeep, FontFallbackPriorityEmojiEmoji},
			{"\U0000200D\u200Defg", language.Latin, OrientationKeep, FontFallbackPriorityText},
		}},
		{"EmojiZwjSequencesVerticalMixed", mixed, []segmenterRunCase{
			{"👩\u200D👩\u200D👧\u200D👦👩\u200D❤\uFE0F\u200D💋\u200D👨", language.Common, OrientationKeep, FontFallbackPriorityEmojiEmoji},
		}},
		{"JapaneseLetterlikeEnd", mixed, []segmenterRunCase{
			{"いろは", language.Hiragana, OrientationKeep, FontFallbackPriorityText},
			{"ℐℒℐℒℐℒℐℒℐℒℐℒℐℒ", language.Hiragana, OrientationRotateSideways, FontFallbackPriorityText},
		}},
		{"JapaneseCase", mixed, []segmenterRunCase{
			{"いろは", language.Hiragana, OrientationKeep, FontFallbackPriorityText},
			{"aaAA", language.Latin, OrientationRotateSideways, FontFallbackPriorityText},
			{"いろは", language.Hiragana, OrientationKeep, FontFallbackPriorityText},
		}},
		{"DingbatsMiscSymbolsModifier", horizontal, []segmenterRunCase{
			{"⛹🏻✍🏻✊🏼", language.Common, OrientationKeep, FontFallbackPriorityEmojiEmoji},
		}},
		{"ArmenianCyrillicCase", horizontal, []segmenterRunCase{
			{"աբգ", language.Armenian, OrientationKeep, FontFallbackPriorityText},
			{"αβγ", language.Greek, OrientationKeep, FontFallbackPriorityText},
			{"ԱԲԳ", language.Armenian, OrientationKeep, FontFallbackPriorityText},
		}},
		{"EmojiSubdivisionFlags", horizontal, []segmenterRunCase{
			{"🏴\U000E0067\U000E0062\U000E0077\U000E006C\U000E0073\U000E007F🏴\U000E0067\U000E0062\U000E0073\U000E0063\U000E0074\U000E007F🏴\U000E0067\U000E0062" +
				"\U000E0065\U000E006E\U000E0067\U000E007F", language.Common, OrientationKeep, FontFallbackPriorityEmojiEmoji},
		}},
		{"NonEmojiPresentationSymbols", horizontal, []segmenterRunCase{
			{"\U00002626\U0000262a\U00002638\U0000271d\U00002721\U00002627" +
				"\U00002628\U00002629\U0000262b\U0000262c\U00002670" +
				"\U00002671\U0000271f\U00002720", language.Common, OrientationKeep, FontFallbackPriorityText},
		}},
		{"CjkBracketsAfterLatinLetter", horizontal, []segmenterRunCase{
			{"A", language.Latin, OrientationKeep, FontFallbackPriorityText},
			{"\u300C\u56FD\u300D", language.Han, OrientationKeep, FontFallbackPriorityText},
		}},
		{"CjkBracketsAfterLatinParenthesis", horizontal, []segmenterRunCase{
			{"A(", language.Latin, OrientationKeep, FontFallbackPriorityText},
			{"\u300C\u56FD\u300D", language.Han, OrientationKeep, FontFallbackPriorityText},
			{")", language.Latin, OrientationKeep, FontFallbackPriorityText},
		}},
		{"CjkBracketsWithLatinParenthesisInside", horizontal, []segmenterRunCase{
			{"A", language.Latin, OrientationKeep, FontFallbackPriorityText},
			{"\u300C\u56FD(", language.Han, OrientationKeep, FontFallbackPriorityText},
			{"A", language.Latin, OrientationKeep, FontFallbackPriorityText},
			{")\u300D", language.Han, OrientationKeep, FontFallbackPriorityText},
		}},
		{"CjkBracketsAfterUnmatchingLatinParenthesis", horizontal, []segmenterRunCase{
			{"A((", language.Latin, OrientationKeep, FontFallbackPriorityText},
			{"\u300C\u56FD\u300D", language.Han, OrientationKeep, FontFallbackPriorityText},
			{")", language.Latin, OrientationKeep, FontFallbackPriorityText},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			for _, r := range tc.runs {
				b.WriteString(r.text)
			}
			if got := segmenterRuns(t, b.String(), tc.orientation); !reflect.DeepEqual(got, tc.runs) {
				t.Errorf("got %+v, want %+v", got, tc.runs)
			}
		})
	}
}

// segmentationTexts returns every sequence of three, and random longer ones,
// of pieces that end runs or extend them.
func segmentationTexts() []string {
	pieces := []string{
		"a", " ", "1", "(", ")", "[", "]", "é", "\u0301", "\u0951", "क", "ب", "\u064B", "\u0640",
		"国", "あ", "ア", "「", "」", "（", "）", "。", "ー", "한",
		"☎", "⌚", "👩", "🏻", "🇺", "🏴", "\u200D", "\uFE0E", "\uFE0F", "\u20E3", "\u20E0",
		"#", "\U000E0067", "\U000E007F", "𠀀", "\U000E0100", "\uFFFD",
		"\xFF", "\xE3\x81", "\xED\xA0\x80", "\x80",
	}
	var texts []string
	for _, a := range pieces {
		for _, b := range pieces {
			for _, c := range pieces {
				texts = append(texts, a+b+c)
			}
		}
	}
	random := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		var b strings.Builder
		for range 4 + random.IntN(12) {
			b.WriteString(pieces[random.IntN(len(pieces))])
		}
		texts = append(texts, b.String())
	}
	return texts
}

// A run of the segmenter ends where a run of one of its iterators does, and
// has the properties of the runs it is in. Only mixed vertical text has runs
// by orientation (RunSegmenter::RunSegmenter,
// platform/fonts/shaping/run_segmenter.cc:17-26 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestRunSegmenterCombinesIterators(t *testing.T) {
	for _, text := range segmentationTexts() {
		scripts := consumeRuns(t, text, NewScriptRunIterator(text).Consume)
		symbols := consumeRuns(t, text, NewSymbolsIterator(text).Consume)
		for _, orientation := range []css.FontOrientation{
			css.FontOrientationHorizontal, css.FontOrientationVerticalRotated,
			css.FontOrientationVerticalMixed, css.FontOrientationVerticalUpright,
		} {
			orientations := []orientationRunCase{{text, OrientationKeep}}
			if orientation == css.FontOrientationVerticalMixed {
				orientations = consumeRuns(t, text, NewOrientationIterator(text).Consume)
			}
			got := segmenterRuns(t, text, orientation)
			if want := combineRuns(text, scripts, orientations, symbols); !slices.Equal(got, want) {
				t.Fatalf("%+q, orientation %d: got %+v, want %+v", text, orientation, got, want)
			}
		}
	}
}

// combineRuns cuts text at the end of every run of the three lists.
func combineRuns(text string, scripts []scriptRunCase, orientations []orientationRunCase, symbols []symbolsRunCase) []segmenterRunCase {
	var runs []segmenterRunCase
	scriptEnd, orientationEnd, symbolsEnd := 0, 0, 0
	var run segmenterRunCase
	for start := 0; start < len(text); {
		if start == scriptEnd {
			run.script, scriptEnd = scripts[0].property, start+len(scripts[0].text)
			scripts = scripts[1:]
		}
		if start == orientationEnd {
			run.orientation, orientationEnd = orientations[0].property, start+len(orientations[0].text)
			orientations = orientations[1:]
		}
		if start == symbolsEnd {
			run.priority, symbolsEnd = symbols[0].property, start+len(symbols[0].text)
			symbols = symbols[1:]
		}
		end := min(scriptEnd, orientationEnd, symbolsEnd)
		run.text = text[start:end]
		runs = append(runs, run)
		start = end
	}
	return runs
}

// The iterators allocate for themselves, not for each character or run.
func TestSegmentationAllocations(t *testing.T) {
	const piece = "abc (国「あ」) 1\u0301👩\u200D👩 ☎\uFE0F ब\u0951 "
	allocations := func(n int) float64 {
		text := strings.Repeat(piece, n)
		return testing.AllocsPerRun(5, func() {
			segmenter := NewRunSegmenter(text, css.FontOrientationVerticalMixed)
			runs := 0
			for {
				if _, ok := segmenter.Consume(); !ok {
					break
				}
				runs++
			}
			if runs < n {
				t.Fatalf("%d runs", runs)
			}
		})
	}
	if short, long := allocations(10), allocations(1000); long > short {
		t.Errorf("%v allocations for a long text, %v for a short one", long, short)
	}
}
