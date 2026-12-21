package svg

import "testing"

// Every Blink reference in this file is under core/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// anchoredText is a <text x="100"> with the declarations style, holding "A"
// and then nodes.
func anchoredText(style string, nodes ...SVGChildNode) *fakeAdapter {
	return fakeTextElement(map[string]string{"x": "100", "style": style}, append([]SVGChildNode{fakeText("A")}, nodes...)...)
}

// text-anchor moves each anchored chunk so that its start, middle or end is
// at the chunk's x (SvgTextLayoutAlgorithm::ApplyAnchoring,
// layout/svg/svg_text_layout_algorithm.cc:499-602): with an advance of 10
// for each character, "AB" at x=100 spans 100 to 120.
func TestSVGText_TextAnchor(t *testing.T) {
	for _, tt := range []struct {
		style string
		a, b  float64
	}{
		{"", 100, 110},
		{"text-anchor:start", 100, 110},
		{"text-anchor:middle", 90, 100},
		{"text-anchor:end", 80, 90},
		// The direction of the chunk's first character swaps the ends
		// (:572-580).
		{"text-anchor:start;direction:rtl", 80, 90},
		{"text-anchor:middle;direction:rtl", 90, 100},
		{"text-anchor:end;direction:rtl", 100, 110},
	} {
		t.Run(tt.style, func(t *testing.T) {
			layoutFakeText(t, anchoredText(tt.style, fakeTSpan(nil, fakeText("B"))),
				wantFragment{"A", tt.a, 0}, wantFragment{"B", tt.b, 0})
		})
	}
}

// A character with an x starts an anchored chunk, which is anchored on its
// own with the text-anchor of the element its first character is in
// (:508-514, :570).
func TestSVGText_TextAnchorOfEachChunk(t *testing.T) {
	second := fakeTSpan(map[string]string{"x": "200", "style": "text-anchor:end"}, fakeText("CD"))
	layoutFakeText(t, anchoredText("text-anchor:middle", fakeText("B"), second),
		wantFragment{"A", 90, 0}, wantFragment{"B", 100, 0}, wantFragment{"CD", 180, 0})
}

// A chunk spans from the least start to the greatest end of its characters
// (:536-553), the gap of a dx included: "A" at 100 and "B" at 120 span 100
// to 130, and the middle of that goes to the "A"'s x.
func TestSVGText_TextAnchorSpansDx(t *testing.T) {
	layoutFakeText(t, anchoredText("text-anchor:middle", fakeTSpan(map[string]string{"dx": "10"}, fakeText("B"))),
		wantFragment{"A", 85, 0}, wantFragment{"B", 105, 0})
}

// The object bounding box is the union of the anchored fragments
// (LayoutSVGText::ObjectBoundingBox, layout/svg/layout_svg_text.cc:285-310).
func TestSVGText_TextAnchorMovesObjectBoundingBox(t *testing.T) {
	svgText := layoutFakeText(t, anchoredText("text-anchor:end"), wantFragment{"A", 90, 0})
	if got := svgText.ObjectBoundingBox(); got.X() != 90 || got.Width() != 10 {
		t.Errorf("ObjectBoundingBox = %+v, want x 90 and width 10", got)
	}
}
