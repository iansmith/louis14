package layout

import "testing"

// lineHeightQuirkHead goes before every page below. The rows are quirksRows
// that give the rects of a and t alone, and their quirks value is the
// limited-quirks one too: Chrome 159 lays these pages out alike in the two
// modes.
const lineHeightQuirkHead = `<style>body{margin:0}#t,.t{font:20px/40px Ahem}.s{font-size:10px;line-height:10px}.o{position:absolute;width:3px;height:3px}</style><body>`

// lineHeightQuirkTextRows: a line without the strut of its block is as
// high as the boxes that hold its text, of which each has the metrics of
// its style (LogicalLineBuilder::HandleItemResults,
// core/layout/inline/logical_line_builder.cc:237-241 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var lineHeightQuirkTextRows = []quirksRow{
	{`<div id=t><span class=s>x</span></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x40`},
	{`<div id=t>x</div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t><span class=s>x</span>y</div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t><span style="line-height:60px"><span class=s>x</span></span></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x60`},
	{`<div id=t><span class=s>x<br>y</span></div>`,
		`t=0,0 800x20`,
		`t=0,0 800x80`},
	{`<div id=t><span style="line-height:50px"><span class=s>x<br>y</span></span></div>`,
		`t=0,0 800x20`,
		`t=0,0 800x100`},
	{`<div id=t><span style="line-height:50px;padding:0 4px"><span class=s>x<br>y<br>z</span></span></div>`,
		`t=0,0 800x110`,
		`t=0,0 800x150`},
	{`<div id=t style="width:200px"><span class=s>x <canvas id=a width=190 height=10></canvas> y</span></div>`,
		`a=0,10 190x10 t=0,0 200x30`,
		`a=0,56 190x10 t=0,0 200x120`},
	{`<style>#t::first-line{font-size:30px;line-height:60px}</style><div id=t>x<br><span class=s>x</span></div>`,
		`t=0,0 800x70`,
		`t=0,0 800x100`},
	{`<style>#t::first-line{font-size:30px;line-height:60px}</style><div id=t><span style="line-height:10px">x</span></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x60`},
	{`<div id=t style="writing-mode:vertical-rl;height:200px"><span class=s>x</span></div>`,
		`t=0,0 10x200`,
		`t=0,0 40x200`},
	{`<div id=t style="writing-mode:vertical-lr;height:200px"><span class=s>x</span></div>`,
		`t=0,0 10x200`,
		`t=0,0 40x200`},
	{`<div id=t style="writing-mode:vertical-rl;height:200px;float:left"><span style="text-combine-upright:all">x</span></div>`,
		`t=0,0 40x200`,
		`t=0,0 40x200`},
	{`<div id=t style="writing-mode:vertical-rl;height:200px;float:left"><span class=s style="text-combine-upright:all">xx</span></div>`,
		`t=0,0 10x200`,
		`t=0,0 40x200`},
	{`<div id=t style="writing-mode:vertical-rl;height:200px;float:left;text-combine-upright:all">x</div>`,
		`t=0,0 40x200`,
		`t=0,0 40x200`},
	{`<style>#t::first-line{font-size:30px;line-height:60px}</style><div id=t style="writing-mode:vertical-rl;height:200px;float:left"><span style="text-combine-upright:all">x</span></div>`,
		`t=0,0 40x200`,
		`t=0,0 60x200`},
	{`<div id=t style="writing-mode:vertical-rl;height:200px;float:left"><ruby><span style="text-combine-upright:all">x</span></ruby></div>`,
		`t=0,0 40x200`,
		`t=0,0 40x200`},
	{`<div id=t style="line-height:normal">中<canvas id=a width=10 height=10></canvas></div>`,
		`a=20,13 10x10 t=0,0 800x29`,
		`a=20,13 10x10 t=0,0 800x29`},
}

// lineHeightQuirkAtomicInlineRows: an atomic inline adds its own metrics
// alone (LogicalLineBuilder::PlaceAtomicInline,
// logical_line_builder.cc:470-507 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and its vertical-align finds
// a parent with no metrics (InlineLayoutStateStack::ApplyBaselineShift,
// inline_box_state.cc:1164-1378, same SHA).
var lineHeightQuirkAtomicInlineRows = []quirksRow{
	{`<div id=t><canvas id=a width=10 height=10></canvas></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><span><canvas id=a width=10 height=10></canvas></span></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t>x<canvas id=a width=10 height=10></canvas></div>`,
		`a=20,16 10x10 t=0,0 800x40`,
		`a=20,16 10x10 t=0,0 800x40`},
	{`<div id=t><span style="padding-left:5px"><canvas id=a width=10 height=10></canvas></span></div>`,
		`a=5,16 10x10 t=0,0 800x40`,
		`a=5,16 10x10 t=0,0 800x40`},
	{`<div id=t><canvas id=a width=10 height=10 style="vertical-align:top"></canvas></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,0 10x10 t=0,0 800x40`},
	{`<div id=t><canvas id=a width=10 height=10 style="vertical-align:bottom"></canvas></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,30 10x10 t=0,0 800x40`},
	{`<div id=t><canvas id=a width=10 height=10 style="vertical-align:middle"></canvas></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,13 10x10 t=0,0 800x40`},
	{`<div id=t><canvas id=a width=10 height=10 style="vertical-align:text-top"></canvas></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,10 10x10 t=0,0 800x40`},
	{`<div id=t><canvas id=a width=10 height=10 style="vertical-align:text-bottom"></canvas></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,20 10x10 t=0,0 800x40`},
	{`<div id=t><canvas id=a width=10 height=10 style="vertical-align:super"></canvas></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,8.34375 10x10 t=0,0 800x40`},
	{`<div id=t><canvas id=a width=10 height=10 style="vertical-align:5px"></canvas></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,11 10x10 t=0,0 800x40`},
	{`<div id=t><span style="vertical-align:middle"><canvas id=a width=10 height=10></canvas></span></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x42`},
	{`<div id=t><span style="display:inline-table"></span></div>`,
		`t=0,0 800x0`,
		`t=0,0 800x40`},
	{`<div id=t><span style="display:inline-block"></span></div>`,
		`t=0,0 800x0`,
		`t=0,0 800x40`},
	{`<style>#t::first-line{font-size:30px;line-height:60px}</style><div id=t><canvas id=a width=10 height=10></canvas><br><canvas width=10 height=10></canvas></div>`,
		`a=0,0 10x10 t=0,0 800x20`,
		`a=0,29 10x10 t=0,0 800x100`},
	{`<div id=t style="writing-mode:vertical-rl;height:200px;float:left"><canvas id=a width=10 height=10></canvas></div>`,
		`a=0,0 10x10 t=0,0 10x200`,
		`a=15,0 10x10 t=0,0 40x200`},
	{`<div class=t style="display:grid;height:400px;width:100px"><div id=a><span style="display:inline-block;height:50%;width:5px"></span></div><div id=t></div></div>`,
		`a=0,0 100x200 t=0,200 100x200`,
		`a=0,0 100x220 t=0,220 100x180`},
}

// lineHeightQuirkControlRows: a forced break or a <wbr> measures its box
// only when nothing before it has (LogicalLineBuilder::PlaceControlItem,
// logical_line_builder.cc:440-444 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var lineHeightQuirkControlRows = []quirksRow{
	{`<div id=t><br></div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t><span class=s><br></span></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x40`},
	{`<div id=t><canvas id=a width=10 height=10></canvas><br></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><canvas id=a width=10 height=10 style="vertical-align:top"></canvas><br></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,0 10x10 t=0,0 800x40`},
	{`<div id=t><wbr></div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t><canvas id=a width=10 height=10></canvas><wbr></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><wbr><canvas id=a width=10 height=10></canvas></div>`,
		`a=0,16 10x10 t=0,0 800x40`,
		`a=0,16 10x10 t=0,0 800x40`},
	{"<div id=t style=\"white-space:pre\"><span class=s>\n\n</span></div>",
		`t=0,0 800x20`,
		`t=0,0 800x80`},
	{"<div id=t style=\"white-space:pre\"><canvas id=a width=10 height=10></canvas>\n\n<canvas width=10 height=10></canvas></div>",
		`a=0,0 10x10 t=0,0 800x60`,
		`a=0,16 10x10 t=0,0 800x120`},
	{`<div id=t><br class=s></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x40`},
	{`<div id=t><br style="line-height:70px"></div>`,
		`t=0,0 800x70`,
		`t=0,0 800x40`},
	{`<div id=t><span class=s>x<br style="line-height:70px"></span></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x40`},
	{`<div id=t><span class=s><br style="line-height:70px"><canvas id=a width=10 height=10></canvas></span></div>`,
		`a=0,70 10x10 t=0,0 800x80`,
		`a=0,56 10x10 t=0,0 800x80`},
	{`<div id=t><wbr class=s><canvas id=a width=10 height=10></canvas></div>`,
		`a=0,1 10x10 t=0,0 800x11`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<style>#t::first-line{font-size:30px;line-height:60px}</style><div id=t><br></div>`,
		`t=0,0 800x60`,
		`t=0,0 800x60`},
	{`<style>#t::first-line{font-size:30px;line-height:60px}</style><div id=t><span class=s><br></span></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x60`},
	{`<div id=t style="line-height:10px"><span style="line-height:80px"><canvas id=a width=10 height=10 style="vertical-align:top"></canvas><wbr></span></div>`,
		`a=0,0 10x10 t=0,0 800x80`,
		`a=0,0 10x10 t=0,0 800x80`},
	{`<div id=t style="white-space:pre"><canvas id=a width=10 height=10></canvas>	</div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x40`},
}

// lineHeightQuirkInlineBoxRows: an inline box has metrics where its tag is
// on the line and has a border or padding
// (LogicalLineBuilder::HandleOpenTag and HandleCloseTag,
// logical_line_builder.cc:372, :392-397 @
// feb46ee808abee961e9321277b70b55697d3f8ad); a margin does not count
// (IsInlineBoxStartEmpty and IsInlineBoxEndEmpty,
// core/layout/inline/inline_item.cc:28-68, same SHA), so a line of nothing
// else is empty.
var lineHeightQuirkInlineBoxRows = []quirksRow{
	{`<div id=t><span style="padding-left:5px"></span></div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t><span style="padding-right:5px"></span></div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t><span style="padding-top:5px"></span></div>`,
		`t=0,0 800x0`,
		`t=0,0 800x0`},
	{`<div id=t><span id=a class=s style="border-left:5px solid"></span></div>`,
		`a=0,0 5x10 t=0,0 800x10`,
		`a=0,18 5x10 t=0,0 800x40`},
	{`<div id=t><span class=s>x</span><span></span></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x40`},
	{`<div id=t><span class=s>x</span><span style="margin:0 3px"></span></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x40`},
	{`<div id=t><span class=s>x</span><span style="padding-right:3px"></span></div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t><span style="margin-left:5px"></span></div>`,
		`t=0,0 800x0`,
		`t=0,0 800x40`},
	{`<div id=t><span style="margin-right:5px"></span></div>`,
		`t=0,0 800x0`,
		`t=0,0 800x40`},
	{`<div id=t><span style="margin-left:-5px"></span></div>`,
		`t=0,0 800x0`,
		`t=0,0 800x40`},
	{`<div id=t><span style="margin:0 5px;padding-left:1px"></span></div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t><span style="margin-left:5px"><span class=s>x</span></span></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x40`},
	{`<div id=t><span style="margin-left:5px"></span><div id=a style="height:3px"></div></div>`,
		`a=0,0 800x3 t=0,0 800x3`,
		`a=0,40 800x3 t=0,0 800x43`},
	{`<div id=t><span style="margin-left:5px"><div id=a style="height:3px"></div></span></div>`,
		`a=0,0 800x3 t=0,0 800x3`,
		`a=0,40 800x3 t=0,0 800x43`},
	{`<div id=t><div style="float:left;width:5px;height:5px"></div><span style="margin-left:5px"></span></div>`,
		`t=0,0 800x0`,
		`t=0,0 800x40`},
	{`<div id=t style="white-space:pre"><span style="margin-left:5px"></span> </div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t style="width:min-content"><span style="margin:0 5px"></span></div>`,
		`t=0,0 10x0`,
		`t=0,0 10x40`},
	{`<div id=t style="width:max-content"><span style="margin:0 5px"></span></div>`,
		`t=0,0 10x0`,
		`t=0,0 10x40`},
	{`<div id=t style="float:left"><span style="margin:0 5px"></span></div>`,
		`t=0,0 10x0`,
		`t=0,0 10x40`},
	{`<div id=t style="width:min-content"><span style="margin:0 5px"><span class=s>x</span></span></div>`,
		`t=0,0 20x10`,
		`t=0,0 20x40`},
	{`<div id=t><canvas id=a width=10 height=10></canvas><span style="vertical-align:top;line-height:60px"></span></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x60`},
	{`<div id=t><canvas id=a width=10 height=10></canvas><span style="vertical-align:bottom;line-height:60px"></span></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,36 10x10 t=0,0 800x60`},
	{`<div id=t><canvas id=a width=10 height=10></canvas><span style="vertical-align:top;line-height:60px"><i style="float:left"></i></span></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x60`},
	{`<div id=t><canvas id=a width=10 height=10></canvas><span style="vertical-align:top;line-height:60px"><i style="position:absolute"></i></span></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x60`},
	{`<div id=t><span class=s>x</span><span style="vertical-align:text-bottom;line-height:60px"><i style="float:left"></i></span></div>`,
		`t=0,0 800x12`,
		`t=0,0 800x70`},
	{`<style>#t::first-line{font-size:10px;line-height:10px}</style><div id=t><span style="vertical-align:top"></span><span style="line-height:60px"><span class=s>x</span></span></div>`,
		`t=0,0 800x35`,
		`t=0,0 800x60`},
	{`<div id=t><span style="vertical-align:top"></span><span style="line-height:60px"><span class=s>x</span></span></div>`,
		`t=0,0 800x38`,
		`t=0,0 800x60`},
	{`<div id=t><span class=s>x<span style="vertical-align:50px"></span></span><canvas id=a width=10 height=10></canvas></div>`,
		`a=10,0 10x10 t=0,0 800x12`,
		`a=10,48 10x10 t=0,0 800x72`},
	{`<div id=t>x<span style="line-height:100px"></span><canvas width=10 height=10 style="vertical-align:top"></canvas></div>`,
		`t=0,0 800x40`,
		`t=0,0 800x100`},
	{`<div id=t>x<span style="line-height:100px"><i style="float:left"></i></span><canvas width=10 height=10 style="vertical-align:top"></canvas></div>`,
		`t=0,0 800x70`,
		`t=0,0 800x100`},
	{`<div id=t>x<span style="line-height:100px"><i style="position:absolute"></i></span><canvas width=10 height=10 style="vertical-align:top"></canvas></div>`,
		`t=0,0 800x70`,
		`t=0,0 800x100`},
	{`<div id=t>x<span style="line-height:100px"><b style="line-height:40px"></b></span><canvas width=10 height=10 style="vertical-align:top"></canvas></div>`,
		`t=0,0 800x70`,
		`t=0,0 800x100`},
	{`<div id=t>x<span style="vertical-align:50px"><b></b></span><canvas width=10 height=10 style="vertical-align:top"></canvas></div>`,
		`t=0,0 800x90`,
		`t=0,0 800x90`},
	{`<div id=t contenteditable><span style="margin-left:5px;line-height:90px"></span></div>`,
		`t=0,0 800x40`,
		`t=0,0 800x90`},
	{`<div contenteditable><div id=t><span style="margin-left:5px"></span></div></div>`,
		`t=0,0 800x0`,
		`t=0,0 800x40`},
	{`<div id=t contenteditable><span style="margin-left:5px"></span><div id=a style="height:3px"></div></div>`,
		`a=0,0 800x3 t=0,0 800x3`,
		`a=0,40 800x3 t=0,0 800x43`},
}

// lineHeightQuirkOutOfFlowRows: under the quirk a line of nothing but
// margins is empty. An inline-level out-of-flow box on it is still where it
// would be in flow, and a block-level one is at the block's inline start,
// below the line only where that is not empty
// (InlineLayoutAlgorithm::PlaceOutOfFlowObjects,
// core/layout/inline/inline_layout_algorithm.cc:769-844 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var lineHeightQuirkOutOfFlowRows = []quirksRow{
	{`<div id=t><span style="margin:0 5px 0 15px"><i id=a class=o></i></span></div>`,
		`a=15,0 3x3 t=0,0 800x0`,
		`a=15,0 3x3 t=0,0 800x40`},
	{`<div id=t><span style="margin:0 5px 0 15px"></span><i id=a class=o></i></div>`,
		`a=20,0 3x3 t=0,0 800x0`,
		`a=20,0 3x3 t=0,0 800x40`},
	{`<div id=t style="direction:rtl"><span style="margin:0 5px 0 15px"><i id=a class=o></i></span></div>`,
		`a=792,0 3x3 t=0,0 800x0`,
		`a=792,0 3x3 t=0,0 800x40`},
	{`<div id=t style="direction:rtl"><span style="margin:0 5px 0 15px"></span><i id=a class=o></i></div>`,
		`a=777,0 3x3 t=0,0 800x0`,
		`a=777,0 3x3 t=0,0 800x40`},
	{`<div id=t style="text-align:right"><span style="margin:0 5px 0 15px"><i id=a class=o></i></span></div>`,
		`a=795,0 3x3 t=0,0 800x0`,
		`a=795,0 3x3 t=0,0 800x40`},
	{`<div id=t style="text-align:right"><span style="margin:0 5px 0 15px"></span><i id=a class=o></i></div>`,
		`a=800,0 3x3 t=0,0 800x0`,
		`a=800,0 3x3 t=0,0 800x40`},
	{`<div id=t style="text-align:center"><span style="margin:0 5px 0 15px"><i id=a class=o></i></span></div>`,
		`a=405,0 3x3 t=0,0 800x0`,
		`a=405,0 3x3 t=0,0 800x40`},
	{`<div id=t style="text-align:center"><span style="margin:0 5px 0 15px"></span><i id=a class=o></i></div>`,
		`a=410,0 3x3 t=0,0 800x0`,
		`a=410,0 3x3 t=0,0 800x40`},
	{`<div id=t style="direction:rtl;text-align:left"><span style="margin:0 5px 0 15px"><i id=a class=o></i></span></div>`,
		`a=12,0 3x3 t=0,0 800x0`,
		`a=12,0 3x3 t=0,0 800x40`},
	{`<div id=t style="direction:rtl;text-align:left"><span style="margin:0 5px 0 15px"></span><i id=a class=o></i></div>`,
		`a=-3,0 3x3 t=0,0 800x0`,
		`a=-3,0 3x3 t=0,0 800x40`},
	{`<div id=t style="text-indent:7px"><span style="margin:0 5px 0 15px"><i id=a class=o></i></span></div>`,
		`a=22,0 3x3 t=0,0 800x0`,
		`a=22,0 3x3 t=0,0 800x40`},
	{`<div id=t style="text-indent:7px"><span style="margin:0 5px 0 15px"></span><i id=a class=o></i></div>`,
		`a=27,0 3x3 t=0,0 800x0`,
		`a=27,0 3x3 t=0,0 800x40`},
	{`<div id=t style="direction:rtl"><i id=a class=o></i><span style="margin:0 5px 0 15px"></span></div>`,
		`a=797,0 3x3 t=0,0 800x0`,
		`a=797,0 3x3 t=0,0 800x40`},
	{`<div id=t><span dir=rtl style="margin:0 5px 0 15px"><i id=a class=o></i></span></div>`,
		`a=12,0 3x3 t=0,0 800x0`,
		`a=12,0 3x3 t=0,0 800x40`},
	{`<div id=t style="direction:rtl"><span dir=ltr style="margin:0 5px 0 15px"><i id=a class=o></i></span></div>`,
		`a=795,0 3x3 t=0,0 800x0`,
		`a=795,0 3x3 t=0,0 800x40`},
	{`<div id=t style="unicode-bidi:plaintext;direction:rtl"><span style="margin:0 5px 0 15px"><i id=a class=o></i></span></div>`,
		`a=15,0 3x3 t=0,0 800x0`,
		`a=15,0 3x3 t=0,0 800x40`},
	{`<div id=t><span style="margin:0 5px 0 15px"><i id=a class=o style="display:block"></i></span></div>`,
		`a=0,0 3x3 t=0,0 800x0`,
		`a=0,40 3x3 t=0,0 800x40`},
	{`<div id=t><div style="float:left;width:30px;height:5px"></div><span style="margin:0 5px 0 15px"><i id=a class=o></i></span></div>`,
		`a=45,0 3x3 t=0,0 800x0`,
		`a=45,0 3x3 t=0,0 800x40`},
	{`<div id=t style="writing-mode:vertical-rl;height:200px;float:left"><span style="margin:15px 0 5px"><i id=a class=o></i></span></div>`,
		`a=-3,15 3x3 t=0,0 0x200`,
		`a=37,15 3x3 t=0,0 40x200`},
	{`<div id=t><span style="margin:0 -9px 0 -4px"><i id=a class=o></i></span></div>`,
		`a=-4,0 3x3 t=0,0 800x0`,
		`a=-4,0 3x3 t=0,0 800x40`},
	{`<div id=t><span style="margin-left:5px;padding-right:5px"><i id=a class=o style="display:block"></i></span></div>`,
		`a=0,0 3x3 t=0,0 800x40`,
		`a=0,40 3x3 t=0,0 800x40`},
	{`<div id=t><span style="margin-left:5px;padding-right:5px"><i class=o></i></span><i id=a class=o style="display:block"></i></div>`,
		`a=0,0 3x3 t=0,0 800x40`,
		`a=0,40 3x3 t=0,0 800x40`},
	{`<div id=t contenteditable><span style="margin:0 5px"><i class=o></i></span><i id=a class=o style="display:block"></i></div>`,
		`a=0,0 3x3 t=0,0 800x40`,
		`a=0,40 3x3 t=0,0 800x40`},
	{`<div id=t contenteditable><span style="margin-left:5px"></span><i id=a class=o style="display:block"></i></div>`,
		`a=0,40 3x3 t=0,0 800x40`,
		`a=0,40 3x3 t=0,0 800x40`},
}

// lineHeightQuirkListItemRows: a list item keeps the strut on every line
// (LogicalLineBuilder::CreateLine, logical_line_builder.cc:144-155 @
// feb46ee808abee961e9321277b70b55697d3f8ad), its block children do not. Their first
// line goes down where the outside marker beside it has the higher ascent
// (UnpositionedListMarker::AddToBox,
// core/layout/list/unpositioned_list_marker.cc:99-117, same SHA). A list item's
// last line is there, whatever is on it, where the outside marker is
// (LineBreaker::NextLine, core/layout/inline/line_breaker.cc:951-954, same SHA);
// an earlier line of margins only is not.
var lineHeightQuirkListItemRows = []quirksRow{
	{`<div id=t style="display:list-item"><span class=s>x<br>y</span></div>`,
		`t=0,0 800x80`,
		`t=0,0 800x80`},
	{`<div id=t style="display:list-item;list-style-position:inside"><span class=s>x<br>y</span></div>`,
		`t=0,0 800x80`,
		`t=0,0 800x80`},
	{`<div id=t style="display:list-item;list-style:none"><span class=s>x<br>y</span></div>`,
		`t=0,0 800x80`,
		`t=0,0 800x80`},
	{`<div id=t style="display:list-item;list-style-position:inside"><div id=a><span class=s>x<br>y</span></div></div>`,
		`a=0,40 800x20 t=0,0 800x60`,
		`a=0,40 800x80 t=0,0 800x120`},
	{`<div id=t style="display:list-item;list-style:none"><div id=a><span class=s>x<br>y</span></div></div>`,
		`a=0,0 800x20 t=0,0 800x20`,
		`a=0,0 800x80 t=0,0 800x80`},
	{`<div id=t style="display:list-item;margin-left:50px"><div id=a><span class=s>x<br>y</span></div></div>`,
		`a=50,18 750x20 t=50,0 750x38`,
		`a=50,0 750x80 t=50,0 750x80`},
	{`<div id=t style="display:list-item"><div><canvas id=a width=10 height=10 style="vertical-align:-20px"></canvas><br>x</div></div>`,
		`a=0,36 10x10 t=0,0 800x86`,
		`a=0,36 10x10 t=0,0 800x86`},
	{`<div id=t style="display:list-item"><span class=s>x<br><canvas id=a width=10 height=10></canvas></span></div>`,
		`a=0,53 10x10 t=0,0 800x80`,
		`a=0,56 10x10 t=0,0 800x80`},
	{`<style>#t::first-line{font-size:30px;line-height:60px}</style><div id=t style="display:list-item"><canvas id=a width=10 height=10></canvas></div>`,
		`a=0,16 10x10 t=0,0 800x40`,
		`a=0,29 10x10 t=0,0 800x60`},
	{`<style>#t::first-line{font-size:30px;line-height:60px}</style><div id=t style="display:list-item;list-style:none"><canvas id=a width=10 height=10></canvas></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,29 10x10 t=0,0 800x60`},
	{`<style>#t::first-line{font-size:30px;line-height:60px}</style><div id=t style="display:list-item"><span class=s>x<br><canvas id=a width=10 height=10></canvas></span></div>`,
		`a=0,53 10x10 t=0,0 800x80`,
		`a=0,76 10x10 t=0,0 800x100`},
	{`<style>#t::marker{font-size:10px;line-height:15px}</style><div id=t style="display:list-item"><div><canvas id=a width=10 height=10></canvas></div></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t style="display:list-item;margin-left:50px"><span style="margin-left:5px"></span><i id=a class=o style="display:block"></i></div>`,
		`a=50,40 3x3 t=50,0 750x40`,
		`a=50,40 3x3 t=50,0 750x40`},
	{`<div id=t style="display:list-item;margin-left:50px;direction:rtl"><span style="margin-left:5px"></span><i id=a class=o style="display:block"></i></div>`,
		`a=797,40 3x3 t=50,0 750x40`,
		`a=797,40 3x3 t=50,0 750x40`},
	{`<style>#t::marker{font-size:40px;line-height:80px}</style><div id=t style="display:list-item;margin-left:50px"><span style="margin-left:5px"><i id=a class=o></i></span></div>`,
		`a=55,26 3x3 t=50,0 750x66`,
		`a=55,26 3x3 t=50,0 750x66`},
	{`<div id=t style="display:list-item;margin-left:50px"><span style="margin-left:5px"></span><div id=a class=s>x</div></div>`,
		`a=50,18 750x10 t=50,0 750x28`,
		`a=50,40 750x10 t=50,0 750x50`},
	{`<div id=t style="display:list-item;margin-left:50px"><span style="margin-left:5px"><div id=a class=s>x</div></span></div>`,
		`a=50,18 750x10 t=50,0 750x28`,
		`a=50,40 750x10 t=50,0 750x50`},
}

// lineHeightQuirkRubyRows: a line with an annotated ruby column has the
// strut (InlineLayoutAlgorithm::CreateLine,
// core/layout/inline/inline_layout_algorithm.cc:406-412 @
// feb46ee808abee961e9321277b70b55697d3f8ad), one with a ruby that has no
// annotation does not.
var lineHeightQuirkRubyRows = []quirksRow{
	{`<div id=t><ruby><span class=s>x</span><rt style="font-size:5px;line-height:5px">y</rt></ruby></div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t><ruby><canvas id=a width=10 height=10></canvas><rt style="font-size:5px;line-height:5px">y</rt></ruby></div>`,
		`a=0,16 10x10 t=0,0 800x40`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><ruby><span class=s>x</span></ruby></div>`,
		`t=0,0 800x10`,
		`t=0,0 800x40`},
	{`<div id=t><ruby><canvas id=a width=10 height=10></canvas></ruby></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><ruby>x</ruby></div>`,
		`t=0,0 800x40`,
		`t=0,0 800x40`},
	{`<div id=t><ruby><span style="padding-right:5px;line-height:90px"><span class=s>x</span></span><rt></rt></ruby></div>`,
		`t=0,0 800x90`,
		`t=0,0 800x90`},
	{`<div id=t class=s><ruby><wbr style="line-height:70px"><rt></rt></ruby></div>`,
		`t=0,0 800x70`,
		`t=0,0 800x40`},
	{`<div id=t class=s style="white-space:pre"><ruby><canvas id=a width=10 height=10></canvas><span style="line-height:70px">	</span><rt></rt></ruby></div>`,
		`a=0,31 10x10 t=0,0 800x70`,
		`a=0,31 10x10 t=0,0 800x70`},
	{`<div id=t class=s><ruby><canvas id=a width=10 height=10></canvas><span style="line-height:70px"><wbr></span><rt></rt></ruby></div>`,
		`a=0,31 10x10 t=0,0 800x70`,
		`a=0,31 10x10 t=0,0 800x70`},
	{`<div id=t><span style="vertical-align:top"><ruby class=s><canvas id=a width=10 height=10></canvas><rt>y</rt></ruby></span></div>`,
		`a=0,18 10x10 t=0,0 800x40`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><span style="vertical-align:top"><ruby><canvas id=a width=10 height=10></canvas><rt>y</rt></ruby></span></div>`,
		`a=0,10 10x10 t=0,0 800x50`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t class=s><ruby><canvas id=a width=10 height=10></canvas><rt style="line-height:70px"></rt></ruby></div>`,
		`a=0,16 10x10 t=0,0 800x40`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><span style="vertical-align:top"><ruby class=s><canvas id=a width=10 height=10></canvas><rt style="font-size:10px">y</rt></ruby></span></div>`,
		`a=0,18 10x10 t=0,0 800x40`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><span style="vertical-align:top"><canvas id=a width=10 height=10></canvas><ruby class=s><span>x</span><rt style="font-size:10px">y</rt></ruby></span></div>`,
		`a=0,26 10x10 t=0,0 800x40`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><span style="vertical-align:top"><canvas id=a width=10 height=10></canvas><ruby class=s>x<rt>y</rt></ruby></span></div>`,
		`a=0,18 10x10 t=0,0 800x40`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><span style="vertical-align:top"><canvas id=a width=10 height=10></canvas><ruby class=s>x<rt style="font-size:10px">y</rt></ruby></span></div>`,
		`a=0,26 10x10 t=0,0 800x40`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t><span style="vertical-align:top"><canvas id=a width=10 height=10></canvas><ruby class=s><span style="margin-right:5px">x</span><rt style="font-size:10px">y</rt></ruby></span></div>`,
		`a=0,18 10x10 t=0,0 800x40`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t style="line-height:10px"><span style="line-height:80px"><ruby><canvas id=a width=10 height=10 style="vertical-align:top"></canvas><wbr></ruby></span></div>`,
		`a=0,0 10x10 t=0,0 800x80`,
		`a=0,0 10x10 t=0,0 800x80`},
	{`<div id=t style="white-space:pre"><ruby><canvas id=a width=10 height=10></canvas>	</ruby></div>`,
		`a=0,0 10x10 t=0,0 800x10`,
		`a=0,16 10x10 t=0,0 800x40`},
	{`<div id=t class=s style="white-space:pre"><ruby style="line-height:70px"><canvas id=a width=10 height=10></canvas>	<rt></rt></ruby></div>`,
		`a=0,16 10x10 t=0,0 800x40`,
		`a=0,31 10x10 t=0,0 800x70`},
}

func testLineHeightQuirkRows(t *testing.T, rows []quirksRow) {
	t.Helper()
	elements := []string{"a", "t"}
	for _, row := range rows {
		page := lineHeightQuirkHead + row.page
		checkQuirksPage(t, "quirks", "", page, elements, row.quirks)
		checkQuirksPage(t, "limited-quirks", limitedQuirksDoctype, page, elements, row.quirks)
		checkQuirksPage(t, "no-quirks", "<!DOCTYPE html>", page, elements, row.noQuirks)
	}
}

func TestLineHeightQuirkText(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkTextRows)
}

func TestLineHeightQuirkAtomicInline(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkAtomicInlineRows)
}

func TestLineHeightQuirkControl(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkControlRows)
}

func TestLineHeightQuirkInlineBox(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkInlineBoxRows)
}

func TestLineHeightQuirkOutOfFlow(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkOutOfFlowRows)
}

// A line box has no negative inline size, whatever its margins add up to
// (InlineLayoutAlgorithm::CreateLine,
// core/layout/inline/inline_layout_algorithm.cc:479-481 @
// feb46ee808abee961e9321277b70b55697d3f8ad), but what is on the line stays where
// the margins put it from the line's left edge. No-quirks mode is not checked:
// the line is not empty there, and louis14 does not do this yet for such a line.
func TestLineHeightQuirkNegativeLineInlineSize(t *testing.T) {
	const page = lineHeightQuirkHead + `<div id=t style="direction:rtl"><span style="margin:0 -9px 0 -4px"><i id=a class=o></i></span></div>`
	elements := []string{"a", "t"}
	const want = `a=806,0 3x3 t=0,0 800x0`
	checkQuirksPage(t, "quirks", "", page, elements, want)
	checkQuirksPage(t, "limited-quirks", limitedQuirksDoctype, page, elements, want)
}

func TestLineHeightQuirkListItem(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkListItemRows)
}

func TestLineHeightQuirkRuby(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkRubyRows)
}
