package text

import (
	"strings"
	"testing"
)

// The sentences marked rbbitst.txt are from ICU's test data, as those of
// dictionary_break_engine_test.go are: source/test/testdata/rbbitst.txt of
// chromium/deps/icu @ d578f2e8b7bd5938e21cfb6bf15c079e0aa5b738, under the
// licence in brkitr/LICENSE.

// word-break: auto-phrase breaks Japanese between phrases: Blink asks ICU for
// the line break iterator of "ja@lw=phrase"
// (LazyLineBreakIterator::LocaleWithKeyword, platform/text/
// text_break_iterator.h:274-288 @ a9f50e52, :264-280 @ feb46ee8), whose rules
// keep kana and ideographs together as letters (rules/line_phrase_cj.txt:
// 93-113 @ d578f2e8) and whose CjkBreakEngine divides them with
// MlBreakEngine (source/common/dictbe.cpp:1266-1272, source/common/mlbe.cpp
// @ d578f2e8). Chromium's ICU is built with that engine
// (UCONFIG_USE_ML_PHRASE_BREAKING, BUILD.gn:82 @ d578f2e8).
func TestPhraseLineBreaks(t *testing.T) {
	for _, want := range []string{
		// The <lineML> tests of rbbitst.txt:1908-1923.
		"９月に•東京から•友達が•遊びに•来た",
		"る•文字•「そうだ、•京都」",
		"生\U0001B05B\U0001B0A6\u3099を•いただく。",
		"中国の•携帯は•約•５００元から•５０００元です",
		"しかも•ロゴが•Ｕｎｉｃｏｄｅ！！",
		"バッテリーを•長持ちさせ、•充電を•最適化します",
		"データの•コピー、•スマートフォンでの•お支払いなど",
		// TEST_F(TextBreakIteratorTest, Phrase), platform/text/
		// text_break_iterator_test.cc:251-257 @ a9f50e52.
		"今日は•よい•天気です。",
		"あなたに•寄り添う•最先端の•テクノロジー。",
		// The text of the tests of css-text/word-break/auto-phrase.
		"楽しい•ドライブ。",
		"東京へ•行きましょう。",
		"楽しい•ドライブ、•楽しい•ドライブ。",
	} {
		checkLineBreaks(t, want, "ja", LineBreakPhrase)
	}
}

// A phrase ends where the kana and ideographs do: before a letter, a digit
// or opening punctuation, and what follows closing punctuation starts one
// (fDigitOrOpenPunctuationOrAlphabetSet and fClosePunctuationSet,
// MlBreakEngine::divideUpRange, source/common/mlbe.cpp:98-128 @ d578f2e8).
// A space, and punctuation the rules break after, are breaks as ever.
func TestPhraseLineBreaksInMixedText(t *testing.T) {
	for _, want := range []string{
		"これは•Testです",
		"価格は•100円です",
		"東京 •大阪",
		"今日は、•晴れ。•明日は•雨！",
		"(東京)•大阪",
		"東京•(大阪)",
		"Hello,•世界",
		"私の•名前は•中野です •abc •def",
		"本を•読む\n•本を•読む",
		"ドラ\u200B•イブ",
	} {
		checkLineBreaks(t, want, "ja", LineBreakPhrase)
	}
}

// The model is of text in NFKC: the engine divides the normalized text and
// maps each break back to the character it comes from
// (CjkBreakEngine::divideUpDictionaryRange, source/common/dictbe.cpp:1189-1235
// @ d578f2e8). ㌀ is アパート, and no break is inside it; the halfwidth voiced
// mark is one character with its kana. The rules break after the halfwidth
// ｰ, which is no letter to them (class CJ, and not in $dictionary).
func TestPhraseLineBreaksOfTextNotNormalized(t *testing.T) {
	checkLineBreaks(t, "私は•㌀に•住んでいます", "ja", LineBreakPhrase)
	checkLineBreaks(t, "ﾃﾞｰ•ﾀの•ｺﾋﾟｰ", "ja", LineBreakPhrase)
}

// line-break chooses the rules the phrases are found in: ICU has three rule
// files for them, and the strict one is the default too (data/brkitr/
// ja.txt:6-13 @ d578f2e8). U+301C breaks before under normal and loose
// ($NSX, rules/line_normal_phrase_cj.txt:65-66 @ d578f2e8), U+30FB under
// loose only (rules/line_loose_phrase_cj.txt:76-77 @ d578f2e8).
func TestPhraseLineBreaksByStrictness(t *testing.T) {
	for _, tc := range []struct {
		strictness LineBreakStrictness
		want       []string
	}{
		{LineBreakStrictnessDefault, []string{"東京〜•大阪を•見る", "東京・•大阪を•見る"}},
		{LineBreakStrictnessStrict, []string{"東京〜•大阪を•見る", "東京・•大阪を•見る"}},
		{LineBreakStrictnessNormal, []string{"東京•〜•大阪を•見る", "東京・•大阪を•見る"}},
		{LineBreakStrictnessLoose, []string{"東京•〜•大阪を•見る", "東京•・•大阪を•見る"}},
	} {
		for _, want := range tc.want {
			text := strings.ReplaceAll(want, "•", "")
			it := NewLazyLineBreakIterator(text, "ja", LineBreakPhrase)
			it.SetStrictness(tc.strictness)
			checkIteratorLineBreaks(t, it, text, want)
		}
	}
}

// Korean has the phrase rules too, in which the syllables are letters, so
// that a line breaks at the spaces only (data/brkitr/ko.txt:6-13 @ d578f2e8).
// ICU has no dictionary for Hangul (data/brkitr/root.txt:16-24 @ d578f2e8),
// so nothing
// divides it further; kana and ideographs are divided as in Japanese.
//
// The sentences are the <line> tests of "ko@lw=phrase" and of "ko",
// rbbitst.txt:1995-2022 and :2024-2035.
func TestPhraseLineBreaksInKorean(t *testing.T) {
	for _, want := range []string{
		"1948년 •7월 •12일에 •제정되고 •8차에 •국민투표에 •의하여 •개정한다.",
		"대한민국은 •민주공화국이다.",
		"서울에서 •부산까지 •London까지",
		"LTE가 •안 •되면 •WiFi를",
		"<님의 •침묵>을 •읽고 •느낀 •점은?",
		"る•文字•「そうだ、•京都」",
		"９月に•東京から•友達が•遊びに•来た",
	} {
		checkLineBreaks(t, want, "ko", LineBreakPhrase)
	}
	for _, want := range []string{
		"대•한•민•국•은 •민•주•공•화•국•이•다.",
		"서•울•에•서 •부•산•까•지 •London•까•지",
		"LTE•가 •안 •되•면 •WiFi•를",
	} {
		checkLineBreaks(t, want, "ko", LineBreakNormal)
	}
}

// ICU has phrase rules for Japanese and Korean only (BreakIterator::
// makeInstance, source/common/brkiter.cpp:433-452 @ d578f2e8): in any other
// language the keyword changes nothing, and the lines break as under
// word-break: normal. Thai keeps its dictionary in both. The language is
// what counts (Locale::getLanguage), whatever follows it.
func TestPhraseLineBreaksOfOtherLanguages(t *testing.T) {
	const text = "今日はよい天気です。ภาษาไทยภาษาไทย Hello,世界 대한민국은"
	breaks := func(locale string, breakType LineBreakType) string {
		return withLineBreaks(text, isBreakablePositions(NewLazyLineBreakIterator(text, locale, breakType), text))
	}
	for _, locale := range []string{"", "en", "zh", "zh-Hant", "th"} {
		phrase, normal := breaks(locale, LineBreakPhrase), breaks(locale, LineBreakNormal)
		if phrase != normal {
			t.Errorf("locale %q: phrase breaks at\n     %s\nwant %s, as normal", locale, phrase, normal)
		}
		if !strings.HasPrefix(normal, "今•日•は•よ•い•天•気•で•す。•ภาษา•ไทย") {
			t.Errorf("locale %q: normal breaks at %s", locale, normal)
		}
	}
	checkLineBreaks(t, "今日は•よい•天気です。", "ja-Latn-x", LineBreakPhrase)
}

// Japanese under any other word-break is as it was: a break between any two
// kana or ideographs, none between them under keep-all.
func TestPhraseLineBreaksOnlyUnderPhrase(t *testing.T) {
	checkLineBreaks(t, "今•日•は•よ•い•天•気•で•す。•Test •で•す", "ja", LineBreakNormal)
	checkLineBreaks(t, "今日はよい天気です。•Test •です", "ja", LineBreakKeepAll)
}

// SetBreakType to or from the phrase type changes ICU's iterator
// (LazyLineBreakIterator::SetBreakType and InvalidateLocaleWithKeyword,
// platform/text/text_break_iterator.h:290-305 @ a9f50e52, :282-297 @
// feb46ee8): LineBreaker turns the phrases off to break a line that
// overflows again (disable_phrase_).
func TestPhraseLineBreaksSetBreakType(t *testing.T) {
	const text = "今日はよい天気です。"
	const normal, phrase = "今•日•は•よ•い•天•気•で•す。", "今日は•よい•天気です。"
	it := NewLazyLineBreakIterator(text, "ja", LineBreakNormal)
	checkIteratorLineBreaks(t, it, text, normal)
	it.SetBreakType(LineBreakPhrase)
	checkIteratorLineBreaks(t, it, text, phrase)
	it.SetBreakType(LineBreakNormal)
	checkIteratorLineBreaks(t, it, text, normal)
	it.SetBreakType(LineBreakPhrase)
	it.SetLocale("en")
	checkIteratorLineBreaks(t, it, text, normal)
	it.SetLocale("ja")
	checkIteratorLineBreaks(t, it, text, phrase)
}

// The engine sees only the text from the iterator's start offset, as the
// dictionaries do (TestDictionaryLineBreaksFromStartOffset): the model
// scores a position by the three characters on each side of it, so 懸命
// without 一生 before it does not end a phrase.
func TestPhraseLineBreaksFromStartOffset(t *testing.T) {
	const text = "一生懸命働きます"
	it := NewLazyLineBreakIterator(text, "ja", LineBreakPhrase)
	checkIteratorLineBreaks(t, it, text, "一生懸命•働きます")
	at := len("一生")
	it.SetStartOffset(at)
	if got := it.NextBreakOpportunity(at); got != len(text) {
		t.Errorf("NextBreakOpportunity after the start offset = %d, want the end of the text, %d", got, len(text))
	}
}

// Blink's iterator starts with each line, and with each word of min-content
// (break_iterator_.SetStartOffset in the constructor of LineBreaker and in
// LineBreaker::HandleTextForFastMinContent, core/layout/inline/
// line_breaker.cc:550, :1922 @ a9f50e52, :557, :1963 @ feb46ee8), so the
// model reads no text before a line's start. SetPhraseStartOffset has the
// phrases after an offset be those of an iterator that starts there, and
// leaves the rules the text before it.
func TestPhraseLineBreaksFromPhraseStartOffset(t *testing.T) {
	const text = "一生懸命働きます"
	it := NewLazyLineBreakIterator(text, "ja", LineBreakPhrase)
	for _, c := range []struct{ before, want string }{
		{"一生", text},
		{"一生懸", text},
		{"一生懸命", "一生懸命•働きます"},
		// The break before the offset stays: the iterator is over all the text.
		{"一生懸命働き", "一生懸命•働きます"},
		{"一", "一生懸命•働きます"},
		{"", "一生懸命•働きます"},
	} {
		it.SetPhraseStartOffset(len(c.before))
		checkIteratorLineBreaks(t, it, text, c.want)
	}

	for _, text := range []string{
		"今日は良い天気ですね。明日も晴れるでしょう",
		"あのイーハトーヴォのすきとおった風、夏でも底に冷たさをもつ青いそら",
		"東京特許許可局で働いています abc 楽しいドライブ、楽しいドライブ。",
		"ﾊﾟﾝｹｰｷを食べます。ﾄﾞﾗｲﾌﾞは楽しい",
		"㍿の社員です",
		// A halfwidth sound mark is in a range that started before it, and
		// in none that would start at it: the phrase that ends after ﾞ ends
		// there only when は is read. The second text has two marks.
		"今日はﾞャゆど時",
		"今日はｰﾞャゆど時",
	} {
		it := NewLazyLineBreakIterator(text, "ja", LineBreakPhrase)
		whole := withLineBreaks(text, isBreakablePositions(it, text))
		for start := range text {
			it.SetPhraseStartOffset(start)
			rest := text[start:]
			var after []int
			for _, position := range isBreakablePositions(it, text) {
				if position > start {
					after = append(after, position-start)
				}
			}
			want := withLineBreaks(rest, isBreakablePositions(NewLazyLineBreakIterator(rest, "ja", LineBreakPhrase), rest))
			if got := withLineBreaks(rest, after); got != want {
				t.Errorf("phrase start offset %d of %q: breaks after it\n     %s\nwant %s", start, text, got, want)
			}
		}
		it.SetPhraseStartOffset(0)
		checkIteratorLineBreaks(t, it, text, whole)
	}
}

// The model is read when a text is first broken between phrases, and by
// nothing else: not by Japanese under another word-break, by the
// dictionaries, nor by word-break: auto-phrase in a language without phrases.
func TestPhraseLineBreaksLoadModelOnFirstUse(t *testing.T) {
	engine := theMLBreakEngine
	t.Cleanup(func() { theMLBreakEngine = engine })
	uses := 0
	theMLBreakEngine = func() *mlBreakEngine {
		uses++
		return engine()
	}
	checkLineBreaks(t, "今•日•は•よ•い•天•気•で•す。", "ja", LineBreakNormal)
	checkLineBreaks(t, "今日はよい天気です。", "ja", LineBreakKeepAll)
	checkLineBreaks(t, "今•日•は•よ•い•天•気•で•す。", "en", LineBreakPhrase)
	checkLineBreaks(t, "กิน•กุ้ง", "th", LineBreakPhrase)
	checkLineBreaks(t, "Test •text", "ja", LineBreakPhrase)
	if uses != 0 {
		t.Errorf("the model was asked for %d times by text that has no phrases to find, want 0", uses)
	}
	checkLineBreaks(t, "今日は•よい•天気です。", "ja", LineBreakPhrase)
	if uses == 0 {
		t.Error("the model was not asked for by Japanese text under LineBreakPhrase")
	}
}
