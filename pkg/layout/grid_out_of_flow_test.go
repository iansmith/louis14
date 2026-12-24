package layout

import "testing"

// The static position of a grid's out-of-flow children (LOU-1163), from
// GridLayoutAlgorithm::PlaceOutOfFlowItems (core/layout/grid/
// grid_layout_algorithm.cc:2353-2429 @
// feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159). The expected
// geometry is worked by hand from that function. It was not read off a
// running Chrome. Lines cited below without a file are that file's at that
// commit.

// A fixed-position child takes its static position from its grid area only
// when the grid is a containing block for fixed-position boxes (:2370,
// :2394-2399). A grid that is only position:relative is not: the static
// position is the start of the grid's content box (:2402-2404): 5 + 10 = 15.
// The area starts at 15 + 30 = 45 and 15 + 20 = 35.
func TestGridOutOfFlow_FixedChildStaticPosition(t *testing.T) {
	for _, tc := range []struct {
		name, grid string
		want       fragRect
	}{
		{"grid contains absolute boxes only", "position:relative", fragRect{15, 15, 8, 8}},
		{"grid contains fixed boxes", "transform:translate(0)", fragRect{45, 35, 8, 8}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectFragments(t,
				`<div style="display:grid; padding:10px; border:5px solid; width:100px; height:100px; `+
					`grid-template-columns:30px 40px; grid-template-rows:20px 50px; `+tc.grid+`">`+
					`<div id=a style="position:fixed; grid-column:2; grid-row:2; width:8px; height:8px"></div></div>`,
				map[string][]fragRect{"a": {tc.want}})
		})
	}
}

// A child the grid does not contain has its static position in the grid's
// content box as the fragment being laid out has it: the stitched border
// box less the border, scrollbar and padding of this fragment (:2376-2377,
// :2402-2404). A resumed fragment has no block-start padding
// (BoxFragmentBuilder::BorderScrollbarPadding, box_fragment_builder.h:
// 289-301 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the box starts at
// the fragment's edge and is taller by that padding.
//
// The grid is 320px tall. A fragment that breaks leaves a child whose static
// position is past the column to a later fragment (:2421-2427). A child the
// grid does contain keeps its grid area's offset in the stitched grid
// (:2394-2404).
func TestGridOutOfFlow_StaticPositionInResumedFragment(t *testing.T) {
	for _, tc := range []struct {
		name, grid, child string
		want              fragRect
	}{
		// First fragment: 20. It fits.
		{"start", "", "", fragRect{0, 20, 10, 10}},
		// First fragment: 20 + (320-20)/2 = 170, past the column. Second:
		// 320/2 = 160, less the 120 consumed = 40, the box's middle.
		{"center", "", "align-self:center", fragRect{100, 35, 10, 10}},
		// First: 20 + 300 = 320. Second: 320 - 120 = 200, past the column.
		// Third: 320 - 240 = 80, the box's end.
		{"end", "", "align-self:end", fragRect{200, 70, 10, 10}},
		// The third row starts at 20 + 200 = 220, past the first column.
		// Second fragment: 220 - 120 = 100.
		{"contained, in the third row", "position:relative", "grid-row:3", fragRect{100, 100, 10, 10}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectFragments(t, inColumns(3,
				`<div style="display:grid; padding-top:20px; grid-template-rows:100px 100px 100px; `+tc.grid+`">`+
					`<div id=a style="position:absolute; width:10px; height:10px; `+tc.child+`"></div>`+
					`<div></div><div></div><div></div></div>`),
				map[string][]fragRect{"a": {tc.want}})
		})
	}
}
