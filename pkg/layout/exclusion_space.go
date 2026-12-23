package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"math"
	"slices"
)

// ExclusionSide indicates which logical side of the inline axis a float
// occupies. This mirrors Blink's EFloat enum (kLeft = inline-start,
// kRight = inline-end in the exclusion space's coordinate system).
type ExclusionSide int

const (
	// ExclusionInlineStart means the float is on the inline-start side.
	ExclusionInlineStart ExclusionSide = iota
	// ExclusionInlineEnd means the float is on the inline-end side.
	ExclusionInlineEnd
)

// IsInlineStartFloat converts a physical CSS float side to a logical
// inline-start/inline-end determination based on the writing direction.
//
// Per CSS Writing Modes §6.2:
//   - float:left  → line-left.  LTR: line-left = inline-start. RTL: line-left = inline-end.
//   - float:right → line-right. LTR: line-right = inline-end.  RTL: line-right = inline-start.
//
// Note: In vertical writing modes, "left" still means line-left (physical top),
// which is inline-start in LTR vertical modes and inline-end in RTL vertical modes.
// The physical-to-line-left/right mapping is handled by the CSS spec: float:left
// always goes to line-left regardless of writing mode.
func IsInlineStartFloat(physicalSide css.FloatType, wdm WritingDirectionMode) bool {
	if wdm.Dir == DirectionLTR {
		return physicalSide == css.FloatLeft
	}
	return physicalSide == css.FloatRight
}

// PhysicalFloatToExclusionSide converts a physical CSS float value to the
// logical ExclusionSide using the given writing direction mode.
func PhysicalFloatToExclusionSide(physicalSide css.FloatType, wdm WritingDirectionMode) ExclusionSide {
	if IsInlineStartFloat(physicalSide, wdm) {
		return ExclusionInlineStart
	}
	return ExclusionInlineEnd
}

// Exclusion represents a float's occupied region in the formatting context,
// expressed in logical coordinates relative to the BFC origin.
//
// Ported from Blink's ExclusionSpace / ShelfLayout concepts.
type Exclusion struct {
	// InlineOffset is the start of the float along the inline axis.
	InlineOffset float64
	// BlockOffset is the start of the float along the block axis.
	BlockOffset float64
	// InlineSize is the float's margin-box inline-size.
	InlineSize float64
	// BlockSize is the float's margin-box block-size.
	BlockSize float64
	// Side indicates whether this is an inline-start or inline-end float.
	Side ExclusionSide
	// IsInitialLetter: the exclusion of an initial-letter box, which later
	// floats on its side clear (Blink ExclusionArea::kInitialLetterBox,
	// exclusion_space.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	IsInitialLetter bool
}

// BlockEnd returns the block-end position of this exclusion.
func (e Exclusion) BlockEnd() float64 {
	return e.BlockOffset + e.BlockSize
}

// ExclusionSpace tracks float exclusions within a block formatting context.
// All coordinates are logical, relative to the BFC origin.
//
// The space is treated as immutable — Add returns a new ExclusionSpace.
type ExclusionSpace struct {
	exclusions []Exclusion

	// numAdjoining is how many of the last exclusions are floats that adjoin
	// the block-start of the block this space is passed to: they move with it
	// until its BFC block-offset is resolved. Stands in for the adjoining
	// float types of Blink's ConstraintSpace (AdjoiningObjectTypes,
	// constraint_space.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Only
	// forChild sets it, isOffsetForced and forcedShift; spaces grown from
	// this one start without them.
	numAdjoining int

	// isOffsetForced: the block this space is passed to is where the margins
	// collapsing through its block-start put it already, so neither it nor
	// the floats in it move with them (Blink's ForcedBfcBlockOffset,
	// constraint_space.h:672 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	isOffsetForced bool

	// forcedShift is how far the forced offset is past the one that the
	// margins before the block and its own block-start margin give, that is,
	// what the margins inside it add. 0 unless isOffsetForced. No Blink
	// analog: Blink passes the margins down. A stand-in that LOU-1328
	// replaces.
	forcedShift float64

	// isEstimate: the layout this space is passed to may be repeated, so a
	// block in it does not lay a cleared child out again: every level of
	// nested cleared blocks would double the layouts of the next. It sets
	// needsRelayout in the space it returns instead. forChild sets it, and
	// BlockLayoutAlgorithm in the empty space of a new formatting context. No
	// Blink analog: Blink passes the clearance offset down.
	isEstimate, needsRelayout bool

	// hasBreakBeforeFloat records, per side, a float that needs to start
	// in the next fragmentainer (pushed there whole); hasBreakInsideFloat
	// one added here that resumes in the next fragmentainer. Indexed by
	// ExclusionSide. Mirrors Blink's has_break_before_{left,right}_float_
	// and has_break_inside_{left,right}_float_ (exclusion_space.h:440-450
	// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), kept per logical side
	// as louis14's exclusions are.
	hasBreakBeforeFloat [2]bool
	hasBreakInsideFloat [2]bool
}

// clone returns a copy of es (an empty space for nil) whose exclusions can
// be appended to without aliasing es.
func (es *ExclusionSpace) clone(extraCapacity int) *ExclusionSpace {
	newES := &ExclusionSpace{}
	if es != nil {
		newES.exclusions = make([]Exclusion, len(es.exclusions), len(es.exclusions)+extraCapacity)
		copy(newES.exclusions, es.exclusions)
		newES.hasBreakBeforeFloat = es.hasBreakBeforeFloat
		newES.hasBreakInsideFloat = es.hasBreakInsideFloat
		newES.needsRelayout = es.needsRelayout
	}
	return newES
}

// Add returns a new ExclusionSpace with the given exclusion appended.
func (es *ExclusionSpace) Add(e Exclusion) *ExclusionSpace {
	newES := es.clone(1)
	newES.exclusions = append(newES.exclusions, e)
	return newES
}

// InitialLetterClearanceOffset returns the block-end of the initial-letter
// boxes on the side of a float of physicalSide (-Inf when there are none,
// Blink's LayoutUnit::Min()): a float clears them. Mirrors Blink's ExclusionSpace::
// InitialLetterClearanceOffset(EFloat) (exclusion_space.h:128-133, kept by
// Add, exclusion_space.cc:268-275 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (es *ExclusionSpace) InitialLetterClearanceOffset(physicalSide css.FloatType, wdm WritingDirectionMode) float64 {
	offset := math.Inf(-1)
	if es == nil {
		return offset
	}
	side := PhysicalFloatToExclusionSide(physicalSide, wdm)
	for _, e := range es.exclusions {
		if e.IsInitialLetter && e.Side == side {
			offset = max(offset, e.BlockEnd())
		}
	}
	return offset
}

// FindAvailableInlineSize returns the inline offsets consumed by floats
// at the given block position over the given block extent.
//
// containerInlineSize is the total inline size of the containing block,
// needed to correctly compute end-side float consumption.
//
// Returns (startOffset, endOffset): the amount of inline space consumed
// from the inline-start and inline-end edges respectively.
//
// Content should be placed starting at startOffset and ending at
// (containerInlineSize - endOffset).
func (es *ExclusionSpace) FindAvailableInlineSize(blockOffset, blockExtent, containerInlineSize float64) (startOffset, endOffset float64) {
	startEdge, endEdge := es.exclusionEdges(blockOffset, blockExtent)
	// The space consumed from the inline-end edge; stacked end floats move
	// endEdge inward, so this accumulates.
	return max(0, startEdge), max(0, containerInlineSize-endEdge)
}

// exceeds reports whether offset a lies past b by a LayoutUnit or more. Blink
// compares LayoutUnits; here margins, padding and percentages are not rounded
// to them, so offsets that are equal in Blink can differ by less. (Not where
// the roundings of several nested boxes add up to a whole one.)
func exceeds(a, b float64) bool {
	return a-b >= layoutunit.Epsilon
}

// startsBelow reports whether e lies wholly below the given block range, or
// below the single offset blockOffset when blockExtent is 0.
func (e Exclusion) startsBelow(blockOffset, blockExtent float64) bool {
	return exceeds(e.BlockOffset, blockOffset) && !exceeds(blockOffset+blockExtent, e.BlockOffset)
}

// exclusionEdges returns, in BFC inline coordinates and unclamped, the
// inline-end edge of the start-side exclusions and the inline-start edge of
// the end-side exclusions that overlap the given block range, -Inf and +Inf
// for a side without one. An exclusion past the BFC container's edge still
// counts; one with no inline size does not (Blink's ExclusionSpaceInternal::
// DerivedGeometry::Add returns early for it, exclusions/exclusion_space.cc:
// 355-356 @ feb46ee808abee961e9321277b70b55697d3f8ad, :337-338 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). When blockExtent is 0, the range
// is the single offset blockOffset.
func (es *ExclusionSpace) exclusionEdges(blockOffset, blockExtent float64) (startEdge, endEdge float64) {
	startEdge, endEdge = math.Inf(-1), math.Inf(1)
	if es == nil {
		return startEdge, endEdge
	}
	for _, e := range es.exclusions {
		if !exceeds(e.InlineSize, 0) {
			continue
		}
		if e.startsBelow(blockOffset, blockExtent) || !exceeds(e.BlockEnd(), blockOffset) {
			continue
		}
		switch e.Side {
		case ExclusionInlineStart:
			startEdge = max(startEdge, e.InlineOffset+e.InlineSize)
		case ExclusionInlineEnd:
			endEdge = min(endEdge, e.InlineOffset)
		}
	}
	return startEdge, endEdge
}

// ClearanceOffset returns the block position needed to clear past floats
// of the specified type. Returns the maximum block-end of all matching
// floats, or currentBlockOffset if no clearing is needed.
//
// The wdm parameter is needed because CSS clear:left/right are physical
// values, but exclusions store logical sides (inline-start/inline-end).
// We convert the physical clear side to logical using the same mapping
// as float placement.
func (es *ExclusionSpace) ClearanceOffset(clearType css.ClearType, currentBlockOffset layoutunit.LayoutUnit, wdm WritingDirectionMode) layoutunit.LayoutUnit {
	if es == nil || clearType == css.ClearNone {
		return currentBlockOffset
	}

	maxBlockEnd := currentBlockOffset.Float64()
	for _, e := range es.exclusions {
		if isClearedBy(e.Side, clearType, wdm) {
			maxBlockEnd = max(maxBlockEnd, e.BlockEnd())
		}
	}

	return layoutunit.FromFloat64Round(maxBlockEnd)
}

// isClearedBy reports whether clearType clears the floats on side: `clear` is
// physical, as float:left and float:right are.
func isClearedBy(side ExclusionSide, clearType css.ClearType, wdm WritingDirectionMode) bool {
	switch clearType {
	case css.ClearLeft:
		return side == PhysicalFloatToExclusionSide(css.FloatLeft, wdm)
	case css.ClearRight:
		return side == PhysicalFloatToExclusionSide(css.FloatRight, wdm)
	}
	return clearType == css.ClearBoth
}

// clearsAnyFrom reports whether clearType clears an exclusion of es at index
// first or later.
func (es *ExclusionSpace) clearsAnyFrom(first int, clearType css.ClearType, wdm WritingDirectionMode) bool {
	return slices.ContainsFunc(es.exclusions[first:], func(e Exclusion) bool {
		return isClearedBy(e.Side, clearType, wdm)
	})
}

// FindFloatPosition finds the block offset where a float of the given size
// can be placed. Floats are placed as high as possible (CSS 2.1 §9.5.1 Rule 6),
// dropping down only when there isn't enough inline space.
func (es *ExclusionSpace) FindFloatPosition(side css.FloatType, floatInlineSize, floatBlockSize float64, availableInlineSize, startBlockOffset float64) float64 {
	return es.FindFloatPositionLocal(side, floatInlineSize, floatBlockSize, availableInlineSize, startBlockOffset, 0, availableInlineSize)
}

// FindLocalFloatOffsets queries the exclusion space with BFC-absolute
// coordinates and returns the result as offsets relative to the content box
// at [bfcInlineOrigin, bfcInlineOrigin+contentInlineSize] in BFC space.
//
// For BFC roots (bfcInlineOrigin=0, content inline size = the BFC
// container's) whose floats fit in them it returns the same values as a
// direct FindAvailableInlineSize call. The last parameter, the BFC
// container's inline size, is unused.
//
// Floats that reach past the content box leave an empty opportunity, not a
// negative one: at the box's inline-start edge for an inline-end float, at
// the float's end edge for an inline-start one, whose localEnd is then
// negative. This is the collapse to the dominant side of Blink's
// CreateLayoutOpportunity for a shelf (exclusions/exclusion_space.cc:144-149
// @ feb46ee808abee961e9321277b70b55697d3f8ad; a9f50e522efa collapses to the
// line-left edge in RTL too, :141-146); louis14's coordinates are logical, so
// that side is always inline-start. Only floats of the two sides that cross
// leave a negative remainder of a LayoutUnit or more: there is no opportunity between them (Blink
// removes such a shelf, is_closed_off, exclusion_space.cc:569-589 @
// feb46ee808ab, :551-571 @ a9f50e522efa).
func (es *ExclusionSpace) FindLocalFloatOffsets(blockOffset, blockExtent, bfcInlineOrigin, contentInlineSize, _ float64) (localStart, localEnd float64) {
	// Only exclusions narrow the content box, on either side. The BFC
	// container's own edges are not exclusions: a content box that
	// overflows the BFC, or starts before it, keeps its whole inline size,
	// as Blink's layout opportunity spans the child available inline size
	// (ExclusionSpace::FindLayoutOpportunity, layout/exclusions/
	// exclusion_space.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	offsets := func(blockExtent float64) (start, end float64, isCrossed bool) {
		startEdge, endEdge := es.exclusionEdges(blockOffset, blockExtent)
		if exceeds(startEdge, bfcInlineOrigin) {
			start = startEdge - bfcInlineOrigin
		}
		if contentEnd := bfcInlineOrigin + contentInlineSize; exceeds(contentEnd, endEdge) {
			end = contentEnd - endEdge
		}
		return start, end, exceeds(startEdge, endEdge)
	}
	localStart, localEnd, _ = offsets(blockExtent)
	if !exceeds(localStart+localEnd, contentInlineSize) {
		return localStart, localEnd
	}
	// Of Blink's opportunities, only a shelf is ever collapsed, and every
	// exclusion further down has narrowed it too.
	localStart, localEnd, isCrossed := offsets(math.Inf(1))
	if !isCrossed {
		localEnd = contentInlineSize - localStart
	}
	return localStart, localEnd
}

// FindFloatPositionLocal finds the block offset where a box of the given
// margin-box size (a float, or a new formatting context) can be placed in the
// content box at [bfcInlineOrigin, bfcInlineOrigin+contentInlineSize] in BFC
// space: the first at or below startBlockOffset with a layout opportunity at
// least as wide as the box, or as wide as the whole content box, where a box
// wider than its container "pretends that it fits". Mirrors Blink's
// ExclusionSpaceInternal::DerivedGeometry::FindLayoutOpportunity
// (exclusions/exclusion_space.cc:646-676 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :628-657 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Unlike FindLayoutOpportunity, the search takes a block size too: the
// opportunity is at least that tall. Block layout passes 0, as Blink does.
func (es *ExclusionSpace) FindFloatPositionLocal(side css.FloatType, floatInlineSize, floatBlockSize, contentInlineSize, startBlockOffset, bfcInlineOrigin, _ float64) float64 {
	if es == nil {
		return startBlockOffset
	}
	// A negative available size counts as zero. Blink leaves its meaning open
	// (the TODO in FindLayoutOpportunity) but clamps it where no float is
	// left to pass (exclusion_space.h:64-69 @ feb46ee808ab, :59-64 @
	// a9f50e522efa). Block layout never passes one.
	contentInlineSize = max(0, contentInlineSize)

	// A wider opportunity can only start where an exclusion ends, and below
	// all of them the whole width is free.
	for !es.hasOpportunity(floatInlineSize, startBlockOffset, floatBlockSize, bfcInlineOrigin, contentInlineSize) {
		next := es.nextBlockEnd(startBlockOffset)
		if math.IsInf(next, 1) {
			break // Only for offsets that are not finite.
		}
		startBlockOffset = next
	}
	return startBlockOffset
}

// hasOpportunity reports whether a layout opportunity for a box inlineSize
// wide starts at blockOffset, at least blockExtent tall, in the content box at
// [bfcInlineOrigin, bfcInlineOrigin+contentInlineSize].
func (es *ExclusionSpace) hasOpportunity(inlineSize, blockOffset, blockExtent, bfcInlineOrigin, contentInlineSize float64) bool {
	localStart, localEnd := es.FindLocalFloatOffsets(blockOffset, blockExtent, bfcInlineOrigin, contentInlineSize, 0)
	isWholeWidth := localStart == 0 && localEnd == 0
	// A negative remainder is no opportunity, even for an empty box.
	if !isWholeWidth && exceeds(max(0, inlineSize), contentInlineSize-localStart-localEnd) {
		return false
	}
	return !es.isClosedOffBelow(blockOffset, blockExtent)
}

// isClosedOffBelow reports whether the exclusions further down take away the
// opportunity beside those in the block range: the first one to narrow it lies
// wholly past its opposite edge, on either side, which happens to floats of
// different containing blocks. The shelf is then closed off, and as the
// exclusion does not overlap it, no closed area is left above the exclusion
// either. An exclusion that does overlap leaves the opportunity above it,
// whatever comes further down. Mirrors is_overlapping and is_closed_off in
// Blink's ExclusionSpaceInternal::DerivedGeometry::Add (exclusions/
// exclusion_space.cc:475-488, :569-589 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :457-470, :551-571 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (es *ExclusionSpace) isClosedOffBelow(blockOffset, blockExtent float64) bool {
	_, isClosedOff := es.firstNarrowingBelow(blockOffset, blockExtent)
	return isClosedOff
}

// firstNarrowingBelow returns the block-start of the first exclusion below the
// given block range to narrow the opportunity beside those in it, +Inf when
// none does, and whether that exclusion lies wholly past the opportunity's
// opposite edge.
func (es *ExclusionSpace) firstNarrowingBelow(blockOffset, blockExtent float64) (first float64, isClosedOff bool) {
	first = math.Inf(1)
	if es == nil {
		return first, false
	}
	startEdge, endEdge := es.exclusionEdges(blockOffset, blockExtent)
	for _, e := range es.exclusions {
		if !exceeds(e.InlineSize, 0) || !e.startsBelow(blockOffset, blockExtent) || e.BlockOffset >= first {
			continue
		}
		inlineEnd := e.InlineOffset + e.InlineSize
		if e.Side == ExclusionInlineStart {
			if exceeds(inlineEnd, startEdge) {
				first, isClosedOff = e.BlockOffset, exceeds(e.InlineOffset, endEdge)
			}
		} else if exceeds(endEdge, e.InlineOffset) {
			first, isClosedOff = e.BlockOffset, exceeds(startEdge, inlineEnd)
		}
	}
	return first, isClosedOff
}

// LastFloatBlockStart returns the lowest block-start of the floats, -Inf when
// there are none (Blink's LayoutUnit::Min()): no later float may start above
// it. The floats of nested blocks in the same formatting context count, an
// initial-letter box does not. Mirrors last_float_block_start_ in Blink's
// ExclusionSpaceInternal::Add (exclusions/exclusion_space.cc:286-333 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :268-315 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (es *ExclusionSpace) LastFloatBlockStart() float64 {
	last := math.Inf(-1)
	if es == nil {
		return last
	}
	for _, e := range es.exclusions {
		if !e.IsInitialLetter {
			last = max(last, e.BlockOffset)
		}
	}
	return last
}

// nextBlockEnd returns the first block-end of an exclusion below
// blockOffset, +Inf when there is none.
func (es *ExclusionSpace) nextBlockEnd(blockOffset float64) float64 {
	next := math.Inf(1)
	for _, e := range es.exclusions {
		if blockEnd := e.BlockEnd(); blockEnd > blockOffset {
			next = min(next, blockEnd)
		}
	}
	return next
}

// nextBlockStart returns the first block-start of an exclusion below
// blockOffset, +Inf when there is none.
func (es *ExclusionSpace) nextBlockStart(blockOffset float64) float64 {
	next := math.Inf(1)
	for _, e := range es.exclusions {
		if e.BlockOffset > blockOffset {
			next = min(next, e.BlockOffset)
		}
	}
	return next
}

// IsEmpty returns true if there are no exclusions.
func (es *ExclusionSpace) IsEmpty() bool {
	return es.count() == 0
}

// count returns the number of exclusions, 0 for a nil space.
func (es *ExclusionSpace) count() int {
	if es == nil {
		return 0
	}
	return len(es.exclusions)
}

// OffsetBlockPosition returns a new ExclusionSpace with all exclusion block
// offsets shifted by -delta. This translates the exclusion space from BFC-origin
// coordinates to a child's local coordinate system, where the child starts at
// `delta` in the parent's block direction.
//
// For example, if a float occupies BFC block [0, 20) and a child element starts
// at BFC block 20, calling OffsetBlockPosition(20) shifts the float to [-20, 0)
// in the child's coordinates, so it no longer affects the child's content.
func (es *ExclusionSpace) OffsetBlockPosition(delta float64) *ExclusionSpace {
	return es.offsetFrom(0, -delta)
}

// offsetFrom returns es with the exclusions at index first and later moved
// down by offset: those of a block whose BFC block-offset was only estimated
// when they were placed.
func (es *ExclusionSpace) offsetFrom(first int, offset float64) *ExclusionSpace {
	if es.count() <= first || offset == 0 {
		return es
	}
	newES := es.clone(0)
	for i := first; i < len(newES.exclusions); i++ {
		newES.exclusions[i].BlockOffset += offset
	}
	return newES
}

// takeOverAdded returns es with what a child added to it: grown is the space
// the child's layout returned, which starts with the exclusions of es. The
// ones after those move down by offset.
func (es *ExclusionSpace) takeOverAdded(grown *ExclusionSpace, offset float64) *ExclusionSpace {
	if grown.count() == es.count() && grown.hasBreakBeforeFloat == es.hasBreakBeforeFloat &&
		grown.hasBreakInsideFloat == es.hasBreakInsideFloat && (es.needsRelayout || !grown.needsRelayout) {
		return es
	}
	newES := grown.clone(0)
	newES.needsRelayout = newES.needsRelayout || es.needsRelayout
	for i := copy(newES.exclusions, es.exclusions); i < len(newES.exclusions); i++ {
		newES.exclusions[i].BlockOffset += offset
	}
	return newES
}

// firstAdjoining returns the index of the first exclusion that adjoins the
// block es was passed to, count() if none does.
func (es *ExclusionSpace) firstAdjoining() int {
	return es.count() - es.numAdjoining
}

// forChild returns es for a child block that the exclusions at index
// firstAdjoining and later adjoin. forcedShift counts only if isOffsetForced.
func (es *ExclusionSpace) forChild(firstAdjoining int, isOffsetForced bool, forcedShift float64, isEstimate bool) *ExclusionSpace {
	n := es.count() - firstAdjoining
	if !isOffsetForced {
		forcedShift = 0
	}
	if es.numAdjoining == n && es.isOffsetForced == isOffsetForced && es.forcedShift == forcedShift && es.isEstimate == isEstimate && !es.needsRelayout {
		return es
	}
	newES := *es
	newES.numAdjoining = n
	newES.isOffsetForced = isOffsetForced
	newES.forcedShift = forcedShift
	newES.isEstimate = isEstimate
	newES.needsRelayout = false
	return &newES
}

// withNeedsRelayout returns es recording that the layout it is returned from
// was only an estimate.
func (es *ExclusionSpace) withNeedsRelayout() *ExclusionSpace {
	newES := es.clone(0)
	newES.needsRelayout = true
	return newES
}

// SetHasBreakBeforeFloat returns a copy recording that a float on side
// needs to start in the next fragmentainer: no later float may be placed in
// this one (a float cannot start above a preceding float), and clearance
// past it is clearance past the fragmentainer. Mirrors Blink's
// ExclusionSpace::SetHasBreakBeforeFloat (exclusion_space.h:135-146 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (es *ExclusionSpace) SetHasBreakBeforeFloat(side ExclusionSide) *ExclusionSpace {
	newES := es.clone(0)
	newES.hasBreakBeforeFloat[side] = true
	return newES
}

// SetHasBreakInsideFloat returns a copy recording that a float on side broke
// inside and takes up layout space in the next fragmentainer too, so
// content that clears it cannot fit here. Mirrors Blink's
// ExclusionSpace::SetHasBreakInsideFloat (exclusion_space.h:148-159 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (es *ExclusionSpace) SetHasBreakInsideFloat(side ExclusionSide) *ExclusionSpace {
	newES := es.clone(0)
	newES.hasBreakInsideFloat[side] = true
	return newES
}

// NeedsClearancePastFragmentainer reports whether clearType clears past a
// float that broke before or inside, i.e. past the fragmentainer end.
// Mirrors Blink's
// ExclusionSpace::NeedsClearancePastFragmentainer (exclusion_space.h:
// 161-181 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (es *ExclusionSpace) NeedsClearancePastFragmentainer(clearType css.ClearType, wdm WritingDirectionMode) bool {
	if es == nil {
		return false
	}
	for _, side := range []ExclusionSide{ExclusionInlineStart, ExclusionInlineEnd} {
		if isClearedBy(side, clearType, wdm) && (es.hasBreakInsideFloat[side] || es.hasBreakBeforeFloat[side]) {
			return true
		}
	}
	return false
}

// NeedsBreakBeforeFloat reports whether a float with clearType must break
// before: floats cannot start above any preceding float, so once a float
// has been pushed to the next fragmentainer every later one follows; so
// does one that clears a float continuing there. Mirrors Blink's
// ExclusionSpace::NeedsBreakBeforeFloat (exclusion_space.h:183-189 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (es *ExclusionSpace) NeedsBreakBeforeFloat(clearType css.ClearType, wdm WritingDirectionMode) bool {
	if es == nil {
		return false
	}
	if es.hasBreakBeforeFloat[ExclusionInlineStart] || es.hasBreakBeforeFloat[ExclusionInlineEnd] {
		return true
	}
	return es.NeedsClearancePastFragmentainer(clearType, wdm)
}

// HasFragmentainerBreak reports whether any float broke before or inside.
// Mirrors Blink's ExclusionSpace::HasFragmentainerBreak
// (exclusion_space.h:191-193 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (es *ExclusionSpace) HasFragmentainerBreak() bool {
	return es != nil && (es.hasBreakBeforeFloat != [2]bool{} || es.hasBreakInsideFloat != [2]bool{})
}
