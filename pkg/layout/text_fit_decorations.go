package layout

import (
	"math"
	"slices"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/text"
)

// PaintScale is the scale the text, in its font of the scaled size, is painted
// at.
func (s *TextFitScale) PaintScale() float64 {
	if s == nil {
		return 1
	}
	return s.Scale
}

// textFitBaseline is where the baseline of an item of a line that text-fit
// scales is painted, for a decoration: its decorating box, or a text it is on.
type textFitBaseline struct {
	// shift is how far, toward the block-end, the baseline is painted from
	// where the layout of the line has it. The two are apart where the font the
	// item is painted with is not at the scale its box was sized at: Blink puts
	// a line on a text by the top of the decorating box and the ascent of the
	// box's used font (TextDecorationInfo::OffsetFromDecoratingBox and
	// ComputeUnderlineLineData, core/paint/text_decoration_info.cc:325-355 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	shift float64
	// ownBoxFragment is set for an inline box with a box fragment of its own,
	// whose used font is not scaled: FragmentItem::GetUsedFont has a scale for
	// lines and texts only (core/layout/inline/fragment_item.cc:821-840 @ same
	// SHA).
	ownBoxFragment bool
}

// textFitBaselines are the baselines of the items of a line, as
// lineBaselineShifts has their shifts.
type textFitBaselines struct {
	results, entering []textFitBaseline
}

// newTextFitBaselines makes the baselines of line, whose items are placed:
// resultItems and enteringPlaceholders are the indices in the line's items of
// its results and of the inline boxes open from an earlier line. Nil for a line
// that is not scaled.
func newTextFitBaselines(line *LineInfo, states *InlineLayoutStateStack, boxScales []*TextFitScale, resultItems, enteringPlaceholders []int) *textFitBaselines {
	if line.textFitScale == nil {
		return nil
	}
	ascent := func(style *css.Style, scale *TextFitScale) float64 {
		ascent, _ := scaledTextFragmentMetrics(style, states.fonts, states.wdm, states.centralBaseline, scale)
		return ascent
	}
	// ofBox is the baseline of the inline box whose placeholder is item.
	ofBox := func(item int) textFitBaseline {
		i := slices.IndexFunc(states.boxDataList, func(box inlineBoxData) bool { return box.fragmentStart == item })
		if i < 0 {
			return textFitBaseline{}
		}
		box := &states.boxDataList[i]
		return textFitBaseline{
			shift:          ascent(box.style, nil) - ascent(box.style, box.textFitScale),
			ownBoxFragment: true,
		}
	}
	b := &textFitBaselines{
		results:  make([]textFitBaseline, len(resultItems)),
		entering: make([]textFitBaseline, len(enteringPlaceholders)),
	}
	for i, item := range resultItems {
		r := &line.Results[i]
		switch {
		case r.Item.Type == InlineItemOpenTag:
			b.results[i] = ofBox(item)
		case r.Item.Type == InlineItemText && r.textFitScale != nil:
			// The text is placed by the metrics of its box.
			b.results[i].shift = ascent(r.EffectiveStyle(), r.textFitScale) - ascent(r.EffectiveStyle(), boxTextFitScale(boxScales, i))
		}
	}
	for i, item := range enteringPlaceholders {
		b.entering[i] = ofBox(item)
	}
	return b
}

// result is the baseline of line.Results[i].
func (b *textFitBaselines) result(i int) textFitBaseline {
	if b == nil {
		return textFitBaseline{}
	}
	return b.results[i]
}

// enteringBox is the baseline of the i-th inline box open from an earlier line.
func (b *textFitBaselines) enteringBox(i int) textFitBaseline {
	if b == nil {
		return textFitBaseline{}
	}
	return b.entering[i]
}

// paintedResult is where the baseline of line.Results[i] is painted, its shift
// from the line's baseline.
func (s lineBaselineShifts) paintedResult(i int) textFitBaseline {
	painted := s.textFit.result(i)
	painted.shift += s.result(i)
	return painted
}

// paintedEnteringBox is paintedResult of the i-th inline box open from an
// earlier line.
func (s lineBaselineShifts) paintedEnteringBox(i int) textFitBaseline {
	painted := s.textFit.enteringBox(i)
	painted.shift += s.enteringBox(i)
	return painted
}

// decoratingBoxScale is what the used font of a decorating box on line is
// scaled by (css.AppliedTextDecoration.DecoratingBoxScale): d, or for d == nil
// the line, for the decorations of the block.
func (line *LineInfo) decoratingBoxScale(d *onLineDecorator) float64 {
	switch {
	case line.textFitScale == nil:
		return 0
	case d == nil:
		return line.textFitScale.Scale
	case d.ownBoxFragment:
		return 1
	}
	// A box without a fragment is found by the first text in it, whose used font
	// it has (InlinePaintContext::PushDecoratingBoxAncestors,
	// core/paint/inline_paint_context.cc @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	return 0
}

// emHeightAdjustments is how far the over and the under edge of an emphasized
// text of scaledStyle, whose font is of the scaled size, move toward the
// baseline before its marks are placed: text.EmHeightOverAdjustment and
// EmHeightUnderAdjustment, of the font's metrics at the scale the text is
// painted at (AdjustTextOverUnderOffsetsForEmHeight,
// core/layout/inline/ruby_utils.cc:36-81 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *TextFitScale) emHeightAdjustments(fontSize float64, fontPath string, reg *text.FontRegistry, centralBaseline bool, usedFonts []text.UsedFont) text.FontHeight {
	normalized := text.NormalizedTypoHeight(fontSize, fontPath, usedFonts)
	if centralBaseline {
		normalized.Ascent, normalized.Descent = text.CentralNormalizedTypoAscentAndDescent(fontSize)
	}
	ascent, descent := FixedAscentAndDescent(fontSize, fontPath, reg, centralBaseline)
	adjustment := func(metric, normalized float64) float64 {
		return math.Floor(max(0, scaleLength(metric, s.PaintScale())-scaleLength(normalized, s.PaintScale())))
	}
	return text.FontHeight{
		Ascent:  adjustment(ascent, normalized.Ascent),
		Descent: adjustment(descent, normalized.Descent),
	}
}

// UnscaledAnnotationMetrics is metrics, the annotation metrics of a text at s
// (PhysicalFragment.AnnotationMetrics), before the text is painted at the
// scale. ascent and descent are those of the font of the scaled size. The marks
// are placed so and then scaled with the text (TextPainter::SetEmphasisMark,
// core/paint/text_painter.cc:526-532 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *TextFitScale) UnscaledAnnotationMetrics(metrics text.FontHeight, ascent, descent float64) text.FontHeight {
	unscaled := func(edge, metric float64) float64 {
		return layoutunit.FromFloat64Trunc(float64(float32(scaleLength(edge, s.Scale)+metric)/float32(s.Scale))).Float64() - edge
	}
	return text.FontHeight{Ascent: unscaled(ascent, metrics.Ascent), Descent: unscaled(descent, metrics.Descent)}
}
