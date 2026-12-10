package layout

import "testing"

// baselineMarker is a 10x10 empty inline-block. Its baseline is its bottom
// edge, so its top is 10px above the line's baseline: it shows where the
// baseline is.
const baselineMarker = `<span id="m" style="display:inline-block;width:10px;height:10px"></span>`

// TestApplyBaselineShift: vertical-align moves an inline box or an atomic
// inline and its line with it. Blink applies each box's vertical-align when
// the box closes (blink::InlineLayoutStateStack::ApplyBaselineShift,
// third_party/blink/renderer/core/layout/inline/inline_box_state.cc:1141-1354
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the box's metrics move by the
// shift before they are united into the parent's (EndBoxState, :459-479), and
// the items of the box move with them (LogicalLineItems::
// MoveInBlockDirection). text-top / text-bottom wait for the parent box to
// close and top / bottom for the nearest top / bottom ancestor or the line,
// whose size they need (MetricsForTopAndBottomAlign, :1379-1438). An atomic
// inline is a box of its own (LogicalLineBuilder::PlaceAtomicInline,
// logical_line_builder.cc:466-504).
//
// Each case is laid out in a 400px `font: 16px/1 Ahem` block #c, whose strut
// is 13 above and 3 below the alphabetic baseline (8 and 8 around the central
// baseline in vertical writing modes). The expected rects are Chrome
// 157.0.8103.52's getBoundingClientRect() values for the same markup, and
// every case checks the line's size (#c, or #d for a vertical block) together
// with where its content is: #m is baselineMarker. An element with no box
// fragment of its own is measured by its first text fragment.
func TestApplyBaselineShift(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		{"ib-len10", `x<span id="a" style="display:inline-block;width:10px;height:20px;vertical-align:10px"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 33}, "a": {16, 0, 10, 20}, "m": {26, 20, 10, 10}}},
		{"ib-len-10", `x<span id="a" style="display:inline-block;width:10px;height:20px;vertical-align:-10px"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 23}, "a": {16, 3, 10, 20}, "m": {26, 3, 10, 10}}},
		{"ib-pct", `x<span id="a" style="display:inline-block;width:10px;height:20px;vertical-align:50%;line-height:20px"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 33}, "a": {16, 0, 10, 20}, "m": {26, 20, 10, 10}}},
		{"ib-sub", `x<span id="a" style="display:inline-block;width:10px;height:20px;vertical-align:sub"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 20}, "a": {16, 0, 10, 20}, "m": {26, 5.8125, 10, 10}}},
		{"ib-super", `x<span id="a" style="display:inline-block;width:10px;height:20px;vertical-align:super"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 29.328125}, "a": {16, 0, 10, 20}, "m": {26, 16.328125, 10, 10}}},
		{"ib-middle", `x<span id="a" style="display:inline-block;width:10px;height:40px;vertical-align:middle"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {16, 0, 10, 40}, "m": {26, 16.40625, 10, 10}}},
		{"ib-texttop", `x<span id="a" style="display:inline-block;width:10px;height:40px;vertical-align:text-top"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {16, 0, 10, 40}, "m": {26, 3, 10, 10}}},
		{"ib-textbottom", `x<span id="a" style="display:inline-block;width:10px;height:40px;vertical-align:text-bottom"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {16, 0, 10, 40}, "m": {26, 27, 10, 10}}},
		{"span-len10", `x<span id="a" style="vertical-align:10px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 26}, "a": {16, 0, 16, 16}, "m": {32, 13, 10, 10}}},
		{"span-len-10", `x<span id="a" style="vertical-align:-10px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 26}, "a": {16, 10, 16, 16}, "m": {32, 3, 10, 10}}},
		{"span-sub", `x<span id="a" style="vertical-align:sub">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 20.1875}, "a": {16, 4.1875, 16, 16}, "m": {32, 3, 10, 10}}},
		{"span-super", `x<span id="a" style="vertical-align:super">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 22.328125}, "a": {16, 0, 16, 16}, "m": {32, 9.328125, 10, 10}}},
		{"span-middle", `x<span id="a" style="vertical-align:middle;font-size:32px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "a": {16, 0, 32, 32}, "m": {48, 12.40625, 10, 10}}},
		{"span-len-ib", `x<span style="vertical-align:10px"><span id="a" style="display:inline-block;width:10px;height:20px;"></span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 33}, "a": {16, 0, 10, 20}, "m": {26, 20, 10, 10}}},
		{"span-len-ib-len", `x<span style="vertical-align:10px"><span id="a" style="display:inline-block;width:10px;height:20px;vertical-align:5px"></span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 38}, "a": {16, 0, 10, 20}, "m": {26, 25, 10, 10}}},
		{"ib-len-margin", `x<span id="a" style="display:inline-block;width:10px;height:20px;vertical-align:10px;margin:3px 0 4px"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {16, 3, 10, 20}, "m": {26, 27, 10, 10}}},
		{"ib-bottom-tall", `x<span id="a" style="display:inline-block;width:10px;height:40px;vertical-align:bottom"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {16, 0, 10, 40}, "m": {26, 27, 10, 10}}},
		{"ib-top-tall", `x<span id="a" style="display:inline-block;width:10px;height:40px;vertical-align:top"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {16, 0, 10, 40}, "m": {26, 3, 10, 10}}},
		{"span-bottom-tall", `x<span id="a" style="vertical-align:bottom;font-size:32px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "a": {16, 0, 32, 32}, "m": {48, 19, 10, 10}}},
		{"vrl-ib-len10", `<div style="writing-mode:vertical-rl;height:200px">x<span id="a" style="display:inline-block;width:20px;height:10px;vertical-align:10px"></span>` + baselineMarker + `</div>`, map[string]fragRect{"c": {0, 0, 400, 200}, "a": {8, 16, 20, 10}, "m": {3, 26, 10, 10}}},
		{"nest-len", `x<span id="a" style="vertical-align:10px">X<span id="b" style="vertical-align:5px">Y</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 31}, "a": {16, 5, 16, 16}, "b": {32, 0, 16, 16}, "m": {48, 18, 10, 10}}},
		{"nest-super-sub", `x<span id="a" style="vertical-align:super">X<span id="b" style="vertical-align:sub">Y</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 22.328125}, "a": {16, 0, 16, 16}, "b": {32, 4.1875, 16, 16}, "m": {48, 9.328125, 10, 10}}},
		{"nest-top-in-len", `x<span id="a" style="vertical-align:10px">X<span id="b" style="vertical-align:top;font-size:32px">Y</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "a": {16, 0, 16, 16}, "b": {32, -10, 32, 32}, "m": {64, 13, 10, 10}}},
		{"len-in-top", `x<span id="a" style="vertical-align:top;font-size:32px">X<span id="b" style="vertical-align:10px;font-size:16px">Y</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "a": {16, 0, 32, 32}, "b": {48, 3, 16, 16}, "m": {64, 3, 10, 10}}},
		{"lh-shift", `x<span id="a" style="vertical-align:10px;line-height:40px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {16, 12, 16, 16}, "m": {32, 25, 10, 10}}},
		{"lh-pct", `x<span id="a" style="vertical-align:50%;line-height:40px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 48}, "a": {16, 12, 16, 16}, "m": {32, 35, 10, 10}}},
		{"lh-middle", `x<span id="a" style="vertical-align:middle;line-height:40px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {16, 12, 16, 16}, "m": {32, 16.40625, 10, 10}}},
		{"empty-bg", `x<span id="a" style="vertical-align:20px;background:lime"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 36}, "a": {16, 0, 0, 16}, "m": {16, 23, 10, 10}}},
		{"empty-culled", `x<span id="a" style="vertical-align:20px"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 36}, "m": {16, 23, 10, 10}}},
		{"empty-bg-super-big", `x<span id="a" style="vertical-align:super;font-size:32px;background:lime"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 35.328125}, "a": {16, 0, 0, 32}, "m": {16, 22.328125, 10, 10}}},
		{"span-texttop", `x<span id="a" style="vertical-align:text-top;font-size:32px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "a": {16, 0, 32, 32}, "m": {48, 3, 10, 10}}},
		{"span-textbottom", `x<span id="a" style="vertical-align:text-bottom;font-size:32px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "a": {16, 0, 32, 32}, "m": {48, 19, 10, 10}}},
		{"span-top-tall", `x<span id="a" style="vertical-align:top;font-size:32px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "a": {16, 0, 32, 32}, "m": {48, 3, 10, 10}}},
		{"top-and-bottom", `x<span id="a" style="display:inline-block;width:10px;height:40px;vertical-align:top"></span><span id="b" style="display:inline-block;width:10px;height:30px;vertical-align:bottom"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {16, 0, 10, 40}, "b": {26, 10, 10, 30}, "m": {36, 3, 10, 10}}},
		{"top-bg-child", `x<span id="a" style="vertical-align:top"><span id="b" style="background:lime;font-size:32px">Y</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "b": {16, 0, 32, 32}, "m": {48, 16, 10, 10}}},
		{"top-culled-child", `x<span id="a" style="vertical-align:top"><span id="b" style="font-size:32px">Y</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "b": {16, 0, 32, 32}, "m": {48, 3, 10, 10}}},
		{"cont-line", `<span id="a" style="font-size:32px">a<br></span><span id="b">b</span>`, map[string]fragRect{"c": {0, 0, 400, 48}, "a": {0, 0, 32, 32}, "b": {0, 32, 16, 16}}},
		{"cont-shift", `<span style="vertical-align:10px">a<br><span id="a">b</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 52}, "a": {0, 26, 16, 16}, "m": {16, 39, 10, 10}}},
		{"flex-baseline", `<div style="display:flex;align-items:baseline"><div><span id="a">x</span><span id="i" style="display:inline-block;width:10px;height:40px;vertical-align:bottom"></span></div><div><span id="b">y</span></div></div>`, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {0, 24, 16, 16}, "i": {16, 0, 10, 40}, "b": {26, 24, 16, 16}}},
		{"flex-item-va", `<div style="display:flex;align-items:baseline"><span id="a" style="vertical-align:20px">x</span><div><span id="b">y</span></div></div>`, map[string]fragRect{"c": {0, 0, 400, 16}, "a": {0, 0, 16, 16}, "b": {16, 0, 16, 16}}},
		{"td-middle", `<table cellspacing="0" cellpadding="0"><tr><td style="vertical-align:baseline"><span id="a">x</span><span id="i" style="display:inline-block;width:10px;height:40px;vertical-align:middle"></span></td><td style="vertical-align:baseline"><span id="b">y</span></td></tr></table>`, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {0, 13.40625, 16, 16}, "i": {16, 0, 10, 40}, "b": {26, 13.40625, 16, 16}}},
		{"td-bottom-root", `<table cellspacing="0" cellpadding="0"><tr><td style="vertical-align:bottom"><span id="a">x</span><span id="i" style="display:inline-block;width:10px;height:40px;"></span>` + baselineMarker + `</td></tr></table>`, map[string]fragRect{"c": {0, 0, 400, 43}, "a": {0, 27, 16, 16}, "i": {16, 0, 10, 40}, "m": {26, 30, 10, 10}}},
		{"vrl-span-len10", `<div id="d" style="writing-mode:vertical-rl;height:200px">x<span id="a" style="vertical-align:10px">X</span>` + baselineMarker + `</div>`, map[string]fragRect{"c": {0, 0, 400, 200}, "d": {0, 0, 26, 200}, "a": {10, 16, 16, 16}, "m": {3, 32, 10, 10}}},
		{"vlr-ib-len10", `<div id="d" style="writing-mode:vertical-lr;height:200px">x<span id="a" style="display:inline-block;width:20px;height:10px;vertical-align:10px"></span>` + baselineMarker + `</div>`, map[string]fragRect{"c": {0, 0, 400, 200}, "d": {0, 0, 28, 200}, "a": {8, 16, 20, 10}, "m": {3, 26, 10, 10}}},
		{"vlr-span-sub", `<div id="d" style="writing-mode:vertical-lr;height:200px">x<span id="a" style="vertical-align:sub">X</span>` + baselineMarker + `</div>`, map[string]fragRect{"c": {0, 0, 400, 200}, "d": {0, 0, 20.1875, 200}, "a": {0, 16, 16, 16}, "m": {7.1875, 32, 10, 10}}},
		{"vlr-ib-bottom", `<div id="d" style="writing-mode:vertical-lr;height:200px">x<span id="a" style="display:inline-block;width:40px;height:10px;vertical-align:bottom"></span>` + baselineMarker + `</div>`, map[string]fragRect{"c": {0, 0, 400, 200}, "d": {0, 0, 40, 200}, "a": {0, 16, 40, 10}, "m": {3, 26, 10, 10}}},
		{"vrl-ib-bottom", `<div id="d" style="writing-mode:vertical-rl;height:200px">x<span id="a" style="display:inline-block;width:40px;height:10px;vertical-align:bottom"></span>` + baselineMarker + `</div>`, map[string]fragRect{"c": {0, 0, 400, 200}, "d": {0, 0, 40, 200}, "a": {0, 16, 40, 10}, "m": {3, 26, 10, 10}}},
		{"vrl-ib-middle", `<div id="d" style="writing-mode:vertical-rl;height:200px">x<span id="a" style="display:inline-block;width:40px;height:10px;vertical-align:middle"></span>` + baselineMarker + `</div>`, map[string]fragRect{"c": {0, 0, 400, 200}, "d": {0, 0, 40, 200}, "a": {0, 16, 40, 10}, "m": {8.59375, 26, 10, 10}}},
		{"vrl-span-texttop", `<div id="d" style="writing-mode:vertical-rl;height:200px">x<span id="a" style="vertical-align:text-top;font-size:32px">X</span>` + baselineMarker + `</div>`, map[string]fragRect{"c": {0, 0, 400, 200}, "d": {0, 0, 32, 200}, "a": {0, 16, 32, 32}, "m": {19, 48, 10, 10}}},
		{"sub-ib", `x<span style="vertical-align:sub"><span id="a" style="display:inline-block;width:10px;height:20px;"></span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 23}, "a": {16, 0, 10, 20}, "m": {26, 5.8125, 10, 10}}},
		{"two-lines", `x<br><span id="a" style="vertical-align:10px">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 42}, "a": {0, 16, 16, 16}, "m": {16, 29, 10, 10}}},
		{"span-middle-same", `x<span id="a" style="vertical-align:middle">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 17.40625}, "a": {16, 0, 16, 16}, "m": {32, 4.40625, 10, 10}}},
		{"bottom-in-lh", `x<span style="line-height:40px"><span id="a" style="display:inline-block;width:10px;height:50px;vertical-align:bottom"></span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 50}, "a": {16, 0, 10, 50}, "m": {26, 25, 10, 10}}},
		{"bottom-in-top", `x<span id="a" style="vertical-align:top">X<span id="b" style="display:inline-block;width:10px;height:40px;vertical-align:bottom"></span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 40}, "a": {16, 24, 16, 16}, "b": {32, 0, 10, 40}, "m": {42, 3, 10, 10}}},
		{"pct-normal", `x<span id="a" style="vertical-align:50%;line-height:normal">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 24}, "a": {16, 0, 16, 16}, "m": {32, 11, 10, 10}}},
		{"texttop-ib-in-big", `x<span style="font-size:32px">X<span id="a" style="display:inline-block;width:10px;height:10px;vertical-align:text-top"></span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "a": {48, 0, 10, 10}, "m": {58, 16, 10, 10}}},
		{"rtl-span", `x<bdo dir="rtl" id="a" style="vertical-align:10px">XY</bdo>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 26}, "a": {16, 0, 32, 16}, "m": {48, 13, 10, 10}}},
		{"super-span-bg", `x<span id="a" style="vertical-align:super;background:lime">X</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 22.328125}, "a": {16, 0, 16, 16}, "m": {32, 9.328125, 10, 10}}},
		{"len-span-bg-lh3", `<div style="line-height:3">x<span id="a" style="vertical-align:10px;background:lime">X</span>` + baselineMarker + `</div>`, map[string]fragRect{"c": {0, 0, 400, 58}, "a": {16, 16, 16, 16}, "m": {32, 29, 10, 10}}},
		{"cont-strut", `<span style="font-size:32px">a<br><span id="a" style="font-size:16px">b</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 64}, "a": {0, 45, 16, 16}, "m": {16, 48, 10, 10}}},
		{"cont-strut-lh", `<span style="line-height:40px">a<br><span id="a" style="line-height:16px">b</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 80}, "a": {0, 52, 16, 16}, "m": {16, 55, 10, 10}}},
		{"cont-close-only", `<span style="font-size:32px">a<br></span><span id="a">b</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 48}, "a": {0, 32, 16, 16}, "m": {16, 35, 10, 10}}},
		{"cont-super", `<span style="vertical-align:super">a<br><span id="a">b</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 44.65625}, "a": {0, 22.328125, 16, 16}, "m": {16, 31.65625, 10, 10}}},
		{"ib-in-span-bg", `x<span id="a" style="background:lime;vertical-align:top;font-size:32px"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "a": {16, 0, 0, 32}, "m": {16, 3, 10, 10}}},
		{"ib-baseline-in-top", `x<span id="a" style="vertical-align:top"><span id="b" style="display:inline-block;width:10px;height:40px"></span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 43}, "b": {16, 0, 10, 40}, "m": {26, 3, 10, 10}}},
		{"pad-top-child", `x<span id="a" style="vertical-align:top"><span id="b" style="padding:5px 0;font-size:32px">Y</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "b": {16, 0, 32, 32}, "m": {48, 16, 10, 10}}},
		{"border-top-child", `x<span id="a" style="vertical-align:top"><span id="b" style="border:5px solid;border-width:5px 0;font-size:32px">Y</span></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "b": {16, -5, 32, 42}, "m": {48, 16, 10, 10}}},
		{"texttop-pending-bg", `x<span id="a" style="vertical-align:text-top;background:lime;font-size:32px">X</span><span id="b" style="display:inline-block;width:10px;height:50px;vertical-align:bottom"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 50}, "a": {16, 18, 32, 32}, "b": {48, 0, 10, 50}, "m": {58, 21, 10, 10}}},
		{"br-close-border", `<span style="border:solid lime;border-width:0 5px">a<br></span><span id="b">b</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 32}, "b": {0, 16, 16, 16}, "m": {16, 19, 10, 10}}},
		{"wrap-close", `<div style="width:80px"><span style="font-size:32px">aa </span><span id="a">bbbbb</span></div>`, map[string]fragRect{"c": {0, 0, 400, 48}, "a": {0, 32, 80, 16}}},
		{"pre-newline-close", `<span style="white-space:pre;font-size:32px">a
</span><span id="b">b</span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 48}, "b": {0, 32, 16, 16}, "m": {16, 35, 10, 10}}},
		{"td-top-root", `<table cellspacing="0" cellpadding="0"><tr><td style="vertical-align:top"><span id="a">x</span><span id="i" style="display:inline-block;width:10px;height:40px"></span>` + baselineMarker + `</td></tr></table>`, map[string]fragRect{"c": {0, 0, 400, 43}, "a": {0, 27, 16, 16}, "i": {16, 0, 10, 40}, "m": {26, 30, 10, 10}}},
		{"neg-margin-ib", `x<span id="a" style="display:inline-block;width:10px;height:20px;margin-top:-30px"></span>` + baselineMarker, map[string]fragRect{"c": {0, 0, 400, 16}, "a": {16, -7, 10, 20}, "m": {26, 3, 10, 10}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectRubyRects(t, tc.body, tc.want)
		})
	}
}
