package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// TestForcedBreakKeepsBidiContext checks that a bidi override still applies
// to the text after a forced break. A forced break is a paragraph separator
// (UAX#9 P1), which ends every embedding, so the builder closes the open bidi
// contexts before the break and reopens them after it
// (InlineItemsBuilder::AppendForcedBreak, core/layout/inline/
// inline_items_builder.cc:1180-1216 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// https://drafts.csswg.org/css-writing-modes-3/#bidi-embedding-breaks).
//
// Every text item in an RTL override resolves to an odd level. Without the
// reopened context, "bar" after the break is plain LTR text at level 2.
func TestForcedBreakKeepsBidiContext(t *testing.T) {
	override := []string{"unicode-bidi", "bidi-override", "direction", "rtl"}
	tests := []struct {
		name  string
		build func() (root *html.Node, styles map[*html.Node]*css.Style)
	}{
		{"block override, <br>", func() (*html.Node, map[*html.Node]*css.Style) {
			styles := map[*html.Node]*css.Style{}
			div := makeNode("div", brLines(styles)...)
			styles[div] = makeStyle(append([]string{"display", "block"}, override...)...)
			return div, styles
		}},
		{"inline override, <br>", func() (*html.Node, map[*html.Node]*css.Style) {
			styles := map[*html.Node]*css.Style{}
			span := makeNode("span", brLines(styles)...)
			div := makeNode("div", span)
			styles[span] = makeStyle(append([]string{"display", "inline"}, override...)...)
			styles[div] = makeStyle("display", "block", "direction", "rtl")
			return div, styles
		}},
		{"block override, preserved newline", func() (*html.Node, map[*html.Node]*css.Style) {
			text := makeTextNode("x\nbar")
			div := makeNode("div", text)
			return div, map[*html.Node]*css.Style{
				div:  makeStyle(append([]string{"display", "block", "white-space", "pre"}, override...)...),
				text: makeStyle("display", "inline", "white-space", "pre"),
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root, styles := tt.build()
			tree := buildTestTree(root, styles)
			bla := &BlockLayoutAlgorithm{node: tree, style: tree.Style()}
			data, _, _ := bla.collectInlineItems(WritingDirectionMode{Dir: DirectionRTL})
			var checked string
			for _, item := range data.Items {
				if item.Type != InlineItemText || item.EndOffset == item.StartOffset {
					continue
				}
				s := data.TextContent[item.StartOffset:item.EndOffset]
				checked += s
				if item.BidiLevel%2 == 0 {
					t.Errorf("text %q has bidi level %d, want an odd (RTL override) level", s, item.BidiLevel)
				}
			}
			if checked != "xbar" {
				t.Errorf("checked text %q, want \"xbar\"", checked)
			}
		})
	}
}

// brLines returns the nodes of "x<br>bar" and adds their inline styles.
func brLines(styles map[*html.Node]*css.Style) []*html.Node {
	nodes := []*html.Node{makeTextNode("x"), makeNode("br"), makeTextNode("bar")}
	for _, n := range nodes {
		styles[n] = makeStyle("display", "inline")
	}
	return nodes
}

// TestBidiControlsMatchBlinkEnterInline checks the contexts an inline box
// opens against Blink's EnterInline table (core/layout/inline/
// inline_items_builder.cc:1546-1585 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestBidiControlsMatchBlinkEnterInline(t *testing.T) {
	tests := []struct {
		bidi, dir string
		want      string // enter then exit control of each context, outermost first
	}{
		{"embed", "rtl", "\u202B\u202C"},
		{"isolate", "ltr", "\u2066\u2069"},
		{"bidi-override", "rtl", "\u202E\u202C"},
		{"isolate-override", "rtl", "\u2068\u2069\u202E\u202C"},
		{"isolate-override", "ltr", "\u2068\u2069\u202D\u202C"},
		{"plaintext", "rtl", "\u2068\u2069"},
		{"normal", "rtl", ""},
	}
	for _, tt := range tests {
		var got string
		for _, c := range bidiControls(makeStyle("unicode-bidi", tt.bidi, "direction", tt.dir)) {
			got += string(c.enter) + string(c.exit)
		}
		if got != tt.want {
			t.Errorf("%s %s: controls %+q, want %+q", tt.bidi, tt.dir, got, tt.want)
		}
	}
}
