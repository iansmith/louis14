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
	capitalize := func(decls ...string) *css.Style {
		return makeStyle(append([]string{"text-transform", "capitalize"}, decls...)...)
	}
	// box makes an element of display with the capitalize style and records
	// that style.
	box := func(styles map[*html.Node]*css.Style, display string, style *css.Style, children ...*html.Node) *html.Node {
		style.Set("display", display)
		n := makeNode("span", children...)
		styles[n] = style
		return n
	}
	abspos := func() *css.Style { return capitalize("position", "absolute") }
	float := func() *css.Style { return capitalize("float", "left") }
	for _, tc := range []struct {
		name  string
		build func(styles map[*html.Node]*css.Style) []*html.Node
		want  string
	}{
		{"a letter in an inline box before", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("fo"), box(s, "inline", capitalize(), makeTextNode("o")), makeTextNode(" bar")}
		}, "Fo|o| Bar"},
		{"a letter before an inline box", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{box(s, "inline", capitalize(), makeTextNode("fo")), makeTextNode("o")}
		}, "Fo|o"},
		{"a digit before", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("1"), box(s, "inline", capitalize(), makeTextNode("a"))}
		}, "1|A"},
		{"an empty inline box between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("a"), box(s, "inline", capitalize()), makeTextNode("b")}
		}, "A|b"},
		{"an empty out-of-flow positioned box between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("p"), box(s, "block", abspos()), makeTextNode("ass")}
		}, "P|ass"},
		// The walk enters a box from its end, so the text of an
		// out-of-flow positioned box, a float or an atomic inline is the
		// text before what follows the box.
		{"an out-of-flow positioned box with a letter between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("1"), box(s, "block", abspos(), makeTextNode("x")), makeTextNode("a")}
		}, "1|a"},
		{"an empty float between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("a"), box(s, "block", float()), makeTextNode("b")}
		}, "A|B"},
		{"a float with a letter between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("1"), box(s, "block", float(), makeTextNode("x")), makeTextNode("b")}
		}, "1|b"},
		{"an empty atomic inline between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("a"), box(s, "inline-block", capitalize("width", "10px", "height", "10px")), makeTextNode("b")}
		}, "A|B"},
		{"an atomic inline with a letter between", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{makeTextNode("1"), box(s, "inline-block", capitalize(), makeTextNode("x")), makeTextNode("b")}
		}, "1|b"},
		// The transformed text counts: full-width makes HALFWIDTH KATAKANA
		// VOICED SOUND MARK (a letter) the combining mark U+3099 (not one).
		{"the previous text as it was transformed", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{box(s, "inline", makeStyle("text-transform", "full-width"), makeTextNode("\uff76\uff9e")), makeTextNode("a")}
		}, "\u30ab\u3099|A"},
		{"the previous text when it is not transformed", func(s map[*html.Node]*css.Style) []*html.Node {
			return []*html.Node{box(s, "inline", makeStyle("text-transform", "none"), makeTextNode("\uff76\uff9e")), makeTextNode("a")}
		}, "\uff76\uff9e|a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			styles := map[*html.Node]*css.Style{}
			div := makeNode("div", tc.build(styles)...)
			styles[div] = capitalize("display", "block")
			if got := transformedTextItems(t, div, styles); got != tc.want {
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
