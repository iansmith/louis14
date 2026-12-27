package layout

import (
	"fmt"
	"strings"
	"testing"

	"louis14/pkg/text"
)

// The tests in this file are of text-spacing-trim in layout. What is halved, and
// the widths, are those of Chrome 159.0.8154.59 with the same font.

const (
	hanKerningFamily = "LOU1577"
	trimStart        = "text-spacing-trim:trim-start;"
)

// hanKerningFonts has a CJK font with the feature halt as hanKerningFamily.
func hanKerningFonts(t testing.TB) text.FontConfig {
	t.Helper()
	fonts := notoSerifFonts(t)
	registerTestFont(t, fonts, hanKerningFamily, "../pkg/visualtest/testdata/wpt-css3/fonts/noto/cjk/NotoSansCJKjp-Regular-subset-halt.otf")
	return fonts
}

// markHalved returns the full-width characters of the items of
// data, a "|" after those of each item, with a "*" after each full-width
// character that is half as wide as its font is large, and with the width of one
// that is neither that nor as wide as its font is large.
func markHalved(data *InlineItemsData) string {
	var b strings.Builder
	for _, item := range textItems(data) {
		size := item.Style.GetUsedFontSize()
		result := item.TextShapeResult
		result.EnsurePositionData()
		length := b.Len()
		for offset, c := range data.TextContent[item.StartOffset:item.EndOffset] {
			if c < '\u3000' {
				continue
			}
			b.WriteRune(c)
			start := item.StartOffset + offset
			switch width := result.CachedWidth(start, start+len(string(c))).Float64(); {
			case approxEq(width, size/2):
				b.WriteByte('*')
			case !approxEq(width, size):
				fmt.Fprintf(&b, "<%.4g>", width)
			}
		}
		if b.Len() > length {
			b.WriteByte('|')
		}
	}
	return b.String()
}

// checkHalved checks what is halved of content, in a block of style and in
// hanKerningFamily.
func checkHalved(t *testing.T, fonts text.FontConfig, style, content, want string) {
	t.Helper()
	data := collectShapedItems(t, fonts, "font-family:"+hanKerningFamily+";"+style, content)
	checkItemResults(t, data)
	if got := markHalved(data); got != want {
		t.Errorf("{%s} %q: %s, want %s", style, content, got, want)
	}
}

// The punctuation that starts a paragraph, with trim-start: at the start of the
// block or after a forced break, whatever boxes without characters are before it
// (InlineNode::ShapeText, core/layout/inline/inline_node.cc:1562-1601 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestInlineNode_TextSpacingTrimStartOfParagraph(t *testing.T) {
	fonts := hanKerningFonts(t)
	for _, tc := range []struct{ style, content, want string }{
		{"text-spacing-trim:normal;", "（国", "（国|"},
		{"text-spacing-trim:space-first;", "（国", "（国|"},
		{"text-spacing-trim:space-all;", "（国", "（国|"},
		{trimStart, "（国", "（*国|"},
		{trimStart, "国（国", "国（国|"},
		{trimStart, "（（国", "（*（*国|"},
		// Not a closing one.
		{trimStart, "）国", "）国|"},
		{trimStart, "   （国", "（*国|"},
		{trimStart, " <b> （国</b>", "（*国|"},
		{trimStart, "国<br>（国<br><br>（国", "国|（*国|（*国|"},
		{trimStart, "国<br> （国", "国|（*国|"},
		{trimStart + "white-space:pre;", "国\n（国\n\n（国", "国|（*国|（*国|"},
		{trimStart + "white-space:pre-line;", "国\n  （国", "国|（*国|"},
		// Spaces that are preserved are the start themselves.
		{trimStart + "white-space:pre;", "  （国", "（国|"},
		{trimStart, `<i style="float:left">国</i>（国`, "（*国|"},
		{trimStart, `<i style="position:absolute">国</i>（国`, "（*国|"},
		{trimStart, `<span></span><b style="padding-left:3px"></b>（国`, "（*国|"},
		{trimStart + "unicode-bidi:plaintext;", "（国", "（*国|"},
		// What the line starts with besides those is no opening punctuation.
		{trimStart, "<wbr>（国", "（国|"},
		{trimStart, inlineBlockBox + "（国", "（国|"},
		{trimStart, "<bdi>（国</bdi>", "（国|"},
		{trimStart, "<span dir=ltr>（国</span>", "（国|"},
		{trimStart, "&lrm;（国", "（国|"},
		{trimStart, "<ruby>（国<rt>国</rt></ruby>", "（国|国|"},
		{trimStart, "（国<ruby>（国<rt>国</rt></ruby>", "（*国|（国|国|"},
		// Each item has a value of its own.
		{trimStart, `<b style="text-spacing-trim:normal">（国</b><br>（国`, "（国|（*国|"},
		{"", `<b style="` + trimStart + `">（国</b><br>（国`, "（*国|（国|"},
	} {
		checkHalved(t, fonts, tc.style, tc.content, tc.want)
	}
}

// The items of a first line of another size are shaped apart, and start the
// same paragraph.
func TestInlineNode_TextSpacingTrimFirstLine(t *testing.T) {
	data, first := collectFirstLineItems(t, hanKerningFonts(t), "font-size:30px;", `<b style="font-family:`+hanKerningFamily+";"+trimStart+`">（国国（（国</b>`)
	for name, items := range map[string]*InlineItemsData{"block": data, "first line": first} {
		if got, want := markHalved(items), "（*国国（（*国|"; got != want {
			t.Errorf("the items of the %s: %s, want %s", name, got, want)
		}
	}
}

// Punctuation kerns with what is beside it in another inline box, if the text of
// that is trimmed too: not over a replaced box.
func TestInlineNode_TextSpacingTrimSpans(t *testing.T) {
	fonts := hanKerningFonts(t)
	const spaceAll = `<b style="text-spacing-trim:space-all">`
	for _, tc := range []struct{ content, want string }{
		{"国（<b>（国</b><i>）</i>（<b>国</b>", "国（|（*国|）|（*|国|"},
		{`<b style="font-size:30px">国）</b>（国`, "国）|（*国|"},
		{`国（<b style="padding-left:5px">（国</b>`, "国（|（*国|"},
		{"国（" + spaceAll + "（国</b>（国" + spaceAll + "（（</b>", "国（|（国|（国|（（|"},
		{"国（" + inlineBlockBox + "（国", "国（|（国|"},
	} {
		checkHalved(t, fonts, "", tc.content, tc.want)
	}
}

// Lines are broken, sized and scaled by the kerned text. A character is 200px
// wide.
func TestLineBreaker_TextSpacingTrim(t *testing.T) {
	fonts := hanKerningFonts(t)
	const spaced = `<b style="letter-spacing:20px">`
	const many = "国国（国）国「国」（国）、国。国国国「国国」（国国）"
	for _, tc := range []struct {
		style, content string
		block          float64
		lines          [][]float64
	}{
		{"", "国））（（国", 900, [][]float64{{900}}},
		{"text-spacing-trim:space-all", "国））（（国", 1200, [][]float64{{1200}}},
		// The first character of a line does not kern with the line before.
		{"width:1050px", many, 1050, [][]float64{{1000}, {800}, {700}, {1000}, {800}, {800}}},
		{"width:min-content", "国（（国））国", 800, [][]float64{{200}, {800}, {200}}},
		{"width:max-content", "国（（国））国", 1200, [][]float64{{1200}}},
		{"letter-spacing:30px", "国））（（国", 1080, [][]float64{{1080}}},
		{"width:2050px;text-wrap:balance", "国国（国）国「国」（国）、国。国国国（国）", 2050, [][]float64{{1200}, {1600}, {1200}}},
		{trimStart, "（国<br>（国", 300, [][]float64{{300}, {300}}},
		// Text with a fixed spacing is shaped again at the size that fits.
		{"width:3000px;text-fit:grow;" + trimStart, "（国））（国<br>国", 3000, [][]float64{{3000}, {666.6}}},
		{"width:3000px;text-fit:grow;letter-spacing:20px;" + trimStart, "（国））（国<br>国<br>（国", 3000, [][]float64{{2710.8}, {596.3}, {903.6}}},
		// Only the first of those texts is trimmed as the start, wherever it is.
		{"width:3000px;text-fit:grow;" + trimStart, spaced + "（国））</b><b>（国</b><br><b>国</b>", 3000, [][]float64{{1829.2, 878.5}, {648.9}}},
		{"width:3000px;text-fit:grow;" + trimStart, "<b>（国））</b>" + spaced + "（国</b><br><b>国</b>", 3000, [][]float64{{1778.4, 925.2}, {657.8}}},
		{"width:3000px;text-fit:grow;" + trimStart, "<b>国</b>" + spaced + "（国</b><br><b>国</b>", 3000, [][]float64{{988.5, 2011.5}, {1144}}},
	} {
		block, texts := layoutTextBoxes(t, fonts, "font-family:"+hanKerningFamily+";"+tc.style, tc.content)
		t.Run(tc.style+"/"+tc.content, func(t *testing.T) { checkTextLines(t, block, texts, tc.block, tc.lines) })
	}
}
