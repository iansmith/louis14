package layout

import "testing"

// LOU-844. A flex item's min/max main lengths resolve against the
// container's content box, child_percentage_size_ (BuildSpaceForFlexBasis,
// flex/flex_layout_algorithm.cc:685-697; BuildSpaceForLayout :720, :802 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose block size is the
// container's definite block size.
func TestFlexItemPercentMaxMainSize(t *testing.T) {
	tests := []struct {
		name   string
		html   string
		width  float64 // the item's border-box width; 0 = not checked
		height float64 // the item's border-box height
	}{
		{
			name:   "column item max-height 100% of a 100px container",
			html:   `<div style="display:flex;flex-direction:column;width:100px;height:100px"><div id="t" style="max-height:100%"><div style="height:200px"></div></div></div>`,
			height: 100,
		},
		{
			// Short content: the max length must not clamp it (nor
			// collapse it).
			name:   "column item max-height 100%, short content",
			html:   `<div style="display:flex;flex-direction:column;width:100px;height:100px"><div id="t" style="max-height:100%"><div style="height:20px"></div></div></div>`,
			height: 20,
		},
		{
			name:   "column item min-height 50%, short content",
			html:   `<div style="display:flex;flex-direction:column;width:100px;height:100px"><div id="t" style="min-height:50%"><div style="height:20px"></div></div></div>`,
			height: 50,
		},
		{
			name:   "column item max-height 50%",
			html:   `<div style="display:flex;flex-direction:column;width:100px;height:100px"><div id="t" style="max-height:50%"><div style="height:200px"></div></div></div>`,
			height: 50,
		},
		{
			// intrinsic-percent-replaced-017 (canvas for the img)
			name:   "centered column item max-height 100% holding a max-height 100% canvas",
			html:   `<div style="display:flex;flex-direction:column;width:100px;height:100px;align-items:center"><div id="t" style="max-height:100%"><canvas width="200" height="200" style="max-height:100%"></canvas></div></div>`,
			width:  100,
			height: 100,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := findBoxByID(layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0">`+tc.html), "t")
			if b == nil {
				t.Fatal("no #t box")
			}
			if b.Height != tc.height {
				t.Errorf("item height = %v, want %v", b.Height, tc.height)
			}
			if tc.width != 0 && b.Width != tc.width {
				t.Errorf("item width = %v, want %v", b.Width, tc.width)
			}
		})
	}
}

// A column item's descendants resolve their percentages against the item's
// flexed (fixed) block size, not the container's: the item's own
// percentage size is childPercentageSize, but its children see its fixed
// block size (CalculateChildPercentageSize over the item's
// ChildAvailableSize, length_utils.cc:1810-1828 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlexColumnItemChildPercentHeight(t *testing.T) {
	for _, container := range []string{"height:200px", "height:auto"} {
		t.Run(container, func(t *testing.T) {
			src := `<!DOCTYPE html><body style="margin:0"><div style="display:flex;flex-direction:column;width:100px;` + container + `"><div style="flex:0 0 80px"><div id="t" style="height:50%"></div></div></div>`
			b := findBoxByID(layoutRootTestHTML(t, src), "t")
			if b == nil {
				t.Fatal("no #t box")
			}
			if b.Height != 40 {
				t.Errorf("child height = %v, want 40 (50%% of the item's flexed 80px)", b.Height)
			}
		})
	}
}

// A stretched item's min/max cross lengths resolve against the container's
// childPercentageSize, not the container's own percentage size: here the
// inner row flex container is a column item whose block size the outer
// column imposes (100px, while the outer content box is 444px tall), and its
// canvas's min-height:100% must be 100px (css-flexbox
// flex-minimum-width-flex-items-015; BuildSpaceForLayout,
// flex/flex_layout_algorithm.cc:720, :802 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlexStretchedItemMinCrossPercent(t *testing.T) {
	src := `<!DOCTYPE html><body style="margin:0"><div style="display:flex;flex-direction:column;width:100px;height:444px"><div style="flex-basis:100px;display:flex;min-height:0"><canvas id="t" width="200" height="200" style="min-height:100%"></canvas></div></div>`
	b := findBoxByID(layoutRootTestHTML(t, src), "t")
	if b == nil {
		t.Fatal("no #t box")
	}
	if b.Width != 100 || b.Height != 100 {
		t.Errorf("canvas = %vx%v, want 100x100", b.Width, b.Height)
	}
}

// A flex item's min main length with a percentage in a math function resolves
// like any other length, in the same space as its max: Blink reads both in one
// ComputeMinMaxInlineSizes or ComputeMinMaxBlockSizes call with
// flex_basis_space (flex/flex_layout_algorithm.cc:1149-1157 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFlexItemPercentMathMinMainSize(t *testing.T) {
	runItemSizingCases(t, []itemSizingCase{
		// A row, alone and with other lengths.
		{container: "display:flex;width:200px", style: "min-width:calc(50% + 5px)", want: "0,0 105x10", wantContainer: "200x10"},
		{container: "display:flex;width:200px", style: "min-width:max(50%, 40px)", want: "0,0 100x10", wantContainer: "200x10"},
		{container: "display:flex;width:200px", style: "min-width:clamp(10px, 50%, 200px)", want: "0,0 100x10", wantContainer: "200x10"},
		{container: "display:flex;width:200px", style: "min-width:calc(50% + 5px);margin:0 10px", want: "10,0 105x10", wantContainer: "200x10"},
		{container: "display:flex;width:200px", style: "min-width:calc(50% + 5px);padding:3px 5px", want: "0,0 115x16", wantContainer: "200x16"},
		{container: "display:flex;width:200px", style: "min-width:calc(50% + 5px);box-sizing:border-box;padding:3px 5px", want: "0,0 105x16", wantContainer: "200x16"},
		{container: "display:flex;width:200px", style: "min-width:calc(50% + 5px);flex:0 0 20px", want: "0,0 105x10", wantContainer: "200x10"},
		// Min and max together; the min wins over a smaller max.
		{container: "display:flex;width:200px", style: "min-width:calc(100% - 20px);max-width:calc(50% + 5px)", want: "0,0 180x10", wantContainer: "200x10"},
		{container: "display:flex;width:200px", style: "min-width:calc(10% + 25px);max-width:calc(50% + 5px);width:180px", want: "0,0 105x10", wantContainer: "200x10"},
		{container: "display:flex;width:200px", style: "min-width:calc(10% + 25px);max-width:calc(50% + 5px);width:20px", want: "0,0 45x10", wantContainer: "200x10"},
		// Controls: a math function without a percentage, and a plain percentage.
		{container: "display:flex;width:200px", style: "min-width:calc(40px + 5px)", want: "0,0 45x10", wantContainer: "200x10"},
		{container: "display:flex;width:200px", style: "min-width:50%", want: "0,0 100x10", wantContainer: "200x10"},
		// An orthogonal item: the row is the item's block axis.
		{container: "display:flex;width:200px", style: "min-width:calc(50% + 5px);writing-mode:vertical-lr", want: "0,0 105x10", wantContainer: "200x10"},
		// The row of a vertical container.
		{container: "display:flex;width:200px;height:150px;writing-mode:vertical-rl", style: "min-height:calc(50% + 5px)", want: "0,0 200x80", wantContainer: "200x150"},
		// A column of definite height.
		{container: "display:flex;flex-direction:column;width:200px;height:100px", style: "min-height:calc(50% + 5px)", want: "0,0 200x55", wantContainer: "200x100"},
		{container: "display:flex;flex-direction:column;width:200px;height:100px", style: "min-height:calc(50% + 5px);max-height:calc(20% + 5px)", want: "0,0 200x55", wantContainer: "200x100"},
		{container: "display:flex;flex-direction:column;width:200px;height:100px", style: "min-height:calc(40px + 5px)", want: "0,0 200x45", wantContainer: "200x100"},
		{container: "display:flex;flex-direction:column;width:200px;height:100px", style: "min-height:calc(50% + 5px);writing-mode:vertical-lr", want: "0,0 200x55", wantContainer: "200x100"},
		// A column of automatic height: a percentage resolves against 0.
		{container: "display:flex;flex-direction:column;width:200px", style: "min-height:calc(50% + 15px)", want: "0,0 200x15", wantContainer: "200x15"},
		{container: "display:flex;flex-direction:column;width:200px", style: "min-height:clamp(10px, 50%, 200px)", want: "0,0 200x10", wantContainer: "200x10"},
		// An orthogonal item there: a percentage resolves against the viewport's height. The last has none.
		{container: "display:flex;flex-direction:column;width:200px", style: "min-height:clamp(10px, 50%, 200px);writing-mode:vertical-lr", want: "0,0 200x200", wantContainer: "200x200"},
		{container: "display:flex;flex-direction:column;width:200px", style: "min-height:min(50%, 40px);writing-mode:vertical-lr", want: "0,0 200x40", wantContainer: "200x40"},
		{container: "display:flex;flex-direction:column;width:200px", style: "min-height:calc(40px + 5px);writing-mode:vertical-lr", want: "0,0 200x45", wantContainer: "200x45"},
	})
}
