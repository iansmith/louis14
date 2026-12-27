package js

import "testing"

// A script scroll of an element scroller ends at a snap position, and a
// layout that changes the scroller's snap data snaps it again
// (Element::setScrollLeft, setScrollTop, ScrollLayoutBoxBy and
// ScrollLayoutBoxTo, core/dom/element.cc:2838, :2895, :3096 and :3137;
// LocalFrameView::ExecutePendingSnapUpdates,
// core/frame/local_frame_view.cc:6024;
// cc::SnapContainerData::FindSnapPosition, cc/input/scroll_snap_data.cc:378 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestScrollSnap(t *testing.T) {
	runChrome159Scenario(t, "scroll_snap",
		// Chrome was recorded with --hide-scrollbars, and the test's layout
		// has them; without the flag Chrome logs the same as louis14.
		"borders padding and scrollbars: 213,213 127,127 170,170 150,150",
		"borders padding and scrollbars: 213,213 142,142 178,178 158,158")
}

// The scroll snap properties: what parses, the specified and the computed
// values (core/css/properties/longhands/longhands_custom.cc:9218-9440 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestScrollSnapValues(t *testing.T) {
	runChrome159Scenario(t, "scroll_snap_values",
		// An inline style does not build a shorthand, any shorthand, from
		// longhands that were declared one by one.
		"-> scroll-margin: 1px 2px", "-> scroll-margin: ",
		"scroll-margin-block-end:1px -> scroll-margin-block: 1px", "scroll-margin-block-end:1px -> scroll-margin-block: ")
}

// The columns of a multicol container with a ::column that has a
// scroll-snap-align are snap areas (ColumnLayoutAlgorithm::LayoutLine,
// core/layout/column_layout_algorithm.cc:1385-1402; FragmentBuilder::
// AddSnapAreaForColumn, core/layout/fragment_builder.cc:318;
// SnapCoordinator::CalculateSnapAreaData,
// core/page/scrolling/snap_coordinator.cc:325 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestScrollSnapColumns(t *testing.T) {
	runChrome159Scenario(t, "scroll_snap_columns",
		// getComputedStyle ignores its pseudo-element argument.
		"computed style: center end 1px rgb(255, 0, 0) normal", "computed style: none 0px  normal")
}
