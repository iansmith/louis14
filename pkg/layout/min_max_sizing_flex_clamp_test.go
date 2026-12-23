package layout

import "testing"

// A row flex container's intrinsic size adds up its items' min/max-content
// contributions, and each contribution is clamped by the item's own min and
// max sizes (LOU-1312). Sizes from Chrome 158 headless.
func TestFlexIntrinsicContributionIsClampedByItemMinMax(t *testing.T) {
	canvas := func(style string) string { return `<canvas width=40 height=10 style="` + style + `"></canvas>` }
	for _, tc := range []struct {
		name, wrapper, item string
		width, height       float64
	}{
		{"checkbox min-width", "", `<input type=checkbox style="margin:0;min-width:20px;min-height:20px">`, 20, 20},
		{"vertical radio min-width", "writing-mode:vertical-rl;", `<input type=radio style="margin:0;min-width:20px;min-height:20px">`, 20, 20},
		{"canvas min-width", "", canvas("min-width:60px"), 60, 15},
		{"canvas max-width", "", canvas("max-width:20px"), 20, 5},
		{"canvas margins and min-width", "", canvas("min-width:60px;margin:0 5px"), 70, 15},
		{"vertical canvas min-height", "writing-mode:vertical-rl;", canvas("min-height:60px"), 240, 60},
		{"width over max-width", "", `<div style="width:100px;max-width:30px">XX</div>`, 30, 10},
		{"flex-basis content, width over max-width", "", `<div style="flex-basis:content;width:100px;max-width:30px">XX</div>`, 30, 10},
		{"vertical height over max-height", "writing-mode:vertical-rl;", `<div style="height:100px;max-height:30px">XX</div>`, 10, 30},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, keyword := range []string{"max-content", "min-content"} {
				got := oofPageRects(t, `<!DOCTYPE html><body style="margin:0;font:10px/1 Ahem">`+
					`<div id=w style="display:flex;width:`+keyword+`;`+tc.wrapper+`">`+tc.item+`</div>`)
				checkRectsFrom(t, got, map[string][]fragRect{"w": {{0, 0, tc.width, tc.height}}}, "Chrome 158, "+keyword)
			}
		})
	}
}
