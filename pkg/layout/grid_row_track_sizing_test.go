package layout

import (
	"strings"
	"testing"
)

// Grid rows run the track sizing algorithm (GridLayoutAlgorithm::Layout's
// CompleteTrackSizingAlgorithm(kForRows, kLayout), grid_layout_algorithm.cc:
// 429-430; GridTrackSizingAlgorithm, grid_track_sizing_algorithm.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//   - free space is added equally to auto rows (StretchAutoTracks), so rows
//     of 20 and 50 in a 200px grid become 85 and 115 (LOU-757);
//   - with an indefinite block size, auto rows stretch into a definite
//     min-height instead (:1088-1095);
//   - a spanning item's extra space, past both rows' growth limits, is
//     shared equally: rows of 30 and 10 with a 100px spanner become 60 and
//     40;
//   - a flexible row takes its fr share of the definite block size, after
//     its item's minimum.
func TestGridRowTrackSizing(t *testing.T) {
	item := func(id, style string) string {
		return `<div id=` + id + ` style="` + style + `"></div>`
	}
	for _, tc := range []struct {
		name, grid, items, id string
		wantY, wantH          float64 // wantH < 0: height not checked
	}{
		{"additive stretch", `height:200px; grid-template-rows:auto auto`,
			item("a", "height:20px") + item("b", "height:50px"), "b", 85, -1},
		{"stretch into min-height", `min-height:200px; grid-template-rows:auto auto`,
			item("a", "height:20px") + item("b", "height:50px"), "b", 85, -1},
		{"spanner", `grid-template-rows:auto auto; align-content:start`,
			item("a", "height:30px") + item("s", "grid-row:1/3; height:100px") + item("c", "grid-row:2; height:10px"), "c", 60, -1},
		{"flexible rows", `height:100px; grid-template-rows:1fr 3fr`,
			item("a", "") + item("b", ""), "b", 25, 75},
	} {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="display:grid; width:100px; `+tc.grid+`">`+tc.items+`</div></body>`, nil)
		if b := findBox(fl.root, byID(tc.id)); b == nil || b.Y != tc.wantY || (tc.wantH >= 0 && b.Height != tc.wantH) {
			t.Errorf("%s: #%s %s, want y=%v height=%v", tc.name, tc.id, boxDims(b), tc.wantY, tc.wantH)
		}
	}
}

// Row contributions are measured with the item's grid area block size
// indefinite (CreateConstraintSpaceForMeasure, grid_layout_algorithm.cc:
// 1460-1500 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so a percentage
// height contributes as auto: in a 100px grid with rows 30px 1fr, a
// height:100% item in the 1fr row leaves it its 70 of free space. Mirrors
// WPT css-grid/grid-definition/fr-unit.
func TestGridRowContributionPercentageHeightIsAuto(t *testing.T) {
	fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="display:grid; width:100px; height:100px; grid-template-rows:30px 1fr">`+
		`<div style="height:30px"></div><div id=b style="height:100%"></div></div></body>`, nil)
	if b := findBox(fl.root, byID("b")); b == nil || b.Y != 30 || b.Height != 70 {
		t.Errorf("#b %s, want y=30 height=70", boxDims(b))
	}
}

// The same for a percentage block size on an item's descendant: it does not
// resolve against the grid's definite block size while the row contribution
// is measured (css-nesting nesting-basic). The auto row stays the grid's
// 30px, and against the stretched item the descendant is 30px too.
func TestGridRowContributionPercentageDescendantIsAuto(t *testing.T) {
	box := `<b id=box style="display:inline-block; width:100%; height:100%"></b>`
	for _, tc := range []struct{ name, item string }{
		{"inline-block in an inline box", `<span>` + box + `</span>`},
		{"inline-block child", box},
	} {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0">`+
			`<div style="display:grid; width:30px; height:30px"><section id=item>`+tc.item+`</section></div></body>`, nil)
		item, b := findBox(fl.root, byID("item")), findBox(fl.root, byID("box"))
		if item == nil || b == nil || item.Height != 30 || b.Height != 30 {
			t.Errorf("%s: #item %s, #box %s, want both 30 tall", tc.name, boxDims(item), boxDims(b))
		}
	}

	// Two auto rows share the free space as if the box had no height: the
	// percentage does not take it for the first one.
	rows := func(box string) (a, b *Box) {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0">`+
			`<div style="display:grid; width:30px; height:100px"><section id=a>`+box+`</section>`+
			`<div id=b style="min-height:10px"></div></div></body>`, nil)
		return findBox(fl.root, byID("a")), findBox(fl.root, byID("b"))
	}
	a, b := rows(box)
	wantA, wantB := rows(strings.Replace(box, "; height:100%", "", 1))
	if boxDims(a) != boxDims(wantA) || boxDims(b) != boxDims(wantB) {
		t.Errorf("auto rows: #a %s, #b %s, want %s and %s", boxDims(a), boxDims(b), boxDims(wantA), boxDims(wantB))
	}
}

// With an indefinite block size, rows that depend on the available size
// (flexible or percentage rows) are sized again at the grid's resolved
// block size (NeedsAdditionalLayoutPass, grid_layout_utils.cc; the
// additional pass, grid_layout_algorithm.cc:443-490); under size
// containment that block size is resolved before rows are sized (:41-55) @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//   - minmax(0, .5fr) rows: the first pass sizes the row to half the
//     item's 200 (100); at that 100, the rerun gives the row 50.
//   - a 1fr row with min-height:100px: 100 at the resolved block size.
//   - the same contained: 100 too.
func TestGridRowsRerunAtResolvedBlockSize(t *testing.T) {
	for _, tc := range []struct {
		name, grid, items string
		wantRow2          float64 // #b's y: the first row's size
	}{
		{"flexible rerun", `grid-template-rows:minmax(0, .5fr) auto`, `<div style="height:200px"></div><div id=b></div>`, 50},
		{"1fr into min-height", `min-height:100px; grid-template-rows:1fr auto`, `<div style="height:10px"></div><div id=b></div>`, 100},
		{"contained 1fr into min-height", `contain:size; min-height:100px; grid-template-rows:1fr auto`, `<div style="height:10px"></div><div id=b></div>`, 100},
	} {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="display:grid; width:100px; `+tc.grid+`">`+tc.items+`</div></body>`, nil)
		if b := findBox(fl.root, byID("b")); b == nil || b.Y != tc.wantRow2 {
			t.Errorf("%s: #b %s, want y=%v", tc.name, boxDims(b), tc.wantRow2)
		}
	}
}

// A grid's intrinsic inline size runs the additional column pass when an
// item's column contribution depends on its rows (ComputeTotalColumnSize,
// grid_layout_algorithm.cc:287-314 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an orthogonal item with two
// 50x100 inline-blocks first measures one line, 50 wide; the grid's 100px
// row then makes it wrap to two, 100 wide, so the grid's min-content is
// 100. Mirrors WPT css-grid/grid-with-orthogonal-child-within-flexbox.
func TestGridAdditionalColumnPassForOrthogonalItem(t *testing.T) {
	ib := `<span style="display:inline-block; width:50px; height:100px"></span>`
	fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0"><div id=g style="display:inline-grid; height:100px; width:min-content">`+
		`<div style="writing-mode:vertical-rl; line-height:0">`+ib+ib+`</div></div></body>`, nil)
	if g := findBox(fl.root, byID("g")); g == nil || g.Width != 100 {
		t.Errorf("grid %s, want 100 wide", boxDims(g))
	}
}

// Layout runs the additional column pass too: the row pass sees an
// orthogonal item's rows become definite (MayChangeBlockSizeDependentGrid-
// ItemContributions, grid_layout_algorithm.cc:1146-1162, from
// CompleteTrackSizingAlgorithm, :1191-1262), so the columns are sized again
// with the item measured against its row and the rows after them (:478-484
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). In a 300x100 grid with
// columns auto 1fr, the orthogonal item first measures one line, 50 wide;
// against its 100px row it wraps to two, 100 wide, so the 1fr column
// starts at 100.
func TestGridLayoutAdditionalColumnPass(t *testing.T) {
	ib := `<span style="display:inline-block; width:50px; height:100px"></span>`
	fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0"><div style="display:grid; width:300px; height:100px; grid-template-columns:auto 1fr">`+
		`<div id=o style="writing-mode:vertical-rl; line-height:0">`+ib+ib+`</div><div id=b></div></div></body>`, nil)
	o, b := findBox(fl.root, byID("o")), findBox(fl.root, byID("b"))
	if o == nil || b == nil || o.Width != 100 || b.X != 100 {
		t.Errorf("orthogonal item %s, #b %s; want the item 100 wide and #b at x=100", boxDims(o), boxDims(b))
	}
}

// Round 1 of the #411 review.
//   - An orthogonal child of a block is measured against the block's own
//     available block size (ChildAvailableSize, block_layout_algorithm.cc:
//     459-462): a width:max-content, height:100px block around vertical-rl
//     text wider than 100 wraps it, so the block is two lines wide.
//   - A percentage height is re-measured with the grid area indefinite and
//     at its columns, not at the inline size the percentage inflated: an
//     aspect-ratio:1, height:100% box in an auto row of a 300px grid
//     contributes as auto, 0, not 300 (CreateConstraintSpaceForMeasure,
//     grid_layout_algorithm.cc:1460-1500).
//   - Rows are aligned against the resolved block size: min-height:200px,
//     align-content:center, rows of 70 start at 65 (:458-473).
//   - A percentage row gap resolves against the grid's block size, so with
//     an indefinite one it is resolved in the rerun (:443-490): 10% of the
//     grid's 100px min-height is 10.
//
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestGridReviewRound1(t *testing.T) {
	ib := `<span style="display:inline-block; width:20px; height:60px"></span>`
	for _, tc := range []struct {
		name, html, id string
		check          func(b *Box) bool
		want           string
	}{
		{"orthogonal child of a definite-height block",
			`<div id=p style="width:max-content; height:100px"><div style="writing-mode:vertical-rl; line-height:0">` + ib + ib + `</div></div>`,
			"p", func(b *Box) bool { return b.Width == 40 }, "40 wide"},
		{"percentage height re-measured at its columns",
			`<div style="display:grid; height:300px; grid-template-rows:auto 1fr; align-content:start"><div style="height:100%; aspect-ratio:1; justify-self:start"></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 0 }, "at y=0 (the first row 0)"},
		{"align-content against min-height",
			`<div style="display:grid; min-height:200px; align-content:center; grid-template-rows:30px 40px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 95 }, "at y=95 (rows start at 65)"},
		{"percentage row gap",
			`<div style="display:grid; min-height:100px; row-gap:10%; grid-template-rows:20px 20px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 30 }, "at y=30"},
	} {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0; font-size:0">`+tc.html+`</body>`, nil)
		if b := findBox(fl.root, byID(tc.id)); b == nil || !tc.check(b) {
			t.Errorf("%s: #%s %s, want %s", tc.name, tc.id, boxDims(b), tc.want)
		}
	}
}

// The additional pass sizes the rows again at the RESOLVED block size
// (grid_layout_algorithm.cc:443-490 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), not at the indefinite one: an
// orthogonal item in row 1 first measures against the ICB, wrapping to two
// lines (100 wide); against its 900px row it is one line (50), so column 2
// widens and the wrapping item in row 2 needs one line, not two. The grid's
// block size stays the first pass's, so the rerun stretches row 2 back to
// its first-pass 40, and the auto-height item with it.
func TestGridAdditionalPassRowsAtResolvedBlockSize(t *testing.T) {
	tall := `<span style="display:inline-block; width:50px; height:200px"></span>`
	wide := `<span style="display:inline-block; width:50px; height:20px"></span>`
	fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0; font-size:0; line-height:0"><div style="display:grid; width:300px; grid-template-columns:auto 1fr; grid-template-rows:minmax(0, 900px) auto">`+
		`<div style="writing-mode:vertical-rl">`+tall+tall+tall+tall+`</div>`+
		`<div id=w style="grid-column:2; grid-row:2">`+wide+wide+wide+wide+wide+`</div></div></body>`, nil)
	if w := findBox(fl.root, byID("w")); w == nil || w.Height != 40 || w.X != 50 {
		t.Errorf("row-2 item %s, want at x=50, 40 tall (row 2 stretched to its first-pass size)", boxDims(w))
	}
}

// TestGapResolutionAlignmentAndChildBlockSizes covers how gaps parse and
// resolve, how grid tracks align in the resolved size, and the block sizes
// a container hands its children while it is intrinsically sized.
//   - gap and grid-gap expand into row-gap / column-gap at cascade time
//     (grid-gap is gap's alias), so a later grid-gap replaces an earlier
//     row-gap, and a calc() value is one component.
//   - A gap resolves with the element's conversion data (1em) and a
//     calc() percentage against its axis (CalculateGutterSize,
//     grid_track_sizing_algorithm.cc:156-176). In an auto-height grid a
//     percentage row gap is 0 in the first pass, so calc(5px + 1%) gives a
//     25px block size, and the additional pass it forces sizes the rows
//     again with 5px + 1% of 25 (GridLayoutAlgorithm::LayoutInternal,
//     grid_layout_algorithm.cc:443-487): 15.25.
//   - Under size containment a percentage row gap resolves against the
//     contained block size (grid_available_size_, :41-55).
//   - Each gap component is normal or a non-negative <length-percentage>,
//     or the declaration drops and the earlier longhand stays
//     (Gap::ParseShorthand, shorthands_custom.cc:3583-3605;
//     ConsumeGapLength, css_parsing_utils.cc:6102-6110).
//   - Rows align with negative free space too (unsafe by default):
//     center places 200px of rows in 100px at -50. space-between, -around
//     and -evenly distribute only non-negative free space, start-aligned
//     with their gaps otherwise, rows and columns alike
//     (ComputeFirstSetGeometry, grid_track_sizing_algorithm.cc:221-261).
//   - An orthogonal child is measured against its parent's min/max-clamped
//     definite block size (ChildAvailableSize): height:300px with
//     max-height:100px wraps vertical-rl content taller than 100. A
//     percentage block size resolves against that clamped size too
//     (CalculateChildPercentageSize, length_utils.cc:1810-1828).
//   - A multicol's percentage row gap resolves against its definite block
//     size (ResolveRowGapForMulticol with ChildAvailableSize().block_size,
//     column_layout_algorithm.cc:268-269).
//
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestGapResolutionAlignmentAndChildBlockSizes(t *testing.T) {
	ib := `<span style="display:inline-block; width:20px; height:60px"></span>`
	for _, tc := range []struct {
		name, css, html, id string
		check               func(b *Box) bool
		want                string
	}{
		{"1em row gap", ``, `<div style="display:grid; font-size:20px; row-gap:1em; grid-template-rows:10px 10px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 30 }, "at y=30"},
		{"later grid-gap beats row-gap", `.a{row-gap:5px} .b{grid-gap:30px}`, `<div class="a b" style="display:grid; grid-template-rows:10px 10px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 40 }, "at y=40"},
		{"calc() column gap with a percentage", ``, `<div style="display:grid; width:200px; column-gap:calc(10% + 4px); grid-template-columns:50px 50px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.X == 74 }, "at x=74"},
		{"grid-gap with a calc() component", ``, `<div style="display:grid; width:200px; grid-gap:calc(5px + 1%) 20px; grid-template-columns:50px 50px; grid-template-rows:10px 10px"><div></div><div id=c></div><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.X == 70 && b.Y == 15.25 }, "at (70,15.25)"},
		{"contained percentage row gap", ``, `<div style="display:grid; contain:size; min-height:100px; row-gap:10%; grid-template-rows:20px 20px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 30 }, "at y=30"},
		{"unsafe row alignment", ``, `<div style="display:grid; height:100px; align-content:center; grid-template-rows:100px 100px"><div id=b></div><div></div></div>`,
			"b", func(b *Box) bool { return b.Y == -50 }, "at y=-50"},
		{"orthogonal child of a max-height block", ``, `<div id=p style="width:max-content; height:300px; max-height:100px"><div style="writing-mode:vertical-rl; line-height:0">` + ib + ib + `</div></div>`,
			"p", func(b *Box) bool { return b.Width == 40 }, "40 wide"},
		{"space-between with negative free space", ``, `<div style="display:grid; height:100px; align-content:space-between; grid-template-rows:100px 100px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 100 }, "at y=100"},
		{"space-around with negative free space", ``, `<div style="display:grid; height:100px; align-content:space-around; grid-template-rows:100px 100px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 100 }, "at y=100"},
		{"space-evenly columns with negative free space", ``, `<div style="display:grid; width:100px; justify-content:space-evenly; grid-template-columns:100px 100px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.X == 100 }, "at x=100"},
		{"negative grid-gap drops", `.a{row-gap:10px} .b{grid-gap:-5px}`, `<div class="a b" style="display:grid; grid-template-rows:10px 10px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 20 }, "at y=20"},
		{"gap with an invalid component drops", `.a{row-gap:10px} .b{gap:5px auto}`, `<div class="a b" style="display:grid; grid-template-rows:10px 10px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 20 }, "at y=20"},
		{"negative row-gap drops", `.a{row-gap:10px} .b{row-gap:-5px}`, `<div class="a b" style="display:grid; grid-template-rows:10px 10px"><div></div><div id=b></div></div>`,
			"b", func(b *Box) bool { return b.Y == 20 }, "at y=20"},
		{"percentage child of a max-height block", ``, `<div id=p style="width:max-content; height:300px; max-height:100px"><div style="height:50%; aspect-ratio:1"></div></div>`,
			"p", func(b *Box) bool { return b.Width == 50 }, "50 wide (its child 50% of 100 tall, square)"},
		{"multicol percentage row gap", ``, `<div style="height:400px; columns:1; column-gap:0; column-fill:auto; column-height:100px; column-wrap:wrap; row-gap:10%"><div style="height:100px"></div><div id=b style="height:100px"></div></div>`,
			"b", func(b *Box) bool { return b.Y == 140 }, "at y=140"},
	} {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><style>`+tc.css+`</style><body style="margin:0; font-size:0">`+tc.html+`</body>`, nil)
		if b := findBox(fl.root, byID(tc.id)); b == nil || !tc.check(b) {
			t.Errorf("%s: #%s %s, want %s", tc.name, tc.id, boxDims(b), tc.want)
		}
	}
}

// An available size of 0 is a percentage base like any other, so the length in
// a calc() or max() gap stays (ClampIndefiniteToZero in CalculateGutterSize,
// grid_track_sizing_algorithm.cc:156-176, and ResolveColumnGapLength,
// length_utils.cc:1348-1366 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// The expected positions are Chrome 159's. max() and min() are wrapped in
// calc() because isValidGapValue drops a bare one that holds a percentage.
func TestGapAtZeroAvailableSize(t *testing.T) {
	const columns = "display:grid; width:0; grid-template-columns:0px 0px; column-gap:"
	for _, tc := range []struct {
		name, style string
		x, y        float64 // the second item's position
	}{
		{"grid calc()", columns + "calc(10% + 4px)", 4, 0},
		{"grid max()", columns + "calc(max(10%, 4px))", 4, 0},
		{"grid min()", columns + "calc(min(10%, 4px))", 0, 0},
		{"grid percentage", columns + "10%", 0, 0},
		{"grid rows", "display:grid; height:0; grid-template-rows:0px 0px; row-gap:calc(10% + 4px)", 0, 4},
		{"flex row", "display:flex; width:0; column-gap:calc(10% + 4px)", 4, 0},
		{"flex column", "display:flex; flex-direction:column; height:0; row-gap:calc(10% + 4px)", 0, 4},
		{"multicol", "width:0; columns:2; column-fill:auto; height:10px; column-gap:calc(10% + 4px)", 4, 0},
	} {
		fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0; font-size:0"><div style="`+tc.style+`">`+
			`<div style="height:10px"></div><div id=b style="height:10px"></div></div></body>`, nil)
		if b := findBox(fl.root, byID("b")); b == nil || b.X != tc.x || b.Y != tc.y {
			t.Errorf("%s: #b %s, want at (%v,%v)", tc.name, boxDims(b), tc.x, tc.y)
		}
	}
}

// An item that is not laid out again keeps the layout its row was measured
// from: nothing in it stays sized to the whole grid. A fieldset's anonymous
// content box is handed the fieldset's percentage size, block children
// included, and none of it grows the fieldset's row either.
func TestGridRowContributionPercentageDescendantKeptLayout(t *testing.T) {
	const box = `<b id=box style="display:inline-block; width:10px; height:100%"></b>`
	for _, tc := range []struct{ name, grid, item, content string }{
		{"start", "align-items:start", "section", box},
		{"baseline", "align-items:baseline; grid-template-columns:50px 50px", "section", box},
		{"stretched in an empty row", "align-content:start; font-size:0; line-height:0", "section", box},
		{"inside an inline box", "align-items:start", "section", `<span><i>` + box + `</i></span>`},
		{"inside an atomic inline", "align-items:start", "section", `<i style="display:inline-block">` + box + `</i>`},
		{"replaced inline", "align-items:start", "section", `<canvas id=box width=10 height=10 style="height:100%"></canvas>`},
		{"float", "align-items:start", "section", `<div id=box style="float:left; width:10px; height:100%"></div>`},
		{"fieldset, block child", "align-items:start", "fieldset", `<div id=box style="height:100%"></div>`},
		{"fieldset, inline child", "align-items:start", "fieldset", box},
		{"fieldset, under a block child", "align-items:start", "fieldset", `<div>` + box + `</div>`},
	} {
		lay := func(content string) string {
			fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0">`+
				`<div style="display:grid; width:100px; height:100px; `+tc.grid+`">`+
				`<`+tc.item+` id=a>`+content+`</`+tc.item+`><div id=b style="min-height:10px">b</div></div></body>`, nil)
			return boxDims(findBox(fl.root, byID("a"))) + " " + boxDims(findBox(fl.root, byID("b"))) +
				" " + boxDims(findBox(fl.root, byID("box")))
		}
		if got, want := lay(tc.content), lay(strings.Replace(tc.content, "height:100%", "", 1)); got != want {
			t.Errorf("%s: #a #b #box %s, want %s", tc.name, got, want)
		}
	}
}

// Which items are measured again: those whose first-pass layout may depend
// on the percentage resolution block size (PhysicalFragment::
// DependsOnPercentageBlockSize, core/layout/physical_fragment.cc:742-775 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). #item's own size always counts.
// What is inside it counts only where #item passes its percentage size on:
// in a quirks-mode document, when its block size is auto. In no-quirks mode
// its lines and floats are given an indefinite size, as its block children
// are (TestGridRowContributionPercentageDescendantKeptLayout).
func TestGridItemDependsOnPercentageBlockSize(t *testing.T) {
	const pct = `<b style="display:inline-block; height:50%"></b>`
	for _, tc := range []struct {
		name, style, content string
		want, wantQuirks     bool
	}{
		{"fixed heights", "", `<b style="display:inline-block; height:5px"></b><div style="height:5px"></div>`, false, false},
		{"own min-height", "min-height:50%", ``, true, true},
		{"under a fixed height", "height:20px", pct, false, false},
		{"an inline box's own height", "", `<span style="height:50%">x</span>`, false, false},
		{"a replaced inline's height", "", `<canvas style="height:50%"></canvas>`, false, true},
		{"inline child", "", `<b style="display:inline-block; max-height:50%"></b>`, false, true},
		{"calc", "", `<b style="display:inline-block; height:calc(50% + 1px)"></b>`, false, true},
		{"inside an inline box", "", `<span><i>` + pct + `</i></span>`, false, true},
		{"inside an atomic inline", "", `<i style="display:inline-block">` + pct + `</i>`, false, true},
		{"float", "", `<div style="float:left; height:50%"></div>`, false, true},
		{"block child", "", `<div style="height:50%"></div>`, false, true},
		{"block child's min-height", "", `<div style="min-height:50%"></div>`, false, true},
		{"under a block child", "", `<div>` + pct + `</div>`, false, true},
		{"under two block children", "", `<div><div><div style="height:50%"></div></div></div>`, false, true},
		{"under a block child with a height", "", `<div style="height:20px">` + pct + `</div>`, false, false},
		{"grid items", "", `<i style="display:inline-grid"><b style="height:50%"></b></i>`, false, false},
		{"out of flow", "", `<div style="position:absolute; height:50%"></div>`, false, false},
	} {
		for _, mode := range []struct {
			name, doctype string
			want          bool
		}{{"no-quirks", `<!DOCTYPE html>`, tc.want}, {"quirks", ``, tc.wantQuirks}} {
			fl := layoutFallbackHTML(t, mode.doctype+`<div style="display:grid"><section id=item style="`+tc.style+`">`+tc.content+`</section></div>`, nil)
			item := findBox(fl.root, byID("item"))
			if item == nil || item.LayoutNode == nil {
				t.Fatalf("%s, %s: no #item", tc.name, mode.name)
			}
			if got := gridItemDependsOnPercentageBlockSize(item.LayoutNode, WritingDirectionMode{}); got != mode.want {
				t.Errorf("%s, %s: %v, want %v", tc.name, mode.name, got, mode.want)
			}
		}
	}
}
