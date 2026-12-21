package render

import (
	"slices"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/layout/svg"
)

// A selection's offsets are into the text node; a fragment of an SVG text
// is a part of the node's text, with the white space that collapsed away
// left out (SVGTextFragment.NodeOffsets).
func TestSVGTextSelectionSegments(t *testing.T) {
	node := &html.Node{Type: html.TextNode, Text: " ab  cd "}
	// The fragments " ab  cd " is cut into before the "c": "ab " and "cd".
	first := &svg.SVGTextFragment{Text: "ab ", TextNode: node, NodeOffsets: []int{1, 2, 3, 5}}
	second := &svg.SVGTextFragment{Text: "cd", TextNode: node, NodeOffsets: []int{5, 6, 7}}
	seg := func(start, end int, selected bool) svgTextSegment {
		return svgTextSegment{start: start, end: end, selected: selected}
	}
	for _, tc := range []struct {
		name          string
		start, end    int
		first, second []svgTextSegment
	}{
		{"all of the node", 0, 8, []svgTextSegment{seg(0, 3, true)}, []svgTextSegment{seg(0, 2, true)}},
		{"b to c", 2, 6, []svgTextSegment{seg(0, 1, false), seg(1, 3, true)}, []svgTextSegment{seg(0, 1, true), seg(1, 2, false)}},
		{"the middle of a fragment", 2, 3, []svgTextSegment{seg(0, 1, false), seg(1, 2, true), seg(2, 3, false)}, []svgTextSegment{seg(0, 2, false)}},
		{"collapsed space alone", 0, 1, []svgTextSegment{seg(0, 3, false)}, []svgTextSegment{seg(0, 2, false)}},
	} {
		r := &Renderer{selectionRange: &html.Range{StartContainer: node, StartOffset: tc.start, EndContainer: node, EndOffset: tc.end}}
		if got := svgTextSelectionSegments(r, first); !slices.Equal(got, tc.first) {
			t.Errorf("%s: segments of %q = %v, want %v", tc.name, first.Text, got, tc.first)
		}
		if got := svgTextSelectionSegments(r, second); !slices.Equal(got, tc.second) {
			t.Errorf("%s: segments of %q = %v, want %v", tc.name, second.Text, got, tc.second)
		}
	}
	if got := svgTextSelectionSegments(&Renderer{}, first); !slices.Equal(got, []svgTextSegment{seg(0, 3, false)}) {
		t.Errorf("without a selection: segments = %v, want one unselected", got)
	}
}
