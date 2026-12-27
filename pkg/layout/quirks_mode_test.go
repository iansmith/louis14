package layout

import (
	"strings"
	"testing"

	"louis14/pkg/html"
)

// quirksRow is a page without its doctype and the border boxes of its
// <html>, its <body> and the element with id t, as Chrome 159 lays it out in
// an 800x600 viewport: in quirks mode as written, and in no-quirks mode after
// "<!DOCTYPE html>". A rect reads x,y widthxheight. Chrome was measured with
// no scrollbar gutter, so the pages taller than the viewport hide the
// viewport's overflow.
type quirksRow struct{ page, quirks, noQuirks string }

// quirksViewportFillRows: in quirks mode <html> and <body> are at least as
// tall as the viewport less their margins, unless they float, are
// out-of-flow or inline-level (BlockNode::IsQuirkyAndFillsViewport,
// core/layout/block_node.h:160 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :164 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). That size is definite
// from the start, so their children's percentages resolve against it
// (CalculateDefaultBlockSize, core/layout/length_utils.cc:1662 @ feb46ee8,
// :1658 @ a9f50e52), and the content can only make it larger
// (ClampIntrinsicBlockSize, :1875 @ feb46ee8, :1869 @ a9f50e52). The margins
// a body takes off are those that collapse through it
// (BlockLayoutAlgorithm::CalculateQuirkyBodyMarginBlockSum,
// core/layout/block_layout_algorithm.cc:3918 @ feb46ee8, :3850 @ a9f50e52).
var quirksViewportFillRows = []quirksRow{
	{`<body>`,
		`html=0,0 800x600 body=8,8 784x584`,
		`html=0,0 800x8 body=8,8 784x0`},
	{`<html style="overflow:hidden"><body><div id=t style="height:2000px"></div>`,
		`html=0,0 800x2016 body=8,8 784x2000 t=8,8 784x2000`,
		`html=0,0 800x2016 body=8,8 784x2000 t=8,8 784x2000`},
	{`<body><div id=t style="height:20px;margin-top:30px;margin-bottom:40px"></div>`,
		`html=0,0 800x600 body=8,30 784x530 t=8,30 784x20`,
		`html=0,0 800x90 body=8,30 784x20 t=8,30 784x20`},
	{`<html style="margin:10px;padding:5px;border:2px solid"><body><div id=t style="height:50%"></div>`,
		`html=10,10 780x580 body=25,25 750x550 t=25,25 750x275`,
		`html=10,10 780x22 body=25,25 750x0 t=25,25 750x0`},
	{`<body style="height:100px"><div id=t style="height:50%"></div>`,
		`html=0,0 800x600 body=8,8 784x100 t=8,8 784x50`,
		`html=0,0 800x116 body=8,8 784x100 t=8,8 784x50`},
	{`<body style="max-height:200px"><div id=t style="height:50%"></div>`,
		`html=0,0 800x600 body=8,8 784x200 t=8,8 784x100`,
		`html=0,0 800x8 body=8,8 784x0 t=8,8 784x0`},
	{`<html style="overflow:hidden"><body style="min-height:900px"><div id=t style="height:50%"></div>`,
		`html=0,0 800x916 body=8,8 784x900 t=8,8 784x450`,
		`html=0,0 800x916 body=8,8 784x900 t=8,8 784x0`},
	{`<body style="float:left"><div id=t style="height:50%;width:5px"></div>`,
		`html=0,0 800x600 body=8,8 5x300 t=8,8 5x300`,
		`html=0,0 800x16 body=8,8 5x0 t=8,8 5x0`},
	{`<body style="position:absolute"><div id=t style="height:50%;width:5px"></div>`,
		`html=0,0 800x600 body=8,8 5x0 t=8,8 5x0`,
		`html=0,0 800x0 body=8,8 5x0 t=8,8 5x0`},
	{`<html style="line-height:0"><body style="display:inline-block;vertical-align:top"><div id=t style="height:50%;width:5px"></div>`,
		`html=0,0 800x600 body=8,8 5x300 t=8,8 5x300`,
		`html=0,0 800x16 body=8,8 5x0 t=8,8 5x0`},
	{`<body style="display:flow-root"><div id=t style="height:20px;margin-top:30px;margin-bottom:40px"></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,38 784x20`,
		`html=0,0 800x106 body=8,8 784x90 t=8,38 784x20`},
	{`<html style="height:50%"><body><div id=t style="height:50%"></div>`,
		`html=0,0 800x300 body=8,8 784x284 t=8,8 784x142`,
		`html=0,0 800x300 body=8,8 784x0 t=8,8 784x0`},
	{`<body style="border:3px solid;padding:7px"><div id=t style="height:50%"></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=18,18 764x282`,
		`html=0,0 800x36 body=8,8 784x20 t=18,18 764x0`},
	{`<html style="overflow:hidden"><body style="margin:0"><div id=t style="margin:25px 0"></div>`,
		`html=0,0 800x625 body=0,25 800x575 t=0,25 800x0`,
		`html=0,0 800x25 body=0,25 800x0 t=0,25 800x0`},
	{`<body><div style="height:10px"></div><div id=t style="height:50%"></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,18 784x292`,
		`html=0,0 800x26 body=8,8 784x10 t=8,18 784x0`},
	{`<html style="overflow:hidden"><body><div style="float:left;height:700px;width:5px"></div><div id=t style="height:50%"></div>`,
		`html=0,0 800x708 body=8,8 784x584 t=8,8 784x292`,
		`html=0,0 800x708 body=8,8 784x0 t=8,8 784x0`},
	{`<body><div><div><div id=t style="height:50%"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 784x292`,
		`html=0,0 800x8 body=8,8 784x0 t=8,8 784x0`},
	{`<body style="margin:20px 0 50px"><div id=t style="height:20px;margin-top:30px;margin-bottom:40px"></div>`,
		`html=0,0 800x600 body=0,30 800x520 t=0,30 800x20`,
		`html=0,0 800x100 body=0,30 800x20 t=0,30 800x20`},
	{`<body style="margin:20px 0 50px"><div id=t style="height:20px;margin-top:-30px;margin-bottom:-40px"></div>`,
		`html=0,0 800x600 body=0,-10 800x600 t=0,-10 800x20`,
		`html=0,0 800x20 body=0,-10 800x20 t=0,-10 800x20`},
	{`<body style="margin:20px 0 50px;padding-top:1px"><div id=t style="height:20px;margin-top:30px;margin-bottom:40px"></div>`,
		`html=0,0 800x600 body=0,20 800x530 t=0,51 800x20`,
		`html=0,0 800x121 body=0,20 800x51 t=0,51 800x20`},
	{`<body style="margin:20px 0 50px;padding-bottom:1px"><div id=t style="height:20px;margin-top:30px;margin-bottom:40px"></div>`,
		`html=0,0 800x600 body=0,30 800x520 t=0,30 800x20`,
		`html=0,0 800x141 body=0,30 800x61 t=0,30 800x20`},
	{`<body><div id=t style="height:20px;margin-bottom:40px"></div><div style="margin:15px 0"></div>`,
		`html=0,0 800x600 body=8,8 784x552 t=8,8 784x20`,
		`html=0,0 800x68 body=8,8 784x20 t=8,8 784x20`},
	{`<body><div style="margin:15px 0"></div><div id=t style="height:20px;margin-top:30px"></div>`,
		`html=0,0 800x600 body=8,30 784x562 t=8,30 784x20`,
		`html=0,0 800x58 body=8,30 784x20 t=8,30 784x20`},
	// In a vertical writing mode the block size is the width: the quirk
	// fills the viewport's width, where the body is otherwise as wide as its
	// content, here nothing. The height is the inline size, filled in both
	// modes.
	{`<html style="writing-mode:vertical-rl"><body><div id=t style="width:50%;height:5px"></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=400,8 392x5`,
		`html=792,0 8x600 body=792,8 0x584 t=792,8 0x5`},
	{`<html style="writing-mode:vertical-lr"><body><div id=t style="width:100%;height:5px"></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 784x5`,
		`html=0,0 8x600 body=8,8 0x584 t=8,8 0x5`},
	{`<body style="writing-mode:vertical-rl"><div id=t style="width:50%;height:5px"></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=400,8 392x5`,
		`html=792,0 8x600 body=792,8 0x584 t=792,8 0x5`},
	{`<html style="writing-mode:vertical-rl"><body style="margin:10px 20px 30px 40px"><div id=t style="width:50%;height:5px"></div>`,
		`html=0,0 800x600 body=40,10 740x560 t=410,10 370x5`,
		`html=760,0 40x600 body=780,10 0x560 t=780,10 0x5`},
}

// quirksListItemMarginRows: the margins that moved a block as tall as its
// content stay its end margin strut, in both modes: they collapse with the
// block after it, and a body that fills the viewport takes them off its
// size. A block size of its own ends them, and so does a line box
// (BlockLayoutAlgorithm::FinishLayout,
// core/layout/block_layout_algorithm.cc:1443-1459 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1422-1438 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A list item shows both. One
// with a block child is as tall as its content at that rule, for its marker
// is placed after it (:1461-1471 @ feb46ee8, :1440-1450 @ a9f50e52). One
// without holds its marker in a line box (LineBreaker::BreakLine,
// core/layout/inline/line_breaker.cc:1153-1155 @ feb46ee8, :1138-1140 @
// a9f50e52), so its own margin does not come again after it.
var quirksListItemMarginRows = []quirksRow{
	// A block child: the margins stay, unless the item has a size of its own.
	{`<body style="margin:0"><ul style="margin:0"><li style="margin-top:10px"><div style="margin:20px 0"></div></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,20 800x580 t=0,58 800x5`,
		`html=0,0 800x63 body=0,20 800x43 t=0,58 800x5`},
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li style="margin-top:50px"><div></div></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,50 800x550 t=0,118 800x5`,
		`html=0,0 800x123 body=0,50 800x73 t=0,118 800x5`},
	{`<body style="margin:0"><ul style="margin:0"><li style="margin-top:10px;height:30px"><div style="margin:20px 0"></div></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,20 800x580 t=0,50 800x5`,
		`html=0,0 800x55 body=0,20 800x35 t=0,50 800x5`},
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li style="margin-top:50px;min-height:10px"><div></div></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,50 800x550 t=0,68 800x5`,
		`html=0,0 800x73 body=0,50 800x23 t=0,68 800x5`},
	// No block child: the line box of the marker ends the margins.
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li style="margin-top:50px"></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,50 800x550 t=0,68 800x5`,
		`html=0,0 800x73 body=0,50 800x23 t=0,68 800x5`},
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li style="margin-top:50px"><span></span></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,50 800x550 t=0,68 800x5`,
		`html=0,0 800x73 body=0,50 800x23 t=0,68 800x5`},
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li style="margin-top:50px"><div style="float:left;width:5px;height:5px"></div></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,50 800x550 t=0,68 800x5`,
		`html=0,0 800x73 body=0,50 800x23 t=0,68 800x5`},
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li style="margin-top:50px"><div style="position:absolute"></div></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,50 800x550 t=0,68 800x5`,
		`html=0,0 800x73 body=0,50 800x23 t=0,68 800x5`},
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li style="margin-top:50px;margin-bottom:7px"></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,50 800x550 t=0,75 800x5`,
		`html=0,0 800x80 body=0,50 800x30 t=0,75 800x5`},
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li style="margin-top:30px"></li><li style="margin-top:30px"></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,30 800x570 t=0,96 800x5`,
		`html=0,0 800x101 body=0,30 800x71 t=0,96 800x5`},
	// That line is the item's content: size containment takes it away, and
	// padding adds to it. The marker of an item with a block child is not.
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li id=a style="margin-top:50px;contain:size"></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,50 800x550 a=0,50 800x0 t=0,50 800x5`,
		`html=0,0 800x55 body=0,50 800x5 a=0,50 800x0 t=0,50 800x5`},
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li id=a style="margin-top:50px;padding:10px 0"></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,50 800x550 a=0,50 800x38 t=0,88 800x5`,
		`html=0,0 800x93 body=0,50 800x43 a=0,50 800x38 t=0,88 800x5`},
	{`<body style="margin:0"><ul style="margin:0;padding:0"><li id=a style="margin-top:50px;contain:size"><div></div></li></ul><div id=t style="height:5px"></div>`,
		`html=0,0 800x600 body=0,50 800x550 a=0,50 800x18 t=0,118 800x5`,
		`html=0,0 800x123 body=0,50 800x73 a=0,50 800x18 t=0,118 800x5`},
	// The same holds in a column (block fragmentation), where the item has
	// no block size before it is laid out: one with a block child keeps its
	// end margin strut, and a size-contained empty one has no marker line.
	{`<body><div style="columns:2;column-gap:0;column-fill:auto;height:300px"><ul style="margin:50px 0;padding:0"><li id=a><div></div></li></ul><div id=t style="height:10px"></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,58 392x18 t=8,126 392x10`,
		`html=0,0 800x316 body=8,8 784x300 a=8,58 392x18 t=8,126 392x10`},
	{`<body><div style="columns:2;column-gap:0;column-fill:auto;height:300px"><ul style="margin:50px 0;padding:0"><li id=a style="contain:size"></li></ul><div id=t style="height:10px"></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,58 392x0 t=8,108 392x10`,
		`html=0,0 800x316 body=8,8 784x300 a=8,58 392x0 t=8,108 392x10`},
}

// quirksPercentageRows: in quirks mode a percentage block size skips the
// in-flow blocks of auto block size around it and resolves against the first
// ancestor that has a block size (AdjustChildPercentageSize,
// core/layout/length_utils.cc:1800 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1794 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// BlockNode::UseParentPercentageResolutionBlockSizeForChildren,
// core/layout/block_node.cc:1280 @ feb46ee8, :1253 @ a9f50e52). Flex and
// grid containers, table cells and out-of-flow boxes stop it. A replaced
// element's min and max block size resolve against the available size
// instead (ComputeReplacedSizeInternal, core/layout/length_utils.cc:1057 @
// feb46ee8, :1055 @ a9f50e52).
var quirksPercentageRows = []quirksRow{
	{`<body><div style="height:120px"><div><div id=t style="height:50%"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 784x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 784x0`},
	{`<body><div style="height:120px"><div style="display:flex"><div id=t style="height:50%;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x0`},
	{`<body><div style="height:120px"><div style="display:grid"><div id=t style="height:50%;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x0`},
	{`<body><div style="height:120px"><div style="display:inline-block;vertical-align:top"><div id=t style="height:50%;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x0`},
	{`<body><div style="height:120px"><div style="float:left"><div id=t style="height:50%;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x0`},
	{`<body><div style="height:120px"><div style="overflow:hidden"><div id=t style="height:50%;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x0`},
	{`<body><div style="height:120px"><div style="display:list-item"><div id=t style="height:50%"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 784x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 784x0`},
	{`<body><div style="height:120px;position:relative"><div style="position:absolute"><div id=t style="height:50%;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x0`},
	{`<body><div style="height:120px;position:relative"><div><div id=t style="position:absolute;height:50%;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x60`},
	{`<body><div style="height:120px"><table cellspacing=0 cellpadding=0><tr><td><div id=t style="height:50%;width:5px"></div></table></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x0`},
	{`<body><div style="height:120px"><table cellspacing=0 cellpadding=0><tr><td><div><div id=t style="height:50%;width:5px"></div></div></table></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x0`},
	// Only the in-flow block-level children of a cell are its "table cell
	// children": a float in it passes the cell's height on, and so does a
	// block in that float.
	{`<body><table cellspacing=0 cellpadding=0><tr><td style="height:100px;vertical-align:top"><div style="float:left"><div id=t style="height:50%;width:5px"></div></div></table>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x50`,
		`html=0,0 800x116 body=8,8 784x100 t=8,8 5x0`},
	{`<body><table cellspacing=0 cellpadding=0><tr><td style="height:100px;vertical-align:top"><div style="float:left"><div><div id=t style="height:50%;width:5px"></div></div></div></table>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x50`,
		`html=0,0 800x116 body=8,8 784x100 t=8,8 5x0`},
	{`<body><table cellspacing=0 cellpadding=0><tr><td style="height:100px;vertical-align:top"><div><div id=t style="height:50%;width:5px"></div></div></table>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x116 body=8,8 784x100 t=8,8 5x0`},
	{`<body><table cellspacing=0 cellpadding=0><tr><td style="height:100px;vertical-align:top;position:relative"><div style="position:absolute"><div id=t style="height:50%;width:5px"></div></div></table>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x116 body=8,8 784x100 t=8,8 5x0`},
	{`<body><div style="height:120px"><fieldset style="margin:0;padding:0;border:0"><div id=t style="height:50%"></div></fieldset></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 784x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 784x0`},
	{`<body><div style="height:120px"><div style="min-height:10px"><div id=t style="height:50%"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 784x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 784x0`},
	{`<body><div style="height:120px"><div><div style="height:30px"><div><div id=t style="height:50%"></div></div></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 784x15`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 784x0`},
	{`<body><div style="height:120px"><div><div id=t style="min-height:50%;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x0`},
	{`<body><div style="height:120px"><div><div id=t style="max-height:50%;height:100px;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 5x100`},
	{`<body><div style="height:120px"><div><canvas id=t width=10 height=10 style="display:block;height:50%"></canvas></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 60x60`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 10x10`},
	{`<body><div style="height:120px"><div><canvas id=t width=10 height=10 style="display:block;max-height:5%"></canvas></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 10x10`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 10x10`},
	{`<body><div style="height:120px"><div><canvas id=t width=10 height=10 style="display:block;min-height:50%"></canvas></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 10x10`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 10x10`},
	{`<body><div style="height:120px"><canvas id=t width=10 height=10 style="display:block;max-height:5%"></canvas></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 6x6`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 6x6`},
	{`<body><canvas id=t width=10 height=10 style="display:block;min-height:50%"></canvas>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 292x292`,
		`html=0,0 800x26 body=8,8 784x10 t=8,8 10x10`},
	{`<body><canvas id=t width=10 height=10 style="display:block;height:50%"></canvas>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 292x292`,
		`html=0,0 800x26 body=8,8 784x10 t=8,8 10x10`},
	{`<body><div style="height:120px;position:relative"><div><canvas id=t width=10 height=10 style="position:absolute;max-height:5%"></canvas></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 6x6`,
		`html=0,0 800x136 body=8,8 784x120 t=8,8 6x6`},
	// A float takes the percentage size as an in-flow child does
	// (BlockLayoutAlgorithm::HandleFloat,
	// core/layout/block_layout_algorithm.cc:1779-1783 @
	// feb46ee808abee961e9321277b70b55697d3f8ad, :1761-1765 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	{`<body><div><div id=t style="float:left;height:50%;width:5px"></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x292`,
		`html=0,0 800x8 body=8,8 784x0 t=8,8 5x0`},
	{`<body><div style="height:200px"><div><div id=t style="float:left;height:50%;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x0`},
	{`<body><div style="height:200px"><div id=t style="float:left;height:50%;width:5px"></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x100`},
	{`<body><div style="height:200px"><div><canvas id=t width=10 height=10 style="float:left;height:50%"></canvas></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 100x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 10x10`},
	{`<body><div style="height:200px"><div><canvas id=t width=10 height=10 style="float:left;min-height:50%"></canvas></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 10x10`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 10x10`},
	{`<body><div style="height:200px"><div><canvas id=t width=400 height=400 style="float:left;max-height:50%"></canvas></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 400x400`,
		`html=0,0 800x408 body=8,8 784x200 t=8,8 400x400`},
	{`<body><table cellspacing=0 cellpadding=0><tr><td style="height:100px;vertical-align:top"><canvas id=t width=10 height=10 style="float:left;height:50%"></canvas></table>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 50x50`,
		`html=0,0 800x116 body=8,8 784x100 t=8,8 50x50`},
}

// quirksLinePercentageRows: a block gives its lines the sizes it gives its
// block children, an available block size and a percentage block size
// (BlockLayoutAlgorithm::CreateConstraintSpaceForChild,
// core/layout/block_layout_algorithm.cc:3510-3511 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :3455-3456 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and an atomic inline takes
// both from its line (BlockNode::LayoutAtomicInline,
// core/layout/block_node.cc:1504-1508 @ feb46ee8, :1477-1481 @ a9f50e52).
// So a percentage block size in a line resolves as a block child's does:
// against the viewport less the margins, border and padding of the body
// that fills it, through the blocks of auto block size in quirks mode, and
// against nothing under such a block in no-quirks mode.
var quirksLinePercentageRows = []quirksRow{
	{`<body><iframe id=t style="height:100%;border:0;vertical-align:top"></iframe>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 300x584`,
		`html=0,0 800x166 body=8,8 784x150 t=8,8 300x150`},
	{`<body><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x292`,
		`html=0,0 800x34 body=8,8 784x18 t=8,8 5x0`},
	{`<body style="padding:50px"><span id=t style="display:inline-block;height:100%;width:5px;vertical-align:top"></span>`,
		`html=0,0 800x600 body=8,8 784x584 t=58,58 5x484`,
		`html=0,0 800x134 body=8,8 784x118 t=58,58 5x0`},
	{`<body><div style="height:200px"><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x100`},
	{`<body><div style="height:200px"><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span><div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x100`},
	{`<body><div style="min-height:200px"><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x292`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x0`},
	{`<body><div><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x292`,
		`html=0,0 800x34 body=8,8 784x18 t=8,8 5x0`},
	{`<body><div style="height:200px"><div><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x0`},
	{`<body><div style="height:200px"><div><span><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></span></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x0`},
	{`<body><div style="height:200px"><div style="float:left"><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x0`},
	{`<body><div style="height:200px"><div><div></div><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x0`},
	{`<body><div style="height:200px"><div><canvas id=t width=10 height=10 style="height:50%;vertical-align:top"></canvas></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 100x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 10x10`},
	{`<body><div style="height:200px"><div>x<div id=t style="float:left;height:50%;width:5px"></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x0`},
	{`<body><div style="height:200px"><div><span id=t style="display:inline-block;height:50%;min-height:20px;width:5px;vertical-align:top"></span></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x100`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 5x20`},
	// A replaced atomic inline's min and max block size resolve against the
	// line's available block size, not its percentage size (see above):
	// under a block of auto block size there is none, in either mode.
	{`<body><div><canvas id=t width=10 height=10 style="min-height:50%;vertical-align:top"></canvas></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 10x10`,
		`html=0,0 800x34 body=8,8 784x18 t=8,8 10x10`},
	{`<body><div style="height:200px"><div><canvas id=t width=400 height=400 style="max-height:50%;vertical-align:top"></canvas></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 400x400`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 400x400`},
	{`<body><div style="height:200px"><div><canvas id=t width=10 height=10 style="min-height:50%;vertical-align:top"></canvas></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 10x10`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 10x10`},
	// An orthogonal atomic inline takes the available block size as its
	// available inline size: the block's own when it has one, else the
	// viewport's (the orthogonal fallback), in either mode. The percentage
	// block size that quirks mode passes through blocks of auto block size
	// plays no part.
	{`<body><div style="height:200px"><div><span id=t style="display:inline-block;writing-mode:vertical-rl;vertical-align:top;font-size:0"><span style="display:inline-block;width:20px;height:150px"></span><span style="display:inline-block;width:20px;height:150px"></span></span></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 20x300`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 20x300`},
	{`<body><div style="height:200px"><span id=t style="display:inline-block;writing-mode:vertical-rl;vertical-align:top;font-size:0"><span style="display:inline-block;width:20px;height:150px"></span><span style="display:inline-block;width:20px;height:150px"></span></span></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 40x200`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 40x200`},
	{`<body><div style="height:200px"><div><span id=t style="display:inline-block;writing-mode:vertical-rl;vertical-align:top;font:20px/1 monospace">xxxxxxxx xxxxxxxx</span></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 20x204`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 20x204`},
	{`<body><div style="height:200px"><div style="height:50%"><div><span id=t style="display:inline-block;writing-mode:vertical-rl;vertical-align:top;font-size:0"><span style="display:inline-block;width:20px;height:150px"></span><span style="display:inline-block;width:20px;height:150px"></span></span></div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 20x300`,
		`html=0,0 800x216 body=8,8 784x200 t=8,8 20x300`},
	// A float in a line resolves as one among block children does: through
	// the block of auto block size to the body that fills the viewport in
	// quirks mode, against nothing in no-quirks mode.
	{`<body><div>x<span id=t style="float:left;height:50%;width:5px"></span></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x292`,
		`html=0,0 800x34 body=8,8 784x18 t=8,8 5x0`},
	// A percentage block size of 0 is a size: an anonymous block passes it
	// on to its line as it is, and so does the block-in-inline's.
	{`<body><div style="height:0"><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top">x</span><div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x16 body=8,8 784x0 t=8,8 5x0`},
	{`<body><div style="height:0"><canvas id=t width=10 height=10 style="height:50%;vertical-align:top"></canvas><div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 0x0`,
		`html=0,0 800x16 body=8,8 784x0 t=8,8 0x0`},
	{`<body><div style="max-height:0;height:100px"><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top">x</span><div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x16 body=8,8 784x0 t=8,8 5x0`},
	{`<body><div style="height:0"><span><div id=t style="height:50%;width:5px">x</div></span><div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x16 body=8,8 784x0 t=8,8 5x0`},
	{`<body><div style="height:0"><span id=t style="float:left;height:50%;width:5px">x</span><div></div></div>`,
		`html=0,0 800x600 body=8,8 784x584 t=8,8 5x0`,
		`html=0,0 800x8 body=8,8 784x0 t=8,8 5x0`},
}

// quirksGridRowRows: a grid measures an item's row contribution with the
// item's percentage block size indefinite, and lays out again any item whose
// layout depends on that size (PhysicalFragment::DependsOnPercentageBlockSize,
// core/layout/physical_fragment.cc:742-775 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In quirks mode an item of auto
// block size passes the size on, so it depends on it as soon as a
// descendant that it reaches does.
var quirksGridRowRows = []quirksRow{
	{`<body style="margin:0"><div style="display:grid;height:400px;width:100px"><div id=t><div style="height:50%"></div></div><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 100x200`,
		`html=0,0 800x400 body=0,0 800x400 t=0,0 100x200`},
	{`<body style="margin:0"><div style="display:grid;height:400px;width:100px"><div id=t><div><div style="height:50%"></div></div></div><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 100x200`,
		`html=0,0 800x400 body=0,0 800x400 t=0,0 100x200`},
	{`<body style="margin:0"><div style="display:grid;height:200px;width:100px"><div id=t><div style="min-height:50%"></div></div><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 100x100`,
		`html=0,0 800x200 body=0,0 800x200 t=0,0 100x100`},
	{`<body style="margin:0"><div style="display:grid;height:200px;width:100px"><div id=t><div style="max-height:50%;overflow:hidden"><div style="height:300px"></div></div></div><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 100x300`,
		`html=0,0 800x200 body=0,0 800x200 t=0,0 100x300`},
	{`<body style="margin:0"><div style="display:grid;height:400px;width:100px;grid-template-columns:100px"><div id=t><canvas width=10 height=10 style="height:50%;display:block"></canvas></div><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 100x205`,
		`html=0,0 800x400 body=0,0 800x400 t=0,0 100x205`},
	{`<body style="margin:0"><div style="display:grid;height:400px;width:100px"><div id=t><div style="float:left;height:50%;width:5px"></div></div><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 100x200`,
		`html=0,0 800x400 body=0,0 800x400 t=0,0 100x200`},
	{`<body style="margin:0"><div style="display:grid;height:400px;width:100px"><div id=t style="font-size:0"><span style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></div><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 100x200`,
		`html=0,0 800x400 body=0,0 800x400 t=0,0 100x200`},
	{`<body style="margin:0"><div style="display:grid;height:400px;width:100px"><div id=t style="font-size:0"><span><i><span style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></i></span></div><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 100x200`,
		`html=0,0 800x400 body=0,0 800x400 t=0,0 100x200`},
	{`<body style="margin:0"><div style="display:grid;height:400px;width:100px"><div id=t style="font-size:0"><i style="display:inline-block;vertical-align:top"><span style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></i></div><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 100x200`,
		`html=0,0 800x400 body=0,0 800x400 t=0,0 100x200`},
	{`<body style="margin:0"><div style="display:grid;height:400px;width:100px;grid-template-columns:100px"><div id=t style="font-size:0"><canvas width=10 height=10 style="height:50%;vertical-align:top"></canvas></div><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 100x205`,
		`html=0,0 800x400 body=0,0 800x400 t=0,0 100x205`},
}

// quirksEmptyTableRows: in quirks mode a table without a header, a body or a
// footer ignores its block size, the specified one and the one a parent
// stretches it to (TableLayoutAlgorithm::ComputeRows, is_empty_quirks_mode_table,
// core/layout/table/table_layout_algorithm.cc:844-850 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :810-816 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var quirksEmptyTableRows = []quirksRow{
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50%;width:5px"></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x0`,
		`html=0,0 800x0 body=0,0 800x0 t=0,0 5x0`},
	{`<body style="margin:0"><div style="height:200px"><div id=a><table id=t cellspacing=0 cellpadding=0 style="height:50%;width:5px"></table></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 a=0,0 800x0 t=0,0 5x0`,
		`html=0,0 800x200 body=0,0 800x200 a=0,0 800x0 t=0,0 5x0`},
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50px;width:5px"></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x0`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 5x50`},
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 height=50 width=5></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x0`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 5x50`},
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="min-height:50px;width:5px"></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x0`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 5x50`},
	{`<body style="margin:0"><div id=t style="display:table;height:50px;width:5px"></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x0`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 5x50`},
	// Its border and padding stay.
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50px;width:5px;border:3px solid;padding:2px"></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 10x10`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 10x50`},
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50px;width:5px;border-collapse:collapse;border:4px solid"></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x0`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 5x50`},
	// A block size the grid stretches it to is ignored as well. One the
	// parent fixes, a column flexbox's main size, is the fragment's all the
	// same (TableLayoutAlgorithm::GenerateFragment, :1654-1655 @ feb46ee8,
	// :1612-1613 @ a9f50e52).
	{`<body style="margin:0"><div style="display:grid;height:100px"><table id=t cellspacing=0 cellpadding=0 style="width:5px"></table></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x0`,
		`html=0,0 800x100 body=0,0 800x100 t=0,0 5x100`},
	{`<body style="margin:0"><div style="display:flex;flex-direction:column;height:100px;width:50px"><table id=t cellspacing=0 cellpadding=0 style="flex:1;width:5px"></table><div id=a style="height:10px"></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 a=0,90 50x10 t=0,0 5x90`,
		`html=0,0 800x100 body=0,0 800x100 a=0,90 50x10 t=0,0 5x90`},
	// Captions and columns are not sections, and a section that makes no box
	// is not there.
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50px;width:20px"><caption style="height:7px"></caption></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 20x7`,
		`html=0,0 800x57 body=0,0 800x57 t=0,0 20x57`},
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50px;width:20px"><caption style="caption-side:bottom;height:7px"></caption></table><div id=a style="height:5px"></div>`,
		`html=0,0 800x600 body=0,0 800x600 a=0,7 800x5 t=0,0 20x7`,
		`html=0,0 800x62 body=0,0 800x62 a=0,57 800x5 t=0,0 20x57`},
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50px;width:20px"><col style="width:20px"></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 20x0`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 20x50`},
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50px;width:5px"><tbody style="display:none"><tr><td>x</td></tr></tbody></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x0`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 5x50`},
	// A table with a section is not empty, even when the section is: it takes
	// its block size in both modes.
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50px;width:5px"><tbody></tbody></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x50`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 5x50`},
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50px;width:5px"><thead></thead></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x50`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 5x50`},
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50px;width:5px"><tr><td></td></tr></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x50`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 5x50`},
	{`<body style="margin:0"><table id=t cellspacing=0 cellpadding=0 style="height:50%;width:5px"><tr><td></td></tr></table>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x300`,
		`html=0,0 800x0 body=0,0 800x0 t=0,0 5x0`},
	{`<body style="margin:0"><div id=t style="display:table;height:50px;width:5px"><div></div></div>`,
		`html=0,0 800x600 body=0,0 800x600 t=0,0 5x50`,
		`html=0,0 800x50 body=0,0 800x50 t=0,0 5x50`},
}

// quirksCaptionRows: a table caption's percentage resolution block size is
// indefinite, like its available block size
// (CreateCaptionConstraintSpace, core/layout/table/table_layout_algorithm.cc:103
// @ feb46ee808abee961e9321277b70b55697d3f8ad, :72 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, with the available size of :169
// and :1273-1274 @ feb46ee8, :139 and :1230-1231 @ a9f50e52). In quirks mode
// a caption of auto block size passes that on, so a percentage block size
// inside it computes to auto, as it does in no-quirks mode. The caption's own
// percentage block size and maximum block size compute to auto and none in
// both modes. #a is the caption.
var quirksCaptionRows = []quirksRow{
	{`<body><table style="width:100px"><caption id=a style="text-align:left"><div id=t style="height:50%;width:5px">x</div></caption><tr><td>y</td></tr></table>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,8 100x18 t=8,8 5x18`,
		`html=0,0 800x58 body=8,8 784x42 a=8,8 100x18 t=8,8 5x18`},
	{`<body><table style="width:100px"><caption id=a style="text-align:left"><div><div id=t style="height:50%;width:5px">x</div></div></caption><tr><td>y</td></tr></table>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,8 100x18 t=8,8 5x18`,
		`html=0,0 800x58 body=8,8 784x42 a=8,8 100x18 t=8,8 5x18`},
	{`<body><table style="width:100px"><caption id=a><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top">x</span><div></div></caption><tr><td>y</td></tr></table>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,8 100x18 t=55.5,8 5x18`,
		`html=0,0 800x58 body=8,8 784x42 a=8,8 100x18 t=55.5,8 5x18`},
	{`<body><table style="width:100px;height:200px"><caption id=a style="text-align:left"><div id=t style="height:50%;width:5px">x</div></caption><tr><td>y</td></tr></table>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,8 100x18 t=8,8 5x18`,
		`html=0,0 800x234 body=8,8 784x218 a=8,8 100x18 t=8,8 5x18`},
	{`<body><table style="width:100px"><caption id=a style="text-align:left;height:40px"><div id=t style="height:50%;width:5px">x</div></caption><tr><td>y</td></tr></table>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,8 100x40 t=8,8 5x20`,
		`html=0,0 800x80 body=8,8 784x64 a=8,8 100x40 t=8,8 5x20`},
	{`<body><table style="width:100px"><caption id=a style="text-align:left"><canvas id=t width=10 height=10 style="height:50%;display:block"></canvas></caption><tr><td>y</td></tr></table>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,8 100x10 t=8,8 10x10`,
		`html=0,0 800x50 body=8,8 784x34 a=8,8 100x10 t=8,8 10x10`},
	{`<body><div style="height:200px"><table style="width:100px"><caption id=a style="text-align:left;caption-side:bottom"><div id=t style="height:50%;width:5px">x</div></caption><tr><td>y</td></tr></table></div>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,32 100x18 t=8,32 5x18`,
		`html=0,0 800x216 body=8,8 784x200 a=8,32 100x18 t=8,32 5x18`},
	{`<body><table style="width:100px"><caption id=a style="text-align:left;max-height:50%"><div id=t style="height:10px;width:5px">x</div></caption><tr><td>y</td></tr></table>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,8 100x10 t=8,8 5x10`,
		`html=0,0 800x50 body=8,8 784x34 a=8,8 100x10 t=8,8 5x10`},
	{`<body><table style="width:100px"><caption id=a style="text-align:left;height:50%"><div id=t style="height:10px;width:5px">x</div></caption><tr><td>y</td></tr></table>`,
		`html=0,0 800x600 body=8,8 784x584 a=8,8 100x10 t=8,8 5x10`,
		`html=0,0 800x50 body=8,8 784x34 a=8,8 100x10 t=8,8 5x10`},
}

// quirksRowElements are the elements whose rects a quirksRow gives.
var quirksRowElements = []string{"html", "body", "a", "t"}

// quirksPageRects lays src out in an 800x600 viewport and returns the border
// boxes of those of elements that have one, in the form of a quirksRow. "html"
// and "body" are tag names, the others ids.
func quirksPageRects(t *testing.T, src string, elements []string) string {
	t.Helper()
	root := layoutRootTestHTML(t, src)
	var out []string
	for _, name := range elements {
		pred := byID(name)
		if name == "html" || name == "body" {
			pred = byTag(name)
		}
		if b := findBox(root, pred); b != nil {
			out = append(out, name+"="+boxRect(b))
		}
	}
	return strings.Join(out, " ")
}

// checkQuirksPage lays out doctype+page, which puts the document in mode,
// and compares the rects of elements with want.
func checkQuirksPage(t *testing.T, mode, doctype, page string, elements []string, want string) {
	t.Helper()
	if got := quirksPageRects(t, doctype+page, elements); got != want {
		t.Errorf("%s mode: %s\n got %s\nwant %s", mode, page, got, want)
	}
}

func testQuirksRows(t *testing.T, rows []quirksRow) {
	t.Helper()
	for _, row := range rows {
		checkQuirksPage(t, "quirks", "", row.page, quirksRowElements, row.quirks)
		checkQuirksPage(t, "no-quirks", "<!DOCTYPE html>", row.page, quirksRowElements, row.noQuirks)
	}
}

func TestQuirksModeBodyAndHTMLFillViewport(t *testing.T) {
	testQuirksRows(t, quirksViewportFillRows)
}

func TestQuirksModeListItemEndMarginStrut(t *testing.T) {
	testQuirksRows(t, quirksListItemMarginRows)
}

func TestQuirksModePercentageBlockSize(t *testing.T) {
	testQuirksRows(t, quirksPercentageRows)
}

func TestQuirksModeLinePercentageBlockSize(t *testing.T) {
	testQuirksRows(t, quirksLinePercentageRows)
}

func TestQuirksModeGridRowContribution(t *testing.T) {
	testQuirksRows(t, quirksGridRowRows)
}

func TestQuirksModeEmptyTableBlockSize(t *testing.T) {
	testQuirksRows(t, quirksEmptyTableRows)
}

func TestQuirksModeCaptionPercentageBlockSize(t *testing.T) {
	testQuirksRows(t, quirksCaptionRows)
}

// limitedQuirksDoctype puts a document in limited-quirks mode.
const limitedQuirksDoctype = `<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Transitional//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd">`

// limitedQuirksLineRects is what Chrome 159 gives, in limited-quirks mode, for
// the pages of quirksLinePercentageRows whose only line has nothing but an
// atomic inline shorter than the strut, in a block of auto height: the line
// has no strut.
var limitedQuirksLineRects = map[string]string{
	`<body><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span>`:                       `html=0,0 800x16 body=8,8 784x0 t=8,8 5x0`,
	`<body style="padding:50px"><span id=t style="display:inline-block;height:100%;width:5px;vertical-align:top"></span>`: `html=0,0 800x116 body=8,8 784x100 t=58,58 5x0`,
	`<body><div><span id=t style="display:inline-block;height:50%;width:5px;vertical-align:top"></span></div>`:            `html=0,0 800x16 body=8,8 784x0 t=8,8 5x0`,
	`<body><div><canvas id=t width=10 height=10 style="min-height:50%;vertical-align:top"></canvas></div>`:                `html=0,0 800x26 body=8,8 784x10 t=8,8 10x10`,
}

// Limited-quirks mode has only the line-height quirk: percentages and the
// viewport fill are those of no-quirks mode (both ask Document::InQuirksMode).
// So a page of these rows lays out as in no-quirks mode, except one whose line
// the line-height quirk changes: those are in limitedQuirksLineRects. The rest
// of that quirk is in testLineHeightQuirkRows.
func TestLimitedQuirksModeLaysOutAsNoQuirks(t *testing.T) {
	for _, rows := range [][]quirksRow{quirksViewportFillRows, quirksListItemMarginRows, quirksPercentageRows, quirksLinePercentageRows, quirksGridRowRows, quirksEmptyTableRows, quirksCaptionRows} {
		for _, row := range rows {
			want, ok := limitedQuirksLineRects[row.page]
			if !ok {
				want = row.noQuirks
			}
			checkQuirksPage(t, "limited-quirks", limitedQuirksDoctype, row.page, quirksRowElements, want)
		}
	}
}

// An <iframe srcdoc> document is in no-quirks mode whatever its doctype, and
// whatever the mode of the document that holds it: Blink locks its mode
// (HTMLDocument::HTMLDocument, core/html/html_document.cc:71-74 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 159: the outer document
// is BackCompat, the inner one CSS1Compat.
func TestQuirksModeIsNotThatOfASrcdocDocument(t *testing.T) {
	doc, err := html.Parse(`<iframe id=i srcdoc="<p>x"></iframe>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	NewLayoutEngine(800, 600).Layout(doc)
	if !doc.InQuirksMode() {
		t.Errorf("outer document: %v, want quirks", doc.GetCompatibilityMode())
	}
	inner := CurrentContentDocument(doc.Root.ElementByID("i"), doc.BaseDir)
	if inner == nil {
		t.Fatal("the iframe has no content document")
	}
	if !inner.IsSrcdocDocument() || !inner.InNoQuirksMode() {
		t.Errorf("srcdoc document: srcdoc %v, %v, want no quirks", inner.IsSrcdocDocument(), inner.GetCompatibilityMode())
	}
}
