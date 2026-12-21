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
	// (upright or mixed vertical text). Then emHeight is the fragment's em
	// height on the marks' side of that baseline, where a ruby annotation
	// of it would start (text.EmHeightAscent, layout.EmHeightDescent).
	// Otherwise edgeAdjust is the em-height adjustment of the fragment's
	// edge on the marks' side (text.EmHeightOverAdjustment,
	// layout.EmHeightUnderAdjustment).
	central                 bool
	emHeight, edgeAdjust    float64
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
// em-height adjustment edgeAdjust (SetEmphasisMark, text_painter.cc:529;
// AdjustTextOverUnderOffsetsForEmHeight, core/layout/inline/ruby_utils.cc:
// 36-79, same SHA). The base ascent is an integer and edgeAdjust is whole,
// so rel = edgeAdjust + floor(-markDescent). The under offset takes the
// item's annotation descent the same way (text_painter.cc:531-532), the
// negated edgeAdjust: the fragment is boxWidth in the line's block
// direction, so rel = boxWidth - edgeAdjust + ceil(markAscent).
//
// On the central baseline the buffer is put where a ruby annotation of the
// mark's size is: past the fragment's em height on the marks' side of the
// baseline, which is CentralBaselineUnderSide from the fragment's left. That
// is the layout TextEmphasisAsRuby gives the marks
// (ComputeAnnotationOverflow, ruby_utils.cc:770-781, same SHA) and what the
// WPT references, which draw the marks as ruby, pin; Blink's own paint
// offset for an upright mark (ShapeResultBloberizer::AddEmphasisMark,
// platform/fonts/shaping/shape_result_bloberizer.cc:237-264, same SHA,
// centers the glyph on the offset) was not reproduced against Chrome.
func (g sidewaysEmphasisGeometry) screenX(clockwise bool) float64 {
	if g.central {
		baseline := g.boxLeft + layout.CentralBaselineUnderSide(g.boxWidth)
		if g.under {
			return baseline - g.emHeight - float64(g.annotH)
		}
		return baseline + g.emHeight
	}
	rel := g.edgeAdjust + math.Floor(-g.markDescent)
	if g.under {
		rel = g.boxWidth - g.edgeAdjust + math.Ceil(g.markAscent)
	}
	if clockwise {
		return g.boxLeft + g.boxWidth - rel + g.markAscent - float64(g.annotH)
	}
	return g.boxLeft + rel - g.markAscent
}

// sidewaysEmphasisCentralBaseline reports whether a text box painted by
// drawSidewaysEmphasisMarks sits on the central baseline: vertical-rl or
// vertical-lr text with text-orientation: mixed, as opposed to sideways text
// (ComputedStyle::GetFontBaseline, which the em-height adjustment reads,
// core/layout/inline/ruby_utils.cc:920-929 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func sidewaysEmphasisCentralBaseline(box *layout.Box) bool {
	return layout.NewWritingDirectionMode(box.Style).UsesCentralBaselineWithStyle(box.Style)
}
