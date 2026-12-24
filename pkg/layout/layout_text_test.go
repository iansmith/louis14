package layout

import (
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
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
			return []*html.Node{makeTextNode("p"), styledBox(s, "block", capitalizeAbspos()), makeTextNode("ass")}
		}, "P|ass"},
		// The walk enters a box from its end, so the text of an
		// out-of-flow positioned box, a float or an atomic inline is the
		// text before what follows the box.
		{"an out-of-flow positioned box with a letter between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("1"), styledBox(s, "block", capitalizeAbspos(), makeTextNode("x")), makeTextNode("a")}
		}, "1|a"},
		{"an empty float between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("a"), styledBox(s, "block", capitalizeFloat()), makeTextNode("b")}
		}, "A|B"},
		{"a float with a letter between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("1"), styledBox(s, "block", capitalizeFloat(), makeTextNode("x")), makeTextNode("b")}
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
// core/layout/layout_block.cc:121-172).
func TestCollectInlines_CapitalizeStartsAtAnAnonymousBlock(t *testing.T) {
	type styleMap = map[*html.Node]*css.Style
	// block is a block-level box holding the text "abc".
	block := func(s styleMap) *html.Node { return styledBox(s, "block", capitalizeStyle(), makeTextNode("abc")) }
	for _, tc := range []struct {
		name    string
		display string
		// build returns the children of the container and the text whose
		// inline formatting context is collected.
		build func(s styleMap) ([]*html.Node, *html.Node)
		want  string
	}{
		{"a text after a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{block(s), def}, def
		}, "Def"},
		{"an inline box after a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{block(s), styledBox(s, "inline", capitalizeStyle(), def)}, def
		}, "Def"},
		{"a block after a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{makeTextNode("abc"), styledBox(s, "block", capitalizeStyle(), def)}, def
		}, "Def"},
		{"an out-of-flow positioned box between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{block(s), styledBox(s, "block", capitalizeAbspos()), def}, def
		}, "Def"},
		// The float just before the run is in the anonymous block, so its
		// text is the text before the run's.
		{"a float with a letter between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{block(s), styledBox(s, "block", capitalizeFloat(), makeTextNode("x")), def}, def
		}, "def"},
		// Only the one box just before the run is: the float before it
		// stays outside the anonymous block.
		{"a float with a letter, then an out-of-flow positioned box, between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{block(s), styledBox(s, "block", capitalizeFloat(), makeTextNode("x")), styledBox(s, "block", capitalizeAbspos()), def}, def
		}, "Def"},
		{"the text of an out-of-flow positioned box after a float with a letter, before a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			y := makeTextNode("y")
			return []*html.Node{block(s), styledBox(s, "block", capitalizeFloat(), makeTextNode("x")), styledBox(s, "block", capitalizeAbspos(), y), makeTextNode("def")}, y
		}, "Y"},
		{"the text of an out-of-flow positioned box between a block and a text", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{block(s), styledBox(s, "block", capitalizeAbspos(), x), makeTextNode("def")}, x
		}, "X"},
		// No run follows the box, so no anonymous block holds it: the walk
		// passes it and finds the text of the block before.
		{"the text of an out-of-flow positioned box between two blocks", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			x := makeTextNode("x")
			return []*html.Node{block(s), styledBox(s, "block", capitalizeAbspos(), x), block(s)}, x
		}, "x"},
		// At the start of the parent every box before the run is in the
		// anonymous block.
		{"a float with a letter, then an out-of-flow positioned box, before a text and a block", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			def := makeTextNode("def")
			return []*html.Node{styledBox(s, "block", capitalizeFloat(), makeTextNode("x")), styledBox(s, "block", capitalizeAbspos()), def, block(s)}, def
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
			return []*html.Node{makeTextNode("fo"), styledBox(s, "block", capitalizeAbspos()), o}, o
		}, "O"},
		// A text has the style of the box it is in, and is no float or
		// out-of-flow positioned box for that.
		{"a text after an item of an out-of-flow positioned flex container", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			bar := makeTextNode("bar")
			return []*html.Node{styledBox(s, "flex", capitalizeAbspos(), block(s), bar)}, bar
		}, "Bar"},
		{"a text after an item of a floated grid container", "block", func(s styleMap) ([]*html.Node, *html.Node) {
			bar := makeTextNode("bar")
			return []*html.Node{styledBox(s, "grid", capitalizeFloat(), block(s), bar)}, bar
		}, "Bar"},
	} {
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
