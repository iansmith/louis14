package layout

import (
	"os"
	"os/exec"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/html"
	textpkg "louis14/pkg/text"
	"louis14/pkg/wtf"
)

// transformedTextItems collects root's inline items and returns the text of
// its text items, joined with "|".
func transformedTextItems(t *testing.T, root *html.Node, styles map[*html.Node]*css.Style) string {
	t.Helper()
	return strings.Join(textItemContents(collectForNodes(t, root, styles)), "|")
}

// Text is transformed once, when the inline items are collected
// (LayoutText::TransformAndSecureText, core/layout/layout_text.cc:859-888 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :888 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with the case mapping of ICU:
// full mappings (ß is SS) and the tailoring of the content language.
func TestCollectInlines_TextTransformUsesFullCaseMapping(t *testing.T) {
	for _, tc := range []struct {
		name, transform, locale, text, want string
	}{
		{"sharp s", "uppercase", "", "straße", "STRASSE"},
		{"ligature", "uppercase", "", "aﬁb", "AFIB"},
		{"Greek drops the tonos", "uppercase", "el", "άδικος", "ΑΔΙΚΟΣ"},
		{"Turkish dotted I", "uppercase", "tr", "ii", "İİ"},
		{"final sigma", "lowercase", "", "ΟΔΟΣ", "οδος"},
		{"capitalize", "capitalize", "", "foo bar", "Foo Bar"},
		{"capitalize after a no-break space", "capitalize", "", "foo\u00a0bar", "Foo\u00a0Bar"},
		{"capitalize after punctuation and digits", "capitalize", "", "(foo) 'bar' 1st x", "(Foo) 'Bar' 1st X"},
		{"capitalize keeps the other letters", "capitalize", "", "fOO bAR", "FOO BAR"},
		{"full-width", "full-width", "", "a1", "ａ１"},
		{"math-auto", "math-auto", "", "x", "\U0001d465"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			div := makeNode("div", makeTextNode(tc.text))
			style := makeStyle("display", "block", "text-transform", tc.transform)
			if tc.locale != "" {
				style.Set("-webkit-locale", `"`+tc.locale+`"`)
			}
			if got := transformedTextItems(t, div, map[*html.Node]*css.Style{div: style}); got != tc.want {
				t.Errorf("text = %q, want %q", got, tc.want)
			}
		})
	}
}

// capitalizeStyle is a style with text-transform: capitalize and decls.
func capitalizeStyle(decls ...string) *css.Style {
	return makeStyle(append([]string{"text-transform", "capitalize"}, decls...)...)
}

// styledBox makes an element of display with style and records that style.
func styledBox(styles map[*html.Node]*css.Style, display string, style *css.Style, children ...*html.Node) *html.Node {
	style.Set("display", display)
	n := makeNode("span", children...)
	styles[n] = style
	return n
}

// capitalizeAbspos and capitalizeFloat are capitalizeStyle for an
// out-of-flow positioned box and for a float.
func capitalizeAbspos() *css.Style { return capitalizeStyle("position", "absolute") }
func capitalizeFloat() *css.Style  { return capitalizeStyle("float", "left") }

// capitalizeAbsposBox and capitalizeFloatBox are a block-level out-of-flow positioned box and a
// float with text-transform: capitalize.
func capitalizeAbsposBox(styles map[*html.Node]*css.Style, children ...*html.Node) *html.Node {
	return styledBox(styles, "block", capitalizeAbspos(), children...)
}

func capitalizeFloatBox(styles map[*html.Node]*css.Style, children ...*html.Node) *html.Node {
	return styledBox(styles, "block", capitalizeFloat(), children...)
}

// capitalize titles a text with the character before it in mind: the last
// character of the transformed text before it in pre-order, which is the
// last text in the box before it, whatever that box is. The walk goes on
// through inline boxes, empty texts and out-of-flow positioned boxes; at any
// other box without a text the character is a space
// (LayoutText::PreviousCharacter over LayoutObject::PreviousInPreOrder,
// core/layout/layout_text.cc:820-847 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :857 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A letter before the text keeps
// its first word as it is; anything else lets it be titled
// (CaseMap::ToTitle, platform/wtf/text/case_map.cc:488-494 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCollectInlines_CapitalizeLooksAtThePreviousCharacter(t *testing.T) {
	for _, tc := range []struct {
		name  string
		build func(styles map[*html.Node]*css.Style) []*html.Node
		want  string
	}{
		{"a letter in an inline box before", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("fo"), styledBox(s, "inline", capitalizeStyle(), makeTextNode("o")), makeTextNode(" bar")}
		}, "Fo|o| Bar"},
		{"a letter before an inline box", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{styledBox(s, "inline", capitalizeStyle(), makeTextNode("fo")), makeTextNode("o")}
		}, "Fo|o"},
		{"a digit before", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("1"), styledBox(s, "inline", capitalizeStyle(), makeTextNode("a"))}
		}, "1|A"},
		{"an empty inline box between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("a"), styledBox(s, "inline", capitalizeStyle()), makeTextNode("b")}
		}, "A|b"},
		{"an empty out-of-flow positioned box between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("p"), capitalizeAbsposBox(s), makeTextNode("ass")}
		}, "P|ass"},
		// The walk enters a box from its end, so the text of an
		// out-of-flow positioned box, a float or an atomic inline is the
		// text before what follows the box.
		{"an out-of-flow positioned box with a letter between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("1"), capitalizeAbsposBox(s, makeTextNode("x")), makeTextNode("a")}
		}, "1|a"},
		{"an empty float between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("a"), capitalizeFloatBox(s), makeTextNode("b")}
		}, "A|B"},
		{"a float with a letter between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("1"), capitalizeFloatBox(s, makeTextNode("x")), makeTextNode("b")}
		}, "1|b"},
		{"an empty atomic inline between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("a"), styledBox(s, "inline-block", capitalizeStyle("width", "10px", "height", "10px")), makeTextNode("b")}
		}, "A|B"},
		{"an atomic inline with a letter between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("1"), styledBox(s, "inline-block", capitalizeStyle(), makeTextNode("x")), makeTextNode("b")}
		}, "1|b"},
		// The transformed text counts: full-width makes HALFWIDTH KATAKANA
		// VOICED SOUND MARK (a letter) the combining mark U+3099 (not one).
		{"the previous text as it was transformed", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{styledBox(s, "inline", makeStyle("text-transform", "full-width"), makeTextNode("\uff76\uff9e")), makeTextNode("a")}
		}, "\u30ab\u3099|A"},
		{"the previous text when it is not transformed", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{styledBox(s, "inline", makeStyle("text-transform", "none"), makeTextNode("\uff76\uff9e")), makeTextNode("a")}
		}, "\uff76\uff9e|a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			styles := map[*html.Node]*css.Style{}
			div := makeNode("div", tc.build(styles)...)
			styles[div] = capitalizeStyle("display", "block")
			if got := transformedTextItems(t, div, styles); got != tc.want {
				t.Errorf("text items = %q, want %q", got, tc.want)
			}
		})
	}
}

// textItemsOfBlockOf returns the text items, joined with "|", of the inline
// formatting context that holds text in root's tree: that of the block
// around it, or of the anonymous item a flex or grid container makes for it
// at layout.
func textItemsOfBlockOf(t *testing.T, root *html.Node, styles map[*html.Node]*css.Style, text *html.Node) string {
	t.Helper()
	node := buildTestTree(root, styles).layoutObjectFor(text)
	if node == nil {
		t.Fatalf("no layout node for the text %q", text.Text)
	}
	block := node.parent
	for isInlineBox(block) {
		block = block.parent
	}
	var items []*LayoutInputNode
	switch block.Style().GetDisplay() {
	case css.DisplayFlex, css.DisplayInlineFlex:
		items = buildFlexChildren(block, block.Style())
	case css.DisplayGrid, css.DisplayInlineGrid:
		items = buildGridChildren(block, block.Style())
	}
	for _, item := range items {
		if slices.Contains(item.children, node) {
			block = item
		}
	}
	return strings.Join(textItemContents(CollectInlines(block)), "|")
}

type styleMap = map[*html.Node]*css.Style

// abcBlock is a block-level box holding the text "abc".
func abcBlock(s styleMap) *html.Node {
	return styledBox(s, "block", capitalizeStyle(), makeTextNode("abc"))
}

// capitalizeCase is a container of display with text-transform: capitalize;
// build returns its children and the text whose inline formatting context is
// collected, and want is the text items of that context.
type capitalizeCase struct {
	name    string
	display string
	build   func(s styleMap) ([]*html.Node, *html.Node)
	want    string
}

func runCapitalizeCases(t *testing.T, cases []capitalizeCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			styles := styleMap{}
			children, text := tc.build(styles)
			container := makeNode("div", children...)
			styles[container] = capitalizeStyle("display", tc.display)
			if got := textItemsOfBlockOf(t, container, styles, text); got != tc.want {
				t.Errorf("text items = %q, want %q", got, tc.want)
			}
		})
	}
}

// In Blink's tree a run of inline-level children beside a block-level child
// sits in an anonymous block, and so does a run of texts in a flex or grid
// container; the walk for the character before a text ends at that block
// with a space. A float or an out-of-flow positioned box before the run is
// inside the anonymous block when the run starts its parent
// (GetInlineRun, core/layout/layout_block_flow.cc:446-494 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and after a block only the one
// just before the run is (LayoutBlockFlow::AddChild with
// ReparentPrecedingFloatingOrOutOfFlow, :117-125 and :254-276); a flex or
// grid container never takes one in (LayoutBlock::AddChild,
// core/layout/layout_block.cc:121-172 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCollectInlines_CapitalizeStartsAtAnAnonymousBlock(t *testing.T) {
	runCapitalizeCases(t, []capitalizeCase{
		{"a text after a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{abcBlock(s), def}, def
		}, "Def"},
		{"an inline box after a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{abcBlock(s), styledBox(s, "inline", capitalizeStyle(), def)}, def
		}, "Def"},
		{"a block after a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{makeTextNode("abc"), styledBox(s, "block", capitalizeStyle(), def)}, def
		}, "Def"},
		{"an out-of-flow positioned box between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{abcBlock(s), capitalizeAbsposBox(s), def}, def
		}, "Def"},
		// The float just before the run is in the anonymous block, so its
		// text is the text before the run's.
		{"a float with a letter between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{abcBlock(s), capitalizeFloatBox(s, makeTextNode("x")), def}, def
		}, "def"},
		// Only the one box just before the run is: the float before it
		// stays outside the anonymous block.
		{"a float with a letter, then an out-of-flow positioned box, between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{abcBlock(s), capitalizeFloatBox(s, makeTextNode("x")), capitalizeAbsposBox(s), def}, def
		}, "Def"},
		{"the text of an out-of-flow positioned box after a float with a letter, before a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			y := makeTextNode("y")
			return []*html.Node{abcBlock(s), capitalizeFloatBox(s, makeTextNode("x")), capitalizeAbsposBox(s, y), makeTextNode("def")}, y
		}, "Y"},
		{"the text of an out-of-flow positioned box between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{abcBlock(s), capitalizeAbsposBox(s, x), makeTextNode("def")}, x
		}, "X"},
		// No run follows the box, so no anonymous block holds it: the walk
		// passes it and finds the text of the block before.
		{"the text of an out-of-flow positioned box between two blocks", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{abcBlock(s), capitalizeAbsposBox(s, x), abcBlock(s)}, x
		}, "x"},
		// At the start of the parent every box before the run is in the
		// anonymous block.
		{"a float with a letter, then an out-of-flow positioned box, before a text and a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{capitalizeFloatBox(s, makeTextNode("x")), capitalizeAbsposBox(s), def, abcBlock(s)}, def
		}, "def"},
		{"a text after an item of a flex container", "flex", func(s styleMap) ([]*html.Node, *html.Node) {
			bar := makeTextNode("bar")
			return []*html.Node{styledBox(s, "block", capitalizeStyle(), makeTextNode("foo")), bar}, bar
		}, "Bar"},
		{"a text after an item of an inline grid container", "inline-grid", func(s styleMap) ([]*html.Node, *html.Node) {
			bar := makeTextNode("bar")
			return []*html.Node{styledBox(s, "block", capitalizeStyle(), makeTextNode("foo")), bar}, bar
		}, "Bar"},
		{"a text after a text and an item of a grid container", "grid", func(s styleMap) ([]*html.Node, *html.Node) {
			baz := makeTextNode("baz")
			return []*html.Node{makeTextNode("foo"), styledBox(s, "block", capitalizeStyle(), makeTextNode("bar")), baz}, baz
		}, "Baz"},
		{"two texts of a flex container", "flex", func(s styleMap) ([]*html.Node, *html.Node) {
			o := makeTextNode("o")
			return []*html.Node{makeTextNode("fo"), o}, o
		}, "Fo|o"},
		{"an out-of-flow positioned box between two texts of a flex container", "flex", func(s styleMap) ([]*html.Node, *html.Node) {
			o := makeTextNode("o")
			return []*html.Node{makeTextNode("fo"), capitalizeAbsposBox(s), o}, o
		}, "O"},
		// A text has the style of the box it is in, and is no float or
		// out-of-flow positioned box for that.
		{"a text after an item of an out-of-flow positioned flex container", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			bar := makeTextNode("bar")
			return []*html.Node{styledBox(s, "flex", capitalizeAbspos(), abcBlock(s), bar)}, bar
		}, "Bar"},
		{"a text after an item of a floated grid container", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			bar := makeTextNode("bar")
			return []*html.Node{styledBox(s, "grid", capitalizeFloat(), abcBlock(s), bar)}, bar
		}, "Bar"},
	})
}

// Blink makes no LayoutText for a text of collapsible white space that has
// no inline-level box before it among the in-flow boxes of its parent, that
// follows a text ending in white space, or that is a child of a flex or grid
// container and does not follow a text (Text::TextLayoutObjectIsNeeded with
// CanHaveWhitespaceChildren, core/dom/text.cc:299-362 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :279-323 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The tree here keeps such a
// text, and the walk for the character before a text goes past it as if it
// were not there: what a text is capitalized to does not depend on the white
// space of the source between two boxes.
func TestCollectInlines_CapitalizePassesWhiteSpaceWithoutALayoutText(t *testing.T) {
	// A block, white space and an out-of-flow positioned box with a text.
	blockSpaceAbspos := func(s styleMap) ([]*html.Node, *html.Node) {
		x := makeTextNode("x")
		return []*html.Node{abcBlock(s), makeTextNode("\n"), capitalizeAbsposBox(s, x)}, x
	}
	runCapitalizeCases(t, []capitalizeCase{
		{"white space between a block and an out-of-flow positioned box", "block", blockSpaceAbspos, "x"},
		{"white space between an item and an out-of-flow positioned box of a flex container", "flex", blockSpaceAbspos, "x"},
		{"white space between two out-of-flow positioned boxes", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{capitalizeAbsposBox(s, makeTextNode("abc")), makeTextNode("\n"), capitalizeAbsposBox(s, x)}, x
		}, "x"},
		// The white space is the first text of the run (it is an item
		// here, which collapses away later), and the float before the run
		// is in the run's anonymous block.
		{"white space after a float with a letter between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{abcBlock(s), capitalizeFloatBox(s, makeTextNode("x")), makeTextNode("\n"), def}, def
		}, " |def"},
		// The white space has no LayoutText, so the text after it is the
		// first of its anonymous block.
		{"white space between an item and a text of a grid container", "grid", func(s styleMap) ([]*html.Node, *html.Node) {
			bar := makeTextNode("bar")
			return []*html.Node{abcBlock(s), makeTextNode("\n"), bar}, bar
		}, " |Bar"},
		// White space after an inline-level box has a LayoutText: the
		// character before the text is its space.
		{"white space between an inline box and an out-of-flow positioned box", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{styledBox(s, "inline", capitalizeStyle(), makeTextNode("abc")), makeTextNode(" "), capitalizeAbsposBox(s, x)}, x
		}, "X"},
		{"white space between a text and an out-of-flow positioned box of a flex container", "flex", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{makeTextNode("abc"), capitalizeAbsposBox(s), makeTextNode(" "), capitalizeAbsposBox(s, x)}, x
		}, "X"},
		// So has white space that starts an inline box, a ruby too, which is
		// a LayoutInline.
		{"white space that starts a ruby, before an out-of-flow positioned box", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{makeTextNode("abc"), styledBox(s, "ruby", capitalizeStyle(), makeTextNode(" "), capitalizeAbsposBox(s, x))}, x
		}, "X"},
		{"white space that starts an inline box, before an out-of-flow positioned box", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{makeTextNode("abc"), styledBox(s, "inline", capitalizeStyle(), makeTextNode(" "), capitalizeAbsposBox(s, x))}, x
		}, "X"},
		// So has white space that is not collapsible.
		{"preserved white space between a block and an out-of-flow positioned box", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			pre := capitalizeStyle("white-space", "pre")
			children, x := blockSpaceAbspos(s)
			return []*html.Node{styledBox(s, "block", pre, children...)}, x
		}, "X"},
		// White space after a text that ends in white space has none: the
		// float does not come between the two for that, and its text is
		// the text before.
		{"white space after a text ending in white space and a float with a letter", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{makeTextNode("abc "), capitalizeFloatBox(s, makeTextNode("q")), makeTextNode(" "), capitalizeAbsposBox(s, x)}, x
		}, "x"},
		// The transformed text is asked, and for ASCII white space
		// (EndsWithWhitespace, core/dom/text.cc:295-297 @
		// feb46ee808abee961e9321277b70b55697d3f8ad): full-width makes a
		// preserved space U+3000 (ApplyFullwidthTransform,
		// core/style/computed_style.cc:1890-1916 @ feb46ee8), so the
		// collapsible white space after "abc " has a LayoutText, though
		// the text of the DOM before it ends in a space.
		{"white space after a preserved space made full-width and a float with a letter", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			fullWidth := func(whiteSpace string) *css.Style {
				return makeStyle("text-transform", "full-width capitalize", "white-space", whiteSpace)
			}
			wide := styledBox(s, "block", fullWidth("pre"),
				makeTextNode("abc "), capitalizeFloatBox(s, makeTextNode("q")),
				styledBox(s, "contents", fullWidth("normal"), makeTextNode(" ")),
				capitalizeAbsposBox(s, x))
			return []*html.Node{wide}, x
		}, "X"},
		// White space without a LayoutText begins the block here of a run,
		// and the out-of-flow positioned boxes after it are in that block;
		// in Blink's tree the white space is not there, and of those boxes
		// the anonymous block of the run has, after a block, the last one
		// only, and all of them where they start the parent (GetInlineRun
		// and LayoutBlockFlow::AddChild, core/layout/
		// layout_block_flow.cc:446-494, :117-125 and :254-276 @
		// feb46ee808abee961e9321277b70b55697d3f8ad). The walk from the text
		// of such a box passes the box and ends where the box starts the
		// anonymous block.
		{"an out-of-flow positioned box after white space, between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{abcBlock(s), makeTextNode(" "), capitalizeAbsposBox(s, x), makeTextNode("def")}, x
		}, "X"},
		{"the first of two out-of-flow positioned boxes after white space, between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{abcBlock(s), makeTextNode(" "), capitalizeAbsposBox(s, x), capitalizeAbsposBox(s, makeTextNode("q")), makeTextNode("def")}, x
		}, "x"},
		{"the second of two out-of-flow positioned boxes after white space, between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{abcBlock(s), makeTextNode(" "), capitalizeAbsposBox(s, makeTextNode("q")), capitalizeAbsposBox(s, x), makeTextNode("def")}, x
		}, "X"},
		{"the first of two out-of-flow positioned boxes after white space, before a text and a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{makeTextNode(" "), capitalizeAbsposBox(s, x), capitalizeAbsposBox(s, makeTextNode("q")), makeTextNode("def"), abcBlock(s)}, x
		}, "X"},
		{"the second of two out-of-flow positioned boxes after white space, before a text and a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{makeTextNode(" "), capitalizeAbsposBox(s, makeTextNode("q")), capitalizeAbsposBox(s, x), makeTextNode("def"), abcBlock(s)}, x
		}, "x"},
		{"an out-of-flow positioned box after a float with a letter and white space, before a text and a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{capitalizeFloatBox(s, makeTextNode("q")), makeTextNode(" "), capitalizeAbsposBox(s, x), makeTextNode("def"), abcBlock(s)}, x
		}, "x"},
		{"an out-of-flow positioned box after a float with a letter, a block and white space, before a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{capitalizeFloatBox(s, makeTextNode("q")), abcBlock(s), makeTextNode(" "), capitalizeAbsposBox(s, x), makeTextNode("def")}, x
		}, "X"},
		{"a text after white space and a float with a letter, before a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{makeTextNode(" "), capitalizeFloatBox(s, makeTextNode("q")), def, abcBlock(s)}, def
		}, " |def"},
		{"a text after white space, after an out-of-flow positioned box with a letter and a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{capitalizeAbsposBox(s, makeTextNode("q")), abcBlock(s), makeTextNode(" "), def}, def
		}, " |Def"},
		// The white space is between the box and the run: the box just
		// before the run is the one after the white space.
		{"an out-of-flow positioned box before white space and another, between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{abcBlock(s), capitalizeAbsposBox(s, x), makeTextNode(" "), capitalizeAbsposBox(s, makeTextNode("q")), makeTextNode("def")}, x
		}, "x"},
		// The walk passes an out-of-flow positioned box it is in, so the
		// anonymous block of a run that starts such a box is what ends it.
		{"the first box of a run that starts an out-of-flow positioned box after a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			inner := capitalizeAbsposBox(s,
				capitalizeAbsposBox(s, x), capitalizeAbsposBox(s, makeTextNode("q")), makeTextNode("def"), abcBlock(s))
			return []*html.Node{makeTextNode("abc"), inner}, x
		}, "X"},
		{"the first box after white space of a run that starts an out-of-flow positioned box after a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			inner := capitalizeAbsposBox(s, makeTextNode(" "),
				capitalizeAbsposBox(s, x), capitalizeAbsposBox(s, makeTextNode("q")), makeTextNode("def"), abcBlock(s))
			return []*html.Node{makeTextNode("abc"), inner}, x
		}, "X"},
	})
}

// The white space before a ::first-letter is a part of a text that the tree
// builder split, not a text of the DOM; in Blink it is in the letter's
// LayoutTextFragment, whatever is before it
// (FirstLetterPseudoElement::AttachFirstLetterTextLayoutObjects,
// core/dom/first_letter_pseudo_element.cc:518-600 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The walk stops at it.
func TestCollectInlines_CapitalizeStopsAtWhiteSpaceBeforeAFirstLetter(t *testing.T) {
	sheet, err := css.ParseStylesheet("div::first-letter { color: green }", nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	styles := styleMap{}
	div := makeNode("div", capitalizeAbsposBox(styles, makeTextNode("abc")), makeTextNode(" x"))
	styles[div] = capitalizeStyle("display", "block")
	builder := &LayoutTreeBuilder{styles: styles, stylesheets: []*css.Stylesheet{sheet}, viewportWidth: 800, viewportHeight: 600}
	if got := strings.Join(textItemContents(CollectInlines(builder.BuildLayoutTree(div))), "|"); got != " |X" {
		t.Errorf("text items = %q, want %q", got, " |X")
	}
}

// The character before a text is asked of the text before it, which is
// transformed for that when it is of another inline formatting context. The
// character before that text is asked in turn only where it decides what is
// asked of the last character (whether it is a letter): a row of n
// out-of-flow positioned boxes is n transforms, not n*n/2.
func TestPreviousCharacter_DoesNotAskBeforeTheTextBeforeWithoutNeed(t *testing.T) {
	styles := map[*html.Node]*css.Style{}
	var boxes []*html.Node
	var last *html.Node
	for range 6 {
		last = makeTextNode("a")
		boxes = append(boxes, capitalizeAbsposBox(styles, last))
	}
	div := makeNode("div", boxes...)
	styles[div] = capitalizeStyle("display", "block")
	tree := buildTestTree(div, styles)
	data := new(InlineItemsData)
	if got := data.previousCharacter(tree.layoutObjectFor(last)); !unicode.IsLetter(got) {
		t.Errorf("previousCharacter = %q, want a letter", got)
	}
	if got := len(data.lastTransformedCharacters); got > 1 {
		t.Errorf("%d texts were transformed, want no more than the text before", got)
	}
}

// A text of white space is the same after any character, so it does not ask
// for the one before it. The tree here has such texts where Blink's has
// none (Text::TextLayoutObjectIsNeeded, core/dom/text.cc:319-362 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and each would walk over the
// others before it.
func TestTransformAndSecureText_WhiteSpaceDoesNotAskForThePreviousCharacter(t *testing.T) {
	styles := styleMap{}
	children := []*html.Node{abcBlock(styles)}
	var last *html.Node
	for range 6 {
		last = makeTextNode(" ")
		children = append(children, last, capitalizeAbsposBox(styles))
	}
	div := makeNode("div", append(children, makeTextNode("def"))...)
	styles[div] = capitalizeStyle("display", "block")
	text := buildTestTree(div, styles).layoutObjectFor(last)
	data := new(InlineItemsData)
	if got := data.transformAndSecureText(text, text.textStyle(), " ", nil); got != " " {
		t.Errorf("transformed text = %q, want a space", got)
	}
	if got := len(data.lastTransformedCharacters); got != 0 {
		t.Errorf("%d texts were transformed for the character before white space, want none", got)
	}
}

// Where the character before the text before does decide (U+01F0 is titled
// to J and the combining mark U+030C, which is no letter), it is asked.
func TestCollectInlines_CapitalizeAfterATextOfOneLetter(t *testing.T) {
	for _, tc := range []struct{ first, want string }{
		{"1", "X"}, // 1, J̌, X
		{"a", "x"}, // A, ǰ, x
	} {
		t.Run(tc.first, func(t *testing.T) {
			styles := map[*html.Node]*css.Style{}
			x := makeTextNode("x")
			div := makeNode("div",
				capitalizeAbsposBox(styles, makeTextNode(tc.first)),
				capitalizeAbsposBox(styles, makeTextNode("\u01f0")),
				capitalizeAbsposBox(styles, x))
			styles[div] = capitalizeStyle("display", "block")
			if got := textItemsOfBlockOf(t, div, styles, x); got != tc.want {
				t.Errorf("text items = %q, want %q", got, tc.want)
			}
		})
	}
}

// runCapitalizeCasesInChildProcesses is runCapitalizeCases with every case
// in a process of its own: a walk that does not end is a Go stack overflow,
// which is fatal and cannot be recovered, and would end the tests of the
// whole package with it. The child is this test binary, told to run the one
// case; its stack is kept small and its time short so that it fails soon.
func runCapitalizeCasesInChildProcesses(t *testing.T, cases []capitalizeCase) {
	t.Helper()
	const childEnv = "LOUIS14_CAPITALIZE_CASES_CHILD"
	if os.Getenv(childEnv) != "" {
		debug.SetMaxStack(8 << 20)
		runCapitalizeCases(t, cases)
		return
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pattern := "^" + strings.ReplaceAll(regexp.QuoteMeta(t.Name()), "/", "$/^") + "$"
			child := exec.Command(os.Args[0], "-test.run="+pattern, "-test.v", "-test.timeout=60s")
			child.Env = append(os.Environ(), childEnv+"=1")
			out, err := child.CombinedOutput()
			// The start of the output says what went wrong; the rest of a
			// stack overflow is its stack.
			lines := strings.SplitN(string(out), "\n", 13)
			head := strings.Join(lines[:min(len(lines), 12)], "\n")
			if err != nil {
				t.Fatalf("child: %v\n%s", err, head)
			}
			if !strings.Contains(string(out), "--- PASS: "+t.Name()+" ") {
				t.Fatalf("the child did not run the case:\n%s", head)
			}
		})
	}
}

// The walk for the character before a text ends, whatever the tree. A text
// of one letter that capitalize ends in a combining mark (U+01F0 is titled
// to J and U+030C, U+0390 to U+0399 U+0308 U+0301) is what its last
// character is asked of only with the character before it known; white
// space after it asks whether it ends in white space, to know whether the
// white space has a LayoutText (Text::TextLayoutObjectIsNeeded,
// core/dom/text.cc:319-362 @ feb46ee808abee961e9321277b70b55697d3f8ad); and
// an out-of-flow positioned box before the text looks over the run after it
// for an inline-level child, the white space included, to know whether it
// starts the run's anonymous block. Whether a text ends in white space does
// not depend on the character before it, so that question is not one that
// needs the walk.
//
// In each row the white space after the text is the last of its block and
// collapses away: it is the empty item at the end.
func TestCollectInlines_CapitalizeOfATextEndingInAMarkEnds(t *testing.T) {
	const dotlessJCaron, titledJCaron = "\u01f0", "J\u030c"
	type build = func(s styleMap) ([]*html.Node, *html.Node)
	// A box made by first, the text, the nodes of between, white space and
	// a block.
	afterBox := func(letter string, first func(styleMap, ...*html.Node) *html.Node, between ...func(styleMap, ...*html.Node) *html.Node) build {
		return func(s styleMap) ([]*html.Node, *html.Node) {
			text := makeTextNode(letter)
			children := []*html.Node{first(s), text}
			for _, box := range between {
				children = append(children, box(s))
			}
			return append(children, makeTextNode(" "), abcBlock(s)), text
		}
	}
	afterAbspos := afterBox(dotlessJCaron, capitalizeAbsposBox)
	// The children of children, with those of before in front of them.
	after := func(children build, before ...func(s styleMap) *html.Node) build {
		return func(s styleMap) ([]*html.Node, *html.Node) {
			rest, text := children(s)
			var all []*html.Node
			for _, node := range before {
				all = append(all, node(s))
			}
			return append(all, rest...), text
		}
	}
	// The same children in a block that is the only child of the container.
	inBlock := func(children build) build {
		return func(s styleMap) ([]*html.Node, *html.Node) {
			nodes, text := children(s)
			return []*html.Node{styledBox(s, "block", capitalizeStyle(), nodes...)}, text
		}
	}
	absposBox := func(s styleMap) *html.Node { return capitalizeAbsposBox(s) }
	textOf := func(text string) func(s styleMap) *html.Node {
		return func(styleMap) *html.Node { return makeTextNode(text) }
	}
	runCapitalizeCasesInChildProcesses(t, []capitalizeCase{
		{"after an out-of-flow positioned box and before white space", "block", afterAbspos, titledJCaron + "|"},
		{"U+0390 after an out-of-flow positioned box and before white space", "block", afterBox("\u0390", capitalizeAbsposBox), "\u0399\u0308\u0301|"},
		{"with white space before the out-of-flow positioned box", "block", after(afterAbspos, textOf(" ")), " |" + titledJCaron + "|"},
		{"after two out-of-flow positioned boxes", "block", after(afterAbspos, absposBox), titledJCaron + "|"},
		// The walk ends at a float, which is not asked whether it starts
		// the anonymous block.
		{"after a float and before white space", "block", afterBox(dotlessJCaron, capitalizeFloatBox), titledJCaron + "|"},
		// The box between is in the run that the box before it looks over,
		// and is not what the white space comes after: the text is.
		{"before a float and white space", "block", afterBox(dotlessJCaron, capitalizeAbsposBox, capitalizeFloatBox), titledJCaron + "|"},
		{"before an out-of-flow positioned box and white space", "block", afterBox(dotlessJCaron, capitalizeAbsposBox, capitalizeAbsposBox), titledJCaron + "|"},
		{"in a flex item", "flex", inBlock(afterAbspos), titledJCaron + "|"},
		{"in a grid item", "grid", inBlock(afterAbspos), titledJCaron + "|"},
		// The text and the white space are the anonymous item of a run of
		// texts, which no box before it looks over.
		{"among the children of a flex container", "flex", afterAbspos, titledJCaron + "|"},
		{"among the children of a grid container", "grid", afterAbspos, titledJCaron + "|"},
		// U+030C, which ends the first text, is no letter: the second is
		// titled too.
		{"two such texts, each after an out-of-flow positioned box", "block", after(afterAbspos, absposBox, textOf(dotlessJCaron)), titledJCaron + "|" + titledJCaron + "|"},
		// The text of another inline formatting context asks, and none of
		// the texts before it is transformed yet. Before the white space
		// the character before it is U+030C, and after the white space,
		// which has a LayoutText, a space: it is titled either way.
		{"asked by the text of an out-of-flow positioned box before the white space", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{capitalizeAbsposBox(s), makeTextNode(dotlessJCaron), capitalizeAbsposBox(s, x), makeTextNode(" "), abcBlock(s)}, x
		}, "X"},
		{"asked by the text of an out-of-flow positioned box after the white space", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{capitalizeAbsposBox(s), makeTextNode(dotlessJCaron), makeTextNode(" "), capitalizeAbsposBox(s, x), abcBlock(s)}, x
		}, "X"},
		// After a letter U+01F0 stays as it is, a letter, and the text of
		// the box goes on with the word. The white space is asked about
		// first, and asks whether U+01F0 ends in white space with the
		// character before it unknown: what that makes of it, J and U+030C,
		// is not its last character.
		{"asked by the text of an out-of-flow positioned box after a text that goes on with a word", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{capitalizeAbsposBox(s), makeTextNode("a"), makeTextNode(dotlessJCaron), capitalizeAbsposBox(s, x), makeTextNode(" "), abcBlock(s)}, x
		}, "x"},
	})
}

// Whether the white space after a text has a LayoutText is asked on the
// way to the character before that text (the rows above), so asking it
// transforms the text as after a space at most: it neither looks for the
// character before the text nor keeps a last character for it.
func TestHasLayoutObject_DoesNotAskForTheLastCharacterOfTheTextBefore(t *testing.T) {
	styles := styleMap{}
	space := makeTextNode(" ")
	div := makeNode("div", capitalizeAbsposBox(styles), makeTextNode("\u01f0"), space, abcBlock(styles))
	styles[div] = capitalizeStyle("display", "block")
	data := new(InlineItemsData)
	if !data.hasLayoutObject(buildTestTree(div, styles).layoutObjectFor(space)) {
		t.Error("white space after a text that ends in no white space has no LayoutText, want one")
	}
	if got := len(data.lastTransformedCharacters); got != 0 {
		t.Errorf("the last character of %d texts was kept, want none", got)
	}
}

// Whether a transformed text ends in white space does not depend on the
// character before the text: endsWithWhitespace answers without looking for
// it. Each character is tried at the end of a text whose transform that
// character before does change: as its only character, which capitalize
// titles after a space and not after a letter, and after an apostrophe and
// after an i, which then go on with a word or begin one (Dutch titles ij
// to IJ). Capitalize alone is tried with every character of the first two
// planes, which hold the letters that have a case; full-width, which makes
// U+3000 of a preserved space, and the languages wtf.CaseMap tailors, with
// those before U+3000. The title differs from the root's in Turkish and
// Azerbaijani, which are one locale to CaseMap and title i to U+0130, and
// in Dutch. A title never reaches what CaseMap tailors for Lithuanian and
// for Greek: their rows repeat the root's, and the Azerbaijani ones the
// Turkish, and are here in case that changes. U+0307 is tried at the end
// of the text and after an i before its last character, the dot the upper
// and lower case of Lithuanian and Turkish add and take away; what a title
// does with it is not tried here.
func TestApplyTextTransform_EndsInWhitespaceWhateverIsBefore(t *testing.T) {
	const fullWidth = "capitalize full-width full-size-kana"
	type styleCase struct {
		name  string
		style *css.Style
		end   rune
	}
	styles := []styleCase{
		{"capitalize", capitalizeStyle(), 0x20000},
		{fullWidth, makeStyle("text-transform", fullWidth), 0x3000},
		{fullWidth + ", white-space:pre", makeStyle("text-transform", fullWidth, "white-space", "pre"), 0x3000},
	}
	for _, locale := range []string{"tr", "az", "lt", "el", "nl"} {
		styles = append(styles, styleCase{"capitalize, lang " + locale, capitalizeStyle("-webkit-locale", `"`+locale+`"`), 0x3000})
	}
	endsInWhitespace := func(style *css.Style, text string, previous rune) bool {
		return textpkg.IsASCIISpace(lastCharacter(style.ApplyTextTransform(text, previous, nil)))
	}
	for _, tc := range styles {
		for c := rune(0); c < tc.end; c++ {
			if !utf8.ValidRune(c) {
				continue
			}
			for _, text := range []string{string(c), "'" + string(c), "i" + string(c), string(c) + "\u0307", "i\u0307" + string(c)} {
				afterSpace, afterLetter := endsInWhitespace(tc.style, text, ' '), endsInWhitespace(tc.style, text, 'a')
				if afterSpace != afterLetter {
					t.Fatalf("%s: %+q ends in white space after a space: %v, after a letter: %v", tc.name, text, afterSpace, afterLetter)
				}
			}
		}
	}
}

// Combined text and a ruby column do not break at a preserved newline: it is
// set as a space. Blink appends that space after the transform, to the text
// the transform left the newline in (InlineItemsBuilder::
// AppendPreserveWhitespace, core/layout/inline/inline_items_builder.cc:
// 1086-1110 @ feb46ee808abee961e9321277b70b55697d3f8ad; :1081-1105 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so full-width, which makes
// U+3000 of a preserved space, leaves it U+0020.
func TestCollectInlines_SpaceOfAPreservedNewlineIsNotTransformed(t *testing.T) {
	const source, want = "a b\nc", "\uff41\u3000\uff42 \uff43"
	preFullWidth := []string{"white-space", "pre", "text-transform", "full-width"}

	t.Run("combined text", func(t *testing.T) {
		span := combinedTextTree([]string{"writing-mode", "vertical-rl"},
			append([]string{"text-combine-upright", "all"}, preFullWidth...), makeTextNode(source))
		if got := CollectInlines(span.Children()[0]).TextContent; got != want {
			t.Errorf("text content = %+q, want %+q", got, want)
		}
	})

	t.Run("ruby column", func(t *testing.T) {
		ruby := makeNode("ruby", makeTextNode(source))
		div := makeNode("div", ruby)
		styles := styleMap{
			div:  makeStyle("display", "block"),
			ruby: makeStyle(append([]string{"display", "ruby"}, preFullWidth...)...),
		}
		data := collectForNodes(t, div, styles)
		if got := strings.Join(textItemContents(data), ""); got != want {
			t.Errorf("text items = %+q, want %+q", got, want)
		}
		if got := countControlItems(data); got != 0 {
			t.Errorf("%d control items, want none: the newline is no forced break", got)
		}
	})
}

// Layout measures the transformed text: a capitalized line is as wide as
// the same line written with capitals.
func TestLineBreaker_MeasuresCapitalizedText(t *testing.T) {
	capitalized := singleItemWidth(t, "iii iii", "text-transform", "capitalize")
	written := singleItemWidth(t, "Iii Iii")
	plain := singleItemWidth(t, "iii iii")
	if capitalized != written {
		t.Errorf("width of capitalized \"iii iii\" = %v, want %v, that of \"Iii Iii\"", capitalized, written)
	}
	if written == plain {
		t.Fatalf("\"Iii Iii\" and \"iii iii\" are both %v wide: the test shows nothing", plain)
	}
}

// collectInView collects div's inline items in a tree whose view is view.
func collectInView(div *html.Node, style *css.Style, view *LayoutView) {
	tree := buildTestTree(div, map[*html.Node]*css.Style{div: style})
	tree.layoutView = view
	CollectInlines(tree)
}

// wantTransformResult checks that view holds a result for text with text's
// length and the entries want.
func wantTransformResult(t *testing.T, view *LayoutView, text *html.Node, want ...wtf.TextOffsetMapEntry) {
	t.Helper()
	got := view.GetVariableLengthTransformResult(text)
	if got == nil {
		t.Fatal("no result is registered for a text whose transform changes its length")
	}
	if got.OriginalLength != len(text.Text) {
		t.Errorf("OriginalLength = %d, want %d", got.OriginalLength, len(text.Text))
	}
	if !slices.Equal(got.OffsetMap.Entries(), want) {
		t.Errorf("entries = %v, want %v", got.OffsetMap.Entries(), want)
	}
}

// A transform that changes the length of a text registers its offset map
// with the view, and one that does not removes it
// (LayoutText::SetVariableLengthTransformResult and
// ClearHasVariableLengthTransform, core/layout/layout_text.cc:941-966 @
// feb46ee808abee961e9321277b70b55697d3f8ad;
// LayoutView::RegisterVariableLengthTransformResult, core/layout/
// layout_view.cc:381-400, same SHA; :385-399 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Lengths are in bytes of UTF-8.
func TestVariableLengthTransformResult_RegisteredAtCollection(t *testing.T) {
	text := makeTextNode("aﬁb")
	div := makeNode("div", text)
	view := &LayoutView{}

	collectInView(div, makeStyle("display", "block", "text-transform", "uppercase"), view)
	wantTransformResult(t, view, text, wtf.TextOffsetMapEntry{Source: 4, Target: 3})

	// The same view lays the text out again, now with a transform that
	// keeps its length: the earlier entry must not be read for it.
	collectInView(div, makeStyle("display", "block", "text-transform", "lowercase"), view)
	if got := view.GetVariableLengthTransformResult(text); got != nil {
		t.Errorf("a result is still registered after a transform that keeps the length: %+v", got)
	}
}

// DOM offsets index html.Node.Text, in which the tokenizer has collapsed
// white space, so the registered map is that of Text where white space
// collapses, not of the RawText the items are collected from.
func TestVariableLengthTransformResult_MapsOffsetsOfNodeText(t *testing.T) {
	text := &html.Node{Type: html.TextNode, Text: "a ﬁ", RawText: "a  ﬁ"}
	div := makeNode("div", text)
	view := &LayoutView{}
	collectInView(div, makeStyle("display", "block", "text-transform", "uppercase"), view)
	wantTransformResult(t, view, text, wtf.TextOffsetMapEntry{Source: 5, Target: 4})
}

// A masked text registers the map from its own offsets to those of the marks,
// through the change of length of its transform: a caret or selection in
// "a\ufb01b" is before the first, second or last of the marks of "AFIB".
func TestVariableLengthTransformResult_MaskedAfterTransform(t *testing.T) {
	text := makeTextNode("aﬁb")
	div := makeNode("div", text)
	view := &LayoutView{}
	style := makeStyle("display", "block", "text-transform", "uppercase", "-webkit-text-security", "disc")
	collectInView(div, style, view)
	got := view.GetVariableLengthTransformResult(text)
	if got == nil {
		t.Fatal("no result is registered for a masked text")
	}
	mark := len("•")
	for _, offsets := range [][2]int{{0, 0}, {1, mark}, {4, 3 * mark}, {5, 4 * mark}} {
		if mapped := got.OffsetMap.MapOffset(offsets[0]); mapped != offsets[1] {
			t.Errorf("offset %d is at %d of the marks, want %d", offsets[0], mapped, offsets[1])
		}
	}
}

// The registry is safe without a view and before anything is registered.
func TestVariableLengthTransformResult_NilViewAndEmptyRegistry(t *testing.T) {
	text := makeTextNode("aﬁb")
	var none *LayoutView
	none.RegisterVariableLengthTransformResult(text, VariableLengthTransformResult{OriginalLength: 5})
	none.UnregisterVariableLengthTransformResult(text)
	if got := none.GetVariableLengthTransformResult(text); got != nil {
		t.Errorf("nil view: got %+v, want nil", got)
	}
	view := &LayoutView{}
	view.UnregisterVariableLengthTransformResult(text)
	if got := view.GetVariableLengthTransformResult(text); got != nil {
		t.Errorf("empty registry: got %+v, want nil", got)
	}
	view.RegisterVariableLengthTransformResult(text, VariableLengthTransformResult{OriginalLength: 5})
	if got := view.GetVariableLengthTransformResult(text); got == nil || got.OriginalLength != 5 {
		t.Errorf("after Register: got %+v, want OriginalLength 5", got)
	}
	view.UnregisterVariableLengthTransformResult(text)
	if got := view.GetVariableLengthTransformResult(text); got != nil {
		t.Errorf("after Unregister: got %+v, want nil", got)
	}

	// A tree without a view collects as before.
	div := makeNode("div", text)
	styles := map[*html.Node]*css.Style{div: makeStyle("display", "block", "text-transform", "uppercase")}
	if got := transformedTextItems(t, div, styles); got != "AFIB" {
		t.Errorf("text without a view = %q, want %q", got, "AFIB")
	}
}
