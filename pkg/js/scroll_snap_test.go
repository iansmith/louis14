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
func TestScrollSnap(t *testing.T) { runChrome159Scenario(t, "scroll_snap") }

// The scroll snap properties: what parses, the specified and the computed
// values (core/css/properties/longhands/longhands_custom.cc:9218-9440 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestScrollSnapValues(t *testing.T) { runChrome159Scenario(t, "scroll_snap_values") }
