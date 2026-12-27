package layout

// Types for single-pass table sizing, mirroring Blink's
// core/layout/table/table_layout_algorithm_types.h and
// core/layout/table/table_constraint_space_data.h.
//
// These types are introduced in checkpoint 1 of the table-layout refactor
// (see docs/PROMPT-table-blink-alignment.md). In this checkpoint the types
// exist but are not yet wired into the layout algorithm — the current
// build-then-mutate flow in TableLayoutAlgorithm.Layout() continues to run
// unchanged. Checkpoint 2 adds a computeRows + distributeTableBlockSize
// pipeline guarded by a feature flag, and checkpoint 3 flips the flag and
// deletes the legacy path.
//
// Blink uses LayoutUnit for sizes; louis14 uses plain float64 throughout
// (see LogicalSize, Box, ConstraintSpace). No custom LayoutUnit type.

// kTableMaxInlineSize mirrors Blink's TableTypes::kTableMaxInlineSize
// (table_layout_algorithm_types.h:26). It is the "effectively infinite"
// sentinel used as the max-content inline-size for tables with
// table-layout:fixed + percentage width, so ancestors doing max-content
// sizing (flex basis, shrink-to-fit) see the table as unbounded.
const kTableMaxInlineSize = 1_000_000

// TableTypesRow mirrors Blink's TableTypes::Row. Each Row represents the
// finalized intrinsic + distributed block metrics for a single table row
// so that, once computed, fragment construction reads sizes directly
// rather than mutating already-appended fragments (as the legacy path
// does via rowInfos.childIdx/blockOffset).
//
// Field names mirror Blink's struct verbatim where possible.
type TableTypesRow struct {
	// BlockSize is the row's finalized block-size after intrinsic sizing
	// plus any distribution. In the legacy path this is rowInfos[i].height;
	// in the single-pass path this is the value computed by computeRows
	// and then mutated in place by distributeTableBlockSizeToRows.
	BlockSize float64

	// StartCellIndex / CellCount locate this row's cells inside the
	// section's flat cell vector. Mirrors Blink's
	// TableTypes::Row::start_cell_index / cell_count (used by
	// GenerateFragment to slice the section's cell list).
	StartCellIndex int
	CellCount      int

	// Baseline is the row's first-baseline offset from the row's
	// block-start edge. Used for vertical-align:baseline cells per
	// CSS 2.1 §17.5.4.
	Baseline float64

	// Percent is the row's percentage block-size in [0, 100], or -1
	// when the row has no percentage height. Blink stores this as an
	// optional Percent; we use -1 as the absent sentinel to stay
	// allocation-free.
	Percent float64

	// IsConstrained is true if the row has an explicit (non-auto)
	// block-size — set by the cascade (row's own height) or implied
	// by any cell having an explicit height. Constrained rows are
	// excluded from the "unconstrained non-empty rows" bucket in the
	// 5-priority distribution (DistributeExcessBlockSizeToRows).
	IsConstrained bool

	// HasRowspanStart is true if any cell in this row has rowspan > 1
	// and originates here. Used by distribution step 2 to prioritize
	// rows that are "seeds" of row-spanning cells.
	HasRowspanStart bool

	// IsCollapsed mirrors CSS 2.1 §17.6.3 visibility:collapse on a row:
	// the row's block-size collapses to zero and its cells are elided
	// from layout. Row still occupies its index for indexing purposes.
	IsCollapsed bool
}

// TableTypesRows is the row vector for one section (or the whole table
// in the simple single-section case). Mirrors Blink's
// `using Rows = Vector<Row>`.
type TableTypesRows []TableTypesRow

// TableTypesSection mirrors Blink's TableTypes::Section. A section is
// one <thead>, <tbody>, <tfoot>, or anonymous row-group. The fields
// cover the subset louis14 needs today; more can be added as the
// refactor fills in rowspan / percentage-section handling.
type TableTypesSection struct {
	// StartRowIndex / RowCount locate this section's rows inside the
	// table's flat row vector (TableConstraintSpaceData.Rows).
	StartRowIndex int
	RowCount      int

	// BlockSize is the section's finalized block-size (sum of its row
	// block-sizes plus any per-section intrinsic contribution).
	BlockSize float64

	// Percent is the section's percentage block-size or -1 if absent.
	Percent float64

	// IsConstrained mirrors TableTypesRow.IsConstrained for the section.
	IsConstrained bool

	// IsTableBlockSizeDistributed is true after
	// distributeTableBlockSizeToSections has run on this section — a
	// sanity-check flag for the single-pass path.
	IsTableBlockSizeDistributed bool
}

// TableConstraintSpaceData is the immutable, single-pass sizing output
// threaded from the table algorithm into its section/row sub-spaces.
// Mirrors Blink's TableConstraintSpaceData (ref-counted there; in Go we
// pass a *TableConstraintSpaceData and rely on callers not mutating it
// after publication — distributeTableBlockSize produces one Data object
// which is then read-only during fragment generation).
//
// In checkpoint 1 this struct is a type-level placeholder: no code
// constructs or threads it yet. Checkpoints 2 and 3 wire it through.
type TableConstraintSpaceData struct {
	// Sections in render order (thead → tbody(s) → tfoot).
	Sections []TableTypesSection

	// Rows flattened across sections in the same order as Sections.
	// A given section's rows are Rows[S.StartRowIndex : S.StartRowIndex+S.RowCount].
	Rows TableTypesRows

	// ColumnInlineSizes is the finalized column inline-size vector
	// (CSS 2.1 §17.5.2, already computed in the auto/fixed column-width
	// pass today). Stored here so cell sub-spaces can read it without
	// re-traversing the column/colgroup list.
	ColumnInlineSizes []float64
}

// TableTypesRowAbsentPercent is the sentinel value meaning "row has no
// percentage block-size". Matches Blink's optional-but-absent semantics
// without introducing a pointer or wrapper type.
const TableTypesRowAbsentPercent float64 = -1

// TableTypesColumn mirrors Blink's TableTypes::Column
// (table/table_layout_algorithm_types.h:58-113 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a column's inline-size
// constraints, accumulated from <col>/<colgroup> widths and its cells.
// Sizes are border-box. HasMin, HasMax and HasPercent stand for Blink's
// optionals, whose value is 0 when absent (100% is stored as 100).
type TableTypesColumn struct {
	MinInlineSize float64
	HasMin        bool
	MaxInlineSize float64
	HasMax        bool
	Percent       float64
	HasPercent    bool
	// PercentBorderPadding is the border+padding a fixed-layout content-box
	// percentage cell adds (CreateCellInlineConstraint,
	// table_layout_algorithm_types.cc:202-206); 0 for auto layout.
	PercentBorderPadding float64
	// IsConstrained is true if a <col> or any single-column cell gives the
	// column a specified inline-size.
	IsConstrained bool
	IsTableFixed  bool
	// IsMergeable is true for a column of an auto-layout table that no cell
	// and no column element's width or percentage makes one of its own: it
	// gets no inline-size of its own.
	IsMergeable bool
	// IsCollapsed is true for a column with visibility: collapse. So far only
	// ensureDistributableColumnExists reads it.
	IsCollapsed bool
}

// takesNothingFromCells reports whether the column's own width stands: a
// constrained column of a fixed table takes precedence over its cells
// (TableTypes::Column::Encompass, table/table_layout_algorithm_types.cc:
// 260-296 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (c TableTypesColumn) takesNothingFromCells() bool {
	return c.IsConstrained && c.IsTableFixed
}

// Encompass adds a cell's constraint to its column's. Mirrors
// TableTypes::Column::Encompass (table/table_layout_algorithm_types.cc:
// 260-296 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *TableTypesColumn) Encompass(cell TableTypesCellInlineConstraint) {
	if c.takesNothingFromCells() {
		return
	}
	if !c.IsTableFixed {
		c.IsMergeable = false
	}
	c.MinInlineSize = max(c.MinInlineSize, cell.MinInlineSize)
	cellMax := cell.MaxInlineSize
	if c.IsConstrained && !cell.IsConstrained {
		// The column's width stands; only the cell's minimum raises it.
		cellMax = cell.MinInlineSize
	}
	c.MaxInlineSize = max(c.MinInlineSize, c.MaxInlineSize, cellMax)
	c.HasMin, c.HasMax = true, true
	if cell.HasPercent && (!c.HasPercent || cell.Percent > c.Percent) {
		c.Percent, c.HasPercent = cell.Percent, true
		c.PercentBorderPadding = cell.PercentBorderPadding
	}
	c.IsConstrained = c.IsConstrained || cell.IsConstrained
}

// IsFixed mirrors TableTypes::Column::IsFixed: a constrained column with
// no percentage.
func (c TableTypesColumn) IsFixed() bool {
	return c.IsConstrained && !c.HasPercent
}

// TableTypesColumns mirrors Blink's TableTypes::Columns.
type TableTypesColumns struct {
	Data []TableTypesColumn
}

// spannedBy returns the columns cell spans, without those past the last one.
func (c *TableTypesColumns) spannedBy(cell TableTypesColspanCell) []TableTypesColumn {
	start := min(cell.StartColumn, len(c.Data))
	return c.Data[start:min(start+cell.Span, len(c.Data))]
}

// ResolvePercentInlineSize mirrors TableTypes::Column::
// ResolvePercentInlineSize: the column's percentage of the resolution size
// plus its percent border+padding, at least its min inline-size. The
// percentage is a 32-bit float product cut to a LayoutUnit
// (table/table_layout_algorithm_types.h:103-109 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c TableTypesColumn) ResolvePercentInlineSize(percentageResolutionInlineSize float64) float64 {
	return max(c.MinInlineSize, layoutUnitFromFloat(float32(c.Percent)*float32(percentageResolutionInlineSize)/100)+c.PercentBorderPadding)
}

// TableTypesCellInlineConstraint mirrors Blink's
// TableTypes::CellInlineConstraint (table/table_layout_algorithm_types.h:
// 31-41 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): one cell's border-box
// inline-size constraints.
type TableTypesCellInlineConstraint struct {
	MinInlineSize        float64
	MaxInlineSize        float64
	Percent              float64
	HasPercent           bool
	PercentBorderPadding float64
	IsConstrained        bool
}

// Encompass adds the constraint of another cell of the same column. A cell
// with a width sets the maximum; one without only raises it to its minimum.
// Mirrors TableTypes::CellInlineConstraint::Encompass (table/
// table_layout_algorithm_types.cc:236-258 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *TableTypesCellInlineConstraint) Encompass(other TableTypesCellInlineConstraint) {
	c.MinInlineSize = max(c.MinInlineSize, other.MinInlineSize)
	switch {
	case c.IsConstrained == other.IsConstrained:
		c.MaxInlineSize = max(c.MaxInlineSize, other.MaxInlineSize)
	case c.IsConstrained:
		c.MaxInlineSize = max(c.MaxInlineSize, other.MinInlineSize)
	default:
		c.MaxInlineSize = max(c.MinInlineSize, other.MaxInlineSize)
	}
	c.IsConstrained = c.IsConstrained || other.IsConstrained
	if other.HasPercent && (!c.HasPercent || other.Percent > c.Percent) {
		c.Percent, c.HasPercent = other.Percent, true
		c.PercentBorderPadding = other.PercentBorderPadding
	}
}

// TableTypesColspanCell mirrors Blink's TableTypes::ColspanCell
// (table_layout_algorithm_types.h:44-55): a cell spanning several
// columns.
type TableTypesColspanCell struct {
	CellInlineConstraint TableTypesCellInlineConstraint
	StartColumn          int
	Span                 int
}

// layoutUnitFromFloat is Blink's LayoutUnit(float)
// (platform/geometry/layout_unit.h:127 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the 32-bit result of a
// percentage or a scale, cut to a LayoutUnit (truncateLength). The parameter
// keeps the caller's arithmetic 32-bit.
func layoutUnitFromFloat(v float32) float64 {
	return truncateLength(float64(v))
}
