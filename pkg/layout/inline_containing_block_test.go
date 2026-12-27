package layout

import "testing"

// absLeft and absRight open a relative inline box, with an absolute one at the
// left or right side of its containing block.
const (
	absLeft  = `<span style="position:relative"><b class=q style="position:absolute;left:0;top:0;width:3px;height:5px"></b>`
	absRight = `<span style="position:relative"><b class=q style="position:absolute;right:0;top:0;width:3px;height:5px"></b>`
)

// TestInlineContainingBlockLeavesOutEmptyPiece checks that a piece without a
// width counts for nothing in the containing block of an absolute box, beside
// one with a width, and that of pieces without one the first counts
// (PhysicalRect::Unite, core/layout/geometry/physical_rect.cc:59-68 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The bidi reordering takes the empty
// span to the other end of the line, away from the rest of the relative one. The
// wants are Chrome 159's. TestRubyLineReadInTextOrder has the first two on a
// ruby base.
func TestInlineContainingBlockLeavesOutEmptyPiece(t *testing.T) {
	const rtl = "direction:rtl;" + rubyAlignStart
	onRuby := func(base string) string { return `<ruby>` + base + `<rt>Y</rt></ruby>` }
	checkLinePositions(t, []linePositionCase{
		// The empty piece comes last on the line, and first.
		{"300px", "", absRight + `X<span></span></span>אבגד`, "300x10 |0:@0Xדגבא [7,0,3,5]"},
		{"300px", rtl, absLeft + `אב<span></span></span>XY`, "300x10 |0:@269XYבא [289,0,3,5]"},
		// Empty pieces only.
		{"300px", "", absRight + `<span></span><span></span></span>אבX`, "300x10 |0:@0באX [-3,0,3,5]"},
		{"300px", "", `X` + absRight + `<span></span></span>אב`, "300x10 |0:@0Xבא [7,0,3,5]"},
		{"300px", rtl, `אב` + absRight + `<span></span></span>XY`, "300x10 |0:@269XYבא [266,0,3,5]"},
		{"300px", rubyAlignStart, onRuby(absRight + `<span></span><span></span></span>אבX`), "300x15 |0:@0Y |5:@0באX [-3,5,3,5]"},
		{"300px", rubyAlignStart, onRuby(`X` + absRight + `<span></span></span>אב`), "300x15 |0:@0Y |5:@0Xבא [7,5,3,5]"},
		{"300px", rtl, onRuby(`אב` + absRight + `<span></span></span>XY`), "300x15 |0:@295Y |5:@269XYבא [266,5,3,5]"},
	})
}
