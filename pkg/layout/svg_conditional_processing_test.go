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
