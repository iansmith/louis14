package input

import (
	"cmp"
	"math"

	"louis14/pkg/geometry"
)

// SnapStopAlwaysFilter mirrors cc::SnapStopAlwaysFilter
// (cc/input/snap_selection_strategy.h @
// feb46ee808abee961e9321277b70b55697d3f8ad): whether only the areas with
// scroll-snap-stop: always are searched.
type SnapStopAlwaysFilter uint8

const (
	SnapStopAlwaysFilterIgnore SnapStopAlwaysFilter = iota
	SnapStopAlwaysFilterRequire
)

// SnapSelectionStrategy tells how a scroll wants its snap position chosen.
// Mirrors cc::SnapSelectionStrategy (cc/input/snap_selection_strategy.h:
// 21-128 @ feb46ee808abee961e9321277b70b55697d3f8ad); the line numbers of its
// implementations are of snap_selection_strategy.cc at the same SHA.
//
// Not ported: CreateForPageScroll, and use_fractional_offsets, which is the
// FractionalScrollOffsets flag — off in Chrome 159.
type SnapSelectionStrategy interface {
	// ShouldSnapOnX and ShouldSnapOnY report whether the scroll moved the
	// axis, so that it may snap there.
	ShouldSnapOnX() bool
	ShouldSnapOnY() bool
	// ShouldPrioritizeSnapTargets reports whether the area snapped to before
	// is snapped to again if it still exists.
	ShouldPrioritizeSnapTargets() bool
	// IntendedPosition is the scroll's end position if nothing snaps.
	IntendedPosition() geometry.PointF
	// BasePosition is the position the snap position should be close to.
	BasePosition() geometry.PointF
	// CurrentPosition is the container's scroll position.
	CurrentPosition() geometry.PointF
	// PrefersSnapPositions is IsPreferredSnapPosition, which without
	// CreateForPageScroll has one answer for all positions a scroll may end
	// at: no for CreateForDirection, whose largest preferred displacement is
	// 0, and yes for the others.
	PrefersSnapPositions() bool
	// IsValidSnapPosition reports whether the scroll may end at position on
	// axis.
	IsValidSnapPosition(axis SearchAxis, position float64) bool
	// IsValidSnapArea reports whether the scroll may snap to area on axis.
	IsValidSnapArea(axis SearchAxis, area *SnapAreaData) bool
	// HasIntendedDirection reports whether the scroll goes in a direction.
	HasIntendedDirection() bool
	// ShouldRespectSnapStop reports whether an area with scroll-snap-stop:
	// always is not passed over.
	ShouldRespectSnapStop() bool
	// PickBestResult decides between the closest snap position and the
	// intended position, if a snap area covers the snapport there. Either may
	// be nil.
	PickBestResult(closest, covering *snapSearchResult) *snapSearchResult
	// Compare2dCandidates is negative if a is the better of two snap
	// positions, positive if b is, and 0 if they are equally good.
	Compare2dCandidates(a, b geometry.PointF) int
}

// CreateForEndPosition returns the strategy of a scroll to a position
// (:16-21).
func CreateForEndPosition(currentPosition geometry.PointF, scrolledX, scrolledY bool) SnapSelectionStrategy {
	return &endPositionStrategy{currentPosition: currentPosition, scrolledX: scrolledX, scrolledY: scrolledY}
}

// CreateForDirection returns the strategy of a small scroll in a direction,
// which prefers to stop at snap areas (:23-31).
func CreateForDirection(currentPosition geometry.PointF, step geometry.Vector2dF, filter SnapStopAlwaysFilter) SnapSelectionStrategy {
	return &directionStrategy{currentPosition: currentPosition, step: step, snapStopAlwaysFilter: filter}
}

// CreateForDisplacement returns the strategy of a scroll by a distance in a
// direction, which prefers to go the distance (:33-44).
func CreateForDisplacement(currentPosition geometry.PointF, displacement geometry.Vector2dF) SnapSelectionStrategy {
	return &directionStrategy{currentPosition: currentPosition, step: displacement, preferDistance: true}
}

// CreateForTargetElement returns the strategy of snapping again after layout:
// to the areas snapped to before, else to the closest (:79-84).
func CreateForTargetElement(currentPosition geometry.PointF) SnapSelectionStrategy {
	return &endPositionStrategy{currentPosition: currentPosition, scrolledX: true, scrolledY: true, prioritizeSnapTargets: true}
}

// isValidSnapArea mirrors SnapSelectionStrategy::IsValidSnapArea (:94-99).
func isValidSnapArea(axis SearchAxis, area *SnapAreaData) bool {
	return area.ScrollSnapAlign.on(axis) != SnapAlignmentNone
}

// lengthSquared returns v's squared length as a float, as the callers narrow
// it, so that equal distances compare equal.
func lengthSquared(v geometry.Vector2dF) float32 { return float32(v.LengthSquared()) }

// compareDistance mirrors SnapSelectionStrategy::Compare2dCandidates
// (:109-121).
func compareDistance(a, b, base geometry.PointF) int {
	return cmp.Compare(lengthSquared(a.Sub(base)), lengthSquared(b.Sub(base)))
}

// endPositionStrategy is cc::EndPositionStrategy (snap_selection_strategy.h:
// 140): the snap position closest to the end position, or the end position
// itself if a snap area covers the snapport there.
type endPositionStrategy struct {
	currentPosition       geometry.PointF
	scrolledX, scrolledY  bool
	prioritizeSnapTargets bool
}

func (s *endPositionStrategy) ShouldSnapOnX() bool               { return s.scrolledX }
func (s *endPositionStrategy) ShouldSnapOnY() bool               { return s.scrolledY }
func (s *endPositionStrategy) ShouldPrioritizeSnapTargets() bool { return s.prioritizeSnapTargets }
func (s *endPositionStrategy) IntendedPosition() geometry.PointF { return s.currentPosition }
func (s *endPositionStrategy) BasePosition() geometry.PointF     { return s.currentPosition }
func (s *endPositionStrategy) CurrentPosition() geometry.PointF  { return s.currentPosition }
func (s *endPositionStrategy) PrefersSnapPositions() bool        { return true }
func (s *endPositionStrategy) HasIntendedDirection() bool        { return false }
func (s *endPositionStrategy) ShouldRespectSnapStop() bool       { return false }

// IsValidSnapPosition is :145-149.
func (s *endPositionStrategy) IsValidSnapPosition(axis SearchAxis, _ float64) bool {
	return s.scrolledX && axis == SearchAxisX || s.scrolledY && axis == SearchAxisY
}

func (s *endPositionStrategy) IsValidSnapArea(axis SearchAxis, area *SnapAreaData) bool {
	return isValidSnapArea(axis, area)
}

// PickBestResult is :159-163.
func (s *endPositionStrategy) PickBestResult(closest, covering *snapSearchResult) *snapSearchResult {
	if covering != nil {
		return covering
	}
	return closest
}

func (s *endPositionStrategy) Compare2dCandidates(a, b geometry.PointF) int {
	return compareDistance(a, b, s.BasePosition())
}

// directionStrategy is cc::DirectionStrategy (snap_selection_strategy.h:192):
// the first snap position in the direction, or, if the distance is preferred,
// the one closest to the end position.
type directionStrategy struct {
	currentPosition geometry.PointF
	step            geometry.Vector2dF
	// preferDistance is StepPreference::kDistance, else kDirection.
	preferDistance       bool
	snapStopAlwaysFilter SnapStopAlwaysFilter
}

func (s *directionStrategy) ShouldSnapOnX() bool               { return s.step.X != 0 }
func (s *directionStrategy) ShouldSnapOnY() bool               { return s.step.Y != 0 }
func (s *directionStrategy) ShouldPrioritizeSnapTargets() bool { return false }
func (s *directionStrategy) CurrentPosition() geometry.PointF  { return s.currentPosition }
func (s *directionStrategy) PrefersSnapPositions() bool        { return s.preferDistance }
func (s *directionStrategy) HasIntendedDirection() bool        { return true }
func (s *directionStrategy) ShouldRespectSnapStop() bool       { return true }

func (s *directionStrategy) IntendedPosition() geometry.PointF {
	return s.currentPosition.Add(s.step)
}

// BasePosition is :181-185.
func (s *directionStrategy) BasePosition() geometry.PointF {
	if s.preferDistance {
		return s.IntendedPosition()
	}
	return s.currentPosition
}

// IsValidSnapPosition is :200-219. The offset snapped to is fractional but
// the scroll offset is not, so a position less than 1px away is the current
// one.
func (s *directionStrategy) IsValidSnapPosition(axis SearchAxis, position float64) bool {
	step, current := s.step.X, s.currentPosition.X
	if axis == SearchAxisY {
		step, current = s.step.Y, s.currentPosition.Y
	}
	delta := math.Trunc(position - current)
	return step > 0 && delta > 0 || step < 0 && delta < 0
}

// IsValidSnapArea is :221-226.
func (s *directionStrategy) IsValidSnapArea(axis SearchAxis, area *SnapAreaData) bool {
	return isValidSnapArea(axis, area) &&
		(s.snapStopAlwaysFilter == SnapStopAlwaysFilterIgnore || area.SnapStop == SnapStopAlways)
}

// PickBestResult is :232-266.
func (s *directionStrategy) PickBestResult(closest, covering *snapSearchResult) *snapSearchResult {
	if closest == nil {
		return covering
	}
	// A covering result keeps the intended position if both are of one area.
	if covering == nil {
		return closest
	}
	if covering.elementID() == closest.elementID() {
		return covering
	}
	if !s.preferDistance {
		if (s.step.X > 0 || s.step.Y > 0) && closest.snapOffset < covering.snapOffset {
			return closest
		}
		if (s.step.X < 0 || s.step.Y < 0) && closest.snapOffset > covering.snapOffset {
			return closest
		}
	}
	return covering
}

// Compare2dCandidates is :272-304: the candidate closer to the scroll's
// direction, else the closer one.
func (s *directionStrategy) Compare2dCandidates(a, b geometry.PointF) int {
	base := s.BasePosition()
	vA, vB := a.Sub(base), b.Sub(base)
	if lenA, lenB := lengthSquared(vA), lengthSquared(vB); lenA > 0 && lenB > 0 {
		// The larger cosine is the smaller angle.
		if order := cmp.Compare(s.cosine(vB, lenB), s.cosine(vA, lenA)); order != 0 {
			return order
		}
	}
	return compareDistance(a, b, base)
}

// cosine returns the cosine of the angle between the step and v, scaled by
// the step's length. vLengthSquared is v's.
func (s *directionStrategy) cosine(v geometry.Vector2dF, vLengthSquared float32) float32 {
	return float32(s.step.Dot(v) / float64(float32(math.Sqrt(float64(vLengthSquared)))))
}
