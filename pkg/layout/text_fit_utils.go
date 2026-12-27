package layout

import (
	"math"
	"slices"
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

// TextFitScale is how text-fit scales a text, nil for a text that is not
// scaled. Mirrors blink::TextFitScale and TextFitBlockScale
// (core/layout/inline/text_fit_scale.h:15, :27 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TextFitScale struct {
	// Scale is the factor the text, in its font of the scaled size, is painted
	// at (TextFitScale::scale, TextFitBlockScale::paint_scale).
	Scale float64
	// FontScale is the size of the font the text is set in, for the size of its
	// own font: not 1 where Blink sets the text in a font of another size
	// (TextFitScale::font), on a line with a letter-spacing or word-spacing
	// that keeps its length. The metrics are that font's. louis14 paints the
	// font of the text's own size at both scales all the same, with a spacing
	// of the length divided by FontScale (fitLineWithFixedSpacing), which has the
	// same advances: they are linear in the font size here.
	FontScale float64
	// keepsFont is set for a text that is shaped in its own font on a line that
	// has a FontScale: a hyphen, whose metrics alone are the scaled font's.
	keepsFont bool
}

// minimumFontScale stands for a FontScale of zero or less, which the spacing
// cannot be divided by: it leaves nothing of the text but its spacing.
const minimumFontScale = 1.0 / 4096

// paintTimeScale is the TextFitScale of a text in its own font.
func paintTimeScale(scale float64) *TextFitScale {
	return &TextFitScale{Scale: scale, FontScale: 1}
}

// Factor is what a length of the text is multiplied by
// (TextFitBlockScale::TotalScale).
func (s *TextFitScale) Factor() float64 {
	if s == nil {
		return 1
	}
	return s.Scale * s.advanceScale()
}

// advanceScale is the size of the font the advances of the text are from, for
// the size of its own font.
func (s *TextFitScale) advanceScale() float64 {
	if s.keepsFont {
		return 1
	}
	return s.FontScale
}

// ofHyphen is the scale of the hyphen after a text at s: LineFitter::FitLine
// shapes the text again in the scaled font, and not the hyphen (:496-522).
func (s *TextFitScale) ofHyphen() *TextFitScale {
	if s == nil || s.FontScale == 1 {
		return s
	}
	return &TextFitScale{Scale: s.Scale, FontScale: s.FontScale, keepsFont: true}
}

// IsHyphen reports that s is of a hyphen that keeps its font (ofHyphen).
func (s *TextFitScale) IsHyphen() bool { return s != nil && s.keepsFont }

// scaleLength is length times scale: Blink's LayoutUnit times float, made a
// LayoutUnit again by truncation. A length that is not scaled is not touched.
func scaleLength(length, scale float64) float64 {
	if scale == 1 {
		return length
	}
	return layoutunit.FromFloat64Trunc(float64(float32(length) * float32(scale))).Float64()
}

// apply is a length of the text at the scale: a LayoutUnit in the font of the
// scaled size, times the scale the text is painted at.
func (s *TextFitScale) apply(length float64) float64 {
	if s == nil {
		return length
	}
	if fontScale := s.advanceScale(); fontScale != 1 {
		length = layoutunit.FromFloat64Round(length * fontScale).Float64()
	}
	return scaleLength(length, s.Scale)
}

// ScalePosition is a position in the text at the scale: Blink's float, made a
// LayoutUnit by rounding (FragmentItem::CaretInlinePositionForOffset,
// core/layout/inline/fragment_item.cc:1099-1130 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *TextFitScale) ScalePosition(position float64) float64 {
	if s == nil {
		return position
	}
	return layoutunit.FromFloat64Round(float64(float32(position) * float32(s.Factor()))).Float64()
}

// withoutPaintTimeScale is what is left of s for a text that keeps its font but
// is not painted at a scale.
func (s *TextFitScale) withoutPaintTimeScale() *TextFitScale {
	if s == nil || s.FontScale == 1 {
		return nil
	}
	return &TextFitScale{Scale: 1, FontScale: s.FontScale, keepsFont: s.keepsFont}
}

// applyToFont is height, that of the font of the scaled size, at the scale the
// text is painted at (InlineBoxState::ComputeTextMetrics,
// inline_box_state.cc:122-129 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// where the central baseline is not rounded
// (FontMetrics::GetFloatFontHeight).
func (s *TextFitScale) applyToFont(height text.FontHeight, centralBaseline bool) text.FontHeight {
	if s == nil || s.Scale == 1 {
		return height
	}
	if centralBaseline {
		half := height.LineHeight() / 2
		height = text.FontHeight{Ascent: half, Descent: half}
	}
	return text.FontHeight{Ascent: scaleLength(height.Ascent, s.Scale), Descent: scaleLength(height.Descent, s.Scale)}
}

// scaledFontStyle is style with its font at the scaled size
// (ScaledFontDescription, :163).
func (s *TextFitScale) scaledFontStyle(style *css.Style) *css.Style {
	if s == nil || s.FontScale == 1 {
		return style
	}
	scaled := style.Clone()
	scaled.Set("font-size", pixels(style.GetFontSize()*s.FontScale))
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

// StyleLetterSpacing is the letter-spacing of the style of a text at s before
// fitLineWithFixedSpacing divided it: style is what it left.
func (s *TextFitScale) StyleLetterSpacing(style *css.Style) float64 {
	spacing := style.GetLetterSpacing()
	if s == nil || s.FontScale == minimumFontScale || !slices.Contains(fixedSpacing(style), "letter-spacing") {
		return spacing
	}
	return spacing * s.FontScale
}

// withFixedSpacingDividedBy is style with the lengths of its fixed spacing
// divided by divisor: by infinity, only the spacing that scales with the text
// is left (PercentageSpacingDescription, :141).
func withFixedSpacingDividedBy(style *css.Style, divisor float64) *css.Style {
	properties := fixedSpacing(style)
	if len(properties) == 0 {
		return style
	}
	divided := style.Clone()
	for _, property := range properties {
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
// spacing), as the start of a paragraph or not (is_start_of_paragraph, :71-98 @
// feb46ee808abee961e9321277b70b55697d3f8ad), with a gap of text-autospace where
// the item has one (:99-116).
func (data *InlineItemsData) shapeInStyle(r *InlineItemResult, style *css.Style, isStartOfParagraph bool) shapedText {
	item := *r.Item
	item.Style = style
	var options text.ShapeOptions
	if isStartOfParagraph {
		options = data.shaper.paragraphStartOptions(style, r.TextStart)
	}
	result := data.shaper.shape(&item, r.ItemIndex, r.TextStart, r.TextEnd, options)
	if original := item.TextShapeResult; original != nil {
		var offsets []text.OffsetWithSpacing
		for i := r.TextStart; i < r.TextEnd; i++ {
			if original.HasAutoSpacingAfter(i) {
				offsets = append(offsets, text.OffsetWithSpacing{Offset: i + 1})
			}
		}
		data.shaper.applyTextAutoSpacing(result, offsets, style)
	}
	return newShapedText(result.View())
}

// flexibleInlineSize is the part of the inline size of a text, without its
// hyphen, that text-fit scales: all of it but its fixed spacing.
func (data *InlineItemsData) flexibleInlineSize(r *InlineItemResult) float64 {
	if !r.hasFixedSpacing() {
		_, size := r.textSpan()
		return size
	}
	return data.sizeWithoutFixedSpacing(r, r.isStartOfParagraph)
}

// sizeWithoutFixedSpacing is the size of the text of r shaped again without its
// fixed spacing. A tab is shaped as any other text, which makes it a space, and
// not as wide as it is.
func (data *InlineItemsData) sizeWithoutFixedSpacing(r *InlineItemResult, isStartOfParagraph bool) float64 {
	scalable := withFixedSpacingDividedBy(r.EffectiveStyle(), math.Inf(1))
	return max(data.shapeInStyle(r, scalable, isStartOfParagraph).size, 0)
}

// restrictScale keeps scale within the limit of the property divided by divisor,
// the scale that the text has already (RestrictScale, :154).
func restrictScale(scale float32, grow bool, fit css.TextFit, divisor float32) float32 {
	limit, ok := fit.ScaleFactorLimit()
	switch {
	case !ok:
		return scale
	case grow:
		return min(scale, max(float32(limit)/divisor, 1))
	default:
		return max(scale, min(float32(limit)/divisor, 1))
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

// ParagraphScale is the scale that text-fit: consistent gives all lines of a
// block. Mirrors blink::ParagraphScale (core/layout/inline/text_fit_utils.h:22 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ParagraphScale struct {
	Scale float32
	// AdditionalPaintTimeScale scales the painting of the lines with a fixed
	// spacing, whose fonts are Scale times as large.
	AdditionalPaintTimeScale float32
}

// textFitMeasure is what a layout of a block without scaling finds out for
// text-fit: consistent. Mirrors the state of MeasurePerBlockScale (:256),
// which reads it from the fragment of that layout; louis14 collects it as the
// lines are created.
type textFitMeasure struct {
	// scale is that of the line with the smallest scale that fits it to the
	// block, its Scale 0 without one.
	scale ParagraphScale
	// isNextStartOfParagraph is set when the next line starts a paragraph
	// (is_next_start_of_paragraph, :294-326 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). As in Blink, a line that
	// follows a forced break does not when the line of that break fits already.
	isNextStartOfParagraph bool
}

// addLine takes the scale that fits line, whose line box is lineBoxInlineSize
// wide, to availableInlineSize (:310-370).
func (m *textFitMeasure) addLine(itemsData *InlineItemsData, line *LineInfo, lineBoxInlineSize, availableInlineSize float64) {
	isStartOfParagraph := m.isNextStartOfParagraph
	m.isNextStartOfParagraph = false
	remainingSpace := availableInlineSize - lineBoxInlineSize
	if math.Abs(remainingSpace) < textFitEpsilon {
		return
	}
	m.isNextStartOfParagraph = line.HasForcedBreak
	// totalSize has the fixed spacing, which flexibleTotalSize does not.
	var flexibleTotalSize, totalSize float64
	hasFixedSpacing := false
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item.fragmentItemType() != InlineItemText {
			continue
		}
		// The cursor over the texts of the fragment skips the generated ones
		// (InlineCursorPosition::IsInlineLeaf, inline_cursor.cc:303-314 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a hyphen is not scaled.
		_, size := r.textSpan()
		totalSize += size
		if !r.isReshapedToMeasure() {
			flexibleTotalSize += size
			continue
		}
		// The first text that is shaped again starts the paragraph, wherever it
		// is on the line (:327-342 @ feb46ee808abee961e9321277b70b55697d3f8ad).
		flexibleTotalSize += itemsData.sizeWithoutFixedSpacing(r, isStartOfParagraph)
		hasFixedSpacing, isStartOfParagraph = true, false
	}
	if flexibleTotalSize == 0 || remainingSpace+flexibleTotalSize <= 0 {
		return
	}
	scale := float32(remainingSpace+flexibleTotalSize) / float32(flexibleTotalSize)
	if m.scale.Scale != 0 && scale >= m.scale.Scale {
		return
	}
	m.scale.Scale = scale
	if hasFixedSpacing {
		m.scale.AdditionalPaintTimeScale = itemsData.additionalPaintTimeScale(line, float64(scale), lineBoxInlineSize-totalSize, availableInlineSize)
	}
}

// isReshapedToMeasure reports that text-fit: consistent shapes r, a text or
// tabs, again to measure it: it has a spacing text-fit does not scale.
func (r *InlineItemResult) isReshapedToMeasure() bool {
	return r.hasFixedSpacing() || r.Item.isTab() && len(fixedSpacing(r.EffectiveStyle())) > 0
}

// additionalPaintTimeScale is the scale that fits line to availableInlineSize
// when its text is in fonts of scale times the size
// (ComputeAdditionalPaintTimeScale, :184). It is not 1 on a line with tabs,
// which are shaped as text here and keep their width on the line.
// staticTotalSize is the size of what is not text.
//
// No text starts a paragraph here, not even the first one of a line that does:
// Blink clears is_start_of_paragraph at the first text with a fixed spacing
// (:342 @ feb46ee808abee961e9321277b70b55697d3f8ad), before it hands it to this
// function, which runs only for a line with such a text.
func (data *InlineItemsData) additionalPaintTimeScale(line *LineInfo, scale, staticTotalSize, availableInlineSize float64) float32 {
	var flexibleTotalSize float64
	for i := range line.Results {
		r := &line.Results[i]
		if r.Item.fragmentItemType() != InlineItemText {
			continue
		}
		size := data.shapeInStyle(r, r.EffectiveStyle(), false).size
		flexible := size
		if r.isReshapedToMeasure() {
			flexible = data.sizeWithoutFixedSpacing(r, false)
		}
		flexibleTotalSize += max(flexible*scale+size-flexible, 0)
	}
	remainingSpace := availableInlineSize - (flexibleTotalSize + staticTotalSize)
	if math.Abs(remainingSpace) < textFitEpsilon {
		return 1
	}
	return float32(flexibleTotalSize+remainingSpace) / float32(flexibleTotalSize)
}

// textFitMeasureKey is all that the scale of a block under text-fit: consistent
// depends on: the block (whose styles, that of the first line included, do not
// change during a layout), the type of its fragment, and its constraint space.
// Three parts of that are not in space:
//   - of the table data of a cell only that there is one is known to a block
//     (isTableCell);
//   - the exclusion space, which cannot be compared: only one without exclusions
//     has a key, and what else is in it is in the last fields;
//   - BfcBlockOffset, which differs between the two layouts, as it includes the
//     block's lines so far, at their scale. Without exclusions it moves the
//     floats of the block and its lines by the same length, and nothing breaks
//     at a fragmentainer's edge. Blink too uses a layout at another offset
//     again where no floats are in the way
//     (MaySkipLayoutWithinBlockFormattingContext, core/layout/
//     layout_utils.cc:591-638 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type textFitMeasureKey struct {
	node           *LayoutInputNode
	boxType        BoxType
	space          ConstraintSpace
	isOffsetForced bool
	forcedShift    float64
	isEstimate     bool
	isTableCell    bool
}

// textFitMeasured is a scale that a measuring layout found, with the auto
// scrollbars that the block and the boxes in it had then: they take width, and
// the real layout after it adds and removes them (updateScrollbarsAfterLayout).
type textFitMeasured struct {
	scale      ParagraphScale
	scrollbars []autoScrollbars
}

// autoScrollbars are the auto scrollbars of the box of node.
type autoScrollbars struct {
	node                                                   *LayoutInputNode
	horizontal, vertical, frozenHorizontal, frozenVertical bool
}

func autoScrollbarsOf(node *LayoutInputNode) autoScrollbars {
	return autoScrollbars{node, node.hasHorizontalScrollbar, node.hasVerticalScrollbar,
		node.frozenHorizontalScrollbar, node.frozenVerticalScrollbar}
}

// appendAutoScrollbars appends those of node and the boxes in it that may have
// any.
func appendAutoScrollbars(all []autoScrollbars, node *LayoutInputNode) []autoScrollbars {
	if style := node.Style(); style != nil && (style.GetOverflowX() == css.OverflowAuto || style.GetOverflowY() == css.OverflowAuto) {
		all = append(all, autoScrollbarsOf(node))
	}
	for _, child := range node.Children() {
		all = appendAutoScrollbars(all, child)
	}
	return all
}

// isCurrent reports that no auto scrollbar has changed since the measure.
func (m textFitMeasured) isCurrent() bool {
	return !slices.ContainsFunc(m.scrollbars, func(s autoScrollbars) bool { return s != autoScrollbarsOf(s.node) })
}

// newTextFitMeasureKey is the key of a measuring layout, and false for a layout
// that is not cached: one whose space has exclusions, or points to other data
// that would have to be compared.
func newTextFitMeasureKey(node *LayoutInputNode, boxType BoxType, space ConstraintSpace) (textFitMeasureKey, bool) {
	if space.BreakToken != nil || space.EarlyBreak != nil || space.ColumnSpannerPath != nil ||
		space.GridLayoutSubtree != nil {
		return textFitMeasureKey{}, false
	}
	key := textFitMeasureKey{node: node, boxType: boxType, space: space}
	if es := space.ExclusionSpace; es != nil {
		if !es.IsEmpty() || es.numAdjoining != 0 || es.needsRelayout || es.HasFragmentainerBreak() {
			return textFitMeasureKey{}, false
		}
		key.isOffsetForced, key.forcedShift, key.isEstimate = es.isOffsetForced, es.forcedShift, es.isEstimate
		key.space.ExclusionSpace = nil
	}
	key.isTableCell, key.space.TableSectionData = space.TableSectionData != nil, nil
	key.space.BfcBlockOffset = layoutunit.LayoutUnit{}
	return key, true
}

// measureTextFit is the scale that fits the longest line of the block to its
// width, its Scale 0 without one. It lays out a copy of the block with no
// scaling, and without block fragmentation, so that the lines of all its
// fragments count. That layout stores no results and adds no scrollbars
// (BlockLayoutAlgorithm::LayoutInlineChild, core/layout/
// block_layout_algorithm.cc:676-700 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// from :660 @ feb46ee808abee961e9321277b70b55697d3f8ad).
//
// The scale is kept for the next layout of the block in the same space: a block
// in one that is measured is laid out in the measuring layout and in the real
// one, and would double the layouts of the blocks in it each time. In Blink the
// layout cache of the block answers for the second of the two (BlockNode::
// Layout, core/layout/block_node.cc:433-435, LayoutBox::CachedLayoutResult, and
// MeasureCache::Find, core/layout/measure_cache.cc:13-37 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). louis14 has no such cache: it keeps
// the scale and not the layout, for a space that is the same and not for one
// that gives the same sizes, and lays the block itself out again.
func (bla *BlockLayoutAlgorithm) measureTextFit() ParagraphScale {
	space := bla.space.CloneWithoutFragmentation()
	space.BreakToken, space.EarlyBreak = nil, nil
	key, isCacheable := newTextFitMeasureKey(bla.node, bla.boxType, space)
	if measured, ok := bla.ctx.textFitMeasures[key]; ok && isCacheable && measured.isCurrent() {
		return measured.scale
	}
	enableSideEffects := bla.ctx.DisableLayoutSideEffects()
	defer enableSideEffects()
	measuring := NewBlockLayoutAlgorithm(bla.ctx, bla.node, space)
	measuring.SetBoxType(bla.boxType)
	measuring.isMeasuringTextFit = true
	measuring.textFitMeasure = &textFitMeasure{scale: ParagraphScale{AdditionalPaintTimeScale: 1}, isNextStartOfParagraph: true}
	measuring.Layout()
	scale := measuring.textFitMeasure.scale
	if isCacheable {
		if bla.ctx.textFitMeasures == nil {
			bla.ctx.textFitMeasures = map[textFitMeasureKey]textFitMeasured{}
		}
		bla.ctx.textFitMeasures[key] = textFitMeasured{scale, appendAutoScrollbars(nil, bla.node)}
	}
	return scale
}

// measurePerBlockScale is the one scale that text-fit: consistent gives all
// lines of the block, and 1 for the other targets. Mirrors Blink's
// BlockLayoutAlgorithm::LayoutInlineChild (core/layout/
// block_layout_algorithm.cc:664-749 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :648-734 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (bla *BlockLayoutAlgorithm) measurePerBlockScale() ParagraphScale {
	none := ParagraphScale{1, 1}
	fit := bla.style.GetTextFit()
	if fit.Target() != css.TextFitConsistent {
		return none
	}
	if bla.textFitMeasure == nil {
		bla.textFitMeasure = &textFitMeasure{scale: bla.measureTextFit()}
	}
	scale := bla.textFitMeasure.scale
	if scale.Scale == 0 {
		return none
	}
	scale.Scale = restrictScale(scale.Scale, fit.Type() == css.TextFitGrow, fit, 1)
	if (scale.Scale < 1) != (fit.Type() == css.TextFitShrink) {
		return none
	}
	return scale
}

// LineFitter scales the text of a line to the width of its container. Mirrors
// blink::LineFitter (:383).
type LineFitter struct {
	fit       css.TextFit
	itemsData *InlineItemsData
	line      *LineInfo
	// availableInlineSize is the width of the container, textIndent the part
	// of it before the line. Blink has the indent in the width of the line
	// (LineInfo::ComputeWidth), and in neither of the sizes it takes the scale
	// from.
	availableInlineSize, textIndent float64
}

// remainingSpace is how much narrower the line is than its container.
func (f LineFitter) remainingSpace() float64 {
	return f.availableInlineSize - f.textIndent - f.line.Width
}

// scaleToFit is the scale of the part of the line that scales,
// flexibleTotalSize wide, that makes the line as wide as its container.
func (f LineFitter) scaleToFit(flexibleTotalSize float64) float32 {
	staticTotalSize := f.line.Width - flexibleTotalSize
	return float32(f.availableInlineSize-staticTotalSize) / float32(flexibleTotalSize)
}

// Fit scales the line by perBlockScale, the scale of all lines of the block,
// or by the scale that fits this line when that is 1
// (InlineLayoutAlgorithm::Layout, core/layout/inline/
// inline_layout_algorithm.cc:1377-1393 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (f LineFitter) Fit(perBlockScale ParagraphScale) {
	// The breaker reuses the LineInfo of the line before.
	f.line.textFitScale = nil
	if perBlockScale.Scale == 1 {
		perBlockScale = ParagraphScale{f.measureScale(), 1}
	}
	if scale := perBlockScale.Scale; scale != 1 && !math.IsInf(float64(scale), 0) {
		f.fitLine(perBlockScale)
	}
}

// measureScale is the scale that fits the line to its container under the
// per-line targets (LineFitter::MeasureScale, :397).
func (f LineFitter) measureScale() float32 {
	diff := f.remainingSpace()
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
			if !r.hasFixedSpacing() {
				flexibleTotalSize += r.hyphen.inlineSize
			}
		}
	}
	if flexibleTotalSize <= 0 {
		return 1
	}
	return restrictScale(f.scaleToFit(flexibleTotalSize), f.fit.Type() == css.TextFitGrow, f.fit, 1)
}

// fitLine scales the text of the line (LineFitter::FitLine, :457).
func (f LineFitter) fitLine(perBlockScale ParagraphScale) {
	for i := range f.line.Results {
		if f.line.Results[i].hasFixedSpacing() {
			f.fitLineWithFixedSpacing(perBlockScale)
			return
		}
	}
	f.scaleLine(paintTimeScale(float64(perBlockScale.Scale)))
}

// scaleLine gives the text of the line the scale (ScaleLine, :31).
func (f LineFitter) scaleLine(scale *TextFitScale) {
	f.line.textFitScale = scale
	for i := range f.line.Results {
		r := &f.line.Results[i]
		if !r.isScaledByTextFit() {
			continue
		}
		unscaled := r.scaledAdvance()
		r.textFitScale = scale
		f.line.Width += r.scaledAdvance() - unscaled
	}
}

// fitLineWithFixedSpacing sets the text of a line that has a fixed spacing in
// fonts of the scaled size (:475-556), and scales the painting too when the line
// does not fit then: the advances of louis14's fonts are linear in the font
// size, but the text that is shaped again takes the place of its hyphen too, and
// the scale is of a line without its text-indent.
func (f LineFitter) fitLineWithFixedSpacing(perBlockScale ParagraphScale) {
	grow := perBlockScale.Scale > 1
	fontScale := max(float64(perBlockScale.Scale), minimumFontScale)
	scale := &TextFitScale{Scale: 1, FontScale: fontScale}
	var flexibleTotalSize float64
	for i := range f.line.Results {
		r := &f.line.Results[i]
		if !r.isScaledByTextFit() {
			continue
		}
		unscaled := r.InlineSize
		r.textFitScale = scale
		if r.Item.Type != InlineItemText {
			continue
		}
		flexible := f.itemsData.flexibleInlineSize(r)
		_, size := r.textSpan()
		switch {
		case r.shapeResult == nil:
			r.InlineSize = size
		case fontScale == minimumFontScale:
			r.InlineSize = max(size-flexible, 0) / fontScale
		default:
			// Every text is shaped again (:501-515), which undoes the halving
			// of punctuation at the edges of a wrapped line.
			r.Style = withFixedSpacingDividedBy(r.EffectiveStyle(), fontScale)
			shaped := f.itemsData.shapeInStyle(r, r.Style, r.isStartOfParagraph)
			// apply scales the size: rounded here, its error would be too.
			shaped.size = shaped.result.Width()
			r.setText(shaped)
			if !r.hasFixedSpacing() {
				flexible = r.InlineSize
			}
		}
		// The hyphen keeps its size, in the font of the scaled size.
		r.hyphen.inlineSize /= fontScale
		flexibleTotalSize += scale.apply(flexible)
		f.line.Width += r.scaledAdvance() - unscaled
	}

	lineScale := perBlockScale.Scale
	paintScale := perBlockScale.AdditionalPaintTimeScale
	isPerLine := f.fit.Target() != css.TextFitConsistent
	if isPerLine && fontScale > minimumFontScale && math.Abs(f.remainingSpace()) >= textFitEpsilon {
		paintScale = f.scaleToFit(flexibleTotalSize)
	}
	if paintScale != 1 {
		paintScale = restrictScale(paintScale, grow, f.fit, perBlockScale.Scale)
		if isPerLine {
			lineScale *= paintScale
		} else {
			// The line gets the last scale, not the product (:533-539).
			lineScale = paintScale
		}
		f.scaleLine(&TextFitScale{Scale: float64(paintScale), FontScale: fontScale})
	}
	f.line.textFitScale = paintTimeScale(float64(lineScale))
}

// boxTextFitScales is the scale of the metrics of the inline box that each of
// line.Results opens or is right in, nil on a line that is not scaled. A box
// has the scale of the first text right in it, not in a box in it, and none
// without one (FindTextScale, core/layout/inline/inline_item_result.cc:116-142
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The line box, and an inline box
// that is open from an earlier line, has the line's
// (InlineLayoutStateStack::OnBeginPlaceItems).
func (line *LineInfo) boxTextFitScales() []*TextFitScale {
	if line.textFitScale == nil {
		return nil
	}
	const lineBox = -1
	scales := make([]*TextFitScale, len(line.Results))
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
			scales[i] = line.textFitScale
		} else {
			scales[i] = scales[box]
		}
	}
	return scales
}

// boxTextFitScale is scales[i], and no scale when scales is nil.
func boxTextFitScale(scales []*TextFitScale, i int) *TextFitScale {
	if scales == nil {
		return nil
	}
	return scales[i]
}

// scaledTextFragmentMetrics is textFragmentMetrics at a text-fit scale.
func scaledTextFragmentMetrics(style *css.Style, fonts text.FontConfig, wdm WritingDirectionMode, centralBaseline bool, scale *TextFitScale) (ascent, height float64) {
	ascent, height = textFragmentMetrics(scale.scaledFontStyle(style), fonts, wdm, centralBaseline)
	if scale == nil || scale.Scale == 1 {
		return ascent, height
	}
	scaled := scale.applyToFont(text.FontHeight{Ascent: ascent, Descent: height - ascent}, centralBaseline)
	return scaled.Ascent, scaled.LineHeight()
}
