package render

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/layout"
)

// TestSidewaysEmphasisMarkScreenX pins where a sideways text fragment's
// emphasis mark buffer lands on screen. Blink paints the text in its
// line-relative frame from the text origin (fragment left, fragment top +
// integer ascent; TextFragmentPainter::Paint, core/paint/
// text_fragment_painter.cc:516-522), offsets the marks' baseline by
// TextPainter::SetEmphasisMark (core/paint/text_painter.cc:510-550: over =
// floor(-ascent - markDescent)), and maps
// line-relative (lx, ly) to physical with LineRelativeRect::
// ComputeRelativeToPhysicalTransform (core/paint/line_relative_rect.cc:
// 19-75): x = -ly + L + O + B clockwise (every vertical writing mode but
// sideways-lr), x = ly + L - O counter-clockwise (sideways-lr), all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. A mark buffer annotH tall whose
// glyph baseline sits markAscent from its top then starts at
// L + B - rel + markAscent - annotH clockwise and at L + rel - markAscent
// counter-clockwise, rel being the mark baseline less the fragment top.
//
// The item's annotation ascent, the negated em-height adjustment for an
// item outside a ruby, lowers the over offset (SetEmphasisMark,
// text_painter.cc:529, from AdjustTextOverUnderOffsetsForEmHeight,
// core/layout/inline/ruby_utils.cc:36-79, same SHA). Liberation Serif
// 16px: fragment at L = 100, width B = 17, adjustment
// floor(14 - 12.203125) = 1; mark ascent 6.09375, descent 1.90625, buffer
// 8 px: rel = floor(1 - 1.90625) = -1.
func TestSidewaysEmphasisMarkScreenX(t *testing.T) {
	g := sidewaysEmphasisGeometry{
		boxLeft: 100, boxWidth: 17, annotation: -1,
		markAscent: 6.09375, markDescent: 1.90625, annotH: 8,
	}
	for _, tc := range []struct {
		name      string
		clockwise bool
		want      float64
	}{
		{"clockwise", true, 100 + 17 + 1 + 6.09375 - 8},
		{"counter-clockwise", false, 100 - 1 - 6.09375},
	} {
		if got := g.screenX(tc.clockwise); got != tc.want {
			t.Errorf("%s: screenX = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestSidewaysEmphasisMarkScreenX_Under: marks on the line-under side.
// TextPainter::SetEmphasisMark offsets their baseline from the text's by
// ceil(descent + annotation descent + mark ascent) (core/paint/
// text_painter.cc:531-532, :544-548 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the fragment is its width B in
// the line's block direction and the annotation descent is the negated
// em-height adjustment of its under edge for an item outside a ruby, so
// the mark baseline is rel = B + ceil(annotation descent + markAscent)
// from the fragment's over edge. Same fragment and mark as
// TestSidewaysEmphasisMarkScreenX, with an under adjustment of 1:
// rel = 17 + ceil(-1 + 6.09375) = 23.
func TestSidewaysEmphasisMarkScreenX_Under(t *testing.T) {
	g := sidewaysEmphasisGeometry{
		boxLeft: 100, boxWidth: 17, under: true, annotation: -1,
		markAscent: 6.09375, markDescent: 1.90625, annotH: 8,
	}
	for _, tc := range []struct {
		name      string
		clockwise bool
		want      float64
	}{
		{"clockwise", true, 100 + 17 - 23 + 6.09375 - 8},
		{"counter-clockwise", false, 100 + 23 - 6.09375},
	} {
		if got := g.screenX(tc.clockwise); got != tc.want {
			t.Errorf("%s: screenX = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestSidewaysEmphasisMarkScreenX_Central: on the central baseline the mark
// buffer is where a ruby annotation of the mark's size is, past the
// fragment's em height on the marks' side (see sidewaysEmphasisGeometry.
// screenX). A 17px fragment at L = 100 has its baseline 8px from its left
// (the line-under side); with an em height of 8.5 over and 7.5 under, an 8px
// buffer starts at 108 + 8.5 over and ends at 108 - 7.5 under.
func TestSidewaysEmphasisMarkScreenX_Central(t *testing.T) {
	g := sidewaysEmphasisGeometry{
		boxLeft: 100, boxWidth: 17, central: true, emHeight: 8.5,
		markAscent: 6.09375, markDescent: 1.90625, annotH: 8,
	}
	if got := g.screenX(true); got != 116.5 {
		t.Errorf("over: screenX = %v, want 116.5", got)
	}
	g.under, g.emHeight = true, 7.5
	if got := g.screenX(true); got != 92.5 {
		t.Errorf("under: screenX = %v, want 92.5", got)
	}
}

// TestSidewaysEmphasisCentralBaseline: drawSidewaysEmphasisMarks paints
// both sideways text and mixed vertical text, which sits on the central
// baseline. The em-height adjustment takes the item's own baseline
// (style->GetFontBaseline(), core/layout/inline/ruby_utils.cc:920-929 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as layout does.
func TestSidewaysEmphasisCentralBaseline(t *testing.T) {
	for _, tc := range []struct {
		decls map[string]string
		want  bool
	}{
		{map[string]string{"writing-mode": "vertical-rl"}, true},
		{map[string]string{"writing-mode": "vertical-lr"}, true},
		{map[string]string{"writing-mode": "vertical-rl", "text-orientation": "sideways"}, false},
		{map[string]string{"writing-mode": "sideways-rl"}, false},
	} {
		s := css.NewStyle()
		for k, v := range tc.decls {
			s.Set(k, v)
		}
		if got := sidewaysEmphasisCentralBaseline(&layout.Box{Style: s}); got != tc.want {
			t.Errorf("%v: central baseline = %v, want %v", tc.decls, got, tc.want)
		}
	}
}
