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
	// The bidi control characters of a text are text, though louis14 lays the line
	// out without them.
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas><span style="line-height:80px">&#x2067;</span></div>`,
		`a=0,36 30x10 t=0,0 100x80`,
		`a=0,36 30x10 t=0,0 100x80`},
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas><span style="line-height:80px">&#x202B; xxxxxxxxx&#x202C;</span></div>`,
		`a=0,36 30x10 t=0,0 100x160`,
		`a=0,36 30x10 t=0,0 100x160`},
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas>&#x202B;&#x202C;</div>`,
		`a=0,16 30x10 t=0,0 100x40`,
		`a=0,16 30x10 t=0,0 100x40`},
	{`<div id=t style="width:100px;direction:rtl"><span style="line-height:80px">&#x2067;<canvas id=a width=30 height=10></canvas></span></div>`,
		`a=70,36 30x10 t=0,0 100x80`,
		`a=70,36 30x10 t=0,0 100x80`},
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas> &#x202B;&#x202C;</div>`,
		`a=0,16 30x10 t=0,0 100x40`,
		`a=0,16 30x10 t=0,0 100x40`},
	{`<div id=t style="width:100px;line-height:10px">x &#x2067;<span style="line-height:80px"> &#x2067;</span></div>`,
		`t=0,0 100x80`,
		`t=0,0 100x80`},
	{`<div id=t style="width:100px"><span style="line-height:80px">
&#x2066;
</span><canvas width=30 height=10></canvas></div>`,
		`t=0,0 100x80`,
		`t=0,0 100x80`},
	// So are those directly after a forced break, and those in a ruby base.
	{`<div id=t style="width:100px"><span style="line-height:80px">x<br>&#x2067;<canvas id=a width=30 height=10></canvas></span></div>`,
		`a=0,116 30x10 t=0,0 100x160`,
		`a=0,116 30x10 t=0,0 100x160`},
	{`<div id=t style="width:100px"><span style="line-height:80px">x<br></span>&#x2067;<canvas id=a width=30 height=10></canvas></div>`,
		`a=0,96 30x10 t=0,0 100x120`,
		`a=0,96 30x10 t=0,0 100x120`},
	{`<div id=t style="width:100px">x<span><br>&#x2067;</span><canvas id=a width=30 height=10></canvas></div>`,
		`a=0,56 30x10 t=0,0 100x80`,
		`a=0,56 30x10 t=0,0 100x80`},
	{`<div id=t style="width:100px;line-height:80px">x<span style="line-height:60px;vertical-align:top"><br>&#x2067;</span><canvas id=a width=30 height=10></canvas></div>`,
		`a=0,80 30x10 t=0,0 100x140`,
		`a=0,116 30x10 t=0,0 100x160`},
	{`<div id=t style="width:100px;white-space:pre"><span style="line-height:80px">x
&#x2067;</span><canvas id=a width=30 height=10></canvas></div>`,
		`a=0,116 30x10 t=0,0 100x160`,
		`a=0,116 30x10 t=0,0 100x160`},
	{`<div id=t style="width:100px"><ruby><span style="line-height:80px">&#x2067;<canvas id=a width=30 height=10></canvas></span><rt>y</rt></ruby></div>`,
		`a=0,36 30x10 t=0,0 100x80`,
		`a=0,36 30x10 t=0,0 100x80`},
	{`<div id=t style="width:100px">x<span><br>&#x2067;</span> <canvas id=a width=30 height=10></canvas></div>`,
		`a=0,56 30x10 t=0,0 100x80`,
		`a=0,56 30x10 t=0,0 100x80`},
	{`<div id=t style="width:100px">x<span><br>&#x2066; &#x2069; </span><canvas width=30 height=10></canvas></div>`,
		`t=0,0 100x80`,
		`t=0,0 100x80`},
	{`<div id=t style="width:100px"><ruby><span style="line-height:80px">
&#x2066;
<canvas width=30 height=10></canvas></span><rt>y</rt></ruby></div>`,
		`t=0,0 100x80`,
		`t=0,0 100x80`},
	// One between two forced breaks is not text of the canvas's line.
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas><br>&#x2067;<br>x</div>`,
		`a=0,0 30x10 t=0,0 100x90`,
		`a=0,16 30x10 t=0,0 100x120`},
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
	// The strut in the box open where the line starts has the line-height of the
	// list item, a number of which is of the font size of the box.
	{`<div id=t style="display:list-item;line-height:2"><span class=s>x<br>y</span></div>`,
		`t=0,0 800x60`,
		`t=0,0 800x80`},
	{`<div id=t style="display:list-item;line-height:200%"><span class=s>x<br>y</span></div>`,
		`t=0,0 800x80`,
		`t=0,0 800x80`},
	{`<div id=t style="display:list-item;line-height:normal"><span style="font-size:10px;line-height:60px">x<br><b class=s>y</b></span></div>`,
		`t=0,0 800x70`,
		`t=0,0 800x120`},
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
	// A top- or bottom-aligned atomic inline of a base is aligned in the nearest
	// top- or bottom-aligned box that the ruby is in.
	{`<div id=t><span style="vertical-align:top"><ruby><canvas id=a width=10 height=10 style="vertical-align:top"></canvas><rt class=s>y</rt></ruby></span></div>`,
		`a=0,10 10x10 t=0,0 800x50`,
		`a=0,10 10x10 t=0,0 800x50`},
	{`<div id=t><span style="vertical-align:top"><ruby style="ruby-position:under"><canvas id=a width=10 height=10 style="vertical-align:top"></canvas><rt class=s>y</rt></ruby></span></div>`,
		`a=0,0 10x10 t=0,0 800x40`,
		`a=0,0 10x10 t=0,0 800x40`},
	{`<div id=t><span style="vertical-align:bottom"><ruby><canvas id=a width=10 height=10 style="vertical-align:bottom"></canvas><rt class=s>y</rt></ruby></span></div>`,
		`a=0,30 10x10 t=0,0 800x40`,
		`a=0,30 10x10 t=0,0 800x40`},
	{`<div id=t><span style="vertical-align:bottom"><ruby><canvas id=a width=10 height=10 style="vertical-align:top"></canvas><rt class=s>y</rt></ruby></span></div>`,
		`a=0,30 10x10 t=0,0 800x40`,
		`a=0,10 10x10 t=0,0 800x50`},
	{`<div id=t><span style="vertical-align:bottom"><span style="line-height:20px"><ruby><canvas id=a width=10 height=5 style="vertical-align:bottom"></canvas>x<rt style="font-size:5px;line-height:5px">y</rt></ruby></span></span>x</div>`,
		`a=0,35 10x5 t=0,0 800x40`,
		`a=0,35 10x5 t=0,0 800x40`},
	{`<div id=t><span style="vertical-align:bottom;line-height:20px">x<ruby style="ruby-position:under"><canvas id=a width=10 height=30 style="vertical-align:top"></canvas><rt style="font-size:5px;line-height:5px">y</rt></ruby></span><ruby>x<canvas width=10 height=30 style="vertical-align:bottom"></canvas><rt style="font-size:5px;line-height:5px">y</rt></ruby></div>`,
		`a=20,10 10x30 t=0,0 800x45`,
		`a=20,10 10x30 t=0,0 800x45`},
	{`<div id=t><span style="vertical-align:top"><ruby><canvas id=a width=10 height=10 style="vertical-align:bottom"></canvas><rt style="font-size:5px;line-height:5px">y</rt></ruby></span>x</div>`,
		`a=0,5 10x10 t=0,0 800x45`,
		`a=0,30 10x10 t=0,0 800x40`},
	// How far an item of the base reaches over the baseline is measured where the
	// item is, after its box moved the ruby.
	{`<div id=t><span style="vertical-align:30px"><ruby><canvas id=a width=10 height=5 style="vertical-align:-20px"></canvas><rt style="font-size:5px;line-height:5px">y</rt></ruby></span>x</div>`,
		`a=0,11 10x5 t=0,0 800x40`,
		`a=0,41 10x5 t=0,0 800x70`},
}

// lineHeightQuirkTextFitRows: a box has its text-fit scale from where it starts,
// whether or not it has text metrics then: sub, super and a percentage move what
// is in it by that scale (InlineLayoutStateStack::OnBeginPlaceItems and
// OnOpenTag, core/layout/inline/inline_box_state.cc:338, :373 and :395 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var lineHeightQuirkTextFitRows = []quirksRow{
	{`<div id=t style="width:200px;text-fit:grow"><sup class=s>x</sup><span class=s>y</span></div>`,
		`t=0,0 200x77.65625`,
		`t=0,0 200x77.65625`},
	{`<div id=t style="width:200px;text-fit:grow"><sub class=s>x</sub><span class=s>y</span></div>`,
		`t=0,0 200x51`,
		`t=0,0 200x96`},
	{`<div id=t style="width:200px;text-fit:grow"><sub><canvas id=a width=10 height=10></canvas></sub><span class=s>y</span></div>`,
		`a=0,129 10x10 t=0,0 200x139`,
		`a=0,201 10x10 t=0,0 200x226`},
	// Before the text of the box.
	{`<div id=t style="width:200px;text-fit:grow"><span><canvas id=a width=10 height=10 style="vertical-align:sub"></canvas><b class=s>y</b>z</span></div>`,
		`a=0,73.65625 10x10 t=0,0 200x83.65625`,
		`a=0,73.65625 10x10 t=0,0 200x83.65625`},
	// An atomic inline has the scale of the box it is in.
	{`<div id=t style="width:200px;text-fit:grow"><sub><canvas id=a width=10 height=10 style="vertical-align:sub"></canvas></sub>y</div>`,
		`a=0,110.328125 10x10 t=0,0 200x120.328125`,
		`a=0,110.328125 10x10 t=0,0 200x131`},
	// A percentage, in a box with the text metrics of a <wbr>, which are not
	// scaled.
	{`<div id=t style="width:200px;text-fit:grow"><span class=s style="vertical-align:50%;line-height:2"><wbr>y</span>z</div>`,
		`t=0,0 200x60`,
		`t=0,0 200x133.328125`},
	// In a box that opened on an earlier line, and has text of its own on this
	// one. Without: TestLineHeightQuirkTextFitBoxWithoutText.
	{`<div id=t style="width:200px;text-fit:grow"><span>x<br><sub class=s>x</sub>z</span></div>`,
		`t=0,0 200x112.984375`,
		`t=0,0 200x112.984375`},
	{`<div id=t style="width:200px;text-fit:grow"><span class=s>x<br><canvas id=a width=10 height=10 style="vertical-align:sub"></canvas>y</span></div>`,
		`a=0,101 10x10 t=0,0 200x111`,
		`a=0,245 10x10 t=0,0 200x255`},
	{`<div id=t style="width:200px;text-fit:grow per-line-all"><span class=s>xx<br><canvas id=a width=10 height=10 style="vertical-align:sub"></canvas>y</span></div>`,
		`a=0,101 10x10 t=0,0 200x111`,
		`a=0,218 10x10 t=0,0 200x228`},
	{`<div id=t style="width:200px;text-fit:grow"><span class=s>x<br><sub><canvas id=a width=10 height=10></canvas></sub>y</span></div>`,
		`a=0,101 10x10 t=0,0 200x111`,
		`a=0,245 10x10 t=0,0 200x258`},
	// A list item's strut, in the innermost box open where the line starts, has
	// the scale of the first text directly in that box, and none without one
	// (LogicalLineBuilder::CreateLine,
	// core/layout/inline/logical_line_builder.cc:149-155 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	{`<div id=t style="width:200px;text-fit:grow;display:list-item"><span class=s>x</span></div>`,
		`t=0,0 200x79`,
		`t=0,0 200x85`},
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2">x<br><span class=s>x</span></div>`,
		`t=0,0 200x449`,
		`t=0,0 200x800`},
	{`<div id=t style="width:200px;text-fit:grow 300%;display:list-item;line-height:2"><span class=s>x<br>y</span></div>`,
		`t=0,0 200x100`,
		`t=0,0 200x240`},
	// Collapsed white space is text too, though the line has none of it
	// (LineBreaker::HandleEmptyText, core/layout/inline/line_breaker.cc:
	// 2075-2083 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2">
<span class=s>x</span>
</div>`,
		`t=0,0 200x800`,
		`t=0,0 200x800`},
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2"><wbr> <span class=s>x</span></div>`,
		`t=0,0 200x800`,
		`t=0,0 200x800`},
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2"><span class=s>x</span> <br></div>`,
		`t=0,0 200x800`,
		`t=0,0 200x800`},
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2"><span class=s>x<br><wbr> <b>y</b></span></div>`,
		`t=0,0 200x479`,
		`t=0,0 200x1600`},
	// White space after white space.
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2"><span class=s>x </span> </div>`,
		`t=0,0 200x800`,
		`t=0,0 200x800`},
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2"><span class=s>x </span><i class=o></i> </div>`,
		`t=0,0 200x800`,
		`t=0,0 200x800`},
	{`<div id=t style="width:200px;text-fit:grow"><span style="padding:0 1px"><span style="line-height:60px;vertical-align:-50%">xxx</span><span style="vertical-align:-3px"><wbr> </span> </span></div>`,
		`t=0,0 200x80`,
		`t=0,0 200x80`},
	// Not in the box itself, or without a LayoutText.
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2"><wbr><b> </b><span class=s>x</span></div>`,
		`t=0,0 200x79`,
		`t=0,0 200x800`},
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2"><i class=o></i> <span class=s>x</span></div>`,
		`t=0,0 200x79`,
		`t=0,0 200x800`},
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2"> <i class=o></i> <span class=s>x</span></div>`,
		`t=0,0 200x79`,
		`t=0,0 200x800`},
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2"><span class=s>x </span><b> </b></div>`,
		`t=0,0 200x79`,
		`t=0,0 200x800`},
	{`<div id=t style="width:200px;text-fit:grow;display:list-item;line-height:2"><span class=s>x </span><br><i class=o></i> <span class=s>x</span></div>`,
		`t=0,0 200x158`,
		`t=0,0 200x1600`},
}

// lineHeightQuirkBoxFragmentRows: whether an inline box creates a box fragment,
// so that a top- or bottom-aligned box counts its line-height, is the same on all
// lines it is on, from what is directly in it on any of them (InlineItemsBuilder::
// BoxInfo::ShouldCreateBoxFragmentForChild, core/layout/inline/
// inline_items_builder.cc:249-283 @ feb46ee808abee961e9321277b70b55697d3f8ad).
var lineHeightQuirkBoxFragmentRows = []quirksRow{
	// A child on the next line decides.
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<canvas id=a width=10 height=10></canvas></span></div>`,
		`a=20,116 10x10 t=0,0 200x160`,
		`a=20,116 10x10 t=0,0 200x160`},
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<b class=s>x</b></span></div>`,
		`t=0,0 200x160`,
		`t=0,0 200x160`},
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<b style="margin-left:1px">x</b></span></div>`,
		`t=0,0 200x160`,
		`t=0,0 200x160`},
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<b style="vertical-align:1px">x</b></span></div>`,
		`t=0,0 200x161`,
		`t=0,0 200x161`},
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<span style="display:inline-block"><b class=s>x</b></span></span></div>`,
		`t=0,0 200x160`,
		`t=0,0 200x160`},
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><div>y</div></span></div>`,
		`t=0,0 200x160`,
		`t=0,0 200x160`},
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px;text-box-trim:trim-both;text-box-edge:text">x</b><br>y</span></div>`,
		`t=0,0 200x160`,
		`t=0,0 200x160`},
	{`<div id=t style="width:auto;writing-mode:vertical-rl;height:200px;float:left"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<canvas id=a width=10 height=10></canvas></span></div>`,
		`a=35,20 10x10 t=0,0 160x200`,
		`a=35,20 10x10 t=0,0 160x200`},
	// Two lines later, and where the line wraps.
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<br>y<canvas id=a width=10 height=10></canvas></span></div>`,
		`a=20,196 10x10 t=0,0 200x240`,
		`a=20,196 10x10 t=0,0 200x240`},
	{`<div id=t style="width:30px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b> y y <canvas id=a width=10 height=10></canvas></span></div>`,
		`a=0,240 10x10 t=0,0 30x250`,
		`a=0,276 10x10 t=0,0 30x320`},
	// What is in an inner box decides for that box alone.
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><span style="line-height:60px"><b style="line-height:20px">x</b><br>y<canvas id=a width=10 height=10></canvas></span></span></div>`,
		`a=20,86 10x10 t=0,0 200x120`,
		`a=20,116 10x10 t=0,0 200x160`},
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<i><canvas id=a width=10 height=10></canvas></i></span></div>`,
		`a=20,56 10x10 t=0,0 200x100`,
		`a=20,116 10x10 t=0,0 200x160`},
	// So does what is in a ruby.
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<ruby>x<canvas id=a width=10 height=10></canvas><rt>y</rt></ruby></span></div>`,
		`a=40,56 10x10 t=0,0 200x100`,
		`a=40,116 10x10 t=0,0 200x160`},
	// An inline-block after the box, a float and an out-of-flow box do not decide.
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y</span><span style="display:inline-block"><canvas id=a width=10 height=10></canvas></span></div>`,
		`a=20,56 10x10 t=0,0 200x100`,
		`a=20,116 10x10 t=0,0 200x160`},
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<div id=a style="float:left;width:5px;height:5px;margin:1px"></div></span></div>`,
		`a=1,21 5x5 t=0,0 200x100`,
		`a=1,81 5x5 t=0,0 200x160`},
	{`<div id=t style="width:200px"><span style="vertical-align:top"></span><span style="vertical-align:bottom"></span><span style="line-height:80px"><b style="line-height:20px">x</b><br>y<i id=a class=o style="margin:1px;vertical-align:top"></i></span></div>`,
		`a=21,21 3x3 t=0,0 200x100`,
		`a=21,81 3x3 t=0,0 200x160`},
	// A generated box with content decides for itself, whatever it holds.
	{`<style>.p::before{content:"x"}</style><div id=t style="width:200px"><span class=p><span style="vertical-align:bottom"><span style="vertical-align:bottom"></span><canvas id=a width=10 height=30></canvas></span></span></div>`,
		`a=20,0 10x30 t=0,0 200x44`,
		`a=20,0 10x30 t=0,0 200x44`},
	{`<style>.p::before{content:"x";font-size:10px;line-height:10px}</style><div id=t style="width:200px"><span class=p><span style="vertical-align:bottom"><span style="vertical-align:bottom"></span><canvas id=a width=10 height=30></canvas></span></span></div>`,
		`a=10,0 10x30 t=0,0 200x32`,
		`a=10,0 10x30 t=0,0 200x44`},
	{`<style>.p::after{content:"x"}</style><div id=t style="width:200px"><span class=p></span><span style="vertical-align:bottom"><span style="vertical-align:bottom"></span><canvas id=a width=10 height=30></canvas></span></div>`,
		`a=20,0 10x30 t=0,0 200x44`,
		`a=20,0 10x30 t=0,0 200x44`},
	{`<style>.p::first-letter{color:red}</style><div id=t class=p style="width:200px">x<span style="vertical-align:bottom"><span style="vertical-align:bottom"></span><canvas id=a width=10 height=30></canvas></span></div>`,
		`a=20,0 10x30 t=0,0 200x44`,
		`a=20,0 10x30 t=0,0 200x44`},
	{`<div id=t style="width:200px"><span><q>x</q><span style="vertical-align:bottom"><span style="vertical-align:bottom"></span><canvas id=a width=10 height=30></canvas></span></span></div>`,
		`a=60,0 10x30 t=0,0 200x44`,
		`a=60,0 10x30 t=0,0 200x44`},
	{`<style>.p::before{content:""}</style><div id=t style="width:200px"><span class=p><span style="vertical-align:bottom"><span style="vertical-align:bottom"></span><canvas id=a width=10 height=30></canvas></span></span></div>`,
		`a=0,0 10x30 t=0,0 200x30`,
		`a=0,0 10x30 t=0,0 200x44`},
	{`<div id=t style="width:200px"><span><b>x</b><span style="vertical-align:bottom"><span style="vertical-align:bottom"></span><canvas id=a width=10 height=30></canvas></span></span></div>`,
		`a=20,10 10x30 t=0,0 200x40`,
		`a=20,0 10x30 t=0,0 200x44`},
	// With text-fit.
	{`<div id=t style="width:200px;text-fit:grow consistent"><span style="vertical-align:top"></span><span><span>x<canvas width=10 height=10 style="vertical-align:-50%"></canvas></span>xxx<span style="vertical-align:-50%">xxx</span></span>xxx</div>`,
		`t=0,0 200x106`,
		`t=0,0 200x106`},
	// A box with only a collapsed white space on the line, and no box fragment, has
	// no item there to align (InlineLayoutStateStack::ApplyBaselineShift,
	// core/layout/inline/inline_box_state.cc:1251-1254 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas> <span style="line-height:80px"><canvas width=5 height=10></canvas><span style="vertical-align:bottom"> xx</span></span></div>`,
		`a=0,16 30x10 t=0,0 100x120`,
		`a=0,36 30x10 t=0,0 100x160`},
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas> <span style="line-height:80px"><canvas width=5 height=10></canvas><span style="vertical-align:top"> xx</span></span></div>`,
		`a=0,16 30x10 t=0,0 100x120`,
		`a=0,36 30x10 t=0,0 100x160`},
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas> <span style="line-height:80px"><canvas width=5 height=10></canvas><span style="vertical-align:bottom"><b> xx</b></span></span></div>`,
		`a=0,16 30x10 t=0,0 100x120`,
		`a=0,36 30x10 t=0,0 100x160`},
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas> <span style="line-height:80px"><canvas width=5 height=10></canvas><b style="margin-left:1px"><span style="vertical-align:bottom"> xx</span></b></span></div>`,
		`a=0,16 30x10 t=0,0 100x120`,
		`a=0,36 30x10 t=0,0 100x160`},
	{`<div id=t style="width:100px"><span style="vertical-align:top"><canvas id=a width=30 height=10></canvas> <span style="line-height:80px"><canvas width=5 height=10></canvas><span style="vertical-align:bottom"> xx</span></span></span></div>`,
		`a=0,16 30x10 t=0,0 100x120`,
		`a=0,36 30x10 t=0,0 100x160`},
	{`<div id=t style="width:auto;writing-mode:vertical-rl;height:70px;float:left"><canvas id=a width=30 height=10></canvas> <span style="line-height:80px"><canvas width=5 height=10></canvas><span style="vertical-align:bottom"> xx</span></span></div>`,
		`a=85,0 30x10 t=0,0 120x70`,
		`a=105,0 30x10 t=0,0 160x70`},
	// With a box fragment it has one.
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas> <span style="line-height:80px"><canvas width=5 height=10></canvas><span style="vertical-align:bottom;margin-left:1px"> xx</span></span></div>`,
		`a=0,16 30x10 t=0,0 100x140`,
		`a=0,36 30x10 t=0,0 100x160`},
	// So has one with an inline box inside that has a bidi control: the control is
	// an item of the line (LogicalLineBuilder::HandleItemResults, core/layout/inline/
	// logical_line_builder.cc:342-343 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas> <span style="line-height:80px"><canvas width=5 height=10></canvas><span style="vertical-align:bottom"><bdi> xx</bdi></span></span></div>`,
		`a=0,16 30x10 t=0,0 100x140`,
		`a=0,36 30x10 t=0,0 100x160`},
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas> <span style="line-height:80px"><canvas width=5 height=10></canvas><span style="vertical-align:top"><bdi> xx</bdi></span></span></div>`,
		`a=0,36 30x10 t=0,0 100x140`,
		`a=0,36 30x10 t=0,0 100x160`},
	{`<div id=t style="width:100px"><canvas id=a width=30 height=10></canvas> <span style="line-height:80px"><canvas width=5 height=10></canvas><span style="vertical-align:top"><b dir=rtl> xx</b></span></span></div>`,
		`a=0,36 30x10 t=0,0 100x140`,
		`a=0,36 30x10 t=0,0 100x160`},
}

var lineHeightQuirkElements = []string{"a", "t"}

// checkLineHeightQuirkPage checks page in the two modes that have the quirk.
func checkLineHeightQuirkPage(t *testing.T, page, want string) {
	t.Helper()
	page = lineHeightQuirkHead + page
	checkQuirksPage(t, "quirks", "", page, lineHeightQuirkElements, want)
	checkQuirksPage(t, "limited-quirks", limitedQuirksDoctype, page, lineHeightQuirkElements, want)
}

func testLineHeightQuirkRows(t *testing.T, rows []quirksRow) {
	t.Helper()
	for _, row := range rows {
		checkLineHeightQuirkPage(t, row.page, row.quirks)
		checkQuirksPage(t, "no-quirks", "<!DOCTYPE html>", lineHeightQuirkHead+row.page, lineHeightQuirkElements, row.noQuirks)
	}
}

func TestLineHeightQuirkText(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkTextRows)
}

// The bidi control characters after a forced break are on the line after the
// break only, not on each line that the text after them wraps to. No-quirks mode
// is not checked: the line breaker takes the characters with the break there, and
// Chrome has `a=0,216 30x10 t=0,0 60x240` in both.
func TestLineHeightQuirkBidiControlBeforeWrappedText(t *testing.T) {
	for _, page := range []string{
		`<div id=t style="width:60px"><span style="line-height:80px">x<br>&#x2067;</span>xxxxx xxxxx <canvas id=a width=30 height=10></canvas></div>`,
		`<div id=t style="width:60px"><span style="line-height:80px;vertical-align:top">x<br>&#x2067;</span>xxxxx xxxxx <canvas id=a width=30 height=10></canvas></div>`,
	} {
		checkLineHeightQuirkPage(t, page, `a=0,200 30x10 t=0,0 60x210`)
	}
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
	checkLineHeightQuirkPage(t, `<div id=t style="direction:rtl"><span style="margin:0 -9px 0 -4px"><i id=a class=o></i></span></div>`,
		`a=806,0 3x3 t=0,0 800x0`)
}

func TestLineHeightQuirkListItem(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkListItemRows)
}

func TestLineHeightQuirkRuby(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkRubyRows)
}

func TestLineHeightQuirkBoxFragment(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkBoxFragmentRows)
}

func TestLineHeightQuirkTextFit(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkTextFitRows)
}

// A box that opened on an earlier line, and has no text of its own on this one,
// has no text-fit scale, though its box fragment has the line's
// (InlineLayoutAlgorithm::PrepareBoxStates,
// core/layout/inline/inline_layout_algorithm.cc:289-312, and
// InlineLayoutStateStack::OnBeginPlaceItems,
// core/layout/inline/inline_box_state.cc:299 @
// feb46ee808abee961e9321277b70b55697d3f8ad). No-quirks mode is not checked:
// louis14 gives the box the line's scale there, and Chrome has
// `a=0,209 10x10 t=0,0 200x219` and `a=0,97 10x10 t=0,0 200x248`.
func TestLineHeightQuirkTextFitBoxWithoutText(t *testing.T) {
	for _, row := range []struct{ page, want string }{
		{`<div id=t style="width:200px;text-fit:grow"><span class=s>x<br><canvas id=a width=10 height=10 style="vertical-align:sub"></canvas><b>y</b></span></div>`,
			`a=0,65 10x10 t=0,0 200x75`},
		{`<div id=t style="width:200px;text-fit:grow"><span class=s style="line-height:40px">x<br><canvas id=a width=10 height=10 style="vertical-align:top"></canvas><b style="line-height:10px">y</b></span></div>`,
			`a=0,40 10x10 t=0,0 200x65`},
		// White space after a block has no LayoutText.
		{`<div id=t style="width:200px;text-fit:grow"><b><div>x</div><i class=o></i> <canvas id=a width=10 height=10 style="vertical-align:sub"></canvas><span class=s>x</span></b></div>`,
			`a=0,97 10x10 t=0,0 200x107`},
	} {
		checkLineHeightQuirkPage(t, row.page, row.want)
	}
}

// A box that opens on the line has the scale of the collapsed white space
// directly in it, as its text (TestLineHeightQuirkTextFit). No-quirks mode is
// not checked: louis14 gives the box no scale there, and Chrome has, in order,
// `a=0,163 10x10 t=0,0 200x173` and heights of 70.98438, 70.98438, 114.6563, 97 and 396.
func TestLineHeightQuirkTextFitBoxWithCollapsedText(t *testing.T) {
	const canvas = `<canvas width=10 height=10 style="vertical-align:sub"></canvas>`
	for _, row := range []struct{ page, want string }{
		{`<div id=t style="width:200px;text-fit:grow"><wbr><span class=s> <canvas id=a width=10 height=10 style="vertical-align:sub"></canvas><b>y</b></span></div>`,
			`a=0,91 10x10 t=0,0 200x101`},
		// After white space, the white space is right after the tag of the box.
		{`<div id=t style="width:200px;text-fit:grow"><b class=s>x </b><span class=s> ` + canvas + `<b>y</b></span></div>`,
			`t=0,0 200x37.3125`},
		{`<div id=t style="width:200px;text-fit:grow"><b class=s>x </b><i class=s><span> ` + canvas + `</span><b>y</b></i></div>`,
			`t=0,0 200x37.3125`},
		{`<div id=t style="width:200px;text-fit:grow"><b class=s>x<br>x </b><span class=s> ` + canvas + `<b>y</b></span></div>`,
			`t=0,0 200x47.3125`},
		{`<div id=t style="width:200px;text-fit:grow"><b class=s>x <span> ` + canvas + `</span></b></div>`,
			`t=0,0 200x53`},
		{`<div id=t style="width:200px;text-fit:grow;line-height:2"><b class=s>x </b><span style="line-height:3;padding:0 1px"> <b class=s>y</b></span></div>`,
			`t=0,0 200x396`},
	} {
		checkLineHeightQuirkPage(t, row.page, row.want)
	}
}

// The line-height of the boxes that a bottom-aligned box is aligned with is not
// scaled by text-fit (InlineLayoutStateStack::MetricsForTopAndBottomAlign,
// core/layout/inline/inline_box_state.cc:1435 @
// feb46ee808abee961e9321277b70b55697d3f8ad). No-quirks mode is not checked:
// louis14 scales it there, and Chrome has `t=0,0 200x467`.
func TestLineHeightQuirkTextFitBottomAlignedBox(t *testing.T) {
	checkLineHeightQuirkPage(t, `<div id=t style="width:200px;text-fit:grow;line-height:2"><b><span style="vertical-align:super">x</span> <i style="vertical-align:bottom"></i></b></div>`,
		`t=0,0 200x400`)
}
