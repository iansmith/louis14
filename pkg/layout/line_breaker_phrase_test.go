package layout

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
)

// textBoxesByLine returns the text boxes of m, line by line and those of a
// line from left to right.
func textBoxesByLine(m *Box) []*Box {
	boxes := collectTextBoxes(m, nil)
	slices.SortStableFunc(boxes, func(a, b *Box) int {
		return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X))
	})
	return boxes
}

// lineTexts returns the width of m and the text of each of its lines, with a
// slash between two lines.
func lineTexts(m *Box) string {
	boxes := textBoxesByLine(m)
	var s strings.Builder
	fmt.Fprintf(&s, "%g: ", math.Round(m.Width))
	for i, b := range boxes {
		if i > 0 && b.Y != boxes[i-1].Y {
			s.WriteByte('/')
		}
		s.WriteString(b.Text)
	}
	return s.String()
}

// phraseCase is content in a block of the given language and style, and
// what lineTexts says of it. Kana and ideographs are 1em wide, 10px.
type phraseCase struct {
	lang, style, content, want string
}

func checkPhraseLines(t *testing.T, cases []phraseCase) {
	t.Helper()
	for _, c := range cases {
		if got := describeLayout(t, ahemBlockPageInLang(c.lang, c.style, c.content), lineTexts); got != c.want {
			t.Errorf("%q, lang %s, %s:\n got %s\nwant %s", c.content, c.lang, c.style, got, c.want)
		}
	}
}

// word-break: auto-phrase breaks the lines between the phrases of Japanese
// (LineBreakType::kPhrase, LineBreaker::SetCurrentStyleForce,
// core/layout/inline/line_breaker.cc:4654-4663 @ feb46ee8), in the intrinsic
// sizes too. It is word-break: normal in a language without phrases.
func TestPhraseLines(t *testing.T) {
	checkPhraseLines(t, []phraseCase{
		{"ja", "word-break:auto-phrase;width:70px", "楽しいドライブ。", "70: 楽しい/ドライブ。"},
		{"ja", "width:70px", "楽しいドライブ。", "70: 楽しいドライ/ブ。"},
		{"en", "word-break:auto-phrase;width:70px", "楽しいドライブ。", "70: 楽しいドライ/ブ。"},
		{"ja", "word-break:auto-phrase;width:min-content", "楽しいドライブ。", "50: 楽しい/ドライブ。"},
		{"ja", "word-break:auto-phrase;width:max-content", "楽しいドライブ。", "80: 楽しいドライブ。"},
		{"ja", "word-break:auto-phrase;width:100px", "楽しいドライブ、楽しいドライブ。", "100: 楽しいドライブ、/楽しいドライブ。"},
		{"ja", "word-break:auto-phrase;width:100px", `楽しい<span style="white-space:nowrap">ドライブ、楽しい</span>ドライブ。`, "100: 楽しい/ドライブ、楽しい/ドライブ。"},
		{"ja", "word-break:auto-phrase;width:30px", "ドラ<wbr>イブ", "30: ドラ/イブ"},
		{"ja", "word-break:auto-phrase;width:30px", "ドラ&ZeroWidthSpace;イブ", "30: ドラ\u200B/イブ"},
	})
}

// A line of phrases that overflows is broken again with word-break: normal,
// and the next line has phrases again: disable_phrase_ in
// LineBreaker::HandleOverflow, PrepareNextLine and SetCurrentStyleForce
// (core/layout/inline/line_breaker.cc:4310-4316, :868-869 and :4654-4663 @
// feb46ee8). Only when that overflows too does overflow-wrap break the line
// at any character (override_break_anywhere_, :4318-4324), and min-content
// has no second pass (mode_ == LineBreakerMode::kContent).
func TestPhraseLinesRetryAfterOverflow(t *testing.T) {
	checkPhraseLines(t, []phraseCase{
		{"ja", "word-break:auto-phrase;width:40px", "楽しいドライブ。", "40: 楽しい/ドライ/ブ。"},
		{"ja", "word-break:auto-phrase;width:10px", "楽しいドライブ。", "10: 楽/し/い/ド/ラ/イ/ブ。"},
		{"ja", "word-break:auto-phrase;width:10px;overflow-wrap:anywhere", "楽しいドライブ。", "10: 楽/し/い/ド/ラ/イ/ブ/。"},
		{"ja", "word-break:auto-phrase;width:10px;overflow-wrap:break-word", "楽しいドライブ。", "10: 楽/し/い/ド/ラ/イ/ブ/。"},
		{"ja", "word-break:auto-phrase;width:40px;overflow-wrap:anywhere", "楽しいドライブ。", "40: 楽しい/ドライ/ブ。"},
		{"ja", "word-break:auto-phrase;width:30px", "ドライブ", "30: ドライ/ブ"},
		{"ja", "word-break:auto-phrase;width:30px", "今日はよい天気です。", "30: 今日は/よい/天気で/す。"},
		{"ja", "word-break:auto-phrase;width:30px", `今日は<b>よい天</b>気です。`, "30: 今日は/よい/天気で/す。"},
		{"ja", "word-break:auto-phrase;width:min-content;overflow-wrap:anywhere", "楽しいドライブ。", "10: 楽/し/い/ド/ラ/イ/ブ/。"},
		{"ja", "word-break:auto-phrase;width:min-content;overflow-wrap:break-word", "楽しいドライブ。", "50: 楽しい/ドライブ。"},
	})
}

// HandleOverflow breaks the line again only if the iterator breaks between
// phrases when it finds no opportunity (break_iterator_.BreakType() ==
// LineBreakType::kPhrase, LineBreaker::HandleOverflow,
// core/layout/inline/line_breaker.cc:4241 @ a9f50e52, :4310 @ feb46ee8). In
// the first two cases a tag has set the iterator to word-break: normal before
// the full stops, which have no opportunity, overflow (HandleCloseTag, :4023 @
// a9f50e52, :4092 @ feb46ee8; HandleOpenTag, :3988 @ a9f50e52, :4057 @
// feb46ee8), so 楽し stays whole on a line that overflows. In the third the
// phrase itself does not fit, so the line is broken again, whatever follows
// it.
func TestPhraseLinesRetryWhereOverflowIsFound(t *testing.T) {
	checkPhraseLines(t, []phraseCase{
		{"ja", "width:60px", `<span style="word-break:auto-phrase">楽し</span>。。。。。。。`, "60: 楽し。。。。。。。"},
		{"ja", "word-break:auto-phrase;width:60px", `楽し<span style="word-break:normal">。。。。。。。</span>`, "60: 楽し。。。。。。。"},
		{"ja", "width:20px", `<span style="word-break:auto-phrase">楽しい</span>。`, "20: 楽し/い。"},
	})
}

// The iterator has the type its last style that wraps gave it, and where
// HandleOverflow is called in text that does not wrap, that is the style of
// the text it last tried to break to make room: the walk back sets the style
// of each such text and returns to the style it had, which sets nothing if it
// does not wrap (LineBreaker::HandleOverflow, core/layout/inline/
// line_breaker.cc:4128-4144, :4189 @ a9f50e52, :4197-4213, :4258 @ feb46ee8;
// SetCurrentStyleForce, :4553-4554 @ a9f50e52, :4622-4623 @ feb46ee8). So a
// phrase before full stops that do not wrap is broken again where the
// overflow is found at text after them (HandleText, :1357-1370 @ a9f50e52,
// :1393-1406 @ feb46ee8), at a forced break (HandleForcedLineBreak, :2859 @
// a9f50e52, :2895 @ feb46ee8) or at the end of the content (BreakLine, :1032
// @ a9f50e52, :1047 @ feb46ee8), in the last case though a full stop that
// wraps as word-break: normal is between them.
func TestPhraseLinesRetryWhereOverflowIsFoundWithoutWrap(t *testing.T) {
	checkPhraseLines(t, []phraseCase{
		{"ja", "width:60px", `<span style="word-break:auto-phrase">楽しい</span><span style="white-space:nowrap">。。。。<b>。。</b></span>`, "60: 楽し/い。。。。。。"},
		{"ja", "width:60px", `<span style="word-break:auto-phrase">楽しい</span><span style="white-space:nowrap">。。。。<br></span>`, "60: 楽し/い。。。。"},
		{"ja", "white-space:nowrap;width:60px", `<span style="white-space:normal;word-break:auto-phrase">楽しい</span><span style="white-space:normal">。</span>。。。。`, "60: 楽し/い。。。。。"},
	})
}

// HandleOverflow is called where the text after the overflow starts, once the
// open tags before it have set their style (HandleText, core/layout/inline/
// line_breaker.cc:1357-1370 @ a9f50e52, :1393-1406 @ feb46ee8; HandleOpenTag,
// :3988 @ a9f50e52, :4057 @ feb46ee8), though that text goes to the next
// line: the line is broken again if that style is word-break: auto-phrase,
// and not if it is word-break: normal in a block of auto-phrase.
func TestPhraseLinesRetryWhereOverflowIsFoundAfterOpenTags(t *testing.T) {
	checkPhraseLines(t, []phraseCase{
		{"ja", "width:60px", `<span style="word-break:auto-phrase">楽しい</span><span style="white-space:nowrap">。。。。</span><span style="word-break:auto-phrase">楽しい</span>`, "60: 楽し/い。。。。/楽しい"},
		{"ja", "word-break:auto-phrase;width:60px", `<span style="word-break:auto-phrase">楽しい</span><span style="white-space:nowrap">。。。。</span><span style="word-break:normal">楽しい</span>`, "60: 楽しい。。。。/楽しい"},
	})
}

// An atomic inline calls HandleOverflow where it starts past the room, not
// where it only ends past it (remaining_width < 0 before AddItem in
// HandleAtomicInline, core/layout/inline/line_breaker.cc:3049-3055 @
// a9f50e52, :3088-3094 @ feb46ee8). One that starts within the room leaves
// the call to the end of the content, in the block's style, which wraps as
// word-break: normal: the line is not broken again. One that starts past it
// is where the call is, in a style that does not wrap: the iterator keeps
// the phrases of the text the walk back tried, and the line is broken again.
func TestPhraseLinesRetryWhereOverflowIsFoundAtAtomicInline(t *testing.T) {
	const box = `<span style="display:inline-block;width:30px;height:10px"></span>`
	checkPhraseLines(t, []phraseCase{
		{"ja", "width:60px", `<span style="word-break:auto-phrase">楽しい</span><span style="white-space:nowrap">。。` + box + `</span>`, "60: 楽しい。。"},
		{"ja", "width:60px", `<span style="word-break:auto-phrase">楽しい</span><span style="white-space:nowrap">。。。。` + box + `</span>`, "60: 楽し/い。。。。"},
	})
}

// Text that wraps and is only spaces to its end does not call HandleOverflow
// where it starts past the room: HandleText takes the spaces as trailing and
// goes on (HandleText, core/layout/inline/line_breaker.cc:1363-1368 @
// a9f50e52, :1399-1404 @ feb46ee8; HandleTrailingSpaces, :2518-2533 @
// a9f50e52, :2553-2568 @ feb46ee8), so the call is where the text after it
// starts, in the block's style, not that of the spaces. Spaces that text
// follows in the same item end the line, and HandleOverflow is called in
// their style.
func TestPhraseLinesRetryWhereOverflowIsFoundAfterSpaces(t *testing.T) {
	checkPhraseLines(t, []phraseCase{
		{"ja", "width:60px", `<span style="word-break:auto-phrase">楽しい</span><span style="white-space:nowrap">。。。。</span><span style="word-break:auto-phrase"> </span>あ`, "60: 楽しい。。。。/あ"},
		{"ja", "word-break:auto-phrase;width:60px", `楽しい<span style="white-space:nowrap">。。。。</span><span style="word-break:normal"> </span>あ`, "60: 楽し/い。。。。/あ"},
		{"ja", "width:60px", `<span style="word-break:auto-phrase">楽しい</span><span style="white-space:nowrap">。。。。</span><span style="word-break:auto-phrase"> あ</span>`, "60: 楽し/い。。。。/あ"},
	})
}

// The phrases of a line are those of the text from its start: Blink's
// iterator starts with the line (break_iterator_.SetStartOffset in the
// constructor of LineBreaker, core/layout/inline/line_breaker.cc:550 @
// a9f50e52, :557 @ feb46ee8), so ICU's model reads nothing before it. 懸命
// ends a phrase after 一生 and not at the start of a line, so the line
// 命働きます has no break and is broken again as word-break: normal.
func TestPhraseLinesFromLineStart(t *testing.T) {
	checkPhraseLines(t, []phraseCase{
		{"ja", "word-break:auto-phrase;width:70px", "一生懸命働きます", "70: 一生懸命/働きます"},
		{"ja", "word-break:auto-phrase;width:30px", "一生懸命働きます", "30: 一生懸/命働き/ます"},
		{"ja", "word-break:auto-phrase;width:60px", "をもつ青いそら", "60: をもつ青い/そら"},
	})
}

// Where HandleOverflow finds no opportunity it asks first whether the iterator
// breaks between phrases, and only then whether a result on the line may
// break anywhere (LineBreaker::HandleOverflow, core/layout/inline/
// line_breaker.cc:4241-4247 before :4249-4255 @ a9f50e52, :4310-4316 before
// :4318-4324 @ feb46ee8; has_break_anywhere_if_overflow, :4088 and :4093 @
// a9f50e52, :4157 and :4162 @ feb46ee8). In the first three cases a phrase
// does not fit after brackets of overflow-wrap: anywhere, and HandleOverflow
// is called in the style of the phrase: the brackets do not break, and the
// line is broken again as word-break: normal breaks it, which fits. In the
// last, a phrase of overflow-wrap: anywhere has the flag on its result
// though it breaks between phrases (AddItem, :591 @ a9f50e52, :595 @
// feb46ee8): where the overflow is found at a full stop of word-break:
// normal after it, the line is broken again with the phrase breaking at any
// character, its end included (SetCurrentStyleForce, :4607-4614 @ a9f50e52,
// :4676-4683 @ feb46ee8).
func TestPhraseLinesRetryBeforeBreakAnywhere(t *testing.T) {
	checkPhraseLines(t, []phraseCase{
		{"ja", "word-break:auto-phrase;width:30px", `<span style="overflow-wrap:anywhere;word-break:normal">「「</span>楽しい`, "30: 「「楽/しい"},
		{"ja", "word-break:auto-phrase;width:50px", `<span style="overflow-wrap:anywhere;word-break:normal">「「「「</span>楽しい`, "50: 「「「「楽/しい"},
		{"ja", "overflow-wrap:anywhere;width:30px", `「「<span style="word-break:auto-phrase">楽しい</span>`, "30: 「「楽/しい"},
		{"ja", "width:30px", `<span style="word-break:auto-phrase;overflow-wrap:anywhere">楽しい</span>。`, "30: 楽しい/。"},
	})
}

// word-break: auto-phrase turns the soft hyphens off (hyphens =
// Hyphens::kNone, core/layout/inline/line_breaker.cc:4659 @ feb46ee8), and
// the second pass has them again: the word breaks as it does under
// word-break: normal.
func TestPhraseLinesSoftHyphenAfterOverflow(t *testing.T) {
	const word = "con&shy;sid&shy;era&shy;tion"
	lines := func(style string) string {
		return describeLayout(t, ahemBlockPage(style, word), lineTexts)
	}
	normal := lines("width:0")
	if strings.Count(normal, "/") != 3 {
		t.Fatalf("word-break: normal: lines %s, want four", normal)
	}
	if got := lines("width:0;word-break:auto-phrase"); got != normal {
		t.Errorf("word-break: auto-phrase: lines %s, want %s as normal", got, normal)
	}
	// Where the word fits there is no second pass, and no hyphen.
	for _, width := range []string{"130px", "min-content"} {
		if got := lines("width:" + width + ";word-break:auto-phrase"); got != "130: consideration" {
			t.Errorf("word-break: auto-phrase, %s: lines %s, want one of 130px", width, got)
		}
	}
}
