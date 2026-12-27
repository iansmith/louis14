package layout

import (
	"strings"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/text"
	"louis14/pkg/wtf"
)

// The line numbers here are of core/layout/inline/text_auto_space.cc, or of
// text_auto_space.h where it says so, @ feb46ee808abee961e9321277b70b55697d3f8ad.

// textAutoSpace puts the gaps of text-autospace into the shape results of the
// items of an inline formatting context (TextAutoSpace, text_auto_space.h).
type textAutoSpace struct {
	mayApply bool
}

// newTextAutoSpace finds out whether data can have a gap: whether a text item
// has a value other than no-autospace, and there is a character that has a gap
// beside others (text_auto_space.h:60-75). The items come first here: few texts have a value,
// and the others need no scan.
func newTextAutoSpace(data *InlineItemsData) textAutoSpace {
	for _, item := range data.Items {
		if item.Type == InlineItemText && item.Style != nil && item.Style.GetTextAutospace() != css.TextAutospaceNoAutospace {
			return textAutoSpace{strings.ContainsFunc(data.TextContent, text.MayNeedEastAsianSpacing)}
		}
	}
	return textAutoSpace{}
}

// applyIfNeeded puts the gaps into the TextShapeResults of the items of data,
// which shaper made (ApplyIfNeeded,
// text_auto_space.h:45).
func (a textAutoSpace) applyIfNeeded(data *InlineItemsData, shaper *itemShaper) {
	if a.mayApply {
		a.apply(data, shaper)
	}
}

// apply is TextAutoSpace::Apply (:242-311). The text is the
// one with the bidi controls, as Blink's is: a control is neither wide nor
// narrow, so there is no gap over it.
func (textAutoSpace) apply(data *InlineItemsData, shaper *itemShaper) {
	content := shaper.contentWithControls()
	annotations := shaper.rubyAnnotations
	isChinese := data.ContainerStyle != nil && isMacrolanguageChinese(data.ContainerStyle.Locale())
	lastType, isLastWide := text.EastAsianSpacingOther, false
	var applier *spacingApplier
	for offset := 0; offset < len(content); {
		// Blink puts a mark in place of each character of an annotation
		// (MaskRubyAnnotations, :45-76), and skips it as one.
		if len(annotations) > 0 && offset >= annotations[0].Start {
			offset = max(offset, annotations[0].End)
			annotations = annotations[1:]
			continue
		}
		c, size := utf8.DecodeRuneInString(content[offset:])
		if wtf.IsGcMark(c) {
			offset += size
			continue
		}
		spacingType := text.GetEastAsianSpacingType(c)
		isWide := spacingType == text.EastAsianSpacingWide
		if isWide || isLastWide {
			spacingType = resolveConditional(spacingType, isChinese)
			lastType = resolveConditional(lastType, isChinese)
			if isLastWide && spacingType == text.EastAsianSpacingNarrow || isWide && lastType == text.EastAsianSpacingNarrow {
				if applier == nil {
					applier = newSpacingApplier(offset, data.Items, shaper)
				} else {
					applier.insertSpaceBefore(offset)
				}
				if applier.isDisabled {
					offset = applier.itemEndOffset
					lastType, isLastWide = text.EastAsianSpacingOther, false
					continue
				}
			}
		}
		lastType, isLastWide = spacingType, isWide
		offset += size
	}
	if applier != nil {
		applier.applyIfNeeded(applier.item())
	}
}

// resolveConditional resolves the type of the characters that are narrow in
// Chinese only (ResolveConditional, :30-37).
func resolveConditional(t text.EastAsianSpacingType, isChinese bool) text.EastAsianSpacingType {
	switch {
	case t != text.EastAsianSpacingConditional:
		return t
	case isChinese:
		return text.EastAsianSpacingNarrow
	}
	return text.EastAsianSpacingOther
}

// rubyAnnotationRanges returns the parts of the text of data, in order, that
// Blink masks: the annotations, and the bidi controls of the ruby columns. A
// formatting context without an annotation has none (MaskRubyAnnotations,
// :45-76, if InlineNodeData::HasRuby). In Blink the items of a column have its
// controls. Here these are beside the items, which only tell while the text has
// them, before StripBidiControls.
func (data *InlineItemsData) rubyAnnotationRanges() []TextOffsetRange {
	var ranges []TextOffsetRange
	hasRuby, nestingLevel, start := false, 0, 0
	for _, item := range data.Items {
		isTag := item.Type == InlineItemOpenTag || item.Type == InlineItemCloseTag
		isRubyTextTag := isTag && item.Style != nil && item.Style.IsInlineRubyText()
		switch {
		case isRubyTextTag && item.Type == InlineItemOpenTag:
			hasRuby = true
			if nestingLevel == 0 {
				start = item.StartOffset
			}
			nestingLevel++
		case isRubyTextTag:
			nestingLevel--
			if nestingLevel == 0 {
				ranges = append(ranges, TextOffsetRange{start, item.EndOffset})
			}
		case nestingLevel > 0:
			// It is in the range of the annotation.
		case item.Type == InlineItemOpenRubyColumn:
			ranges = append(ranges, TextOffsetRange{item.StartOffset - bidiControlSize, item.EndOffset})
		case item.Type == InlineItemCloseRubyColumn:
			ranges = append(ranges, TextOffsetRange{item.StartOffset, item.EndOffset + bidiControlSize})
		}
	}
	if !hasRuby {
		return nil
	}
	return ranges
}

// spacingApplier keeps the item that has the last gap, and the gaps of it that
// are not in its result yet (SpacingApplier, :87-238). Its offsets are in the
// text with the bidi controls.
type spacingApplier struct {
	shaper *itemShaper
	items  []*InlineItem
	index  int
	// ignoreRubyAnnotation is whether the text has annotations.
	ignoreRubyAnnotation bool

	itemEndOffset              int
	isDisabled, isLastDisabled bool
	// style is the last one that didChangeItem looked at.
	style              *css.Style
	isDisabledByStyle  bool
	offsetsWithSpacing []text.OffsetWithSpacing
}

// newSpacingApplier returns the applier with a gap before offset (:92-119).
func newSpacingApplier(offset int, items []*InlineItem, shaper *itemShaper) *spacingApplier {
	a := &spacingApplier{shaper: shaper, items: items, ignoreRubyAnnotation: len(shaper.rubyAnnotations) > 0}
	a.didChangeItem()
	for !a.isFirstItemFor(offset) {
		a.advanceItem()
	}
	if !a.isDisabled && !a.isOffsetDisabled(offset) {
		a.insertSpaceBefore(offset)
	}
	return a
}

// isFirstItemFor reports whether the applier starts with the item for a gap
// before offset (:104-117).
func (a *spacingApplier) isFirstItemFor(offset int) bool {
	item := a.item()
	switch {
	case offset > a.itemEndOffset:
		return false
	case !a.ignoreRubyAnnotation:
		return true
	}
	// The markers of the ruby columns have no characters.
	return item.StartOffset < item.EndOffset && (offset < a.itemEndOffset || item.Type == InlineItemText)
}

func (a *spacingApplier) item() *InlineItem { return a.items[a.index] }

// isOffsetDisabled reports whether offset is between an item without gaps and
// the current one (:123).
func (a *spacingApplier) isOffsetDisabled(offset int) bool {
	return a.isLastDisabled && offset == a.shaper.offsetWithControls(a.item().StartOffset)
}

// insertSpaceBefore adds a gap before offset, which is in the item or after it
// (:129-161).
func (a *spacingApplier) insertSpaceBefore(offset int) {
	if offset < a.itemEndOffset {
		a.addOffset(offset)
		return
	}
	// A gap between two items is that of the first one if it is left-to-right.
	lastItem := a.item()
	isOffsetForLastItem := offset == a.itemEndOffset && lastItem.Direction() == DirectionLTR
	// The next item can be one without gaps.
	for offset >= a.itemEndOffset {
		a.advanceItem()
	}
	isOffsetDisabled := a.isDisabled || a.isOffsetDisabled(offset)
	if isOffsetForLastItem && !isOffsetDisabled {
		a.addOffset(offset)
	}
	a.applyIfNeeded(lastItem)
	if !isOffsetForLastItem && !isOffsetDisabled {
		a.addOffset(offset)
	}
}

func (a *spacingApplier) addOffset(offset int) {
	a.offsetsWithSpacing = append(a.offsetsWithSpacing, text.OffsetWithSpacing{Offset: a.shaper.offsetWithoutControls(offset)})
}

// applyIfNeeded puts the gaps so far into the result of item, in its font
// (ApplyIfNeeded and Apply, :163-188). It changes the result: shapeText has
// just made it, and nothing else has it.
func (a *spacingApplier) applyIfNeeded(item *InlineItem) {
	a.shaper.applyTextAutoSpacing(item.TextShapeResult, a.offsetsWithSpacing, item.Style)
	a.offsetsWithSpacing = a.offsetsWithSpacing[:0]
}

func (a *spacingApplier) advanceItem() {
	a.isLastDisabled = a.isDisabled
	a.index++
	a.didChangeItem()
}

// didChangeItem finds out whether the item can have gaps (:194-223). Blink's
// check for an item without a LayoutObject is for the bidi controls, which are
// no items here.
func (a *spacingApplier) didChangeItem() {
	item := a.item()
	if item.StartOffset == item.EndOffset {
		a.itemEndOffset = a.shaper.offsetWithControls(item.EndOffset)
		if a.ignoreRubyAnnotation {
			a.isDisabled = false
		}
		return
	}
	a.itemEndOffset = a.shaper.endWithControls(item.EndOffset)
	if item.TextShapeResult == nil || item.Style == nil {
		a.isDisabled = true
		return
	}
	if item.Style != a.style {
		a.style = item.Style
		a.isDisabledByStyle = a.style.GetTextAutospace() != css.TextAutospaceNormal ||
			// The narrow characters are Other upright
			// (https://drafts.csswg.org/css-text-4/#non-ideographic-letters).
			a.style.ComputeFontOrientation() == css.FontOrientationVerticalUpright
	}
	a.isDisabled = a.isDisabledByStyle
}

// applyTextAutoSpacing puts gaps as wide as those of style into result at
// offsets, if there are any.
func (s *itemShaper) applyTextAutoSpacing(result *text.ShapeResult, offsets []text.OffsetWithSpacing, style *css.Style) {
	if len(offsets) == 0 {
		return
	}
	spacing := s.textAutoSpaceInlineSize(style)
	for i := range offsets {
		offsets[i].Spacing = spacing
	}
	result.ApplyTextAutoSpacing(offsets)
}

// textAutoSpaceInlineSize is the width of a gap in style, measured once.
func (s *itemShaper) textAutoSpaceInlineSize(style *css.Style) float64 {
	spacing, ok := s.autoSpaceSizes[style]
	if !ok {
		f := s.fontOf(style)
		spacing = f.font.TextAutoSpaceInlineSize(f.description)
		if s.autoSpaceSizes == nil {
			s.autoSpaceSizes = map[*css.Style]float64{}
		}
		s.autoSpaceSizes[style] = spacing
	}
	return spacing
}
