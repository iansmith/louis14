package layout

import "testing"

// TestEmptyInlineBoxStaysInItsEmptyParent checks that an inline box with nothing
// in it but other empty boxes has their tags between its own. A tag that got out
// gave the outer box the room of its own margin, or left it at one side of the
// line of a ruby text wider than it. The wants are Chrome 159's client rects,
// where a box with margins alone has no width.
func TestEmptyInlineBoxStaysInItsEmptyParent(t *testing.T) {
	const margins = `<span class=q style="background:#9f9;margin:0 3px 0 4px">`
	checkLinePositions(t, []linePositionCase{
		{"300px", "", `X` + margins + `<span></span></span>אב`, "300x10 |0:@0Xבא"},
		{"300px", "direction:rtl", `X` + margins + `<span></span></span>Y`, "300x10 |0:@273X@290Y"},
		{"300px", "direction:rtl", `אבX` + margins + `<span><span></span></span></span>`, "300x10 |0:@279Xבא"},
		{"300px", "direction:rtl", `<ruby>XXXX<rt class=q style="background:#9f9;padding:0 1px 0 4px"><span></span></rt></ruby>`, "300x10 |0:@260XXXX [260,-4,40,5]"},
	})
}
