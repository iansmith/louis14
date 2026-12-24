package layout

import "testing"

// emptyLineCase is a page body with inline boxes on an empty line: one that
// holds no in-flow content, only out-of-flow boxes, floats and collapsible
// spaces. want is what Chrome 159 measures.
type emptyLineCase struct {
	name, body string
	want       map[string][]fragRect
}

// relAbs is an inline that contains the absolutely positioned box in it.
const relAbs = `<span id="s" class="rel"><a id="a" style="top:0;left:0"></a></span>`

// coverAbs is an absolutely positioned box that covers its containing block.
const coverAbs = `<a id="a" style="inset:0;width:auto;height:auto"></a>`

func checkEmptyLineCases(t *testing.T, cases []emptyLineCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := oofPageRects(t, `<!DOCTYPE html><html><head><style>
				a { position: absolute; width: 20px; height: 10px }
				.rel { position: relative }
				.h30 { height: 30px }
				.ahem { font: 20px/20px Ahem }
			</style></head><body style="margin:0">`+tc.body+`</body></html>`)
			checkRectsFrom(t, got, tc.want, "Chrome 159")
		})
	}
}

// An inline box on an empty line gets its box fragment, zero high, where the
// line is: the line is laid out as any other
// (InlineLayoutAlgorithm::CreateLine, core/layout/inline/
// inline_layout_algorithm.cc:558-572 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :567-581 @
// feb46ee808abee961e9321277b70b55697d3f8ad), only its box fragments have no
// block size (InlineLayoutStateStack::AddBoxFragmentPlaceholder,
// inline/inline_box_state.cc:514 @ a9f50e52, :506 @ feb46ee8). So the inline
// is the containing block of its absolutely positioned descendants there
// too, instead of an ancestor of the block.
func TestEmptyLineInlineBoxFragments(t *testing.T) {
	checkEmptyLineCases(t, []emptyLineCase{
		{"after a block", `<div style="height:300px"></div>` + relAbs,
			map[string][]fragRect{"s": {{0, 300, 0, 0}}, "a": {{0, 300, 20, 10}}}},
		{"no out-of-flow child", `<div class="h30"></div><span id="s" class="rel"></span>`,
			map[string][]fragRect{"s": {{0, 30, 0, 0}}}},
		{"between blocks in an outer inline",
			`<span><div class="h30"></div>` + relAbs + `<div class="h30"></div></span>`,
			map[string][]fragRect{"s": {{0, 30, 0, 0}}, "a": {{0, 30, 20, 10}}}},
		{"after a line", `<div class="ahem">XX<br>` + relAbs + `</div>`,
			map[string][]fragRect{"s": {{0, 20, 0, 0}}, "a": {{0, 20, 20, 10}}}},
		{"spaces around the child", `<div class="h30"></div><span id="s" class="rel">  <a id="a" style="top:0;left:0"></a>  </span>`,
			map[string][]fragRect{"s": {{0, 30, 0, 0}}, "a": {{0, 30, 20, 10}}}},
		{"ruby without ruby-text", `<div class="h30"></div><ruby id="s" class="rel"><a id="a" style="top:0;left:0"></a></ruby>`,
			map[string][]fragRect{"s": {{0, 30, 0, 0}}, "a": {{0, 30, 20, 10}}}},
		{"insets resolve against the empty box",
			`<div class="h30"></div><div style="padding:5px;border:1px solid"><span id="s" class="rel">` + coverAbs + `</span></div>`,
			map[string][]fragRect{"s": {{6, 36, 0, 0}}, "a": {{6, 36, 0, 0}}}},
		{"filter contains fixed", `<div class="h30"></div><span id="s" style="filter:blur(1px)"><a id="a" style="position:fixed;top:0;left:0"></a></span>`,
			map[string][]fragRect{"s": {{0, 30, 0, 0}}, "a": {{0, 30, 20, 10}}}},

		// A paint layer alone gets the box fragment too: it contains no
		// descendant, but its layer paints them
		// (LayoutInline::ComputeInitialShouldCreateBoxFragment,
		// core/layout/layout_inline.cc:179-227 @ a9f50e52, :185 on @
		// feb46ee8).
		{"opacity", `<div class="h30"></div><span id="s" style="opacity:.5"><a id="a" style="top:0;left:0"></a></span>`,
			map[string][]fragRect{"s": {{0, 30, 0, 0}}, "a": {{0, 0, 20, 10}}}},
		{"will-change: opacity", `<div class="h30"></div><span id="s" style="will-change:opacity"><a id="a" style="top:0;left:0"></a></span>`,
			map[string][]fragRect{"s": {{0, 30, 0, 0}}, "a": {{0, 0, 20, 10}}}},
		{"outline", `<div class="h30"></div><span id="s" style="outline:5px solid"></span>`,
			map[string][]fragRect{"s": {{0, 30, 0, 0}}}},

		// Block-axis borders and padding do not give the box a size.
		{"block borders", `<div class="h30"></div><span id="s" class="rel" style="border:solid;border-width:5px 0;padding:3px 0"></span>`,
			map[string][]fragRect{"s": {{0, 30, 0, 0}}}},

		// The line box has the inline offset of any other line.
		{"text-indent", `<div style="text-indent:50px">` + relAbs + `</div>`,
			map[string][]fragRect{"s": {{50, 0, 0, 0}}, "a": {{50, 0, 20, 10}}}},
		{"text-align: center", `<div style="text-align:center">` + relAbs + `</div>`,
			map[string][]fragRect{"s": {{400, 0, 0, 0}}, "a": {{400, 0, 20, 10}}}},
		{"text-align: right", `<div style="text-align:right;width:200px"><span id="s" class="rel"><a id="a" style="top:0;right:0"></a></span></div>`,
			map[string][]fragRect{"s": {{200, 0, 0, 0}}, "a": {{180, 0, 20, 10}}}},
		{"rtl", `<div dir="rtl" style="width:200px;text-indent:20px"><span id="s" class="rel"><a id="a" style="top:0;right:0"></a></span></div>`,
			map[string][]fragRect{"s": {{180, 0, 0, 0}}, "a": {{160, 0, 20, 10}}}},
		{"beside a float", `<div style="float:left;width:50px;height:50px"></div>` + relAbs,
			map[string][]fragRect{"s": {{50, 0, 0, 0}}, "a": {{50, 0, 20, 10}}}},
		{"float inside, after the child", `<span id="s" class="rel"><a id="a" style="top:0;left:0"></a><div style="float:left;width:50px;height:50px"></div></span>`,
			map[string][]fragRect{"s": {{50, 0, 0, 0}}, "a": {{50, 0, 20, 10}}}},
		{"vertical-rl", `<div style="writing-mode:vertical-rl;width:300px;height:200px"><div style="width:100px"></div><span id="s" class="rel"><a id="a" style="top:0;right:0"></a></span></div>`,
			map[string][]fragRect{"s": {{200, 0, 0, 0}}, "a": {{180, 0, 20, 10}}}},

		// The box still moves by relative positioning and vertical-align
		// (InlineLayoutStateStack::ApplyRelativePositioning and
		// ApplyBaselineShift, core/layout/inline/inline_box_state.cc:952 and
		// :1165 @ feb46ee808abee961e9321277b70b55697d3f8ad; :940 and :1141 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"relative offsets", `<div class="h30"></div><span class="rel" style="top:7px;left:9px"><span id="s" class="rel" style="top:1px;left:2px"><a id="a" style="top:0;left:0"></a></span></span>`,
			map[string][]fragRect{"s": {{11, 38, 0, 0}}, "a": {{11, 38, 20, 10}}}},
		{"vertical-align length", `<div class="h30"></div><span style="vertical-align:10px">` + relAbs + `</span>`,
			map[string][]fragRect{"s": {{0, 20, 0, 0}}, "a": {{0, 20, 20, 10}}}},
		{"vertical-align: top", `<div class="h30"></div><span id="s" class="rel" style="vertical-align:top"><a id="a" style="top:0;left:0"></a></span>`,
			map[string][]fragRect{"s": {{0, 30, 0, 0}}, "a": {{0, 30, 20, 10}}}},

		// Margins collapse through the line, and it goes where they end.
		{"collapsed margins", `<div class="h30"></div><div style="margin-top:20px">` + relAbs + `<div style="margin-top:50px;height:1px"></div></div>`,
			map[string][]fragRect{"s": {{0, 80, 0, 0}}, "a": {{0, 80, 20, 10}}}},
		{"in a baseline-aligned table cell",
			`<div style="display:table-cell" class="ahem">` + relAbs + `</div><div style="display:table-cell;font:30px/30px Ahem">X</div>`,
			map[string][]fragRect{"s": {{0, 24, 0, 0}}, "a": {{0, 24, 20, 10}}}},
	})
}

// An empty line has no block size, no baseline and no part in the line
// count, whatever box fragments it holds (PhysicalLineBoxFragment::
// IsEmptyLineBox's readers: core/layout/fragment_builder.cc:490,
// block_layout_algorithm.cc:3253 and :3701 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and margins collapse through it.
func TestEmptyLineBoxTakesNoSpace(t *testing.T) {
	checkEmptyLineCases(t, []emptyLineCase{
		{"between blocks", `<div class="h30"></div>` + relAbs + `<div id="d" class="h30"></div>`,
			map[string][]fragRect{"d": {{0, 30, 800, 30}}}},
		{"block borders", `<div class="h30"></div><span class="rel" style="border:solid;border-width:5px 0"></span><div id="d" class="h30"></div>`,
			map[string][]fragRect{"d": {{0, 30, 800, 30}}}},
		{"after a line", `<div id="p" class="ahem"><b>XX</b><br>` + relAbs + `</div>`,
			map[string][]fragRect{"p": {{0, 0, 800, 20}}}},
		{"collapsing through the block", `<div class="h30"></div><div style="margin:20px 0">` + relAbs + `</div><div id="d" style="margin:30px 0;height:10px"></div>`,
			map[string][]fragRect{"d": {{0, 60, 800, 10}}}},
		{"collapsing with the block's first child", `<div class="h30"></div><div id="p" style="margin-top:20px">` + relAbs + `<div id="d" style="margin-top:50px;height:10px"></div></div>`,
			map[string][]fragRect{"p": {{0, 80, 800, 10}}, "d": {{0, 80, 800, 10}}}},
		{"inline-block baseline", `<div class="ahem">A<span id="i" style="display:inline-block"><b>X</b><br>` + relAbs + `</span></div>`,
			map[string][]fragRect{"i": {{20, 0, 20, 20}}}},
		{"inline-block without a baseline", `<div class="ahem">A<span id="i" style="display:inline-block;width:30px;height:30px">` + relAbs + `</span></div>`,
			map[string][]fragRect{"i": {{20, 0, 30, 30}}}},
		{"orphans and widows", `<div class="ahem" style="columns:2;column-gap:0;width:200px;orphans:2;widows:2">X<br><b id="b">X</b><br><b id="c">X</b><br>` + relAbs + `</div>`,
			map[string][]fragRect{"b": {{0, 20, 20, 20}}, "c": {{100, 0, 20, 20}}}},

		// Inline-axis padding makes the line a line with content.
		{"inline padding is content", `<div class="ahem"><span id="s" class="rel" style="padding-left:5px"><a id="a" style="top:0;left:0"></a></span></div><div id="d" class="h30"></div>`,
			map[string][]fragRect{"s": {{0, 0, 5, 20}}, "a": {{0, 0, 20, 10}}, "d": {{0, 20, 800, 30}}}},
	})
}

// The containing block an inline makes goes from its box on its first line to
// the one on its last non-empty line (GatherInlineContainerFragmentsFromItems,
// core/layout/inline/inline_containing_block_utils.cc:105 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :124 @
// feb46ee808abee961e9321277b70b55697d3f8ad): an empty line can start it but
// not extend it. The line of a block-in-inline does neither. The inline's box
// fragment there is opaque, and Chrome 159 skips it (:65-67 @ feb46ee8; at
// a9f50e52 it still counts).
func TestInlineContainingBlockAroundBlockInInline(t *testing.T) {
	block := func(height, inside string) string {
		return `<div style="height:` + height + `">` + inside + `</div>`
	}
	h40, h10 := block("40px", ""), block("10px", "")
	in := func(before, inside, after string) string {
		return `<div class="ahem" style="width:100px">` + before + `<span class="rel">` + inside + `</span>` + after + `</div>`
	}
	var cases []emptyLineCase
	for _, tc := range []struct {
		name, body string
		a          fragRect
	}{
		{"child, block, text", in("", coverAbs+h40+"XX", ""), fragRect{0, 0, 40, 60}},
		{"text, block, child", in("", "XX"+h40+coverAbs, ""), fragRect{0, 0, 40, 20}},
		{"text, block around the child", in("", "XX"+block("40px", coverAbs), ""), fragRect{0, 0, 40, 20}},
		{"text, child, block", in("", "XX"+coverAbs+h40, ""), fragRect{0, 0, 40, 20}},
		{"text, block, child, text after the inline", in("", "XX"+h40+coverAbs, "X"), fragRect{0, 0, 0, 80}},
		{"text, block, text, child", in("", "XX"+h40+"X"+coverAbs, ""), fragRect{0, 0, 20, 80}},
		{"block, child", in("", h40+coverAbs, ""), fragRect{0, 0, 0, 0}},
		{"child, block", in("", coverAbs+h40, ""), fragRect{0, 0, 0, 0}},
		{"block around the child", in("", block("40px", coverAbs), ""), fragRect{0, 0, 0, 0}},
		{"text before the inline, block around the child", in("X", block("40px", coverAbs), ""), fragRect{20, 0, 0, 20}},
		{"two blocks, child", in("", h40+h10+coverAbs, ""), fragRect{0, 0, 0, 0}},
		{"child in the second block", in("", h40+" "+block("10px", coverAbs), ""), fragRect{0, 0, 0, 0}},
		{"text, child in the second block", in("", "XX"+h40+block("10px", coverAbs), ""), fragRect{0, 0, 40, 20}},
		{"child after the inline", in("", "XX"+h40+" ", coverAbs), fragRect{0, 0, 800, 600}},
	} {
		cases = append(cases, emptyLineCase{tc.name, tc.body, map[string][]fragRect{"a": {tc.a}}})
	}
	checkEmptyLineCases(t, cases)
}

// A line with content is not an empty line, even when it is zero high
// (PhysicalLineBoxFragment::IsEmptyLineBox is LineInfo::IsEmptyLine, inline/
// inline_layout_algorithm.cc:1487-1492 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1500-1505 @
// feb46ee808abee961e9321277b70b55697d3f8ad): its <br> clears floats, a forced
// break goes before it, and it counts for orphans and widows.
func TestZeroHeightLineWithContentIsNotEmpty(t *testing.T) {
	const (
		tall  = `<i style="display:inline-block;width:20px;height:20px;vertical-align:top"></i>`
		float = `<div style="float:left;width:30px;height:50px"></div>`
	)
	columns := func(style, inside string) string {
		return `<div style="columns:2;column-gap:0;width:200px;height:50px;column-fill:auto"><div style="font:20px/0 Ahem;` + style + `">` + inside + `</div></div>`
	}
	checkEmptyLineCases(t, []emptyLineCase{
		{"br clears a float after text", `<div style="font:20px/0 Ahem">` + float + `X<br style="clear:both"><b id="b">X</b></div>`,
			map[string][]fragRect{"b": {{0, 40, 20, 20}}}},
		{"br alone clears a float", `<div style="font:20px/0 Ahem">` + float + `<br style="clear:both"><b id="b">X</b></div>`,
			map[string][]fragRect{"b": {{0, 40, 20, 20}}}},
		{"clearance after the last line", `<div style="font:20px/0 Ahem">` + float + `X<br style="clear:left"></div><div id="d" class="h30"></div>`,
			map[string][]fragRect{"d": {{0, 50, 800, 30}}}},
		{"forced break before the line", columns("", `<span><div style="height:10px;break-after:column"></div><b id="b">X</b></span>`),
			map[string][]fragRect{"b": {{100, -10, 20, 20}}}},
		{"counts as an orphan", columns("orphans:2;widows:1", `<div style="height:20px"></div><b id="b">X</b><br>`+tall+`<br>`+tall+`<b id="c">X</b>`),
			map[string][]fragRect{"b": {{0, 10, 20, 20}}, "c": {{120, -10, 20, 20}}}},
		{"counts as a widow", columns("orphans:1;widows:2", tall+`<br>`+tall+`<br>`+tall+`<b id="b">X</b><br><b id="c">X</b>`),
			map[string][]fragRect{"b": {{120, -10, 20, 20}}, "c": {{100, 10, 20, 20}}}},
		// The lines beside a block-in-inline are laid out as runs of their
		// own.
		{"ends the margins before a block-in-inline", `<div id="c" style="font:20px/0 Ahem"><span>X<div id="d" class="h30" style="margin:10px 0"></div></span></div>`,
			map[string][]fragRect{"c": {{0, 0, 800, 40}}, "d": {{0, 10, 800, 30}}}},
		{"keeps the margins of two block-in-inlines apart", `<div style="font:20px/0 Ahem"><span><div class="h30" style="margin:10px 0"></div>X<div id="d" class="h30" style="margin:10px 0"></div></span></div>`,
			map[string][]fragRect{"d": {{0, 60, 800, 30}}}},
		{"baseline of a flex item before a block-in-inline", `<div style="display:flex;align-items:baseline;font:20px/60px Ahem">Y<div style="font:20px/0 Ahem"><span>X<div id="d" class="ahem"><b>X</b></div></span></div></div>`,
			map[string][]fragRect{"d": {{20, 30, 20, 20}}}},
		{"no break opportunity after the line", columns("", `<div class="h30"></div><div style="margin-top:5px"><span><b id="b">X</b><div id="d" class="h30" style="margin:10px 0;break-inside:avoid"></div></span></div>`),
			map[string][]fragRect{"b": {{100, -10, 20, 20}}, "d": {{100, 10, 100, 30}}}},
	})
}

// An empty line keeps its line box also when no inline box on it has a box
// fragment (InlineLayoutAlgorithm::Layout, core/layout/inline/
// inline_layout_algorithm.cc:1500-1505 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1487-1492 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestEveryEmptyLineHasItsLineBox(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"inline without a box fragment", `<div id="p"><span></span></div>`},
		{"out-of-flow box in such an inline", `<div id="p"><span><a></a></span></div>`},
		{"inline with a box fragment", `<div id="p"><span class="rel"></span></div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			boxes := oofPageBoxes(t, `<!DOCTYPE html><style>a { position: absolute } .rel { position: relative }</style><body style="margin:0">`+tc.body)
			if len(boxes["p"]) != 1 {
				t.Fatalf("#p has %d boxes, want 1", len(boxes["p"]))
			}
			var lines []*Box
			for _, c := range boxes["p"][0].Children {
				if c.IsLineBox {
					lines = append(lines, c)
				}
			}
			if len(lines) != 1 || lines[0].Height != 0 {
				t.Errorf("#p has %d line boxes, want one of no height", len(lines))
			}
		})
	}
}
