package layout

import (
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/text"
)

// Text under text-orientation: mixed is one item for each run of upright or
// rotated characters (InlineNode::SegmentFontOrientation,
// core/layout/inline/inline_node.cc:1289-1329 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The font stays that of mixed.
func TestCollectTextNode_SegmentsFontOrientation(t *testing.T) {
	for _, tc := range []struct{ writingMode, orientation, want string }{
		{"vertical-rl", "mixed", "ab |あい:upright| c"},
		{"vertical-lr", "", "ab |あい:upright| c"},
		{"vertical-rl", "upright", "ab あい c:upright"},
		{"vertical-rl", "sideways", "ab あい c:sideways"},
		{"sideways-rl", "mixed", "ab あい c"},
		{"horizontal-tb", "mixed", "ab あい c"},
	} {
		parent := css.NewStyle()
		parent.Set("font-family", "serif")
		parent.Set("font-size", "20px")
		parent.Set("writing-mode", tc.writingMode)
		if tc.orientation != "" {
			parent.Set("text-orientation", tc.orientation)
		}
		parent.UpdateFont(text.NewCSSFontSelector(text.DefaultFontConfig()))

		data := &InlineItemsData{}
		var b strings.Builder
		collectTextNode(&html.Node{Type: html.TextNode, Text: "ab あい c"}, parent, data, &b, nil)
		var got []string
		for _, item := range data.Items {
			run := b.String()[item.StartOffset:item.EndOffset]
			if to, _ := item.Style.Get("text-orientation"); to != "" && to != "mixed" {
				run += ":" + to
			}
			if item.Style.ChWidth != parent.ChWidth {
				t.Errorf("%s %s: the font changed", tc.writingMode, tc.orientation)
			}
			got = append(got, run)
		}
		if joined := strings.Join(got, "|"); joined != tc.want {
			t.Errorf("%s %s: got %q, want %q", tc.writingMode, tc.orientation, joined, tc.want)
		}
	}
}

// Characters of different orientation are never shaped together, though
// their font is the same.
func TestCanMergeShapingContext_Orientation(t *testing.T) {
	mixed := css.NewStyle()
	upright := mixed.Clone()
	upright.Set("text-orientation", "upright")
	if canMergeShapingContext(&InlineItem{Style: mixed}, &InlineItem{Style: upright}) {
		t.Error("a rotated and an upright run merged")
	}
}
