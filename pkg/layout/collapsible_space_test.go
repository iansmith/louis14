package layout

import (
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// collectedTextForTest returns the text content collected for a block
// holding content as its one text node.
func collectedTextForTest(t *testing.T, content string) string {
	t.Helper()
	div := makeNode("div", makeTextNode(content))
	return collectForNodes(t, div, map[*html.Node]*css.Style{div: makeStyle("display", "block")}).TextContent
}

// White-space collapsing takes space, LF, tab and CR only
// (Character::IsCollapsibleSpace, platform/text/character.h:150-153 @
// a9f50e52, which InlineItemsBuilder::AppendCollapseWhitespace tests,
// core/layout/inline/inline_items_builder.cc:508-648 @ a9f50e52). U+3000,
// U+2003 and U+00A0 are ordinary characters to it: runs of them stay, and
// they do not merge with a collapsible space beside them.
func TestOtherSpacesAreNotCollapsed(t *testing.T) {
	for _, r := range "\u3000\u2003\u00A0" {
		sp := string(r)
		for _, content := range []string{"X" + sp + sp + "X", sp + "X", "X" + sp, "X" + sp + " " + sp + "X"} {
			if got := collectedTextForTest(t, content); got != content {
				t.Errorf("text content of %q = %q, want it unchanged", content, got)
			}
		}
	}
	// The collapsible spaces around them still collapse to one.
	if got := collectedTextForTest(t, "X \t\u3000 \n X"); got != "X \u3000 X" {
		t.Errorf("text content = %q, want %q", got, "X \u3000 X")
	}
}

// The collapsible space before a <br>, before a preserved newline that
// collapses the spaces around it, and at the end of the block is removed from
// the text; a preserved one stays (InlineItemsBuilder::
// AppendForcedBreakCollapseWhitespace and ExitBlock, core/layout/inline/
// inline_items_builder.cc:1218-1225 and :1638-1646 @ a9f50e52, :1223-1230 and
// :1634-1642 @ feb46ee8).
func TestSpaceBeforeForcedBreakIsRemoved(t *testing.T) {
	br := makeNode("br")
	div := makeNode("div", makeTextNode("X "), br, makeTextNode("Y "))
	for whiteSpace, want := range map[string]string{"normal": "X\nY", "pre-line": "X\nY", "pre-wrap": "X \nY "} {
		styles := map[*html.Node]*css.Style{div: makeStyle("display", "block", "white-space", whiteSpace), br: makeStyle("display", "inline", "white-space", whiteSpace)}
		if got := collectForNodes(t, div, styles).TextContent; got != want {
			t.Errorf("white-space: %s: text content %q, want %q", whiteSpace, got, want)
		}
	}
	div = makeNode("div", makeTextNode("X \nY "))
	styles := map[*html.Node]*css.Style{div: makeStyle("display", "block", "white-space", "pre-line")}
	if got := collectForNodes(t, div, styles).TextContent; got != "X\nY" {
		t.Errorf("pre-line newline: text content %q, want %q", got, "X\nY")
	}
}

// Each U+3000 or U+2003 of a run takes its advance. One that starts the
// line is not skipped as a leading collapsible space is
// (LineBreaker::HandleText skips one leading uchar::kSpace only,
// core/layout/inline/line_breaker.cc:1337-1351 @ a9f50e52),
// and a U+2003 or U+00A0 that ends the line is not removed as a trailing
// collapsible space is (U+3000 hangs there: see
// TestHangingSpaceIsSpaceOrIdeographicSpace).
func TestOtherSpacesKeepTheirAdvance(t *testing.T) {
	x, xx := singleItemWidth(t, "X"), singleItemWidth(t, "XX")
	for _, r := range "\u3000\u2003\u00A0" {
		sp := string(r)
		one := singleItemWidth(t, "X"+sp+"X")
		advance := one - xx
		if advance <= 0 {
			t.Fatalf("%U: advance %v, want > 0", r, advance)
		}
		if got := singleItemWidth(t, "X"+sp+sp+"X") - one; got != advance {
			t.Errorf("%U: the second of two adds %v, want its advance %v", r, got, advance)
		}
		if got := singleItemWidth(t, sp+"X") - x; got != advance {
			t.Errorf("%U at the line start adds %v, want its advance %v", r, got, advance)
		}
		if got := singleItemWidth(t, "X"+sp) - x; r != '\u3000' && got != advance {
			t.Errorf("%U at the line end adds %v, want its advance %v", r, got, advance)
		}
	}
}

// Text that holds only U+3000, U+2003 or U+00A0 is content: between two
// blocks it gets an anonymous block, and alone in a block it gives the
// block inline content. Only text of collapsible white space is left out:
// Text::TextLayoutObjectIsNeeded makes a LayoutText for any text that is
// not ContainsOnlyWhitespaceOrEmpty (core/dom/text.cc:294-295 @ a9f50e52;
// CharacterData::ContainsOnlyWhitespaceOrEmpty, core/dom/character_data.cc:
// 185-187 @ a9f50e52, asks the string, whose white space is ASCII only).
func TestTextOfOtherSpacesIsNotDropped(t *testing.T) {
	block := makeStyle("display", "block", "font-size", "16px")
	// anonymousBlocks counts the anonymous blocks made for content between
	// two blocks.
	anonymousBlocks := func(content string) (n int) {
		p1 := makeNode("p", makeTextNode("a"))
		p2 := makeNode("p", makeTextNode("b"))
		div := makeNode("div", p1, makeTextNode(content), p2)
		tree := buildTestTree(div, map[*html.Node]*css.Style{div: block, p1: block, p2: block})
		for _, child := range tree.Children() {
			if child.IsAnonymous() && !child.IsText() {
				n++
			}
		}
		return n
	}
	for _, sp := range []string{"\u3000", "\u2003", "\u00A0", "\u3000\u3000", " \u3000 "} {
		if n := anonymousBlocks(sp); n != 1 {
			t.Errorf("%q between two blocks: %d anonymous blocks, want 1", sp, n)
		}
		alone := makeNode("div", makeTextNode(sp))
		aloneTree := buildTestTree(alone, map[*html.Node]*css.Style{alone: block})
		if !hasOnlyInlineChildren(aloneTree) {
			t.Errorf("a block holding only %q has no inline content", sp)
		}
	}
	// White space between two blocks still gets no box: ASCII white space,
	// which has the form feed and the vertical tab too.
	for _, ws := range []string{" \n\t\r ", "\f", "\v"} {
		if n := anonymousBlocks(ws); n != 0 {
			t.Errorf("%q between two blocks: %d anonymous blocks, want 0", ws, n)
		}
		alone := makeNode("div", makeTextNode(ws))
		if hasOnlyInlineChildren(buildTestTree(alone, map[*html.Node]*css.Style{alone: block})) {
			t.Errorf("a block holding only %q has inline content", ws)
		}
	}
}

// At the end of a line a space and the ideographic space hang; no other
// space separator does (IsHangingSpace, core/layout/inline/line_info.cc:
// 17-19 @ a9f50e52, with Character::IsOtherSpaceSeparator,
// platform/text/character.h:155-158 @ a9f50e52).
func TestHangingSpaceIsSpaceOrIdeographicSpace(t *testing.T) {
	for _, r := range " \u3000" {
		if !isHangingSpace(r) {
			t.Errorf("isHangingSpace(%U) = false, want true", r)
		}
	}
	for _, r := range "\u2003\u00A0\u1680\u2009X" {
		if isHangingSpace(r) {
			t.Errorf("isHangingSpace(%U) = true, want false", r)
		}
	}
}

// A text node of only ASCII white space is one collapsible space to
// white-space collapsing, its form feeds and vertical tabs included: Blink
// makes no LayoutText for most such text (Text::TextLayoutObjectIsNeeded,
// core/dom/text.cc:294-323 @ a9f50e52), so a form feed in it is not
// content, while one inside other text is.
func TestWhitespaceOnlyTextNodeIsOneCollapsibleSpace(t *testing.T) {
	block, inline := makeStyle("display", "block"), makeStyle("display", "inline")
	for _, ws := range []string{"\f", "\v", " \f ", "\n\v\t"} {
		span := makeNode("span", makeTextNode("a"))
		div := makeNode("div", makeTextNode(ws), span)
		data := collectForNodes(t, div, map[*html.Node]*css.Style{div: block, span: inline})
		if data.TextContent != " a" {
			t.Errorf("%q before a span: text content %q, want %q", ws, data.TextContent, " a")
		}
	}
	if got := collectedTextForTest(t, "a\fb"); got != "a\fb" {
		t.Errorf("text content of %q = %q, want it unchanged", "a\fb", got)
	}
}

// collectedTextOfHTML returns the text content collected for a block of the
// given white-space holding markup, parsed and styled as a page is: the text
// nodes carry their source (html.Node.RawText). The items must still index
// into that text, in order.
func collectedTextOfHTML(t *testing.T, markup, whiteSpace string) string {
	t.Helper()
	doc, err := html.Parse(`<div id="root" style="white-space: ` + whiteSpace + `">` + markup + `</div>`)
	if err != nil {
		t.Fatalf("parse %q: %v", markup, err)
	}
	root := doc.Root.ElementByID("root")
	data := collectForNodes(t, root, css.ApplyStylesToDocument(doc, 800, 600))
	end := 0
	for _, item := range data.Items {
		if item.StartOffset < end || item.EndOffset < item.StartOffset || item.EndOffset > len(data.TextContent) {
			t.Errorf("%q: item [%d, %d) after offset %d of %q", markup, item.StartOffset, item.EndOffset, end, data.TextContent)
		}
		end = item.EndOffset
	}
	return data.TextContent
}

// A collapsible newline beside a ZERO WIDTH SPACE is removed, not made a
// space, the spaces and tabs around it with it, also when the two are in
// different text nodes (ShouldRemoveNewline and InlineItemsBuilder::
// AppendCollapseWhitespace, core/layout/inline/inline_items_builder.cc:104-163
// and :802-1002 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestNewlineBesideZeroWidthSpaceIsRemoved(t *testing.T) {
	const zwsp = "\u200B"
	joined := "a" + zwsp + "b"
	for markup, want := range map[string]string{
		"a" + zwsp + "\nb":           joined,
		"a\n" + zwsp + "b":           joined,
		"a&#x200B;\nb":               joined,
		"a\n&#x200B;b":               joined,
		"a" + zwsp + "\r\nb":         joined,
		"a" + zwsp + " \t\n \t b":    joined,
		"a \t\n \t" + zwsp + "b":     joined,
		"<span>a&#x200B;</span>\nb":  joined,
		"a&#x200B;<span>\nb</span>":  joined,
		"a\n<span>&#x200B;b</span>":  joined,
		"<span>a\n</span>&#x200B;b":  joined,
		"<span>a </span>\n&#x200B;b": joined,
		"a&#x200B;<span> </span>\nb": joined,
		// A node of white space alone keeps its newline.
		"<span>a&#x200B;</span>\n<span>b</span>":  joined,
		"<span>a</span>\n<span>&#x200B;b</span>":  joined,
		"<span>a\n</span><span> </span>&#x200B;b": joined,
		// A <wbr> is a ZERO WIDTH SPACE of the text before what follows it,
		// but is not of the text node that holds the newline.
		"a<wbr>\nb": joined,
		"a\n<wbr>b": "a " + zwsp + "b",
		// The newline is gone, not collapsed: a space after it in the next
		// node stands.
		"a&#x200B;\n<span> b</span>": "a" + zwsp + " b",
		// Without a newline, a space beside U+200B stays.
		"a" + zwsp + " b":           "a" + zwsp + " b",
		"a " + zwsp + "b":           "a " + zwsp + "b",
		"a" + zwsp + " \t b":        "a" + zwsp + " b",
		"<span>a </span> &#x200B;b": "a " + zwsp + "b",
		// Only a line feed is a segment break
		// (MoveToEndOfCollapsibleSpaces, :201-214): a carriage return
		// from a character reference is a space.
		"a&#x200B;&#13;b": "a" + zwsp + " b",
		"<span>a&#x200B;</span>&#13;<span>b</span>": "a" + zwsp + " b",
		// Away from U+200B a newline is a space.
		"a\nb": "a b",
		// Reading the source changes nothing about form feeds: the parser
		// makes a space of one written as itself, not of one written as a
		// reference.
		"a\fb":    "a b",
		"a&#12;b": "a\fb",
	} {
		got := collectedTextOfHTML(t, markup, "normal")
		if got != want {
			t.Errorf("text content of %q = %q, want %q", markup, got, want)
		}
	}
	// A ruby column's text stands between the controls of the ruby.
	if got := collectedTextOfHTML(t, "<ruby>a&#x200B;\nb</ruby>", "normal"); !strings.Contains(got, joined) {
		t.Errorf("ruby: text content %q, want it to hold %q", got, joined)
	}
	// pre-line preserves the newline.
	if got, want := collectedTextOfHTML(t, "a&#x200B;\n&#x200B;b", "pre-line"), "a"+zwsp+"\n"+zwsp+"b"; got != want {
		t.Errorf("pre-line: text content %q, want %q", got, want)
	}
}

// Taking back the space moves what follows it, the isolate that opens an
// empty ruby column too, which is stripped from there
// (InlineItemsBuilderTemplate::ExitInline, core/layout/inline/
// inline_items_builder.cc:1653-1671 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRemovedSpaceBeforeAnEmptyRubyColumn(t *testing.T) {
	for markup, same := range map[string]string{
		"<ruby>a<rt>x&#x200B; </rt>\n</ruby>c":          "<ruby>a<rt>x&#x200B;</rt></ruby>c",
		"<ruby>a&#x200B; <rt></rt>\n</ruby>c":           "<ruby>a&#x200B;<rt></rt></ruby>c",
		"<ruby>a<rt>x&#x200B; </rt>\n<rt></rt></ruby>c": "<ruby>a<rt>x&#x200B;</rt><rt></rt></ruby>c",
	} {
		got, want := collectedTextOfHTML(t, markup, "normal"), collectedTextOfHTML(t, same, "normal")
		if got != want {
			t.Errorf("text content of %q = %q, want %q", markup, got, want)
		}
	}
}

// In combined text a <br> is set as a space that is not collapsible, which
// Blink appends with AppendTextItem (core/layout/inline/
// inline_items_builder.cc:834-836 and :297-309 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): nothing collapses into it or
// takes it back, a newline beside U+200B after it included.
func TestBreakInCombinedTextIsNotCollapsible(t *testing.T) {
	for after, want := range map[string]string{
		"\n\u200Bb": "a \u200Bb",
		" b":        "a  b",
		"":          "a ",
	} {
		children := []*html.Node{makeTextNode("a"), makeNode("br")}
		if after != "" {
			children = append(children, makeTextNode(after))
		}
		span := combinedTextTree([]string{"writing-mode", "vertical-rl"}, []string{"text-combine-upright", "all"}, children...)
		if got := CollectInlines(span.Children()[0]).TextContent; got != want {
			t.Errorf("text content with %q after the <br> = %q, want %q", after, got, want)
		}
	}
}
