package layout

// lineClampState is what a block does about line clamping. Mirrors Blink's
// LineClampData::State (core/layout/line_clamp_data.h:36-65 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Not ported: the states that clamp
// at a height or after a box, which only the feature CSSLineClamp enters, off in
// Chrome 159.
type lineClampState uint8

const (
	lineClampDisabled lineClampState = iota
	// lineClampByLines clamps after a number of lines.
	lineClampByLines
	// lineClampDontClamp is a line-clamp context that does not clamp: the
	// layout without an ellipsis of content that ends at the clamp.
	lineClampDontClamp
)

// lineClampData is the line clamping of the lines and blocks to be laid out
// next. Mirrors Blink's LineClampData (core/layout/line_clamp_data.h:26-177 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Not ported: block_ellipsis, always
// an ellipsis without CSSLineClamp.
type lineClampData struct {
	state lineClampState
	// lines is the number of lines until the clamp in lineClampByLines: 1 where
	// the next line is the last one before it, 0 or less past it.
	lines int
}

func (d lineClampData) isLineClampContext() bool { return d.state != lineClampDisabled }

func (d lineClampData) isClampByLines() bool { return d.state == lineClampByLines }

// linesUntilClamp returns the number of lines until the clamp, 0 without one
// (LineClampData::LinesUntilClamp with value_or(0)).
func (d lineClampData) linesUntilClamp() int {
	if d.isClampByLines() {
		return d.lines
	}
	return 0
}

// isAtClampPoint reports whether the next line is the last before the clamp.
func (d lineClampData) isAtClampPoint() bool { return d.isClampByLines() && d.lines == 1 }

// isPastClampPoint reports whether what comes next is after the clamp.
func (d lineClampData) isPastClampPoint() bool { return d.isClampByLines() && d.lines <= 0 }

// blockLineClampData is the line clamping of a block that is being laid out.
// Mirrors Blink's BlockLineClampData (core/layout/block_layout_algorithm.h:67-150
// @ feb46ee808abee961e9321277b70b55697d3f8ad). Blink keeps the number of lines
// that the layout started with, for a relayout; a relayout starts from the space
// or the style again here.
type blockLineClampData struct {
	lineClampData
	// isClamped is whether the clamp was reached in this block. clampedOffset is
	// then the block offset in the content box after the last line or box before
	// it (previous_inflow_position_when_clamped).
	isClamped     bool
	clampedOffset float64
}

// setup starts the clamping in a box that clamps its lines. Another block goes
// on with that of its space. Mirrors BlockLineClampData::Setup
// (core/layout/block_layout_algorithm.cc:4170-4264 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *blockLineClampData) setup(node *LayoutInputNode) {
	// The box is already a context if it is laid out again without the clamp.
	if d.isLineClampContext() || !node.Style().HasLineClamp() || isMulticolContainer(node.Style()) {
		return
	}
	d.lineClampData = lineClampData{lineClampByLines, node.Style().GetLineClamp()}
}

// updateAfterLine counts a line that ends at blockOffset
// (InlineLayoutAlgorithm::Layout, core/layout/inline/
// inline_layout_algorithm.cc:1517-1532 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *blockLineClampData) updateAfterLine(blockOffset float64) {
	if d.isClampByLines() {
		d.lines--
	}
	d.saveClampedOffset(blockOffset)
}

// updateAfterBlock takes over the lines of a child block, after which the block
// offset is blockOffset. A new formatting context counts none. A box without
// lines right after the clamp is content after it, so that the ellipsis stays:
// but a block-in-inline is a line, whose result has the box in it. Mirrors
// BlockLineClampData::UpdateAfterLayout (core/layout/
// block_layout_algorithm.cc:4266-4362 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (d *blockLineClampData) updateAfterBlock(result *LayoutResult, isNewFC, isBlockInInline bool, blockOffset float64) {
	if d.isClampByLines() {
		before := d.lines
		if !isNewFC {
			d.lines = result.LinesUntilClamp
		}
		if !isBlockInInline && before == 0 && d.lines == 0 {
			d.lines = -1
		}
	}
	d.saveClampedOffset(blockOffset)
}

// saveClampedOffset keeps blockOffset, up to which the block is laid out, the
// first time that the clamp has been reached.
func (d *blockLineClampData) saveClampedOffset(blockOffset float64) {
	if d.isPastClampPoint() && !d.isClamped {
		d.isClamped, d.clampedOffset = true, blockOffset
	}
}

// shouldRelayoutWithNoForcedTruncate reports whether the content ends right at
// the clamp, so that nothing is cut off and no ellipsis belongs there
// (BlockLineClampData::ShouldRelayoutWithNoForcedTruncate).
func (d *blockLineClampData) shouldRelayoutWithNoForcedTruncate() bool {
	return d.isClamped && d.lines == 0
}
