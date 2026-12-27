package layout

import (
	"fmt"
	"strings"
	"testing"
)

// The text whose lines differ by what breaks them in a block 100px wide: by
// their scores "ccc bb/a ccc a/dddd dddd", by the bisection "ccc bb a/ccc a/
// dddd dddd", and where they fit "ccc bb a/ccc a dddd/dddd".
const (
	scoredText    = "ccc bb a ccc a dddd dddd"
	scoredLines   = "100x30 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd"
	bisectedLines = "100x30 |0:@0ccc@40bb@70a |10:@0ccc@40a |20:@0dddd@50dddd"
)

// besideFloats is a text for lines beside floats, whose lines break elsewhere
// by their scores than where they fit. linesBesideFloat are the scored ones where
// a float 20px wide is left of the first two.
const (
	besideFloats     = "bb ccc a bb dddd a bb eeeee ccc dddd bb"
	linesBesideFloat = "100x50 |0:@20bb@50ccc |10:@20a@40bb |20:@0dddd@50a@70bb |30:@0eeeee@60ccc |40:@0dddd@50bb"
)

// shortText has lines beside floats, too, that end elsewhere by their scores.
const shortText = "ccc a ccc a ccc a dddd dddd"

// leftFloat and rightFloat return a float of the given size.
func leftFloat(width, height int) string { return floatOfSize("left", width, height) }

func rightFloat(width, height int) string { return floatOfSize("right", width, height) }

func floatOfSize(side string, width, height int) string {
	return fmt.Sprintf(`<div style="float:%s;width:%dpx;height:%dpx"></div>`, side, width, height)
}

// inScoredText is scoredText with the first old replaced, and insertBefore is
// besideFloats with markup before the first old.
func inScoredText(old, new string) string { return strings.Replace(scoredText, old, new, 1) }

func insertBefore(old, markup string) string {
	return strings.Replace(besideFloats, old, markup+old, 1)
}

// checkBalancedLines lays out each case with text-wrap: balance.
func checkBalancedLines(t *testing.T, cases []linePositionCase) {
	t.Helper()
	for i := range cases {
		cases[i].style = "text-wrap:balance;" + cases[i].style
	}
	checkLinePositions(t, cases)
}

// The lines of a balanced paragraph end where the sum of the squares of what
// they leave of the line is the least.
func TestScoredLines(t *testing.T) {
	checkBalancedLines(t, []linePositionCase{
		{"100px", "", scoredText, scoredLines},
		{"100px", "", "dddd dddd bb ccc dddd bb eeeee dddd bb", "100x50 |0:@0dddd@50dddd |10:@0bb@30ccc |20:@0dddd@50bb |30:@0eeeee |40:@0dddd@50bb"},
		{"100px", "", "bb dddd eeeee ccc bb a a a dddd", "100x40 |0:@0bb@30dddd |10:@0eeeee@60ccc |20:@0bb@30a@50a |30:@0a@20dddd"},
		{"100px", "", "a dddd a eeeee bb eeeee ccc dddd", "100x40 |0:@0a@20dddd |10:@0a@20eeeee |20:@0bb@30eeeee |30:@0ccc@40dddd"},
		{"100px", "", "bb eeeee a ccc ccc ccc eeeee eeeee a dddd", "100x50 |0:@0bb@30eeeee |10:@0a@20ccc@60ccc |20:@0ccc@40eeeee |30:@0eeeee |40:@0a@20dddd"},
		// Lines are placed in the block, not in the width of their scores.
		{"100px", "direction:rtl", scoredText, "100x30 |0:@40ccc@80bb |10:@30a@50ccc@90a |20:@10dddd@60dddd"},
		{"100px", "text-align:center", scoredText, "100x30 |0:@20ccc@60bb |10:@15a@35ccc@75a |20:@5dddd@55dddd"},
		{"100px", "", `<span style="unicode-bidi:bidi-override;direction:rtl">` + scoredText + "</span>", "100x30 |0:@0bb@30ccc |10:@0a@20ccc@60a |20:@0dddd@50dddd"},
		// Empty items, out-of-flow boxes and the edges of inline boxes.
		{"100px", "", inScoredText("a ", "<span></span>a "), scoredLines},
		{"100px", "", `<b style="position:absolute"></b>` + scoredText, scoredLines},
		{"100px", "", inScoredText("a ", `<b style="position:absolute"></b>a `), scoredLines},
		{"100px", "", scoredText + `<b style="position:absolute"></b>`, scoredLines},
		{"100px", "", inScoredText("a ccc", `a <span style="margin-left:5px">ccc</span>`), "100x30 |0:@0ccc@40bb |10:@0a@25ccc@65a |20:@0dddd@50dddd"},
		{"100px", "", inScoredText("a ccc", `a <span style="margin-left:-5px;padding-left:5px">ccc</span>`), scoredLines},
		{"100px", "", "<b>ccc </b>bb a<i> ccc a</i> dddd dddd", scoredLines},
		{"100px", "", inScoredText("a ccc a", "a <ib 35></span> a"), "100x32 |0:@0ccc@40bb |12:@0a@65a |22:@0dddd@50dddd"},
		{"100px", "", inScoredText("a ccc a", `a <span style="vertical-align:top">ccc</span> a`), scoredLines},
		{"100px", "", inScoredText("bb a ccc", "<n>bb a</> ccc"), bisectedLines},
		{"100px", "white-space:nowrap", `ccc bb a <span style="white-space:normal">ccc a dddd dddd</span>`, "100x30 |0:@0ccc@40bb@70a@90ccc |10:@0a@20dddd |20:@0dddd"},
		// Break opportunities in words, and a hyphen that counts.
		{"100px", "", "ccc bb a cc<wbr>c a dddd dddd", scoredLines},
		{"100px", "", "cc&shy;c bb a c&shy;cc a dd&shy;dd dddd", scoredLines},
		{"100px", "", "cc&shy;c bb a cccc&shy;cccccc a dd&shy;dd dddd", "100x40 |0:@0ccc@40bb |10:@0a@20cccc~ |20:@0cccccc@70a |30:@0dddd@50dddd"},
		{"100px", "", "aaa bbbb&shy;ccccc dd eeeee&shy;fffff gg", "100x40 |0:@0aaa@40bbbb~ |10:@0ccccc@60dd |20:@0eeeee~ |30:@0fffff@60gg"},
		{"100px", "hyphens:none", "cc&shy;c bb a c&shy;cc a dd&shy;dd dddd", scoredLines},
		{"100px", "hyphens:auto", "The quickest international example combination", "100x60 |0:@0The@40quick~ |10:@0est@40inter~ |20:@0national |30:@0exam~ |40:@0ple@40com~ |50:@0bination"},
		// A line that ends in the space before a tag, and the next one at the tag.
		{"80px", "line-break:anywhere", `a ccc bb <b style="border:solid;border-width:0 4px"><b style="margin-right:7px">ccc</b></b>`, "80x20 |0:@0a@20ccc@60b |10:@0b@24ccc"},
		{"100px", "", `a a a a <i><span style="white-space:nowrap">dddd cc</span> a eeeee</i>`, "100x30 |0:@0a@20a@40a@60a |10:@0dddd@50cc@80a |20:@0eeeee"},
		// What a space between letters adds at the end of a line does not count.
		// (It does not show in the places of the words here.)
		{"80px", "letter-spacing:1px", `bb dddd <span style="padding:0 5px">gg-hh</span> dddd`, "80x30 |0:@0bb@30dddd |10:@5gg-hh |20:@0dddd"},
		{"130px", "letter-spacing:1px", "ccc eeeee bb ccc bb bb dddd dddd bb a a a", "130x50 |0:@0ccc@40eeeee |10:@0bb@30ccc@70bb |20:@0bb@30dddd |30:@0dddd@50bb |40:@0a@20a@40a"},
		// Spaces that hang, and a wrap in words that no line needs.
		{"100px", "white-space:pre-wrap", scoredText, scoredLines},
		{"100px", "white-space:pre-wrap", "ccc bb  a ccc   a dddd  dddd", "100x30 |0:@0ccc@40bb@80a |10:@0ccc@60a |20:@0dddd@60dddd"},
		{"100px", "overflow-wrap:anywhere", scoredText, scoredLines},
		{"100px", "word-break:break-word", scoredText, scoredLines},
		// An rt outside a ruby is no ruby, and ::first-letter no ::first-line.
		{"100px", "", inScoredText("a ccc", "a <rt>ccc</rt>"), scoredLines},
		{"100px", "", "<style>#m::first-letter{color:red}</style>" + scoredText, scoredLines},
		// List markers.
		{"100px", "display:list-item;list-style-type:'X'", scoredText, "100x30 |0:@-10Xccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd"},
		{"100px", "display:list-item;list-style:inside 'X '", scoredText, "100x30 |0:@0X@20ccc@60bb |10:@0a@20ccc@60a |20:@0dddd@50dddd"},
		{"80px", "text-align:right", "dddd a dddd eeeee", "80x30 |0:@40dddd |10:@20a@40dddd |20:@30eeeee"},
		// Without a penalty for each line, and a smaller one for hyphens.
		{"100px", "text-align:justify", scoredText, "100x30 |0:@0ccc@80bb |10:@0a@35ccc@90a |20:@0dddd@50dddd"},
		{"100px", "text-align:justify", "dddd dddd bb ccc dddd bb eeeee dddd bb", "100x50 |0:@0dddd@60dddd |10:@0bb@70ccc |20:@0dddd@80bb |30:@0eeeee |40:@0dddd@50bb"},
		{"80px", "text-align:justify", "ccc iii&shy;jjj eeeee<br>ccc", "80x40 |0:@0ccc@40iii~ |10:@0jjj |20:@0eeeee |30:@0ccc"},
		{"100px", "text-align:justify;text-align-last:justify", scoredText, "100x30 |0:@0ccc@80bb |10:@0a@35ccc@90a |20:@0dddd@60dddd"},
		// The indent takes from the first line.
		{"100px", "text-indent:20px", scoredText, "100x30 |0:@20ccc@60bb |10:@0a@20ccc@60a |20:@0dddd@50dddd"},
		{"100px", "text-indent:-20px", scoredText, "100x30 |0:@-20ccc@20bb@50a |10:@0ccc@40a |20:@0dddd@50dddd"},
		{"100px", "text-indent:50px", "01 34 6 89 12 3 56", "100x30 |0:@5001 |10:@034@306@5089 |20:@012@303@5056"},
		{"100px", "text-indent:110px", scoredText, "100x30 |0:@110ccc |10:@0bb@30a@50ccc@90a |20:@0dddd@50dddd"},
	})
}

// Only the first paragraph up to a forced break or a block in an inline box is
// balanced.
func TestScoredLinesOfFirstParagraph(t *testing.T) {
	checkBalancedLines(t, []linePositionCase{
		{"100px", "", scoredText + "<br>", scoredLines},
		{"100px", "", scoredText + "<br>" + scoredText, "100x60 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd |30:@0ccc@40bb@70a |40:@0ccc@40a@60dddd |50:@0dddd"},
		{"100px", "", "<br>" + scoredText, "100x40 |10:@0ccc@40bb@70a |20:@0ccc@40a@60dddd |30:@0dddd"},
		{"100px", "white-space:pre-line", scoredText + "\n" + scoredText, "100x60 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd |30:@0ccc@40bb@70a |40:@0ccc@40a@60dddd |50:@0dddd"},
		{"100px", "", scoredText + "<div>x</div>" + scoredText, "100x70 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd |30:@0x |40:@0ccc@40bb |50:@0a@20ccc@60a |60:@0dddd@50dddd"},
		{"100px", "", "<span>" + scoredText + "<div>x</div></span>", "100x40 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd |30:@0x"},
		{"100px", "", "<span>" + scoredText + "<div>x</div>" + scoredText + "</span>", "100x70 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd |30:@0x |40:@0ccc@40bb@70a |50:@0ccc@40a@60dddd |60:@0dddd"},
		{"100px", "", "<span><div>x</div>" + scoredText + "</span>", "100x40 |0:@0x |10:@0ccc@40bb@70a |20:@0ccc@40a@60dddd |30:@0dddd"},
		{"100px", "", "<span>ccc bb a ccc a<div>x</div>ccc bb a ccc a</span>", "100x50 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0x |30:@0ccc@40bb@70a |40:@0ccc@40a"},
		{"100px", "", "<span>" + scoredText + "<div>" + scoredText + "</div></span>", "100x60 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd |30:@0ccc@40bb |40:@0a@20ccc@60a |50:@0dddd@50dddd"},
	})
}

// What rules the scores out for the whole paragraph leaves it to the bisection,
// or to where the lines fit.
func TestLinesNotScored(t *testing.T) {
	firstLine := func(rule string) string { return "<style>#m::first-line{" + rule + "}</style>" + scoredText }
	const breakSpaces = `<span style="white-space:break-spaces">`
	checkBalancedLines(t, []linePositionCase{
		// A preserved tab, but not one that is collapsed to a space.
		{"100px", "white-space:pre-wrap;tab-size:1", "ccc bb a ccc a\tdddd dddd", bisectedLines},
		{"100px", "tab-size:1", "ccc bb a ccc a\tdddd dddd", scoredLines},
		// Ruby columns, with an annotation or without.
		{"100px", "", inScoredText("a ccc", "a <ruby>ccc<rt></rt></ruby>"), bisectedLines},
		{"100px", "", inScoredText("a ccc", "a <ruby>ccc</ruby>"), bisectedLines},
		// Items for the first line.
		{"100px", "", firstLine("color:red"), bisectedLines},
		{"100px", "", firstLine("word-spacing:0px"), bisectedLines},
		{"100px", "", firstLine("font-weight:bold"), bisectedLines},
		{"100px", "", firstLine("text-transform:uppercase"), bisectedLines},
		// An initial letter, which is a float in Blink's bisection too.
		{"100px", "", "<style>#m::first-letter{initial-letter:1}</style>" + scoredText, "100x30 |0:@0ccc@40bb@70a |10:@0ccc@40a@60dddd |20:@0dddd"},
		// Edges of an inline box on every line, open from the start of the line
		// or opened on it.
		{"100px", "", scoreLineBreakOff + scoredText + "</span>", bisectedLines},
		{"100px", "", inScoredText("ccc", scoreLineBreakOff+"ccc</span>"), bisectedLines},
		{"100px", "", "ccc bb a ccc a dddd " + scoreLineBreakOff + "dddd</span>", bisectedLines},
		// Spaces that each take a place in the line.
		{"100px", "white-space:break-spaces", scoredText, bisectedLines},
		{"100px", "", inScoredText("ccc", breakSpaces+"ccc</span>"), bisectedLines},
		{"100px", "", "ccc bb a ccc a dddd " + breakSpaces + "dddd</span>", bisectedLines},
		{"100px", "white-space:break-spaces", `<ib 35>b</span><ib 20>c</span><ib 20>c</span><ib 60>a</span>`, "100x20 |0:@0b@35c@55c |10:@0a"},
		{"100px", "", "ccc bb a ccc a dddd <span style=\"white-space-collapse:break-spaces;text-wrap-mode:nowrap\">dddd</span>", scoredLines},
		// Negative sizes.
		{"100px", "", inScoredText("a ccc", `a <span style="margin-left:-5px">ccc</span>`), "100x30 |0:@0ccc@40bb@70a |10:@-5ccc@35a |20:@0dddd@50dddd"},
		{"100px", "", inScoredText("a ccc", `a <span style="margin-right:-5px">ccc</span>`), "100x30 |0:@0ccc@40bb@70a |10:@0ccc@35a |20:@0dddd@50dddd"},
		// Another number of lines than where they fit.
		{"100px", "text-indent:-13px", `dddd a bb dddd ccc <b style="margin-right:7px">a</b>`, "100x30 |0:@-13dddd@37a |10:@0bb@30dddd |20:@0ccc@40a"},
		// A line that overflows, or that is broken again not to.
		{"100px", "", scoredText + " kkkkkkkkkkkk", "100x40 |0:@0ccc@40bb@70a |10:@0ccc@40a@60dddd |20:@0dddd |30:@0kkkkkkkkkkkk"},
		{"100px", "", inScoredText("a dddd", "kkkkkkkkkkkk a dddd"), "100x50 |0:@0ccc@40bb@70a |10:@0ccc |20:@0kkkkkkkkkkkk |30:@0a@20dddd |40:@0dddd"},
		{"100px", "overflow-wrap:anywhere", inScoredText("a dddd", "a kkkkkkkkkkkk dddd"), "100x50 |0:@0ccc@40bb@70a |10:@0ccc@40a |20:@0kkkkkkkkkk |30:@0kk@30dddd |40:@0dddd"},
		{"100px", "overflow-wrap:break-word", inScoredText("a dddd", "a kkkkkkkkkkkk dddd"), "100x50 |0:@0ccc@40bb@70a |10:@0ccc@40a |20:@0kkkkkkkkkk |30:@0kk@30dddd |40:@0dddd"},
		{"100px", "line-break:anywhere", scoredText, "100x30 |0:@0ccc@40bb@70a |10:@0ccc@40a@60d |20:@0ddd@40dddd"},
		{"100px", "word-break:break-all", scoredText, "100x30 |0:@0ccc@40bb@70a |10:@0ccc@40a@60dd |20:@0dd@30dddd"},
		// Too few places to break at.
		{"80px", "", "aaaa bb cc", "80x20 |0:@0aaaa |10:@0bb@30cc"},
		{"60px", "", "aa bb cc", "60x20 |0:@0aa@30bb |10:@0cc"},
		// One line, and more than six.
		{"100px", "", "aa bb cc", "100x10 |0:@0aa@30bb@60cc"},
		{"100px", "", scoredText + " eeeee ffffff gggg hhhhh i jjj", "100x60 |0:@0ccc@40bb@70a |10:@0ccc@40a@60dddd |20:@0dddd@50eeeee |30:@0ffffff |40:@0gggg@50hhhhh |50:@0i@20jjj"},
		{"100px", "", scoredText + " eeeee ffffff gggg hhhhh i jjj kkkkkk mm", "100x70 |0:@0ccc@40bb@70a |10:@0ccc@40a@60dddd |20:@0dddd@50eeeee |30:@0ffffff |40:@0gggg@50hhhhh |50:@0i@20jjj |60:@0kkkkkk@70mm"},
	})
}

// Only the lines before a line-clamp are scored.
func TestScoredLinesBeforeClamp(t *testing.T) {
	const longText = "bb ccc eeeee dddd dddd ccc a bb bb ccc bb"
	clamp := func(lines int, content, want string) linePositionCase {
		box := fmt.Sprintf(`<div style="display:-webkit-box;-webkit-box-orient:vertical;-webkit-line-clamp:%d">`, lines)
		return linePositionCase{"100px", "height:100px", box + "<div>" + content + "</div></div>", want}
	}
	checkBalancedLines(t, []linePositionCase{
		clamp(1, scoredText, "100x100 |0:@0ccc@40bb@70a |10:@0ccc@40a@60dddd |20:@0dddd"),
		clamp(2, scoredText, "100x100 |0:@0ccc@40bb@70a |10:@0ccc@40a@60dddd |20:@0dddd"),
		clamp(3, scoredText, "100x100 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd"),
		clamp(4, scoredText, "100x100 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd"),
		clamp(3, longText, "100x100 |0:@0bb@30ccc |10:@0eeeee@60dddd |20:@0dddd@50ccc@90a |30:@0bb@30bb@60ccc |40:@0bb"),
		clamp(4, longText, "100x100 |0:@0bb@30ccc |10:@0eeeee@60dddd |20:@0dddd@50ccc@90a |30:@0bb@30bb@60ccc |40:@0bb"),
		clamp(5, longText, "100x100 |0:@0bb@30ccc |10:@0eeeee@60dddd |20:@0dddd@50ccc |30:@0a@20bb@50bb |40:@0ccc@40bb"),
		clamp(8, longText, "100x100 |0:@0bb@30ccc |10:@0eeeee@60dddd |20:@0dddd@50ccc |30:@0a@20bb@50bb |40:@0ccc@40bb"),
		clamp(2, scoredText+" eeeeee ffffff", "100x100 |0:@0ccc@40bb@70a |10:@0ccc@40a@60dddd |20:@0dddd |30:@0eeeeee |40:@0ffffff"),
		clamp(3, scoredText+" eeeeee ffffff", "100x100 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd |30:@0eeeeee |40:@0ffffff"),
		clamp(4, scoredText+" eeeeee ffffff", "100x100 |0:@0ccc@40bb |10:@0a@20ccc@60a |20:@0dddd@50dddd |30:@0eeeeee |40:@0ffffff"),
	})
}

// The first lines beside floats that start the paragraph or are outside it are
// scored by the width they have there.
func TestScoredLinesBesideFloats(t *testing.T) {
	checkBalancedLines(t, []linePositionCase{
		{"100px", "", leftFloat(20, 10) + shortText, "100x40 |0:@20ccc@60a |10:@0ccc@40a |20:@0ccc@40a |30:@0dddd@50dddd"},
		{"100px", "", leftFloat(20, 15) + shortText, "100x40 |0:@20ccc@60a |10:@20ccc@60a |20:@0ccc@40a |30:@0dddd@50dddd"},
		{"100px", "", rightFloat(20, 20) + shortText, "100x40 |0:@0ccc@40a |10:@0ccc@40a |20:@0ccc@40a |30:@0dddd@50dddd"},
		{"100px", "", leftFloat(20, 10) + besideFloats, "100x50 |0:@20bb@50ccc |10:@0a@20bb@50dddd |20:@0a@20bb |30:@0eeeee@60ccc |40:@0dddd@50bb"},
		{"100px", "", leftFloat(20, 20) + besideFloats, linesBesideFloat},
		{"100px", "", leftFloat(20, 35) + besideFloats, "100x60 |0:@20bb@50ccc |10:@20a@40bb |20:@20dddd@70a |30:@20bb@50eeeee |40:@0ccc |50:@0dddd@50bb"},
		{"100px", "", rightFloat(20, 35) + besideFloats, "100x60 |0:@0bb@30ccc |10:@0a@20bb |20:@0dddd@50a |30:@0bb@30eeeee |40:@0ccc |50:@0dddd@50bb"},
		{"100px", "", leftFloat(20, 10) + rightFloat(10, 10) + shortText, "100x40 |0:@20ccc |10:@0a@20ccc@60a |20:@0ccc@40a |30:@0dddd@50dddd"},
		{"100px", "", " <span></span>" + leftFloat(20, 20) + " " + besideFloats, linesBesideFloat},
		{"100px", "", "<span>" + leftFloat(20, 20) + besideFloats + "</span>", linesBesideFloat},
		{"100px", "direction:rtl", leftFloat(20, 20) + besideFloats, "100x50 |0:@40bb@70ccc |10:@60a@80bb |20:@10dddd@60a@80bb |30:@10eeeee@70ccc |40:@30dddd@80bb"},
		// A float before the block.
		{"100px", "", leftFloat(20, 20) + "<div>" + besideFloats + "</div>", linesBesideFloat},
		{"100px", "", leftFloat(20, 20) + "<div>" + scoredText + "<br>" + besideFloats + "</div>", "100x80 |0:@20ccc@60bb |10:@20a@40ccc@80a |20:@0dddd@50dddd |30:@0bb@30ccc@70a |40:@0bb@30dddd@80a |50:@0bb@30eeeee |60:@0ccc@40dddd |70:@0bb"},
		// All of the lines are beside the float.
		{"100px", "", leftFloat(20, 200) + besideFloats, "100x60 |0:@20bb@50ccc |10:@20a@40bb |20:@20dddd@70a |30:@20bb@50eeeee |40:@20ccc |50:@20dddd@70bb"},
		{"100px", "", leftFloat(20, 200) + "<div>" + besideFloats + "</div>", "100x60 |0:@20bb@50ccc |10:@20a@40bb |20:@20dddd@70a |30:@20bb@50eeeee |40:@20ccc |50:@20dddd@70bb"},
		{"130px", "", leftFloat(40, 20) + `a ccc ccc <span style="font-size:8px">a</span> dddd bb ccc ccc ccc dddd eeeee eeeee a`, "130x50 |0:@40a@60ccc |10:@40ccc |12:@80a |20:@0dddd@50bb@80ccc |30:@0ccc@40ccc@80dddd |40:@0eeeee@60eeeee@120a"},
		// The first lines are the greedy ones, though they are not scored.
		{"100px", "", rightFloat(30, 10) + "eeeee eeeee a eeeee eeeee eeeee eeeee iii&shy;jjj", "100x70 |0:@0eeeee |10:@0eeeee@60a |20:@0eeeee |30:@0eeeee |40:@0eeeee |50:@0eeeee@60iii~ |60:@0jjj"},
		{"60px", "text-align:right", rightFloat(15, 5) + rightFloat(55, 5) + "ccc ccc eeeee ccc ccc a a a", "60x70 |10:@30ccc |20:@30ccc |30:@10eeeee |40:@30ccc |50:@10ccc@50a |60:@30a@50a"},
		// A marker that is not in the paragraph, and one that is text in it.
		{"100px", "display:list-item;list-style-type:'X'", leftFloat(20, 20) + "<p style=\"margin:0\">" + besideFloats + "</p>", "100x50 |0:@-10X@20bb@50ccc |10:@20a@40bb |20:@0dddd@50a@70bb |30:@0eeeee@60ccc |40:@0dddd@50bb"},
		{"100px", "display:list-item;list-style:inside 'X'", leftFloat(20, 20) + besideFloats, "100x50 |0:@20Xbb@60ccc |10:@20a@40bb |20:@0dddd@50a@70bb |30:@0eeeee@60ccc |40:@0dddd@50bb"},
		// How many lines are depends on their height.
		{"100px", "line-height:5px", leftFloat(20, 20) + besideFloats, "100x30 |-3:@20bb@50ccc |2:@20a@40bb |7:@20dddd@70a |12:@20bb@50eeeee |17:@0ccc |22:@0dddd@50bb"},
		{"100px", "line-height:15px", leftFloat(20, 20) + besideFloats, "100x75 |2:@20bb@50ccc |17:@20a@40bb |32:@0dddd@50a@70bb |47:@0eeeee@60ccc |62:@0dddd@50bb"},
		{"100px", "line-height:normal", leftFloat(20, 20) + besideFloats, linesBesideFloat},
		{"100px", "", leftFloat(20, 20) + insertBefore("dddd", `<b style="font-size:5px">a</b>`), "100x50 |0:@20bb@50ccc |10:@20a@40bb |20:@5dddd@55a@75bb |24:@0a |30:@0eeeee@60ccc |40:@0dddd@50bb"},
		{"100px", "", leftFloat(20, 20) + insertBefore("dddd", `<b style="vertical-align:baseline"></b>`), linesBesideFloat},
		// The estimate leaves out the line-height of an inline box.
		{"100px", "", leftFloat(20, 20) + insertBefore("dddd", `<b style="line-height:30px"></b>`), "100x70 |0:@20bb@50ccc |10:@20a@40bb |30:@0dddd@50a@70bb |50:@0eeeee@60ccc |60:@0dddd@50bb"},
		{"100px", "text-indent:10px", leftFloat(20, 20) + besideFloats, "100x50 |0:@30bb@60ccc |10:@20a@40bb |20:@0dddd@50a@70bb |30:@0eeeee@60ccc |40:@0dddd@50bb"},
		{"100px", "", leftFloat(20, 20) + scoredText + "<br>" + scoredText, "100x60 |0:@20ccc@60bb |10:@20a@40ccc@80a |20:@0dddd@50dddd |30:@0ccc@40bb@70a |40:@0ccc@40a@60dddd |50:@0dddd"},
		// The first word does not fit beside the float: Blink's first line is an
		// empty one, which is counted as beside the float, and the next one ends
		// where it would without one.
		{"100px", "", leftFloat(100, 10) + shortText, "100x30 |0:@100ccc@140a@160ccc |10:@0a@20ccc@60a |20:@0dddd@50dddd"},
		{"100px", "", leftFloat(80, 10) + shortText, "100x30 |0:@80ccc@120a@140ccc |10:@0a@20ccc@60a |20:@0dddd@50dddd"},
		{"100px", "", leftFloat(100, 10) + besideFloats, "100x50 |0:@100bb@130ccc@170a |10:@0bb@30dddd |20:@0a@20bb |30:@0eeeee@60ccc |40:@0dddd@50bb"},
		{"100px", "", leftFloat(80, 10) + besideFloats, "100x50 |0:@80bb |10:@0ccc@40a@60bb |20:@0dddd@50a@70bb |30:@0eeeee@60ccc |40:@0dddd@50bb"},
		{"100px", "", leftFloat(80, 10) + "aa bb cc", "100x10 |0:@80aa@110bb@140cc"},
		// So do lines that are not scored but fit in the widths estimated.
		{"100px", "", leftFloat(80, 10) + "aa bb", "100x20 |0:@80aa |10:@0bb"},
		{"100px", "", leftFloat(100, 10) + "aa bb", "100x10 |0:@100aa@130bb"},
		{"100px", "", leftFloat(100, 10) + "aaaa bb wwwwwwwww tt", "100x30 |0:@100aaaa@150bb |10:@0wwwwwwwww |20:@0tt"},
		{"100px", "", leftFloat(80, 10) + "aaaa bb wwwwwwwww tt", "100x30 |0:@80aaaa@130bb |10:@0wwwwwwwww |20:@0tt"},
	})
}

// Blink's text does not have the spaces that start a paragraph, whatever tags,
// floats and break opportunities are around them, and a space that collapses at
// the start of a line takes no opportunity from the line.
func TestScoredLinesOfCollapsedSpaces(t *testing.T) {
	checkBalancedLines(t, []linePositionCase{
		{"100px", "", leftFloat(90, 10) + " ccc ccc a", "100x10 |0:@90ccc@130ccc@170a"},
		{"100px", "", leftFloat(60, 10) + "\n eeeee ccc a ccc", "100x20 |0:@60eeeee@120ccc |10:@0a@20ccc"},
		{"100px", "direction:rtl", "<b> eeeee ccc gg hhh</b>", "100x20 |0:@10eeeee@70ccc |10:@40gg@70hhh"},
		{"100px", "direction:rtl", " eeeee ccc gg hhh", "100x20 |0:@10eeeee@70ccc |10:@40gg@70hhh"},
		{"100px", "direction:rtl", leftFloat(10, 10) + " eeeeegg-hh", "100x20 |0:@20eeeeegg- |10:@80hh"},
		{"100px", "direction:rtl", leftFloat(10, 10) + " eeeee gg-hh ccc a bb ccc", "100x30 |0:@10eeeee@70gg- |10:@20hh@50ccc@90a |20:@40bb@70ccc"},
		{"100px", "direction:rtl", "<b> eeeee ccc gg hhh bb a dddd ccc</b>", "100x30 |0:@10eeeee@70ccc |10:@10gg@40hhh@80bb |20:@0a@20dddd@70ccc"},
		{"130px", "direction:rtl", "<i> <b> ccc bb ccc dddd a bb eeeee ccc</b></i>", "130x30 |0:@30ccc@70bb@100ccc |10:@40dddd@90a@110bb |20:@40eeeee@100ccc"},
		{"100px", "", `<wbr> <b style="position:absolute"></b>fff&shy;ggg&shy;hhccc`, "100x20 |0:@0fffggg~ |10:@0hhccc"},
		{"80px", "", `<span style="white-space:pre">cc&shy;cc<wbr></span> fff&shy;ggg&shy;hh`, "80x20 |0:@0cccc |10:@0fffggghh"},
		{"60px", "", "<ib 60></><wbr> gg-hh eeeee", "60x32 |12:@0gg-hh |22:@0eeeee"},
		{"80px", "", "<n>aaa<wbr></span> bbbbb ccc dd", "80x30 |0:@0aaa |10:@0bbbbb |20:@0ccc@40dd"},
		{"60px", "", `<span style="white-space:pre">aaa </span> bbbbb ccc dd`, "60x30 |0:@0aaa |10:@0bbbbb |20:@0ccc@40dd"},
		{"80px", "", leftFloat(60, 10) + ` <b> cccdddd gg-hhcc cc</b>`, "80x30 |0:@60cccdddd |10:@0gg- |20:@0hhcc@50cc"},
		{"80px", "", leftFloat(60, 10) + `<b> <i>cccdddd gg-hhcc cc</i></b>`, "80x30 |0:@60cccdddd |10:@0gg- |20:@0hhcc@50cc"},
		{"80px", "", leftFloat(60, 10) + ` <b> <i>cccdddd gg-hhcc cc</i></b>`, "80x30 |0:@60cccdddd |10:@0gg- |20:@0hhcc@50cc"},
		{"80px", "", leftFloat(60, 10) + `<span style="display:contents;color:red"> </span>cccdddd gg-hhcc cc`, "80x30 |0:@60cccdddd |10:@0gg- |20:@0hhcc@50cc"},
		{"80px", "", leftFloat(60, 10) + `<span style="display:contents"> <b>cccdddd gg-hhcc cc</b></span>`, "80x30 |0:@60cccdddd |10:@0gg- |20:@0hhcc@50cc"},
		{"80px", "", leftFloat(60, 10) + `<span></span> cccdddd gg-hhcc cc`, "80x10 |0:@60cccdddd@140gg-hhcc@220cc"},
		{"80px", "", leftFloat(60, 10) + ` <b style="position:absolute"></b> cccdddd gg-hhcc cc`, "80x10 |0:@60cccdddd@140gg-hhcc@220cc"},
		{"100px", "direction:rtl", rightFloat(90, 10) + " ccc bb gg-hh cc", "100x20 |0:@-50ccc@-10bb |10:@20gg-hh@80cc"},
		{"100px", "text-indent:20px", leftFloat(90, 10) + " ccc fff&shy;ggg&shy;hh bb fff&shy;ggg&shy;hh ccc accc ", "100x40 |0:@90ccc@130fff~ |10:@0ggghh@60bb |20:@0fffggghh |30:@0ccc@40accc"},
	})
}

// Where the best first line has only floats, Blink's break point is at the start
// of the text, which its LineBreaker takes for no break point at all, but with
// the infinite width that goes with one: all up to a forced break is one line.
func TestScoredLinesAfterFloatsOnly(t *testing.T) {
	const long = "ccc a eeeee dddd a dddd eeeee bb dddd dddd"
	checkBalancedLines(t, []linePositionCase{
		{"100px", "", rightFloat(55, 10) + long, "100x10 |0:@0ccc@40a@60eeeee@120dddd@170a@190dddd@240eeeee@300bb@330dddd@380dddd"},
		{"100px", "", leftFloat(55, 10) + long, "100x10 |0:@55ccc@95a@115eeeee@175dddd@225a@245dddd@295eeeee@355bb@385dddd@435dddd"},
		{"100px", "", rightFloat(55, 10) + long + "<br>dddd dddd dddd", "100x30 |0:@0ccc@40a@60eeeee@120dddd@170a@190dddd@240eeeee@300bb@330dddd@380dddd |10:@0dddd@50dddd |20:@0dddd"},
		{"100px", "", rightFloat(30, 10) + rightFloat(25, 10) + long, "100x10 |0:@0ccc@40a@60eeeee@120dddd@170a@190dddd@240eeeee@300bb@330dddd@380dddd"},
		{"100px", "direction:rtl", rightFloat(55, 10) + long, "100x10 |0:@-375ccc@-335a@-315eeeee@-255dddd@-205a@-185dddd@-135eeeee@-75bb@-45dddd@5dddd"},
		{"100px", "text-indent:5px", rightFloat(55, 10) + long, "100x10 |0:@5ccc@45a@65eeeee@125dddd@175a@195dddd@245eeeee@305bb@335dddd@385dddd"},
		{"100px", "", rightFloat(55, 10) + "<div>" + long + "</div>", "100x60 |0:@0ccc |10:@0a@20eeeee |20:@0dddd@50a |30:@0dddd |40:@0eeeee@60bb |50:@0dddd@50dddd"},
	})
}

// A line of only floats takes the text-indent, and the next one, broken by the
// same LineBreaker, is past the first formatted line. It keeps its text-indent
// where another end than the greedy one is best for it.
func TestScoredLinesAfterFloatsOnlyHaveNoIndent(t *testing.T) {
	const long = "dddd a bb bb gg-hh ccc dddd gg-hh a dddd dddd a"
	checkBalancedLines(t, []linePositionCase{
		// More lines than are balanced.
		{"100px", "text-indent:20px", rightFloat(55, 25) + long, "100x70 |0:@0dddd |10:@0a@20bb |20:@0bb@30gg-hh |30:@0ccc@40dddd |40:@0gg-hh@60a |50:@0dddd@50dddd |60:@0a"},
		{"100px", "text-indent:-5px", rightFloat(90, 10) + long, "100x60 |0:@0dddd@50a@70bb |10:@0bb@30gg-hh |20:@0ccc@40dddd |30:@0gg-hh@60a |40:@0dddd@50dddd |50:@0a"},
		{"100px", "text-indent:20px", rightFloat(55, 25) + shortText, "100x50 |0:@0ccc |10:@0a |20:@0ccc@40a |30:@0ccc@40a |40:@0dddd@50dddd"},
		{"100px", "text-indent:10px", rightFloat(70, 20) + shortText, "100x40 |0:@0ccc |10:@0a@20ccc@60a |20:@0ccc@40a |30:@0dddd@50dddd"},
		// The text-indent alone does not fit beside the float.
		{"100px", "text-indent:10px", rightFloat(100, 10) + shortText, "100x30 |0:@0ccc@40a@60ccc |10:@0a@20ccc@60a |20:@0dddd@50dddd"},
		{"100px", "text-indent:10px", rightFloat(100, 10) + "aa bb", "100x10 |0:@0aa@30bb"},
		{"100px", "text-indent:10px", rightFloat(100, 10) + "dddd dddd dddd", "100x20 |0:@10dddd |10:@0dddd@50dddd"},
		// An out-of-flow box is on the line of the floats. The first line ends
		// before it where lines are scored.
		{"60px", "text-indent:20px", leftFloat(50, 10) + `<span style="position:absolute"></span>ccc a dddd bb gg hh ccc`, "60x10 |0:@70ccc@110a@130dddd@180bb@210gg@240hh@270ccc"},
		{"60px", "text-indent:20px", leftFloat(50, 10) + `<span style="position:absolute"></span>ccc a dddd dddd dddd dddd dddd`, "60x60 |0:@50ccc@90a |10:@0dddd |20:@0dddd |30:@0dddd |40:@0dddd |50:@0dddd"},
	})
}

// The lines of the layout that end like the greedy ones that were scored are
// those lines in Blink, which are aligned in the width they were scored by and
// end their text where it ended greedily, not at the candidate.
func TestScoredLinesKeptFromGreedy(t *testing.T) {
	checkBalancedLines(t, []linePositionCase{
		// The line after the one of only the float is as wide as the block.
		{"60px", "text-align:center", leftFloat(55, 10) + "dddd hhh", "60x20 |0:@65dddd |10:@15hhh"},
		{"80px", "text-align:right", leftFloat(60, 10) + "aaaaaaa bbbb cc dddddd", "80x30 |0:@70aaaaaaa |10:@10bbbb@60cc |20:@20dddddd"},
		{"100px", "text-align:right", leftFloat(90, 10) + "ccc bb gghh cc a dddd", "100x30 |0:@130ccc@170bb |10:@30gghh@80cc |20:@40a@60dddd"},
		{"80px", "direction:rtl", rightFloat(60, 10) + "hhh dddd", "80x10 |0:@0hhh@40dddd"},
		// The float is wider than the block: the line starts at the line-left edge.
		{"80px", "direction:rtl", rightFloat(90, 10) + "dddd a", "80x10 |0:@10dddd@60a"},
		{"80px", "direction:rtl;text-align:left", leftFloat(90, 10) + "dddd a", "80x10 |0:@80dddd@130a"},
		// No line is beside the first float, which has no room below its top.
		{"60px", "", rightFloat(70, 20) + leftFloat(70, 10) + "bb", "60x30 |20:@70bb"},
		// A line broken again is aligned in the room beside the float.
		{"100px", "text-align:right", leftFloat(90, 10) + "dddddd hhh gg cc", "100x20 |0:@90dddddd |10:@10hhh@50gg@80cc"},
		// The place of the second line is before a space that collapses.
		{"60px", "", `ccc<span style="white-space:pre"> </span> gg ffffff gg`, "60x40 |0:@0ccc |10:@0gg |20:@0ffffff |30:@0gg"},
	})
}

// A line can end before a space that collapses in an element and after it: the
// first place is a candidate of its own, without the penalty of the last word.
func TestScoredLinesEndBeforeCollapsedSpaceInElement(t *testing.T) {
	checkBalancedLines(t, []linePositionCase{
		{"100px", "", leftFloat(20, 20) + "ccc bb <i> </i>dddd", "100x20 |0:@20ccc@60bb |10:@20dddd"},
		{"100px", "", leftFloat(20, 20) + "ccc bb <i></i> dddd", "100x20 |0:@20ccc@60bb |10:@20dddd"},
		{"100px", "text-indent:50px", leftFloat(10, 10) + "ccc <i> </i>bb", "100x10 |0:@60ccc@100bb"},
		// Not where the space is before the element, or in it with the word.
		{"100px", "", leftFloat(20, 20) + "ccc bb dddd", "100x20 |0:@20ccc |10:@20bb@50dddd"},
		{"100px", "", leftFloat(20, 20) + "ccc bb<i> </i>dddd", "100x20 |0:@20ccc |10:@20bb@50dddd"},
		{"100px", "", leftFloat(20, 20) + "ccc bb <i> dddd</i>", "100x20 |0:@20ccc |10:@20bb@50dddd"},
	})
}

// All of the floats that start the paragraph are positioned before its lines are
// scored, also where the text-indent alone does not fit beside the first.
func TestScoredLinesBesideAllLeadingFloats(t *testing.T) {
	inSpan := func(floats, text string) string { return leftFloat(55, 10) + "<span>" + floats + text + "</span>" }
	checkBalancedLines(t, []linePositionCase{
		{"60px", "text-indent:10px", inSpan(leftFloat(20, 10), "a cc bb"), "60x30 |10:@30a |20:@0cc@30bb"},
		{"60px", "text-indent:10px", inSpan(leftFloat(20, 10)+leftFloat(10, 10), "a cc bb"), "60x30 |10:@40a |20:@0cc@30bb"},
		{"60px", "text-indent:10px", inSpan(leftFloat(5, 10), "a cc bb"), "60x10 |0:@70a@90cc@120bb"},
		// Floats wider than the block, of which one is not high.
		{"60px", "text-align:center;text-indent:50px", leftFloat(70, 20) + leftFloat(55, 0) + rightFloat(5, 20) + "bb", "60x30 |20:@50bb"},
		{"60px", "direction:rtl;text-indent:50px", leftFloat(70, 20) + leftFloat(90, 0) + rightFloat(20, 15) + "a", "60x30 |20:@-20a"},
		{"80px", "text-indent:50px", leftFloat(90, 15) + rightFloat(55, 0) + "a aaaaaaa a aaaaaaa eeeee", "80x65 |15:@50a |25:@0aaaaaaa |35:@0a |45:@0aaaaaaa |55:@0eeeee"},
		// The scored lines start with one of only the floats, beside the second.
		{"80px", "", rightFloat(15, 5) + leftFloat(100, 5) + "dddd dddd a bb bb a a dddd bb ccc gg-hh eeeee eeeee", "80x90 |10:@0dddd |20:@0dddd@50a |30:@0bb@30bb@60a |40:@0a@20dddd |50:@0bb@30ccc |60:@0gg-hh |70:@0eeeee |80:@0eeeee"},
		{"80px", "text-align:center;text-indent:10px", leftFloat(55, 5) + rightFloat(90, 5) + "a a dddd bb ccc ccc dddd gg-hh ffffff eeeee", "80x80 |10:@30a@50a |20:@5dddd@55bb |30:@5ccc@45ccc |40:@0dddd@50gg- |50:@30hh |60:@10ffffff |70:@15eeeee"},
		// The edge of the opportunity is that of a float further down.
		{"60px", "text-align:right", leftFloat(90, 10) + leftFloat(110, 0) + "dddd eeeee", "60x10 |0:@110dddd@160eeeee"},
		{"100px", "text-indent:10px", leftFloat(10, 5) + `<div style="clear:left;float:right;width:70px;height:10px"></div>` + "bb a a a a a a a a a a a a", "100x45 |5:@10bb |15:@0a@20a@40a@60a@80a |25:@0a@20a@40a@60a@80a |35:@0a@20a"},
	})
}

// A greedy line that is kept has all of the items that end it, also a <wbr> or
// an element that no line that ends at a candidate has.
func TestScoredLinesKeptWithTrailingItems(t *testing.T) {
	checkBalancedLines(t, []linePositionCase{
		{"100px", "", leftFloat(20, 10) + `ccc bb <b style="position:absolute"></b> <wbr>`, "100x10 |0:@20ccc@60bb"},
		{"100px", "", leftFloat(20, 10) + `<span style="padding-right:6px"><wbr> ccc bb <b style="position:absolute"></b> <b></b></span>`, "100x10 |0:@20ccc@60bb"},
		{"100px", "", leftFloat(20, 10) + `eeeee eee <span style="padding-right:6px">ccc bb <b style="position:absolute"></b> <b></b></span>`, "100x20 |0:@20eeeee |10:@0eee@40ccc@80bb"},
		{"100px", "", `ccc bb <b style="position:absolute"></b> <wbr>`, "100x10 |0:@0ccc@40bb"},
	})
}

// The spaces that end a greedy line that is kept hang as on any other line.
func TestScoredLinesKeptWithHangingSpaces(t *testing.T) {
	checkBalancedLines(t, []linePositionCase{
		{"60px", "text-align:right", "XX\u3000", "60x10 |0:@40XX"},
		{"80px", "text-align:right", "XX\u3000 ", "80x10 |0:@60XX"},
		{"60px", "text-align:right;direction:rtl", "YYY\u3000\u3000", "60x10 |0:@30YYY"},
		{"80px", "text-align:right;text-indent:10px", "XX\u3000 X", "80x10 |0:@30XX@70X"},
		{"50px", "text-align:center", `<span style="white-space:pre-wrap">X XXX </span>YXXXYYY`, "50x20 |0:@0X@20XXX |10:@0YXXXYYY"},
		{"50px", "text-align:center;white-space:pre-wrap", "ZZ  X", "50x10 |0:@0ZZ@40X"},
		// In the room that the line was scored in, not in that beside the float.
		{"60px", "text-align:right;white-space:pre-wrap", rightFloat(30, 5) + "XXXX ", "60x10 |0:@10XXXX"},
		{"50px", "text-align:center;white-space:pre-wrap", rightFloat(55, 10) + "X  ", "50x10 |0:@10X"},
		{"60px", "text-align:right", "XX\u3000<br>Y Z", "60x20 |0:@40XX |10:@30Y@50Z"},
	})
}

// A line that overflows is the last greedy one that is kept, and is as greedy.
func TestScoredLinesKeptUpToOverflow(t *testing.T) {
	checkBalancedLines(t, []linePositionCase{
		{"60px", "text-align:center", leftFloat(90, 5) + leftFloat(110, 5) + "eeeee<br>eeeee eeeee", "60x30 |0:@115eeeee |10:@5eeeee |20:@5eeeee"},
		// Beside the floats it becomes a line of only them, and no other is kept.
		{"60px", "text-align:right;text-indent:10px", leftFloat(110, 10) + rightFloat(70, 0) + "aaaaaaa", "60x20 |10:@0aaaaaaa"},
		{"80px", "text-align:right;text-indent:10px", rightFloat(20, 5) + leftFloat(110, 0) + "dddd ffffff a dddd eeeee", "80x45 |5:@40dddd |15:@20ffffff |25:@20a@40dddd |35:@30eeeee"},
		// The float has no height, so that no line is beside it.
		{"100px", "text-align:right;text-indent:50px", leftFloat(90, 0) + "aaaaaaa<br>ccc<br>ccc eeeee bb dddd ", "100x40 |0:@30aaaaaaa |10:@70ccc |20:@10ccc@50eeeee |30:@30bb@60dddd"},
		{"100px", "text-indent:50px", leftFloat(110, 0) + "<i> ffffff <span></span>bb", "100x10 |0:@0ffffff@70bb"},
	})
}

// Lines whose widths beside the floats can not be told in advance are not
// scored.
func TestLinesNotScoredBesideFloats(t *testing.T) {
	checkBalancedLines(t, []linePositionCase{
		// A line overflows below the float.
		{"60px", "", leftFloat(70, 10) + "dddd ccc bb ccc kkkkkkk eeeee", "60x50 |0:@70dddd |10:@0ccc@40bb |20:@0ccc |30:@0kkkkkkk |40:@0eeeee"},
		// An inline box with spaces that each take a place, though empty.
		{"100px", "", leftFloat(20, 10) + `aaaa <span style="white-space:break-spaces"></span>bbb cc dd eee f`, "100x30 |0:@20aaaa@70bbb |10:@0cc@30dd@60eee |20:@0f"},
		// The first word does not fit beside a float outside the block, and the
		// lines below it are not scored.
		{"100px", "", leftFloat(90, 25) + "<div>bb bb a dddd bb bb a</div>", "100x55 |25:@0bb@30bb@60a |35:@0dddd@50bb |45:@0bb@30a"},
		// The floats end in steps.
		{"100px", "", leftFloat(20, 20) + rightFloat(10, 10) + besideFloats, linesBesideFloat},
		{"100px", "", leftFloat(20, 20) + rightFloat(10, 10) + "<div>" + besideFloats + "</div>", linesBesideFloat},
		{"100px", "", leftFloat(20, 10) + "<div>" + rightFloat(20, 20) + besideFloats + "</div>", "100x50 |0:@20bb@50ccc |10:@0a@20bb |20:@0dddd@50a@70bb |30:@0eeeee@60ccc |40:@0dddd@50bb"},
		// A float after text.
		{"100px", "", insertBefore("ccc", leftFloat(20, 10)), "100x50 |0:@20bb@50ccc@90a |10:@0bb@30dddd@80a |20:@0bb@30eeeee |30:@0ccc@40dddd |40:@0bb"},
		{"100px", "", leftFloat(20, 20) + insertBefore("ccc", rightFloat(10, 10)), linesBesideFloat},
		// Something that may make one line higher.
		{"100px", "", leftFloat(20, 20) + insertBefore("dddd", `<b style="font-size:15px">a</b>`), "100x65 |0:@20bb@50ccc@90a |10:@20bb |20:@0a |24:@15dddd@65a |35:@0bb@30eeeee |45:@0ccc@40dddd |55:@0bb"},
		{"100px", "", leftFloat(20, 20) + insertBefore("dddd", `<b style="font-size:16px;line-height:10px">a</b>`), "100x62 |0:@20bb@50ccc@90a |10:@20bb |17:@0a |22:@16dddd@66a |32:@0bb@30eeeee |42:@0ccc@40dddd |52:@0bb"},
		{"100px", "", leftFloat(20, 20) + insertBefore("dddd", `<b style="font-size:4px;line-height:10px">a</b>`), "100x52 |0:@20bb@50ccc@90a |10:@20bb@54dddd |15:@50a |22:@0a@20bb@50eeeee |32:@0ccc@40dddd |42:@0bb"},
		{"100px", "", leftFloat(20, 20) + insertBefore("dddd", `<b style="vertical-align:top"></b>`), "100x50 |0:@20bb@50ccc@90a |10:@20bb@50dddd |20:@0a@20bb@50eeeee |30:@0ccc@40dddd |40:@0bb"},
		{"100px", "", leftFloat(20, 20) + "<ib 20></span> " + besideFloats, "100x52 |2:@50bb |12:@20ccc@60a@80bb |22:@0dddd@50a@70bb |32:@0eeeee@60ccc |42:@0dddd@50bb"},
		{"100px", "", leftFloat(20, 20) + `<div style="display:list-item;list-style-type:'X'">` + besideFloats + "</div>", "100x50 |0:@-10X@20bb@50ccc@90a |10:@20bb@50dddd |20:@0a@20bb@50eeeee |30:@0ccc@40dddd |40:@0bb"},
		{"100px", "display:list-item;list-style-type:'X'", leftFloat(20, 20) + besideFloats, "100x50 |0:@-10X@20bb@50ccc@90a |10:@20bb@50dddd |20:@0a@20bb@50eeeee |30:@0ccc@40dddd |40:@0bb"},
		{"100px", "", leftFloat(20, 20) + "<div>" + insertBefore("dddd", "<ib 20></span>") + "</div>", "100x52 |0:@20bb@50ccc@90a |12:@20bb |22:@0dddd@50a@70bb |32:@0eeeee@60ccc |42:@0dddd@50bb"},
		{"100px", "line-height:0", leftFloat(20, 20) + besideFloats, "100x0 |-5:@20b@20b@20a@20e@20c@20bb@30b@30e@30c@30bb@40e@40cc@50d@50b@50ec@60d@60e@60dc@70d@70dd@80da@90d"},
		// What rules out the scores without floats.
		{"100px", "", leftFloat(20, 20) + scoreLineBreakOff + besideFloats + "</span>", "100x50 |0:@20bb@50ccc@90a |10:@20bb@50dddd |20:@0a@20bb@50eeeee |30:@0ccc@40dddd |40:@0bb"},
		{"100px", "", leftFloat(20, 20) + "<br>" + besideFloats, "100x60 |10:@20bb@50ccc@90a |20:@0bb@30dddd@80a |30:@0bb@30eeeee |40:@0ccc@40dddd |50:@0bb"},
		{"100px", "", leftFloat(20, 20) + "kkkkkkkkk " + besideFloats, "100x80 |20:@0kkkkkkkkk |30:@0bb@30ccc@70a |40:@0bb@30dddd@80a |50:@0bb@30eeeee |60:@0ccc@40dddd |70:@0bb"},
		{"100px", "", leftFloat(20, 20) + besideFloats + " kkkkkkkkkkkk", "100x60 |0:@20bb@50ccc@90a |10:@20bb@50dddd |20:@0a@20bb@50eeeee |30:@0ccc@40dddd |40:@0bb |50:@0kkkkkkkkkkkk"},
		{"100px", "", leftFloat(20, 20) + besideFloats + " " + besideFloats, "100x90 |0:@20bb@50ccc@90a |10:@20bb@50dddd |20:@0a@20bb@50eeeee |30:@0ccc@40dddd |40:@0bb@30bb@60ccc |50:@0a@20bb@50dddd |60:@0a@20bb@50eeeee |70:@0ccc@40dddd |80:@0bb"},
	})
}
