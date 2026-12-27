package input

import (
	"testing"

	"louis14/pkg/geometry"
)

var rect = geometry.NewRectF

func point(x, y float64) geometry.PointF { return geometry.PointF{X: x, Y: y} }

func vector(x, y float64) geometry.Vector2dF { return geometry.Vector2dF{X: x, Y: y} }

// aligned returns an area with one alignment on both axes.
func aligned(id ElementID, alignment SnapAlignment, r geometry.RectF) SnapAreaData {
	return SnapAreaData{ScrollSnapAlign: ScrollSnapAlign{Block: alignment, Inline: alignment}, Rect: r, ElementID: id}
}

func startArea(id ElementID, r geometry.RectF) SnapAreaData {
	return aligned(id, SnapAlignmentStart, r)
}

func xOnlyArea(id ElementID, r geometry.RectF) SnapAreaData {
	return SnapAreaData{ScrollSnapAlign: ScrollSnapAlign{Inline: SnapAlignmentStart}, Rect: r, ElementID: id}
}

func yOnlyArea(id ElementID, r geometry.RectF) SnapAreaData {
	return SnapAreaData{ScrollSnapAlign: ScrollSnapAlign{Block: SnapAlignmentStart}, Rect: r, ElementID: id}
}

// child returns area with its parent area offset places before it.
func child(offset int, area SnapAreaData) SnapAreaData {
	area.ParentSnapAreaOffset = offset
	return area
}

func always(area SnapAreaData) SnapAreaData {
	area.SnapStop = SnapStopAlways
	return area
}

func focused(area SnapAreaData) SnapAreaData {
	area.HasFocusWithin = true
	return area
}

// mandatory returns a container in the horizontal writing mode, Blink's
// default.
func mandatory(axis SnapAxis, snapport geometry.RectF, maxPosition geometry.PointF, areas ...SnapAreaData) *SnapContainerData {
	d := NewSnapContainerData(ScrollSnapType{Snaps: true, Axis: axis, Strictness: SnapStrictnessMandatory})
	d.Rect = snapport
	d.MaxPosition = maxPosition
	d.SnapAreaList = areas
	d.HasHorizontalWritingMode = true
	return d
}

func found(x, y float64, targetX, targetY ElementID) SnapPositionData {
	return SnapPositionData{
		Found:            true,
		Position:         point(x, y),
		TargetElementIDs: TargetSnapAreaElementIDs{X: targetX, Y: targetY},
	}
}

// The tests of cc/input/scroll_snap_data_unittest.cc:73-1005 @
// feb46ee808abee961e9321277b70b55697d3f8ad, under their names there, except
// for what SnapPositionData leaves out: the covered range and is_extremity.
// The covering tests do not check the targets there.
func TestFindSnapPosition(t *testing.T) {
	both := SnapAxisBoth
	proximity := func(d *SnapContainerData) *SnapContainerData {
		d.ScrollSnapType.Strictness = SnapStrictnessProximity
		return d
	}
	targets := func(x, y ElementID, d *SnapContainerData) *SnapContainerData {
		d.TargetSnapAreaElementIDs = TargetSnapAreaElementIDs{X: x, Y: y}
		return d
	}
	withinRange := func(x, y float64, d *SnapContainerData) *SnapContainerData {
		d.ProximityRange = point(x, y)
		return d
	}

	independent := mandatory(both, rect(0, 0, 200, 200), point(600, 800),
		xOnlyArea(10, rect(80, 0, 150, 150)), yOnlyArea(20, rect(0, 70, 150, 150)), startArea(30, rect(50, 150, 150, 150)))
	parentChain := mandatory(both, rect(0, 0, 300, 300), point(800, 800),
		startArea(10, rect(100, 100, 200, 200)),
		child(1, xOnlyArea(20, rect(100, 100, 150, 150))),
		child(1, startArea(30, rect(100, 100, 100, 100))))
	oneArea := mandatory(both, rect(0, 0, 200, 200), point(2000, 2000), startArea(10, rect(600, 0, 100, 100)))
	oneAreaProximity := proximity(mandatory(both, rect(0, 0, 200, 200), point(2000, 2000), startArea(10, rect(600, 0, 100, 100))))
	covering := mandatory(SnapAxisY, rect(0, 0, 200, 200), point(0, 2000), startArea(10, rect(0, 50, 200, 1000)))
	overlap1 := mandatory(SnapAxisY, rect(0, 0, 200, 200), point(0, 4800),
		startArea(10, rect(0, 50, 200, 4900)), startArea(20, rect(0, 2000, 200, 300)), startArea(30, rect(0, 2300, 200, 300)))
	overlap2 := mandatory(SnapAxisX, rect(0, 0, 200, 200), point(4800, 0),
		aligned(10, SnapAlignmentEnd, rect(0, 0, 5000, 200)), startArea(20, rect(100, 0, 300, 200)), startArea(30, rect(500, 0, 300, 200)))

	for _, tc := range []struct {
		name      string
		container *SnapContainerData
		strategy  SnapSelectionStrategy
		want      SnapPositionData
	}{
		{"StartAlignmentCalculation",
			mandatory(both, rect(10, 10, 200, 300), point(600, 800), startArea(10, rect(100, 150, 100, 100))),
			CreateForEndPosition(point(0, 0), true, true), found(90, 140, 10, 10)},
		{"CenterAlignmentCalculation",
			mandatory(both, rect(10, 10, 200, 300), point(600, 800), aligned(10, SnapAlignmentCenter, rect(100, 150, 100, 100))),
			CreateForEndPosition(point(0, 0), true, true), found(40, 40, 10, 10)},
		{"EndAlignmentCalculation",
			mandatory(both, rect(10, 10, 200, 200), point(600, 800), aligned(10, SnapAlignmentEnd, rect(150, 200, 100, 100))),
			CreateForEndPosition(point(0, 0), true, true), found(40, 90, 10, 10)},
		{"UnreachableSnapPositionCalculation",
			mandatory(both, rect(0, 0, 200, 200), point(100, 100), SnapAreaData{
				ScrollSnapAlign: ScrollSnapAlign{Block: SnapAlignmentEnd, Inline: SnapAlignmentStart},
				Rect:            rect(200, 0, 100, 100), ElementID: 10}),
			CreateForEndPosition(point(50, 50), true, true), found(100, 0, 10, 10)},
		{"FindsClosestSnapPositionIndependently", independent,
			CreateForEndPosition(point(100, 100), true, true), found(80, 70, 10, 20)},
		{"AlignedSiblingSnapAreasUseTreeOrder",
			mandatory(SnapAxisY, rect(0, 0, 300, 300), point(0, 800),
				startArea(10, rect(0, 100, 200, 100)), startArea(20, rect(0, 100, 100, 100))),
			CreateForEndPosition(point(0, 100), false, true), found(0, 100, nil, 10)},
		{"AlignedDescendantSnapAreaIsPreferred",
			mandatory(SnapAxisY, rect(0, 0, 300, 300), point(0, 800),
				startArea(10, rect(0, 100, 200, 100)),
				child(1, aligned(15, SnapAlignmentNone, rect(0, 100, 175, 100))),
				child(2, aligned(20, SnapAlignmentNone, rect(0, 100, 150, 100))),
				child(1, startArea(30, rect(0, 100, 100, 100)))),
			CreateForEndPosition(point(0, 100), false, true), found(0, 100, nil, 30)},
		{"SnapAreaParentChainCrossesAxes x", parentChain,
			CreateForEndPosition(point(100, 100), true, false), found(100, 100, 30, nil)},
		{"SnapAreaParentChainCrossesAxes y", parentChain,
			CreateForEndPosition(point(100, 100), false, true), found(100, 100, nil, 30)},
		{"BothAxisAlternativeUsesTreeOrderOverGeometricContainment",
			mandatory(both, rect(0, 0, 300, 300), point(800, 800),
				xOnlyArea(10, rect(100, 100, 100, 100)), startArea(20, rect(100, 100, 200, 200)), startArea(30, rect(100, 100, 50, 50))),
			CreateForEndPosition(point(100, 100), true, true), found(100, 100, 20, 20)},
		{"CommonBothAxisTargetSupersedesIndependentTreeOrderTargets",
			mandatory(both, rect(0, 0, 300, 300), point(800, 800),
				startArea(10, rect(100, 300, 100, 100)), startArea(20, rect(300, 100, 100, 100)), startArea(30, rect(100, 100, 100, 100))),
			CreateForEndPosition(point(100, 100), true, true), found(100, 100, 30, 30)},
		{"FindsClosestSnapPositionOnAxisValueBoth", independent,
			CreateForEndPosition(point(40, 120), true, true), found(50, 150, 30, 30)},
		{"DoesNotSnapOnNonScrolledAxis",
			mandatory(both, rect(0, 0, 200, 200), point(600, 800),
				xOnlyArea(10, rect(80, 0, 150, 150)), yOnlyArea(20, rect(0, 70, 150, 150))),
			CreateForEndPosition(point(100, 100), true, false), found(80, 100, 10, nil)},
		{"DoesNotSnapOnNonVisibleAreas",
			mandatory(both, rect(0, 0, 200, 200), point(600, 800),
				xOnlyArea(10, rect(300, 400, 100, 100)), yOnlyArea(20, rect(400, 300, 100, 100))),
			CreateForEndPosition(point(0, 0), true, true), SnapPositionData{}},
		{"SnapOnClosestAxisFirstIfVisibilityConflicts",
			mandatory(both, rect(0, 0, 200, 200), point(600, 800),
				xOnlyArea(10, rect(150, 0, 100, 100)), yOnlyArea(20, rect(0, 180, 100, 100)), yOnlyArea(30, rect(250, 80, 100, 100))),
			CreateForEndPosition(point(0, 0), true, true), found(150, 80, 10, 30)},
		{"DoesNotSnapToPositionsOutsideProximityRange",
			withinRange(50, 50, mandatory(both, rect(0, 0, 200, 200), point(600, 800), startArea(10, rect(80, 160, 100, 100)))),
			CreateForEndPosition(point(100, 100), true, true), found(80, 100, 10, nil)},
		{"MandatoryReturnsToCurrentIfNoValidAreaForward direction", oneArea,
			CreateForDirection(point(600, 0), vector(5, 0), SnapStopAlwaysFilterIgnore), found(600, 0, 10, nil)},
		{"MandatoryReturnsToCurrentIfNoValidAreaForward displacement", oneArea,
			CreateForDisplacement(point(600, 0), vector(15, 15)), found(600, 0, 10, 10)},
		{"MandatoryReturnsToCurrentIfNoValidAreaForward proximity, direction", oneAreaProximity,
			CreateForDirection(point(600, 0), vector(5, 0), SnapStopAlwaysFilterIgnore), SnapPositionData{}},
		{"MandatoryReturnsToCurrentIfNoValidAreaForward proximity, displacement", oneAreaProximity,
			CreateForDisplacement(point(600, 0), vector(15, 15)), SnapPositionData{}},
		{"MandatorySnapsBackwardIfNoValidAreaForward direction", oneArea,
			CreateForDirection(point(650, 0), vector(5, 0), SnapStopAlwaysFilterIgnore), found(600, 0, 10, nil)},
		{"MandatorySnapsBackwardIfNoValidAreaForward displacement", oneArea,
			CreateForDisplacement(point(650, 10), vector(15, 15)), found(600, 0, 10, 10)},
		{"MandatorySnapsBackwardIfNoValidAreaForward proximity, direction", oneAreaProximity,
			CreateForDirection(point(650, 0), vector(5, 0), SnapStopAlwaysFilterIgnore), SnapPositionData{}},
		{"MandatorySnapsBackwardIfNoValidAreaForward proximity, displacement", oneAreaProximity,
			CreateForDisplacement(point(650, 10), vector(15, 15)), SnapPositionData{}},
		{"ShouldNotPassScrollSnapStopAlwaysElement",
			mandatory(both, rect(0, 0, 200, 200), point(2000, 2000),
				always(startArea(10, rect(200, 0, 100, 100))), always(startArea(20, rect(400, 0, 100, 100))), startArea(30, rect(600, 0, 100, 100))),
			CreateForDisplacement(point(0, 0), vector(600, 0)), found(200, 0, 10, nil)},
		{"SnapStopAlwaysOverridesCoveringSnapArea",
			mandatory(both, rect(0, 0, 200, 200), point(600, 800),
				always(startArea(10, rect(100, 0, 100, 100))), startArea(20, rect(250, 0, 600, 600))),
			CreateForDisplacement(point(0, 0), vector(300, 0)), found(100, 0, 10, nil)},
		{"SnapStopAlwaysInReverseDirection",
			mandatory(both, rect(0, 0, 200, 300), point(600, 800), always(startArea(10, rect(100, 0, 100, 100)))),
			CreateForDisplacement(point(150, 0), vector(200, 0)), found(100, 0, 10, nil)},
		{"SnapStopAlwaysNotInterferingWithDirectionStrategy",
			mandatory(both, rect(0, 0, 200, 300), point(600, 800),
				startArea(10, rect(100, 0, 1, 1)), always(startArea(20, rect(120, 0, 1, 1)))),
			CreateForDirection(point(90, 0), vector(50, 0), SnapStopAlwaysFilterIgnore), found(100, 0, 10, nil)},
		{"SnapToOneTargetElementOnX",
			targets(20, nil, mandatory(both, rect(0, 0, 200, 300), point(600, 800),
				startArea(10, rect(100, 0, 1, 1)), startArea(20, rect(200, 100, 1, 1)), startArea(30, rect(300, 50, 1, 1)))),
			CreateForTargetElement(point(0, 0)), found(200, 50, 20, 30)},
		{"SnapToOneTargetElementOnY",
			targets(nil, 20, mandatory(both, rect(0, 0, 200, 300), point(600, 800),
				startArea(10, rect(0, 100, 1, 1)), startArea(20, rect(100, 200, 1, 1)), startArea(30, rect(50, 300, 1, 1)))),
			CreateForTargetElement(point(0, 0)), found(50, 200, 30, 20)},
		{"SnapToTwoTargetElementsMutualVisible",
			targets(10, 20, mandatory(both, rect(0, 0, 300, 300), point(600, 800),
				startArea(10, rect(100, 200, 1, 1)), startArea(20, rect(200, 100, 1, 1)), startArea(30, rect(0, 0, 1, 1)))),
			CreateForTargetElement(point(0, 0)), found(100, 100, 10, 20)},
		{"SnapToTwoTargetElementsNotMutualVisible",
			targets(10, 20, mandatory(both, rect(0, 0, 300, 300), point(600, 800),
				startArea(10, rect(100, 500, 1, 1)), startArea(20, rect(500, 100, 1, 1)), startArea(30, rect(350, 350, 1, 1)))),
			CreateForTargetElement(point(10, 0)), found(350, 100, 30, 20)},
		{"ReportCoveringArea covered", covering,
			CreateForDisplacement(point(0, 100), vector(0, 300)), found(0, 400, nil, 10)},
		{"ReportCoveringArea aligned", covering,
			CreateForDisplacement(point(0, 100), vector(0, -100)), found(0, 50, nil, 10)},
		{"CoveringWithOverlap1 in the big area", overlap1,
			CreateForDisplacement(point(0, 100), vector(0, 300)), found(0, 400, nil, 10)},
		{"CoveringWithOverlap1 start of the big area", overlap1,
			CreateForDisplacement(point(0, 100), vector(0, -100)), found(0, 50, nil, 10)},
		{"CoveringWithOverlap1 before the first small area", overlap1,
			CreateForDisplacement(point(0, 1600), vector(0, 290)), found(0, 1800, nil, 10)},
		{"CoveringWithOverlap1 to the first small area", overlap1,
			CreateForDisplacement(point(0, 1600), vector(0, 310)), found(0, 2000, nil, 20)},
		{"CoveringWithOverlap1 up out of the first small area", overlap1,
			CreateForDisplacement(point(0, 2000), vector(0, -150)), found(0, 1800, nil, 10)},
		{"CoveringWithOverlap1 to the second small area", overlap1,
			CreateForDisplacement(point(0, 1600), vector(0, 601)), found(0, 2300, nil, 30)},
		{"CoveringWithOverlap1 in the second small area", overlap1,
			CreateForDisplacement(point(0, 2300), vector(0, 50)), found(0, 2350, nil, 30)},
		{"CoveringWithOverlap1 out of the second small area", overlap1,
			CreateForDisplacement(point(0, 2301), vector(0, 200)), found(0, 2600, nil, 10)},
		{"CoveringWithOverlap1 up into the second small area", overlap1,
			CreateForDisplacement(point(0, 2700), vector(0, -300)), found(0, 2400, nil, 30)},
		{"CoveringWithOverlap2 in the first small area", overlap2,
			CreateForDisplacement(point(300, 0), vector(-150, 0)), found(150, 0, 20, nil)},
		{"CoveringWithOverlap2 start of the first small area", overlap2,
			CreateForDisplacement(point(300, 0), vector(-225, 0)), found(100, 0, 20, nil)},
		{"CoveringWithOverlap2 between the small areas", overlap2,
			CreateForDisplacement(point(200, 0), vector(75, 0)), found(300, 0, 10, nil)},
		{"CoveringWithOverlap2 before the first small area", overlap2,
			CreateForDisplacement(point(300, 0), vector(-275, 0)), found(0, 0, 10, nil)},
	} {
		if got := tc.container.FindSnapPosition(tc.strategy); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// SnapToFocusedElementHorizontal, Vertical and Both
// (cc/input/scroll_snap_data_unittest.cc:808-907 @
// feb46ee808abee961e9321277b70b55697d3f8ad): of two areas at the snap
// position the focused one is followed when a layout moves them apart.
func TestFindSnapPositionFocusedElement(t *testing.T) {
	for _, tc := range []struct {
		name          string
		axis          SnapAxis
		before, after geometry.RectF
		want          geometry.PointF
	}{
		{"horizontal", SnapAxisX, rect(0, 100, 100, 100), rect(100, 0, 100, 100), point(100, 0)},
		{"vertical", SnapAxisY, rect(100, 0, 100, 100), rect(0, 100, 100, 100), point(0, 100)},
		{"both", SnapAxisBoth, rect(0, 0, 100, 100), rect(200, 100, 100, 100), point(200, 100)},
	} {
		container := mandatory(tc.axis, rect(0, 0, 300, 300), point(600, 800),
			startArea(10, rect(0, 0, 100, 100)), focused(startArea(20, tc.before)))
		strategy := CreateForTargetElement(point(0, 0))
		result := container.FindSnapPosition(strategy)
		if !result.Found || result.Position != point(0, 0) {
			t.Errorf("%s: got %+v before the layout, want 0, 0", tc.name, result)
		}
		container.TargetSnapAreaElementIDs = result.TargetElementIDs
		container.SnapAreaList[1].Rect = tc.after
		if result = container.FindSnapPosition(strategy); !result.Found || result.Position != tc.want {
			t.Errorf("%s: got %+v after the layout, want %v", tc.name, result, tc.want)
		}
	}
}
