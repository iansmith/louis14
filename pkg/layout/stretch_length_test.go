package layout

import (
	"strings"
	"testing"
)

// stretchSection is the item of most stretch cases, with 30px by 10px of
// content. ITEM stands for the style of the case, after the common one.
func stretchSection(common string) string {
	return `<section id=i style="` + common + `ITEM"><p style="width:30px;height:10px;margin:0"></p></section>`
}

// stretchCase is a container's and an item's style, and what Chrome 159 gives
// for them: x and y of the item in the container, its width and height, and the
// height of the container.
type stretchCase struct {
	name, container, item string
	want                  [5]float64
}

// TestStretchLength lays out `stretch` and -webkit-fill-available as sizes
// (the kStretch cases of ResolveInlineLengthInternal and
// ResolveBlockLengthInternal, core/layout/length_utils.cc:46-65 and :178-199 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the border box fills the
// available size less the margins, whatever box-sizing is; without a definite
// available size a block size is the content's and a limit does not apply.
// `100%` is not that.
func TestStretchLength(t *testing.T) {
	for _, group := range []struct {
		name, items string
		cases       []stretchCase
	}{
		{"block", stretchSection(""), []stretchCase{
			{"height, margins collapse through the container", "height:100px", "margin:5px;height:stretch", [5]float64{5, 0, 190, 100, 100}},
			{"min-height, margins collapse through the container", "height:100px", "margin:5px;min-height:stretch", [5]float64{5, 0, 190, 100, 100}},
			{"max-height, margins collapse through the container", "height:100px", "margin:5px;height:200px;max-height:stretch", [5]float64{5, 0, 190, 100, 100}},
			{"height, only the end margin collapses", "height:100px;border-top:3px solid", "margin:5px;height:stretch", [5]float64{5, 8, 190, 95, 103}},
			{"max-height, only the end margin collapses", "height:100px;border-top:3px solid", "margin:5px;height:200px;max-height:stretch", [5]float64{5, 8, 190, 95, 103}},
			{"height in a formatting context", "height:100px;overflow:hidden", "margin:5px;height:stretch", [5]float64{5, 5, 190, 90, 100}},
			{"min-height in a formatting context", "height:100px;overflow:hidden", "margin:5px;min-height:stretch", [5]float64{5, 5, 190, 90, 100}},
			{"max-height in a formatting context", "height:100px;overflow:hidden", "margin:5px;height:200px;max-height:stretch", [5]float64{5, 5, 190, 90, 100}},
			{"100% is no stretch", "height:100px;overflow:hidden", "margin:5px;height:100%", [5]float64{5, 5, 190, 100, 100}},
			{"width", "height:100px;overflow:hidden", "margin:5px;width:stretch", [5]float64{5, 5, 190, 10, 100}},
			{"min-width", "height:100px;overflow:hidden", "margin:5px;width:20px;min-width:stretch", [5]float64{5, 5, 190, 10, 100}},
			{"max-width", "height:100px;overflow:hidden", "margin:5px;width:500px;max-width:stretch", [5]float64{5, 5, 190, 10, 100}},
			{"both sizes are the border box", "height:100px;overflow:hidden", "margin:5px;padding:2px;border:1px solid;width:stretch;height:stretch", [5]float64{5, 5, 190, 90, 100}},
			{"both sizes, box-sizing", "height:100px;overflow:hidden", "margin:5px;padding:2px;border:1px solid;box-sizing:border-box;width:stretch;height:stretch", [5]float64{5, 5, 190, 90, 100}},
			{"height in an auto height", "", "margin:5px;height:stretch", [5]float64{5, 0, 190, 10, 10}},
			{"max-height in an auto height", "", "margin:5px;height:50px;max-height:stretch", [5]float64{5, 0, 190, 50, 50}},
			{"min-height in an auto height", "", "margin:5px;min-height:stretch", [5]float64{5, 0, 190, 10, 10}},
			{"height in a vertical box", "height:100px", "writing-mode:vertical-lr;margin:5px;height:stretch", [5]float64{5, 0, 30, 100, 100}},
			{"width in a vertical box", "height:100px", "writing-mode:vertical-lr;margin:5px;width:stretch", [5]float64{5, 0, 190, 10, 100}},
			{"height with a ratio", "height:100px", "aspect-ratio:2;margin:5px;height:stretch", [5]float64{5, 0, 200, 100, 100}},
			{"width with a ratio", "height:100px", "aspect-ratio:2;margin:5px;width:stretch", [5]float64{5, 0, 190, 95, 100}},
			{"-webkit-fill-available", "", "margin:5px;width:33px;width:-webkit-fill-available", [5]float64{5, 0, 190, 10, 10}},
			{"width in a shrink-to-fit container", "float:left;width:auto", "margin:5px;width:stretch", [5]float64{5, 5, 30, 10, 20}},
			{"min-width in a shrink-to-fit container", "float:left;width:auto", "margin:5px;width:10px;min-width:stretch", [5]float64{5, 5, 10, 10, 20}},
			{"max-width in a shrink-to-fit container", "float:left;width:auto", "margin:5px;width:50px;max-width:stretch", [5]float64{5, 5, 50, 10, 20}},
			{"both with a ratio", "height:100px", "aspect-ratio:2;margin:5px;width:stretch;height:stretch", [5]float64{5, 0, 190, 100, 100}},
			{"min-height with a ratio is no more than the width it gives", "height:100px;overflow:hidden", "aspect-ratio:2;margin:3px;min-height:stretch", [5]float64{3, 3, 194, 97, 100}},
			{"height of a vertical box in columns", "columns:2;height:100px", "writing-mode:vertical-lr;height:stretch", [5]float64{0, 0, 30, 100, 100}},
		}},
		{"float", stretchSection("float:left;margin:5px 3px 7px 9px;padding:2px;border:1px solid;"), []stretchCase{
			{"height", "height:100px", "height:stretch", [5]float64{9, 5, 36, 88, 100}},
			{"max-height", "height:100px", "height:200px;max-height:stretch", [5]float64{9, 5, 36, 88, 100}},
			{"width", "height:100px", "width:stretch", [5]float64{9, 5, 188, 16, 100}},
			{"min-width", "height:100px", "min-width:stretch", [5]float64{9, 5, 188, 16, 100}},
			{"height: 100%", "height:100px", "height:100%", [5]float64{9, 5, 36, 106, 100}},
		}},
		{"absolutely positioned", stretchSection("position:absolute;inset:10px 20px;margin:5px 3px 7px 9px;padding:2px;border:1px solid;"), []stretchCase{
			{"height", "height:100px", "height:stretch", [5]float64{29, 15, 148, 68, 100}},
			{"width", "height:100px", "width:stretch", [5]float64{29, 15, 148, 68, 100}},
			{"min-height and min-width", "height:100px", "height:5px;width:5px;min-height:stretch;min-width:stretch", [5]float64{29, 15, 148, 68, 100}},
			{"max-height and max-width", "height:100px", "height:500px;width:500px;max-height:stretch;max-width:stretch", [5]float64{29, 15, 148, 68, 100}},
			{"height: 100%", "height:100px", "height:100%", [5]float64{29, 15, 148, 106, 100}},
		}},
		{"canvas", `<canvas id=i style="display:block;ITEM"></canvas>`, []stretchCase{
			{"height", "height:100px;overflow:hidden", "margin:5px;height:stretch", [5]float64{5, 5, 180, 90, 100}},
			{"min-height below the height", "height:100px;overflow:hidden", "margin:5px;min-height:stretch", [5]float64{5, 5, 300, 150, 100}},
			{"max-height", "height:100px;overflow:hidden", "margin:5px;height:200px;max-height:stretch", [5]float64{5, 5, 180, 90, 100}},
			{"width", "height:100px;overflow:hidden", "margin:5px;width:stretch", [5]float64{5, 5, 190, 95, 100}},
			{"both", "height:100px;overflow:hidden", "margin:5px;width:stretch;height:stretch", [5]float64{5, 5, 190, 90, 100}},
			{"height: 100%", "height:100px;overflow:hidden", "margin:5px;height:100%", [5]float64{5, 5, 200, 100, 100}},
			{"width in a shrink-to-fit container", "float:left;width:auto", "margin:5px;width:stretch", [5]float64{5, 5, 300, 150, 160}},
			{"min-width in a shrink-to-fit container", "float:left;width:auto", "margin:5px;width:10px;min-width:stretch", [5]float64{5, 5, 10, 5, 15}},
			{"max-width in a shrink-to-fit container", "float:left;width:auto", "margin:5px;width:50px;max-width:stretch", [5]float64{5, 5, 50, 25, 35}},
			{"both in a grid area", "display:grid;grid-template-rows:60px", "margin:5px;width:stretch;height:stretch", [5]float64{5, 5, 190, 50, 60}},
			{"height in a column its size gives", "display:grid;justify-content:start;grid-template-rows:60px", "margin:5px;height:stretch", [5]float64{5, 5, 100, 50, 60}},
		}},
		{"slider", `<input type=range id=i style="ITEM">`, []stretchCase{
			{"a slider adds its size to a shrink-to-fit container", "float:left;width:auto", "width:stretch", [5]float64{2, 2, 129, 16, 22}},
		}},
		{"grid item", stretchSection(""), []stretchCase{
			{"height less the margins", "display:grid;grid-template-rows:60px", "margin:5px 0 0;height:stretch", [5]float64{0, 5, 200, 55, 60}},
			{"max-height less the margins", "display:grid;grid-template-rows:60px", "margin:5px;height:200px;max-height:stretch", [5]float64{5, 5, 190, 50, 60}},
			{"min-height less the margins", "display:grid;grid-template-rows:60px", "margin:5px;align-self:start;min-height:stretch", [5]float64{5, 5, 190, 50, 60}},
			{"height: 100% is the whole area", "display:grid;grid-template-rows:60px", "margin:5px;height:100%", [5]float64{5, 5, 190, 60, 60}},
			{"width less the margins", "display:grid;grid-template-rows:60px", "margin:5px;justify-self:start;width:stretch", [5]float64{5, 5, 190, 50, 60}},
			{"max-height in an auto row does not apply", "display:grid;height:100px", "height:200px;max-height:stretch", [5]float64{0, 0, 200, 200, 100}},
		}},
		{"flex item beside a 60px tall one", `<div style="flex:none;width:20px;height:60px"></div>` + stretchSection(""), []stretchCase{
			{"cross size of a wrapping line", "display:flex;flex-wrap:wrap", "height:stretch", [5]float64{20, 0, 30, 60, 60}},
			{"cross size of a container with a minimum", "display:flex;min-height:100px;contain:size", "height:stretch", [5]float64{20, 0, 30, 100, 100}},
			{"cross size less the margins", "display:flex;height:100px", "margin:5px;height:stretch", [5]float64{25, 5, 30, 90, 100}},
			{"cross max-height", "display:flex;height:100px", "margin:5px;height:200px;max-height:stretch", [5]float64{25, 5, 30, 90, 100}},
			{"100% of a row of auto height", "display:flex;flex-wrap:wrap", "height:100%", [5]float64{20, 0, 30, 10, 60}},
			{"max-height 50% of a row of auto height", "display:flex", "height:40px;max-height:50%", [5]float64{20, 0, 30, 40, 60}},
		}},
		{"flex item", stretchSection(""), []stretchCase{
			{"basis less the margins", "display:flex", "margin:5px;flex:0 0 stretch", [5]float64{5, 5, 190, 10, 20}},
			{"main size less the margins", "display:flex", "margin:5px;width:stretch;flex:none", [5]float64{5, 5, 190, 10, 20}},
			{"column height", "display:flex;flex-direction:column;height:100px", "margin:5px;height:stretch;flex:none", [5]float64{5, 5, 190, 90, 100}},
			{"column min-height", "display:flex;flex-direction:column;height:100px", "margin:5px;min-height:stretch;flex:none", [5]float64{5, 5, 190, 90, 100}},
			{"column max-height", "display:flex;flex-direction:column;height:100px", "margin:5px;height:200px;max-height:stretch;flex:none", [5]float64{5, 5, 190, 90, 100}},
			{"height in a vertical row", "writing-mode:vertical-lr;display:flex;height:100px", "height:stretch;flex:none", [5]float64{0, 0, 200, 100, 100}},
			{"height in a vertical row of auto height", "writing-mode:vertical-lr;display:flex", "height:stretch;flex:none", [5]float64{0, 0, 200, 10, 10}},
		}},
		{"table in a column flexbox", `<table id=i style="border-spacing:0;ITEM"><tr><td style="padding:0"><p style="width:30px;height:10px;margin:0"></p></table>`, []stretchCase{
			{"max-height below the rows", "display:flex;flex-direction:column;height:7px", "max-height:stretch", [5]float64{0, 0, 200, 10, 7}},
			{"max-height: 7px", "display:flex;flex-direction:column", "max-height:7px", [5]float64{0, 0, 200, 10, 10}},
		}},
		{"quirks mode", stretchSection("display:inline-block;"), []stretchCase{
			{"height in an auto height", "", "height:stretch", [5]float64{0, 0, 30, 10, 10}},
			{"max-height in an auto height", "", "height:200px;max-height:stretch", [5]float64{0, 0, 30, 200, 200}},
			{"width", "", "width:stretch", [5]float64{0, 0, 200, 10, 10}},
			{"height", "height:100px", "height:stretch", [5]float64{0, 0, 30, 100, 100}},
		}},
	} {
		doctype := "<!DOCTYPE html>"
		if group.name == "quirks mode" {
			doctype = ""
		}
		for _, tc := range group.cases {
			t.Run(group.name+"/"+tc.name, func(t *testing.T) {
				fl := layoutFallbackHTML(t, doctype+`<body style="margin:0"><div style="display:flow-root">`+
					`<div id=c style="position:relative;width:200px;`+tc.container+`">`+
					strings.ReplaceAll(group.items, "ITEM", tc.item)+`</div></div>`, nil)
				c, i := findBox(fl.root, byID("c")), findBox(fl.root, byID("i"))
				if c == nil || i == nil {
					t.Fatalf("no box: container %s, item %s", boxDims(c), boxDims(i))
				}
				if got := [5]float64{i.X - c.X, i.Y - c.Y, i.Width, i.Height, c.Height}; got != tc.want {
					t.Errorf("container %q, item %q: x, y, width, height and container height = %v, want %v", tc.container, tc.item, got, tc.want)
				}
			})
		}
	}
}

// TestStretchOnTableColumns lays out `stretch` on a <col> and on a <td>. It
// is no percentage and no fixed size: as a width it is auto, and as a limit it
// does not apply (InlineSizesFromStyle, which takes only fixed and percentage
// lengths, and the indefinite available size of CreateCellInlineConstraint,
// core/layout/table/table_layout_algorithm_types.cc:24-78 and :156 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The widths of the first cell are
// Chrome 159's.
func TestStretchOnTableColumns(t *testing.T) {
	for _, tc := range []struct {
		name, table, style, second string
		want                       float64
	}{
		{"width", "width:200px", "width:KEYWORD", "", 100},
		{"width beside 120px", "width:200px", "width:KEYWORD", "width:120px", 80},
		{"min-width beside 120px", "width:200px", "min-width:KEYWORD", "width:120px", 80},
		{"max-width beside 120px", "width:200px", "max-width:KEYWORD", "width:120px", 80},
		{"min-width of 50px", "width:200px", "width:50px;min-width:KEYWORD", "", 50},
		{"max-width of 50px", "width:200px", "width:50px;max-width:KEYWORD", "", 50},
		{"min-width of 50px in an auto table", "", "width:50px;min-width:KEYWORD", "", 50},
		{"max-width of 50px in an auto table", "", "width:50px;max-width:KEYWORD", "", 50},
		{"min-width of 50px in a fixed auto table", "table-layout:fixed", "width:50px;min-width:KEYWORD", "", 50},
	} {
		for _, keyword := range []string{"stretch", "-webkit-fill-available"} {
			style := strings.ReplaceAll(tc.style, "KEYWORD", keyword)
			for _, on := range []struct{ element, col, td string }{{"col", style, ""}, {"td", "", style}} {
				t.Run(on.element+"/"+tc.name+"/"+keyword, func(t *testing.T) {
					const content = `<p style="width:30px;height:10px;margin:0"></p>`
					fl := layoutFallbackHTML(t, `<!DOCTYPE html><body style="margin:0"><table style="border-spacing:0;`+tc.table+`">`+
						`<col style="`+on.col+`"><tr><td id=i style="padding:0;`+on.td+`">`+content+
						`<td style="padding:0;`+tc.second+`">`+content+`</table>`, nil)
					i := findBox(fl.root, byID("i"))
					if i == nil {
						t.Fatal("no box for the cell")
					}
					if i.Width != tc.want {
						t.Errorf("first cell is %vpx wide, want %vpx", i.Width, tc.want)
					}
				})
			}
		}
	}
}
