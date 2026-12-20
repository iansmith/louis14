package layout

import "testing"

// An inline-size-contained box's intrinsic inline size is its
// contain-intrinsic inline length instead of 0, so fit-content takes it
// (CalculateMinMaxSizesIgnoringChildren, length_utils.cc:1904-1915;
// LayoutBox::OverrideIntrinsicContentInlineSize, layout_box.cc:1271-1302 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The children (150px of
// inline-blocks) are ignored either way.
func TestContainIntrinsicInlineSizeMinMax(t *testing.T) {
	const kids = `<div style="display:inline-block; width:75px; height:35px"></div>` +
		`<div style="display:inline-block; width:75px; height:35px"></div>`
	for _, tc := range []struct {
		name          string
		style         string
		width, height float64
	}{
		{"no override", "contain:inline-size; height:50px; width:fit-content", 0, 50},
		{"physical", "contain:inline-size; height:50px; width:fit-content; contain-intrinsic-width:100px", 100, 50},
		{"logical", "contain:inline-size; height:50px; width:fit-content; contain-intrinsic-inline-size:100px", 100, 50},
		{"size containment", "contain:size; height:50px; width:fit-content; contain-intrinsic-inline-size:100px", 100, 50},
		{"block-axis length is not the inline size",
			"contain:inline-size; height:50px; width:fit-content; contain-intrinsic-block-size:100px", 0, 50},
		{"vertical", "contain:inline-size; height:fit-content; width:100px; contain-intrinsic-inline-size:50px; writing-mode:vertical-rl",
			100, 50},
		{"vertical physical", "contain:inline-size; height:fit-content; width:100px; contain-intrinsic-height:50px; writing-mode:vertical-rl",
			100, 50},
		// Grid and multicol take the length whole, before their tracks and
		// column formula (GridLayoutAlgorithm::ComputeMinMaxSizes,
		// grid_layout_algorithm.cc:257-269; ColumnLayoutAlgorithm::
		// ComputeMinMaxSizes, column_layout_algorithm.cc:433-441 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"grid", "display:grid; grid-template-columns:20px 20px; contain:inline-size; height:50px; width:fit-content; contain-intrinsic-inline-size:100px",
			100, 50},
		{"multicol", "column-count:3; column-gap:10px; contain:inline-size; height:50px; width:fit-content; contain-intrinsic-inline-size:100px",
			100, 50},
		// Size containment does not apply to a table (LayoutTable::
		// IsEligibleForSizeContainment, table/layout_table.h:208-211 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): it sizes from its
		// 150px of content.
		{"table", "display:table; contain:size; height:50px; width:fit-content; contain-intrinsic-inline-size:100px", 150, 50},
		{"not contained ignores it", "height:50px; width:fit-content; contain-intrinsic-inline-size:100px", 150, 50},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := findBoxByID(layoutRootTestHTML(t,
				`<!DOCTYPE html><body style="margin:0; font-size:0"><div id="t" style="`+tc.style+`">`+kids+`</div>`), "t")
			if target == nil {
				t.Fatal("no #t box")
			}
			if target.Width != tc.width || target.Height != tc.height {
				t.Errorf("border-box = %vx%v, want %vx%v", target.Width, target.Height, tc.width, tc.height)
			}
		})
	}
}
