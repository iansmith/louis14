package layout

import (
	"fmt"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// canBreakAfterCase is a block of 10px Ahem, width px wide and with the
// declarations of style, holding markup, and the results of each of its
// lines: a text as its characters in quotes, <> and </> an open and a close
// tag, [] an atomic inline, F a float, A an out-of-flow box, \n a forced break
// and ~ the opportunity of a <wbr>, and R a ruby column. A "|" follows each
// result the line may break after; " / " is between two lines.
type canBreakAfterCase struct {
	width         float64
	style, markup string
	want          string
}

// floatBox and inlineBlockBox are a float and an atomic inline of 10px, and
// outOfFlow is an empty out-of-flow box.
const (
	floatBox       = `<s style="float:left;width:10px;height:10px"></s>`
	outOfFlow      = `<s style="position:absolute"></s>`
	inlineBlockBox = `<s style="display:inline-block;width:10px;height:10px"></s>`
)

// canBreakAfterCases holds what resultCanBreakAfter answers for each result
// of a line that NextLine has returned: the line's trailing collapsible space
// is gone by then, and the text that ends the paragraph ends at an
// opportunity.
var canBreakAfterCases = []canBreakAfterCase{
	// Text: the iterator's answer at the end of the result
	// (ComputeCanBreakAfter). Text the breaker ends inside its item ends at
	// an opportunity, and keeps it when it loses its space (BreakText,
	// core/layout/inline/line_breaker.cc:1737-1738 @ a9f50e52, :1778-1779 @
	// feb46ee8).
	{200, "", `XX YY`, `"XX YY"|`},
	{50, "", `XX YY ZZ`, `"XX YY"| / "ZZ"|`},
	{40, "", `XX&#x200B;YY ZZ`, "\"XX\u200bYY\"| / \"ZZ\"|"},
	{200, "", `XX <b>YY</b> ZZ`, `"XX "| <> "YY" </>| " ZZ"|`},
	{200, "", `XX<b>YY</b>ZZ`, `"XX" <> "YY" </> "ZZ"|`},
	{200, "", `XX<b> YY</b>ZZ`, `"XX" <> " YY" </> "ZZ"|`},
	// A close tag carries the opportunity of the result before it, and has
	// one of its own before a space (HandleCloseTag).
	{200, "", `XX <b>YY </b>ZZ`, `"XX "| <> "YY "| </>| "ZZ"|`},
	{200, "", `XX<b>YY</b> ZZ`, `"XX" <> "YY" </>| " ZZ"|`},
	{200, "", `<b><i>XX </i></b>ZZ`, `<> <> "XX "| </>| </>| "ZZ"|`},
	// Text that does not wrap has none (HandleText, :1500 @ a9f50e52, :1536 @
	// feb46ee8). The close tag that ends it has the one after an ideographic
	// comma, and none after a space (HandleCloseTag, :4061-4062 @ a9f50e52,
	// :4130-4131 @ feb46ee8).
	{200, "", `<b style="white-space:nowrap">XX YY</b>ZZ WW`, `<> "XX YY" </> "ZZ WW"|`},
	{200, "", `<b style="white-space:nowrap">XX </b>ZZ`, `<> "XX " </> "ZZ"|`},
	{200, "", `<b style="white-space:nowrap">XX、</b>ZZ`, "<> \"XX\u3001\" </>| \"ZZ\"|"},
	// Text that wraps in a block that does not: the close tag has the one
	// before the space after it.
	{200, "white-space:nowrap", `XX <b style="white-space:normal">YY ZZ</b> WW`, `"XX " <> "YY ZZ" </>| " WW"`},
	{100, "white-space:nowrap", `XX <b style="white-space:normal">YY ZZ</b> WW`, `"XX " <> "YY ZZ" </>| / "WW"`},
	// A float where the line wraps and nothing but floats and tags is before
	// it (HandleFloat).
	{200, "", floatBox + `XX`, `F| "XX"|`},
	{200, "", floatBox + floatBox + `XX`, `F| F| "XX"|`},
	{200, "", `XX` + floatBox + `YY`, `"XX" F "YY"|`},
	{200, "white-space:nowrap", floatBox + `XX`, `F "XX"`},
	// An out-of-flow box carries the opportunity of the result before it
	// (HandleOutOfFlowPositioned).
	{200, "", `XX ` + outOfFlow + `YY`, `"XX "| A| "YY"|`},
	{200, "", `XX` + outOfFlow + ` YY`, `"XX" A " YY"|`},
	{200, "", outOfFlow + `XX`, `A "XX"|`},
	// An atomic inline: the iterator's answer at the end of its object
	// replacement character (CanBreakAfterAtomicInline).
	{200, "", `XX` + inlineBlockBox + `YY`, `"XX"| []| "YY"|`},
	{200, "", `XX` + inlineBlockBox + `&nbsp;YY`, "\"XX\"| []| \"\u00a0YY\"|"},
	{200, "white-space:nowrap", `XX` + inlineBlockBox + `YY`, `"XX" [] "YY"`},
	// The spaces that begin a preserved line are an item of their own, and a
	// generated break opportunity is after them (InlineItemsBuilder::
	// InsertBreakOpportunityAfterLeadingPreservedSpaces, core/layout/inline/
	// inline_items_builder.cc:1033-1051 @ a9f50e52, :1038-1056 @ feb46ee8).
	// The line may break after a run of spaces whatever follows it, the
	// opportunity included (LazyLineBreakIterator::NextBreakablePosition,
	// platform/text/text_break_iterator.cc:270-291 @ a9f50e52, :289-309 @
	// feb46ee8).
	{200, "white-space:pre-wrap", `  XX  `, `"  "| ~| "XX  "|`},
	{200, "white-space:break-spaces", `  XX  `, `"  "| ~| "XX  "|`},
	{30, "white-space:pre-wrap", `  XX`, `"  "| ~| / "XX"|`},
	// A forced break has none, the opportunity of a <wbr> is one
	// (HandleControlItem).
	{200, "", `XX<br>YY`, `"XX" \n / "YY"|`},
	{200, "", `XX<wbr>YY`, `"XX" ~| "YY"|`},
	// Trailing spaces that hang, which are a result of their own
	// (HandleTrailingSpaces, :2494-2514 @ a9f50e52, :2529-2549 @ feb46ee8),
	// and those that do not.
	{20, "white-space:pre-wrap", `XX  YY`, `"XX"| "  "| / "YY"|`},
	{20, "white-space:break-spaces", `XX  YY`, `"XX "| / " "| / "YY"|`},
	{20, "", `XX <b> </b>YY`, `"XX"| <> </> / "YY"|`},
	// Text that overflows, and the same with a break at any character once
	// it does (HandleOverflow).
	{20, "", `XXXX YY`, `"XXXX"| / "YY"|`},
	{20, "overflow-wrap:anywhere", `XXXX`, `"XX"| / "XX"|`},
	// A break inside a word that word-break allows, and one at a soft hyphen
	// (BreakText).
	{20, "word-break:break-all", `XXXX`, `"XX"| / "XX"|`},
	{30, "", `XX&shy;YY`, "\"XX\u00ad\"| / \"YY\"|"},
	// A ruby column with ruby-text (CanBreakAfterRubyColumn); the close tag
	// of its <ruby> does not carry the column's.
	{200, "", `<ruby>XX<rt>y</rt></ruby>ZZ`, `<> R </> "ZZ"|`},
	{200, "", `<ruby>XX<rt>y</rt></ruby> ZZ`, `<> R </>| " ZZ"|`},
	// A bidi control between the text and the close tag (HandleBidiControlItem).
	{200, "", `XX <bdo dir="rtl">YY</bdo> ZZ`, `"XX "| <> "YY" </> " ZZ"|`},
	// A close tag or an out-of-flow box keeps the opportunity it carried when
	// the line was broken, after the line has lost the space that gave it:
	// HandleCloseTag moves can_break_after to the tag, and
	// RemoveTrailingCollapsibleSpace sets none (core/layout/inline/
	// line_breaker.cc:4036-4043 and :2564-2613 @ a9f50e52, :4105-4112 and
	// :2600-2649 @ feb46ee8). The text that lost the space answers for what is
	// left of it, as above: that is louis14's, Blink's text keeps the flag it
	// had.
	{40, "", `XX <b>YY </b>ZZ`, `"XX" / <> "YY" </>| / "ZZ"|`},
	{10, "", `XX <b>YY </b>ZZ`, `"XX" / <> "YY" </>| / "ZZ"|`},
	{30, "", `<b><i>XX </i></b>ZZ`, `<> <> "XX" </>| </>| / "ZZ"|`},
	{30, "", `XX ` + outOfFlow + `YY`, `"XX" A| / "YY"|`},
	{50, "", `XX<b> </b>ZZZZ`, `"XX" <> "" </>| / "ZZZZ"|`},
	{50, "", `<ruby>XX <rt>y</rt></ruby><b> </b>ZZZZ`, `<> R| </> <> "" </>| / "ZZZZ"|`},
	{50, "", `<i>XX </i><b> </b>ZZZZ`, `<> "XX" </>| <> </> / "ZZZZ"|`},
	// The same where the open tag that ended the line has moved to the next
	// one (RewindTrailingOpenTags).
	{50, "", `XX<b> </b><u>ZZZZ</u>`, `"XX" <> "" </>| / <> "ZZZZ"| </>|`},
	{20, "", `XX<b> </b><u>ZZZZ</u>`, `"XX" <> "" </>| / <> "ZZZZ"| </>|`},
	{40, "", "\u3000<b> </b><u><ruby>XX <rt>y</rt></ruby></u>", "\"\u3000\" <> \"\" </>| / <> <> R| </> </>"},
	// A text the line is broken inside after the breaker has answered for
	// the whole of it has the opportunity of the part that stays
	// (knownResults.cut forgets the one it had): the text after it overflows,
	// and the line goes back to the last opportunity, which is inside the
	// first text. That is after a space that hangs, after one that does not,
	// and after a hyphen; in the last case the second text has an opportunity
	// of its own, which is too far.
	{60, "white-space:pre-wrap", `XX YY<!-- -->XXX`, `"XX"| " "| / "YY" "XXX"|`},
	{60, "white-space:break-spaces", `XX YY<!-- -->XXX`, `"XX "| / "YY" "XXX"|`},
	{40, "", `-XX<!-- -->XX`, `"-"| / "XX" "XX"|`},
	{60, "", "\u3000-XX<!-- -->XX-YY", "\"\u3000-\"| / \"XX\" \"XX-\"| / \"YY\"|"},
}

// canBreakAfterBidiCases are lines whose trailing spaces are split off the
// text before them, which is not of the paragraph's direction: the spaces end
// where the text did, and have its opportunity. That is louis14's, where a
// text answers for its own end: Blink's spaces have no can_break_after, the
// close tag after them has taken it before the split
// (SplitTrailingBidiPreservedSpace, core/layout/inline/
// line_breaker.cc:2837-2842 @ a9f50e52, :2873-2878 @ feb46ee8).
var canBreakAfterBidiCases = []canBreakAfterCase{
	{30, "white-space:pre-wrap", `XX <span dir="rtl">אב </span>YY`, `"XX "| / <> "אב" " "| </>| / "YY"|`},
	{40, "white-space:pre-wrap", `XX <bdo dir="rtl">YY  </bdo>ZZ`, `"XX "| / <> "YY" "  "| </>| / "ZZ"|`},
	{50, "white-space:pre-wrap", `XX <span dir="rtl"><i>אב  </i></span>YY`, `"XX "| <> <> "אב"| "  "| </>| </>| / "YY"|`},
}

// lineBreaker returns a breaker of mode for the markup of c, before its first
// line. With bidi, the items have their bidi levels, as layout gives them.
func (c canBreakAfterCase) lineBreaker(t *testing.T, mode LineBreakerMode, bidi bool) *LineBreaker {
	t.Helper()
	doc, err := html.Parse(ahemBlockPage(c.style, c.markup))
	if err != nil {
		t.Fatalf("parse %q: %v", c.markup, err)
	}
	wdm := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
	tree := buildTestTree(doc.Root.ElementByID("m"), css.ApplyStylesToDocument(doc, 800, 600))
	ctx := testContext()
	ctx.FontConfig = text.DefaultFontConfig()
	var data *InlineItemsData
	if bidi {
		data, _ = prepareInlineLayout(tree, ctx.FontConfig, wdm.Dir)
	} else {
		data = collectShapedInlines(tree, ctx.FontConfig)
	}
	space := NewConstraintSpaceBuilder(wdm, wdm, false).
		SetAvailableSize(LogicalSize{InlineSize: c.width, BlockSize: Indefinite}).
		SetPercentageResolutionInlineSize(c.width).Build()
	return NewLineBreaker(data, ctx, space, ctx.FontConfig, mode)
}

// breakIntoLines breaks the markup of c into lines as mode does and calls each
// with every line, just broken. With bidi, the items have their bidi levels,
// as layout gives them.
func (c canBreakAfterCase) breakIntoLines(t *testing.T, mode LineBreakerMode, bidi bool, each func(lb *LineBreaker, line *LineInfo)) {
	t.Helper()
	lb := c.lineBreaker(t, mode, bidi)
	var line LineInfo
	for lines := 0; lb.NextLine(&line); lines++ {
		if lines > len(lb.itemsData.TextContent)+len(lb.itemsData.Items) {
			t.Fatalf("%q: the breaker does not advance", c.markup)
		}
		each(lb, &line)
	}
}

// describeLines breaks c into lines as mode does and writes them as
// describeResults does, with " / " between two lines.
func (c canBreakAfterCase) describeLines(t *testing.T, mode LineBreakerMode, bidi bool, canBreakAfter func(lb *LineBreaker, line *LineInfo, i int) bool) string {
	t.Helper()
	var lines []string
	c.breakIntoLines(t, mode, bidi, func(lb *LineBreaker, line *LineInfo) {
		lines = append(lines, describeResults(lb, line, canBreakAfter))
	})
	return strings.Join(lines, " / ")
}

// describeResults writes the results of a line in the notation of
// canBreakAfterCase, with "|" after each one canBreakAfter is true of.
func describeResults(lb *LineBreaker, line *LineInfo, canBreakAfter func(lb *LineBreaker, line *LineInfo, i int) bool) string {
	var b strings.Builder
	for i := range line.Results {
		if i > 0 {
			b.WriteByte(' ')
		}
		switch r := &line.Results[i]; r.Item.Type {
		case InlineItemText:
			fmt.Fprintf(&b, `"%s"`, lb.itemsData.TextContent[r.TextStart:r.TextEnd])
		case InlineItemOpenTag:
			b.WriteString("<>")
		case InlineItemCloseTag:
			b.WriteString("</>")
		case InlineItemAtomicInline:
			b.WriteString("[]")
		case InlineItemFloat:
			b.WriteString("F")
		case InlineItemOutOfFlow:
			b.WriteString("A")
		case InlineItemControl:
			b.WriteString(controlText.Replace(lb.itemsData.TextContent[r.TextStart:r.TextEnd]))
		case InlineItemOpenRubyColumn:
			b.WriteString("R")
		default:
			fmt.Fprintf(&b, "?%d", r.Item.Type)
		}
		if canBreakAfter(lb, line, i) {
			b.WriteString("|")
		}
	}
	return b.String()
}

// checkCanBreakAfter compares the lines of each of canBreakAfterCases and of
// canBreakAfterBidiCases, marked by canBreakAfter, with the case's.
func checkCanBreakAfter(t *testing.T, canBreakAfter func(lb *LineBreaker, line *LineInfo, i int) bool) {
	t.Helper()
	check := func(cases []canBreakAfterCase, bidi bool) {
		t.Helper()
		for _, c := range cases {
			if got := c.describeLines(t, LineBreakerContent, bidi, canBreakAfter); got != c.want {
				t.Errorf("%q, %s, width %v:\n got %s\nwant %s", c.markup, c.style, c.width, got, c.want)
			}
		}
	}
	check(canBreakAfterCases, false)
	check(canBreakAfterBidiCases, true)
}

// flagOfResult is CanBreakAfter of result i as the line holds it: nothing is
// asked.
func flagOfResult(_ *LineBreaker, line *LineInfo, i int) bool {
	return line.Results[i].CanBreakAfter
}

// flagAfterLast asks for the last result of the line alone, before its first
// flag is read.
func flagAfterLast(lb *LineBreaker, line *LineInfo, i int) bool {
	if i == 0 {
		lb.resultCanBreakAfter(line, len(line.Results)-1)
	}
	return line.Results[i].CanBreakAfter
}

// The break opportunity after each result of a line, as the line breaker
// answers it for the line it has just broken.
func TestResultCanBreakAfter(t *testing.T) {
	checkCanBreakAfter(t, (*LineBreaker).resultCanBreakAfter)
}

// The answer is a flag of the result, Blink's can_break_after
// (core/layout/inline/inline_item_result.h:165 @ feb46ee8 and @ a9f50e52):
// once the breaker has answered for result n of a line, CanBreakAfter of each
// of the results up to n holds its answer, and every result of a line that
// NextLine returns has it.
func TestInlineItemResultCanBreakAfter(t *testing.T) {
	// Not asked: the line as NextLine returns it.
	checkCanBreakAfter(t, flagOfResult)
	// Asked again for each result in turn: that changes nothing.
	checkCanBreakAfter(t, func(lb *LineBreaker, line *LineInfo, i int) bool {
		lb.resultCanBreakAfter(line, i)
		return line.Results[i].CanBreakAfter
	})
	// Asked again for the last result alone.
	checkCanBreakAfter(t, flagAfterLast)
}

// A line that only sizes its block (LineBreakerMinContent,
// LineBreakerMaxContent) is returned with the flags the breaker asked for
// while it broke the line, not with all of them: finishLine sets the rest only
// for a line that is laid out. Asking for the last result sets those before
// it, to what asking for each in turn answers. The cases' wants are not used:
// these lines break elsewhere.
func TestResultCanBreakAfterOfSizingLine(t *testing.T) {
	for _, mode := range []LineBreakerMode{LineBreakerMinContent, LineBreakerMaxContent} {
		unset := 0
		check := func(cases []canBreakAfterCase, bidi bool) {
			for _, c := range cases {
				want := c.describeLines(t, mode, bidi, func(lb *LineBreaker, line *LineInfo, i int) bool {
					if i == 0 && lb.known.breaksEnd < len(line.Results) {
						unset++
					}
					return lb.resultCanBreakAfter(line, i)
				})
				if got := c.describeLines(t, mode, bidi, flagAfterLast); got != want {
					t.Errorf("mode %d, %q, %s, width %v:\n    asked for the last %s\nasked for each in turn %s", mode, c.markup, c.style, c.width, got, want)
				}
			}
		}
		check(canBreakAfterCases, false)
		check(canBreakAfterBidiCases, true)
		if unset == 0 {
			t.Errorf("mode %d: every line was returned with all its flags set, so this tests nothing", mode)
		}
	}
}

// TestBreakAnywhereIfOverflowOfResult overflows a line with text that has no
// opportunity of its own, after a result that breaks anywhere if the line
// overflows: the line is broken again at any character of that result, and
// after it. It is Blink's break_anywhere_if_overflow of the result (core/
// layout/inline/inline_item_result.h:182 @ a9f50e52 and @ feb46ee8), which
// HandleOverflow collects from the results it walks back over (core/layout/
// inline/line_breaker.cc:4093 and :4249-4255 @ a9f50e52, :4162 and :4318-4324
// @ feb46ee8). Here the text results of the line answer for it
// (breaksAnywhereIfOverflowAt). TestRetryWithOverflowWrap has the same
// retry where the block itself breaks anywhere.
//
// The first case is WPT css-text/overflow-wrap/
// overflow-wrap-anywhere-inline-004.tentative, which Chrome passes. The wants
// of the others follow from that walk: they have not been measured in Chrome.
func TestBreakAnywhereIfOverflowOfResult(t *testing.T) {
	const anywhere = `<span style="overflow-wrap:anywhere">`
	checkLinePositions(t, []linePositionCase{
		{"20px", "", `X` + anywhere + `XX</>XX`, "20x30 |0:@0XX |10:@0X |20:@0XX"},
		{"20px", "", `X<span style="overflow-wrap:break-word">XX</>XX`, "20x30 |0:@0XX |10:@0X |20:@0XX"},
		// The text that overflows is glued to the one that breaks anywhere,
		// which starts the line.
		{"20px", "", anywhere + `XX</>XX`, "20x20 |0:@0XX |10:@0XX"},
		{"20px", "", anywhere + `X</>XX`, "20x20 |0:@0X |10:@0XX"},
		{"20px", "", anywhere + `X</>XXX`, "20x20 |0:@0X |10:@0XXX"},
		{"40px", "", anywhere + `XXX</>XX`, "40x20 |0:@0XXX |10:@0XX"},
		{"30px", "", `XX` + anywhere + `X</>YY ZZ`, "30x30 |0:@0XXX |10:@0YY |20:@0ZZ"},
		{"30px", "", `X ` + anywhere + `XX</>YY`, "30x30 |0:@0X |10:@0XX |20:@0YY"},
		// The text that overflows is glued to it through another text.
		{"40px", "", anywhere + `XX</>Y<b>YY</b>`, "40x20 |0:@0XX |10:@0YYY"},
		// The text that overflows breaks at every character, or has a soft
		// hyphen.
		{"20px", "", `X` + anywhere + `X</><span style="word-break:break-all">XX</>`, "20x20 |0:@0XX |10:@0XX"},
		{"30px", "", anywhere + `XX</>Y&shy;YYY`, "30x30 |0:@0XX |10:@0Y~ |20:@0YYY"},
		// These lines end where they did: the text that overflows is the one
		// that breaks anywhere; the span that breaks anywhere has no text
		// (Blink breaks that line again for the close tag, to the same line:
		// no text breaks at any character); the text
		// that does, does not wrap; nothing overflows; the line had overflowed
		// before the text that breaks anywhere, which a negative margin makes
		// fit (HandleText adds text up to its first opportunity in that state,
		// core/layout/inline/line_breaker.cc:1459-1463 @ a9f50e52, :1495-1499 @
		// feb46ee8).
		{"20px", "", `X` + anywhere + `XX</>X`, "20x20 |0:@0XX |10:@0XX"},
		{"20px", "", `XX` + anywhere + `</>XX`, "20x10 |0:@0XXXX"},
		{"20px", "white-space:nowrap", `X` + anywhere + `XX</>XX`, "20x10 |0:@0XXXXX"},
		{"20px", "", `X<span style="overflow-wrap:anywhere;white-space:nowrap">XX</>XX`, "20x10 |0:@0XXXXX"},
		{"max-content", "", `X` + anywhere + `XX</>XX`, "50x10 |0:@0XXXXX"},
		{"20px", "", `XXX<span style="margin-left:-20px;overflow-wrap:anywhere">X</>YY ZZ`, "20x20 |0:@0XX@10XX@20YY |10:@0ZZ"},
	})
}
