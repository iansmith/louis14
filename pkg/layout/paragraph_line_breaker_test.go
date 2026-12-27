package layout

import (
	"strings"
	"testing"
)

// scoreLineBreakOff opens a span that Chrome's ScoreLineBreaker leaves alone
// (LineBreaker::disable_score_line_break_, core/layout/inline/line_breaker.cc:
// 4048 @ feb46ee808abee961e9321277b70b55697d3f8ad), so that Chrome balances the
// text in it with ParagraphLineBreaker only. It changes nothing else.
const scoreLineBreakOff = `<span style="box-decoration-break:clone">`

// checkBisectedLines checks the lines of a block with text-wrap: balance,
// balanced by ParagraphLineBreaker.
func checkBisectedLines(t *testing.T, cases []linePositionCase) {
	t.Helper()
	balanced := make([]linePositionCase, len(cases))
	for i, c := range cases {
		c.content = scoreLineBreakOff + c.content + "</span>"
		balanced[i] = c
	}
	checkBalancedLines(t, balanced)
}

// TestBalancedLines checks that text-wrap-style: balance breaks a paragraph of
// 2 to 6 lines at the narrowest width that has as many, less than 1px off
// (ParagraphLineBreaker::AttemptParagraphBalancing, core/layout/inline/
// paragraph_line_breaker.cc:145-231 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestBalancedLines(t *testing.T) {
	const quickFox = "The quickest brown fox jumped over the lazy dog"
	checkBisectedLines(t, []linePositionCase{
		{"350px", "", quickFox, "350x20 |0:@0The@40quickest@130brown@190fox |10:@0jumped@70over@120the@160lazy@210dog"},
		{"350px", "", `The <S>quickest <S>brown</> fox</> jumped <S>over</> the <S>lazy dog</>`, "350x20 |0:@0The@46quickest@142brown@202fox |10:@0jumped@76over@126the@172lazy@222dog"},
		{"350px", "", `The quickest brown fox`, "350x10 |0:@0The@40quickest@130brown@190fox"},
		{"80px", "", `aaaa bb cc`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
		{"100px", "", `aaaa bb cc dd eeee fff gg h iiii jjj kkkk lll m`, "100x50 |0:@0aaaa@50bb@80cc |10:@0dd@30eeee |20:@0fff@40gg@70h |30:@0iiii@50jjj |40:@0kkkk@50lll@90m"},
		{"100px", "", `aaaa bbb cccc ddd eeee fff gggg hhh iiii jjj kkkk lll m`, "100x60 |0:@0aaaa@50bbb |10:@0cccc@50ddd |20:@0eeee@50fff |30:@0gggg@50hhh |40:@0iiii@50jjj |50:@0kkkk@50lll@90m"},
		{"200px", "overflow-wrap:anywhere", `interconnect your build`, "200x20 |0:@0interconnect |10:@0your@50build"},
		{"80px", "white-space:pre-wrap;tab-size:1", "aaaa bb\tcc", "80x20 |0:@0aaaa |10:@0bb@30cc"},
		{"80px", "", `aaaa bb<n> cc</>`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
		{"80px", "white-space:nowrap;text-wrap-style:balance", `aaaa bb cc`, "80x10 |0:@0aaaa@50bb@80cc"},
		{"80px", "text-wrap-style:auto", `aaaa bb cc`, "80x20 |0:@0aaaa@50bb |10:@0cc"},

		// The first line is narrower, or wider, by its indent.
		{"100px", "text-indent:50px", `01 34 6 89 12 3 56`, "100x30 |0:@5001 |10:@034@306@5089 |20:@012@303@5056"},
		{"80px", "text-indent:-20px", `aaaa bb cc dd`, "80x20 |0:@-20aaaa@30bb |10:@0cc@30dd"},
		{"80px", "text-indent:30px", `aaaa bb cc dd`, "80x20 |0:@30aaaa |10:@0bb@30cc@60dd"},
	})
	// And by the style of ::first-line. Its lines are checked without their
	// positions: linePositions does not know the word-spacing.
	checkPhraseLines(t, []phraseCase{
		{"en", "text-wrap:balance;width:350px", `<style>#m::first-line{word-spacing:30px}</style>` + scoreLineBreakOff + quickFox + "</span>",
			"350: The quickest brown/fox jumped over the lazy dog"},
	})
}

// TestBalancedLinesAreAlignedInTheBlock checks that the width found breaks the
// lines and does nothing else: a line is aligned in the whole line opportunity,
// and an atomic inline is as wide as in it (LineBreaker::UpdateAvailableWidth,
// core/layout/inline/line_breaker.cc:431-457 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestBalancedLinesAreAlignedInTheBlock(t *testing.T) {
	checkBisectedLines(t, []linePositionCase{
		{"80px", "text-align:center", `aaaa bb cc`, "80x20 |0:@20aaaa |10:@15bb@45cc"},
		{"80px", "text-align:right", `aaaa bb cc`, "80x20 |0:@40aaaa |10:@30bb@60cc"},
		{"80px", "direction:rtl", `aaaa bb cc`, "80x20 |0:@40aaaa |10:@30bb@60cc"},
		{"80px", "text-align:justify;text-align-last:justify", `aaaa bb cc`, "80x20 |0:@0aaaa |10:@0bb@60cc"},
		{"80px", "text-align:right;white-space:pre-wrap", `aaaa bb  cc`, "80x20 |0:@40aaaa |10:@20bb@60cc"},
		{"80px", "", `aaaa bb <i class=q style="display:inline-block;width:25%;height:10px"></i>`, "80x22 |0:@0aaaa |12:@0bb [30,10,20,10]"},
		{"350px", "", `The quickest brown <i class=q style="display:inline-block;width:50%;height:10px"></i> fox jumped over the lazy dog`,
			"350x32 |0:@0The@40quickest@130brown |12:@185fox |22:@0jumped@70over@120the@160lazy@210dog [0,10,175,10]"},
	})
}

// TestBalancedIntrinsicSizes checks that text-wrap-style: balance does not
// change the min-content and max-content sizes.
func TestBalancedIntrinsicSizes(t *testing.T) {
	checkBisectedLines(t, []linePositionCase{
		{"min-content", "", `aaaa bb cc`, "40x30 |0:@0aaaa |10:@0bb |20:@0cc"},
		{"max-content", "", `aaaa bb cc`, "100x10 |0:@0aaaa@50bb@80cc"},
		{"fit-content", "max-width:80px", `aaaa bb cc`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
	})
}

// TestLinesNotBalancedByBisection checks the paragraphs that ParagraphLineBreaker
// leaves alone. The citations are of core/layout/inline @
// feb46ee808abee961e9321277b70b55697d3f8ad.
func TestLinesNotBalancedByBisection(t *testing.T) {
	const (
		paragraph  = scoreLineBreakOff + "aaaa bb cc</span>"
		inOwnBlock = `<div>` + paragraph + `</div>`
	)
	checkBisectedLines(t, []linePositionCase{
		// More than one logical paragraph (inline_items_builder.cc:349 and 1336).
		{"80px", "", `aaaa<br>bbbb cc dd`, "80x30 |0:@0aaaa |10:@0bbbb@50cc |20:@0dd"},
		{"80px", "", `aaaa bb cc<br>`, "80x20 |0:@0aaaa@50bb |10:@0cc"},
		{"80px", "white-space:pre-line", "aaaa\nbbbb cc dd", "80x30 |0:@0aaaa |10:@0bbbb@50cc |20:@0dd"},
		{"80px", "", `aaaa bb cc<div>x</div>aaaa bb cc`, "80x50 |0:@0aaaa@50bb |10:@0cc |20:@0x |30:@0aaaa@50bb |40:@0cc"},
		// Floats and initial letters (inline_items_builder.cc:1348 and 1780).
		{"100px", "", `<FL>aaaa bb cc`, "100x20 |0:@20aaaa@70bb |10:@0cc"},
		{"80px", "", `aaaa bb <FL>cc`, "80x20 |0:@0aaaa@50bb |10:@20cc"},
		{"80px", "", `<style>#m::first-letter{initial-letter:1}</style>aaaa bb cc`, "80x20 |0:@0aaaa@50bb |10:@0cc"},
		// More than 6 lines (paragraph_line_breaker.cc:157).
		{"100px", "", `aaaa bbb cccc ddd eeee fff gggg hhh iiii jjj kkkk lll mm`,
			"100x70 |0:@0aaaa@50bbb |10:@0cccc@50ddd |20:@0eeee@50fff |30:@0gggg@50hhh |40:@0iiii@50jjj |50:@0kkkk@50lll |60:@0mm"},
		// A line that overflows (line_breaker.cc:4335).
		{"80px", "", `bbbbbbbbb aaaa bb cc`, "80x30 |0:@0bbbbbbbbb |10:@0aaaa@50bb |20:@0cc"},
		{"80px", "", `aaaa bb cc bbbbbbbbb`, "80x30 |0:@0aaaa@50bb |10:@0cc |20:@0bbbbbbbbb"},
		// The lines after a break: the second column is not balanced again
		// (inline_layout_algorithm.cc:71).
		{"160px", "columns:2;column-gap:0;column-fill:auto;height:20px;orphans:1;widows:1", `aaaa bb cccc dd aaaa bb cc`,
			"160x20 |0:@0aaaa@50bb@80aaaa@130bb |10:@0cccc@50dd@80cc"},
	})
	// More lines than line-clamp leaves. Chrome balances those before the clamp,
	// which changes nothing in these (paragraph_line_breaker.cc:158-187).
	checkBisectedLines(t, []linePositionCase{
		{"100px", clampBox + "2", `aaaa bb cc aaaa bb cc dd`, "100x20 |0:@0aaaa@50bb@80cc |10:@0aaaa@50bb@80c… |20:@0dd"},
		{"80px", clampBox + "1", `aaaa bb cc`, "80x10 |0:@0aaaa@50bb… |10:@0cc"},
		{"80px", clampBox + "2", `aaaa bb cc`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
		{"80px", clampBox + "1;display:block", `aaaa bb cc`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
	})
	// The same where the text is not in a span.
	checkLinePositions(t, []linePositionCase{
		{"100px", "text-wrap:balance;" + clampBox + "2", `aaaa bb cc aaaa bb cc dd`, "100x20 |0:@0aaaa@50bb@80cc |10:@0aaaa@50bb@80c… |20:@0dd"},
		{"80px", "text-wrap:balance;" + clampBox + "2", `aaaa bb cc`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
	})
	// The clamp is that of a -webkit-box, and goes to the children in its
	// formatting context (core/layout/block_layout_algorithm.cc:3619-3627 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	checkLinePositions(t, []linePositionCase{
		{"80px", "text-wrap:balance;" + clampBox + "1", inOwnBlock, "80x10 |0:@0aaaa@50bb… |10:@0cc"},
		{"80px", "text-wrap:balance;" + clampBox + "1;display:-webkit-inline-box", inOwnBlock, "80x10 |0:@0aaaa@50bb… |10:@0cc"},
		{"80px", "text-wrap:balance;height:20px", `<div style="` + clampBox + `1;display:flex">` + inOwnBlock + `</div>`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
		{"80px", "text-wrap:balance;height:20px", `<div style="` + clampBox + `1;display:inline-flex;width:80px">` + inOwnBlock + `</div>`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
		{"80px", "text-wrap:balance;height:20px", `<div style="` + clampBox + `1"><div style="display:flow-root">` + paragraph + `</div></div>`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
		{"80px", "text-wrap:balance;height:20px", `<div style="` + clampBox + `1"><div style="overflow:hidden">` + paragraph + `</div></div>`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
		{"80px", "text-wrap:balance;position:relative;" + clampBox + "1", `x<div style="position:absolute;top:10px;left:0;width:80px">` + paragraph + `</div>`, "80x10 |0:@0x |10:@0aaaa |20:@0bb@30cc"},
		{"80px", "text-wrap:balance;height:20px", `<div style="writing-mode:vertical-lr;` + clampBox + `1"><div style="writing-mode:horizontal-tb;width:80px">` + paragraph + `</div></div>`, "80x20 |0:@0aaaa |10:@0bb@30cc"},
	})
	// A text estimated at more than 12 lines, with every character as wide as a
	// space, is not balanced. A clamp of up to 6 lines skips the estimate
	// (paragraph_line_breaker.cc:158-202).
	longText := "aaaa bb cc" + strings.Repeat(rightToLeftMark, 100)
	checkBisectedLines(t, []linePositionCase{
		{"80px", "", longText, "80x20 |0:@0aaaa@50bb |10:@0cc"},
		{"80px", clampBox + "7", longText, "80x20 |0:@0aaaa@50bb |10:@0cc"},
		{"80px", clampBox + "6", longText, "80x20 |0:@0aaaa |10:@0bb@30cc"},
	})
	// The space of the estimate is the font's, not the small capital that the
	// spaces of these are: 85 characters are more than 12 lines of 6.
	capsText := "AAAA BB CC" + strings.Repeat(rightToLeftMark, 75)
	checkBisectedLines(t, []linePositionCase{
		{"60px", "font-variant-caps:all-small-caps", capsText, "60x20 |0:@0AAAA@35BB |10:@0CC"},
		{"60px", "font-variant-caps:all-petite-caps", capsText, "60x20 |0:@0AAAA@35BB |10:@0CC"},
		{"60px", "font-variant-caps:unicase", capsText, "60x20 |0:@0AAAA@35BB |10:@0CC"},
	})
	// More than one layout opportunity (inline_layout_algorithm.cc:175), and one
	// only, below a float of another block.
	checkLinePositions(t, []linePositionCase{
		{"80px", "text-wrap:balance", "<L1>" + inOwnBlock, "80x20 |0:@10aaaa@60bb |10:@0cc"},
		{"80px", "text-wrap:balance", `<div style="float:left;width:10px;height:15px"></div>` + inOwnBlock, "80x20 |0:@10aaaa@60bb |10:@10cc"},
		{"80px", "text-wrap:balance", `<L1><div style="padding-top:10px">` + paragraph + `</div>`, "80x30 |10:@0aaaa |20:@0bb@30cc"},
	})
}

// TestBalanceEstimateOfFontWithoutSpace checks that the lines are estimated with
// the first font of the list although it has no space, by its .notdef, where the
// stops of tabs are another font's (ParagraphLineBreaker::
// AttemptParagraphBalancing, core/layout/inline/paragraph_line_breaker.cc:193-194
// @ feb46ee808abee961e9321277b70b55697d3f8ad). In Chrome 159 the longest text that
// is balanced has 72 characters, 12 lines of 6 .notdef glyphs in 60px.
func TestBalanceEstimateOfFontWithoutSpace(t *testing.T) {
	const content = "AAA BB CC"
	for length, want := range map[int]string{
		72: "60x20 |0:@0AAA |10:@0BB@23CC",
		73: "60x20 |0:@0AAA@33BB |10:@0CC",
	} {
		page := ahemBlockPage("width:60px;font:10px/1 LOU1313F,'Liberation Serif';text-wrap:balance",
			linePositionNotation.Replace(scoreLineBreakOff+content+strings.Repeat(rightToLeftMark, length-len(content))+"</span>"))
		if got := linePositions(findBoxByID(layoutWithFontFaces(t, fontWithoutSpace, page), "m")); got != want {
			t.Errorf("%d characters:\n got %s\nwant %s", length, got, want)
		}
	}
}

// TestNestedBalancedAtomicInlinesLaidOutOnce checks that balancing a paragraph
// does not lay out its atomic inlines again for every width it tries: the layouts
// would multiply at every level of nested ones. In Blink the layout cache of the
// box answers from the second time on (BlockNode::Layout,
// core/layout/block_node.cc:433-435 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :435-436 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestNestedBalancedAtomicInlinesLaidOutOnce(t *testing.T) {
	runs := func(depth int) int64 {
		return nestedLayoutRuns(t, "width:100px;font:10px/1 Ahem;text-wrap:balance", func(int) string {
			return `aa bb cc dd <div style="display:inline-block;width:100px">`
		}, depth)
	}
	if once, twice := runs(2), runs(4); twice > 3*once {
		t.Errorf("4 nested balanced inline-blocks took %d layouts, 2 took %d", twice, once)
	}
}
