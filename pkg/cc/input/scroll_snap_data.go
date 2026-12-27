// Package input holds the parts of Chromium's cc/input that louis14 uses:
// the search for a snap container's snap position.
//
// Blink keeps positions as floats; here they are float64, as elsewhere in
// louis14's geometry. Layout's sizes are multiples of 1/64px, which both hold
// exactly.
//
// Line numbers without a file are of cc/input/scroll_snap_data.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad.
package input

import (
	"math"
	"slices"

	"louis14/pkg/geometry"
)

// SnapAxis mirrors cc::SnapAxis (scroll_snap_data.h:25), the axes
// scroll-snap-type names.
type SnapAxis uint8

const (
	SnapAxisBoth SnapAxis = iota
	SnapAxisX
	SnapAxisY
	SnapAxisBlock
	SnapAxisInline
	SnapAxisPair
)

// SearchAxis mirrors cc::SearchAxis (scroll_snap_data.h:35).
type SearchAxis uint8

const (
	SearchAxisX SearchAxis = iota
	SearchAxisY
)

// cross returns the other axis.
func (a SearchAxis) cross() SearchAxis {
	if a == SearchAxisX {
		return SearchAxisY
	}
	return SearchAxisX
}

// of returns p's coordinate on the axis.
func (a SearchAxis) of(p geometry.PointF) float64 {
	if a == SearchAxisX {
		return p.X
	}
	return p.Y
}

// rangeOf returns r's extent on the axis.
func (a SearchAxis) rangeOf(r geometry.RectF) geometry.RangeF {
	if a == SearchAxisX {
		return geometry.RangeF{Start: r.X(), End: r.Right()}
	}
	return geometry.RangeF{Start: r.Y(), End: r.Bottom()}
}

// SnapStrictness mirrors cc::SnapStrictness (scroll_snap_data.h:38).
type SnapStrictness uint8

const (
	SnapStrictnessProximity SnapStrictness = iota
	SnapStrictnessMandatory
)

// SnapAlignment mirrors cc::SnapAlignment (scroll_snap_data.h:41).
type SnapAlignment uint8

const (
	SnapAlignmentNone SnapAlignment = iota
	SnapAlignmentStart
	SnapAlignmentEnd
	SnapAlignmentCenter
)

// SnapStop mirrors cc::SnapStop (scroll_snap_data.h:45), without kBefore,
// which Chrome 159 parses only behind a flag that is off.
type SnapStop uint8

const (
	SnapStopNormal SnapStop = iota
	SnapStopAlways
)

// ScrollSnapType mirrors cc::ScrollSnapType (scroll_snap_data.h:47-70). The
// zero value is scroll-snap-type: none, so Blink's is_none is Snaps here.
type ScrollSnapType struct {
	Snaps      bool
	Axis       SnapAxis
	Strictness SnapStrictness
}

// ScrollSnapAlign mirrors cc::ScrollSnapAlign (scroll_snap_data.h:72-94). The
// zero value is scroll-snap-align: none.
type ScrollSnapAlign struct {
	Block, Inline SnapAlignment
}

// on returns the alignment on axis of an align whose inline axis is x and
// whose block axis is y, as a SnapAreaData's is.
func (a ScrollSnapAlign) on(axis SearchAxis) SnapAlignment {
	if axis == SearchAxisX {
		return a.Inline
	}
	return a.Block
}

// ElementID identifies the element of a snap area: a comparable value, the
// element's node. nil is none. Mirrors cc::ElementId.
type ElementID any

// SnapAreaData is a box that a scroll in its snap container may snap to.
// Mirrors cc::SnapAreaData (scroll_snap_data.h:100-151).
type SnapAreaData struct {
	// ScrollSnapAlign is the alignment with the container: Inline on the x
	// axis and Block on the y axis, start being left or top.
	ScrollSnapAlign ScrollSnapAlign
	// Rect is the area in the container's border box at scroll position 0.
	Rect     geometry.RectF
	SnapStop SnapStop
	// HasFocusWithin reports whether the element or a descendant has focus.
	HasFocusWithin bool
	ElementID      ElementID
	// ParentSnapAreaOffset is how many places before this one the nearest
	// ancestor is in the container's list of areas; 0 for none.
	ParentSnapAreaOffset int
}

// hasDualAxisSnapAlignment mirrors HasDualAxisSnapAlignment (:182-185).
func (a *SnapAreaData) hasDualAxisSnapAlignment() bool {
	return a.ScrollSnapAlign.Inline != SnapAlignmentNone && a.ScrollSnapAlign.Block != SnapAlignmentNone
}

// TargetSnapAreaElementIDs are the elements snapped to on each axis. Mirrors
// cc::TargetSnapAreaElementIds (scroll_snap_data.h:299-315).
type TargetSnapAreaElementIDs struct {
	X, Y ElementID
}

func (t TargetSnapAreaElementIDs) on(axis SearchAxis) ElementID {
	if axis == SearchAxisX {
		return t.X
	}
	return t.Y
}

// SnapPositionData is the result of FindSnapPosition. Mirrors
// cc::SnapPositionData (scroll_snap_data.h:320-338): Found is its type other
// than kNone. Whether a snap area covers the snapport there and whether it is
// the last one only matter to gestures and are not ported.
type SnapPositionData struct {
	Found            bool
	Position         geometry.PointF
	TargetElementIDs TargetSnapAreaElementIDs
}

// snapSearchResult is a snap position on one axis for one area. Mirrors
// cc::SnapSearchResult (scroll_snap_data.h:183-297), without covered_range_.
type snapSearchResult struct {
	snapOffset float64
	axis       SearchAxis
	// area is the snap area; nil for the scroll position a search starts at.
	area *SnapAreaData
	// rect is the area's rect, or the union of the areas that cover the
	// snapport at the same offset; nil without an area.
	rect *geometry.RectF
	// snapportVisibleRange is the snapport's extent on the other axis, and
	// snapportMaxVisible the largest scroll position there.
	snapportVisibleRange geometry.RangeF
	snapportMaxVisible   float64
	// alternative is an area aligned at the same offset that snaps on both
	// axes: the better choice if it is also aligned on the other axis.
	alternative *snapSearchResultAlternative
}

// snapSearchResultAlternative mirrors cc::SnapSearchResultAlternative
// (scroll_snap_data.h:162-178).
type snapSearchResultAlternative struct {
	area                *SnapAreaData
	crossAxisSnapOffset float64
}

func (r *snapSearchResult) elementID() ElementID {
	if r.area == nil {
		return nil
	}
	return r.area.ElementID
}

func (r *snapSearchResult) hasFocusWithin() bool { return r.area != nil && r.area.HasFocusWithin }

// visibleRange returns the scroll positions on the other axis at which the
// area intersects the snapport; touching counts. Invalid if there is none.
// Mirrors SnapSearchResult::visible_range (scroll_snap_data.h:204-223).
func (r *snapSearchResult) visibleRange() geometry.RangeF {
	if r.rect == nil {
		return geometry.RangeF{Start: 0, End: r.snapportMaxVisible}
	}
	rect := r.axis.cross().rangeOf(*r.rect)
	return geometry.ClosedRangeF(rect.Start-r.snapportVisibleRange.End, rect.End-r.snapportVisibleRange.Start).
		Intersect(geometry.ClosedRangeF(0, r.snapportMaxVisible))
}

// isMutualVisible mirrors IsMutualVisible (:47-50).
func isMutualVisible(a, b *snapSearchResult) bool {
	at := func(r *snapSearchResult) geometry.RangeF {
		return geometry.RangeF{Start: r.snapOffset, End: r.snapOffset}
	}
	return at(b).IsBoundedBy(a.visibleRange()) && at(a).IsBoundedBy(b.visibleRange())
}

// setOrUpdateResult returns result with candidate, which has the same offset,
// added. Mirrors SetOrUpdateResult (:52-62) and SnapSearchResult::Union
// (:202-208).
func setOrUpdateResult(candidate, result *snapSearchResult) *snapSearchResult {
	if result == nil {
		return candidate
	}
	rect := result.rect.Union(*candidate.rect)
	result.rect = &rect
	if candidate.hasFocusWithin() {
		result.area = candidate.area
	}
	return result
}

// closestSearchResult returns the result closer to reference, b if they are
// equally close. Mirrors ClosestSearchResult (:64-86).
func closestSearchResult(reference float64, a, b *snapSearchResult) *snapSearchResult {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if math.Abs(a.snapOffset-reference) < math.Abs(b.snapOffset-reference) {
		return a
	}
	return b
}

// clamp mirrors std::clamp.
func clamp(v, lo, hi float64) float64 { return min(max(v, lo), hi) }

// SnapContainerData is a scroll container's snap type and snap areas. Mirrors
// cc::SnapContainerData (scroll_snap_data.h:349). Its Rect is the snapport:
// the scrollport less scroll-padding, in the container's border box.
//
// Not ported: targeted_area_id_, the :target element's area, as louis14 has no
// :target; and the browser controls' height adjustment.
type SnapContainerData struct {
	ScrollSnapType ScrollSnapType
	Rect           geometry.RectF
	// MaxPosition is the largest scroll position; the smallest is 0.
	MaxPosition geometry.PointF
	// ProximityRange is how far a scroll may be moved to snap.
	ProximityRange geometry.PointF
	SnapAreaList   []SnapAreaData
	// TargetSnapAreaElementIDs are the areas snapped to now.
	TargetSnapAreaElementIDs TargetSnapAreaElementIDs
	HasHorizontalWritingMode bool
}

// NewSnapContainerData returns the data of a container without snap areas and
// with an unlimited proximity range (:214-217).
func NewSnapContainerData(snapType ScrollSnapType) *SnapContainerData {
	return &SnapContainerData{
		ScrollSnapType: snapType,
		ProximityRange: geometry.PointF{X: math.MaxFloat32, Y: math.MaxFloat32},
	}
}

// Equal mirrors SnapContainerData::operator== (scroll_snap_data.h:363-372).
func (d *SnapContainerData) Equal(o *SnapContainerData) bool {
	return o != nil && d.ScrollSnapType == o.ScrollSnapType &&
		d.Rect == o.Rect &&
		d.MaxPosition == o.MaxPosition &&
		d.ProximityRange == o.ProximityRange &&
		slices.Equal(d.SnapAreaList, o.SnapAreaList) &&
		d.TargetSnapAreaElementIDs == o.TargetSnapAreaElementIDs &&
		d.HasHorizontalWritingMode == o.HasHorizontalWritingMode
}

// snapsOnBothAxes reports whether the snap type names both axes.
func (d *SnapContainerData) snapsOnBothAxes() bool {
	return d.ScrollSnapType.Axis == SnapAxisBoth || d.ScrollSnapType.Axis == SnapAxisPair
}

// isValidSnapArea reports whether strategy may snap to area on axis; with the
// type pair an area must be aligned on both axes. Mirrors
// SnapContainerData::IsValidSnapArea (:241-253).
func (d *SnapContainerData) isValidSnapArea(axis SearchAxis, strategy SnapSelectionStrategy, area *SnapAreaData) bool {
	return strategy.IsValidSnapArea(axis, area) &&
		(d.ScrollSnapType.Axis != SnapAxisPair || area.hasDualAxisSnapAlignment())
}

// FindSnapPosition returns the position a scroll with strategy ends at.
// Mirrors SnapContainerData::FindSnapPosition (:378-589).
func (d *SnapContainerData) FindSnapPosition(strategy SnapSelectionStrategy) SnapPositionData {
	if !d.ScrollSnapType.Snaps {
		return SnapPositionData{}
	}
	axis := d.ScrollSnapType.Axis
	shouldSnapOnX := strategy.ShouldSnapOnX() && (axis == SnapAxisX || d.snapsOnBothAxes())
	shouldSnapOnY := strategy.ShouldSnapOnY() && (axis == SnapAxisY || d.snapsOnBothAxes())
	if !shouldSnapOnX && !shouldSnapOnY {
		// The scroll was along the axis that does not snap: the other one
		// stays where it is snapped.
		var result SnapPositionData
		if axis != SnapAxisY {
			result.TargetElementIDs.X = d.TargetSnapAreaElementIDs.X
		}
		if axis != SnapAxisX {
			result.TargetElementIDs.Y = d.TargetSnapAreaElementIDs.Y
		}
		return result
	}

	var selectedX, selectedY *snapSearchResult
	if shouldSnapOnX {
		selectedX = d.searchFromBasePosition(SearchAxisX, strategy)
	}
	if shouldSnapOnY {
		selectedY = d.searchFromBasePosition(SearchAxisY, strategy)
	}
	if selectedX == nil && selectedY == nil {
		// A search along one axis misses the areas that are off screen on
		// the other.
		if shouldSnapOnX && shouldSnapOnY && !strategy.ShouldRespectSnapStop() {
			return d.findSnapPositionForMutualSnap(strategy)
		}
		return SnapPositionData{}
	}

	if axis == SnapAxisPair {
		selectedX, selectedY = d.selectPair(strategy, selectedX, selectedY)
	}

	// Both areas must be visible where the scroll ends: search one axis again
	// from the other's offset.
	if shouldSnapOnX && shouldSnapOnY &&
		(selectedX == nil || selectedY == nil || !isMutualVisible(selectedX, selectedY)) {
		axisToFollow := SearchAxisX
		if selectedX != nil && selectedY != nil {
			axisToFollow = d.selectAxisToFollowForMutualVisibility(strategy, selectedX, selectedY)
		} else if selectedY != nil {
			axisToFollow = SearchAxisY
		}
		if axisToFollow == SearchAxisX {
			selectedY = d.findClosestValidArea(SearchAxisY, strategy, selectedX)
		} else {
			selectedX = d.findClosestValidArea(SearchAxisX, strategy, selectedY)
		}
	}

	current := strategy.CurrentPosition()
	d.selectAlternativeForSearchResult(selectedY, selectedX, current.X)
	d.selectAlternativeForSearchResult(selectedX, selectedY, current.Y)

	// An axis without a result keeps its position, and the area it snapped to
	// if that still exists.
	result := SnapPositionData{Found: true, Position: current}
	for i := range d.SnapAreaList {
		id := d.SnapAreaList[i].ElementID
		if id == d.TargetSnapAreaElementIDs.X {
			result.TargetElementIDs.X = id
		}
		if id == d.TargetSnapAreaElementIDs.Y {
			result.TargetElementIDs.Y = id
		}
	}
	if selectedX != nil {
		result.Position.X = selectedX.snapOffset
		result.TargetElementIDs.X = selectedX.elementID()
	}
	if selectedY != nil {
		result.Position.Y = selectedY.snapOffset
		result.TargetElementIDs.Y = selectedY.elementID()
	}
	return result
}

// searchFromBasePosition searches axis with the other axis at the strategy's
// base position, clamped to the scroll range: the area snapped to before if
// the strategy prioritizes it, else the closest (:415-444).
func (d *SnapContainerData) searchFromBasePosition(axis SearchAxis, strategy SnapSelectionStrategy) *snapSearchResult {
	cross := axis.cross()
	initial := &snapSearchResult{
		snapOffset:           clamp(cross.of(strategy.BasePosition()), 0, cross.of(d.MaxPosition)),
		axis:                 cross,
		snapportVisibleRange: axis.rangeOf(d.Rect),
		snapportMaxVisible:   axis.of(d.MaxPosition),
	}
	if strategy.ShouldPrioritizeSnapTargets() {
		if result := d.getTargetSnapAreaSearchResult(strategy, axis, initial); result != nil {
			return result
		}
	}
	return d.findClosestValidArea(axis, strategy, initial)
}

// selectPair makes the results of scroll-snap-type: pair, one of which may be
// nil, results of one area (:458-487).
func (d *SnapContainerData) selectPair(strategy SnapSelectionStrategy, x, y *snapSearchResult) (*snapSearchResult, *snapSearchResult) {
	if x == nil {
		x = d.getSnapSearchResult(SearchAxisX, y.area)
	}
	if y == nil {
		y = d.getSnapSearchResult(SearchAxisY, x.area)
	}
	if x.area == y.area {
		return x, y
	}
	xCross := d.getSnapSearchResult(SearchAxisY, x.area)
	yCross := d.getSnapSearchResult(SearchAxisX, y.area)
	comparison := strategy.Compare2dCandidates(
		geometry.PointF{X: x.snapOffset, Y: xCross.snapOffset},
		geometry.PointF{X: yCross.snapOffset, Y: y.snapOffset})
	// If they are equally good, the block axis's area is chosen.
	if comparison > 0 || comparison == 0 && d.HasHorizontalWritingMode {
		return yCross, y
	}
	return x, xCross
}

// findSnapPositionForMutualSnap returns the snap position of the closest area
// that is aligned on both axes, the y distance first. It is searched for only
// if neither axis alone has a result. Mirrors
// SnapContainerData::FindSnapPositionForMutualSnap (:604-646).
func (d *SnapContainerData) findSnapPositionForMutualSnap(strategy SnapSelectionStrategy) SnapPositionData {
	var result SnapPositionData
	smallest := geometry.Vector2dF{X: math.MaxFloat32, Y: math.MaxFloat32}
	for i := range d.SnapAreaList {
		area := &d.SnapAreaList[i]
		if !strategy.IsValidSnapArea(SearchAxisX, area) || !strategy.IsValidSnapArea(SearchAxisY, area) {
			continue
		}
		position := geometry.PointF{
			X: d.getSnapSearchResult(SearchAxisX, area).snapOffset,
			Y: d.getSnapSearchResult(SearchAxisY, area).snapOffset,
		}
		delta := position.Sub(strategy.CurrentPosition())
		if math.Abs(delta.X) > d.ProximityRange.X || math.Abs(delta.Y) > d.ProximityRange.Y {
			continue
		}
		distance := distanceFromCorridor(delta, d.Rect.Size)
		if distance.Y < smallest.Y || distance.Y == smallest.Y && distance.X < smallest.X {
			smallest = distance
			result = SnapPositionData{
				Found:            true,
				Position:         position,
				TargetElementIDs: TargetSnapAreaElementIDs{X: area.ElementID, Y: area.ElementID},
			}
		}
	}
	return result
}

// distanceFromCorridor returns how far delta is outside a box of size at the
// origin. Mirrors DistanceFromCorridor (:25-45).
func distanceFromCorridor(delta geometry.Vector2dF, size geometry.SizeF) geometry.Vector2dF {
	outside := func(d, extent float64) float64 { return max(-d, d-extent, 0) }
	return geometry.Vector2dF{X: outside(delta.X, size.Width), Y: outside(delta.Y, size.Height)}
}

// getTargetSnapAreaSearchResult returns the result of the area snapped to
// before, nil if it no longer exists. In an area larger than the snapport the
// areas within it are considered too. Mirrors
// SnapContainerData::GetTargetSnapAreaSearchResult (:648-679).
func (d *SnapContainerData) getTargetSnapAreaSearchResult(strategy SnapSelectionStrategy, axis SearchAxis, crossResult *snapSearchResult) *snapSearchResult {
	target := d.TargetSnapAreaElementIDs.on(axis)
	if target == nil {
		return nil
	}
	for i := range d.SnapAreaList {
		area := &d.SnapAreaList[i]
		if area.ElementID != target || !d.isValidSnapArea(axis, strategy, area) {
			continue
		}
		if d.canCoverSnapportOnAxis(axis, area) {
			areaRange := axis.rangeOf(area.Rect)
			if covering := d.findClosestValidAreaInternal(axis, strategy, crossResult, true, &areaRange); covering != nil {
				return covering
			}
		}
		return d.getSnapSearchResult(axis, area)
	}
	return nil
}

// canCoverSnapportOnAxis mirrors CanCoverSnapportOnAxis (:143-150).
func (d *SnapContainerData) canCoverSnapportOnAxis(axis SearchAxis, area *SnapAreaData) bool {
	if axis == SearchAxisX {
		return area.Rect.Width() >= d.Rect.Width()
	}
	return area.Rect.Height() >= d.Rect.Height()
}

// findClosestValidArea returns the best result on axis: an area with
// scroll-snap-stop: always on the way there stops the scroll, and a mandatory
// container snaps against the scroll's direction rather than not at all.
// Mirrors SnapContainerData::FindClosestValidArea (:704-747).
func (d *SnapContainerData) findClosestValidArea(axis SearchAxis, strategy SnapSelectionStrategy, crossResult *snapSearchResult) *snapSearchResult {
	result := d.findClosestValidAreaInternal(axis, strategy, crossResult, true, nil)
	current := strategy.CurrentPosition()
	if result != nil && strategy.ShouldRespectSnapStop() {
		mustOnly := CreateForDirection(current, strategy.IntendedPosition().Sub(current), SnapStopAlwaysFilterRequire)
		result = closestSearchResult(axis.of(current), result,
			d.findClosestValidAreaInternal(axis, mustOnly, crossResult, false, nil))
	}
	if result != nil || d.ScrollSnapType.Strictness == SnapStrictnessProximity || !strategy.HasIntendedDirection() {
		return result
	}
	relaxed := CreateForEndPosition(current, strategy.ShouldSnapOnX(), strategy.ShouldSnapOnY())
	return d.findClosestValidAreaInternal(axis, relaxed, crossResult, true, nil)
}

// findClosestValidAreaInternal returns the best result on axis that is
// visible at crossResult's offset, and at whose offset crossResult's area is.
// considerCovering allows the intended position if an area covers the
// snapport there; activeRange, if not nil, restricts the search to the areas
// that intersect it. Mirrors
// SnapContainerData::FindClosestValidAreaInternal (:749-896).
func (d *SnapContainerData) findClosestValidAreaInternal(axis SearchAxis, strategy SnapSelectionStrategy, crossResult *snapSearchResult, considerCovering bool, activeRange *geometry.RangeF) *snapSearchResult {
	var closest, coveringIntended *snapSearchResult
	intendedPosition := axis.of(strategy.IntendedPosition())
	basePosition := axis.of(strategy.BasePosition())
	smallestDistance := axis.of(d.ProximityRange)
	preferred := strategy.PrefersSnapPositions()

	evaluate := func(candidate *snapSearchResult, areaIndex int) {
		if !isMutualVisible(candidate, crossResult) || !strategy.IsValidSnapPosition(axis, candidate.snapOffset) {
			return
		}
		distance := math.Abs(candidate.snapOffset - basePosition)
		if distance > smallestDistance {
			return
		}
		if distance < smallestDistance || preferred && (closest == nil || candidate.hasFocusWithin()) {
			smallestDistance = distance
			closest = candidate
			return
		}
		if closest == nil || closest.hasFocusWithin() {
			return
		}
		// The first of the areas aligned at one position wins, except that a
		// descendant wins over its ancestor.
		area := candidate.area
		if candidate.snapOffset == closest.snapOffset && d.isDescendantSnapArea(areaIndex, closest.area) {
			closest = candidate
		} else if d.snapsOnBothAxes() && area.hasDualAxisSnapAlignment() {
			d.updateSearchAlternative(closest, area, areaIndex, strategy)
		}
	}

	for i := range d.SnapAreaList {
		area := &d.SnapAreaList[i]
		if !d.isValidSnapArea(axis, strategy, area) ||
			activeRange != nil && !activeRange.Intersects(axis.rangeOf(area.Rect)) {
			continue
		}
		candidate := d.getSnapSearchResult(axis, area)
		evaluate(candidate, i)
		if !considerCovering || !d.canCoverSnapportOnAxis(axis, area) {
			continue
		}
		covering := d.findCoveringCandidate(area, axis, candidate, intendedPosition)
		if covering == nil {
			continue
		}
		if covering.snapOffset == intendedPosition {
			coveringIntended = setOrUpdateResult(covering, coveringIntended)
		} else {
			// Away from the intended position it competes with the aligned
			// positions.
			evaluate(covering, i)
		}
	}
	return strategy.PickBestResult(closest, coveringIntended)
}

// isDescendantSnapArea reports whether the area at index is inside ancestor.
// Mirrors SnapContainerData::IsDescendantSnapArea (:898-913).
func (d *SnapContainerData) isDescendantSnapArea(index int, ancestor *SnapAreaData) bool {
	for offset := d.SnapAreaList[index].ParentSnapAreaOffset; offset != 0; {
		index -= offset
		parent := &d.SnapAreaList[index]
		if parent.ElementID == ancestor.ElementID {
			return true
		}
		offset = parent.ParentSnapAreaOffset
	}
	return false
}

// getSnapSearchResult returns the offset at which area and the snapport are
// aligned on axis, clamped to the scroll range. area is aligned on axis.
// Mirrors SnapContainerData::GetSnapSearchResult (:915-964).
func (d *SnapContainerData) getSnapSearchResult(axis SearchAxis, area *SnapAreaData) *snapSearchResult {
	snapport, rect := axis.rangeOf(d.Rect), axis.rangeOf(area.Rect)
	var offset float64
	switch area.ScrollSnapAlign.on(axis) {
	case SnapAlignmentStart:
		offset = rect.Start - snapport.Start
	case SnapAlignmentCenter:
		offset = (rect.Start+rect.End)/2 - (snapport.Start+snapport.End)/2
	case SnapAlignmentEnd:
		offset = rect.End - snapport.End
	default:
		panic("input: snap area is not aligned on the axis")
	}
	return &snapSearchResult{
		snapOffset:           clamp(offset, 0, axis.of(d.MaxPosition)),
		axis:                 axis,
		area:                 area,
		rect:                 &area.Rect,
		snapportVisibleRange: axis.cross().rangeOf(d.Rect),
		snapportMaxVisible:   axis.cross().of(d.MaxPosition),
	}
}

// findCoveringCandidate returns the offset closest to intendedPosition at
// which area covers the snapport and no other area (an intruder) is in it, or
// nil. Mirrors SnapContainerData::FindCoveringCandidate (:966-1080).
func (d *SnapContainerData) findCoveringCandidate(area *SnapAreaData, axis SearchAxis, aligned *snapSearchResult, intendedPosition float64) *snapSearchResult {
	snapport := axis.rangeOf(d.Rect)
	areaRange := axis.rangeOf(area.Rect)
	preferred := geometry.RangeF{
		Start: intendedPosition + snapport.Start,
		End:   intendedPosition + snapport.End,
	}
	// The parts of the area free of intruders: before those that intersect
	// the preferred snapport, between those above and below its middle, and
	// after them.
	backward, middle, forward := areaRange, areaRange, areaRange
	for i := range d.SnapAreaList {
		intruder := axis.rangeOf(d.SnapAreaList[i].Rect)
		if intruder.Start > areaRange.End || intruder.End < areaRange.Start {
			continue
		}
		if intruder.Start <= areaRange.Start && intruder.End >= areaRange.End {
			// An area around this one is no intruder.
			continue
		}
		if intruder.End < preferred.Start {
			backward.Start = max(backward.Start, intruder.End)
		} else {
			backward.End = min(backward.End, intruder.Start)
		}
		if intruder.Start > preferred.End {
			forward.End = min(forward.End, intruder.Start)
		} else {
			forward.Start = max(forward.Start, intruder.End)
		}
		if intruder.Contains(preferred) || preferred.Contains(intruder) {
			middle = geometry.RangeF{}
		} else if intruder.Start <= preferred.Start {
			middle.Start = max(middle.Start, intruder.End)
		} else {
			middle.End = min(middle.End, intruder.Start)
		}
	}

	candidate := func(dodging geometry.RangeF) *snapSearchResult {
		return searchResultForDodgingRange(areaRange, dodging, aligned, intendedPosition, snapport, area.ScrollSnapAlign.on(axis))
	}
	if result := candidate(middle); result != nil {
		return result
	}
	return closestSearchResult(intendedPosition, candidate(backward), candidate(forward))
}

// searchResultForDodgingRange returns aligned moved to the offset closest to
// preferredOffset at which the snapport is within dodging. If it does not fit
// there it is aligned with dodging instead, so that its contents can be
// reached. nil for an empty range. Mirrors SearchResultForDodgingRange
// (:88-141).
func searchResultForDodgingRange(area, dodging geometry.RangeF, aligned *snapSearchResult, preferredOffset float64, snapport geometry.RangeF, alignment SnapAlignment) *snapSearchResult {
	if dodging.IsEmpty() || dodging.IsReversed() {
		return nil
	}
	result := *aligned
	minOffset, maxOffset := dodging.Start-snapport.Start, dodging.End-snapport.End
	if maxOffset > minOffset {
		result.snapOffset = clamp(preferredOffset, minOffset, maxOffset)
		return &result
	}
	var offset float64
	switch alignment {
	case SnapAlignmentStart:
		offset = minOffset
	case SnapAlignmentCenter:
		offset = (minOffset + maxOffset) / 2
	case SnapAlignmentEnd:
		offset = maxOffset
	}
	minOffset, maxOffset = area.Start-snapport.Start, area.End-snapport.End
	if maxOffset < minOffset {
		return nil
	}
	result.snapOffset = clamp(offset, minOffset, maxOffset)
	return &result
}

// updateSearchAlternative makes candidate the alternative of current if it is
// closer on the other axis, or as close and inside the alternative. current's
// own area is the first alternative if it is aligned on both axes. Mirrors
// SnapContainerData::UpdateSearchAlternative (:1177-1222).
func (d *SnapContainerData) updateSearchAlternative(current *snapSearchResult, candidate *SnapAreaData, candidateIndex int, strategy SnapSelectionStrategy) {
	cross := current.axis.cross()
	if current.alternative == nil && current.area.hasDualAxisSnapAlignment() {
		current.alternative = &snapSearchResultAlternative{
			area:                current.area,
			crossAxisSnapOffset: d.getSnapSearchResult(cross, current.area).snapOffset,
		}
	}
	candidateOffset := d.getSnapSearchResult(cross, candidate).snapOffset
	if alternative := current.alternative; alternative != nil {
		base := cross.of(strategy.BasePosition())
		candidateDistance := math.Abs(base - candidateOffset)
		distance := math.Abs(base - alternative.crossAxisSnapOffset)
		if candidateDistance > distance ||
			candidateDistance == distance && !d.isDescendantSnapArea(candidateIndex, alternative.area) {
			return
		}
	}
	current.alternative = &snapSearchResultAlternative{area: candidate, crossAxisSnapOffset: candidateOffset}
}

// snappedToTolerance mirrors kSnappedToTolerance (:1116).
const snappedToTolerance = 1.0

// selectAlternativeForSearchResult makes selection's alternative its area if
// that is also aligned on the other axis: at crossSelection's offset, or
// without one at the current position there. selection may be nil. Mirrors
// SnapContainerData::SelectAlternativeIdForSearchResult (:1224-1245) and its
// callers' conditions (:515-524).
func (d *SnapContainerData) selectAlternativeForSearchResult(selection, crossSelection *snapSearchResult, crossCurrentPosition float64) {
	if selection == nil || selection.alternative == nil {
		return
	}
	var crossOffset float64
	if crossSelection != nil {
		crossOffset = crossSelection.snapOffset
	} else {
		crossOffset = clamp(crossCurrentPosition, 0, selection.axis.cross().of(d.MaxPosition))
	}
	if math.Abs(crossOffset-selection.alternative.crossAxisSnapOffset) <= snappedToTolerance {
		selection.area = selection.alternative.area
	}
}

// selectAxisToFollowForMutualVisibility returns the axis whose result stays
// when the areas of x and y are not visible together. Mirrors
// SnapContainerData::SelectAxisToFollowForMutualVisibility (:1247-1293).
func (d *SnapContainerData) selectAxisToFollowForMutualVisibility(strategy SnapSelectionStrategy, x, y *snapSearchResult) SearchAxis {
	if strategy.ShouldPrioritizeSnapTargets() {
		// The axis that was snapped before, then the one with the focused
		// area, then the block axis.
		switch {
		case d.TargetSnapAreaElementIDs.X == nil:
			return SearchAxisY
		case d.TargetSnapAreaElementIDs.Y == nil:
			return SearchAxisX
		case x.hasFocusWithin():
			return SearchAxisX
		case y.hasFocusWithin() || d.HasHorizontalWritingMode:
			return SearchAxisY
		}
		return SearchAxisX
	}
	base := strategy.BasePosition()
	if math.Abs(x.snapOffset-base.X) <= math.Abs(y.snapOffset-base.Y) {
		return SearchAxisX
	}
	return SearchAxisY
}
