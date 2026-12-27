package layout

import (
	"math"
	"slices"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
)

// lineWidths are the inline sizes there are for the lines of a paragraph, as
// estimated before the lines are broken: the first lines may be beside floats.
// Mirrors Blink's LineWidths (core/layout/inline/line_widths.{h,cc} @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and
// feb46ee808abee961e9321277b70b55697d3f8ad, the same lines).
type lineWidths struct {
	// numExcludedLines is the number of first lines of excludedWidth; the
	// others are of defaultWidth.
	numExcludedLines            int
	defaultWidth, excludedWidth layoutunit.LayoutUnit
}

// at returns the inline size of the line at index (line_widths.h:48-53).
func (w lineWidths) at(index int) layoutunit.LayoutUnit {
	if index < w.numExcludedLines {
		return w.excludedWidth
	}
	return w.defaultWidth
}

// newLineWidths returns the widths of the lines from the start of the text that
// lb breaks, where opportunities are what the leading floats leave. ok is false
// where they can not be told before the lines are laid out: the floats end in
// steps, or the lines may differ in height, for which hasOutsideMarker is whether
// the first line gets an outside list marker (LineWidths::Set, line_widths.cc:
// 15-153).
//
// Not mirrored: "HasShapeExclusions" (:29), since louis14 has no shape-outside.
func newLineWidths(lb *LineBreaker, opportunities []lineOpportunity, hasOutsideMarker bool) (w lineWidths, ok bool) {
	size := func(o lineOpportunity) layoutunit.LayoutUnit { return layoutunit.FromFloat64Round(o.inlineSize()) }
	if len(opportunities) == 0 || len(opportunities) > 2 {
		return w, false
	}
	first, last := opportunities[0], opportunities[len(opportunities)-1]
	w.defaultWidth = size(last)
	if len(opportunities) == 1 && !lb.itemsData.hasFloats {
		return w, true
	}
	if hasOutsideMarker {
		return w, false // An item in Blink, which may make its line higher (:106-112).
	}
	lineHeight, ok := uniformLineHeight(lb)
	if !ok || len(opportunities) == 1 {
		return w, ok
	}
	if lineHeight <= 0 {
		return w, false
	}
	// "Use the float division because `LayoutUnit::operator/` doesn't have enough
	// precision" (:145-148).
	excluded := layoutunit.FromFloat64Round(last.blockStart - first.blockStart).Float64()
	lineHeight = layoutunit.FromFloat64Round(lineHeight).Float64()
	w.numExcludedLines = int(min(math.Ceil(float64(float32(excluded)/float32(lineHeight))), math.MaxInt32))
	w.excludedWidth = size(first)
	return w, true
}

// uniformLineHeight returns the height of the lines of the text that lb breaks,
// if nothing in it makes one line higher than the others or is a float after
// the start of the text (:31-118, :133).
func uniformLineHeight(lb *LineBreaker) (lineHeight float64, ok bool) {
	data := lb.itemsData
	blockStyle := data.ContainerStyle
	states := InlineLayoutStateStack{fonts: lb.fonts, centralBaseline: lb.space.WritingDirection.UsesCentralBaselineWithStyle(blockStyle)}
	lineBox, _ := states.textMetricsOf(blockStyle)
	primaryFont := resolvePrimaryFontPath(blockStyle, lb.fonts)

	isEmptySoFar := true
	for _, item := range data.Items {
		switch item.Type {
		case InlineItemText:
			if item.StartOffset == item.EndOffset || item.TextShapeResult == nil {
				break
			}
			usedFonts := item.TextShapeResult.UsedFonts()
			if item.Style.GetUsedFontSize() == blockStyle.GetUsedFontSize() &&
				!slices.ContainsFunc(usedFonts, func(font string) bool { return font != primaryFont }) {
				break // HasFallbackFonts, :62-67
			}
			if metrics := states.textMetricsWithUsedFonts(item.Style, usedFonts); metrics.Ascent > lineBox.Ascent || metrics.Descent > lineBox.Descent {
				return 0, false
			}
		case InlineItemOpenTag:
			if item.Style != nil && item.Style.GetVerticalAlign() != css.VerticalAlignBaseline {
				return 0, false
			}
		case InlineItemFloat:
			if !isEmptySoFar {
				return 0, false
			}
		case InlineItemAtomicInline, InlineItemBlockInInline:
			return 0, false
		}
		isEmptySoFar = isEmptySoFar && lb.isEmptyResult(&InlineItemResult{Item: item, TextStart: item.StartOffset, TextEnd: item.EndOffset})
	}
	return lineBox.LineHeight(), true
}
