package text

import "testing"

type smallCapsRunCase = textRun[SmallCapsBehavior]

// The cases of SmallCapsIteratorTest, under Blink's names
// (platform/fonts/small_caps_iterator_test.cc:61-111 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSmallCapsIterator(t *testing.T) {
	for _, tc := range []struct {
		name string
		runs []smallCapsRunCase
	}{
		{"Empty", nil},
		{"UppercaseA", []smallCapsRunCase{
			{"A", SmallCapsSameCase},
		}},
		{"LowercaseA", []smallCapsRunCase{
			{"a", SmallCapsUppercaseNeeded},
		}},
		{"UppercaseLowercaseA", []smallCapsRunCase{
			{"A", SmallCapsSameCase},
			{"a", SmallCapsUppercaseNeeded},
		}},
		{"UppercasePunctuationMixed", []smallCapsRunCase{
			{"AAA??", SmallCapsSameCase},
		}},
		{"LowercasePunctuationMixed", []smallCapsRunCase{
			{"aaa", SmallCapsUppercaseNeeded},
			{"===", SmallCapsSameCase},
		}},
		{"LowercasePunctuationInterleaved", []smallCapsRunCase{
			{"aaa", SmallCapsUppercaseNeeded},
			{"===", SmallCapsSameCase},
			{"bbb", SmallCapsUppercaseNeeded},
		}},
		{"Japanese", []smallCapsRunCase{
			{"ほへと", SmallCapsSameCase},
		}},
		{"Armenian", []smallCapsRunCase{
			{"աբգդ", SmallCapsUppercaseNeeded},
			{"ԵԶԷԸ", SmallCapsSameCase},
		}},
		{"CombiningCharacterSequence", []smallCapsRunCase{
			{"e\u0300u\u0308", SmallCapsUppercaseNeeded},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkRuns(t, tc.runs, func(text string) consumer[SmallCapsBehavior] { return NewSmallCapsIterator(text).Consume })
		})
	}
}

func TestSmallCapsIteratorCoversText(t *testing.T) {
	for _, text := range segmentationTexts() {
		consumeRuns(t, text, NewSmallCapsIterator(text).Consume)
	}
}
