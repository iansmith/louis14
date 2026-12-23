package layout

import (
	"fmt"
	"testing"
)

// minContentContainers are the min-content containers a child's min-content
// contribution is read from.
var minContentContainers = []struct{ name, style string }{
	{"flex", "display:flex;width:min-content"},
	{"block", "width:min-content"},
	{"inline-block", "display:inline-block;width:min-content"},
	{"float", "float:left;width:min-content"},
}

// controlContainerWidth is the width of a container of the given style around
// one control.
func controlContainerWidth(t *testing.T, container, control, style string) float64 {
	t.Helper()
	return wrappedControlWidth(t, `<div id=w style="`+container+`">`, `</div>`, control, style)
}

// wrappedControlWidth is the width of the box with id w in the markup open and
// end put around one control. The control has no margin and 8px of inline
// border and padding.
func wrappedControlWidth(t *testing.T, open, end, control, style string) float64 {
	t.Helper()
	got := oofPageRects(t, ahemPage+open+fmt.Sprintf(control,
		"margin:0;border:2px solid;padding:1px 2px;"+style)+end)
	if len(got["w"]) != 1 {
		t.Fatalf("w fragments = %v, want one", got["w"])
	}
	return got["w"][0].w
}

// A percentage width, never a percentage max-width, compresses the
// min-content contribution of a text control, <select>, file input or range
// input, to the width resolved against zero (Blink's
// ContentMinimumInlineSize; LOU-1335). Widths from Chrome 158 headless. Where
// a control keeps its size only equality with the same control without the
// percentage is checked: louis14's natural sizes differ from Chrome's.
func TestPercentageWidthControlContentMinimum(t *testing.T) {
	controls := []struct{ name, html string }{
		{"text", `<input style="%s">`},
		{"password", `<input type=password style="%s">`},
		{"text-appearance-none", `<input style="appearance:none;%s">`},
		{"textarea", `<textarea style="%s"></textarea>`},
		{"select", `<select style="%s"></select>`},
		{"file", `<input type=file style="%s">`},
		{"range", `<input type=range style="%s">`},
	}
	compressed := []struct {
		style                 string
		borderBox, contentBox float64
	}{
		{"width:100%", 8, 8},
		{"width:calc(50% + 20px)", 20, 28},
		{"width:100%;min-width:30px", 30, 38},
		{"width:100%;max-width:100%", 8, 8},
	}
	// Each pair is a style and the same style without its percentage.
	kept := []struct{ style, without string }{
		{"max-width:100%", ""},
		{"max-width:50%", ""},
		{"max-width:100%;min-width:30px", "min-width:30px"},
	}
	for _, control := range controls {
		for _, sizing := range []string{"border-box", "content-box"} {
			prefix := "box-sizing:" + sizing + ";"
			for _, c := range minContentContainers {
				name := control.name + "/" + sizing + "/" + c.name + "/"
				for _, tc := range compressed {
					t.Run(name+tc.style, func(t *testing.T) {
						want := tc.borderBox
						if sizing == "content-box" {
							want = tc.contentBox
						}
						if got := controlContainerWidth(t, c.style, control.html, prefix+tc.style); got != want {
							t.Errorf("width = %v, want %v (Chrome 158)", got, want)
						}
					})
				}
				for _, tc := range kept {
					t.Run(name+tc.style, func(t *testing.T) {
						want := controlContainerWidth(t, c.style, control.html, prefix+tc.without)
						if got := controlContainerWidth(t, c.style, control.html, prefix+tc.style); got != want {
							t.Errorf("width = %v, want %v, as without the percentage", got, want)
						}
					})
				}
			}
		}
	}
}

// A percentage width compresses no other input control: Blink's
// ContentMinimumInlineSize leaves them their content size (LOU-1335). The
// reference is width:auto, which sizes louis14's control from the same
// natural size a percentage that does not resolve does.
func TestPercentageWidthKeepsOtherControlSizes(t *testing.T) {
	for _, kind := range []string{"checkbox", "radio", "button", "submit", "reset", "color"} {
		control := `<input type=` + kind + ` style="%s">`
		for _, sizing := range []string{"border-box", "content-box"} {
			prefix := "box-sizing:" + sizing + ";"
			for _, c := range minContentContainers {
				for _, style := range []string{"width:100%", "width:calc(50% + 20px)"} {
					t.Run(kind+"/"+sizing+"/"+c.name+"/"+style, func(t *testing.T) {
						want := controlContainerWidth(t, c.style, control, prefix+"width:auto")
						if got := controlContainerWidth(t, c.style, control, prefix+style); got != want {
							t.Errorf("width = %v, want %v, as with width:auto", got, want)
						}
					})
				}
			}
		}
	}
}

// A percentage min or max inline-size does not resolve in an intrinsic
// contribution (MinMaxConstraintSpaceBuilder leaves the percentage
// resolution inline-size indefinite), so beside a percentage width it changes
// nothing in a shrink-to-fit parent (LOU-1335). Chrome 158 gives a text input
// with width:100% and max-width:100% its natural width in a float.
func TestPercentageMinMaxDoesNotResolveForControlContribution(t *testing.T) {
	controls := []struct{ name, html string }{
		{"text", `<input style="%s">`},
		{"textarea", `<textarea style="%s"></textarea>`},
		{"select", `<select style="%s"></select>`},
		{"range", `<input type=range style="%s">`},
		{"checkbox", `<input type=checkbox style="%s">`},
	}
	// Each parent takes its width from the control's contribution.
	parents := []struct{ name, open, close string }{
		{"float", `<div id=w style="float:left">`, `</div>`},
		{"inline-block", `<div id=w style="display:inline-block">`, `</div>`},
		{"max-content", `<div id=w style="width:max-content">`, `</div>`},
		{"flex-wrapper", `<div id=w style="display:flex;width:max-content"><div>`, `</div></div>`},
		{"table", `<table id=w style="border-spacing:0"><tr><td style="padding:0">`, `</td></tr></table>`},
		// A containing block of definite height reaches the contribution with
		// a definite percentage resolution inline-size; one of auto height
		// does not. Both must give the same answer.
		{"abspos-wrapper", `<div style="position:relative;width:400px"><div id=w style="position:absolute"><div>`, `</div></div></div>`},
		{"abspos-wrapper-definite-height", `<div style="position:relative;width:400px;height:40px"><div id=w style="position:absolute"><div>`, `</div></div></div>`},
	}
	styles := []struct{ style, without string }{
		{"width:100%;max-width:100%", "width:100%"},
		{"width:100%;max-width:50%", "width:100%"},
		{"width:calc(50% + 20px);max-width:100%", "width:calc(50% + 20px)"},
		{"width:100%;min-width:50%", "width:100%"},
	}
	for _, control := range controls {
		for _, parent := range parents {
			for _, tc := range styles {
				t.Run(control.name+"/"+parent.name+"/"+tc.style, func(t *testing.T) {
					want := wrappedControlWidth(t, parent.open, parent.close, control.html, tc.without)
					if got := wrappedControlWidth(t, parent.open, parent.close, control.html, tc.style); got != want {
						t.Errorf("width = %v, want %v, as with %s", got, want, tc.without)
					}
				})
			}
		}
	}
}
