package layout

import (
	"strings"
	"testing"
)

// An SVG element without a layout object, for its conditional processing
// attributes or its place in a <switch>, increments no counter, and neither
// does the content in it. Chrome 159's results.
func TestSVGConditionalProcessing_Counters(t *testing.T) {
	const content = `<foreignObject width=9 height=9><div class=i></div></foreignObject>`
	for _, tt := range []struct{ name, html, want string }{
		{"foreignObject", `<svg>` + content + `</svg>`, "1"},
		{"content of a foreignObject that fails", `<svg><foreignObject requiredExtensions="x" width=9 height=9><div class=i></div></foreignObject></svg>`, "0"},
		{"foreignObject that fails", `<svg><foreignObject class=i requiredExtensions="x" width=9 height=9></foreignObject></svg>`, "0"},
		{"foreignObject in a g that fails", `<svg><g requiredExtensions="x">` + content + `</g></svg>`, "0"},
		{"first child of a switch", `<svg><switch>` + content + `<g/></switch></svg>`, "1"},
		{"second child of a switch", `<svg><switch><g/>` + content + `</switch></svg>`, "0"},
		{"shape", `<svg><rect class=i /></svg>`, "1"},
		{"shape that fails", `<svg><rect class=i requiredExtensions="x"/></svg>`, "0"},
		{"second shape of a switch", `<svg><switch><g/><rect class=i /></switch></svg>`, "0"},
		{"foreignObject in an outermost svg that fails", `<svg requiredExtensions="x">` + content + `</svg>`, "0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!DOCTYPE html><style>body{counter-reset:c}.i{counter-increment:c}#n::before{content:counter(c)}</style>`+tt.html+`<div id=n></div>`)
			if got := strings.Join(pseudoTexts(root, "::before"), " "); got != tt.want {
				t.Errorf("counter = %q, want %q", got, tt.want)
			}
		})
	}
}

// Nor do the elements without a layout object count for the initial value of a
// reversed counter, here seen in the number of the list's first item. The <ol>
// results are Chrome 159's; it has no reversed() in counter-reset, where CSS
// Lists 3 says the same of an element without a box (#counters-without-boxes).
func TestSVGConditionalProcessing_ReversedCounters(t *testing.T) {
	const item = `<foreignObject width=9 height=9><li></li></foreignObject>`
	for _, tt := range []struct{ name, svg, want string }{
		{"foreignObject", `<svg>` + item + `</svg>`, "2."},
		{"foreignObject that fails", `<svg><foreignObject requiredExtensions="x"><li></li></foreignObject></svg>`, "1."},
		{"second child of a switch", `<svg><switch><g/>` + item + `</switch></svg>`, "1."},
		{"outermost svg that fails", `<svg requiredExtensions="x">` + item + `</svg>`, "1."},
	} {
		for _, display := range []string{"block", "contents"} {
			t.Run(tt.name+", list display "+display, func(t *testing.T) {
				root := layoutRootTestHTML(t, `<!DOCTYPE html><div><ol reversed style="display:`+display+`"><li></li><div>`+tt.svg+`</div></ol></div>`)
				if got := pseudoTexts(root, "::marker"); len(got) == 0 || got[0] != tt.want {
					t.Errorf("markers = %q, want the first %q", got, tt.want)
				}
			})
		}
	}
	for _, tt := range []struct{ name, html, want string }{
		{"child", `<div class=r><svg><rect class=i requiredExtensions="x"/></svg><p class=i></p></div>`, "1"},
		{"following sibling", `<div><div class=r></div><svg class=i requiredExtensions="x"></svg><p class=i></p></div>`, "1"},
	} {
		t.Run("reversed(), "+tt.name, func(t *testing.T) {
			checkPseudoTexts(t, `<style>.r{counter-reset:reversed(c)}.i{counter-increment:c -1}p::before{content:counter(c)}</style>`+tt.html, "::before", tt.want)
		})
	}
}
