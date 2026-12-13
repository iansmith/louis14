package layout

import (
	"fmt"
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// combinedTextTree builds <div><span>…children…</span></div> where the div
// has divProps and the span, an inline, spanProps on top of them: text takes
// its parent's style, so every text child of the span has the span's.
func combinedTextTree(divProps, spanProps []string, children ...*html.Node) (span *LayoutInputNode) {
	spanNode := makeNode("span", children...)
	div := makeNode("div", spanNode)
	inlineProps := append(append([]string{"display", "inline"}, divProps...), spanProps...)
	styles := map[*html.Node]*css.Style{
		div:      makeStyle(append([]string{"display", "block"}, divProps...)...),
		spanNode: makeStyle(inlineProps...),
	}
	for _, c := range children {
		if c.Type == html.ElementNode {
			styles[c] = makeStyle(inlineProps...)
		}
	}
	return buildTestTree(div, styles).Children()[0]
}

// isTextCombineBox reports whether n is the anonymous inline-block that holds
// combined text.
func isTextCombineBox(n *LayoutInputNode) bool {
	return n.IsAnonymous() && !n.IsText() && n.Style().GetDisplay() == css.DisplayInlineBlock
}

// TestCombinedTextGetsAnonymousInlineBlock: text-combine-upright: all text
// in a vertical line is put in an anonymous inline-block set horizontally,
// one em high and as wide as its font is high, and takes that box's style:
// the line places one atomic inline and never sees the characters. Mirrors
// LayoutTextCombine::CreateAnonymous (core/layout/layout_text_combine.cc:
// 31-44) and StyleAdjuster::AdjustStyleForTextCombine (core/css/resolver/
// style_adjuster.cc:423-466 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCombinedTextGetsAnonymousInlineBlock(t *testing.T) {
	vertical := []string{"writing-mode", "vertical-rl", "font-size", "20px", "letter-spacing", "3px"}
	span := combinedTextTree(vertical, []string{"text-combine-upright", "all"}, makeTextNode("1 2"))

	if len(span.Children()) != 1 {
		t.Fatalf("span: got %d children, want the one box of its combined text", len(span.Children()))
	}
	box := span.Children()[0]
	if !isTextCombineBox(box) {
		t.Fatalf("span's child: anonymous=%v text=%v, want the anonymous inline-block of the combined text",
			box.IsAnonymous(), box.IsText())
	}
	style := box.Style()
	width, _ := style.Get("width")
	if size, ok := css.ParseLength(width); !ok || size <= 0 {
		t.Errorf("box width = %q, want the font's height", width)
	}
	for prop, want := range map[string]string{
		"display":              "inline-block",
		"writing-mode":         "horizontal-tb",
		"height":               "20px",
		"min-height":           "20px",
		"max-height":           "20px",
		"line-height":          "20px",
		"min-width":            width,
		"max-width":            width,
		"text-combine-upright": "none",
		"text-align":           "center",
		"vertical-align":       "middle",
		"letter-spacing":       "0px",
		"font-size":            "20px",
	} {
		if got, _ := style.Get(prop); got != want {
			t.Errorf("box %s = %q, want %q", prop, got, want)
		}
	}
	if len(box.Children()) != 1 || !box.Children()[0].IsText() || box.Children()[0].Style() != style {
		t.Errorf("the box must hold the text, with the box's style")
	}
}

// TestCombinedTextRuns: which text a text-combine box holds. Mirrors
// LayoutObject::AddChild (core/layout/layout_object.cc:722-751) and
// LayoutTextCombine::ShouldBeParentOf (core/layout/layout_text_combine.h:
// 137-149 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCombinedTextRuns(t *testing.T) {
	combine := []string{"text-combine-upright", "all"}
	for _, tc := range []struct {
		name      string
		divProps  []string
		spanProps []string
		children  []*html.Node
		// want describes the span's children: "combine(n)" for a box of n
		// text nodes, "text" for bare text, "inline" for an element.
		want []string
	}{
		{"vertical-lr", []string{"writing-mode", "vertical-lr"}, combine, []*html.Node{makeTextNode("12")}, []string{"combine(1)"}},
		{"consecutive text shares one box", []string{"writing-mode", "vertical-rl"}, combine,
			[]*html.Node{makeTextNode("1"), makeTextNode("2")}, []string{"combine(2)"}},
		{"an element ends the run", []string{"writing-mode", "vertical-rl"}, combine,
			[]*html.Node{makeTextNode("1"), makeNode("b", makeTextNode("2")), makeTextNode("3")}, []string{"combine(1)", "inline", "combine(1)"}},
		{"white space after text joins its box", []string{"writing-mode", "vertical-rl"}, combine,
			[]*html.Node{makeTextNode("1"), makeTextNode(" ")}, []string{"combine(2)"}},
		// A <br> is a LayoutText in Blink: it joins the box, where it is set
		// as a space (inline_items_builder.cc:834-836), and so does a <wbr>
		// (:613-618).
		{"a br joins the run", []string{"writing-mode", "vertical-rl"}, combine,
			[]*html.Node{makeTextNode("1"), makeNode("br"), makeTextNode("2")}, []string{"combine(3)"}},
		{"a wbr joins the run", []string{"writing-mode", "vertical-rl"}, combine,
			[]*html.Node{makeTextNode("1"), makeNode("wbr"), makeTextNode("2")}, []string{"combine(3)"}},
		{"a br starts a run", []string{"writing-mode", "vertical-rl"}, combine,
			[]*html.Node{makeNode("br"), makeTextNode("2")}, []string{"combine(2)"}},
		{"white space alone is not boxed", []string{"writing-mode", "vertical-rl"}, combine,
			[]*html.Node{makeTextNode(" \n")}, []string{"text"}},
		{"horizontal-tb", nil, combine, []*html.Node{makeTextNode("12")}, []string{"text"}},
		{"sideways-rl is a horizontal typographic mode", []string{"writing-mode", "sideways-rl"}, combine,
			[]*html.Node{makeTextNode("12")}, []string{"text"}},
		{"text-combine-upright: none", []string{"writing-mode", "vertical-rl"}, nil,
			[]*html.Node{makeTextNode("12")}, []string{"text"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			span := combinedTextTree(tc.divProps, tc.spanProps, tc.children...)
			var got []string
			for _, c := range span.Children() {
				switch {
				case isTextCombineBox(c):
					got = append(got, fmt.Sprintf("combine(%d)", len(c.Children())))
				case c.IsText():
					got = append(got, "text")
				default:
					got = append(got, "inline")
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("span's children = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestCombinedTextInFlexAndGridContainers: the direct text of a vertical flex
// or grid container is wrapped in an anonymous block item, and its combined
// text is boxed inside that item; the box is not an item itself. In Blink the
// text goes into the anonymous block (LayoutBlock::AddChild, core/layout/
// layout_block.cc:210-227) and the LayoutTextCombine is made as it is added
// there (LayoutObject::AddChild, layout_object.cc:730-751 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCombinedTextInFlexAndGridContainers(t *testing.T) {
	for _, tc := range []struct {
		display string
		items   func(*LayoutInputNode, *css.Style) []*LayoutInputNode
	}{
		{"flex", buildFlexChildren},
		{"grid", buildGridChildren},
	} {
		t.Run(tc.display, func(t *testing.T) {
			item := makeNode("i", makeTextNode("x"))
			container := makeNode("div", makeTextNode("12"), item, makeTextNode("34"))
			props := []string{"writing-mode", "vertical-rl", "text-combine-upright", "all"}
			tree := buildTestTree(container, map[*html.Node]*css.Style{
				container: makeStyle(append([]string{"display", tc.display}, props...)...),
				item:      makeStyle(append([]string{"display", "block"}, props...)...),
			})
			items := tc.items(tree, tree.Style())
			if len(items) != 3 {
				t.Fatalf("got %d items, want 3: the text before the element, the element, the text after it", len(items))
			}
			for _, i := range []int{0, 2} {
				run := items[i]
				if !run.IsAnonymous() || run.Style().GetDisplay() != css.DisplayBlock {
					t.Errorf("item %d: anonymous=%v display=%q, want an anonymous block holding the text",
						i, run.IsAnonymous(), run.Style().GetDisplay())
					continue
				}
				if len(run.Children()) != 1 || !isTextCombineBox(run.Children()[0]) {
					t.Errorf("item %d must hold the one box of its combined text", i)
				}
			}
		})
	}
}
