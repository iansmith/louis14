package layout

import "testing"

// An inline-level out-of-flow child of a block has its static position on a
// zero-width line there: past the floats, moved by the block's text-align
// (text-align-last does not count), and then by its text-indent, unless that is
// hanging. A block-level one stays at the content edge, as its justify-self is
// normal here (TestOOFStaticPositionAlignment has the others). Neither gives
// the block any height.
//
// Blink lays such a block out as one with block-level children
// (BlockNode::FirstChild, core/layout/block_node.cc:1167-1210 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and places the child in
// BlockLayoutAlgorithm::HandleOutOfFlowPositioned, with
// CalculateOutOfFlowStaticInlineLevelOffset
// (core/layout/block_layout_algorithm_utils.cc:121-162 @ the same).
func TestOutOfFlowStaticInlineOffset(t *testing.T) {
	const (
		inlineBox = `<span id=a style="position:absolute; width:10px; height:10px"></span>`
		block10   = `<div style="height:10px"></div>`
	)
	// check compares the rects of #a and of the 100px wide block #t it is in,
	// which has room for #a on both sides and its margins and floats to itself.
	check := func(name, style, inner string, wantA, wantT fragRect) {
		t.Run(name, func(t *testing.T) {
			expectFragmentsFrom(t, `<div style="display:flow-root"><div id=t style="margin-left:200px; width:100px; `+style+`">`+inner+`</div></div>`,
				map[string][]fragRect{"a": {wantA}, "t": {wantT}}, "Chrome 159")
		})
	}

	for _, c := range []struct {
		name, style, inner string
		wantX              float64
	}{
		{"indent", "text-indent:20px", inlineBox, 220},
		{"centered", "text-align:center", inlineBox, 250},
		{"block-level", "text-indent:20px; text-align:center", staticBox, 200},
		{"right and indent", "text-align:right; text-indent:20px", inlineBox, 320},
		{"negative indent", "text-indent:-20px", inlineBox, 180},
		{"percentage indent", "text-indent:10%", inlineBox, 210},
		{"hanging indent", "text-indent:20px hanging", inlineBox, 200},
		{"each-line indent", "text-indent:20px each-line", inlineBox, 220},
		{"text-align-last", "text-align-last:center", inlineBox, 200},
		{"rtl indent", "direction:rtl; text-indent:20px", inlineBox, 270},
		{"rtl left", "direction:rtl; text-align:left", inlineBox, 190},
		{"rtl end and indent", "direction:rtl; text-align:end; text-indent:20px", inlineBox, 170},
		{"rtl centered", "direction:rtl; text-align:center", inlineBox, 240},
		{"after a float", "text-indent:5px; text-align:center", leftFloat(30, 20) + inlineBox, 270},
		{"before a float", "text-indent:5px; text-align:center", inlineBox + leftFloat(30, 20), 255},
		{"rtl after a float", "direction:rtl; text-indent:5px; text-align:center", leftFloat(30, 20) + inlineBox, 250},
		{"floats leave no room", "text-align:center; text-indent:5px", leftFloat(120, 20) + inlineBox, 325},
		{"in display:contents", "text-indent:20px", `<div style="display:contents">` + inlineBox + `</div>`, 220},
	} {
		check(c.name, c.style, c.inner, fragRect{c.wantX, 0, 10, 10}, fragRect{200, 0, 100, 0})
	}

	check("before in-flow content", "text-indent:20px", inlineBox+block10,
		fragRect{220, 0, 10, 10}, fragRect{200, 0, 100, 10})
	check("after in-flow content", "text-indent:20px; text-align:center", block10+inlineBox,
		fragRect{270, 10, 10, 10}, fragRect{200, 0, 100, 10})
	check("vertical", "writing-mode:vertical-rl; height:100px; text-indent:20px", inlineBox,
		fragRect{290, 20, 10, 10}, fragRect{200, 0, 100, 100})
}
