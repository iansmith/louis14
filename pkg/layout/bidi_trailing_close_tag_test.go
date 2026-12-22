package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// TestTrailingCloseTagBidiLevel checks that a close tag at the very end of
// the text content has the bidi level of the content it closes, like any
// other close tag: with the paragraph's level its inline box is not split
// where the line is reordered. Blink gives items without length that follow
// a run the run's level (InlineItem::SetBidiLevel,
// core/layout/inline/inline_item.cc:238-251 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, the same lines @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159).
//
// The collapsible space that ends a block is removed from the text content,
// so a close tag before it is at the end too.
func TestTrailingCloseTagBidiLevel(t *testing.T) {
	const rlo, lro = "\u202E", "\u202D"
	for _, tt := range []struct {
		name, text, after string
		level             int
	}{
		{"override", "d" + rlo + "e", "", 1},
		{"override, block-ending space", "d" + rlo + "e", " ", 1},
		{"nested overrides", "d" + rlo + "e" + lro + "f", "", 2},
		{"nested overrides, block-ending space", "d" + rlo + "e" + lro + "f", " ", 2},
		{"no override", "def", " ", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			// <div><span><b>text</b></span>after</div>
			b := makeNode("b", makeTextNode(tt.text))
			span := makeNode("span", b)
			div := makeNode("div", span, makeTextNode(tt.after))
			inline := makeStyle("display", "inline")
			tree := buildTestTree(div, map[*html.Node]*css.Style{
				div: makeStyle("display", "block"), span: inline, b: inline,
			})
			bla := &BlockLayoutAlgorithm{node: tree, style: tree.Style()}
			data, _, _ := bla.collectInlineItems(WritingDirectionMode{})
			closeTags := 0
			for _, item := range data.Items {
				if item.Type != InlineItemCloseTag {
					continue
				}
				closeTags++
				if item.StartOffset != len(data.TextContent) {
					t.Errorf("close tag at %d, want it at the end of the text %q", item.StartOffset, data.TextContent)
				}
				if item.BidiLevel != tt.level {
					t.Errorf("close tag %d has bidi level %d, want %d", closeTags, item.BidiLevel, tt.level)
				}
			}
			if closeTags != 2 {
				t.Errorf("%d close tags, want 2", closeTags)
			}
		})
	}
}
