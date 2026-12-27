package layout

import "testing"

const (
	// staticBox and fixedStaticBox are out-of-flow boxes at their static
	// position.
	staticBox      = `<div id=a style="position:absolute; width:10px; height:10px"></div>`
	fixedStaticBox = `<div id=a style="position:fixed; width:10px; height:10px"></div>`
	// cornerBox and fixedCornerBox are ones at the end corner of their
	// containing block.
	cornerBox      = `<div id=a style="position:absolute; right:0; bottom:0; width:10px; height:10px"></div>`
	fixedCornerBox = `<div id=a style="position:fixed; right:0; bottom:0; width:10px; height:10px"></div>`

	// spacer20 and spacer60 are 20px and 60px of block size in every writing mode.
	spacer20 = `<div style="block-size:20px"></div>`
	spacer60 = `<div style="block-size:60px"></div>`
	// inline30 is an atomic inline of 30x20px.
	inline30 = `<span style="display:inline-block; width:30px; height:20px"></span>`

	// offsetStyle moves a box by 7px and 9px.
	offsetStyle = `position:relative; left:7px; top:9px`

	// twoColumns opens a multicol with columns 100px wide and high.
	twoColumns = `<div style="` + oofProbeMulticol + `width:200px; height:100px">`
)

// floatPageCase is a page and the page rects of its boxes in Chrome 159.
type floatPageCase struct {
	name, src string
	want      map[string][]fragRect
}

func checkFloatPages(t *testing.T, cases []floatPageCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectFragmentsFrom(t, c.src, c.want, "Chrome 159")
		})
	}
}

// floatDiv is a 50x40px float #f, on the left unless style says otherwise.
func floatDiv(style, inner string) string {
	return `<div id=f style="float:left; width:50px; height:40px; ` + style + `">` + inner + `</div>`
}

// spanAround is a span with inner between two atomic inlines.
func spanAround(style, inner string) string {
	return `<span style="` + style + `">` + inline30 + inner + inline30 + `</span>`
}

// A float in a block flow passes its out-of-flow descendants on to its
// parent (BlockLayoutAlgorithm::HandleFloat's AddResult,
// block_layout_algorithm.cc:1821 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFloatOutOfFlowDescendants_InBlockFlow(t *testing.T) {
	checkFloatPages(t, []floatPageCase{
		{"static position", spacer20 + floatDiv("margin:5px; border:2px solid; padding:3px", spacer20+staticBox),
			map[string][]fragRect{"f": {{5, 25, 60, 50}}, "a": {{10, 50, 10, 10}}}},
		{"right float", spacer20 + floatDiv("float:right", spacer20+staticBox),
			map[string][]fragRect{"f": {{750, 20, 50, 40}}, "a": {{750, 40, 10, 10}}}},
		{"nested floats", `<div style="float:left; width:100px; margin:3px">` + spacer20 + floatDiv("margin:4px", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{7, 27, 50, 40}}, "a": {{7, 47, 10, 10}}}},
		{"relative ancestor", `<div style="position:relative; width:200px; height:100px">` + spacer20 + floatDiv("", cornerBox) + `</div>`,
			map[string][]fragRect{"f": {{0, 20, 50, 40}}, "a": {{190, 90, 10, 10}}}},
		{"static position in an offset ancestor", `<div style="` + offsetStyle + `; width:200px; height:100px">` + spacer20 + floatDiv("", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{7, 29, 50, 40}}, "a": {{7, 49, 10, 10}}}},
	})
}

// So does a float in a line, once, with the line that is kept.
func TestFloatOutOfFlowDescendants_InLine(t *testing.T) {
	checkFloatPages(t, []floatPageCase{
		{"first line", inline30 + floatDiv("margin:5px", spacer20+staticBox) + inline30,
			map[string][]fragRect{"f": {{5, 5, 50, 40}}, "a": {{5, 25, 10, 10}}}},
		{"right float", inline30 + floatDiv("float:right", spacer20+staticBox) + inline30,
			map[string][]fragRect{"f": {{750, 0, 50, 40}}, "a": {{750, 20, 10, 10}}}},
		{"second line", `<div style="width:100px">` + inline30 + inline30 + inline30 + inline30 + floatDiv("", spacer20+staticBox) + inline30 + `</div>`,
			map[string][]fragRect{"f": {{0, 20, 50, 40}}, "a": {{0, 40, 10, 10}}}},
		{"below its line", `<div style="width:70px">` + inline30 + floatDiv("", spacer20+staticBox) + inline30 + inline30 + `</div>`,
			map[string][]fragRect{"f": {{0, 20, 50, 40}}, "a": {{0, 40, 10, 10}}}},
		{"relative ancestor", `<div style="position:relative; width:200px; height:100px">` + inline30 + floatDiv("", cornerBox) + `</div>`,
			map[string][]fragRect{"f": {{0, 0, 50, 40}}, "a": {{190, 90, 10, 10}}}},
		{"line laid out twice", `<div style="width:100px"><div style="float:left; width:80px; height:10px"></div>` + inline30 + floatDiv("", staticBox) + inline30 + inline30 + `</div>`,
			map[string][]fragRect{"f": {{0, 10, 50, 40}}, "a": {{0, 10, 10, 10}}}},
	})
}

// A relative float moves the static position of the fixed box it passes on
// (BoxFragmentBuilder::AddChild, box_fragment_builder.cc:255-267, :372-375 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). "contains the box" is a guard:
// the float itself lays that box out.
func TestFloatOutOfFlowDescendants_RelativeFloat(t *testing.T) {
	checkFloatPages(t, []floatPageCase{
		{"in a block flow", spacer20 + floatDiv(offsetStyle, spacer20+fixedStaticBox),
			map[string][]fragRect{"f": {{7, 29, 50, 40}}, "a": {{7, 49, 10, 10}}}},
		{"in a line", inline30 + floatDiv(offsetStyle, spacer20+fixedStaticBox),
			map[string][]fragRect{"f": {{7, 9, 50, 40}}, "a": {{7, 29, 10, 10}}}},
		{"percentage offsets", `<div style="width:200px; height:100px">` + spacer20 + floatDiv("float:right; position:relative; right:10%; bottom:10%", spacer20+fixedStaticBox) + `</div>`,
			map[string][]fragRect{"f": {{130, 10, 50, 40}}, "a": {{130, 30, 10, 10}}}},
		{"right-to-left", `<div style="direction:rtl; width:200px">` + spacer20 + floatDiv(offsetStyle, spacer20+fixedStaticBox) + `</div>`,
			map[string][]fragRect{"f": {{7, 29, 50, 40}}, "a": {{47, 49, 10, 10}}}},
		{"contains the box", spacer20 + floatDiv(offsetStyle, spacer20+staticBox),
			map[string][]fragRect{"f": {{7, 29, 50, 40}}, "a": {{7, 49, 10, 10}}}},
	})
}

// The static position is converted from the float's writing direction to its
// parent's.
func TestFloatOutOfFlowDescendants_WritingDirections(t *testing.T) {
	checkFloatPages(t, []floatPageCase{
		{"vertical-rl float in horizontal-tb", `<div style="width:200px">` + spacer20 + floatDiv("writing-mode:vertical-rl; padding:1px 2px 3px 4px", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{0, 20, 56, 44}}, "a": {{24, 21, 10, 10}}}},
		{"vertical-rl float in a horizontal-tb line", `<div style="width:200px">` + inline30 + floatDiv("writing-mode:vertical-rl", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{0, 0, 50, 40}}, "a": {{20, 0, 10, 10}}}},
		{"horizontal-tb float in vertical-rl", `<div style="writing-mode:vertical-rl; width:200px; height:150px">` + spacer20 + floatDiv("writing-mode:horizontal-tb", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{130, 0, 50, 40}}, "a": {{130, 20, 10, 10}}}},
		{"relative horizontal-tb float in vertical-rl", `<div style="writing-mode:vertical-rl; width:200px; height:150px">` + spacer20 + floatDiv("writing-mode:horizontal-tb; "+offsetStyle, spacer20+fixedStaticBox) + `</div>`,
			map[string][]fragRect{"f": {{137, 9, 50, 40}}, "a": {{137, 29, 10, 10}}}},
		{"vertical-rl", `<div style="writing-mode:vertical-rl; width:200px; height:150px">` + spacer20 + floatDiv("", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{130, 0, 50, 40}}, "a": {{150, 0, 10, 10}}}},
		{"vertical-rl line", `<div style="writing-mode:vertical-rl; width:200px; height:150px">` + inline30 + floatDiv("", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{150, 0, 50, 40}}, "a": {{170, 0, 10, 10}}}},
		{"vertical-lr", `<div style="writing-mode:vertical-lr; width:200px; height:150px">` + spacer20 + floatDiv("", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{20, 0, 50, 40}}, "a": {{40, 0, 10, 10}}}},
		{"right-to-left float in left-to-right", `<div style="width:200px">` + spacer20 + floatDiv("direction:rtl", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{0, 20, 50, 40}}, "a": {{40, 40, 10, 10}}}},
		{"left-to-right float in right-to-left", `<div style="direction:rtl; width:200px">` + spacer20 + floatDiv("direction:ltr", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{0, 20, 50, 40}}, "a": {{0, 40, 10, 10}}}},
		{"right-to-left line", `<div style="direction:rtl; width:200px">` + inline30 + floatDiv("", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{0, 0, 50, 40}}, "a": {{40, 20, 10, 10}}}},
	})
}

// In a multicol the box is passed on once, by the fragment of the float that
// holds its static position, and the float keeps one fragment per column.
func TestFloatOutOfFlowDescendants_InMulticol(t *testing.T) {
	checkFloatPages(t, []floatPageCase{
		{"first column", twoColumns + `<div style="height:30px"></div>` + floatDiv("", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{0, 30, 50, 40}}, "a": {{0, 50, 10, 10}}}},
		{"float pushed to the second column", twoColumns + `<div style="height:80px"></div>` + floatDiv("break-inside:avoid", spacer20+staticBox) + `</div>`,
			map[string][]fragRect{"f": {{100, 0, 50, 40}}, "a": {{100, 20, 10, 10}}}},
		{"line pushed to the second column", twoColumns + `<div style="height:90px"></div><div>` + inline30 + floatDiv("", spacer20+staticBox) + `</div></div>`,
			map[string][]fragRect{"f": {{100, 0, 50, 40}}, "a": {{100, 20, 10, 10}}}},
		{"box after the break", twoColumns + spacer60 + `<div id=f style="float:left; width:50px">` + spacer60 + staticBox + `</div></div>`,
			map[string][]fragRect{"f": {{0, 60, 50, 40}, {100, 0, 50, 20}}, "a": {{100, 20, 10, 10}}}},
		{"box before the break", twoColumns + spacer60 + `<div id=f style="float:left; width:50px">` + staticBox + `<div style="height:80px"></div></div></div>`,
			map[string][]fragRect{"f": {{0, 60, 50, 40}, {100, 0, 50, 40}}, "a": {{0, 60, 10, 10}}}},
		{"float in a line, box after the break", twoColumns + spacer60 + `<div>` + inline30 + `<div id=f style="float:left; width:50px">` + spacer60 + staticBox + `</div></div></div>`,
			map[string][]fragRect{"f": {{0, 60, 50, 40}, {100, 0, 50, 20}}, "a": {{100, 20, 10, 10}}}},
		{"relative multicol, box after the break", `<div style="position:relative; ` + oofProbeMulticol + `width:200px; height:100px">` + spacer60 + `<div id=f style="float:left; width:50px">` + spacer60 + staticBox + `</div></div>`,
			map[string][]fragRect{"f": {{0, 60, 50, 40}, {100, 0, 50, 20}}, "a": {{100, 20, 10, 10}}}},
		{"relative float", twoColumns + `<div style="height:30px"></div>` + floatDiv(offsetStyle, spacer20+fixedStaticBox) + `</div>`,
			map[string][]fragRect{"f": {{7, 39, 50, 40}}, "a": {{7, 59, 10, 10}}}},
	})
}

// Boxes whose containing block is itself broken go on to the
// fragmentation context root through the float
// (FragmentBuilder::PropagateOOFPositionedInfo, fragment_builder.cc:746-923 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFloatOutOfFlowDescendants_FragmentedContainingBlock(t *testing.T) {
	checkFloatPages(t, []floatPageCase{
		{"containing block around the float", twoColumns + `<div id=r style="position:relative">` + spacer60 + `<div id=f style="float:left; width:50px">` + spacer60 + cornerBox + `</div>` + spacer60 + `</div></div>`,
			map[string][]fragRect{"r": {{0, 0, 100, 100}, {100, 0, 100, 20}}, "f": {{0, 60, 50, 40}, {100, 0, 50, 20}}, "a": {{190, 10, 10, 10}}}},
		{"containing block in the float", twoColumns + spacer60 + `<div id=f style="float:left; width:50px"><div id=r style="position:relative; left:3px; top:4px">` + spacer60 + cornerBox + `</div></div></div>`,
			map[string][]fragRect{"r": {{3, 64, 50, 40}, {103, 4, 50, 20}}, "f": {{0, 60, 50, 40}, {100, 0, 50, 20}}, "a": {{143, 14, 10, 10}}}},
		{"containing block in a relative float", twoColumns + spacer60 + `<div id=f style="float:left; width:50px; position:relative; left:5px; top:6px"><div id=r style="position:relative; left:3px; top:4px">` + spacer60 + cornerBox + `</div></div></div>`,
			map[string][]fragRect{"r": {{8, 70, 50, 40}, {108, 10, 50, 20}}, "f": {{5, 66, 50, 40}, {105, 6, 50, 20}}, "a": {{148, 20, 10, 10}}}},
		{"containing block in a float in a line", twoColumns + spacer60 + `<div>` + inline30 + `<div id=f style="float:left; width:50px"><div id=r style="position:relative">` + spacer60 + cornerBox + `</div></div></div></div>`,
			map[string][]fragRect{"r": {{0, 60, 50, 40}, {100, 0, 50, 20}}, "f": {{0, 60, 50, 40}, {100, 0, 50, 20}}, "a": {{140, 10, 10, 10}}}},
		{"relative float", twoColumns + spacer60 + `<div id=f style="float:left; width:50px; position:relative">` + spacer60 + cornerBox + `</div></div>`,
			map[string][]fragRect{"f": {{0, 60, 50, 40}, {100, 0, 50, 20}}, "a": {{140, 10, 10, 10}}}},
		{"containing block in a float that is a multicol", twoColumns + `<div style="height:30px"></div><div id=f style="float:left; width:80px; height:50px; columns:2; column-gap:0; column-fill:auto"><div id=r style="position:relative">` + spacer60 + cornerBox + `</div></div></div>`,
			map[string][]fragRect{"r": {{0, 30, 40, 50}, {40, 30, 40, 10}}, "f": {{0, 30, 80, 50}}, "a": {{70, 30, 10, 10}}}},
	})
}

// The relative offsets of the inline boxes around a float move it and its
// out-of-flow descendants, once each, but not its exclusion ("content beside
// the float"), and the innermost of them that contains such a descendant is
// its containing block (InlineLayoutStateStack::ApplyRelativePositioning and
// BoxData::CreateBoxFragment, inline/inline_box_state.cc:940-984, :1066-1091 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A block-in-inline moves alike.
func TestFloatOutOfFlowDescendants_InInlineBoxes(t *testing.T) {
	checkFloatPages(t, []floatPageCase{
		{"box in the span", spacer20 + `<div>` + inline30 + spanAround(offsetStyle, floatDiv("", cornerBox)) + `</div>`,
			map[string][]fragRect{"f": {{7, 29, 50, 40}}, "a": {{137, 39, 10, 10}}}},
		{"static position", spacer20 + `<div>` + inline30 + spanAround(offsetStyle, floatDiv("", spacer20+staticBox)) + `</div>`,
			map[string][]fragRect{"f": {{7, 29, 50, 40}}, "a": {{7, 49, 10, 10}}}},
		{"static position in an offset block", spacer20 + `<div style="position:relative; left:3px; top:4px; width:200px; height:100px">` + inline30 + spanAround(offsetStyle, floatDiv("", spacer20+staticBox)) + `</div>`,
			map[string][]fragRect{"f": {{10, 33, 50, 40}}, "a": {{10, 53, 10, 10}}}},
		{"percentage offsets", spacer20 + `<div style="width:200px; height:100px">` + inline30 + spanAround("position:relative; left:10%; top:10%", floatDiv("", spacer20+staticBox)) + `</div>`,
			map[string][]fragRect{"f": {{20, 30, 50, 40}}, "a": {{20, 50, 10, 10}}}},
		{"fixed box in a filtered span", spacer20 + `<div>` + inline30 + spanAround("filter:blur(0)", floatDiv("", fixedCornerBox)) + `</div>`,
			map[string][]fragRect{"f": {{0, 20, 50, 40}}, "a": {{130, 30, 10, 10}}}},
		{"nested spans, box in the inner", spacer20 + `<div>` + inline30 + `<span style="` + offsetStyle + `">` + inline30 + spanAround("position:relative; left:10px", floatDiv("", cornerBox)) + `</span></div>`,
			map[string][]fragRect{"f": {{17, 29, 50, 40}}, "a": {{177, 39, 10, 10}}}},
		{"nested spans, box in the outer", spacer20 + `<div>` + inline30 + `<span style="filter:blur(0); position:relative; top:5px">` + inline30 + spanAround(offsetStyle, floatDiv("", fixedCornerBox)) + `</span></div>`,
			map[string][]fragRect{"f": {{7, 34, 50, 40}}, "a": {{160, 35, 10, 10}}}},
		{"nested spans, static position", spacer20 + `<div>` + inline30 + `<span style="` + offsetStyle + `">` + inline30 + spanAround("position:relative; left:10px", floatDiv("", spacer20+fixedStaticBox)) + `</span></div>`,
			map[string][]fragRect{"f": {{17, 29, 50, 40}}, "a": {{17, 49, 10, 10}}}},
		{"relative float, box in the span", spacer20 + `<div>` + inline30 + spanAround("filter:blur(0); "+offsetStyle, floatDiv("position:relative; left:1px; top:2px", fixedCornerBox)) + `</div>`,
			map[string][]fragRect{"f": {{8, 31, 50, 40}}, "a": {{137, 39, 10, 10}}}},
		{"relative float, box in a block outside", spacer20 + `<div style="transform:translate(0); width:200px; height:100px">` + inline30 + spanAround(offsetStyle, floatDiv("position:relative; left:1px; top:2px", fixedCornerBox)) + `</div>`,
			map[string][]fragRect{"f": {{8, 31, 50, 40}}, "a": {{190, 110, 10, 10}}}},
		{"relative float, static position", spacer20 + `<div>` + inline30 + spanAround(offsetStyle, floatDiv("position:relative; left:1px; top:2px", spacer20+fixedStaticBox)) + `</div>`,
			map[string][]fragRect{"f": {{8, 31, 50, 40}}, "a": {{8, 51, 10, 10}}}},
		{"content beside the float", `<div style="width:100px"><span style="` + offsetStyle + `">` + floatDiv("", staticBox) + `</span><span id=g style="display:inline-block; width:30px; height:20px"></span></div>`,
			map[string][]fragRect{"f": {{7, 9, 50, 40}}, "g": {{50, 0, 30, 20}}, "a": {{7, 9, 10, 10}}}},
		{"right-to-left", spacer20 + `<div style="direction:rtl; width:300px">` + inline30 + spanAround(offsetStyle, floatDiv("", spacer20+staticBox)) + `</div>`,
			map[string][]fragRect{"f": {{7, 29, 50, 40}}, "a": {{47, 49, 10, 10}}}},
		{"right-to-left, right float in the span", spacer20 + `<div style="direction:rtl; width:300px">` + inline30 + spanAround(offsetStyle, floatDiv("float:right", cornerBox)) + `</div>`,
			map[string][]fragRect{"f": {{257, 29, 50, 40}}, "a": {{217, 39, 10, 10}}}},
		{"right-to-left, block-in-inline", spacer20 + `<div style="direction:rtl; width:300px"><span style="` + offsetStyle + `"><div id=f style="width:50px; height:40px">` + spacer20 + fixedStaticBox + `</div></span></div>`,
			map[string][]fragRect{"f": {{257, 29, 50, 40}}, "a": {{297, 49, 10, 10}}}},
		{"vertical-rl", `<div style="writing-mode:vertical-rl; width:300px; height:300px">` + inline30 + spanAround(offsetStyle, floatDiv("", spacer20+staticBox)) + `</div>`,
			map[string][]fragRect{"f": {{257, 9, 50, 40}}, "a": {{277, 9, 10, 10}}}},
		{"vertical-lr", `<div style="writing-mode:vertical-lr; width:300px; height:300px">` + inline30 + spanAround(offsetStyle, floatDiv("", "")) + `</div>`,
			map[string][]fragRect{"f": {{7, 9, 50, 40}}}},
		{"broken float, box after the break", twoColumns + spacer60 + `<div>` + inline30 + spanAround(offsetStyle, `<div id=f style="float:left; width:50px">`+spacer60+staticBox+`</div>`) + `</div></div>`,
			map[string][]fragRect{"f": {{7, 89, 50, 20}, {107, 9, 50, 40}}, "a": {{107, 49, 10, 10}}}},
		{"broken float, box in the span", twoColumns + spacer60 + `<div>` + inline30 + spanAround(offsetStyle, `<div id=f style="float:left; width:50px">`+cornerBox+spacer60+`</div>`) + `</div></div>`,
			map[string][]fragRect{"f": {{7, 89, 50, 20}, {107, 9, 50, 40}}, "a": {{87, 79, 10, 10}}}},
		{"broken float, containing block in it", twoColumns + spacer60 + `<div>` + inline30 + spanAround(offsetStyle, `<div id=f style="float:left; width:50px"><div id=r style="position:relative">`+spacer60+cornerBox+`</div></div>`) + `</div></div>`,
			map[string][]fragRect{"r": {{7, 89, 50, 20}, {107, 9, 50, 40}}, "f": {{7, 89, 50, 20}, {107, 9, 50, 40}}, "a": {{147, 39, 10, 10}}}},
		{"float pushed to the second column", twoColumns + `<div style="height:80px"></div><div>` + inline30 + `<span style="` + offsetStyle + `">` + inline30 + floatDiv("break-inside:avoid", spacer20+staticBox) + `</span></div></div>`,
			map[string][]fragRect{"f": {{107, 9, 50, 40}}, "a": {{107, 29, 10, 10}}}},
	})
}
