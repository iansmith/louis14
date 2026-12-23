package layout

import "testing"

// A percentage width or max-width does not compress a checkbox's or radio
// button's min-content contribution, as it does a replaced box's: Blink lays
// neither out as LayoutReplaced (LOU-1335). Widths from Chrome 158 headless.
// The controls take no border or padding here, as Chrome's theme gives them
// none and louis14's user-agent border does. Only the container's width is
// checked: the control's own box still keeps a square ratio in louis14.
func TestPercentageSizedToggleControlKeepsMinContentContribution(t *testing.T) {
	containers := []struct{ name, style string }{
		{"flex", "display:flex;width:min-content"},
		{"block", "width:min-content"},
		{"inline-block", "display:inline-block;width:min-content"},
		{"float", "float:left;width:min-content"},
	}
	cases := []struct {
		item  string
		width float64
	}{
		{"width:100%", 13},
		{"width:50%", 13},
		{"width:calc(50% + 2px)", 13},
		{"max-width:100%", 13},
		{"max-width:50%", 13},
		{"max-width:100%;min-width:5px", 13},
		{"max-width:100%;min-width:20px", 20},
		{"width:100%;min-width:20px", 20},
		// Without the native appearance there is no size to keep.
		{"appearance:none;width:100%", 0},
		{"-webkit-appearance:none;max-width:100%", 0},
		{"appearance:NONE;width:100%", 0},
		{"-webkit-appearance:None;max-width:100%", 0},
	}
	for _, kind := range []string{"checkbox", "radio"} {
		for _, tc := range cases {
			for _, c := range containers {
				t.Run(kind+"/"+tc.item+"/"+c.name, func(t *testing.T) {
					got := oofPageRects(t, ahemPage+`<div id=w style="`+c.style+`">`+
						`<input type=`+kind+` style="margin:0;border:0;padding:0;`+tc.item+`"></div>`)
					if w := got["w"]; len(w) != 1 || w[0].w != tc.width {
						t.Errorf("w fragments = %v, want width %v (Chrome 158)", w, tc.width)
					}
				})
			}
		}
	}
}
