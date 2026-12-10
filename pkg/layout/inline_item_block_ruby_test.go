package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/html"
	"testing"
)

// TestCollectInlines_BlockRubyEmitsRubyColumn is the regression guard for
// the W1.2 block-ruby integration: when a `display: block ruby` element
// is laid out, its principal box is rewritten to `display: block` and a
// single anonymous inline `display: ruby` child holds the actual ruby
// content. The inline-item collection must descend into that anonymous
// child and emit InlineItemOpenRubyColumn / InlineItemCloseRubyColumn
// just as it would for a real `<ruby>` element — otherwise the line
// breaker never invokes handleRuby and the ruby base + annotation render
// as unstyled inline text.
//
// Mirrors Blink's LayoutRubyAsBlock + InlineItemsBuilder pipeline
// (`core/layout/layout_ruby_as_block.cc`,
// `core/layout/inline/inline_items_builder.cc:1550-1595`) at SHA
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func TestCollectInlines_BlockRubyEmitsRubyColumn(t *testing.T) {
	// DOM: <ruby style="display: block ruby">べ<rt>る</rt></ruby>
	be := &html.Node{Type: html.TextNode, Text: "べ"}
	ru := &html.Node{Type: html.TextNode, Text: "る"}
	rt := makeNode("rt", ru)
	ruby := makeNode("ruby", be, rt)

	styles := map[*html.Node]*css.Style{
		ruby: makeStyle("display", "block ruby"),
		be:   makeStyle("display", "inline"),
		rt:   makeStyle("display", "ruby-text"),
		ru:   makeStyle("display", "inline"),
	}

	tree := buildTestTree(ruby, styles)

	// After box-fixup the principal box display has been rewritten to
	// `block` and a single anonymous inline `display:ruby` child wraps
	// the original children.
	if got := tree.Style().GetDisplay(); got != css.DisplayBlock {
		t.Fatalf("principal display: got %q, want %q (wrapBlockRubyAsTwoBox should have rewritten)", got, css.DisplayBlock)
	}
	if len(tree.Children()) != 1 {
		t.Fatalf("principal children: got %d, want 1 (anon inline-ruby wrapper)", len(tree.Children()))
	}
	anon := tree.Children()[0]
	if !anon.IsAnonymous() {
		t.Fatalf("first child should be anonymous wrapper")
	}
	if got := anon.Style().GetDisplay(); got != css.DisplayRuby {
		t.Fatalf("anon child display: got %q, want %q", got, css.DisplayRuby)
	}

	// Collect inline items as the IFC would. The collection must descend
	// into the anonymous ruby wrapper and emit the ruby-column items.
	data := CollectInlines(tree)
	foundOpen, foundClose := 0, 0
	for _, item := range data.Items {
		switch item.Type {
		case InlineItemOpenRubyColumn:
			foundOpen++
		case InlineItemCloseRubyColumn:
			foundClose++
		}
	}
	if foundOpen == 0 || foundClose == 0 {
		t.Errorf("expected at least one OpenRubyColumn/CloseRubyColumn pair, got open=%d close=%d", foundOpen, foundClose)
		t.Log("items emitted:")
		for i, item := range data.Items {
			t.Logf("  [%d] type=%v", i, item.Type)
		}
	}
}

// TestCollectInlines_RubyCloseTagFollowsLastColumn: a ruby's own CloseTag
// comes after its last column closes, so it is an item of the line the ruby
// is on and not of a column: the ruby's inline box closes there, and what
// follows the ruby is outside it. A trailing column that `</rt>` reopened
// and nothing filled is removed first. Mirrors
// blink::InlineItemsBuilderTemplate::ExitInline (core/layout/inline/
// inline_items_builder.cc:1653-1671 the column, :1711 the kCloseTag @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCollectInlines_RubyCloseTagFollowsLastColumn(t *testing.T) {
	for _, withAnnotation := range []bool{true, false} {
		a := &html.Node{Type: html.TextNode, Text: "a"}
		b := &html.Node{Type: html.TextNode, Text: "b"}
		rt := makeNode("rt", b)
		ruby := makeNode("ruby", a)
		styles := map[*html.Node]*css.Style{
			a: makeStyle("display", "inline"),
		}
		if withAnnotation {
			ruby = makeNode("ruby", a, rt)
			styles[rt] = makeStyle("display", "ruby-text")
			styles[b] = makeStyle("display", "inline")
		}
		styles[ruby] = makeStyle("display", "ruby")
		div := makeNode("div", ruby)
		styles[div] = makeStyle("display", "block")

		data := CollectInlines(buildTestTree(div, styles))
		openColumns, rubyClose := 0, -1
		for i, item := range data.Items {
			switch item.Type {
			case InlineItemOpenRubyColumn:
				openColumns++
			case InlineItemCloseRubyColumn:
				openColumns--
			case InlineItemCloseTag:
				if item.Node == ruby {
					rubyClose = i
					if openColumns != 0 {
						t.Errorf("annotation=%v: the ruby's CloseTag is item %d, inside a ruby column", withAnnotation, i)
					}
				}
			}
		}
		if rubyClose != len(data.Items)-1 {
			t.Errorf("annotation=%v: the ruby's CloseTag is item %d of %d, want the last", withAnnotation, rubyClose, len(data.Items))
		}
	}
}

// TestAdvanceOpenInlineStack: the inline boxes open after a run of items.
// A close tag closes its own box, by node, and any box still open inside
// it: the items of a ruby can leave an open tag without its close tag (see
// InlineLayoutStateStack.OnCloseTagOf), and that box must not stay open
// past its parent.
func TestAdvanceOpenInlineStack(t *testing.T) {
	a, b, c := makeNode("span"), makeNode("span"), makeNode("span")
	tag := func(typ InlineItemType, n *html.Node) *InlineItem { return &InlineItem{Type: typ, Node: n} }
	openA, openB, openC := tag(InlineItemOpenTag, a), tag(InlineItemOpenTag, b), tag(InlineItemOpenTag, c)
	closeA, closeB := tag(InlineItemCloseTag, a), tag(InlineItemCloseTag, b)
	for _, tc := range []struct {
		name        string
		open, items []*InlineItem
		want        []*InlineItem
	}{
		{"open tags nest", nil, []*InlineItem{openA, openB}, []*InlineItem{openA, openB}},
		{"a close tag closes the innermost box", nil, []*InlineItem{openA, openB, closeB}, []*InlineItem{openA}},
		{"continues from the boxes already open", []*InlineItem{openA}, []*InlineItem{openB, closeB, closeA, openC}, []*InlineItem{openC}},
		{"a close tag closes the boxes left open inside its box", nil, []*InlineItem{openA, openB, closeA}, nil},
		{"a close tag with no open box is ignored", []*InlineItem{openA}, []*InlineItem{closeB}, []*InlineItem{openA}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := advanceOpenInlineStack(tc.open, tc.items)
			if len(got) != len(tc.want) {
				t.Fatalf("got %d open boxes, want %d", len(got), len(tc.want))
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("open box %d: got %p, want %p", i, got[i], tc.want[i])
				}
			}
		})
	}
}
