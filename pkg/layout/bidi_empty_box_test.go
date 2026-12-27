package layout

import "testing"

// TestEmptyInlineBoxStaysInItsEmptyParent checks that an inline box with nothing
// in it but other empty boxes has their tags between its own. A tag that got out
// gave the outer box the room of its own margin, or left it at one side of the
// line of a ruby text wider than it. The wants are Chrome 159's client rects,
// where a box with margins alone has no width.
func TestEmptyInlineBoxStaysInItsEmptyParent(t *testing.T) {
	const margins = `<span class=q style="background:#9f9;margin:0 3px 0 4px">`
	checkLinePositions(t, []linePositionCase{
		{"300px", "", `X` + margins + `<span></span></span>אב`, "300x10 |0:@0Xבא"},
		{"300px", "direction:rtl", `X` + margins + `<span></span></span>Y`, "300x10 |0:@273X@290Y"},
		{"300px", "direction:rtl", `אבX` + margins + `<span><span></span></span></span>`, "300x10 |0:@279Xבא"},
		{"300px", "direction:rtl", `<ruby>XXXX<rt class=q style="background:#9f9;padding:0 1px 0 4px"><span></span></rt></ruby>`, "300x10 |0:@260XXXX [260,-4,40,5]"},
	})
}

// TestInlineBoxTagStaysWithItsBox checks that the end of an inline box stays with
// what is in the box, and does not go past the text of the other direction after
// it, also where the box has only the bidi controls of an empty <bdi>. Blink has
// no item on the line for a close tag, and one for the open tag of an empty box,
// whose margin counts in the box around it (InlineLayoutStateStack::OnOpenTag,
// core/layout/inline/inline_box_state.cc:375-389, and InlineItemsBuilder::
// ExitInline, inline_items_builder.cc:1677-1712 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The wants are Chrome 159's client
// rects.
func TestInlineBoxTagStaysWithItsBox(t *testing.T) {
	const padding = `<span class=q style="background:#9f9;padding:0 3px 0 4px">`
	const border = `<span class=q style="background:#9cf;border:solid;border-width:0 1px 0 2px">`
	const marginsAndPadding = `<span class=q style="background:#9f9;margin:0 3px 0 4px;padding-left:2px">`
	checkLinePositions(t, []linePositionCase{
		{"300px", "", `X` + padding + `<b><bdi></bdi></b></span>אב`, "300x10 |0:@0X@17בא [10,0,7,10]"},
		{"300px", "direction:rtl", `א` + padding + `<b><bdi></bdi></b></span>XY`, "300x10 |0:@267XY@294א [287,0,7,10]"},
		{"300px", rubyAlignStart, `<ruby>XXXXXXXXXXXX<rt>א` + marginsAndPadding + `<bdi></bdi><b style="padding:0 3px 0 4px"></b></span>XX</rt></ruby>`, "300x15 |0:@0א@19XX |5:@0XXXXXXXXXXXX [7,0,9,5]"},
		{"300px", rubyAlignStart, `<ruby>XX<rt>א` + marginsAndPadding + `<bdi></bdi><b style="padding:0 3px 0 4px"></b></span>XX</rt></ruby>`, "300x15 |0:@0א@19XX |5:@0XX [7,0,9,5]"},
		// A box that starts on an earlier line and ends in a reordered one: with
		// contents on that line, with nothing but its end or a <bdi> there, and
		// around another one, of which the inner one ends there alone.
		{"60px", "", `XXXX ` + padding + `YYYY Xאב</span>גדX`, "60x30 |0:@0XXXX |10:@4YYYY |20:@0Xדגבא@32X [0,10,44,10] [0,20,10,10] [18,20,14,10]"},
		{"60px", "direction:rtl", `XXXX ` + padding + `YYYY אבX</span>Yגד`, "60x30 |0:@20XXXX |10:@17YYYY |20:@17דג@29XYבא [17,10,43,10] [25,20,14,10] [49,20,11,10]"},
		{"60px", "", `XXXX ` + padding + `YYYY אב</span>גדX`, "60x30 |0:@0XXXX |10:@4YYYY |20:@0דגבא@22X [0,10,44,10] [8,20,14,10]"},
		{"60px", "direction:rtl", `XXXX ` + padding + `YYYY XY</span> XYא`, "60x30 |0:@20XXXX |10:@17YYYY |20:@0א@10XY@40XY [17,10,43,10] [6,20,24,10]"},
		{"300px", "", `X` + padding + `Y<br></span>אב`, "300x20 |0:@0X@14Y |10:@0בא [10,0,17,10]"},
		{"300px", "", `X` + padding + `Y<br><bdi></bdi></span>אב`, "300x20 |0:@0X@14Y |10:@3בא [0,10,3,10] [10,0,14,10]"},
		{"300px", "direction:rtl", `X` + padding + `Y<br></span>XY`, "300x20 |0:@277XY |10:@280XY [273,0,4,10] [287,0,13,10]"},
		{"300px", "direction:rtl", `X` + padding + `Y<br><b></b></span>XאבY`, "300x20 |0:@277XY |10:@265Yבא@290X [286,10,4,10] [287,0,13,10]"},
		{"70px", "", `XXXX ` + padding + `Y` + border + `YYY Xאב</span>ג</span>ד`, "70x30 |0:@0XXXX |10:@4Y@16YYY |20:@0Xדגבא [0,10,46,10] [0,20,10,10] [14,10,32,10] [15,20,18,10] [18,20,12,10]"},
		{"70px", "", `XXXX ` + padding + `YY` + border + `YY Xאב</span>גדX XX</span>`, "70x40 |0:@0XXXX |10:@4YY@26YY |20:@0Xדגבא@30X |30:@0XX [0,10,46,10] [0,20,10,10] [0,20,40,10] [0,30,23,10] [18,20,12,10] [24,10,22,10]"},
		{"70px", "direction:rtl", `XXXX ` + padding + `YY` + border + `YY אבX</span>Yגד XX</span>`, "70x40 |0:@30XXXX |10:@26YYYY |20:@29דג@39XYבא |30:@50XX [26,10,44,10] [29,20,41,10] [37,20,12,10] [46,10,21,10] [46,30,24,10] [59,20,11,10]"},
		// A box around a ruby base, and one in it.
		{"300px", rubyAlignStart, `X` + padding + `א<ruby>Yב<rt>Y</rt></ruby></span>גדX`, "300x15 |0:@22Y |5:@0Xדג@22Yבא@46X [18,5,28,10]"},
		{"300px", rubyAlignStart, `Xא` + padding + `ב<ruby>` + border + `Xג</span>ד<rt>YY</rt></ruby>Y</span>אב`, "300x15 |0:@14YY |5:@0X@16Xדג@35באY@59בא [10,5,30,10] [14,5,12,10] [31,5,4,10] [46,5,13,10]"},
		{"300px", "direction:rtl", `X` + padding + `א<ruby>Y` + border + `Yב</span>X<rt></rt></ruby></span>XYג`, "300x10 |0:@216גXY@243X@255בYY@281א@290X [239,0,51,10] [253,0,7,10] [270,0,11,10]"},
	})
}
