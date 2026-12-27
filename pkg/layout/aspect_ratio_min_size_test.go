package layout

import (
	"strings"
	"testing"
)

// ratioMinSizePage is a page with body, its text 10px square letters and an
// <i> a block 20px wide and 30px high.
func ratioMinSizePage(body string) string {
	return `<!DOCTYPE html><style>body{margin:0;font:10px/10px Ahem}i{display:block;width:20px;height:30px}</style>` + body
}

// The automatic minimum size of a box with an aspect-ratio: the size its
// ratio gives it grows to hold its content, in either axis, unless the box
// scrolls along that axis or has a minimum of its own (css-sizing-4
// #aspect-ratio-minimum; ComputeInlineSizeForFragmentInternal,
// length_utils.cc:572-590, and ComputeBlockSizeForFragmentInternal, :867-895
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Each case lays out a box of
// ratio 1 and compares it with Chrome 159's getBoundingClientRect.
func TestAspectRatioAutomaticMinSize(t *testing.T) {
	const flexRow = `display:flex`
	const flexColumn = `display:flex;flex-direction:column;align-items:flex-start`
	const grid = `display:grid;justify-items:start;align-items:start`
	for _, tc := range []struct {
		name, container, style, content string
		w, h                            float64
	}{
		// The block axis: the width is set, the height comes from the ratio.
		{"text", "", "width:5px;font-size:20px;line-height:20px", "X", 5, 20},
		{"block content", "", "width:5px", "<i></i>", 5, 30},
		{"content smaller than the ratio's size", "", "width:50px", "<i></i>", 50, 50},
		{"content-box padding", "", "width:5px;padding:2px 3px", "<i></i>", 11, 34},
		{"border-box padding", "", "width:5px;padding:2px 3px;box-sizing:border-box", "<i></i>", 6, 34},
		{"overflow hidden", "", "width:5px;overflow:hidden", "<i></i>", 5, 5},
		{"overflow clip", "", "width:5px;overflow:clip", "<i></i>", 5, 30},
		{"min-height 0", "", "width:5px;min-height:0", "<i></i>", 5, 5},
		{"min-height length", "", "width:5px;min-height:8px", "<i></i>", 5, 8},
		{"min-height min-content is the ratio's", "", "width:5px;min-height:min-content", "<i></i>", 5, 5},
		{"max-height length", "", "width:5px;max-height:10px", "<i></i>", 5, 10},
		{"max-height min-content is the ratio's", "", "width:5px;max-height:min-content", "<i></i>", 5, 5},
		{"min-width 0", "", "width:5px;min-width:0", "<i></i>", 5, 30},
		{"height set too", "", "width:5px;height:5px", "<i></i>", 5, 5},
		{"size containment", "", "width:5px;contain:size", "<i></i>", 5, 5},
		{"contain-intrinsic-height", "", "width:5px;contain:size;contain-intrinsic-height:12px", "<i></i>", 5, 12},
		{"percentage child resolves against the ratio's size", "", "width:5px", `<div style="height:200%"></div>`, 5, 10},

		// Containment that is not from the contain property
		// (ComputedStyle::EffectiveContainment, computed_style.h:1674-1701 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"container-type size", "", "width:5px;container-type:size", "<i></i>", 5, 5},
		{"container-type size, height set", "", "height:5px;container-type:size", "<i></i>", 5, 5},
		{"container-type inline-size", "", "width:5px;container-type:inline-size", "<i></i>", 5, 30},
		{"container-type inline-size, height set", "", "height:5px;container-type:inline-size", "<i></i>", 5, 5},
		{"content-visibility hidden", "", "width:5px;content-visibility:hidden", "<i></i>", 5, 5},
		{"content-visibility hidden, height set", "", "height:5px;content-visibility:hidden", "<i></i>", 5, 5},
		{"container-type, contain-intrinsic-size", "", "width:5px;container-type:size;contain-intrinsic-size:8px 12px", "<i></i>", 5, 12},
		{"container-type, contain-intrinsic-size, height set", "", "height:5px;container-type:size;contain-intrinsic-size:8px 12px", "<i></i>", 8, 5},

		// The content's size takes in the floats a new formatting context
		// holds, and an end margin that something keeps inside the box
		// (BlockLayoutAlgorithm::FinishLayout, block_layout_algorithm.cc:
		// 1287-1357 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"float inside", "", "width:5px;display:flow-root", `<i style="float:left"></i>`, 5, 30},
		{"float after content", "", "width:5px;display:flow-root", `<i style="height:10px"></i><i style="float:left"></i>`, 5, 40},
		{"float, abspos box", "position:relative", "position:absolute;width:5px", `<i style="float:left"></i>`, 5, 30},
		{"float, max-height", "", "width:5px;display:flow-root;max-height:10px", `<i style="float:left"></i>`, 5, 10},
		{"float, min-height 0", "", "width:5px;display:flow-root;min-height:0", `<i style="float:left"></i>`, 5, 5},
		{"float of the outer formatting context", "", "width:5px", `<i style="float:left"></i>`, 5, 5},
		{"end margin held by padding", "", "width:5px;padding-bottom:1px", `<i style="margin-bottom:10px"></i>`, 5, 41},
		{"negative end margin held by a border", "", "width:5px;border-bottom:1px solid", `<i style="margin-bottom:-10px"></i>`, 5, 21},
		{"negative end margin larger than the content", "", "width:5px;padding-bottom:1px", `<i style="margin-bottom:-40px"></i>`, 5, 6},
		{"end margin held by clearance", "", "width:5px", `<i></i><i style="float:left"></i><div style="clear:left;margin-bottom:10px"></div>`, 5, 70},
		{"end margin that leaves the box", "", "width:5px", `<i style="margin-bottom:10px"></i>`, 5, 30},
		{"end margin held by padding, min-height 0", "", "width:5px;padding-bottom:1px;min-height:0", `<i style="margin-bottom:10px"></i>`, 5, 6},

		// The inline axis: the height is set, the width comes from the ratio.
		{"inline", "", "height:5px", "<i></i>", 20, 5},
		{"inline, overflow hidden", "", "height:5px;overflow:hidden", "<i></i>", 5, 5},
		{"inline, overflow clip", "", "height:5px;overflow:clip", "<i></i>", 20, 5},
		{"inline, min-width 0", "", "height:5px;min-width:0", "<i></i>", 5, 5},
		{"inline, max-width", "", "height:5px;max-width:10px", "<i></i>", 10, 5},
		{"inline, fit-content", "", "height:5px;width:fit-content", "<i></i>", 20, 5},

		// Vertical writing modes swap the axes.
		{"vertical-rl block axis", "", "writing-mode:vertical-rl;height:5px", "<i></i>", 20, 5},
		{"vertical-rl inline axis", "", "writing-mode:vertical-rl;width:5px", "<i></i>", 5, 30},
		{"vertical-lr min-width 0", "", "writing-mode:vertical-lr;height:5px;min-width:0", "<i></i>", 5, 5},

		// Boxes laid out by their containers.
		{"flex row item", flexRow, "width:5px;align-self:flex-start;flex:none", "<i></i>", 5, 30},
		{"flex row item, min-height 0", flexRow, "width:5px;align-self:flex-start;flex:none;min-height:0", "<i></i>", 5, 5},
		{"flex column item", flexColumn, "width:5px", "<i></i>", 5, 30},
		{"flex column item, height set", flexColumn, "height:5px;flex:none", "<i></i>", 20, 5},
		{"grid item", grid, "width:5px", "<i></i>", 5, 30},
		{"grid item, height set", grid, "height:5px", "<i></i>", 20, 5},
		{"grid item, overflow hidden", grid, "width:5px;overflow:hidden", "<i></i>", 5, 5},
		{"float", "", "float:left;width:5px", "<i></i>", 5, 30},
		{"inline-block, height set", "", "display:inline-block;height:5px", "<i></i>", 20, 5},
		{"abspos", "position:relative", "position:absolute;width:5px", "<i></i>", 5, 30},
		{"abspos, height set", "position:relative", "position:absolute;height:5px", "<i></i>", 20, 5},
		{"abspos, height set, overflow clip", "position:relative", "position:absolute;height:5px;overflow:clip", "<i></i>", 5, 5},

		// Boxes that are containers of another kind.
		{"flex container", "", "width:5px;display:flex", `<i style="flex:none"></i>`, 5, 30},
		{"flex container, stretched text", "", "width:5px;display:flex", "<div>XXX XX</div>", 5, 5},
		{"flex container, text at the start", "", "width:5px;display:flex;align-items:start", "<div>XXX XX</div>", 5, 20},
		{"flex container, wrapping", "", "width:5px;display:flex;flex-wrap:wrap", "<div>XXX XX</div>", 5, 20},
		{"column flex container", "", "width:5px;display:flex;flex-direction:column", `<i style="flex:none"></i>`, 5, 30},
		{"grid container", "", "width:5px;display:grid", "<i></i>", 5, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := layoutRootTestHTML(t, ratioMinSizePage(`<div style="width:200px;`+tc.container+`"><div id="t" style="aspect-ratio:1;`+tc.style+`">`+tc.content+`</div></div>`))
			b := findBoxByID(r, "t")
			if b == nil {
				t.Fatal("no #t box")
			}
			if b.Width != tc.w || b.Height != tc.h {
				t.Errorf("size = %gx%g, want %gx%g (Chrome 159)", b.Width, b.Height, tc.w, tc.h)
			}
		})
	}
}

// A ratio box in a fragmentation context takes the automatic minimum of its
// content over all its fragments (FragmentsTotalBlockSize is
// ComputeBlockSizeForFragment of the consumed and the intrinsic block-size,
// block_layout_algorithm.cc:1401-1407), and is not known to fit in a
// fragmentainer its ratio's size fits in (SetupFragmentBuilderForFragmentation,
// fragmentation_utils.cc:466-486 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Each case is a ratio-1 box
// 5px wide and a box #a after it in columns 100px wide and 20px high; want
// are Chrome 159's getClientRects, relative to the multicol.
func TestAspectRatioAutomaticMinSizeFragmented(t *testing.T) {
	const c50 = `<div style="width:4px;height:50px"></div>`
	const c10 = `<div style="width:4px;height:10px;break-inside:avoid"></div>`
	for _, tc := range []struct {
		name, style, content string
		box, after           string
	}{
		{"content fits in the first column", "", `<div style="height:15px"></div>`, "0,0 5x15", "0,15 100x3"},
		{"broken over three columns", "", c50, "0,0 5x20 | 100,0 5x20 | 200,0 5x10", "200,10 100x3"},
		{"broken between children", "", strings.Repeat(c10, 5), "0,0 5x20 | 100,0 5x20 | 200,0 5x10", "200,10 100x3"},
		{"padding", "padding:2px 3px", c50, "0,0 11x20 | 100,0 11x20 | 200,0 11x14", "200,14 100x3"},
		{"cloned padding", "padding:2px 3px;box-decoration-break:clone", c50, "0,0 11x20 | 100,0 11x20 | 200,0 11x20 | 300,0 11x6", "300,6 100x3"},
		{"ratio's size breaks too", "width:30px", c50, "0,0 30x20 | 100,0 30x20 | 200,0 30x10", "200,10 100x3"},
		{"overflow clip", "overflow:clip", c50, "0,0 5x20 | 100,0 5x20 | 200,0 5x10", "200,10 100x3"},
		{"max-height", "max-height:30px", c50, "0,0 5x20 | 100,0 5x10 | 200,0 5x0", "100,10 100x3"},
		{"border-box max-height", "box-sizing:border-box;padding:2px 3px;max-height:30px", c50, "0,0 6x20 | 100,0 6x10 | 200,0 6x0", "100,10 100x3"},
		{"border-box max-height, cloned padding", "box-sizing:border-box;padding:2px 3px;max-height:30px;box-decoration-break:clone", c50, "0,0 6x20 | 100,0 6x10 | 200,0 6x0", "100,10 100x3"},
		{"border-box max-height below the ratio's size, cloned padding", "box-sizing:border-box;padding:2px 3px;width:40px;max-height:30px;box-decoration-break:clone", c50, "0,0 40x20 | 100,0 40x10 | 200,0 40x0", "100,10 100x3"},
		{"border-box max-height min-content", "box-sizing:border-box;padding:2px 3px;width:30px;max-height:min-content", c50, "0,0 30x20 | 100,0 30x10 | 200,0 30x0", "100,10 100x3"},
		{"float", "display:flow-root", `<div style="float:left;width:4px;height:50px"></div>`, "0,0 5x20 | 100,0 5x20 | 200,0 5x10", "200,10 100x3"},
		{"end margin held by padding", "padding-bottom:1px", `<div style="height:30px;margin-bottom:5px"></div>`, "0,0 5x20 | 100,0 5x16", "100,16 100x3"},
		// No automatic minimum.
		{"height set", "height:5px", c50, "0,0 5x5 | 100,0 5x0 | 200,0 5x0", "0,5 100x3"},
		{"min-height 0", "min-height:0", c50, "0,0 5x5 | 100,0 5x0 | 200,0 5x0", "0,5 100x3"},
		{"overflow hidden", "overflow:hidden", c50, "0,0 5x5", "0,5 100x3"},
		{"max-height min-content is the ratio's", "max-height:min-content", c50, "0,0 5x5 | 100,0 5x0 | 200,0 5x0", "0,5 100x3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			boxes := oofPageBoxes(t, ratioMinSizePage(`<div style="columns:3;column-gap:0;column-fill:auto;width:300px;height:20px"><div id="t" style="aspect-ratio:1;width:5px;`+tc.style+`">`+tc.content+`</div><div id="a" style="height:3px"></div></div>`))
			rects := func(id string) string {
				var out []string
				for _, b := range boxes[id] {
					out = append(out, boxRect(b))
				}
				return strings.Join(out, " | ")
			}
			if got := rects("t"); got != tc.box {
				t.Errorf("box = %s, want %s (Chrome 159)", got, tc.box)
			}
			if got := rects("a"); got != tc.after {
				t.Errorf("next box = %s, want %s (Chrome 159)", got, tc.after)
			}
		})
	}
}

// What the automatic minimum of a ratio box changes around and inside it: the
// width it gives a parent that fits its content
// (ComputeMinAndMaxContentContributionInternal, length_utils.cc:428-433), the
// rows of a grid that outgrows its ratio's size (applies_auto_min_size,
// grid_layout_algorithm.cc:446-477) and the main size of a column flex
// container, contained or not (all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). want is Chrome 159's
// getBoundingClientRect of #t, relative to the page.
func TestAspectRatioAutomaticMinSizeAround(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		// The parent of a ratio box with a height.
		{"float parent", `<div id="t" style="float:left"><div style="aspect-ratio:1;height:5px"><i></i></div></div>`, "0,0 20x5"},
		{"inline-block parent", `<div id="t" style="display:inline-block"><div style="aspect-ratio:1;height:5px"><i></i></div></div>`, "0,3 20x5"},
		{"abspos parent", `<div id="t" style="position:absolute"><div style="aspect-ratio:1;height:5px"><i></i></div></div>`, "0,0 20x5"},
		{"table parent", `<div id="t" style="display:table"><div style="aspect-ratio:1;height:5px"><i></i></div></div>`, "0,0 20x5"},
		{"inline-grid parent", `<div id="t" style="display:inline-grid"><div style="aspect-ratio:1;height:5px"><i></i></div></div>`, "0,3 20x5"},
		{"min-content parent", `<div id="t" style="width:min-content"><div style="aspect-ratio:1;height:5px"><i></i></div></div>`, "0,0 20x5"},
		{"max-content parent", `<div id="t" style="width:max-content"><div style="aspect-ratio:1;height:5px"><i></i></div></div>`, "0,0 20x5"},
		{"float parent, max-width", `<div id="t" style="float:left"><div style="aspect-ratio:1;height:5px;max-width:10px"><i></i></div></div>`, "0,0 10x5"},
		{"float parent, border-box padding", `<div id="t" style="float:left"><div style="aspect-ratio:1;height:5px;padding:0 2px;box-sizing:border-box"><i></i></div></div>`, "0,0 24x5"},
		{"float parent, min-width 0", `<div id="t" style="float:left"><div style="aspect-ratio:1;height:5px;min-width:0"><i></i></div></div>`, "0,0 5x5"},
		{"float parent, overflow hidden", `<div id="t" style="float:left"><div style="aspect-ratio:1;height:5px;overflow:hidden"><i></i></div></div>`, "0,0 5x5"},
		{"vertical-lr float parent", `<div id="t" style="float:left;writing-mode:vertical-lr"><div style="aspect-ratio:1;width:5px"><i></i></div></div>`, "0,0 5x30"},
		{"auto column of a grid", `<div style="display:grid;grid-template-columns:auto 1fr;align-items:start"><div style="aspect-ratio:1;height:5px"><i></i></div><div id="t" style="height:3px"></div></div>`, "20,0 180x3"},

		// The rows of a grid whose items outgrow its ratio's 20px.
		{"percentage row gap", `<div style="aspect-ratio:1;width:20px;display:grid;row-gap:50%"><i></i><i id="t"></i></div>`, "0,65 20x30"},
		{"percentage row gap, max-height", `<div style="aspect-ratio:1;width:20px;display:grid;row-gap:50%;max-height:50px"><i></i><i id="t"></i></div>`, "0,55 20x30"},
		{"percentage row", `<div style="aspect-ratio:1;width:20px;display:grid;grid-template-rows:50% 1fr"><i></i><i id="t"></i></div>`, "0,20 20x30"},
		{"rows aligned to the end", `<div style="aspect-ratio:1;width:20px;display:grid;grid-template-rows:auto 50%;align-content:end"><i></i><i id="t"></i></div>`, "0,20 20x30"},
		{"percentage row gap, subgrid", `<div style="aspect-ratio:1;width:20px;display:grid;row-gap:50%"><div style="display:grid;grid-template-rows:subgrid;grid-row:1/3"><i></i><i id="t"></i></div></div>`, "0,65 20x30"},
		{"percentage row, subgrid", `<div style="aspect-ratio:1;width:20px;display:grid;grid-template-rows:50% 1fr"><div style="display:grid;grid-template-rows:subgrid;grid-row:1/3"><i></i><i id="t"></i></div></div>`, "0,20 20x30"},
		{"rows aligned to the end, subgrid", `<div style="aspect-ratio:1;width:20px;display:grid;align-content:end"><div style="display:grid;grid-template-rows:subgrid;grid-row:1/3"><i></i><i id="t"></i></div></div>`, "0,30 20x30"},

		// The number of repeated tracks is counted against the ratio's size.
		{"auto-fill percentage rows", `<div id="t" style="aspect-ratio:1;width:20px;display:grid;grid-template-rows:repeat(auto-fill,50%)"></div>`, "0,0 20x20"},
		{"auto-fill smaller percentage rows", `<div id="t" style="aspect-ratio:1;width:20px;display:grid;grid-template-rows:repeat(auto-fill,25%)"></div>`, "0,0 20x20"},
		{"auto-fill rows beside another", `<div id="t" style="aspect-ratio:1;width:20px;display:grid;grid-template-rows:10px repeat(auto-fill,5px)"></div>`, "0,0 20x20"},
		{"auto-fill rows of two sizes", `<div id="t" style="aspect-ratio:1;width:20px;display:grid;grid-template-rows:repeat(auto-fill,5px 3px)"></div>`, "0,0 20x20"},

		{"item of a contained column flex container", `<div style="aspect-ratio:1;width:15px;contain:size;display:flex;flex-direction:column"><i id="t"></i></div>`, "0,0 20x30"},

		// A height the parent fixes is final: the content and the ratio leave it
		// alone (ComputeBlockSizeForFragment, length_utils.cc:909-916 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the width comes from it.
		{"flex item, keyword height", `<div style="display:flex;flex-direction:column;height:10px"><div id="t" style="aspect-ratio:1;align-self:start;height:max-content;min-height:0;display:flex"><i></i></div></div>`, "0,0 20x10"},
		{"grid item of a flex column, keyword height", `<div style="display:flex;flex-direction:column;height:10px"><div id="t" style="aspect-ratio:1;align-self:start;height:max-content;min-height:0;display:grid"><i></i></div></div>`, "0,0 20x10"},

		// Keyword sizes in the inline axis are content sizes, without the
		// automatic minimum (ResolveInlineLengthInternal, length_utils.cc:110-114 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"keyword width in a flex column", `<div style="display:flex;flex-direction:column;align-items:start"><div id="t" style="aspect-ratio:1;width:fit-content;max-height:12px"><i></i></div></div>`, "0,0 12x12"},
		{"keyword height in a flex row, vertical-lr", `<div style="display:flex;height:50px"><div id="t" style="writing-mode:vertical-lr;aspect-ratio:2;height:min-content;max-width:10px;align-self:center"><i></i></div></div>`, "0,22.5 10x5"},
		{"max-width min-content in a flex column", `<div style="display:flex;flex-direction:column;height:12px"><div id="t" style="aspect-ratio:1;align-self:start;flex:1;min-height:0;max-width:min-content"><i style="width:auto;height:4px"></i></div></div>`, "0,0 12x12"},
		{"min-width min-content, contained, in a flex column", `<div style="display:flex;flex-direction:column;height:10px"><div id="t" style="aspect-ratio:1;align-self:start;height:15px;min-width:min-content;contain:size"></div></div>`, "0,0 10x10"},

		// A minimum wins over a maximum.
		{"grid, max-height fit-content below min-height", `<div id="t" style="aspect-ratio:1;display:grid;width:5px;max-height:fit-content;min-height:8px"><i></i></div>`, "0,0 5x8"},
		{"grid, max-height below min-height", `<div id="t" style="aspect-ratio:1;display:grid;width:5px;max-height:6px;min-height:8px"><i></i></div>`, "0,0 5x8"},

		// Grid items: an explicit stretch fixes the height, a normal alignment
		// leaves it to the ratio where the columns stretch the item.
		{"stretched grid item, max-height min-content", `<div style="display:grid;grid-template:50px/100px"><div id="t" style="aspect-ratio:1;place-self:stretch;max-height:min-content"><i></i></div></div>`, "0,0 100x50"},
		{"grid item, normal alignment", `<div style="display:grid;grid-template:12px/60px"><div id="t" style="aspect-ratio:1"><i></i></div></div>`, "0,0 60x60"},
		{"grid item, normal alignment, max-height min-content", `<div style="display:grid;grid-template:12px/60px"><div id="t" style="aspect-ratio:1;max-height:min-content"><i></i></div></div>`, "0,0 60x60"},
		{"grid item, stretched rows, keyword width", `<div style="display:grid;grid-template:12px/60px"><div id="t" style="aspect-ratio:2;align-self:stretch;width:min-content"><i style="width:3px"></i></div></div>`, "0,0 24x12"},
		{"grid item, columns start", `<div style="display:grid;grid-template:50px/100px;justify-items:start"><div id="t" style="aspect-ratio:1"><i></i></div></div>`, "0,0 50x50"},

		// The parent fixes the height the content gives: flex: 1 has a basis of
		// 0%, content where the column has no height.
		{"flex 1 in an indefinite column, keyword height", `<div style="display:flex;flex-direction:column"><div id="t" style="aspect-ratio:1;align-self:start;height:min-content;display:flex;flex:1;min-height:0"><i></i></div></div>`, "0,0 20x20"},
		{"flex 1 in an indefinite column, keyword height, max-height", `<div style="display:flex;flex-direction:column"><div id="t" style="aspect-ratio:1;align-self:start;height:min-content;display:flex;flex:1;max-height:6px;overflow:hidden"><i></i></div></div>`, "0,0 6x6"},

		// A box that clips is no scroll container and holds no floats.
		{"overflow clip holds no float", `<div id="t" style="aspect-ratio:1;width:10px;overflow:clip"><i style="float:left"></i><i style="height:4px"></i></div>`, "0,0 10x10"},
		{"overflow-x clip holds no float", `<div id="t" style="aspect-ratio:1;width:10px;overflow-x:clip"><i style="float:left"></i><i style="height:4px"></i></div>`, "0,0 10x10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := findBoxByID(layoutRootTestHTML(t, ratioMinSizePage(`<div style="width:200px">`+tc.body+`</div>`)), "t")
			if b == nil {
				t.Fatal("no #t box")
			}
			if got := boxRect(b); got != tc.want {
				t.Errorf("rect = %s, want %s (Chrome 159)", got, tc.want)
			}
		})
	}
}
