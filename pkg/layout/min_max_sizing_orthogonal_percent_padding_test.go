package layout

import "testing"

// An orthogonal child's percentage padding resolves against 0 while its
// parent's intrinsic inline size is measured: the space it is laid out in
// has an indefinite percentage inline size (MinMaxConstraintSpaceBuilder::
// SetPercentageResolutionBlockSize sets {kIndefiniteSize, block_size} in the
// parent's writing mode, constraint_space_builder.h:743-745; ComputePadding
// clamps the indefinite base to 0, length_utils.cc:1527-1541 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). So a shrink-to-fit float with
// only such a child is 0 wide, and the child's padding, a percentage of that
// width, is 0 (css-writing-modes/percentage-padding-in-shrink-to-fit).
func TestOrthogonalChildPercentPaddingInShrinkToFit(t *testing.T) {
	for _, display := range []string{"flex", "block", "grid"} {
		t.Run(display, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><div id="f" style="float:left">`+
				`<div id="c" style="display:`+display+`;writing-mode:vertical-rl;padding:1000%"></div></div>`)
			f, c := findBoxByID(root, "f"), findBoxByID(root, "c")
			if f == nil || c == nil {
				t.Fatal("missing #f/#c")
			}
			if f.Width != 0 || f.Height != 0 || c.Width != 0 || c.Height != 0 {
				t.Errorf("float = %vx%v, child = %vx%v, want all 0", f.Width, f.Height, c.Width, c.Height)
			}
		})
	}
}

// With content, the float is as wide as the child measured without its
// percentage padding, and the child's padding is then that percentage of the
// float's width.
func TestOrthogonalChildPercentPaddingResolvesAgainstShrinkToFitWidth(t *testing.T) {
	root := layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0"><div id="f" style="float:left">`+
		`<div id="c" style="writing-mode:vertical-rl;padding:10%"><div style="width:50px;height:20px"></div></div></div>`)
	f, c := findBoxByID(root, "f"), findBoxByID(root, "c")
	if f == nil || c == nil {
		t.Fatal("missing #f/#c")
	}
	if f.Width != 50 || c.Padding.Left != 5 || c.Padding.Top != 5 {
		t.Errorf("float width = %v, child padding left/top = %v/%v, want 50, 5/5", f.Width, c.Padding.Left, c.Padding.Top)
	}
}
