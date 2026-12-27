package layout

import "testing"

// lineHeightQuirkHead goes before every page below. The rows are quirksRows
// that give the rects of a and t alone, and their quirks value is the
// limited-quirks one too: Chrome 159 lays these pages out alike in the two
// modes.
const lineHeightQuirkHead = `<style>body{margin:0}#t,.t{font:20px/40px Ahem}.s{font-size:10px;line-height:10px}</style><body>`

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
}

// lineHeightQuirkAtomicInlineRows: an atomic inline adds its own metrics
// alone (LogicalLineBuilder::PlaceAtomicInline,
// logical_line_builder.cc:470-507 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and its vertical-align finds
// a parent with no metrics (InlineLayoutStateStack::ApplyBaselineShift).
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
}

// lineHeightQuirkInlineBoxRows: an inline box has metrics where its tag is
// on the line and has a border or padding
// (LogicalLineBuilder::HandleOpenTag and HandleCloseTag,
// logical_line_builder.cc:372, :392-397 @
// feb46ee808abee961e9321277b70b55697d3f8ad); a margin does not count
// (IsInlineBoxStartEmpty and IsInlineBoxEndEmpty,
// core/layout/inline/inline_item.cc:28-68), so a line of nothing else is
// empty.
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
}

// lineHeightQuirkListItemRows: a list item keeps the strut on every line
// (LogicalLineBuilder::CreateLine, logical_line_builder.cc:144-155 @
// feb46ee808abee961e9321277b70b55697d3f8ad), its block children do not.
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

func TestLineHeightQuirkListItem(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkListItemRows)
}

func TestLineHeightQuirkRuby(t *testing.T) {
	testLineHeightQuirkRows(t, lineHeightQuirkRubyRows)
}
