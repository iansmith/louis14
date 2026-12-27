package layout

import "testing"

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
		block      = `<div style="height:10px"></div>`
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
		{"cleared by a line break", block + float + float + clearBreak, 200},
		{"three floats", block + float + float + float + clearBreak, 300},
		{"beside an inline-block", block + float + float + inline30, 230},
		{"beside an empty inline box", block + float + float + `<span></span>`, 200},
		{"floats on both sides", block + float + right + inline30, 190},
		{"only the first line is beside the floats", block + float + float + clearBreak + inline30, 200},
		// A float starts a new line of floats where it clears one of the same
		// anonymous block, which the first float here is not in.
		{"float that clears the one before the run", block + float + clearFloat + inline30, 230},
		// The floats before the anonymous block count only on a line that has
		// a float itself (FloatsMaxSize::ComputeMaxSizeForLine,
		// core/layout/inline/inline_node.cc:2011-2046 @ the same).
		{"no float in the anonymous block", block + float + outOfFlow + inline30, 100},
		{"out-of-flow box between the floats", block + float + outOfFlow + float + inline30, 230},
		{"first float is outside", block + outside + float + inline30, 130},
		{"second float is outside", block + float + outside + inline30, 130},
		{"a block ends the line of the floats", block + float + float + block + float + inline30, 200},
		{"floats start the parent", float + float + inline30 + block, 230},
	} {
		t.Run(c.name, func(t *testing.T) {
			rects := oofPageRects(t, gridPage(`<div style="width:500px"><div id=t style="float:left">`+c.inner+`</div></div>`))
			if got := rects["t"][0].w; got != c.wantWidth {
				t.Errorf("width %v, want %v (Chrome 159)", got, c.wantWidth)
			}
		})
	}
}
