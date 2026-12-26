package render

import (
	"math"

	"louis14/pkg/layout"
)

// sidewaysEmphasisGeometry is what places a sideways text fragment's
// emphasis mark buffer: the fragment's physical left edge and width, the
// side the marks are on, and the mark font's ascent, descent and buffer
// height.
type sidewaysEmphasisGeometry struct {
	boxLeft, boxWidth float64
	under             bool
	// central is whether the fragment sits on the central baseline
	// (upright or mixed vertical text). Then emHeight is how far from that
	// baseline the marks start: the fragment's em height on their side,
	// where a ruby annotation of it would start (text.EmHeightAscent,
	// layout.EmHeightDescent), or the end of the ruby annotations the
	// fragment is the base of. Otherwise annotation is the fragment's
	// annotation metric on the marks' side (layout.Box.AnnotationMetrics):
	// how far its edge there moves away from the baseline, negative for
	// the em-height adjustment of an item outside a ruby.
	central                 bool
	emHeight, annotation    float64
	markAscent, markDescent float64
	annotH                  int
}

// screenX returns the physical X of the mark buffer's left column, in a
// clockwise (every vertical writing mode but sideways-lr) or
// counter-clockwise rotation.
//
// Blink paints the text in its line-relative frame from the text origin
// (fragment left, fragment top + integer ascent; TextFragmentPainter::Paint,
// core/paint/text_fragment_painter.cc:516-522), offsets the marks'
// baseline by TextPainter::SetEmphasisMark (core/paint/text_painter.cc:
// 510-550: over floor(-ascent - markDescent), under
// ceil(descent + markAscent)) and maps line-relative (lx, ly) to physical with
// LineRelativeRect::ComputeRelativeToPhysicalTransform
// (core/paint/line_relative_rect.cc:19-75: x = -ly + L + O + B clockwise,
// x = ly + L - O counter-clockwise), all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b. The buffer holds the mark with
// its baseline markAscent below its top, so its left column is
// L + B - rel + markAscent - annotH clockwise and L + rel - markAscent
// counter-clockwise, rel being the mark baseline less the fragment top.
// The over offset also takes the text item's annotation ascent: with
// TextEmphasisAsRuby stable every emphasized item has one, the negated
// em-height adjustment or the reach of its ruby annotation
// (SetEmphasisMark, text_painter.cc:526-530;
// SetTextEmphasisAnnotationMetrics, core/layout/inline/ruby_utils.cc:
// 898-946, same SHA). The base ascent is an integer, so
// rel = floor(-annotation - markDescent). The under offset takes the
// item's annotation descent the same way (text_painter.cc:531-532): the
// fragment is boxWidth in the line's block direction, so
// rel = boxWidth + ceil(annotation + markAscent).
//
// On the central baseline the buffer is put where a ruby annotation of the
// mark's size is: past the fragment's em height on the marks' side of the
// baseline, which is CentralBaselineUnderSide from the fragment's left. That
// is the layout TextEmphasisAsRuby gives the marks
// (ComputeAnnotationOverflow, ruby_utils.cc:770-781, same SHA) and what the
// WPT references, which draw the marks as ruby, pin; Blink's own paint
// offset across the line for an upright mark
// (ShapeResultBloberizer::AddEmphasisMark, platform/fonts/shaping/
// shape_result_bloberizer.cc:237-264, same SHA, centers the glyph's bounds
// on the offset) was not reproduced against Chrome. Along the line the
// mark is placed as Blink places it (drawVerticalEmphasisMarks).
func (g sidewaysEmphasisGeometry) screenX(clockwise bool) float64 {
	if g.central {
		baseline := g.boxLeft + layout.CentralBaselineUnderSide(g.boxWidth)
		if g.under {
			return baseline - g.emHeight - float64(g.annotH)
		}
		return baseline + g.emHeight
	}
	rel := math.Floor(-g.annotation - g.markDescent)
	if g.under {
		rel = g.boxWidth + math.Ceil(g.annotation+g.markAscent)
	}
	if clockwise {
		return g.boxLeft + g.boxWidth - rel + g.markAscent - float64(g.annotH)
	}
	return g.boxLeft + rel - g.markAscent
}

// sidewaysEmphasisCentralBaseline reports whether a text box painted by
// drawVerticalEmphasisMarks sits on the central baseline: vertical-rl or
// vertical-lr text with text-orientation: mixed, as opposed to sideways text
// (ComputedStyle::GetFontBaseline, which the em-height adjustment reads,
// core/layout/inline/ruby_utils.cc:920-929 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func sidewaysEmphasisCentralBaseline(box *layout.Box) bool {
	return layout.NewWritingDirectionMode(box.Style).UsesCentralBaselineWithStyle(box.Style)
}
