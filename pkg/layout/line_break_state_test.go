package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const preWrapStyle = "white-space:pre-wrap"

// stateNames are the names of the states of a line, as the tests write them.
var stateNames = map[lineBreakState]string{
	lineBreakDone:     "done",
	lineBreakOverflow: "overflow",
	lineBreakTrailing: "trailing",
	lineBreakContinue: "continue",
}

// TestLineBreakStateAtLineEnd breaks blocks of 10px Ahem into lines and
// compares the state each line is returned in with the one Blink's state_ has
// when BreakLine returns (core/layout/inline/line_breaker.cc; the lines are in
// the cases, at a9f50e52 and at feb46ee8). Blink has no test of state_: the
// wants follow from reading BreakLine and its handlers, and have not been
// measured in Chrome.
func TestLineBreakStateAtLineEnd(t *testing.T) {
	for _, c := range []struct {
		mode LineBreakerMode
		canBreakAfterCase
	}{
		// The items run out on a line that still looks for what fits
		// (BreakLine, :1017 and :1030-1040 @ a9f50e52, :1032 and :1045-1055
		// @ feb46ee8).
		{LineBreakerContent, canBreakAfterCase{50, "", `XXX`, "continue"}},
		{LineBreakerMaxContent, canBreakAfterCase{0, "", `XX YY`, "continue"}},
		// The text is broken, and something other than a space follows the
		// space after the break: the line is done (HandleTrailingSpaces,
		// :2521-2524 @ a9f50e52, :2556-2559 @ feb46ee8).
		{LineBreakerContent, canBreakAfterCase{50, "", `XXX XXX`, "done continue"}},
		{LineBreakerContent, canBreakAfterCase{50, preWrapStyle, `XXX  XXX`, "done continue"}},
		{LineBreakerContent, canBreakAfterCase{50, "", `XXXXXXX XX`, "done continue"}},
		// A forced break ends the line (HandleForcedLineBreak, :2939 @
		// a9f50e52, :2975 @ feb46ee8).
		{LineBreakerContent, canBreakAfterCase{50, "", `XX<br>YY`, "done continue"}},
		// So does a block in an inline, the line before it and its own
		// (HandleBlockInInline, :3258 and :3311 @ a9f50e52, :3309 and :3362
		// @ feb46ee8).
		{LineBreakerContent, canBreakAfterCase{50, "", `<span>XX<div>YY</div>ZZ</span>`, "done done continue"}},
		// Text that does not wrap is added whole, with no opportunity after
		// it (HandleText, :1481-1502 @ a9f50e52, :1517-1538 @ feb46ee8). The
		// end of the block sees the overflow (BreakLine, :1030-1034 @
		// a9f50e52, :1045-1049 @ feb46ee8), and there is nowhere to end the
		// line (HandleOverflow, :4289-4294 @ a9f50e52, :4358-4363 @
		// feb46ee8).
		{LineBreakerContent, canBreakAfterCase{50, "white-space:nowrap", `XXXXXXX XX`, "overflow"}},
		// A word that overflows with no opportunity before it can break
		// after: the line takes its trailing items (HandleOverflow,
		// :4284-4287 @ a9f50e52, :4353-4356 @ feb46ee8). There is none, or
		// the next is not trailable and the line ends before it, in that
		// state (BreakLine, :1102-1105 @ a9f50e52, :1117-1120 @ feb46ee8).
		{LineBreakerContent, canBreakAfterCase{50, "", `XXXXXXX`, "trailing"}},
		{LineBreakerContent, canBreakAfterCase{50, "", `XXXXXXX ` + inlineBlockBox, "trailing continue"}},
		// The same for U+3000 that text with hyphenation does not hang, where
		// none of it fits.
		{LineBreakerContent, canBreakAfterCase{30, "hyphens:auto", "XX\u3000<b></b>\u3000" + inlineBlockBox, "trailing continue"}},
		// A box with a margin overflows alone, with nowhere to end the line.
		// The text is added to a line that looks for its first opportunity,
		// and has one after it ("If we're seeking for the first break
		// opportunity, update the state", HandleText, :1357 and :1459-1464 @
		// a9f50e52, :1393 and :1495-1500 @ feb46ee8).
		{LineBreakerContent, canBreakAfterCase{50, "", `<span style="margin-left:60px"></span>XX`, "trailing"}},
		// A box after it is the first opportunity instead: the line ends
		// before the next one ("If |state_| is overflow, break at the
		// earliest break opportunity", BreakLine, :1045-1050 and :1102-1105
		// @ a9f50e52, :1060-1065 and :1117-1120 @ feb46ee8).
		{LineBreakerContent, canBreakAfterCase{50, "", `<span style="margin-left:60px"></span>` + inlineBlockBox + inlineBlockBox, "trailing continue"}},
		// Preserved spaces that end the item hang: the line goes on to the
		// next trailable item (HandleTrailingSpaces, :2533 @ a9f50e52, :2568
		// @ feb46ee8), and there is none.
		{LineBreakerContent, canBreakAfterCase{50, preWrapStyle, `XXXXXXX  `, "trailing"}},
		// Spaces that hang after a word that overflowed with no opportunity
		// are the line's trailing spaces ("Hanging trailing spaces may
		// resolve the overflow", HandleText, :1445-1457 @ a9f50e52,
		// :1481-1493 @ feb46ee8).
		{LineBreakerContent, canBreakAfterCase{50, "", `XXXXXXX<span style="` + preWrapStyle + `">  </span>`, "trailing"}},
		// So the line ends before a space that does not wrap, which is no
		// trailing space (HandleTrailingSpaces, :2441-2444 @ a9f50e52,
		// :2476-2479 @ feb46ee8), though there is no opportunity between the
		// spaces.
		{LineBreakerContent, canBreakAfterCase{50, preWrapStyle, `<span style="white-space:normal">XXXXXXX</span>  <span style="white-space:nowrap"> </span>` + inlineBlockBox, "done continue"}},
		// "Negative margins on open tags may bring the position back"
		// (HandleOpenTag, :3955-3964 @ a9f50e52, :4024-4033 @ feb46ee8): the
		// line that was in its trailing items looks for what fits again, and
		// the text after the tag fits.
		{LineBreakerContent, canBreakAfterCase{50, "", `XXXXXXX<span style="` + preWrapStyle + `">  </span><span style="margin-left:-60px">YY</span>`, "continue"}},
		// A line that sizes its block to min-content overflows from the
		// start (BreakLine, :1012-1018 @ a9f50e52, :1027-1033 @ feb46ee8).
		// Its words are one result, and it takes its trailing items where it
		// can break after them (HandleTextForFastMinContent, :2014-2019 @
		// a9f50e52, :2055-2060 @ feb46ee8).
		{LineBreakerMinContent, canBreakAfterCase{0, "", `XX`, "trailing"}},
		{LineBreakerMinContent, canBreakAfterCase{0, "", `XX YY`, "trailing"}},
		{LineBreakerMinContent, canBreakAfterCase{0, preWrapStyle, `XX  YY`, "trailing"}},
		// A box is not a trailing item: the line ends before it. The line of
		// the box has an opportunity after it where text follows (BreakLine,
		// :1045-1050 @ a9f50e52, :1060-1065 @ feb46ee8), and is done at the
		// text, which is not a space; with nothing after the box it stays as
		// it started.
		{LineBreakerMinContent, canBreakAfterCase{0, "", `XX ` + inlineBlockBox, "trailing overflow"}},
		{LineBreakerMinContent, canBreakAfterCase{0, "", `XX ` + inlineBlockBox + `YY`, "trailing done trailing"}},
	} {
		var states []string
		c.breakIntoLines(t, c.mode, false, func(lb *LineBreaker, _ *LineInfo) {
			states = append(states, stateNames[lb.state])
		})
		if got := strings.Join(states, " "); got != c.want {
			t.Errorf("mode %d, %q, %s, width %v: the lines end in the states %q, want %q", c.mode, c.markup, c.style, c.width, got, c.want)
		}
	}
}

// TestPreviousLineHadForcedBreak checks that each line knows whether the one
// before it ended with a forced break: the first has none before it, and the
// lines of a ruby column are asked for the line the column is on
// (previous_line_had_forced_break_, LineBreaker::PrepareNextLine, core/layout/
// inline/line_breaker.cc:814-829 @ feb46ee8). A line that is started again, as
// in another line opportunity, knows the same.
func TestPreviousLineHadForcedBreak(t *testing.T) {
	for _, c := range []canBreakAfterCase{
		{50, "", `XXX XXX`, "false false"},
		{50, "", `XX<br>YYY YYY`, "false true false"},
		{50, "", `<br><br>YY`, "false true true"},
		{50, preWrapStyle, "XX\nYY", "false true"},
	} {
		var got []string
		c.breakIntoLines(t, LineBreakerContent, false, func(lb *LineBreaker, line *LineInfo) {
			first, ended := lb.previousLineHadForcedBreak, lb.isForcedBreak
			got = append(got, fmt.Sprint(first))
			for range 2 {
				lb.rewindForRetry(line, 0)
				lb.NextLine(line)
				if lb.previousLineHadForcedBreak != first || lb.isForcedBreak != ended {
					t.Errorf("%q, line %d: it differs when it is started again", c.markup, len(got))
				}
			}
			sub := NewLineBreaker(lb.itemsData, lb.ctx, lb.space, lb.fonts, LineBreakerMaxContent)
			sub.parent = lb
			sub.prepareNextLine(&LineInfo{})
			if sub.previousLineHadForcedBreak != lb.previousLineHadForcedBreak || sub.isForcedBreak != lb.isForcedBreak {
				t.Errorf("%q, line %d: a line of a ruby column differs from its line", c.markup, len(got))
			}
		})
		if got := strings.Join(got, " "); got != c.want {
			t.Errorf("%q, %s: after a forced break: %q, want %q", c.markup, c.style, got, c.want)
		}
	}
}

// TestOverflowOfEmptyLine checks that a line with nothing on it that has
// overflowed, as beside a text-indent wider than its room, does not end: it
// looks for its first opportunity (HandleOverflow, core/layout/inline/
// line_breaker.cc:4289-4294 @ a9f50e52, :4358-4363 @ feb46ee8).
// HandleOverflowIfNeeded answers that it handled an overflow (:619-625 @
// a9f50e52, :623-629 @ feb46ee8).
func TestOverflowOfEmptyLine(t *testing.T) {
	lb := canBreakAfterCase{width: 50, markup: `XX`}.lineBreaker(t, LineBreakerContent, false)
	lb.state, lb.position = lineBreakContinue, 60
	if !lb.handleOverflowIfNeeded(&LineInfo{}) || lb.state != lineBreakOverflow {
		t.Errorf("the empty line does not overflow, or is in the state %s, want %s", stateNames[lb.state], stateNames[lineBreakOverflow])
	}
}

// TestHandleTrailingSpaces calls handleTrailingSpaces at an offset of a text
// item, on a line that is in its trailing items, once for each case of
// Blink's HandleTrailingSpaces (core/layout/inline/line_breaker.cc:2426-2534
// @ a9f50e52, :2461-2569 @ feb46ee8), in its order. The line has the text of
// the item before the offset where before is set. What is checked is what the
// function leaves: the state, the offset, and the results of the line, each
// with its size, and with a "*" where it has only trailing spaces that hang
// (has_only_pre_wrap_trailing_spaces, core/layout/inline/
// inline_item_result.h:171 @ a9f50e52 and @ feb46ee8).
func TestHandleTrailingSpaces(t *testing.T) {
	for _, c := range []struct {
		name          string
		mode          LineBreakerMode
		style, markup string
		offset        int
		before        bool
		wantState     lineBreakState
		wantOffset    int
		wantResults   string
	}{
		// :2441-2444 @ a9f50e52, :2476-2479 @ feb46ee8.
		{"text that does not wrap", LineBreakerContent, "white-space:nowrap", `XX YY`, 2, true,
			lineBreakDone, 2, `"XX":20`},
		// :2449-2456 @ a9f50e52, :2484-2491 @ feb46ee8.
		{"not a space, collapsing", LineBreakerContent, "", `XX YY`, 3, false,
			lineBreakDone, 3, ``},
		// :2458-2462 and :2521-2524 @ a9f50e52, :2493-2497 and :2556-2559 @
		// feb46ee8.
		{"a collapsible space, text after it", LineBreakerContent, "", `XX YY`, 2, true,
			lineBreakDone, 3, `"XX":20`},
		// :2525-2533 @ a9f50e52, :2560-2568 @ feb46ee8: the item has a
		// result on the line already.
		{"a collapsible space that ends the item", LineBreakerContent, "", `XX <b>YY</b>`, 2, true,
			lineBreakTrailing, 3, `"XX":20`},
		// The same, and "the item hasn't been added to `line_info`, add an
		// empty text item" (:2527-2531 @ a9f50e52, :2562-2566 @ feb46ee8).
		{"a collapsible space that is the item", LineBreakerContent, "", `<i>XX</i> <b>YY</b>`, 2, false,
			lineBreakTrailing, 3, `"":0`},
		// :2480-2485 @ a9f50e52, :2515-2520 @ feb46ee8.
		{"not a space, preserving", LineBreakerContent, preWrapStyle, `XX  YY`, 4, false,
			lineBreakDone, 4, ``},
		// :2476-2479, :2493-2515 and :2521-2524 @ a9f50e52, :2511-2514,
		// :2528-2550 and :2556-2559 @ feb46ee8.
		{"preserved spaces, text after them", LineBreakerContent, preWrapStyle, `XX  YY`, 2, true,
			lineBreakDone, 4, `"XX":20 "  "*:20`},
		// :2525-2533 @ a9f50e52, :2560-2568 @ feb46ee8: no empty item, the
		// spaces are the item's result.
		{"preserved spaces that end the item", LineBreakerContent, preWrapStyle, `XX  <b>YY</b>`, 2, true,
			lineBreakTrailing, 4, `"XX":20 "  "*:20`},
		// U+3000 hangs where spaces collapse too (:2447-2448 and :2471 @
		// a9f50e52, :2482-2483 and :2506 @ feb46ee8), with the collapsible
		// space after it (IsBreakableSpaceOrOtherSeparator, :2477-2479 @
		// a9f50e52, :2512-2514 @ feb46ee8).
		{"U+3000, collapsing", LineBreakerContent, "", "XX\u3000\u3000YY", 2, true,
			lineBreakDone, 8, `"XX":20 "\u3000\u3000"*:20`},
		{"U+3000 and a collapsible space", LineBreakerContent, "", "XX\u3000 YY", 2, true,
			lineBreakDone, 6, `"XX":20 "\u3000 "*:20`},
		// Spaces of break-spaces do not hang: nothing is taken (:2471 and
		// :2521-2524 @ a9f50e52, :2506 and :2556-2559 @ feb46ee8).
		{"break-spaces", LineBreakerContent, "white-space:break-spaces", `XX  YY`, 2, true,
			lineBreakDone, 2, `"XX":20`},
		// The spaces that hang have no size where the line sizes its block to
		// min-content (:2498-2510 @ a9f50e52, :2533-2545 @ feb46ee8).
		{"preserved spaces, min-content", LineBreakerMinContent, preWrapStyle, `XX  YY`, 2, true,
			lineBreakDone, 4, `"XX":20 "  "*:0`},
		{"U+3000, min-content", LineBreakerMinContent, "", "XX\u3000YY", 2, true,
			lineBreakDone, 5, `"XX":20 "\u3000"*:0`},
	} {
		lb := canBreakAfterCase{style: c.style, markup: c.markup, width: 50}.lineBreaker(t, c.mode, false)
		lb.currentItemIndex = slices.IndexFunc(lb.itemsData.Items, func(item *InlineItem) bool {
			return item.Type == InlineItemText && item.StartOffset <= c.offset && c.offset < item.EndOffset
		})
		if lb.currentItemIndex < 0 {
			t.Fatalf("%s: no text item of %q holds offset %d", c.name, c.markup, c.offset)
		}
		item := lb.itemsData.Items[lb.currentItemIndex]
		var line LineInfo
		if c.before {
			lb.addText(item, &line, item.StartOffset, c.offset, lb.shapedTextOf(item, item.StartOffset, c.offset))
		}
		lb.currentTextOffset = c.offset
		lb.state = lineBreakTrailing
		lb.handleTrailingSpaces(item, &line)

		var results []string
		for i := range line.Results {
			r := &line.Results[i]
			mark := ""
			if r.hasOnlyPreWrapTrailingSpaces {
				mark = "*"
			}
			results = append(results, fmt.Sprintf("%q%s:%v", lb.itemsData.TextContent[r.TextStart:r.TextEnd], mark, r.InlineSize))
		}
		if got := strings.Join(results, " "); lb.state != c.wantState || lb.currentTextOffset != c.wantOffset || got != c.wantResults {
			t.Errorf("%s (%q, %s, from %d):\n got state %s, offset %d, results %s\nwant state %s, offset %d, results %s", c.name, c.markup, c.style, c.offset,
				stateNames[lb.state], lb.currentTextOffset, got, stateNames[c.wantState], c.wantOffset, c.wantResults)
		}
	}
}

// TestHangingSpacesInMinContent is WPT css-text/white-space/
// hanging-whitespace-005, which Chrome passes: the space and the tab that end
// a line of pre-wrap hang, in two items, so the block's min-content size is
// that of the box before them. The spaces have no size on the line that sizes
// the block, though their shape results are as long as anywhere.
func TestHangingSpacesInMinContent(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"min-content", preWrapStyle, "<ib 60></> <span>\t</>", "60x12"},
	})
}

// describeLinesWithSizes breaks c into lines as mode does and writes the
// results of each as describeResults does, without the opportunities, then
// "=" and the size of the line.
func (c canBreakAfterCase) describeLinesWithSizes(t *testing.T, mode LineBreakerMode) string {
	t.Helper()
	noFlag := func(*LineBreaker, *LineInfo, int) bool { return false }
	var lines []string
	c.breakIntoLines(t, mode, false, func(lb *LineBreaker, line *LineInfo) {
		lines = append(lines, fmt.Sprintf("%s =%v", describeResults(lb, line, noFlag), line.Width))
	})
	return strings.Join(lines, " / ")
}

// checkLinesWithSizes breaks each case into lines as mode does and compares
// what describeLinesWithSizes writes of them with the want of the case.
func checkLinesWithSizes(t *testing.T, mode LineBreakerMode, cases []canBreakAfterCase) {
	t.Helper()
	for _, c := range cases {
		if got := c.describeLinesWithSizes(t, mode); got != c.want {
			t.Errorf("%q (%s) at %vpx:\n got %s\nwant %s", c.markup, c.style, c.width, got, c.want)
		}
	}
}

// TestCollapsibleSpaceAfterHangingSpaces has U+3000 and a collapsible space
// end a line. HandleTrailingSpaces takes both as one result that hangs, with
// no size where the line sizes its block to min-content, and leaves
// trailing_whitespace_ at kPreserved (core/layout/inline/line_breaker.cc:
// 2471-2515 @ a9f50e52, :2506-2550 @ feb46ee8), so that
// ComputeTrailingCollapsibleSpace finds no space to remove (:2651-2657 @
// a9f50e52, :2687-2693 @ feb46ee8): the result keeps its text and its size.
// That holds where the item goes on after the spaces, and where a box or text
// that does not wrap follows them. Where they end their item and text that
// collapses follows, the line is done at that text, which sets kCollapsible
// because a space is before it (:2449-2455 @ a9f50e52, :2484-2490 @ feb46ee8):
// the space is removed, and the result takes the size of what is left, to
// min-content too (RemoveTrailingCollapsibleSpace, :2580-2586 @ a9f50e52,
// :2616-2622 @ feb46ee8). An open tag that ends the line and moves to the
// next one has the line look for a space to remove afresh (Rewind, :4442 @
// a9f50e52, :4511 @ feb46ee8), and it is removed there too. The sizes of the
// first line are those of Chrome 159.
func TestCollapsibleSpaceAfterHangingSpaces(t *testing.T) {
	for _, c := range []struct {
		markup                   string
		wantContent, wantMinimum string
	}{
		{"XX <b>\u3000 YY</b>",
			"\"XX\" <> \"\u3000 \" =40 / \"YY\" </> =20",
			"\"XX\" <> \"\u3000 \" =20 / \"YY\" </> =20"},
		{"XX <b>\u3000 </b>" + inlineBlockBox,
			"\"XX\" <> \"\u3000 \" </> =40 / [] =10",
			"\"XX\" <> \"\u3000 \" </> =20 / [] =10"},
		{"XX <b>\u3000 </b><i style=\"white-space:nowrap\">YY</i>",
			"\"XX\" <> \"\u3000\" </> =30 / <> \"YY\" </> =20",
			"\"XX\" <> \"\u3000\" </> =30 / <> \"YY\" </> =20"},
		{"XX <b>\u3000 </b>YY",
			"\"XX\" <> \"\u3000\" </> =30 / \"YY\" =20",
			"\"XX\" <> \"\u3000\" </> =30 / \"YY\" =20"},
		{"XX <b>\u3000 </b><i>YY</i>",
			"\"XX\" <> \"\u3000\" </> =30 / <> \"YY\" </> =20",
			"\"XX\" <> \"\u3000\" </> =30 / <> \"YY\" </> =20"},
	} {
		lines := canBreakAfterCase{width: 20, markup: c.markup}
		if got := lines.describeLinesWithSizes(t, LineBreakerContent); got != c.wantContent {
			t.Errorf("%q:\n got %s\nwant %s", c.markup, got, c.wantContent)
		}
		if got := lines.describeLinesWithSizes(t, LineBreakerMinContent); got != c.wantMinimum {
			t.Errorf("%q, min-content:\n got %s\nwant %s", c.markup, got, c.wantMinimum)
		}
	}
}

// TestMinContentLineEndsBeforeOutOfFlowBox has an out-of-flow box follow the
// space after a word, on a line that sizes its block to min-content. The word
// leaves the line looking for its first opportunity (HandleTextForFastMinContent,
// core/layout/inline/line_breaker.cc:2014-2019 @ a9f50e52, :2055-2060 @
// feb46ee8), the space is one (BreakLine, :1045-1050 @ a9f50e52, :1060-1065 @
// feb46ee8), and the box is no trailing item, so the line ends before it
// (IsTrailableItemType, :226-231 @ a9f50e52, :227-232 @ feb46ee8; BreakLine,
// :1099-1105 @ a9f50e52, :1114-1120 @ feb46ee8). The negative margin keeps
// the space out of the fast path of the word (:1872-1876 @ a9f50e52,
// :1913-1917 @ feb46ee8). The want follows from reading these: it has not
// been measured in Chrome.
func TestMinContentLineEndsBeforeOutOfFlowBox(t *testing.T) {
	c := canBreakAfterCase{markup: `XX<b style="margin-left:-30px"> </b><a style="position:absolute"></a>YY ZZ`}
	if got, want := c.describeLinesWithSizes(t, LineBreakerMinContent), `"XX" <> "" </> =0 / A "YY ZZ" =20`; got != want {
		t.Errorf("%q:\n got %s\nwant %s", c.markup, got, want)
	}
}

// TestSpacesAfterOverflow has a line overflow before spaces, or with nowhere
// to end before U+3000, and checks where it ends. The wants follow from
// reading Blink (core/layout/inline/line_breaker.cc; the lines are in the
// cases, at a9f50e52 and at feb46ee8); the lines of the cases of text before
// U+3000 are those of Chrome 159.
func TestSpacesAfterOverflow(t *testing.T) {
	const wideBox = `<s style="display:inline-block;width:70px;height:10px"></s>`
	checkLinesWithSizes(t, LineBreakerContent, []canBreakAfterCase{
		// A box overflows a line with nowhere to end before it. The
		// collapsible space after it is skipped, which lets the line break
		// after the box (HandleTrailingSpaces, :2458-2470 @ a9f50e52,
		// :2493-2505 @ feb46ee8), so the line is in its trailing items
		// (HandleText, :1363-1371 @ a9f50e52, :1399-1407 @ feb46ee8;
		// HandleOverflow, :4284-4287 @ a9f50e52, :4353-4356 @ feb46ee8) and
		// the U+3000 after the space hangs on it (:2471-2515 @ a9f50e52,
		// :2506-2550 @ feb46ee8).
		{50, "", wideBox + " \u3000", "[] \"\u3000\" =80"},
		{50, "", "XX " + wideBox + " \u3000", "\"XX\" =20 / [] \"\u3000\" =80"},
		{50, "", wideBox + " \u3000YY", "[] \"\u3000\" =80 / \"YY\" =20"},
		// Text overflows with no opportunity, and U+3000 follows it in an
		// item of its own. The line ends after it, before "!" as before a
		// letter. word-break: break-all changes none of this.
		{50, "", "XXXXXXXX<b>\u3000</b>!", "\"XXXXXXXX\" <> \"\u3000\" </> =90 / \"!\" =10"},
		{50, "", "XXXXXXXX<b style=\"word-break:break-all\">\u3000</b>!", "\"XXXXXXXX\" <> \"\u3000\" </> =90 / \"!\" =10"},
		{50, "", "XXXXXXXX<b>\u3000</b>Y", "\"XXXXXXXX\" <> \"\u3000\" </> =90 / \"Y\" =10"},
		{50, "", "XXXXXXXX<b style=\"word-break:break-all\">\u3000</b>Y", "\"XXXXXXXX\" <> \"\u3000\" </> =90 / \"Y\" =10"},
		// A preserved space is a breakable space: the line ends after it.
		{50, "", `XXXXXXXX<b style="` + preWrapStyle + `"> </b>!`, `"XXXXXXXX" <> " " </> =90 / "!" =10`},
		// The margin of an open tag overflows the line, and a collapsible
		// space follows it. The space is skipped before anything is rewound,
		// and the line is done (HandleText, :1363-1371 @ a9f50e52,
		// :1399-1407 @ feb46ee8): the open tag, with nothing after it, starts
		// the next line. The U+3000 hangs in a result of its own.
		{30, "", "X\u3000<b style=\"margin-left:60px\"> Y</b>", "\"X\" \"\u3000\" =20 / <> \"Y\" </> =70"},
		{30, "overflow-wrap:anywhere", "X\u3000<b style=\"margin-left:60px\"> Y</b>", "\"X\" \"\u3000\" =20 / <> \"Y\" </> =70"},
		// A line that has overflowed takes its first opportunity, here after
		// a <wbr> or a close tag before a space, and is in its trailing items
		// from there (BreakLine, :1045-1050 @ a9f50e52, :1060-1065 @
		// feb46ee8): a collapsible space is skipped, and leaves an empty
		// result where it is all of its item (HandleTrailingSpaces,
		// :2458-2470 and :2525-2532 @ a9f50e52, :2493-2505 and :2560-2567 @
		// feb46ee8).
		{0, "", "XX<wbr> <b>\u3000</b>", "\"XX\" ~ \"\" <> \"\u3000\" </> =30"},
		{0, "", "<b style=\"margin-right:-30px\">-</b> <b>\u3000</b>", "<> \"-\" </> \"\" <> \"\u3000\" </> =-10"},
	})
}

// TestMinContentLineEndsAtFirstOpportunity breaks lines that size their block
// to min-content. Such a line starts as one that has overflowed (BreakLine,
// core/layout/inline/line_breaker.cc:1012-1018 @ a9f50e52, :1027-1033 @
// feb46ee8): it ends at its first opportunity (:1045-1050 @ a9f50e52,
// :1060-1065 @ feb46ee8), and from there takes only trailing items, with
// spaces that hang at no size (HandleTrailingSpaces, :2500-2511 @ a9f50e52,
// :2535-2546 @ feb46ee8). The cases are those the fast path of a word does
// not take (HandleTextForFastMinContent, :1872-1876 @ a9f50e52, :1913-1917 @
// feb46ee8, after a negative margin) or does not reach (the line is in its
// trailing items before the text). The wants follow from reading these: they
// have not been measured in Chrome.
func TestMinContentLineEndsAtFirstOpportunity(t *testing.T) {
	const pulled = `<b style="margin-left:-60px">`
	checkLinesWithSizes(t, LineBreakerMinContent, []canBreakAfterCase{
		// After a negative margin the words fit the line, which ends at the
		// first opportunity all the same: after a close tag before a space
		// (HandleCloseTag, :4046-4060 @ a9f50e52, :4115-4129 @ feb46ee8),
		// after a hyphen, after a box (CanBreakAfterAtomicInline, :1168-1186
		// @ a9f50e52, :1183-1201 @ feb46ee8). Before a hyphen there is none.
		{0, "", pulled + `XX</b> YY`, `<> "XX" </> =0 / "YY" =20`},
		{0, "", pulled + `XX </b>YY`, `<> "XX" </> =0 / "YY" =20`},
		{0, "", pulled + `XX-</b>YY`, `<> "XX-" </> =0 / "YY" =20`},
		{0, "", pulled + inlineBlockBox + ` YY</b>`, `<> [] =0 / "YY" </> =20`},
		{0, "", pulled + `XX</b>-YY`, `<> "XX" </> "-YY" =0`},
		// A <wbr> is an opportunity, in text that does not wrap too
		// (HandleControlItem, :2976-2986 @ a9f50e52, :3010-3020 @ feb46ee8):
		// the text after it starts the next line, and a collapsible space
		// before that text is skipped.
		{0, "white-space:nowrap", `<b style="margin-left:60px"><wbr>YY</b>`, `<> ~ =60 / "YY" </> =20`},
		// A soft hyphen where the line may break has the size of its hyphen,
		// at the end of the block too (HandleTextForFastMinContent, :1968 @
		// a9f50e52, :2009 @ feb46ee8; 10px in Chrome 159).
		{0, "", "<b style=\"margin-left:60px\"><wbr> \u00ad</b>", "<> ~ =60 / \"\u00ad\" </> =10"},
		// U+3000 after a <wbr> hangs at no size, with the spaces after it,
		// and the line is done at other text.
		{0, "", "<wbr>\u3000-", "~ \"\u3000\" =0 / \"-\" =10"},
		{0, "", "<b><wbr>\u3000 \u3000</b>", "<> ~ \"\u3000 \u3000\" </> =0"},
		// The U+3000 that ends an item hangs at no size; the line is done at
		// the text after it, which has a space before it, so that space is
		// removed and the result that had it is measured again, at its size
		// (RemoveTrailingCollapsibleSpace, :2580-2586 @ a9f50e52, :2616-2622
		// @ feb46ee8).
		{0, "", "<b>\u3000 </b>\u3000 <b>Y</b>", "<> \"\u3000\" </> \"\u3000\" =20 / <> \"Y\" </> =10"},
	})
}

// TestMinContentLineEndsAfterRubyColumn has text or a box follow a ruby column
// with ruby-text on a line that sizes its block to min-content. The line may
// break after the column where its base text may break before the text after
// it, which is asked past the control that ends the column
// (CanBreakAfterRubyColumn, core/layout/inline/line_breaker.cc:3640-3667 @
// a9f50e52, :3697-3724 @ feb46ee8); that is the first opportunity of the line,
// which ends there (BreakLine, :1045-1050 @ a9f50e52, :1060-1065 @ feb46ee8).
// The wants follow from reading Blink, but for the row that says otherwise,
// and have not been measured in Chrome.
func TestMinContentLineEndsAfterRubyColumn(t *testing.T) {
	const column = `<ruby>漢<rt>Y</rt></ruby>`
	checkLinesWithSizes(t, LineBreakerMinContent, []canBreakAfterCase{
		{0, "", "<ruby>XX<rt>Y</rt></ruby>あ", "<> R </> =20 / \"あ\" =10"},
		{0, "", column + "字字字", "<> R </> =10 / \"字字字\" =10"},
		{0, "", column + column + column, "<> R </> =10 / <> R </> =10 / <> R </> =10"},
		// No opportunity between the letters of the base and those after it.
		{0, "", "<ruby>XX<rt>Y</rt></ruby>YY", `<> R </> "YY" =40`},
		// The text after a column starts past the controls of ruby columns,
		// not past that of another element (IgnorableBidiControlLength,
		// :1303-1320 @ a9f50e52, :1339-1356 @ feb46ee8): none before the
		// control of a base that isolates. Text in an element that isolates
		// is asked about at its own start, and has the line break before it;
		// that is not read out of Blink.
		{0, "", column + "<ruby><bdi>漢</bdi><rt>Y</rt></ruby>", "<> R </> <> R </> =20"},
		{0, "", "<ruby>XX<rt>Y</rt></ruby><bdi>あ</bdi>", "<> R </> =20 / <> \"あ\" </> =10"},
		// On the line that may end after its column, text goes to
		// HandleTrailingSpaces (HandleText, :1331-1335 @ a9f50e52, :1367-1371
		// @ feb46ee8), which is done at text that does not wrap (:2441-2444
		// @ a9f50e52, :2476-2479 @ feb46ee8); the open tag before that text
		// goes to the next line with it (RewindTrailingOpenTags, :2536-2560
		// @ a9f50e52, :2571-2596 @ feb46ee8).
		{0, "", `<ruby>XX<rt>Y</rt></ruby><span style="white-space:nowrap">あ字</span>`, `<> R </> =20 / <> "あ字" </> =20`},
		// It ends before an out-of-flow box, which is not trailable
		// (BreakLine, :1099-1105 and :1134-1135 @ a9f50e52, :1114-1120 and
		// :1149-1150 @ feb46ee8): the box starts the next line. The box has
		// no character in the text (AppendOutOfFlowPositioned,
		// core/layout/inline/inline_items_builder.cc:1347-1353 @ a9f50e52,
		// :1353-1359 @ feb46ee8), so the column is asked about the text after
		// the box; with no text after the box, the end of the text is an
		// opportunity (IsBreakable, platform/text/text_break_iterator.h:185-194
		// @ a9f50e52, :174-183 @ feb46ee8). Without an opportunity after the
		// column, as between XX and YY, the box goes on its line.
		{0, "", column + outOfFlow, "<> R </> =10 / A =0"},
		{0, "", column + outOfFlow + "字", `<> R </> =10 / A "字" =10`},
		{0, "", "<ruby>XX<rt>Y</rt></ruby>" + outOfFlow + "YY", `<> R </> A "YY" =40`},
	})
	// The column holds the answer as its flag, and so does the text, at the end
	// of the block (HandleTextForFastMinContent, :2014 @ a9f50e52, :2055 @
	// feb46ee8).
	flagged := canBreakAfterCase{0, "", "<ruby>XX<rt>Y</rt></ruby>あ", `<> R| </> / "あ"|`}
	if got := flagged.describeLines(t, LineBreakerMinContent, false, flagOfResult); got != flagged.want {
		t.Errorf("%q:\n got %s\nwant %s", flagged.markup, got, flagged.want)
	}
}

// TestNoBreakBeforeFirstResult breaks three lines sized to min-content with
// one LineInfo: the first can break in its trailing spaces, and the second, a
// box, has none. None has an opportunity before its first result: Blink has
// the opportunity on the results of the line, which each line starts without
// (can_break_after, core/layout/inline/inline_item_result.h:165 @ a9f50e52
// and @ feb46ee8).
func TestNoBreakBeforeFirstResult(t *testing.T) {
	var got []bool
	c := canBreakAfterCase{markup: `XX ` + inlineBlockBox + `YY`}
	c.breakIntoLines(t, LineBreakerMinContent, false, func(lb *LineBreaker, line *LineInfo) {
		got = append(got, lb.resultCanBreakAfter(line, -1))
	})
	if want := []bool{false, false, false}; !slices.Equal(got, want) {
		t.Errorf("%q: the lines can break before their first result: %v, want %v", c.markup, got, want)
	}
}
