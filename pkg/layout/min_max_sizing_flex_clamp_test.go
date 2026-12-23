package layout

import "testing"

// A row flex container's intrinsic size adds up its items' min/max-content
// contributions, and each contribution is clamped by the item's own min and
// max sizes (LOU-1335). Sizes from Chrome 158 headless.
func TestFlexIntrinsicContributionIsClampedByItemMinMax(t *testing.T) {
	canvas := func(style string) string { return `<canvas width=40 height=10 style="` + style + `"></canvas>` }
	checkFlexContributions(t, []flexContributionCase{
		{"checkbox min-width", "", `<input type=checkbox style="margin:0;min-width:20px;min-height:20px">`, 20, 20, 0},
		{"vertical radio min-width", "writing-mode:vertical-rl;", `<input type=radio style="margin:0;min-width:20px;min-height:20px">`, 20, 20, 0},
		{"canvas min-width", "", canvas("min-width:60px"), 60, 15, 0},
		{"canvas max-width", "", canvas("max-width:20px"), 20, 5, 0},
		{"canvas margins and min-width", "", canvas("min-width:60px;margin:0 5px"), 70, 15, 0},
		{"vertical canvas min-height", "writing-mode:vertical-rl;", canvas("min-height:60px"), 240, 60, 0},
		{"width over max-width", "", `<div style="width:100px;max-width:30px">XX</div>`, 30, 10, 0},
		{"flex-basis content, width over max-width", "", `<div style="flex-basis:content;width:100px;max-width:30px">XX</div>`, 30, 10, 0},
		{"vertical height over max-height", "writing-mode:vertical-rl;", `<div style="height:100px;max-height:30px">XX</div>`, 10, 30, 0},
	})
}

// A percentage min or max width is unset in the intrinsic size, a
// min-content or max-content one holds there, and a wrapping container's
// min-content size takes each contribution as it is (LOU-1335). Sizes from
// Chrome 158 headless.
func TestFlexIntrinsicContributionOfPercentageAndKeywordSizes(t *testing.T) {
	div := func(style, text string) string { return `<div style="` + style + `">` + text + `</div>` }
	const vertical = "writing-mode:vertical-rl;"
	checkFlexContributions(t, []flexContributionCase{
		{"percentage max-width", "", div("width:10px;max-width:50%", "XX"), 10, 10, 0},
		{"percentage max-width, no shrink", "", div("max-width:50%;flex:none", "XXXX"), 40, 10, 0},
		{"percentage width", "", div("width:50%", "XXXX"), 40, 10, 0},
		{"vertical percentage max-height", vertical, div("height:10px;max-height:50%", "XX"), 10, 10, 0},
		{"flex basis over content", "", div("flex:0 0 70px", "XX"), 70, 10, 20},
		{"width max-content", "", div("width:max-content", "XX XXXX"), 70, 10, 0},
		{"width min-content", "", div("width:min-content", "XX XXXX"), 40, 20, 0},
		{"vertical height max-content", vertical, div("height:max-content", "XX XXXX"), 10, 70, 0},
		{"min-width max-content over width", "", div("flex:1 0 auto;width:10px;min-width:max-content", "XXXX"), 40, 10, 0},
		{"aspect-ratio under max-width min-content", "", div("width:10px;max-width:min-content;aspect-ratio:2/1;height:20px", ""), 10, 20, 0},
		{"vertical aspect-ratio under max-height min-content", vertical, div("width:20px;height:40px;max-height:min-content;aspect-ratio:2/1", ""), 20, 10, 0},
		{"auto ratio takes the content box", "", div("box-sizing:border-box;padding:0 5px;aspect-ratio:auto 2/1;height:20px;width:100px;max-width:min-content", ""), 50, 20, 0},
		{"bare ratio takes the border box", "", div("box-sizing:border-box;padding:0 5px;aspect-ratio:2/1;height:20px;width:100px;max-width:min-content", ""), 40, 20, 0},
		{"border-box flex basis", "", div("flex:0 0 70px;box-sizing:border-box;padding:0 10px", "XX"), 70, 10, 40},
		{"border-box calc flex basis", "", div("flex-shrink:0;flex-basis:calc(60px + 10px);box-sizing:border-box;padding:0 10px", "XX"), 70, 10, 40},
		{"vertical border-box flex basis", vertical, div("flex:0 0 70px;box-sizing:border-box;padding:10px 0", "XX"), 10, 70, 0},
	})
}

// The hypothetical main size an item that cannot flex contributes is at
// least its automatic minimum size (LOU-1335). Sizes from Chrome 158
// headless.
func TestFlexIntrinsicContributionHasTheAutomaticMinimum(t *testing.T) {
	div := func(style, text string) string { return `<div style="` + style + `">` + text + `</div>` }
	const vertical = "writing-mode:vertical-rl;"
	checkFlexContributions(t, []flexContributionCase{
		{"zero basis", "", div("flex:0 0 0", "XXXX"), 40, 10, 0},
		{"border-box zero basis", "", div("flex:0 0 0;box-sizing:border-box;padding:0 20px", "XXXX"), 80, 10, 0},
		{"border-box basis under content", "", div("flex:0 0 60px;box-sizing:border-box;padding:0 20px", "XXXX"), 80, 10, 0},
		{"border-box basis, max-width min-content", "", div("flex:0 0 70px;box-sizing:border-box;padding:0 20px;max-width:min-content", "XX XXXX"), 80, 20, 0},
		{"specified size suggestion", "", div("flex:0 0 0;width:20px", "XXXX"), 20, 10, 0},
		{"percentage width is no suggestion", "", div("flex:0 0 0;width:10%", "XXXX"), 40, 10, 0},
		{"max-width caps it", "", div("flex:0 0 0;max-width:30px", "XXXX"), 30, 10, 0},
		{"min-width zero", "", div("flex:0 0 0;min-width:0", "XXXX"), 0, 10, 40},
		{"explicit max-content minimum replaces it", "", div("flex:0 0 70px;width:100px;min-width:max-content", "XX XXXX"), 70, 10, 100},
		{"scroll container", "", div("flex:0 0 0;overflow:hidden", "XXXX"), 0, 10, 40},
		{"overflow clip", "", div("flex:0 0 0;overflow:clip", "XXXX"), 40, 10, 0},
		{"canvas", "", `<canvas width=40 height=10 style="flex:0 0 0"></canvas>`, 40, 10, 0},
		{"transferred size", "", div("flex:0 0 0;height:20px;aspect-ratio:2/1", ""), 40, 20, 0},
		{"vertical zero basis", vertical, div("flex:0 0 0;padding:5px 0", "XXXX"), 10, 50, 0},
		{"vertical specified size suggestion", vertical, div("flex:0 0 0;height:20px", "XXXX"), 10, 20, 0},
	})
}

type flexContributionCase struct {
	name, wrapper, item    string
	width, height, wrapped float64 // wrapped: the wrapping width, if it differs
}

// checkFlexContributions checks the size of a max-content, min-content and
// wrapping min-content flex container around each case's item.
func checkFlexContributions(t *testing.T, cases []flexContributionCase) {
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := tc.wrapped
			if wrapped == 0 {
				wrapped = tc.width
			}
			for _, c := range []struct {
				style string
				width float64
			}{
				{"width:max-content", tc.width},
				{"width:min-content", tc.width},
				{"width:min-content;flex-wrap:wrap", wrapped},
			} {
				got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0;font:10px/1 Ahem">`+
					`<div id=w style="display:flex;`+c.style+`;`+tc.wrapper+`">`+tc.item+`</div>`)
				checkRectsFrom(t, got, map[string][]fragRect{"w": {{0, 0, c.width, tc.height}}}, "Chrome 158, "+c.style)
			}
		})
	}
}
