package layout

import "testing"

const block10High = `<div style="height:10px"></div>`

// checkContentWidth checks the width that a box with the given style and
// content gets in a 500px wide block against that of Chrome 159.
func checkContentWidth(t *testing.T, name, style, inner string, want float64) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		t.Helper()
		rects := oofPageRects(t, gridPage(`<div style="width:500px"><div id=t style="`+style+`">`+inner+`</div></div>`))
		if got := rects["t"][0].w; got != want {
			t.Errorf("width %v, want %v (Chrome 159)", got, want)
		}
	})
}

// The floats before the anonymous block of a run of inline-level children are
// on one line with the floats in it, so they count towards its max-content
// size (MinMaxSizesInput::float_left_inline_size and float_right_inline_size,
// core/layout/layout_input_node.h:33-55, which
// BlockLayoutAlgorithm::ComputeMinMaxSizes passes to an anonymous block,
// core/layout/block_layout_algorithm.cc:436-441 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Of two floats between a block and
// a run, the first is such a one, and the second is in the anonymous block
// (TestAnonymousBlock_OutOfFlowBoxesAndFloatsBeforeTheRun).
func TestMinMaxSizes_FloatsBeforeAnAnonymousBlock(t *testing.T) {
	const (
		clearFloat = `<div style="float:left; clear:left; width:100px; height:10px"></div>`
		outside    = `<div style="float:left; width:100px; height:10px; margin-right:-150px"></div>`
		outOfFlow  = `<span style="position:absolute"></span>`
		clearBreak = `<br style="clear:both">`
	)
	float, right := leftFloat(100, 10), rightFloat(60, 10)
	for _, c := range []struct {
		name, inner string
		wantWidth   float64
	}{
		{"cleared by a line break", block10High + float + float + clearBreak, 200},
		{"three floats", block10High + float + float + float + clearBreak, 300},
		{"beside an inline-block", block10High + float + float + inline30, 230},
		{"beside an empty inline box", block10High + float + float + `<span></span>`, 200},
		{"floats on both sides", block10High + float + right + inline30, 190},
		{"only the first line is beside the floats", block10High + float + float + clearBreak + inline30, 200},
		// A float starts a new line of floats where it clears one of the same
		// anonymous block, which the first float here is not in.
		{"float that clears the one before the run", block10High + float + clearFloat + inline30, 230},
		// The floats before the anonymous block count only on a line that has
		// a float itself (FloatsMaxSize::ComputeMaxSizeForLine,
		// core/layout/inline/inline_node.cc:2011-2046 @ the same).
		{"no float in the anonymous block", block10High + float + outOfFlow + inline30, 100},
		{"out-of-flow box between the floats", block10High + float + outOfFlow + float + inline30, 230},
		{"first float is outside", block10High + outside + float + inline30, 130},
		{"second float is outside", block10High + float + outside + inline30, 130},
		{"a block ends the line of the floats", block10High + float + float + block10High + float + inline30, 200},
		{"floats start the parent", float + float + inline30 + block10High, 230},
	} {
		checkContentWidth(t, c.name, "float:left", c.inner, c.wantWidth)
	}
}

// A line narrower than 0 takes nothing from the floats beside it: its width
// stops at 0 with its text-indent in it, not before (MaxSizeFromMinSize::
// ComputeFromMinSize adds the indent, and ForceLineBreak and Finish clamp the
// sum, core/layout/inline/inline_node.cc:2139, :2104, :2133 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestMinMaxSizes_LineNarrowerThanZeroBesideFloats(t *testing.T) {
	const outdent = `<span style="margin-left:-60px"></span>`
	float := leftFloat(100, 10)
	for _, c := range []struct {
		name, style, inner string
		wantWidth          float64
	}{
		{"negative indent, block after the line", "float:left; text-indent:-50px", float + float + inline30 + block10High, 200},
		{"negative indent, inline content only", "float:left; text-indent:-50px", float + float + inline30, 200},
		{"negative indent, rtl", "width:max-content; direction:rtl; text-indent:-50px", float + float + inline30 + block10High, 200},
		{"negative indent on the first line only", "float:left; text-indent:-50px", float + float + inline30 + "<br>" + float + inline30 + block10High, 200},
		{"negative indent that leaves some of the line", "float:left; text-indent:-20px", float + float + inline30 + block10High, 210},
		{"negative margin and positive indent, block after the line", "float:left; text-indent:20px", float + inline30 + outdent + block10High, 100},
		{"negative margin and positive indent, inline content only", "float:left; text-indent:20px", float + inline30 + outdent, 100},
		{"no float", "float:left; text-indent:20px", inline30 + outdent, 0},
		{"min-content", "width:min-content; text-indent:20px", inline30 + outdent + block10High, 0},
	} {
		checkContentWidth(t, c.name, c.style, c.inner, c.wantWidth)
	}
}
