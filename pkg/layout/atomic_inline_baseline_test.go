package layout

import (
	"strings"
	"testing"
)

// An atomic inline exports its own baseline only when its writing mode
// equals the line's, and a baseline of 0 (at its block-start) is a real
// one, not "none". Mirrors LogicalBoxFragment::BaselineMetrics
// (logical_box_fragment.cc:14-83), which reads std::optional FirstBaseline /
// LastBaseline, both nullopt unless IsWritingModeEqual
// (logical_box_fragment.h:28-31, :42-70 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Each case puts #c on a line
// after an Ahem "X" and a 30px inline-block in wrapper #w; want is #c's
// offset from #w and #w's size, from Chrome headless. A last baseline of 0
// is real too: BoxFragmentBuilder::last_baseline_ is optional
// (box_fragment_builder.h:620-636), set by every line box with content
// (block_layout_algorithm.cc:3700-3730 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAtomicInlineBaseline(t *testing.T) {
	cases := []struct {
		name, wStyle, child   string
		dx, dy, width, height float64
	}{
		{"vertical-lr inline-block in a vertical-rl line synthesizes",
			"height:100px;writing-mode:vertical-rl",
			`<div id="c" style="display:inline-block;writing-mode:vertical-lr;inline-size:40px;block-size:20px">X</div>`,
			5, 10, 30, 100},
		{"vertical-rl inline-block in a vertical-rl line keeps its baseline",
			"height:100px;writing-mode:vertical-rl",
			`<div id="c" style="display:inline-block;writing-mode:vertical-rl;inline-size:40px;block-size:20px">X</div>`,
			0, 10, 30, 100},
		{"vertical-rl inline-block in a vertical-lr line synthesizes",
			"height:100px;writing-mode:vertical-lr",
			`<div id="c" style="display:inline-block;writing-mode:vertical-rl;inline-size:40px;block-size:20px">X</div>`,
			5, 10, 30, 100},
		{"horizontal inline-block whose only line puts its last baseline at 0",
			"width:100px",
			`<div id="c" style="display:inline-block;width:40px;height:20px"><div style="font-size:0;line-height:0">X</div></div>`,
			10, 30, 100, 50},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := layoutRootTestHTML(t, `<!DOCTYPE html><style>body{margin:0;font:10px/10px Ahem}</style>`+
				`<div id="w" style="`+c.wStyle+`">X<span style="display:inline-block;block-size:30px"></span>`+c.child+`</div>`)
			w, cb := findBoxByID(r, "w"), findBoxByID(r, "c")
			if w == nil || cb == nil {
				t.Fatal("no #w or #c box")
			}
			if dx, dy := cb.X-w.X, cb.Y-w.Y; dx != c.dx || dy != c.dy {
				t.Errorf("#c at (%v, %v), want (%v, %v)", dx, dy, c.dx, c.dy)
			}
			if w.Width != c.width || w.Height != c.height {
				t.Errorf("#w %vx%v, want %vx%v", w.Width, w.Height, c.width, c.height)
			}
		})
	}
}

// The block margins of an atomic inline that has no baseline of its own count
// on a central baseline as on an alphabetic one: the margin box is centred on
// it, half of its size to the line-under side and the rest to the line-over
// side in LayoutUnits, or for a button (InlineBlockBaselineEdge content-box)
// the content box is, with the edges around it on their own line sides. A
// margin that is negative takes from the line's extent, also below a baseline
// of the box's own. Mirrors LogicalBoxFragment::BaselineMetrics
// (logical_box_fragment.cc:36-83 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Each case puts #b before an Ahem "X" on a line; want is the line's block
// container's size, then the offsets of #b and of the X in it, from Chrome
// 159's getBoundingClientRect.
func TestAtomicInlineMarginsAroundBaseline(t *testing.T) {
	type sizes struct{ width, height, bx, by, tx, ty float64 }
	for _, c := range []struct {
		// The writing modes the row holds in.
		writingModes, child string
		want                sizes
	}{
		{"vertical-lr vertical-rl", `<u id=b style="margin:0 9px 0 4px"></u>`, sizes{33, 100, 4, 0, 11.5, 20}},
		{"vertical-lr vertical-rl", `<u id=b style="margin:0 -6px 0 0"></u>`, sizes{14, 100, 0, 0, 2, 20}},
		{"vertical-lr vertical-rl", `<u id=b style="margin:0 0 0 -30px"></u>`, sizes{10, 100, -20, 0, 0, 20}},
		{"vertical-lr vertical-rl", `<u id=b style="width:15px;margin-right:4px"></u>`, sizes{19, 100, 0, 0, 4.5, 20}},
		{"vertical-lr vertical-rl", `<u id=b style="width:15.015625px;margin-right:4px"></u>`, sizes{19.015625, 100, 0, 0, 4.5, 20}},
		{"vertical-lr vertical-rl", `<u id=b style="vertical-align:top;margin:0 9px 0 4px"></u>`, sizes{33, 100, 4, 0, 23, 20}},
		{"vertical-lr vertical-rl", `<u id=b style="vertical-align:super;margin-left:10px"></u>`, sizes{30, 100, 10, 0, 5.671875, 20}},
		{"vertical-lr vertical-rl", `<canvas id=b style="margin:0 9px 0 4px"></canvas>`, sizes{33, 100, 4, 0, 11.5, 20}},
		{"vertical-lr vertical-rl", `<button id=b style="margin:0 9px 0 4px"></button>`, sizes{33, 100, 4, 0, 9, 20}},
		{"vertical-lr vertical-rl", `<button id=b style="padding:0 7px 0 2px;margin:0 -3px 0 5px"></button>`, sizes{22, 100, 5, 0, 7.5, 20}},
		{"vertical-lr vertical-rl", `<button id=b style="border:solid;border-width:0 1px 0 4px;margin-right:9px"></button>`, sizes{29, 100, 0, 0, 6.5, 20}},
		{"vertical-lr vertical-rl", `<button id=b style="width:9px;box-sizing:border-box;border:solid;border-width:0 7px 0 3px;margin-right:4px"></button>`, sizes{16, 100, 2, 0, 0, 20}},
		// The border-box edge is internal: the numbers are those of an
		// <input type=range> of the same size, which Chrome gives it
		// (RangeInputType::AdjustStyle, range_input_type.cc:297 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"vertical-lr vertical-rl", `<u id=b style="-internal-inline-block-baseline-edge:border-box;margin:0 9px 0 4px"></u>`, sizes{33, 100, 4, 0, 9, 20}},
		{"vertical-lr vertical-rl", `<u id=b style="-internal-inline-block-baseline-edge:border-box;margin:0 -6px 0 0"></u>`, sizes{15, 100, 0, 0, 5, 20}},
		{"vertical-lr vertical-rl", `<u id=b style="-internal-inline-block-baseline-edge:border-box;width:15px;margin-right:4px"></u>`, sizes{19, 100, 0, 0, 2.5, 20}},
		// Under a shifted parent, and with a baseline of its own or not.
		{"vertical-lr vertical-rl", `<em style="vertical-align:super"><u id=b style="margin:0 9px 0 4px"></u></em>`, sizes{33, 100, 4, 0, 7.171875, 20}},
		{"vertical-lr vertical-rl", `<u id=b style="overflow:hidden;margin:0 9px 0 4px">X</u>`, sizes{33, 100, 4, 0, 11.5, 20}},
		{"vertical-lr", `<u id=b style="margin:0 9px 0 4px">X</u>`, sizes{33, 100, 4, 0, 4, 20}},
		{"vertical-lr", `<u id=b style="margin:0 -18px 0 -18px">X</u>`, sizes{10, 100, 0, 0, 0, 20}},
		{"vertical-rl", `<u id=b style="margin:0 9px 0 4px">X</u>`, sizes{33, 100, 4, 0, 14, 20}},
		{"vertical-rl", `<u id=b style="margin:0 -18px 0 -18px">X</u>`, sizes{10, 100, -10, 0, 0, 20}},
		{"vertical-lr;text-orientation:sideways", `<u id=b style="margin:0 9px 0 4px"></u>`, sizes{35, 100, 6, 0, 0, 20}},
		{"horizontal-tb", `<u id=b style="margin:9px 0 4px"></u>`, sizes{30, 100, 0, 9, 20, 25}},
		{"horizontal-tb", `<u id=b style="margin:0 0 -18px">X</u>`, sizes{30, 100, 0, 0, 20, 0}},
		{"sideways-lr", `<u id=b style="margin:0 -18px 0 0">X</u>`, sizes{10, 100, 0, 80, 0, 70}},
		// In a ruby base or annotation. A vertical-align length moves the box
		// toward line-over and the line's height counts it there
		// (InlineLayoutStateStack::ApplyBaselineShift,
		// inline_box_state.cc:1306-1314, :1349-1352 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"vertical-lr vertical-rl", `<ruby>A<u id=b style="margin-right:-6px"></u><rt>xy</rt></ruby>`, sizes{25, 100, 0, 10, 2, 30}},
		{"vertical-lr vertical-rl", `<ruby>A<u id=b style="margin-left:-6px"></u><rt>xy</rt></ruby>`, sizes{19, 100, -6, 10, 2, 30}},
		{"vertical-lr vertical-rl", `<ruby>A<u id=b style="vertical-align:4px"></u><rt>xy</rt></ruby>`, sizes{25, 100, 0, 10, 1, 30}},
		{"vertical-lr vertical-rl", `<ruby>A<u id=b style="vertical-align:bottom;margin:0 -30px 0 0"></u><rt>xy</rt></ruby>`, sizes{25, 100, 0, 10, 0, 30}},
		{"vertical-lr vertical-rl", `<ruby>A<u id=b style="vertical-align:bottom;margin:0 0 0 -30px"></u><rt>xy</rt></ruby>`, sizes{15, 100, -30, 10, 0, 30}},
		{"vertical-lr vertical-rl", `<ruby>A<button id=b style="margin-right:-6px"></button><rt>xy</rt></ruby>`, sizes{25, 100, 0, 10, 5, 30}},
		{"vertical-lr vertical-rl", `<ruby>A<button id=b style="margin-left:-6px"></button><rt>xy</rt></ruby>`, sizes{20, 100, -5, 10, 0, 30}},
		{"vertical-lr vertical-rl", `<ruby>ABCDEF<rt>x<u id=b style="vertical-align:4px"></u></rt></ruby>`, sizes{30, 100, 10, 22.5, 0, 60}},
		{"vertical-lr vertical-rl", `<ruby>ABCDEF<rt>x<u id=b style="vertical-align:4px;margin:0 -30px 0 0"></u></rt></ruby>`, sizes{41, 100, 21, 22.5, 0, 60}},
		{"vertical-lr vertical-rl", `<ruby>ABCDEF<rt>x<u id=b style="vertical-align:4px;margin:0 0 0 -30px"></u></rt></ruby>`, sizes{34, 100, 10, 22.5, 0, 60}},
		{"sideways-rl", `<ruby>A<u id=b style="margin-right:-6px"></u><rt>xy</rt></ruby>`, sizes{27, 100, 2, 10, 0, 30}},
		{"sideways-rl", `<ruby>A<u id=b style="vertical-align:4px"></u><rt>xy</rt></ruby>`, sizes{31, 100, 6, 10, 0, 30}},
		{"horizontal-tb", `<ruby>A<u id=b style="margin-top:-6px"></u><rt>xy</rt></ruby>`, sizes{40, 100, 10, 5, 30, 17}},
		{"horizontal-tb", `<ruby>A<u id=b style="vertical-align:4px"></u><rt>xy</rt></ruby>`, sizes{40, 100, 10, 5, 30, 21}},
		{"horizontal-tb", `<ruby>A<u id=b style="vertical-align:bottom;margin-top:-30px"></u><rt>xy</rt></ruby>`, sizes{40, 100, 10, 5, 30, 15}},
		// A button is an atomic inline with display:inline too.
		{"horizontal-tb", `<button id=b style="display:inline;width:auto;height:auto;margin:4px 9px 3px 5px">X</button>`, sizes{34, 100, 5, 4, 24, 6}},
		{"horizontal-tb", `<button id=b style="display:inline;width:auto;height:auto;padding:2px 7px 4px 3px;margin:1px 2px">X</button>`, sizes{34, 100, 2, 1, 24, 5}},
		{"horizontal-tb", `<button id=b style="display:inline;margin:4px 9px 3px 5px"></button>`, sizes{44, 100, 5, 4, 34, 16}},
		{"horizontal-tb", `<button id=b style="display:inline;margin:-3px -6px 0 0"></button>`, sizes{24, 100, 0, -3, 14, 9}},
		{"sideways-rl", `<button id=b style="display:inline;width:auto;height:auto;margin:4px 9px 3px 5px">X</button>`, sizes{24, 100, 5, 4, 3, 17}},
		{"sideways-rl", `<button id=b style="display:inline;width:auto;height:auto;padding:2px 7px 4px 3px;margin:1px 2px">X</button>`, sizes{24, 100, 2, 1, 3, 18}},
		{"sideways-rl", `<button id=b style="display:inline;margin:4px 9px 3px 5px"></button>`, sizes{34, 100, 5, 4, 3, 27}},
		{"sideways-rl", `<button id=b style="display:inline;margin:-3px -6px 0 0"></button>`, sizes{16, 100, 2, -3, 0, 17}},
	} {
		for _, writingMode := range strings.Fields(c.writingModes) {
			t.Run(writingMode+" "+c.child, func(t *testing.T) {
				r := layoutRootTestHTML(t, `<!DOCTYPE html><style>body{margin:0}#w{font:10px/10px Ahem;width:max-content;height:100px}`+
					`u{display:inline-block}#b{width:20px;height:20px}button{contain:layout;border:0;padding:0;font:inherit}</style>`+
					`<div id=w style="writing-mode:`+writingMode+`">`+c.child+`<i id=t>X</i></div>`)
				w, b, x := mustFindBox(t, r, "w"), mustFindBox(t, r, "b"), mustFindBox(t, r, "t")
				if got := (sizes{w.Width, w.Height, b.X - w.X, b.Y - w.Y, x.X - w.X, x.Y - w.Y}); got != c.want {
					t.Errorf("got %+v, want %+v", got, c.want)
				}
			})
		}
	}
}
