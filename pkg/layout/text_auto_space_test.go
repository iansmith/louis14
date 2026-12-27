package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// Blink's tests named in this file are in core/layout/inline/
// text_auto_space_test.cc @ feb46ee808abee961e9321277b70b55697d3f8ad.

// autoSpaceStyle is the style of the blocks of these tests. Ahem has no 水 whose
// advance a gap would be measured from, so a gap is an eighth of the font size:
// 1.25px.
const autoSpaceStyle = "text-autospace:normal;font:10px Ahem;"

// noAutoSpace is the attribute of a box without gaps.
const noAutoSpace = `style="text-autospace:no-autospace"`

// markAutoSpaces returns the text of the items of data with a "|" at each gap:
// after the last character of an item or before the first one, whichever has it,
// or inside one.
func markAutoSpaces(data *InlineItemsData) string {
	var b strings.Builder
	for _, item := range textItems(data) {
		result := item.TextShapeResult
		glyphs := result.Runs[0].Glyphs
		// The vertical origin of an upright glyph is left of it.
		if item.Direction() == DirectionLTR && len(glyphs) > 0 && glyphs[0].OffsetX >= 0 && glyphs[0].OffsetX+glyphs[0].OffsetY > 0 {
			b.WriteByte('|')
		}
		for offset, c := range data.TextContent[item.StartOffset:item.EndOffset] {
			b.WriteRune(c)
			if result.HasAutoSpacingAfter(item.StartOffset + offset + utf8.RuneLen(c) - 1) {
				b.WriteByte('|')
			}
		}
	}
	return b.String()
}

// TestTextAutoSpace_MayApply is Blink's MayApplyTest (:81-93).
func TestTextAutoSpace_MayApply(t *testing.T) {
	fonts := notoSerifFonts(t)
	for _, c := range []struct {
		style, content string
		want           bool
	}{
		{autoSpaceStyle, "English", false},
		{autoSpaceStyle, "Caf\u00E9", false},
		{autoSpaceStyle, "\u200B\uFFFC", false},
		{autoSpaceStyle, "\u2018\u2019\u201C\u201D", false},
		{autoSpaceStyle, "\u6C34", true},
		// No text item with another value than no-autospace (:60-75 of
		// text_auto_space.h).
		{"", "\u6C34", false},
		{"", `<b style="text-autospace:normal"></b>` + "\u6C34", false},
		{"", `<b style="text-autospace:normal">X</b>` + "\u6C34", true},
	} {
		data := collectShapedItems(t, fonts, c.style, c.content)
		if got := newTextAutoSpace(data).mayApply; got != c.want {
			t.Errorf("{%s} %+q: may apply is %v, want %v", c.style, c.content, got, c.want)
		}
	}
}

// TestTextAutoSpace_InsertSpacing is Blink's InsertSpacing (:95-115): where
// each character of a text with gaps starts.
func TestTextAutoSpace_InsertSpacing(t *testing.T) {
	data := collectShapedItems(t, notoSerifFonts(t), autoSpaceStyle, "AAA\u3042\u3042\u3042a")
	item := textItems(data)[0]
	result := item.TextShapeResult
	result.EnsurePositionData()
	var got []float64
	for offset := range data.TextContent {
		got = append(got, result.CachedWidth(0, offset).Float64())
	}
	// "A" is 10px in Ahem, and so is the box of a missing glyph.
	want := []float64{0, 10, 20, 31.25, 41.25, 51.25, 62.5}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("the characters start at %v, want %v", got, want)
	}
	if want := 72.5; !approxEq(result.Width, want) {
		t.Errorf("the item is %v wide, want %v", result.Width, want)
	}
}

// autoSpaceCase is a content with the gaps that markAutoSpaces writes, in a block
// of autoSpaceStyle and style.
type autoSpaceCase struct{ content, want, style string }

func (c autoSpaceCase) check(t *testing.T, data *InlineItemsData) {
	t.Helper()
	checkItemResults(t, data)
	if got := markAutoSpaces(data); got != c.want {
		t.Errorf("{%s} %s: the gaps are %+q, want %+q", c.style, c.content, got, c.want)
	}
}

// htmlTestCases are those of Blink's HtmlTest (:117-171), without the ruby ones,
// whose text has more characters there: see measuredAutoSpaceCases.
var htmlTestCases = []autoSpaceCase{
	{"ああああ", "ああああ", ""},
	{"English only", "English only", ""},
	{"Abcあああ", "Abc|あああ", ""},
	{"123あああ", "123|あああ", ""},
	{"あああAbc", "あああ|Abc", ""},
	{"あああ123", "あああ|123", ""},
	{"ああAああ", "ああ|A|ああ", ""},
	{"ああ1ああ", "ああ|1|ああ", ""},
	{"ああAbcああ", "ああ|Abc|ああ", ""},
	{"ああA12ああ", "ああ|A12|ああ", ""},
	{"ああ123ああ", "ああ|123|ああ", ""},
	// A private use character of two UTF-16 units.
	{"あ\U000739AD", "あ\U000739AD", ""},
	// Gaps at the edges of items.
	{`<span>ああ</span>Aああ`, "ああ|A|ああ", ""},
	{`<span>ああA</span>ああ`, "ああ|A|ああ", ""},
	{`ああ<span>A</span>ああ`, "ああ|A|ああ", ""},
	{`ああ<span>Aああ</span>`, "ああ|A|ああ", ""},
	{"ああ 12 ああ", "ああ 12 ああ", ""},
	{`あ<span ` + noAutoSpace + `>1</span>2`, "あ12", ""},
	{`あ<span ` + noAutoSpace + `>あ</span>2`, "ああ2", ""},
	{"あAあ", "あAあ", "writing-mode:vertical-rl;text-orientation:upright"},
	{"あ1あ", "あ1あ", "writing-mode:vertical-rl;text-orientation:upright"},
	{`あ<span style="text-orientation:upright">1</span>あ`, "あ1あ", "writing-mode:vertical-rl"},
	// Between items of different directions.
	{"ああ\u05D0ああ", "ああ|\u05D0|ああ", ""},
	{"あ<span>あ\u05D0あ</span>あ", "ああ|\u05D0|ああ", ""},
	{"\u05D0ああ\u05D0あ", "\u05D0|ああ|\u05D0|あ", ""},
	{"ああ<span>\u05D0</span>ああ", "ああ|\u05D0|ああ", ""},
	// Marks do not count, and the gap is after them.
	{"あ\u3099X", "あ\u3099|X", ""},
	{"あ\u309BX", "あ\u309B|X", ""},
	{"\u8279\uFE00\u8279\uFE01X", "\u8279\uFE00\u8279\uFE01|X", ""},
	{"\u795E\U000E0100\u793E\U000E0101X", "\u795E\U000E0100\u793E\U000E0101|X", ""},
}

// measuredAutoSpaceCases are measured in Chrome 159, which makes the text as
// much wider as the gaps of want.
var measuredAutoSpaceCases = []autoSpaceCase{
	// A mark that is newer than the tables of Go's unicode package.
	{"あ\u0897A", "あ\u0897|A", ""},
	{"あA\u0301あ", "あ|A\u0301|あ", ""},
	// Characters that are neither wide nor narrow, between a wide and a narrow
	// one: spaces, breaks, objects and bidi controls.
	{"あ\u200BA", "あ\u200BA", ""},
	{"あ<wbr>A", "あA", ""},
	{"あA<br>あA", "あ|Aあ|A", ""},
	{`あ<img width=0 height=0>A`, "あA", ""},
	{`あ<span style="position:absolute"></span>A`, "あ|A", ""},
	{`あ<span style="unicode-bidi:isolate">A</span>あ`, "あAあ", ""},
	{`あ<span style="unicode-bidi:embed">A</span>あ`, "あAあ", ""},
	{`<bdo dir="rtl">あA</bdo>`, "あ|A", ""},
	// Items without gaps, and with none of their own.
	{`あ<span ` + noAutoSpace + `>x</span>A`, "あxA", ""},
	{`あ<span ` + noAutoSpace + `></span>A`, "あ|A", ""},
	{`あ<b ` + noAutoSpace + `>A</b>あA`, "あAあ|A", ""},
	// Ruby: the annotations and the controls of the columns do not count, if
	// there is an annotation.
	{`<ruby>漢<rt>kan</rt></ruby>字`, "漢kan字", ""},
	{`<ruby>漢<rt>かん</rt></ruby>abc`, "漢かん|abc", ""},
	{`<ruby>漢</ruby>abc`, "漢abc", ""},
	{`<ruby>漢abc</ruby>`, "漢|abc", ""},
	{`<ruby>漢<rt>k</rt></ruby>abc`, "漢k|abc", ""},
	{`<ruby>漢<rt></rt></ruby>abc`, "漢|abc", ""},
	{`<ruby>漢<rt>か</rt>A</ruby>`, "漢か|A", ""},
	{`<ruby>漢<rt>か</rt>A<rt>か</rt></ruby>`, "漢か|Aか", ""},
	{`<ruby>漢<rt>か</rt></ruby> abc`, "漢か abc", ""},
	{`<ruby>漢<rt>か</rt></ruby>漢A`, "漢か漢|A", ""},
	{`<ruby>漢A<rt>か</rt></ruby>漢`, "漢|Aか|漢", ""},
	{`<ruby>漢<rt ` + noAutoSpace + `>か</rt></ruby>abc`, "漢か|abc", ""},
	{`<ruby><b ` + noAutoSpace + `>漢</b><rt>か</rt></ruby>abc`, "漢か|abc", ""},
	{`<ruby>漢<rt>かA</rt></ruby>`, "漢かA", ""},
	{`abc<ruby>漢<rt>か</rt></ruby>abc`, "abc|漢か|abc", ""},
	{`<ruby>漢</ruby>abc<ruby>漢<rt>か</rt></ruby>`, "漢|abc|漢か", ""},
	{`あ<ruby>A<rt>か</rt></ruby>あ`, "あ|Aか|あ", ""},
	{`<ruby>漢<rt><ruby>あ<rt>b</rt></ruby></rt></ruby>abc`, "漢あb|abc", ""},
	// Bidi controls beside a ruby column, and in an annotation.
	{`<ruby>漢<rt>か</rt></ruby><span style="unicode-bidi:isolate">abc</span>`, "漢かabc", ""},
	{`<ruby>漢<rt style="unicode-bidi:isolate">か</rt></ruby>abc`, "漢かabc", ""},
	{`<ruby>漢<rt><bdi>か</bdi></rt></ruby>abc`, "漢か|abc", ""},
	{"\u05D0<ruby>漢<rt>か</rt></ruby>", "\u05D0|漢か", ""},
	// Blink does not put a gap at the start of a right-to-left item.
	{"\u05D0<ruby>漢<rt>か</rt></ruby>\u05D0", "\u05D0|漢か\u05D0", ""},
}

// TestTextAutoSpace_Gaps: where the gaps are.
func TestTextAutoSpace_Gaps(t *testing.T) {
	fonts := notoSerifFonts(t)
	for _, c := range slices.Concat(htmlTestCases, measuredAutoSpaceCases) {
		c.check(t, collectShapedItems(t, fonts, autoSpaceStyle+c.style, c.content))
	}
}

// TestTextAutoSpace_Sizing: the items a block is sized from, whose text keeps
// the bidi controls, have the gaps of those it is laid out from.
func TestTextAutoSpace_Sizing(t *testing.T) {
	fonts := notoSerifFonts(t)
	for _, c := range measuredAutoSpaceCases {
		c.check(t, prepareInlineSizing(shapedItemsTree(t, fonts, autoSpaceStyle+c.style, c.content), fonts, DirectionLTR))
	}
}

// itemGaps writes how much wider the result of each text item of data is than
// that of the same item of without.
func itemGaps(data, without *InlineItemsData) string {
	var gaps []string
	other := textItems(without)
	for i, item := range textItems(data) {
		gaps = append(gaps, fmt.Sprint(item.TextShapeResult.Width-other[i].TextShapeResult.Width))
	}
	return strings.Join(gaps, " ")
}

// TestTextAutoSpace_ItemWithTheGap: a gap between two items is after the first
// one, in its font, if that is left-to-right, else before the second one
// (SpacingApplier::InsertSpaceBefore, text_auto_space.cc:129-161 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Over the start of a ruby
// column or an annotation it is before the second one. Chrome 159's widths agree.
func TestTextAutoSpace_ItemWithTheGap(t *testing.T) {
	fonts := notoSerifFonts(t)
	for _, c := range []struct{ content, want string }{
		{`あ<span style="font-size:80px">A</span>`, "1.25 0"},
		{`<span style="font-size:80px">あ</span>A`, "10 0"},
		{"\u05D0" + `<span style="font-size:80px">あ</span>`, "0 10"},
		{`あ<span style="font-size:80px">` + "\u05D0" + `</span>`, "1.25 0"},
		{`<ruby>漢<rt>か</rt></ruby><span style="font-size:80px">abc</span>`, "0 0 10"},
		{`X<ruby style="font-size:80px">漢<rt>か</rt></ruby>`, "0 10 0"},
	} {
		data := collectShapedItems(t, fonts, autoSpaceStyle, c.content)
		without := collectShapedItems(t, fonts, autoSpaceStyle+"text-autospace:no-autospace", c.content)
		if got := itemGaps(data, without); got != c.want {
			t.Errorf("%s: the gaps of the items are %s, want %s", c.content, got, c.want)
		}
	}
}

// TestTextAutoSpace_FirstLine: the items of a first line that are shaped again
// have gaps, in the font of the first line.
func TestTextAutoSpace_FirstLine(t *testing.T) {
	fonts := notoSerifFonts(t)
	for _, c := range []struct{ style, content, want, gaps string }{
		{"font-size:80px", "あA", "あ|A", "10"},
		{"font-size:80px", `<ruby>漢<rt>か</rt></ruby>abc`, "漢か|abc", "0 0 10"},
		{"font-size:80px", `あ<span style="unicode-bidi:isolate">A</span>`, "あA", "0 0"},
		// The text of the first line is another one, of another length. The
		// font size is the block's 20px.
		{"text-transform:uppercase", "\u00DFあa", "SS|あ|A", "5"},
		{"text-transform:uppercase", "\u0149" + `<ruby>漢<rt>か</rt></ruby>abc`, "\u02BCN|漢か|ABC", "0 2.5 0 2.5"},
		{"text-transform:uppercase", "\u0149" + `あ<span style="unicode-bidi:isolate">a</span>`, "\u02BCN|あA", "2.5 0"},
	} {
		content := func(autospace string) string {
			return `<span style="font-family:Ahem;text-autospace:` + autospace + `">` + c.content + `</span>`
		}
		_, first := collectFirstLineItems(t, fonts, c.style, content("normal"))
		_, without := collectFirstLineItems(t, fonts, c.style, content("no-autospace"))
		if got := markAutoSpaces(first); got != c.want {
			t.Errorf("{%s} %s: the gaps of the first line are %+q, want %+q", c.style, c.content, got, c.want)
		}
		if got := itemGaps(first, without); got != c.gaps {
			t.Errorf("{%s} %s: the gaps of the items of the first line are %s, want %s", c.style, c.content, got, c.gaps)
		}
	}
}

// TestTextAutoSpace_Lines: the gap before the character that starts the next
// line is not on the line, which may be the reason that the text before it
// fits. Where the line ends with an item, Chrome 159 leaves the gap there, in
// lines of 160px and 165px here.
func TestTextAutoSpace_Lines(t *testing.T) {
	const style = "font:40px Ahem;text-autospace:normal"
	checkLinesWithSizes(t, LineBreakerContent, []canBreakAfterCase{
		{400, style, "国国国国X国", `"国国国国X国" =250`},
		{164, style, "国国国国X国", `"国国国国" =160 / "X国" =85`},
		{159, style, "国国国国X国", `"国国国" =120 / "国X国" =130`},
		{164, style, "国国国国<b>X国</b>", `"国国国国" =165 / <> "X国" </> =85`},
	})
}

// TestTextAutoSpace_IntrinsicSizes: a block is as wide as its text with the
// gaps. A gap counts for min-content, though the line breaks there. The sizes
// are those of Chrome 159.
func TestTextAutoSpace_IntrinsicSizes(t *testing.T) {
	for _, c := range []struct {
		size, content string
		want          float64
	}{
		{"max-content", "国X国", 130},
		{"max-content", "<ruby>国<rt></rt></ruby>X", 85},
		{"max-content", `国<bdi>X</bdi>`, 80},
		{"min-content", "国X国", 45},
	} {
		page := ahemBlockPage("font:40px/1 Ahem;text-autospace:normal;width:"+c.size, c.content)
		got := describeLayout(t, page, func(m *Box) string { return fmt.Sprint(m.Width) })
		if want := fmt.Sprint(c.want); got != want {
			t.Errorf("%s of %s is %s, want %s", c.size, c.content, got, want)
		}
	}
}

// Under text-fit the gaps scale with the text, also on a line with a
// letter-spacing, whose text is shaped again. The heights of the block are those
// of Chrome 159.
func TestTextAutoSpace_TextFit(t *testing.T) {
	const twoLines = "ab漢ab\n漢a"
	for _, c := range []struct{ name, style, content, want string }{
		{"consistent", "text-fit:grow consistent", twoLines, "45.69"},
		{"per line", "text-fit:grow per-line-all", twoLines, "79.31"},
		{"shrink", "text-fit:shrink per-line-all;width:30px", twoLines, "15.70"},
		{"consistent, letter-spacing", "text-fit:grow consistent;letter-spacing:1px", twoLines, "43.78"},
		{"per line, letter-spacing", "text-fit:grow per-line-all;letter-spacing:1px", twoLines, "77.41"},
		{"shrink, letter-spacing", "text-fit:shrink per-line-all;width:30px;letter-spacing:1px", twoLines, "14.75"},
		{"letter-spacing on a part of the line", "text-fit:grow consistent;letter-spacing:1px", `漢ab<b style="font-weight:400;letter-spacing:0">c</b>`, "29.05"},
	} {
		t.Run(c.name, func(t *testing.T) {
			page := ahemBlockPage("width:120px;white-space:pre;text-autospace:normal;"+c.style, c.content)
			got := describeLayout(t, page, func(m *Box) string { return fmt.Sprintf("%.2f", m.Height) })
			if got != c.want {
				t.Errorf("height %s, want %s", got, c.want)
			}
		})
	}
}

// The assertions of the WPT css-text/text-fit/text-autospace.html, a script test
// that no runner here runs: with gaps too the last letter, which has no
// letter-spacing, ends at the right edge, and it is smaller than without gaps.
func TestTextAutoSpace_TextFitLastLetter(t *testing.T) {
	for _, fit := range []string{"grow", "grow per-line-all"} {
		t.Run(fit, func(t *testing.T) {
			lastLetter := func(autospace string) *Box {
				page := `<!DOCTYPE html><html lang="ja"><body style="margin:0">` +
					`<div style="white-space:pre;width:400px;letter-spacing:1px;text-fit:` + fit + `;text-autospace:` + autospace + `">` +
					`高輪Gatewa<span id="m" style="letter-spacing:0">y</span></div>`
				return findBoxByID(layoutRootTestHTML(t, page), "m")
			}
			got, without := lastLetter("normal"), lastLetter("no-autospace")
			if right := got.X + got.Width; right < 398 || right > 400 {
				t.Errorf("the last letter ends at %g, want 399±1", right)
			}
			if got.Height == without.Height {
				t.Errorf("the last letter is %g high with and without gaps", got.Height)
			}
		})
	}
}
