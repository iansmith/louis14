package layout

import (
	"slices"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
)

// ComputeGridInlineMinMax returns the table grid's min/max inline-sizes,
// border-box with undistributableSpace added: the sum of the column
// constraints, the max raised by the column percentages, whose estimates
// are 32-bit floats cut to a LayoutUnit. Mirrors Blink's
// ComputeGridInlineMinMax (table/table_layout_utils.cc:1746-1827 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func ComputeGridInlineMinMax(node *LayoutInputNode, columnConstraints *TableTypesColumns, undistributableSpace float64, isFixedLayout, isLayoutPass bool) MinMaxSizes {
	var minMax MinMaxSizes
	// Minimum total size estimate based on a column's max inline-size and
	// percent.
	percentMaxSizeEstimate := 0.0
	// Sum of the max inline-sizes of the non-percentage columns.
	nonPercentMaxSizeSum := 0.0
	percentSum := float32(0)
	for _, column := range columnConstraints.Data {
		// In fixed layout, a constrained column's minimum is its maximum.
		if isFixedLayout && column.IsFixed() {
			minMax.MinContent += column.MaxInlineSize
		} else {
			minMax.MinContent += column.MinInlineSize
		}
		if column.HasPercent && column.Percent > 0 {
			if column.MaxInlineSize > 0 {
				estimate := layoutUnitFromFloat(100 / float32(column.Percent) * float32(column.MaxInlineSize-column.PercentBorderPadding))
				percentMaxSizeEstimate = max(percentMaxSizeEstimate, estimate)
			}
		} else {
			nonPercentMaxSizeSum += column.MaxInlineSize
		}
		minMax.MaxContent += column.MaxInlineSize
		if column.HasPercent {
			percentSum += float32(column.Percent)
		}
	}
	percentSum = min(percentSum, 100)

	// The table's max inline-size follows from the total column
	// percentage and the non-percentage columns' max inline-sizes.
	if percentSum > 0 && AllowColumnPercentages(node, isLayoutPass) {
		sizeFromPercentAndFixed := 0.0
		if nonPercentMaxSizeSum != 0 {
			if percentSum == 100 {
				sizeFromPercentAndFixed = kTableMaxInlineSize
			} else {
				sizeFromPercentAndFixed = layoutUnitFromFloat(100 / (100 - percentSum) * float32(nonPercentMaxSizeSum))
			}
		}
		minMax.MaxContent = max(minMax.MaxContent, sizeFromPercentAndFixed, percentMaxSizeEstimate)
	}

	minMax.MaxContent = max(minMax.MinContent, minMax.MaxContent)
	minMax.MinContent += undistributableSpace
	minMax.MaxContent += undistributableSpace
	return minMax
}

// AllowColumnPercentages reports whether the table's column percentages
// count toward its inline-size: never under width: max-content, always in
// the layout pass, and while sizing intrinsically only outside table
// cells, flexboxes and grids. Mirrors Blink's
// TableNode::AllowColumnPercentages (table/table_node.cc:63-84 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), walking the layout input
// tree's parents where Blink walks containing blocks.
func AllowColumnPercentages(table *LayoutInputNode, isLayoutPass bool) bool {
	if hasMaxContentInlineSize(table.Style()) {
		return false
	}
	if isLayoutPass {
		return true
	}
	for block := table.Parent(); block != nil; block = block.Parent() {
		style := block.Style()
		if style == nil {
			continue
		}
		switch style.GetDisplay() {
		case css.DisplayTableCell, css.DisplayFlex, css.DisplayInlineFlex, css.DisplayGrid, css.DisplayInlineGrid:
			return false
		}
	}
	return true
}

// hasMaxContentInlineSize reports whether a table's inline size is
// max-content (Length::HasMaxContent, platform/geometry/length.h:304 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func hasMaxContentInlineSize(style *css.Style) bool {
	v, _ := style.Get(logicalInlineSizeProperty(NewWritingDirectionMode(style)))
	return strings.EqualFold(strings.TrimSpace(v), "max-content")
}

// cellPercentageInlineSize returns a cell's or column's percentage
// inline-size in the table's writing mode, capped by a percentage
// max-inline-size: the percentage part of Blink's InlineSizesFromStyle
// (table/table_layout_algorithm_types.cc:62-74 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func cellPercentageInlineSize(style *css.Style, tableWD WritingDirectionMode) (float64, bool) {
	prop := logicalInlineSizeProperty(tableWD)
	percent, ok := cellPercentage(style, prop)
	if !ok {
		percent, ok = calcPercentWithZeroPixels(style, prop)
	}
	if !ok {
		return 0, false
	}
	if maxPercent, ok := cellPercentage(style, "max-"+prop); ok {
		percent = min(percent, maxPercent)
	}
	return percent, true
}

// cellPercentage returns the value of prop when it is a percentage
// (Length::IsPercent): a literal, or a math function of percentages alone,
// which is 0 when it is below 0 (CSSMathFunctionValue::ComputePercentage,
// core/css/css_math_function_value.cc:116-124 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func cellPercentage(style *css.Style, prop string) (float64, bool) {
	v, _ := style.Get(prop)
	if !strings.Contains(v, "%") {
		return 0, false
	}
	stream := css.NewCSSParserTokenStream(v)
	stream.ConsumeWhitespace()
	percent := css.ConsumePercent(stream, css.ValueRangeNonNegative)
	if percent == nil || !stream.AtEnd() {
		return 0, false
	}
	return percent.GetValueIfKnown()
}

// calcPercentWithZeroPixels returns the percentage of prop's calc(), when
// it is a linear calc() whose pixel part is 0, as Blink reads
// GetPixelsAndPercent for a calc() that is not an expression: resolved
// against a 0 base it is its pixels, against a 100 base its pixels plus its
// percent. Blink reads the percent as written, also when it is below 0.
func calcPercentWithZeroPixels(style *css.Style, prop string) (float64, bool) {
	v, _ := style.Get(prop)
	if !strings.HasPrefix(strings.TrimSpace(v), "calc(") || !css.IsMathFunctionWithPercent(v) {
		return 0, false
	}
	pixels, ok := style.ResolveLengthPercentage(prop, 0)
	if !ok || pixels != 0 {
		return 0, false
	}
	return style.ResolveLengthPercentage(prop, 100)
}

// Width-distribution guesses (css-tables-3 #width-distribution-algorithm).
const (
	tableMinGuess = iota
	tablePercentageGuess
	tableSpecifiedGuess
	tableMaxGuess
	tableAboveMax
)

// ensureDistributableColumnExists makes the first column of columnSpan, those
// a colspan cell spans, not mergeable, so that the cell has a column to size:
// the first that is not collapsed, if there is one. Mirrors Blink's
// EnsureDistributableColumnExists (table/table_layout_utils.cc:33-83 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func ensureDistributableColumnExists(columnSpan []TableTypesColumn) {
	first := slices.IndexFunc(columnSpan, func(c TableTypesColumn) bool { return !c.IsCollapsed })
	columnSpan[max(first, 0)].IsMergeable = false
}

// DistributeInlineSizeToComputedInlineSizeAuto distributes targetInlineSize
// to the columns of columnSpan, returning each column's inline-size, by the
// css-tables-3 width distribution algorithm: the min, percentage, specified
// and max guesses, then growth above max. A mergeable column gets 0.
// treatTargetSizeAsConstrained lets a target above every max grow fixed
// columns. Mirrors Blink's DistributeInlineSizeToComputedInlineSizeAuto
// (table/table_layout_utils.cc:466-777 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func DistributeInlineSizeToComputedInlineSizeAuto(targetInlineSize float64, columnSpan []TableTypesColumn, treatTargetSizeAsConstrained bool) []float64 {
	var percentColumnsCount, fixedColumnsCount, autoColumnsCount int
	var guessSizes, guessSizeTotalIncreases [tableAboveMax]float64
	totalPercent := float32(0)
	totalAutoMaxInlineSize, totalFixedMaxInlineSize := 0.0, 0.0

	for _, column := range columnSpan {
		switch {
		case column.IsMergeable: // Ignored
		case column.HasPercent:
			percentColumnsCount++
			totalPercent += float32(column.Percent)
			percentInlineSize := column.ResolvePercentInlineSize(targetInlineSize)
			guessSizes[tableMinGuess] += column.MinInlineSize
			guessSizes[tablePercentageGuess] += percentInlineSize
			guessSizes[tableSpecifiedGuess] += percentInlineSize
			guessSizes[tableMaxGuess] += percentInlineSize
			guessSizeTotalIncreases[tablePercentageGuess] += percentInlineSize - column.MinInlineSize
		case column.IsConstrained: // Fixed column
			fixedColumnsCount++
			totalFixedMaxInlineSize += column.MaxInlineSize
			guessSizes[tableMinGuess] += column.MinInlineSize
			guessSizes[tablePercentageGuess] += column.MinInlineSize
			guessSizes[tableSpecifiedGuess] += column.MaxInlineSize
			guessSizes[tableMaxGuess] += column.MaxInlineSize
			guessSizeTotalIncreases[tableSpecifiedGuess] += column.MaxInlineSize - column.MinInlineSize
		default: // Auto column
			autoColumnsCount++
			totalAutoMaxInlineSize += column.MaxInlineSize
			guessSizes[tableMinGuess] += column.MinInlineSize
			guessSizes[tablePercentageGuess] += column.MinInlineSize
			guessSizes[tableSpecifiedGuess] += column.MinInlineSize
			guessSizes[tableMaxGuess] += column.MaxInlineSize
			guessSizeTotalIncreases[tableMaxGuess] += column.MaxInlineSize - column.MinInlineSize
		}
	}

	computedSizes := make([]float64, len(columnSpan))
	// Distribution never makes a column narrower than its min inline-size.
	targetInlineSize = max(targetInlineSize, guessSizes[tableMinGuess])

	startingGuess := tableAboveMax
	for i := tableMinGuess; i != tableAboveMax; i++ {
		if guessSizes[i] >= targetInlineSize {
			startingGuess = i
			break
		}
	}

	// grow gives the columns grow selects their share of distributable,
	// in proportion to weight(column) (evenly when the weights sum to 0),
	// added to base(column). A share is a LayoutUnit, rounded down
	// (LayoutUnit::MulDiv), and the last of them takes the remainder.
	// Other columns get other(column), mergeable ones nothing.
	grow := func(distributable float64, selects func(TableTypesColumn) bool, weight, base, other func(TableTypesColumn) float64, totalWeight float64, count int) {
		remainingDeficit := distributable
		last := -1
		for i, column := range columnSpan {
			if column.IsMergeable {
				continue
			}
			if !selects(column) {
				computedSizes[i] = other(column)
				continue
			}
			last = i
			var delta float64
			if totalWeight > 0 {
				delta = distributable * weight(column) / totalWeight
			} else {
				delta = distributable / float64(count)
			}
			delta = layoutunit.FromFloat64Trunc(delta).Float64()
			remainingDeficit -= delta
			computedSizes[i] = base(column) + delta
		}
		if remainingDeficit != 0 && last >= 0 {
			computedSizes[last] += remainingDeficit
		}
	}
	minSize := func(c TableTypesColumn) float64 { return c.MinInlineSize }
	maxSize := func(c TableTypesColumn) float64 { return c.MaxInlineSize }
	percentSize := func(c TableTypesColumn) float64 { return c.ResolvePercentInlineSize(targetInlineSize) }
	isPercent := func(c TableTypesColumn) bool { return c.HasPercent }
	isFixed := func(c TableTypesColumn) bool { return !c.HasPercent && c.IsConstrained }
	isAuto := func(c TableTypesColumn) bool { return !c.HasPercent && !c.IsConstrained }

	switch startingGuess {
	case tableMinGuess:
		// All columns are their min inline-size.
		for i, column := range columnSpan {
			if !column.IsMergeable {
				computedSizes[i] = column.MinInlineSize
			}
		}
	case tablePercentageGuess:
		// Percent columns grow in proportion to their percentage size
		// above their min; the others get their min.
		grow(targetInlineSize-guessSizes[tableMinGuess], isPercent,
			func(c TableTypesColumn) float64 { return percentSize(c) - c.MinInlineSize }, minSize, minSize,
			guessSizeTotalIncreases[tablePercentageGuess], percentColumnsCount)
	case tableSpecifiedGuess:
		// Fixed columns grow; auto columns get their min, percent columns
		// their percentage size.
		grow(targetInlineSize-guessSizes[tablePercentageGuess], isFixed,
			func(c TableTypesColumn) float64 { return c.MaxInlineSize - c.MinInlineSize }, minSize,
			func(c TableTypesColumn) float64 {
				if c.HasPercent {
					return percentSize(c)
				}
				return c.MinInlineSize
			},
			guessSizeTotalIncreases[tableSpecifiedGuess], fixedColumnsCount)
	case tableMaxGuess:
		// Auto columns grow; fixed columns get their max, percent columns
		// their percentage size. An exact match gives every auto column
		// its max, avoiding rounding that could wrap a line.
		isExactMatch := targetInlineSize == guessSizes[tableMaxGuess]
		growsAuto := func(c TableTypesColumn) bool { return isAuto(c) && !isExactMatch }
		grow(targetInlineSize-guessSizes[tableSpecifiedGuess], growsAuto,
			func(c TableTypesColumn) float64 { return c.MaxInlineSize - c.MinInlineSize }, minSize,
			func(c TableTypesColumn) float64 {
				if c.HasPercent {
					return percentSize(c)
				}
				return c.MaxInlineSize
			},
			guessSizeTotalIncreases[tableMaxGuess], autoColumnsCount)
	case tableAboveMax:
		distributable := targetInlineSize - guessSizes[tableMaxGuess]
		percentOrMax := func(c TableTypesColumn) float64 {
			if c.HasPercent {
				return percentSize(c)
			}
			return c.MaxInlineSize
		}
		switch {
		case autoColumnsCount > 0:
			// Grow the auto columns.
			grow(distributable, isAuto, maxSize, maxSize, percentOrMax, totalAutoMaxInlineSize, autoColumnsCount)
		case fixedColumnsCount > 0 && treatTargetSizeAsConstrained:
			// Grow the fixed columns.
			grow(distributable, isFixed, maxSize, maxSize, percentOrMax, totalFixedMaxInlineSize, fixedColumnsCount)
		case percentColumnsCount > 0:
			// Only percent columns remain: each grows past its percentage
			// size in proportion to its percent; the rest stay 0. The
			// shares are 32-bit floats, and a last column that is also the
			// first does not take the remainder (:747-775).
			remainingDeficit := distributable
			last := 0
			for i, column := range columnSpan {
				if column.IsMergeable || !column.HasPercent {
					continue
				}
				last = i
				var delta float64
				if totalPercent != 0 {
					delta = layoutUnitFromFloat(float32(distributable) * float32(column.Percent) / totalPercent)
				} else {
					delta = layoutunit.FromFloat64Trunc(distributable / float64(percentColumnsCount)).Float64()
				}
				remainingDeficit -= delta
				computedSizes[i] = percentSize(column) + delta
			}
			if last != 0 {
				computedSizes[last] += remainingDeficit
			}
		}
	}
	return computedSizes
}

// RowBaselineTabulator gathers a row's baseline from its cells: the
// largest ascent and descent of the baseline-aligned cells with a baseline,
// or, when there are none, the smallest block-end border and padding of the
// cells, the baseline then being the row's content end. Mirrors Blink's
// RowBaselineTabulator (table/table_layout_utils.cc:1680-1733 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), less the
// percentage-descendant tracking louis14 has no use for.
type RowBaselineTabulator struct {
	maxCellAscent, maxCellDescent float64
	hasMaxCellAscent              bool
	fallbackCellDescent           float64
	hasFallbackCellDescent        bool
}

// ProcessCell adds a cell's measured fragment: its block size, its first
// baseline (hasBaseline), the block-end border and padding, whether it has
// in-flow content (Blink's HasDescendantsForTablePart), its content
// alignment, and whether it spans rows (which then adds no descent).
func (t *RowBaselineTabulator) ProcessCell(blockSize, baseline float64, hasBaseline bool, blockEndBorderPadding float64, hasDescendants bool, align BlockContentAlignment, isRowspanned bool) {
	if align == BlockContentAlignmentBaseline && hasDescendants && hasBaseline {
		if !t.hasMaxCellAscent || baseline > t.maxCellAscent {
			t.maxCellAscent = baseline
		}
		// A row-spanning cell adds no descent (it stays 0 if it is the
		// first).
		if !isRowspanned && (!t.hasMaxCellAscent || blockSize-baseline > t.maxCellDescent) {
			t.maxCellDescent = blockSize - baseline
		}
		t.hasMaxCellAscent = true
	}
	// css-tables-3 #row-layout: "If there is no such line box or
	// table-row, the baseline is the bottom of content edge of the cell box."
	if !t.hasMaxCellAscent {
		if !t.hasFallbackCellDescent || blockEndBorderPadding < t.fallbackCellDescent {
			t.fallbackCellDescent = blockEndBorderPadding
		}
		t.hasFallbackCellDescent = true
	}
}

// ComputeRowBlockSize grows maxCellBlockSize to fit the baseline-aligned
// cells' largest ascent plus largest descent.
func (t *RowBaselineTabulator) ComputeRowBlockSize(maxCellBlockSize float64) float64 {
	if t.hasMaxCellAscent {
		return max(maxCellBlockSize, t.maxCellAscent+t.maxCellDescent)
	}
	return maxCellBlockSize
}

// ComputeBaseline returns the row's baseline for a row rowBlockSize tall;
// an empty row's is its top.
func (t *RowBaselineTabulator) ComputeBaseline(rowBlockSize float64) float64 {
	if t.hasMaxCellAscent {
		return t.maxCellAscent
	}
	if t.hasFallbackCellDescent {
		return max(0, rowBlockSize-t.fallbackCellDescent)
	}
	return 0
}

// SynchronizeAssignableTableInlineSizeAndColumns distributes the
// assignable table inline size to the columns, by the fixed or the auto
// layout algorithm; the column sizes then sum to it. Mirrors Blink's
// SynchronizeAssignableTableInlineSizeAndColumns (table/
// table_layout_utils.cc:1849-1864 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func SynchronizeAssignableTableInlineSizeAndColumns(assignableTableInlineSize float64, isFixedLayout bool, columnConstraints *TableTypesColumns) []float64 {
	if len(columnConstraints.Data) == 0 {
		return nil
	}
	if isFixedLayout {
		return SynchronizeAssignableTableInlineSizeAndColumnsFixed(assignableTableInlineSize, columnConstraints)
	}
	return DistributeInlineSizeToComputedInlineSizeAuto(assignableTableInlineSize, columnConstraints.Data, true)
}

// SynchronizeAssignableTableInlineSizeAndColumnsFixed distributes a
// fixed-layout table's inline size: fixed columns get their width, scaled
// up to fill the space the percentage columns leave when there are no auto
// columns and down when they overflow the table; percentage columns get
// their share of the table, scaled the same way; auto columns share the
// rest equally, and zero-width constrained columns only when every column
// is one; the last column sized takes the rounding error. Mirrors Blink's
// SynchronizeAssignableTableInlineSizeAndColumnsFixed (table/
// table_layout_utils.cc:776-923 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func SynchronizeAssignableTableInlineSizeAndColumnsFixed(targetInlineSize float64, columnConstraints *TableTypesColumns) []float64 {
	// Columns of width 0 are treated as auto by all browsers.
	treatAsFixed := func(c TableTypesColumn) bool { return c.IsFixed() && c.MaxInlineSize != 0 }
	isZeroInlineSizeConstrained := func(c TableTypesColumn) bool { return c.IsConstrained && c.MaxInlineSize == 0 }

	data := columnConstraints.Data
	var percentCount, autoCount, fixedCount, zeroCount int
	var totalPercent, totalFixed, assigned float64
	for _, c := range data {
		switch {
		case c.HasPercent:
			percentCount++
			totalPercent += c.ResolvePercentInlineSize(targetInlineSize)
		case treatAsFixed(c):
			fixedCount++
			totalFixed += c.MaxInlineSize
		case isZeroInlineSizeConstrained(c):
			zeroCount++
		default:
			autoCount++
		}
	}
	sizes := make([]float64, len(data))
	last := -1

	// Fixed columns grow if there are no auto columns, into the space the
	// percentage columns leave.
	if fixedCount > 0 {
		scale, scaleAvailable := float32(1), true
		targetFixed := max(0, targetInlineSize-totalPercent)
		scaleUp := totalFixed < targetFixed && autoCount == 0
		scaleDown := totalFixed > targetInlineSize
		if scaleUp || scaleDown {
			if totalFixed != 0 {
				scale = float32(targetFixed) / float32(totalFixed)
			} else {
				scaleAvailable = false
			}
		}
		for i, c := range data {
			if !treatAsFixed(c) {
				continue
			}
			last = i
			if scaleAvailable {
				sizes[i] = layoutUnitFromFloat(scale * float32(c.MaxInlineSize))
			} else {
				sizes[i] = layoutUnitFromFloat(float32(targetInlineSize) / float32(fixedCount))
			}
			assigned += sizes[i]
		}
	}
	if assigned >= targetInlineSize {
		return sizes
	}
	// Percentage columns only grow if there are no auto columns.
	if percentCount > 0 {
		scale, scaleAvailable := float32(1), true
		remaining := targetInlineSize - assigned
		scaleUp := totalPercent < remaining && autoCount == 0
		scaleDown := totalPercent > remaining
		if scaleUp || scaleDown {
			if totalPercent != 0 {
				scale = float32(remaining) / float32(totalPercent)
			} else {
				scaleAvailable = false
			}
		}
		for i, c := range data {
			if !c.HasPercent {
				continue
			}
			last = i
			if scaleAvailable {
				sizes[i] = layoutUnitFromFloat(scale * float32(c.ResolvePercentInlineSize(targetInlineSize)))
			} else {
				sizes[i] = layoutUnitFromFloat(float32(remaining) / float32(percentCount))
			}
			assigned += sizes[i]
		}
	}
	// Auto columns, and zero-width columns when every column is one.
	distributing := targetInlineSize - assigned
	distributeZero := zeroCount == len(data)
	for i, c := range data {
		if c.HasPercent || treatAsFixed(c) {
			continue
		}
		if isZeroInlineSizeConstrained(c) && !distributeZero {
			continue
		}
		last = i
		n := autoCount
		if distributeZero {
			n = zeroCount
		}
		sizes[i] = layoutUnitFromFloat(float32(distributing) / float32(n))
		assigned += sizes[i]
	}
	if last >= 0 {
		sizes[last] += targetInlineSize - assigned
	}
	return sizes
}

// DistributeColspanCellToColumnsFixed spreads a colspan cell's min and max
// inline-sizes, less the inner border spacing, evenly across the columns it
// spans in a fixed-layout table: a column takes its share as the min or max
// it does not have yet, and the last one the rounding error too; a
// percentage goes to the unconstrained columns. Its min counts only when the
// cell is constrained. Mirrors Blink's DistributeColspanCellToColumnsFixed
// (table/table_layout_utils.cc:929-1008 @
// feb46ee808abee961e9321277b70b55697d3f8ad); a fixed-layout table has no
// mergeable columns.
func DistributeColspanCellToColumnsFixed(colspanCell TableTypesColspanCell, inlineBorderSpacing float64, columnConstraints *TableTypesColumns) {
	columnSpan := columnConstraints.spannedBy(colspanCell)
	if len(columnSpan) == 0 {
		return
	}
	span := float32(len(columnSpan))
	innerSpacing := inlineBorderSpacing * float64(len(columnSpan)-1)
	cell := colspanCell.CellInlineConstraint
	minSize := 0.0
	if cell.IsConstrained {
		minSize = max(0, cell.MinInlineSize-innerSpacing)
	}
	maxSize := max(0, cell.MaxInlineSize-innerSpacing)
	newMin := layoutUnitFromFloat(float32(minSize) / span)
	newMax := layoutUnitFromFloat(float32(maxSize) / span)
	roundingMin, roundingMax := minSize, maxSize
	for i := range columnSpan {
		column := &columnSpan[i]
		roundingMin -= newMin
		roundingMax -= newMax
		if !column.HasMin {
			column.IsConstrained = column.IsConstrained || cell.IsConstrained
			column.MinInlineSize, column.HasMin = newMin, true
		}
		if !column.HasMax {
			column.IsConstrained = column.IsConstrained || cell.IsConstrained
			column.MaxInlineSize, column.HasMax = newMax, true
		}
		// Percentages only get distributed over auto columns.
		if !column.HasPercent && !column.IsConstrained && cell.HasPercent {
			column.Percent, column.HasPercent = float64(float32(cell.Percent)/span), true
		}
	}
	last := &columnSpan[len(columnSpan)-1]
	last.MinInlineSize += roundingMin
	last.MaxInlineSize += roundingMax
}

// DistributeColspanCellToColumnsAuto spreads a colspan cell's min and max
// inline-sizes, less the inner border spacing, across the columns it spans
// in an auto-layout table, and a percentage beyond the spanned columns'
// own across the non-percentage ones in proportion to their max, as 32-bit
// floats. Mergeable columns get nothing. Mirrors Blink's
// DistributeColspanCellToColumnsAuto (table/table_layout_utils.cc:1010-1123
// @ feb46ee808abee961e9321277b70b55697d3f8ad), except that the inner border
// spacing counts the mergeable columns (Blink's skips them, :1024-1034), as
// the table's own spacing does (ComputeMinMaxSizes).
func DistributeColspanCellToColumnsAuto(colspanCell TableTypesColspanCell, inlineBorderSpacing float64, columnConstraints *TableTypesColumns) {
	columnSpan := columnConstraints.spannedBy(colspanCell)
	if len(columnSpan) == 0 {
		return
	}

	// Inline sizes for redistribution exclude the inner border spacing.
	totalInnerBorderSpacing := float64(len(columnSpan)-1) * inlineBorderSpacing
	cell := colspanCell.CellInlineConstraint
	colspanCellMinInlineSize := max(0, cell.MinInlineSize-totalInnerBorderSpacing)
	colspanCellMaxInlineSize := max(0, cell.MaxInlineSize-totalInnerBorderSpacing)

	if cell.HasPercent {
		columnsPercent := float32(0)
		nonpercentColumnsCount := 0
		nonpercentColumnsMaxInlineSize := 0.0
		for _, column := range columnSpan {
			if column.IsMergeable {
				continue
			}
			if column.HasPercent {
				columnsPercent += float32(column.Percent)
			} else {
				nonpercentColumnsCount++
				nonpercentColumnsMaxInlineSize += column.MaxInlineSize
			}
		}
		if surplusPercent := float32(cell.Percent) - columnsPercent; surplusPercent > 0 && nonpercentColumnsCount > 0 {
			// Give the surplus percentage to the non-percentage columns,
			// in proportion to their max inline-size.
			for i := range columnSpan {
				if columnSpan[i].HasPercent || columnSpan[i].IsMergeable {
					continue
				}
				if nonpercentColumnsMaxInlineSize != 0 {
					columnSpan[i].Percent = float64(surplusPercent * float32(columnSpan[i].MaxInlineSize) / float32(nonpercentColumnsMaxInlineSize))
				} else {
					columnSpan[i].Percent = float64(surplusPercent / float32(nonpercentColumnsCount))
				}
				columnSpan[i].HasPercent = true
			}
		}
	}

	computedSizes := DistributeInlineSizeToComputedInlineSizeAuto(colspanCellMinInlineSize, columnSpan, true)
	for i := range columnSpan {
		columnSpan[i].MinInlineSize = max(columnSpan[i].MinInlineSize, computedSizes[i])
	}
	computedSizes = DistributeInlineSizeToComputedInlineSizeAuto(colspanCellMaxInlineSize, columnSpan, cell.IsConstrained)
	for i := range columnSpan {
		columnSpan[i].MaxInlineSize = max(columnSpan[i].MinInlineSize, columnSpan[i].MaxInlineSize, computedSizes[i])
	}
}
