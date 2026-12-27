package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// Where the line ends when a run of spaces with U+3000 in it does not fit,
// with every want measured in Chrome 158 (Ahem, a character is 1 wide; I
// stands for U+3000, ~ for a soft hyphen).
//
// Without hyphenation ShapingLineBreaker::ShapeLine ends the text before the
// run: LineBreaker::HandleTrailingSpaces hangs the whole run if it starts with
// U+3000, or skips the one collapsible space it starts with, and the line is
// done. With it, a break opportunity is the one Hyphenate returns, which has
// no non_hangable_run_end: the text keeps the spaces that fit, and
// HandleTrailingSpaces goes on from there
// (platform/fonts/shaping/shaping_line_breaker.cc:142-171, :173-209 and
// :377-431; core/layout/inline/line_breaker.cc:2426-2533, both @ a9f50e52).
func TestLineEndsInIdeographicSpaces(t *testing.T) {
	const run = "XX IIIIII XX"
	hangs, ownLine := []string{"XX IIIIII ", "XX"}, []string{"XX ", "IIIIII ", "XX"}
	for _, c := range []struct {
		hyphens, lang string
		style         string // One more declaration.
		content       string // <b> is an inline box.
		width         float64
		want          []string
	}{
		{"auto", "en", "", run, 4, hangs},
		{"auto", "en", "", run, 3, hangs},
		{"auto", "EN-au", "", run, 4, hangs},
		// "XX " with its space does not fit.
		{"auto", "en", "", run, 2.5, ownLine},
		{"auto", "en", "", run, 2, ownLine},
		{"auto", "en", "", "XXXX II XX", 2, []string{"XXXX ", "II ", "XX"}},
		{"auto", "en", "", "X XX III XX", 4, []string{"X XX ", "III ", "XX"}},
		{"auto", "en", "", "X XX III XX", 5, []string{"X XX III ", "XX"}},
		// One collapsible space after the run ends the line.
		{"auto", "en", "", "XX I XX", 4, []string{"XX I ", "XX"}},
		{"auto", "en", "", "XX I II XX", 4, []string{"XX I ", "II ", "XX"}},
		{"auto", "en", "", "XXI I XX", 3, []string{"XXI ", "I ", "XX"}},
		// The run hangs without the text no break is allowed before.
		{"auto", "en", "", "XX II!XX", 4, []string{"XX II", "!XX"}},
		// No dictionary, no hyphenation.
		{"auto", "", "", run, 4, ownLine},
		{"auto", "xx", "", run, 4, ownLine},
		{"auto", "en", "", "mention", 5, []string{"men", "tion"}},
		{"auto", "", "", "mention", 5, []string{"mention"}},
		{"manual", "en", "", run, 4, ownLine},
		{"none", "en", "", run, 4, ownLine},
		{"manual", "en", "", "XX II!XX", 4, []string{"XX ", "II!XX"}},
		// Preserved spaces are not skipped: they hang with the run, which
		// needs no hyphenation then.
		{"manual", "en", "white-space:pre-wrap", run, 4, hangs},
		{"manual", "en", "white-space:pre-wrap", run, 2, hangs},
		{"manual", "en", "white-space:pre-wrap", "XX  III  XX", 4, []string{"XX  III  ", "XX"}},
		{"auto", "en", "white-space:pre-wrap", "XX I I XX", 2, []string{"XX I I ", "XX"}},
		// The run ends the item.
		{"auto", "en", "", "XX III", 3, []string{"XX III"}},
		{"auto", "en", "", "XX III", 2, []string{"XX ", "III"}},
		{"manual", "en", "", "XX III", 4, []string{"XX ", "III"}},
		{"manual", "en", "", "XX III", 2, []string{"XX ", "III"}},
		{"manual", "en", "", "XX I", 4, []string{"XX I"}},
		{"auto", "en", "", "XX I II", 4, []string{"XX I ", "II"}},
		{"auto", "en", "", "XX I II", 3, []string{"XX I II"}},
		{"manual", "en", "", "XX I II", 3, []string{"XX ", "I II"}},
		{"manual", "en", "", "XX III<b>XX</b>", 4, []string{"XX ", "III", "XX"}},
		{"auto", "en", "", "XX III<b>XX</b>", 4, []string{"XX III", "XX"}},
		{"manual", "en", "", "XXI I<b>XX</b>", 3, []string{"XXI I", "XX"}},
		{"auto", "en", "", "XXI I<b>XX</b>", 3, []string{"XXI ", "IXX"}},
		{"manual", "en", "white-space:pre-wrap", "XX III", 4, []string{"XX III"}},
		{"manual", "en", "white-space:break-spaces", "XXIII", 3, []string{"XXI", "II"}},
		// A run that starts with U+3000 hangs whole.
		{"manual", "en", "", "XXI I XX", 3, []string{"XXI I ", "XX"}},
		{"manual", "en", "", "XXI I XX", 7, []string{"XXI I ", "XX"}},
		{"auto", "en", "", "XXI I XX", 2, []string{"XXI I ", "XX"}},
		{"manual", "en", "", "XXI I!X", 3, []string{"XXI I", "!X"}},
		// The text ends before the run even when more of it fits.
		{"manual", "en", "", "XX III XX", 7, []string{"XX ", "III XX"}},
		{"manual", "en", "", "XX I I XX", 7, []string{"XX ", "I I XX"}},
		{"manual", "en", "", "XX I I XX", 5, []string{"XX ", "I ", "I XX"}},
		{"manual", "en", "", "XX I I XX", 3, []string{"XX ", "I I ", "XX"}},
		// The run starts or goes on in the next item (kTrailing).
		{"manual", "en", "", "XX <b>II</b> YY", 2, []string{"XX II ", "YY"}},
		{"manual", "en", "", "XX <b>II</b> YY", 3, []string{"XX II ", "YY"}},
		{"auto", "en", "", "XX <b>II</b> YY", 2, []string{"XX II ", "YY"}},
		{"auto", "en", "", "XX <b>II</b> YY", 3, []string{"XX ", "II ", "YY"}},
		{"auto", "en", "", "XX <b>II</b> YY", 4, []string{"XX II ", "YY"}},
		{"manual", "en", "white-space:pre-wrap", "XX <b>II</b> YY", 2, []string{"XX II ", "YY"}},
		{"manual", "en", "", "XX<b> II YY</b>", 2, []string{"XX II ", "YY"}},
		{"manual", "en", "", "YY XX<b> YY</b>", 5, []string{"YY XX ", "YY"}},
		{"auto", "en", "", "YY XX<b> YY</b>", 5, []string{"YY ", "XX YY"}},
		{"auto", "en", "", "YY XX<b>II YY</b>", 5, []string{"YY ", "XXII ", "YY"}},
		// The line goes back to an opportunity in an earlier item.
		{"manual", "en", "", "XX III X<b>X</b>", 8, []string{"XX ", "III XX"}},
		{"auto", "en", "", "XX III X<b>X</b>", 8, []string{"XX III ", "XX"}},
		{"manual", "en", "", "XX I I<b>!X</b>", 4, []string{"XX ", "I I", "!X"}},
		{"auto", "en", "", "XX I<b> II YY</b>", 4, []string{"XX I", " II ", "YY"}},
		{"auto", "en", "", "XX I<b>!YY</b>", 4, []string{"XX I", "!YY"}},
		// A run no break is allowed after does not end the line (U+3000 before
		// "!").
		{"manual", "en", "white-space:pre-wrap", "XX<b>I!Y</b>", 2, []string{"XXI!Y"}},
		{"manual", "en", "white-space:pre-wrap", "ZZ XX<b>I!Y</b>", 5, []string{"ZZ ", "XXI!Y"}},
		{"auto", "en", "white-space:pre-wrap", "XX <b>I!Y</b>", 3, []string{"XX ", "I!Y"}},
		// Not one of the spaces fits. The line can break anywhere, but not
		// before a space after a close tag.
		{"auto", "en", "white-space:pre-wrap;overflow-wrap:anywhere", "XX<b> YY</b> ZZ", 2, []string{"XX", " ", "YY ", "ZZ"}},
		{"auto", "en", "white-space:pre-wrap;overflow-wrap:anywhere", "XX<b>I</b> <b>I!Y</b>", 3, []string{"XXI ", "I!Y"}},
		// A later item's space stays on a line that is exactly full.
		{"manual", "en", "", "XX(<b> Y</b>", 3, []string{"XX( ", "Y"}},
		// Text with soft hyphens.
		{"manual", "en", "", "XX~XX III XX", 5, []string{"XX~XX ", "III ", "XX"}},
		{"auto", "en", "", "XX~XX III XX", 5, []string{"XX~XX III ", "XX"}},
		{"auto", "en", "", "XX~XX III XX", 4, []string{"XX~XX ", "III ", "XX"}},
		{"manual", "en", "", "XX III X~X", 4, []string{"XX ", "III ", "X~X"}},
		{"auto", "en", "", "XX III X~X", 4, []string{"XX III ", "X~X"}},
		{"manual", "en", "", "XX~XX III", 5, []string{"XX~XX ", "III"}},
		{"manual", "en", "", "XX~XXIII XX", 4, []string{"XX~XXIII ", "XX"}},
		// Breaks between any two characters.
		{"manual", "en", "line-break:anywhere", "XXIII XX", 2, []string{"XXIII ", "XX"}},
		{"manual", "en", "line-break:anywhere", "XXXXIII XX", 2, []string{"XX", "XXIII ", "XX"}},
		{"auto", "en", "line-break:anywhere", "XXXXIII XX", 3, []string{"XXX", "XIII ", "XX"}},
		{"manual", "en", "line-break:anywhere", "XX III XX", 3, []string{"XX ", "III ", "XX"}},
		{"auto", "en", "line-break:anywhere", "XX III XX", 3, []string{"XX III ", "XX"}},
		{"auto", "en", "line-break:anywhere", "XXI I XX", 3, []string{"XXI ", "I X", "X"}},
		{"manual", "en", "line-break:anywhere", "XXI I XX", 3, []string{"XXI I ", "XX"}},
		{"manual", "en", "word-break:break-all", "XXXXIII XX", 2, []string{"XX", "XXIII ", "XX"}},
		{"manual", "en", "overflow-wrap:anywhere", "XXXXIII XX", 2, []string{"XX", "XXIII ", "XX"}},
		{"auto", "en", "overflow-wrap:break-word", "X XX III XX", 3, []string{"X ", "XX III ", "XX"}},
	} {
		got := ahemLines(t, c.hyphens, c.lang, c.style, c.content, c.width)
		if !slices.Equal(got, c.want) {
			t.Errorf("%q, hyphens: %s, lang=%q, %s, width %v: lines %q, want %q",
				c.content, c.hyphens, c.lang, c.style, c.width, got, c.want)
		}
	}
}

// Under white-space: break-spaces no space hangs, whatever precedes it: one
// that does not fit ends the line at the opportunity before
// (is_break_after_any_space makes ShapeLine always use
// PreviousBreakOpportunity, platform/fonts/shaping/shaping_line_breaker.cc:
// 383-388 @ a9f50e52, :403-408 @ feb46ee8), which for hyphenated text is
// before the word's spaces (Hyphenate, :147-149 @ a9f50e52, :150-152 @
// feb46ee8). Every want is measured in Chrome 158, in the notation of
// TestLineEndsInIdeographicSpaces.
func TestBreakSpacesHaveToFit(t *testing.T) {
	for _, c := range []struct {
		hyphens string
		style   string // One more declaration.
		content string
		width   float64
		want    []string
	}{
		// The space follows another item's text.
		{"manual", "", "XX <b>I Z</b>", 3.5, []string{"XX ", "I Z"}},
		{"manual", "", "YY XX<b> Z</b>", 5.5, []string{"YY ", "XX Z"}},
		{"manual", "", "XX <b>II</b> YY", 5.5, []string{"XX II", " YY"}},
		{"manual", "", "X<b>I</b>I Z", 2.5, []string{"XI", "I ", "Z"}},
		// It ends a word.
		{"manual", "", "XX YY ZZ", 5, []string{"XX ", "YY ZZ"}},
		{"manual", "", "XX YY ZZ", 6, []string{"XX YY ", "ZZ"}},
		{"manual", "", "XX <b>YY </b>ZZ", 5.5, []string{"XX ", "YY ZZ"}},
		// The leading space's line also has the opportunity generated after it
		// (InsertBreakOpportunityAfterLeadingPreservedSpaces, core/layout/
		// inline/inline_items_builder.cc:1033-1054 @ a9f50e52, :1038-1059 @
		// feb46ee8).
		{"manual", "", " XX YY", 3, []string{" \u200b", "XX ", "YY"}},
		{"manual", "overflow-wrap:anywhere", "X XX YY", 4, []string{"X ", "XX ", "YY"}},
		// Text with soft hyphens.
		{"manual", "", "XX~XX YY", 4, []string{"XX~", "XX ", "YY"}},
		{"manual", "", "XX~XX YY", 5, []string{"XX~XX ", "YY"}},
		// Breaks between any two letters.
		{"manual", "word-break:break-all", "XXI YY", 2, []string{"X", "XI", " Y", "Y"}},
		{"manual", "word-break:break-all", "XX YY ZZ", 5, []string{"XX Y", "Y ZZ"}},
		{"manual", "word-break:break-all", "XX<b>Y </b>ZZ", 3, []string{"XX", "Y Z", "Z"}},
		// With hyphenation a word ends before its space.
		{"auto", "", "XX YY ZZ", 4, []string{"XX ", "YY ", "ZZ"}},
		{"auto", "", "XX YY ZZ", 5, []string{"XX YY", " ZZ"}},
		{"auto", "", "XXX YYY ZZZ", 7, []string{"XXX YYY", " ZZZ"}},
		{"auto", "", "XX <b>YY </b>ZZ", 5, []string{"XX YY", " ZZ"}},
		{"auto", "", "XX~XX YY", 4, []string{"XX~XX", " YY"}},
		{"auto", "", "XX( <b>Y</b>", 3, []string{"XX(", " Y"}},
		{"auto", "word-break:break-all", "XX YY ZZ", 5, []string{"XX YY", " ZZ"}},
		{"auto", "word-break:break-all", "XXI YY", 2, []string{"XX", "I ", "YY"}},
	} {
		got := ahemLines(t, c.hyphens, "en", "white-space:break-spaces;"+c.style, c.content, c.width)
		if !slices.Equal(got, c.want) {
			t.Errorf("%q, hyphens: %s, %s, width %v: lines %q, want %q", c.content, c.hyphens, c.style, c.width, got, c.want)
		}
	}
}

// The min-content size of a word holds the U+3000 after it, but not the space:
// LineBreaker::HandleTextForFastMinContent takes only breakable spaces off
// (core/layout/inline/line_breaker.cc:1843-2017 @ a9f50e52, :1884-2058 @
// feb46ee8). U+3000 of a later item, after a space, hangs with no size
// (HandleTrailingSpaces, core/layout/inline/line_breaker.cc:2498-2510 @
// a9f50e52, :2533-2545 @ feb46ee8).
// Every want is measured in Chrome 158.
func TestMinContentOfIdeographicSpaces(t *testing.T) {
	for _, c := range []struct {
		style, content string
		want           float64
	}{
		{"", "XX II YY", 2},
		{"", "XXII YY", 4},
		{"", "XXI I YY", 3},
		{"", "XX IIII Y", 4},
		{"", "X II!Y", 4},
		{"", "XX<b>II</b> YY", 4},
		{"", "XX<b> II YY</b>", 2},
		{"", "X <b>II</b> Y", 1},
		{"", "X<b> II</b> Y", 1},
		{"", "YY XX<b> III</b>", 2},
		{"overflow-wrap:anywhere", "XX I<b>II YYY</b>", 1},
		{"white-space:pre-wrap", "X II!Y", 4},
		{"", "XX <b>I!Y</b>", 2},
		{"", "XX<b> I!Y</b>", 2},
		{"", "XX <b>I</b>!Y", 2},
		// U+3000 of the same item hangs too when its word goes on in the next.
		{"", "XX I<b>!Y</b>", 2},
		{"", "XX I<b>I!Y</b>", 2},
		{"", "XX I!Y", 3},
	} {
		root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0;font:10px/1 Ahem">`+
			`<div id="m" style="width:min-content;`+c.style+`">`+ideographicSpaces.Replace(c.content)+`</div>`)
		m := findBoxByID(root, "m")
		if m == nil {
			t.Fatal("#m not found")
		}
		if m.Width != c.want*10 {
			t.Errorf("%q, %s: min-content %v, want %v", c.content, c.style, m.Width/10, c.want)
		}
	}
}

// U+3000 hangs only where the text wraps: at the end of nowrap text it has to
// fit, and that text goes to the next line whole (LineBreaker::HandleText
// adds the item at its full width, core/layout/inline/line_breaker.cc:
// 1478-1495 @ a9f50e52; HandleTrailingSpaces returns first thing without
// auto_wrap_, core/layout/inline/line_breaker.cc:2441-2444 @ a9f50e52,
// :2476-2479 @ feb46ee8). Measured in Chrome 158.
func TestIdeographicSpacesOfNowrapTextHaveToFit(t *testing.T) {
	block := makeStyle("display", "block", "font-family", "Ahem", "font-size", "10px")
	inline := makeStyle("display", "inline", "font-family", "Ahem", "font-size", "10px", "white-space", "nowrap")
	b := makeNode("b", makeTextNode("XX\u3000\u3000\u3000"))
	div := makeNode("div", makeTextNode("XX "), b)
	ends, content := lineEndsForTest(t, div, map[*html.Node]*css.Style{div: block, b: inline}, 60)
	if want := []int{len("XX "), len(content)}; !slices.Equal(ends, want) {
		t.Errorf("line ends %v, want %v", ends, want)
	}
}

// Where a line breaks around spaces when their neighbors are other inline
// items: the opportunity belongs to the item before the spaces, to the spaces
// or to a ruby column, not only to the text the spaces are in.
func TestBreaksAroundSpacesBetweenItems(t *testing.T) {
	checkSpaceBreaks(t, []spaceBreakCase{
		// A min-content line ends in its trailing spaces, whatever follows
		// them (HandleTextForFastMinContent, core/layout/inline/
		// line_breaker.cc:1843-2017 @ a9f50e52, :1884-2058 @ feb46ee8).
		{"", 0, "<b>XX</b> <N>YY</N>", 2, 2},
		{"", 0, "<N>XX</N> <N>YYY</N>", 3, 2},
		{"", 0, "<b>XX</b><i> </i><N>YY</N>", 2, 2},
		{"", 0, "<R>XX</R> <N>YY</N>", 2, 2},
		{"white-space:pre-wrap", 0, "<b>XX</b> <N> IYY</N>", 6, 1},
		// Nowrap spaces give no opportunity.
		{"", 0, "<N>XX </N>YY", 5, 1},

		// Min-content asks at a ruby without ruby-text as if its bidi
		// controls were not there.
		{"", 0, "<r>日日</r>ZZ", 3, 2},
		{"", 0, "XX <r>日日</r>ZZ", 3, 3},
		{"", 0, "日日<r>ZZ</r>", 3, 2},
		{"", 0, "日日<r>ZZ</r>日日", 4, 2},

		// A ruby column with ruby-text can end a line (CanBreakAfterRubyColumn,
		// core/layout/inline/line_breaker.cc:3640-3665 @ a9f50e52, :3697-3722
		// @ feb46ee8).
		{"", 0, "<R>XX</R> <r>YYY</r>", 3, 2},
		{"", 0, "<R>XX</R> <R>YYY</R>", 3, 2},

		// The space after U+3000 stays on the line when the break goes at any
		// character: only the first character of the item has to fit.
		{"word-break:break-all", 3, "<b>XX</b>I YYY", 3, 2},

		// Under hyphens:auto the line ends after the close tag, with one
		// collapsible space (HandleCloseTag, core/layout/inline/
		// line_breaker.cc:4046-4060 @ a9f50e52, :4115-4129 @ feb46ee8).
		{"hyphens:auto", 2, "<b>日日</b> Z", 2, 2},
		{"hyphens:auto", 2, "<b>日日</b> <b>Z</b>", 2, 2},
		{"hyphens:auto", 2, "<b>XX</b> I", 2, 2},
		{"hyphens:auto", 2, "<b>XX</b> I Z", 2, 3},
		{"hyphens:auto;white-space:pre-wrap", 2, "<b>日日</b> Z", 2, 3},
		{"hyphens:auto", 2, "<N>XX</N> I", 2, 1},

		// A line may break before a ruby that spaces precede (CanBreakAfter,
		// core/layout/inline/line_breaker.cc:1238-1261 @ feb46ee8).
		{"", 4, "<b>XX</b>I <R>YYY</R>", 4, 2},
		{"", 4, "<R>XX</R> <R>YYY</R>", 4, 2},
		{"", 5, "<b>XX</b> <R>YY</R>ZZ", 5, 2},

		// Hyphenated spaces that do not fit hang when nothing before them can
		// move to the next line, and at the end of a block the collapsible
		// ones are gone.
		{"hyphens:auto", 2, "日日<b> </b>", 2, 1},
		{"hyphens:auto;white-space:pre-wrap", 3, "日日 <b> </b>", 3, 1},
		{"hyphens:auto;white-space:pre-wrap", 3, "日日 <b> </b>X", 3, 2},
		{"hyphens:auto;white-space:pre-wrap", 2, "日日<b> </b>", 2, 2},
		{"hyphens:auto;white-space:pre-wrap", 2, "<X>XX</X><b> </b>", 2, 1},
		{"hyphens:auto;white-space:pre-wrap", 2, "X<X>XX</X><b> </b>", 2, 2},
		{"hyphens:auto;white-space:pre-wrap", 3, "X<X>XX</X><b> </b>", 3, 1},
		{"hyphens:auto", 4, "日XXI<b> </b><X>XX</X>", 4, 2},
		// A tag before them stays only when it closes again before the text.
		{"hyphens:auto;line-break:anywhere;white-space:pre-wrap", 2, "XX<b> YY</b>", 2, 3},
		{"hyphens:auto;line-break:anywhere;white-space:pre-wrap", 4, "XX I<b> II YY</b>", 4, 3},
		{"hyphens:auto;line-break:anywhere;white-space:pre-wrap", 2, "XX<b> </b>YYYY", 2, 3},

		// After a word too long for the line, U+3000 of the next item hangs
		// with the spaces (HandleOverflow leaves the line in kTrailing,
		// core/layout/inline/line_breaker.cc:4284-4287 @ a9f50e52, :4353-4356
		// @ feb46ee8). In the word's own item it does not.
		{"", 3, "XXXX <b>I</b>", 3, 1},
		{"", 3, "XXXX<b> </b>I", 3, 1},
		{"white-space:pre-wrap", 3, "XXXX <b>I</b>", 3, 1},
		{"", 3, "ZZ XXXX <b>I</b>", 3, 2},
		{"", 3, "XXXX I", 3, 2},

		// A ruby stays on the line of the nowrap text before it, and U+3000 or a
		// preserved space after a tag still hangs.
		{"", 3, "<N>XXX</N><r>日日</r>日日", 3, 2},
		{"", 3, "<N>X X</N><r>日日</r> 日", 3, 2},
		{"", 3, "I<N>X X</N><r>日日</r> 日", 3, 3},
		{"hyphens:auto", 3, "日XI<b></b>I", 3, 1},
		{"hyphens:auto;white-space:pre-wrap", 4, "<R>XX</R><X>XX</X><A><b> </b>", 4, 1},

		// An inline-block takes a break before it from wrapping text directly
		// before it, whatever that ends in, and from nothing else (CanBreakAfter
		// and TryGetAtomicInlineItemAfter, core/layout/inline/line_breaker.cc:
		// 1229-1248 and :1278-1301 @ a9f50e52, :1265-1284 and :1314-1337 @
		// feb46ee8).
		{"", 3.5, "(<N>&nbsp;</N><E><X>X</X></E>", 3.5, 1},
		{"", 4, "XX (<E><X>X</X></E>", 4, 2},
	})
}

// An out-of-flow box sits on a line at an offset only. The line can go back
// to it, and it ends a line that has only spaces left to take (BreakLine,
// core/layout/inline/line_breaker.cc:1099 @ a9f50e52, :1114 @ feb46ee8).
func TestBreaksAroundSpacesAndOutOfFlow(t *testing.T) {
	checkSpaceBreaks(t, []spaceBreakCase{
		{"", 4, "<R>日日</R><A><N>YYY</N>", 4, 2},
		{"", 4, "<X>XX</X><A><N>YYY</N>", 4, 2},
		{"", 3, "XX<b> </b><A><N>YYY</N>", 3, 2},
		{"", 3, "日日<A><N>YYY</N>", 3, 2},
		{"white-space:pre-wrap", 3, "日日  <A> ", 3, 2},
		{"white-space:pre-wrap", 3, "日日 <b> </b><A> ", 3, 2},
		{"", 3, "XXXX <A>I", 3, 2},
		// An out-of-flow box takes over the opportunity of the item before it, or
		// the lack of one (HandleOutOfFlowPositioned, core/layout/inline/
		// line_breaker.cc:3909-3922 @ a9f50e52, :3978-3991 @ feb46ee8). U+3000
		// before it hangs only where the text wraps.
		{"", 3, "XX<A><S></S>", 3, 1},
		{"", 2, "<N>XXI<A>XX</N>", 2, 1},
	})
}

// A float takes room from its line, but neither ends it nor moves from it.
func TestBreaksAroundSpacesAndFloats(t *testing.T) {
	checkSpaceBreaks(t, []spaceBreakCase{
		{"hyphens:auto", 3, "<b>日日</b><F> <N>YYY</N>", 3, 2},
		{"hyphens:auto", 3, "<X>XX</X><F> YYY", 3, 2},
		{"", 3, "<R>日日</R><F><N>YYY</N>", 3, 2},
		{"", 3, "日日<b> </b><F><N>YYY</N>", 3, 3},
		// The line stays beside the float when only its spaces do not fit.
		{"", 3, "<F>XXI", 3, 1},
		{"", 3, "<F><div>XXI</div>", 3, 1},
		{"", 3, "<F><div>XXI</div>I", 3, 2},
		{"", 3, "XXXX <F>I", 3, 1},
		// Hyphenated spaces that do not fit overflow instead, and take the line
		// below the float (SetHasOverflow in HandleOverflow, core/layout/inline/
		// line_breaker.cc:4258 @ a9f50e52, :4327 @ feb46ee8).
		{"white-space:pre-wrap", 4, "<F><N>YYY</N> XX", 4, 2},
		{"hyphens:auto;white-space:pre-wrap", 4, "<F><N>YYY</N> XX", 4, 3},
		{"hyphens:auto;white-space:pre-wrap", 4, "<F><N>YYY</N><b> XX</b>", 4, 3},
		// The float took the room of the spaces, and the text before them still
		// ends the line there (HandleOverflow breaks the text again,
		// core/layout/inline/line_breaker.cc:4128-4174 @ a9f50e52, :4197-4243
		// @ feb46ee8).
		{"", 4, "<X>XX</X>X <F><N>YYY</N>", 4, 2},
		{"", 4, "<b>日日</b>X <F><N>YYY</N>", 4, 2},
		// A float as wide as the block goes below the last line, and adds no
		// line of its own.
		{"", 1, "X<F>", 1, 1},
		{"", 1, "日日<F>", 1, 2},
		{"", 1, "XX<br><F>", 1, 1},
		// Text that does not fit beside the floats goes below them, one float at
		// a time (InlineLayoutAlgorithm::Layout, core/layout/inline/
		// inline_layout_algorithm.cc:1330-1361 @ a9f50e52, :1343-1374 @
		// feb46ee8).
		{"", 2, "<Fqq><F>日日X", 2, 3},
		{"hyphens:auto", 2, "<Fqq><F><b>日日</b><b> </b>X", 2, 4},
		{"hyphens:auto", 2, "<Fqq>I", 2, 2},
		{"hyphens:auto;white-space:pre-wrap", 2, " <Fqq> <Fr>I", 2, 3},
		{"hyphens:auto;white-space:pre-wrap", 2, "<Fqq><b> X</b><b> X</b><b> X</b><Fqq>", 2, 5},
		{"", 5, "XXI<Fqq><Fqq><N>YYY</N><r>日日</r><N>X X</N>", 5, 4},
		{"white-space:break-spaces", 4, "<Fqq>日  <N>X X</N><r>日日</r>", 4, 4},
		{"white-space:break-spaces", 3, "<N>YYY</N><Fr><F><r>日日</r>XX ", 3, 3},
		// A float among the spaces that end a line, or after them.
		{"", 4, "<F>X<F>XXI YY", 4, 3},
		{"hyphens:auto", 5, "<r>日日</r>XXI<Fr>I", 5, 1},
		{"hyphens:auto", 3, "<N>X X</N><r>日日</r><Fr>I", 3, 2},
		{"hyphens:auto;white-space:pre-wrap", 3, "<X>XX</X><F> ", 3, 1},
		{"hyphens:auto;white-space:pre-wrap", 4, "<Fr>日日<b> </b><Fqq> ", 4, 1},
		{"hyphens:auto;white-space:pre-wrap", 3, "<R>XX</R><Fr>I IX YYY", 3, 3},
		{"hyphens:auto;white-space:pre-wrap", 4, "<Fr><b>日日</b><b> </b><Fqq> YYY", 4, 3},
		{"hyphens:auto;white-space:pre-wrap", 3, "<Fqq><X>XX</X><F> ", 3, 2},
		{"white-space:break-spaces", 4, "<R>XX</R><Fr>XXXYY", 4, 1},
		{"white-space:break-spaces", 2, "<N>YYY</N><r>日日</r><F> ", 2, 2},
		{"white-space:break-spaces", 4, "<R>XX</R><Fr><N>X X</N>  ", 4, 2},
	})
}

// The inline edges of a box count on the line that has its first or last
// character, and a collapsible space is one: a box that starts with it starts
// on the line before the break (HandleTextForFastMinContent,
// core/layout/inline/line_breaker.cc:1843-2017 @ a9f50e52, :1884-2058 @
// feb46ee8). Reduced from css-sizing/clone-intrinsic-size.html and
// css-sizing/slice-intrinsic-size.html.
func TestMinContentCountsInlineEdgesAroundSpaces(t *testing.T) {
	checkSpaceBreaks(t, []spaceBreakCase{
		{"", 0, "<S>aaa</S><S> aaa</S>", 5.8, 2},
		{"", 0, "<S>aaa</S>aa<S> aaa</S>", 7.8, 2},
		{"", 0, "aaa aa<S> aaa </S>", 3.4, 3},
		{"", 0, "日日<S> aaa</S>", 3, 3},
		{"", 0, "日日 <S>Ia</S>", 2.4, 2},
		{"", 0, "<S>aaa </S><S>aaa</S>", 4.4, 2},
		{"", 0, "<S>aaa</S> <S>aaa</S>", 4.4, 2},
		{"", 0, "<E>aaa</E><E> aaa</E>", 5.2, 2},
		{"", 0, "<E>aaa </E><E>aaa</E>", 5.2, 2},
		{"", 0, "<E>aaa</E> <E>aaa</E>", 5.2, 2},
		// A negative margin takes from the line, down to nothing.
		{"", 0, "<M>日日</M> <M></M>", 0, 2},
		{"", 0, "<M>日日</M> <M>日日</M>", 1, 2},
		// One that takes a line that was over back to its start makes it go on
		// (HandleOpenTag, core/layout/inline/line_breaker.cc:3955-3964 @
		// a9f50e52, :4024-4033 @ feb46ee8).
		{"", 0, "日日<M>XX</M>", 2, 2},
		{"", 0, "日日<M>XXX XX</M>", 3, 3},
		{"", 0, "日日日<M>XI</M>", 2, 2},
		{"", 0, "XXX <M>XX</M>", 3, 2},
		{"", 0, "X <M>XXX </M><M>IX</M>", 2, 3},
		{"", 0, "<M>XXX </M><M>IX</M>", 2, 2},
		{"", 0, "<M>aaa </M> <M>Ia</M>", 2, 2},
		{"", 0, " 日日日Ia<M> </M>", 1, 4},
		// Preserved spaces belong to the word they follow: the edges after them
		// count with it, and the ones before the next word do not.
		{"", 0, "<E>aaaa a</E>", 6.2, 2},
		{"white-space:pre-wrap", 0, "XX YYY ", 3, 2},
		{"white-space:pre-wrap", 0, "<S>aa </S>b", 3.4, 2},
		{"white-space:pre-wrap", 0, "<S>XX </S><N>YYY</N>", 3.4, 2},
		{"white-space:pre-wrap", 0, "aaa <P>Ia</P>", 4, 2},
		{"white-space:pre-wrap", 0, "日日<M>aaa </M>", 3, 2},
		{"white-space:pre-wrap", 0, "<r>日日</r>XXX ", 4, 2},
		{"white-space:pre-wrap", 0, "日日 <b>I</b>", 1, 2},
		{"hyphens:auto;white-space:pre-wrap", 0, "<r>日日</r>XX <F>I日日", 3, 4},
	})
}

// In min-content a bidi control written in the text is part of its word, and
// so of the inline edge before it; the one an element's start or end writes is
// asked about after the text before it and again after itself
// (LineBreaker::HandleTextForFastMinContent and HandleBidiControlItem,
// core/layout/inline/line_breaker.cc:1843-2017 and :3000-3041 @ a9f50e52,
// :1884-2058 and :3034-3081 @ feb46ee8). The first are reduced from
// css-sizing/clone-nowrap-intrinsic-size-bidi.html and
// css-sizing/slice-nowrap-intrinsic-size-bidi.html.
func TestMinContentBreaksAroundBidiControls(t *testing.T) {
	const override, isolate, pop = "\u202E", "\u2068", "\u2069"
	checkSpaceBreaks(t, []spaceBreakCase{
		{"white-space:nowrap", 0, "<S>" + override + "abc</S>def", 7.4, 1},
		{"white-space:nowrap", 0, "<S>" + isolate + "abc" + pop + "</S> def", 8.4, 1},
		{"", 0, "<S>" + override + "abc</S>def", 7.4, 1},
		{"", 0, " <S>" + override + "abc</S>def ", 7.4, 1},
		{"", 0, "XXX <S>" + override + "abc</S>def", 7.4, 2},
		{"", 0, "<S>" + override + "</S>abc", 4.4, 1},
		{"", 0, "日<bdi>日</bdi>日", 1, 3},
		{"white-space:pre-wrap", 0, "日<bdi>日</bdi>日", 1, 3},
		{"", 0, "<N>日<bdi>日</bdi></N>日", 2, 2},
		{"", 0, "XXX <bdi>abc</bdi>def", 6, 2},
		{"", 0, "XXX<bdi> abc</bdi>def", 6, 2},
	})
}

// A collapsible space before a forced break, or at the end of the block, is
// not in the text at all, so it neither overflows nor ends the line
// (InlineItemsBuilder::AppendForcedBreakCollapseWhitespace and ExitBlock,
// core/layout/inline/inline_items_builder.cc:1218-1225 and :1638-1646 @
// a9f50e52, :1223-1230 and :1634-1642 @ feb46ee8).
func TestBreaksAroundSpacesBeforeForcedBreaks(t *testing.T) {
	checkSpaceBreaks(t, []spaceBreakCase{
		{"", 0, "XXX I ", 3, 2},
		{"", 0, "XXX I <br>YY", 3, 3},
		{"width:max-content", 0, "XXX I ", 5, 1},
		{"width:max-content", 0, "XXX I <br>YY", 5, 2},
		{"", 3, "XXX <A><br>YY", 3, 2},
		{"", 3, "XXX<b> </b><A><br>YY", 3, 2},
		{"", 3, "XXX <A>", 3, 1},
		{"", 4, "XXY( <A>", 4, 1},
		{"white-space:pre-line", 3, "XXX <A>\nYY", 3, 2},
		{"hyphens:auto", 6, "ZZ XXX<b> </b><br>YY", 6, 2},
		{"hyphens:auto", 6, "ZZ XXX <br>YY", 6, 2},
	})
}

// The last inline edges may overflow at the end of the block or before a
// forced break, and the line then ends earlier (LineBreaker::BreakLine and
// HandleForcedLineBreak, core/layout/inline/line_breaker.cc:1030-1034 and
// :2858-2860 @ a9f50e52, :1045-1049 and :2894-2896 @ feb46ee8). Spaces before
// those edges hang instead.
func TestInlineEdgesOverflowAtLineEnd(t *testing.T) {
	checkSpaceBreaks(t, []spaceBreakCase{
		{"", 4, "<E>日日</E>", 4, 2},
		{"", 4, "<E>日日</E><br>X", 4, 3},
		{"", 4, "<E>日日</E> <E></E>", 4, 2},
		{"", 7, "XXX <E>XX</E>", 7, 2},
		{"", 7, "XXX <E>XX </E>", 7, 2},
		{"", 7, "XXX <E>XX</E><A>", 7, 2},
		{"", 5, "<E>日日</E><A>", 5, 1},
		{"", 7, "XXX <E>XI</E>", 7, 1},
		{"white-space:pre-wrap", 7, "XXX <E>XX </E>", 7, 1},
		{"", 4, "<E>XXX </E><E>IX</E>", 4, 2},
		{"line-break:anywhere", 2, "XX<S> </S><E>YYY</E>", 2, 3},
		// The text before those edges breaks before its hanging spaces, and the
		// line goes on over them to the forced break (HandleOverflow leaves the
		// line in kTrailing, core/layout/inline/line_breaker.cc:4128-4174 @
		// a9f50e52, :4197-4243 @ feb46ee8).
		{"", 4, "<E>XXI</E><br>YY", 4, 2},
		{"white-space:pre-wrap", 4, "<E>XX </E><br>YY", 4, 2},
		{"white-space:pre-wrap", 4, "<E>XX </E>\nYY", 4, 2},
		// A box that starts after the last opportunity moves with its content.
		{"", 3.2, "日日 <S><E>Ia</E></S>", 3.2, 3},
		{"white-space:pre-wrap", 4, `日日 <S><span style="margin:0 7px"></span>日日 </S>X`, 4, 3},
		{"white-space:pre-wrap", 4, `<E><S><E></E></S> </E><span style="margin:0 7px"> aa </span><S><E>Ia</E> aaa</S>`, 4, 5},
		{"white-space:pre-wrap", 9, "<P> aaa </P><S><E><P>日日 </P> 日</E></S><S><E><E>日日</E></E></S>", 9, 4},
	})
}

// A line may be wider than its room by less than one LayoutUnit, 1/64 px:
// Blink rounds the sizes to it and allows one more when it asks whether the
// line fits (LineBreaker::AvailableWidthToFit, core/layout/inline/
// line_breaker.h:308-310 @ a9f50e52, :313-315 @ feb46ee8). A box as wide as its
// content therefore holds it on one line.
func TestShrinkToFitBoxHoldsItsContentOnOneLine(t *testing.T) {
	for _, content := range []string{
		`XXXX XX-<span style="padding:0 3.37px">日XX</span>`,
		`XXXX XX <span style="padding:0 3.37px">日XX</span>`,
	} {
		m := findBoxByID(layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0">`+
			`<div id="m" style="display:inline-block;font:11.3px/1 Ahem;padding:0 1.1px">`+content+`</div>`), "m")
		if m.Height >= 2*11 {
			t.Errorf("%q: %v high, want one line", content, m.Height)
		}
	}
}

// spaceBreakCase is a block width characters wide (0 for min-content), and
// its size in characters in Chrome 159. The content stands for: I U+3000;
// <N> a nowrap span; <R> a ruby with an empty ruby-text and <r> one without;
// <X> an inline-block; <A> an absolutely positioned box; <F> and <Fr> floats
// one character wide on the left and right, <Fqq> one of two characters on the
// left; <S> and <E> spans with a start or end edge; <P> one with a padding of a
// character on both sides; <M> a span with a negative start margin.
type spaceBreakCase struct {
	style      string
	width      float64
	content    string
	wantWidth  float64
	wantHeight float64
}

var spaceBreakNotation = strings.NewReplacer("I", "\u3000",
	"<N>", `<span style="white-space:nowrap">`, "</N>", "</span>",
	"<R>", "<ruby>", "</R>", `<rt style="font-size:0">z</rt></ruby>`,
	"<r>", "<ruby>", "</r>", "</ruby>",
	"<X>", `<span style="display:inline-block">`, "</X>", "</span>",
	"<A>", `<span style="position:absolute">q</span>`,
	"<F>", `<span style="float:left">q</span>`,
	"<Fr>", `<span style="float:right">q</span>`,
	"<Fqq>", `<span style="float:left">qq</span>`,
	"<S>", `<span style="margin-left:3px;border-left:5px solid;padding-left:6px">`, "</S>", "</span>",
	"<E>", `<span style="margin-right:4px;border-right:8px solid;padding-right:10px">`, "</E>", "</span>",
	"<M>", `<span style="margin-left:-10px">`, "</M>", "</span>",
	"<P>", `<span style="padding:0 10px">`, "</P>", "</span>")

// ahemBlockPage returns a page with one block, #m, of 10px Ahem.
func ahemBlockPage(style, content string) string {
	return ahemBlockPageInLang("en", style, content)
}

// ahemBlockPageInLang is ahemBlockPage in the given language. Each character is
// 10px wide, full-width punctuation of the fallback font too.
func ahemBlockPageInLang(lang, style, content string) string {
	return `<!DOCTYPE html><html lang="` + lang + `"><body style="margin:0;font:10px/1 Ahem;text-spacing-trim:space-all">` +
		`<div id="m" style="` + style + `">` + content + `</div>`
}

// describeLayout lays out page and returns what describe says of its #m. It
// takes a few seconds at most: a line breaker that goes back too far never
// ends, or panics.
func describeLayout(t *testing.T, page string, describe func(m *Box) string) string {
	t.Helper()
	const timeout = 5 * time.Second
	done := make(chan string, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- fmt.Sprintf("panic: %v", p)
			}
		}()
		done <- describe(findBoxByID(layoutRootTestHTML(t, page), "m"))
	}()
	select {
	case got := <-done:
		return got
	case <-time.After(timeout):
		return "layout does not end"
	}
}

// checkSpaceBreaks lays out each case on its own.
func checkSpaceBreaks(t *testing.T, cases []spaceBreakCase) {
	t.Helper()
	for _, c := range cases {
		width := "min-content"
		if c.width > 0 {
			width = fmt.Sprintf("%gpx", c.width*10)
		}
		page := ahemBlockPage("width:"+width+";"+c.style, spaceBreakNotation.Replace(c.content))
		got := describeLayout(t, page, func(m *Box) string {
			return fmt.Sprintf("%.4gx%.4g", m.Width/10, m.Height/10)
		})
		if want := fmt.Sprintf("%.4gx%.4g", c.wantWidth, c.wantHeight); got != want {
			t.Errorf("%q, %s, width %v: %s, want %s", c.content, c.style, c.width, got, want)
		}
	}
}

// ideographicSpaces reads the notation of TestLineEndsInIdeographicSpaces.
var ideographicSpaces = strings.NewReplacer("I", "\u3000", "~", "\u00AD")

// ahemLines returns the text of each line of a block width characters wide,
// in the notation of TestLineEndsInIdeographicSpaces.
func ahemLines(t *testing.T, hyphens, lang, declarations, content string, width float64) []string {
	t.Helper()
	newStyle := func(display string) *css.Style {
		style := makeStyle("display", display, "font-family", "Ahem", "font-size", "10px", "hyphens", hyphens)
		if lang != "" {
			style.Set("-webkit-locale", `"`+lang+`"`)
		}
		for declaration := range strings.SplitSeq(declarations, ";") {
			if property, value, ok := strings.Cut(declaration, ":"); ok {
				style.Set(property, value)
			}
		}
		return style
	}
	var children []*html.Node
	styles := map[*html.Node]*css.Style{}
	parts := strings.Split(strings.ReplaceAll(ideographicSpaces.Replace(content), "</b>", "<b>"), "<b>")
	for i, part := range parts {
		child := makeTextNode(part)
		if i%2 == 1 {
			child = makeNode("b", child)
			styles[child] = newStyle("inline")
		}
		if part != "" {
			children = append(children, child)
		}
	}
	div := makeNode("div", children...)
	styles[div] = newStyle("block")
	ends, text := lineEndsForTest(t, div, styles, width*10)
	var lines []string
	start := 0
	for _, end := range ends {
		lines = append(lines, strings.NewReplacer("\u3000", "I", "\u00AD", "~").Replace(text[start:end]))
		start = end
	}
	return lines
}
