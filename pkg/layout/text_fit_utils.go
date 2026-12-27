package layout

import (
	"math"
	"strconv"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/text"
)

// The scaling of a block's lines by text-fit
// (https://drafts.csswg.org/css-text-5/#text-fit). Mirrors Blink's
// core/layout/inline/text_fit_utils.cc, whose lines are the same @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
// feb46ee808abee961e9321277b70b55697d3f8ad; the lines cited in this file
// without a SHA are of both.
//
// Not ported: the limit the browser's minimum font size sets (MinimumSize,
// :120), which louis14 does not have.

// textFitEpsilon is how far a line may be from its container's width and not
// be scaled (LineFitter::epsilon_, :395; MeasurePerBlockScale, :268).
const textFitEpsilon = 2.0

// TextFitScale is how text-fit scales a text. The zero value is a text that is
// not scaled. Mirrors blink::TextFitScale and TextFitBlockScale
// (core/layout/inline/text_fit_scale.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TextFitScale struct {
	// Scale is the factor the text is painted at; 0 is 1.
	Scale float64
	// ScalesFont is set where Blink sets the text in a font of the scaled size
	// (TextFitScale::font), and does not scale the painting: on a line with
	// a letter-spacing or word-spacing that keeps its length. The metrics are
	// that font's. louis14 paints the font of the text's own size at Scale all
	// the same, with a spacing of the length divided by Scale (LineFitter.
	// FitLine), which has the same advances: they are linear in the font
	// size here.
	ScalesFont bool
}

// scales reports that the text is painted larger or smaller.
func (s TextFitScale) scales() bool { return s.Scale != 0 && s.Scale != 1 }

// Factor is what a length of the text is multiplied by.
func (s TextFitScale) Factor() float64 {
	if s.Scale == 0 {
		return 1
	}
	return s.Scale
}

// apply is a length of the text at the scale: Blink's LayoutUnit times float,
// made a LayoutUnit again by truncation. A length that is not scaled is not
// touched.
func (s TextFitScale) apply(length float64) float64 {
	if !s.scales() {
		return length
	}
	return layoutunit.FromFloat64Trunc(float64(float32(length) * float32(s.Scale))).Float64()
}

// applyToFont is the height of a font at the scale (InlineBoxState::
// ComputeTextMetrics, inline_box_state.cc:122-129 @
// feb46ee808abee961e9321277b70b55697d3f8ad), where the central baseline is not
// rounded (FontMetrics::GetFloatFontHeight).
func (s TextFitScale) applyToFont(height text.FontHeight, centralBaseline bool) text.FontHeight {
	if centralBaseline {
		half := height.LineHeight() / 2
		height = text.FontHeight{Ascent: half, Descent: half}
	}
	return text.FontHeight{Ascent: s.apply(height.Ascent), Descent: s.apply(height.Descent)}
}

// scaledFontStyle is style with its font at the scaled size
// (ScaledFontDescription, :163).
func (s TextFitScale) scaledFontStyle(style *css.Style) *css.Style {
	scaled := style.Clone()
	scaled.Set("font-size", pixels(style.GetFontSize()*s.Factor()))
	scaled.UpdateFont(nil)
	return scaled
}

func pixels(length float64) string {
	return strconv.FormatFloat(length, 'f', -1, 64) + "px"
}

// scaledAdvance is advance on a line text-fit scaled.
func (r *InlineItemResult) scaledAdvance() float64 {
	return r.textFitScale.apply(r.advance())
}

// isScaledByTextFit reports that text-fit scales the result: text and forced
// line breaks (ScaleLine, :38-42), not tabs, which are controls.
func (r *InlineItemResult) isScaledByTextFit() bool {
	return r.Item.Type == InlineItemText || r.Item.TextType == TextItemForcedLineBreak
}

// fixedSpacing are the letter-spacing and word-spacing properties of style
// that keep their length when text-fit scales the text: those that are not
// zero nor a percentage (HasFixedSpacing, :128).
func fixedSpacing(style *css.Style) []string {
	var properties []string
	for _, spacing := range []struct {
		property string
		used     float64
	}{{"letter-spacing", style.GetLetterSpacing()}, {"word-spacing", style.GetWordSpacing()}} {
		if value, _ := style.Get(spacing.property); spacing.used != 0 && !strings.Contains(value, "%") {
			properties = append(properties, spacing.property)
		}
	}
	return properties
}

// withFixedSpacingDividedBy is style with the lengths of its fixed spacing
// divided by divisor: by infinity, only the spacing that scales with the text
// is left (PercentageSpacingDescription, :141).
func withFixedSpacingDividedBy(style *css.Style, divisor float64) *css.Style {
	divided := style.Clone()
	for _, property := range fixedSpacing(style) {
		used := style.GetLetterSpacing()
		if property == "word-spacing" {
			used = style.GetWordSpacing()
		}
		divided.Set(property, pixels(used/divisor))
	}
	return divided
}

// hasFixedSpacing reports that r is a text with a spacing text-fit does not
// scale.
func (r *InlineItemResult) hasFixedSpacing() bool {
	return r.Item.Type == InlineItemText && r.shapeResult != nil && len(fixedSpacing(r.EffectiveStyle())) > 0
}

// shapeInStyle is the text of r shaped in style (ShapeForFit, :71, with the
// spacing).
func (data *InlineItemsData) shapeInStyle(r *InlineItemResult, style *css.Style) shapedText {
	item := *r.Item
	item.Style = style
	result := data.shaper.shape(&item, r.ItemIndex, r.TextStart, r.TextEnd)
	return shapedText{result: result.View(), size: result.SnappedWidth().Float64()}
}

// flexibleInlineSize is the part of the inline size of a text that text-fit
// scales: all of it but its fixed spacing.
func (data *InlineItemsData) flexibleInlineSize(r *InlineItemResult) float64 {
	if !r.hasFixedSpacing() {
		return r.InlineSize
	}
	scalable := withFixedSpacingDividedBy(r.EffectiveStyle(), math.Inf(1))
	return max(data.shapeInStyle(r, scalable).size, 0) + r.hyphen.inlineSize
}

// restrictScale keeps scale within the limit of the property (RestrictScale,
// :154).
func restrictScale(scale float32, fit css.TextFit) float32 {
	limit, ok := fit.ScaleFactorLimit()
	switch {
	case !ok:
		return scale
	case fit.Type() == css.TextFitGrow:
		return min(scale, max(float32(limit), 1))
	default:
		return max(scale, min(float32(limit), 1))
	}
}

// shouldApplyTextFit reports that text-fit scales the lines of the inline
// formatting context of itemsData, whose block has style (ShouldApplyTextFit,
// :237): not with floats, an initial letter or ruby annotations.
func shouldApplyTextFit(style *css.Style, itemsData *InlineItemsData) bool {
	if style.GetTextFit().Type() == css.TextFitNone {
		return false
	}
	for _, item := range itemsData.Items {
		if item.Type == InlineItemFloat || item.Type == InlineItemOpenRubyColumn ||
			item.Style != nil && item.Style.GetInitialLetter().Set {
			return false
		}
	}
	return true
}

// textFitMeasure is what a layout of a block without scaling finds out for
// text-fit: consistent. Mirrors the state of MeasurePerBlockScale (:256),
// which reads it from the fragment of that layout; louis14 collects it as the
// lines are created.
type textFitMeasure struct {
	// minimumScale is the smallest scale that fits a line to the block, 0
	// without one.
	minimumScale float32
}

// addLine takes the scale that fits line, whose line box is lineBoxInlineSize
// wide, to availableInlineSize (:310-370).
func (m *textFitMeasure) addLine(itemsData *InlineItemsData, line *LineInfo, lineBoxInlineSize, availableInlineSize float64) {
	remainingSpace := availableInlineSize - lineBoxInlineSize
	if math.Abs(remainingSpace) < textFitEpsilon {
		return
	}
	var flexibleTotalSize float64
	for i := range line.Results {
		if r := &line.Results[i]; r.Item.fragmentItemType() == InlineItemText {
			flexibleTotalSize += itemsData.flexibleInlineSize(r)
		}
	}
	if flexibleTotalSize == 0 || remainingSpace+flexibleTotalSize <= 0 {
		return
	}
	scale := float32(remainingSpace+flexibleTotalSize) / float32(flexibleTotalSize)
	if m.minimumScale == 0 || scale < m.minimumScale {
		m.minimumScale = scale
	}
}

// measurePerBlockScale is the one scale that text-fit: consistent gives all
// lines of the block, and 1 for the other targets. It lays out a copy of the
// block with no scaling, and without block fragmentation, so that the lines of
// all its fragments count. Mirrors Blink's BlockLayoutAlgorithm::
// LayoutInlineChild (core/layout/block_layout_algorithm.cc:664-749 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :648-734 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (bla *BlockLayoutAlgorithm) measurePerBlockScale() float64 {
	fit := bla.style.GetTextFit()
	if fit.Target() != css.TextFitConsistent {
		return 1
	}
	if bla.textFitMeasure == nil {
		space := bla.space.CloneWithoutFragmentation()
		space.BreakToken, space.EarlyBreak = nil, nil
		measuring := NewBlockLayoutAlgorithm(bla.ctx, bla.node, space)
		measuring.SetBoxType(bla.boxType)
		measuring.isMeasuringTextFit = true
		measuring.textFitMeasure = &textFitMeasure{}
		measuring.Layout()
		bla.textFitMeasure = measuring.textFitMeasure
	}
	scale := bla.textFitMeasure.minimumScale
	if scale == 0 {
		return 1
	}
	scale = restrictScale(scale, fit)
	if (scale < 1) != (fit.Type() == css.TextFitShrink) {
		return 1
	}
	return float64(scale)
}

// LineFitter scales the text of a line to the width of its container. Mirrors
// blink::LineFitter (:383).
type LineFitter struct {
	fit                 css.TextFit
	itemsData           *InlineItemsData
	line                *LineInfo
	availableInlineSize float64
}

// Fit scales the line by perBlockScale, the scale of all lines of the block,
// or by the scale that fits this line when that is 1
// (InlineLayoutAlgorithm::Layout, core/layout/inline/
// inline_layout_algorithm.cc:1377-1393 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (f LineFitter) Fit(perBlockScale float64) {
	// The breaker reuses the LineInfo of the line before.
	f.line.textFitScale = 0
	scale := perBlockScale
	if scale == 1 {
		scale = f.measureScale()
	}
	if scale != 1 && !math.IsInf(scale, 0) {
		f.fitLine(scale)
	}
}

// measureScale is the scale that fits the line to its container under the
// per-line targets (LineFitter::MeasureScale, :397).
func (f LineFitter) measureScale() float64 {
	diff := f.availableInlineSize - f.line.Width
	if f.fit.Target() == css.TextFitConsistent || math.Abs(diff) < textFitEpsilon ||
		(diff > 0) != (f.fit.Type() == css.TextFitGrow) {
		return 1
	}
	// LineInfo::IsLastLine is also set on a line that ends in a forced break.
	if f.fit.Target() == css.TextFitPerLine && (f.line.IsLastLine || f.line.HasForcedBreak) {
		return 1
	}
	var flexibleTotalSize float64
	for i := range f.line.Results {
		if r := &f.line.Results[i]; r.Item.Type == InlineItemText {
			flexibleTotalSize += f.itemsData.flexibleInlineSize(r)
		}
	}
	if flexibleTotalSize <= 0 {
		return 1
	}
	staticTotalSize := f.line.Width - flexibleTotalSize
	return float64(restrictScale(float32(f.availableInlineSize-staticTotalSize)/float32(flexibleTotalSize), f.fit))
}

// fitLine scales the text of the line (LineFitter::FitLine, :457, and
// ScaleLine, :31). Under a fixed spacing Blink shapes the line again in fonts
// of the scaled size, and scales the painting too when the line does not fit
// then (:523-552, ComputeAdditionalPaintTimeScale, :184). The advances of
// louis14's fonts are linear in the font size, so it always does.
func (f LineFitter) fitLine(scale float64) {
	line := f.line
	hasFixedSpacing := false
	for i := range line.Results {
		hasFixedSpacing = hasFixedSpacing || line.Results[i].hasFixedSpacing()
	}
	line.textFitScale = scale
	for i := range line.Results {
		r := &line.Results[i]
		if !r.isScaledByTextFit() {
			continue
		}
		unscaled := r.InlineSize
		if r.hasFixedSpacing() {
			r.Style = withFixedSpacingDividedBy(r.EffectiveStyle(), scale)
			hyphen := r.hyphen.inlineSize
			r.setText(f.itemsData.shapeInStyle(r, r.Style))
			r.InlineSize += hyphen
		}
		r.textFitScale = TextFitScale{Scale: scale, ScalesFont: hasFixedSpacing}
		line.Width += r.scaledAdvance() - unscaled
	}
}

// boxTextFitScales is the scale of the metrics of the inline box that each of
// line.Results opens or is right in, nil on a line that is not scaled. A box
// has the scale of the first text right in it, not in a box in it, and none
// without one (FindTextScale, core/layout/inline/inline_item_result.cc:116-142
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The line box, and an inline box
// that is open from an earlier line, has the line's
// (InlineLayoutStateStack::OnBeginPlaceItems).
func (line *LineInfo) boxTextFitScales() []TextFitScale {
	if line.textFitScale == 0 {
		return nil
	}
	const lineBox = -1
	scales := make([]TextFitScale, len(line.Results))
	boxes := make([]int, len(line.Results))
	hasScale := make([]bool, len(line.Results))
	open := []int{lineBox}
	for _, i := range logicalOrder(line.Results) {
		r := &line.Results[i]
		if r.Item.Type == InlineItemOpenTag {
			open = append(open, i)
		}
		box := open[len(open)-1]
		boxes[i] = box
		switch {
		case r.Item.Type == InlineItemCloseTag && box != lineBox:
			open = open[:len(open)-1]
		case r.Item.Type == InlineItemText && box != lineBox && !hasScale[box]:
			scales[box], hasScale[box] = r.textFitScale, true
		}
	}
	for i, box := range boxes {
		if box == lineBox {
			scales[i] = TextFitScale{Scale: line.textFitScale}
		} else {
			scales[i] = scales[box]
		}
	}
	return scales
}

// boxTextFitScale is scales[i], and no scale when scales is nil.
func boxTextFitScale(scales []TextFitScale, i int) TextFitScale {
	if scales == nil {
		return TextFitScale{}
	}
	return scales[i]
}

// scaledTextFragmentMetrics is textFragmentMetrics at a text-fit scale.
func scaledTextFragmentMetrics(style *css.Style, fonts text.FontConfig, wdm WritingDirectionMode, centralBaseline bool, scale TextFitScale) (ascent, height float64) {
	if scale.scales() && scale.ScalesFont {
		style, scale = scale.scaledFontStyle(style), TextFitScale{}
	}
	ascent, height = textFragmentMetrics(style, fonts, wdm, centralBaseline)
	if !scale.scales() {
		return ascent, height
	}
	scaled := scale.applyToFont(text.FontHeight{Ascent: ascent, Descent: height - ascent}, centralBaseline)
	return scaled.Ascent, scaled.LineHeight()
}
