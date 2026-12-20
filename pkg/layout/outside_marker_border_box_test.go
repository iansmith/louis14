package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// An outside marker sits outside the list item's border box: its inline
// offset is the marker's (negative) start margin from the border-box edge,
// so the item's own border and padding do not move it. Mirrors
// UnpositionedListMarker::AddToBox adding the marker to the container
// builder at InlineOffset(marker inline size), a border-box offset
// (unpositioned_list_marker.cc:93-97, :124-128 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestOutsideMarkerIsOutsideTheBorderBox(t *testing.T) {
	layoutItem := func(t *testing.T, content bool, itemProps ...string) (marker, line *ChildLink) {
		ol := &html.Node{Type: html.ElementNode, TagName: "ol"}
		li := &html.Node{Type: html.ElementNode, TagName: "li", Parent: ol}
		if content {
			li.Children = []*html.Node{{Type: html.TextNode, Text: "alpha", Parent: li}}
		}
		ol.Children = []*html.Node{li}
		styles := map[*html.Node]*css.Style{
			ol: makeStyle("display", "block", "counter-reset", "list-item 0"),
			li: makeStyle(append([]string{"display", "list-item", "list-style-position", "outside"}, itemProps...)...),
		}
		wdm := WritingDirectionMode{WritingModeHorizontalTB, DirectionLTR}
		space := NewConstraintSpaceBuilder(wdm, wdm, true).
			SetAvailableSize(LogicalSize{InlineSize: 400, BlockSize: 300}).
			SetPercentageResolutionSize(LogicalSize{InlineSize: 400, BlockSize: 300}).
			Build()
		result := NewBlockLayoutAlgorithm(testContext(), buildTestTree(ol, styles), space).Layout()
		liFrag := findFragmentByNode(result.Fragment, li)
		if liFrag == nil {
			t.Fatal("list item fragment not found")
		}
		marker = markerBoxChild(liFrag)
		if marker == nil {
			t.Fatal("list item has no marker box child")
		}
		return marker, firstLineBoxChild(liFrag)
	}
	for _, tc := range []struct {
		name    string
		content bool
	}{
		{"with a line box", true},
		{"without line boxes", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plain, _ := layoutItem(t, tc.content)
			padded, line := layoutItem(t, tc.content,
				"padding-left", "25px", "border-left-width", "5px", "border-left-style", "solid")
			// Child offsets are from the content box here, where the line
			// starts: the border-box edge is 30px before it.
			if tc.content && (line == nil || line.Offset.LeftF64() != 0) {
				t.Fatalf("first line = %+v, want it at the content edge", line)
			}
			if got, want := padded.Offset.LeftF64(), plain.Offset.LeftF64()-30; got != want {
				t.Errorf("marker inline offset = %v with a 5px border and 25px padding, want %v: the offset without them, from the border-box edge", got, want)
			}
		})
	}
}
