package layout

import (
	"fmt"
	"strings"
	"testing"

	"louis14/pkg/html"
)

// Grid geometry that the split of grid layout into Blink's sizing tree, track
// collections and sizing stages (LOU-1434) must leave as it is. The expected
// rects are what louis14 produced at d34ec4bb, before that split. They were not
// compared with Chrome, and the cases that say so differ from Blink.

// gridSizingBlock is n empty inline-blocks, each w wide and h high.
func gridSizingBlock(n int, w, h float64) string {
	return strings.Repeat(rubyIB("", w, h, ""), n)
}

func TestGridSizingGeometry(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want map[string][]fragRect
	}{
		{
			name: "gaps, spans and fr tracks",
			src: `<div id=g style="display:grid; width:400px; gap:7px 10px;
				grid-template-columns:50px auto 1fr 2fr; grid-template-rows:auto 30px auto">
				<div id=a style="grid-area:1/1/2/3">` + gridSizingBlock(1, 90, 20) + `</div>
				<div id=b style="grid-area:1/3/3/5">` + gridSizingBlock(1, 30, 60) + `</div>
				<div id=c style="grid-area:2/2">` + gridSizingBlock(1, 25, 10) + `</div>
				<div id=d style="grid-area:3/1/4/5; justify-self:end">` + gridSizingBlock(1, 80, 15) + `</div>
				<div id=e style="grid-area:3/4; align-self:center">` + gridSizingBlock(1, 5, 5) + `</div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 90, 23}},
				"b": {{100, 0, 300, 60}},
				"c": {{60, 30, 30, 30}},
				"d": {{320, 67, 80, 15}},
				"e": {{206.671875, 72, 193.328125, 5}},
				"g": {{0, 0, 400, 82}},
			},
		},
		{
			name: "row baselines, first and last",
			src: `<div id=g style="display:grid; width:300px; row-gap:5px; align-items:baseline;
				grid-template-columns:repeat(3,1fr)">
				<div id=a style="padding-top:12px">` + gridSizingBlock(1, 20, 10) + `</div>
				<div id=b style="padding-bottom:8px">` + gridSizingBlock(1, 20, 40) + `</div>
				<div id=c style="grid-row:1/3; padding-top:3px">` + gridSizingBlock(1, 20, 30) + `</div>
				<div id=d style="align-self:last baseline; padding-bottom:9px">` + gridSizingBlock(1, 20, 10) + `</div>
				<div id=e style="align-self:last baseline">` + gridSizingBlock(1, 20, 25) + `</div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 18, 100, 22}},
				"b": {{100, 0, 100, 48}},
				"c": {{200, 7, 100, 33}},
				"d": {{0, 68, 100, 19}},
				"e": {{100, 53, 100, 25}},
				"g": {{0, 0, 300, 87}},
			},
		},
		{
			name: "column baselines of orthogonal items",
			src: `<div id=g style="display:grid; width:300px; justify-items:baseline;
				grid-template-columns:auto 1fr; grid-auto-rows:40px">
				<div id=a style="writing-mode:vertical-lr; padding-left:11px">` + gridSizingBlock(1, 20, 10) + `</div>
				<div id=b>` + gridSizingBlock(1, 20, 10) + `</div>
				<div id=c style="writing-mode:vertical-lr">` + gridSizingBlock(1, 35, 10) + `</div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 31, 40}},
				"b": {{38.5, 0, 20, 40}},
				"c": {{3.5, 40, 35, 40}},
				"g": {{0, 0, 300, 80}},
			},
		},
		{
			// The orthogonal item's column contribution is its block size,
			// which its 25px row changes: the additional column pass.
			name: "orthogonal item sized by its row",
			src: `<div id=g style="display:grid; width:300px; column-gap:4px;
				grid-template-columns:auto 1fr; grid-template-rows:auto 25px">
				<div id=a style="writing-mode:vertical-lr; grid-row:2">` +
				gridSizingBlock(4, 20, 10) + `</div>
				<div id=b style="grid-area:1/2">` + gridSizingBlock(1, 20, 10) + `</div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 10, 40, 25}},
				"b": {{44, 0, 256, 10}},
				"g": {{0, 0, 300, 35}},
			},
		},
		{
			// The additional row pass, at the block size the first one
			// resolves to. The orthogonal item's column stays as it is.
			name: "percentage row gap and fr row sized again",
			src: `<div id=g style="display:grid; width:300px; gap:10%;
				grid-template-columns:auto 1fr; grid-template-rows:auto 1fr">
				<div id=a style="writing-mode:vertical-lr">` +
				gridSizingBlock(6, 20, 10) + `</div>
				<div id=b>` + gridSizingBlock(1, 20, 35) + `</div>
				<div id=c style="grid-column:1/3; height:12px"></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 20, 52.8125}},
				"b": {{50, 0, 250, 52.8125}},
				"c": {{0, 60, 300, 12}},
				"g": {{0, 0, 300, 72}},
			},
		},
		{
			// The spanning items take the declared gap between tracks and not
			// the distributed one: LOU-1412.
			name: "content distribution with spanning items",
			src: `<div id=g style="display:grid; width:300px; height:200px; gap:10px;
				justify-content:space-between; align-content:space-evenly;
				grid-template-columns:50px 50px 50px; grid-template-rows:20px 20px 20px">
				<div id=a style="grid-area:1/1/2/3"></div><div id=b style="grid-area:1/3"></div>
				<div id=c style="grid-area:2/1/4/2"></div><div id=d style="grid-area:3/2/4/4"></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 30, 110, 20}},
				"b": {{250, 30, 50, 20}},
				"c": {{0, 90, 50, 50}},
				"d": {{125, 150, 110, 20}},
				"g": {{0, 0, 300, 200}},
			},
		},
		{
			// #i keeps the gutter of the collapsed track before it. Blink
			// makes no set for a collapsed track, so it has no gutter
			// (GridLayoutTrackCollection, grid_track_collection.cc:1147-1153 @
			// feb46ee808abee961e9321277b70b55697d3f8ad).
			name: "auto-fit with collapsed tracks",
			src: `<div id=g style="display:grid; width:350px; gap:10px; justify-content:center;
				grid-template-columns:repeat(auto-fit,50px)">
				<div id=a style="grid-column:2; height:10px"></div>
				<div id=b style="grid-column:4/6; height:20px"></div>
				<div id=c style="grid-area:2/2/3/5; height:5px"></div></div>
				<div id=h style="display:inline-grid; width:max-content; min-width:200px; gap:10px;
				grid-template-columns:repeat(auto-fit,50px)">
				<div id=i style="grid-column:2; height:10px"></div></div>`,
			want: map[string][]fragRect{
				"a": {{60, 0, 50, 10}},
				"b": {{180, 0, 110, 20}},
				"c": {{60, 30, 170, 5}},
				"g": {{0, 0, 350, 35}},
				"h": {{0, 35, 200, 10}},
				"i": {{10, 35, 50, 10}},
			},
		},
		{
			name: "percentage rows and row gap, indefinite height",
			src: `<div id=g style="display:grid; width:100px; row-gap:10%; grid-template-rows:50% auto 25%">
				<div id=a style="height:40px"></div><div id=b style="height:30px"></div>
				<div id=c style="height:30px"></div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 100, 40}},
				"b": {{0, 60, 100, 30}},
				"c": {{0, 100, 100, 30}},
				"g": {{0, 0, 100, 100}},
			},
		},
		{
			name: "size containment",
			src: `<div id=g style="display:grid; contain:size; min-height:80px; width:150px;
				row-gap:10%; grid-template-rows:25% 30px; grid-auto-rows:1fr; grid-template-columns:1fr 2fr">
				<div id=a></div><div id=b></div><div id=c></div><div id=d>` + gridSizingBlock(1, 60, 40) + `</div>
				<div id=e>` + gridSizingBlock(1, 10, 50) + `</div></div>`,
			want: map[string][]fragRect{
				"a": {{0, 0, 50, 20}},
				"b": {{50, 0, 100, 20}},
				"c": {{0, 28, 50, 30}},
				"d": {{50, 28, 100, 30}},
				"e": {{0, 66, 50, 50}},
				"g": {{0, 0, 150, 80}},
			},
		},
		{
			name: "rtl grid",
			src: `<div id=g style="display:grid; direction:rtl; width:300px; gap:10px; padding:0 5px 0 15px;
				grid-template-columns:40px auto 60px; justify-content:start">
				<div id=a style="height:10px">` + gridSizingBlock(1, 30, 5) + `</div>
				<div id=b style="grid-column:2/4; height:20px; width:50px"></div>
				<div id=c style="height:10px; width:10px; justify-self:end"></div>
				<div id=d style="height:10px">` + gridSizingBlock(1, 70, 5) + `</div></div>`,
			want: map[string][]fragRect{
				"a": {{275, 0, 40, 10}},
				"b": {{215, 0, 50, 20}},
				"c": {{275, 30, 10, 10}},
				"d": {{195, 30, 70, 10}},
				"g": {{0, 0, 320, 40}},
			},
		},
		{
			name: "vertical-rl grid",
			src: `<div id=g style="display:grid; writing-mode:vertical-rl; height:200px; gap:4px 6px;
				grid-template-columns:1fr 3fr; align-items:center">
				<div id=a style="width:20px"></div><div id=b style="width:30px; height:15px"></div>
				<div id=c style="grid-column:1/3; width:12px"></div></div>`,
			want: map[string][]fragRect{
				"a": {{21, 0, 20, 48.5}},
				"b": {{16, 54.5, 30, 15}},
				"c": {{0, 0, 12, 200}},
				"g": {{0, 0, 46, 200}},
			},
		},
		{
			name: "multicol breaking between rows",
			src: inColumns(3, `<div id=g style="display:grid; row-gap:10px; grid-template-columns:1fr 1fr;
				grid-template-rows:80px auto 50px">
				<div id=a></div><div id=b style="break-inside:avoid; height:60px"></div>
				<div id=c style="break-inside:avoid; height:70px"></div>
				<div id=d style="break-inside:avoid; height:30px"></div>
				<div id=e style="grid-column:1/3"></div></div>`),
			want: map[string][]fragRect{
				"a": {{0, 0, 50, 80}},
				"b": {{50, 0, 50, 60}},
				"c": {{100, 0, 50, 70}},
				"d": {{150, 0, 50, 30}},
				"e": {{100, 80, 100, 40}, {200, 0, 100, 10}},
				"g": {{0, 0, 100, 120}, {100, 0, 100, 120}, {200, 0, 100, 10}},
			},
		},
		{
			name: "multicol with a row spanner and content alignment",
			src: inColumns(3, `<div id=g style="display:grid; height:300px; align-content:space-between;
				grid-template-rows:80px 60px 50px; grid-template-columns:1fr 1fr">
				<div id=a style="grid-row:1/4"></div><div id=b></div>
				<div id=c style="break-inside:avoid"></div><div id=d style="break-inside:avoid"></div></div>`),
			want: map[string][]fragRect{
				"a": {{0, 0, 50, 120}, {100, 0, 50, 70}},
				"b": {{50, 0, 50, 80}},
				"c": {{150, 0, 50, 75}},
				"d": {{250, 0, 50, 60}},
				"g": {{0, 0, 100, 120}, {100, 0, 100, 120}, {200, 0, 100, 60}},
			},
		},
		{
			// In this case and the next, each row is as tall as a multicol
			// column and the gutter (10/3px, then 110/3px) is not exact in
			// floating point, whose last bits decide which gaps are dropped
			// at a column's end (placeMainGaps). These pin louis14's
			// geometry, not Chrome's: Chrome 159 starts the rows in columns
			// 1, 2, 3 and 4 in both.
			name: "multicol with an inexact distributed gutter",
			src: inColumns(7, `<div id=g style="display:grid; height:490px; align-content:space-between;
				grid-template-rows:repeat(4,120px)">
				<div id=a></div><div id=b></div><div id=c></div><div id=d></div></div>`),
			want: map[string][]fragRect{
				"a": {{0, 0, 100, 120}},
				"b": {{200, 0, 100, 120}},
				"c": {{400, 0, 100, 120}},
				"d": {{500, 0, 100, 120}},
				"g": {{0, 0, 100, 120}, {100, 0, 100, 120}, {200, 0, 100, 120}, {300, 0, 100, 120}, {400, 0, 100, 10}, {500, 0, 100, 0}},
			},
		},
		{
			name: "multicol with a larger inexact distributed gutter",
			src: inColumns(7, `<div id=g style="display:grid; height:590px; align-content:space-between;
				grid-template-rows:repeat(4,120px)">
				<div id=a></div><div id=b></div><div id=c></div><div id=d></div></div>`),
			want: map[string][]fragRect{
				"a": {{0, 0, 100, 120}},
				"b": {{200, 0, 100, 120}},
				"c": {{300, 36.671875, 100, 83.328125}, {400, 0, 100, 36.671875}},
				"d": {{500, 0, 100, 120}},
				"g": {{0, 0, 100, 120}, {100, 0, 100, 120}, {200, 0, 100, 120}, {300, 0, 100, 120}, {400, 0, 100, 110}, {500, 0, 100, 0}},
			},
		},
		{
			name: "out-of-flow children placed by grid lines",
			src: `<div id=g style="display:grid; position:relative; width:300px; height:150px; gap:10px;
				padding:3px 5px; grid-template-columns:50px 1fr [end] 40px; grid-template-rows:30px 40px;
				align-content:end">
				<div id=a style="position:absolute; inset:0; grid-area:1/2/2/4"></div>
				<div id=b style="position:absolute; inset:0; grid-column:end/auto; grid-row:2"></div>
				<div id=c style="position:absolute; inset:2px; grid-column:auto/2"></div>
				<div id=d style="position:absolute; width:10px; height:10px; grid-area:2/2;
					align-self:end; justify-self:center"></div>
				<div id=e></div></div>`,
			want: map[string][]fragRect{
				"a": {{65, 73, 240, 30}},
				"b": {{265, 113, 45, 43}},
				"c": {{2, 2, 51, 152}},
				"d": {{182.5, 146, 10, 10}},
				"e": {{5, 73, 50, 30}},
				"g": {{0, 0, 310, 156}},
			},
		},
		{
			name: "nested grids' min-content and max-content sizes",
			src: func() string {
				nested := func(id, width string) string {
					return fmt.Sprintf(`<div id=%[1]s style="display:grid; width:%[2]s; column-gap:10px;
						grid-template-columns:auto 20px">
						<div id=%[1]s1 style="display:grid; column-gap:5px; padding-left:3px;
							grid-template-columns:minmax(min-content,1fr) auto">
							<div id=%[1]s2>`+gridSizingBlock(3, 30, 10)+`</div>
							<div id=%[1]s3>`+gridSizingBlock(2, 15, 10)+`</div>
							<div id=%[1]s4 style="grid-column:1/3">`+gridSizingBlock(2, 65, 10)+`</div>
						</div><div></div></div>`, id, width)
				}
				return nested("n", "min-content") + nested("x", "max-content") +
					`<div style="width:120px">` + nested("f", "fit-content") + `</div>`
			}(),
			want: map[string][]fragRect{
				"f":  {{0, 70, 120, 50}},
				"f1": {{0, 70, 90, 50}},
				"f2": {{3, 70, 52, 30}},
				"f3": {{60, 70, 30, 30}},
				"f4": {{3, 100, 87, 20}},
				"n":  {{0, 0, 98, 50}},
				"n1": {{0, 0, 68, 50}},
				"n2": {{3, 0, 45, 30}},
				"n3": {{53, 0, 15, 30}},
				"n4": {{3, 30, 65, 20}},
				"x":  {{0, 50, 163, 20}},
				"x1": {{0, 50, 133, 20}},
				"x2": {{3, 50, 95, 10}},
				"x3": {{103, 50, 30, 10}},
				"x4": {{3, 60, 130, 10}},
			},
		},
		{
			// Measuring the grid sizes its rows, for the orthogonal item's
			// block size, and then its columns again.
			name: "min-content and max-content sizes with an orthogonal item",
			src: func() string {
				grid := func(id, width string) string {
					return fmt.Sprintf(`<div id=%[1]s style="display:grid; width:%[2]s; gap:5px;
						grid-template-columns:auto auto; grid-template-rows:auto 25px">
						<div id=%[1]s1 style="writing-mode:vertical-lr; grid-row:1/3">`+gridSizingBlock(8, 20, 10)+`</div>
						<div id=%[1]s2>`+gridSizingBlock(2, 30, 10)+`</div>
						<div id=%[1]s3 style="writing-mode:vertical-lr">`+gridSizingBlock(4, 20, 10)+`</div></div>`, id, width)
				}
				return grid("n", "min-content") + grid("x", "max-content")
			}(),
			want: map[string][]fragRect{
				"n":  {{0, 0, 65, 80}},
				"n1": {{0, 0, 20, 80}},
				"n2": {{25, 0, 40, 50}},
				"n3": {{25, 55, 40, 25}},
				"x":  {{0, 80, 85, 80}},
				"x1": {{0, 80, 20, 80}},
				"x2": {{25, 80, 60, 50}},
				"x3": {{25, 135, 60, 25}},
			},
		},
		{
			name: "no columns and no items",
			src: `<div id=g style="display:inline-grid; padding:2px"></div>
				<div id=h style="display:grid; width:80px; grid-template-rows:10px 20px; row-gap:3px"></div>`,
			want: map[string][]fragRect{
				"g": {{0, 0, 4, 4}},
				"h": {{0, 4, 80, 33}},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectFragmentsFrom(t, tt.src, tt.want, "louis14 at d34ec4bb")
		})
	}
}

// nestedGridItems are the items next to the nested grid in the two tests
// below. The orthogonal one is measured by laying it out.
var nestedGridItems = []struct {
	name, item string
	// maxRuns is the layout runs of six nested grids at d34ec4bb.
	maxRuns int64
}{
	{"parallel", `<div>` + gridSizingBlock(1, 20, 10) + `</div>`, 350},
	{"orthogonal", `<div style="writing-mode:vertical-lr">` + gridSizingBlock(1, 20, 10) + `</div>`, 1795},
}

// nestedGrid opens a grid whose intrinsic columns hold item and the next one.
func nestedGrid(item string) string {
	return `<div style="display:grid; grid-template-columns:auto auto">` + item
}

// A grid measures its items once for both its intrinsic sizes. Measured twice,
// the grids nested in it would double their work at every level.
func TestNestedGridLayoutRuns(t *testing.T) {
	for _, tt := range nestedGridItems {
		t.Run(tt.name, func(t *testing.T) {
			open := func(int) string { return nestedGrid(tt.item) }
			if runs := nestedLayoutRuns(t, "", open, 6); runs > tt.maxRuns {
				t.Errorf("layout runs = %d, want at most %d", runs, tt.maxRuns)
			}
		})
	}
}

// BenchmarkNestedGridLayout times what TestNestedGridLayoutRuns counts, and the
// measures that lay nothing out.
func BenchmarkNestedGridLayout(b *testing.B) {
	for _, bb := range nestedGridItems {
		b.Run(bb.name, func(b *testing.B) {
			doc, err := html.Parse(gridPage(strings.Repeat(nestedGrid(bb.item), 6) + bb.item + strings.Repeat(`</div>`, 6)))
			if err != nil {
				b.Fatalf("html.Parse: %v", err)
			}
			for b.Loop() {
				NewLayoutEngine(800, 600).Layout(doc)
			}
		})
	}
}
