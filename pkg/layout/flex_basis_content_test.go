package layout

import (
	"fmt"
	"testing"
)

// LOU-840. flex-basis: content is the item's max-content size, measured in
// the same item space flex-basis: auto with an auto main size uses: the
// kContent case of ResolveMainInlineLength → MinMaxSizesFunc(kContent)
// (flex/flex_layout_algorithm.cc:960-1008 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The item's own height:100%
// resolves against the container, and a height:100% canvas transfers that
// height through its ratio.
func TestFlexBasisContent_SameAsAutoWithAutoMainSize(t *testing.T) {
	const item = `<div id="t" style="border:5px solid green;height:100%%;flex-basis:%s;box-sizing:border-box;min-width:0;flex-shrink:0"><canvas width="10" height="10" style="width:100%%;height:100%%;border:5px solid green;box-sizing:border-box"></canvas></div>`
	for _, basis := range []string{"auto", "content"} {
		t.Run(basis, func(t *testing.T) {
			// intrinsic-percent-replaced-019, without the abspos wrapper; a
			// wide container, flex-shrink:0 and min-width:0 make the
			// item's width its flex basis.
			src := `<!DOCTYPE html><body style="margin:0"><div style="width:300px;height:90px;display:flex;border:5px solid green;box-sizing:border-box">` +
				fmt.Sprintf(item, basis) + `</div>`
			b := findBoxByID(layoutRootTestHTML(t, src), "t")
			if b == nil {
				t.Fatal("no #t box")
			}
			if b.Width != 80 {
				t.Errorf("item width = %v, want 80 (canvas 70 = its 100%% height, plus the item's border)", b.Width)
			}
		})
	}
}

// A content-based flex basis ignores the item's own main size: Blink's
// MinMaxSizesFunc(kContent) / BlockSizeFunc(kContent) measure the content
// (flex/flex_layout_algorithm.cc:960-985 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Each item's content is 50px
// wide and 20px tall; flex-shrink:0 and a zero min size make the item's main
// size its flex basis.
func TestFlexBasisContent_IgnoresOwnMainSize(t *testing.T) {
	tests := []struct {
		name string
		html string
		main func(b *Box) float64
		want float64
	}{
		{
			name: "row, flex-basis content, width 100px",
			html: `<div style="display:flex;width:300px"><div id="t" style="flex-basis:content;width:100px;flex-shrink:0;min-width:0"><div style="width:50px;height:20px"></div></div></div>`,
			main: func(b *Box) float64 { return b.Width },
			want: 50,
		},
		{
			name: "column, flex-basis content, height 50px",
			html: `<div style="display:flex;flex-direction:column"><div id="t" style="flex-basis:content;height:50px;flex-shrink:0;min-height:0"><div style="width:50px;height:20px"></div></div></div>`,
			main: func(b *Box) float64 { return b.Height },
			want: 20,
		},
		{
			name: "column, unresolvable flex-basis 30%, height 50px",
			html: `<div style="display:flex;flex-direction:column"><div id="t" style="flex-basis:30%;height:50px;flex-shrink:0;min-height:0"><div style="width:50px;height:20px"></div></div></div>`,
			main: func(b *Box) float64 { return b.Height },
			want: 20,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := findBoxByID(layoutRootTestHTML(t, `<!DOCTYPE html><body style="margin:0">`+tc.html), "t")
			if b == nil {
				t.Fatal("no #t box")
			}
			if got := tc.main(b); got != tc.want {
				t.Errorf("item main size = %v, want %v", got, tc.want)
			}
		})
	}
}

// The basis that `flex: 1` leaves out is 0% (Flex::ParseShorthand,
// shorthands_custom.cc:3030-3033 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :3150-3153 @ feb46ee808abee961e9321277b70b55697d3f8ad), so in a column of indefinite
// height it is the content's size, not 0. An orthogonal item's percentage has
// the viewport to resolve against instead (BuildSpaceForFlexBasis,
// flex/flex_layout_algorithm.cc:685-697 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). want is Chrome 159's
// getBoundingClientRect of #t, relative to the page.
func TestFlexBasisOmittedInColumn(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"min-height 0", `<div style="display:flex;flex-direction:column"><div id="t" style="flex:1;min-height:0"><i></i></div></div>`, "0,0 200x30"},
		{"min-height 0, keyword height", `<div style="display:flex;flex-direction:column"><div id="t" style="height:min-content;display:flex;flex:1;min-height:0"><i></i></div></div>`, "0,0 200x30"},
		{"keyword height, column with a height", `<div style="display:flex;flex-direction:column;height:10px"><div id="t" style="height:max-content;min-height:0;display:flex"><i></i></div></div>`, "0,0 200x10"},
		{"orthogonal item", `<div style="display:flex;flex-direction:column"><div id="t" style="writing-mode:vertical-lr;overflow:hidden;flex:1"><i></i></div></div>`, "0,0 200x0"},
		{"orthogonal item, 10%", `<div style="display:flex;flex-direction:column"><div id="t" style="writing-mode:vertical-lr;overflow:hidden;flex:0 0 10%"><i></i></div></div>`, "0,0 200x60"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := findBoxByID(layoutRootTestHTML(t, ratioMinSizePage(`<div style="width:200px">`+tc.body+`</div>`)), "t")
			if got := boxRect(b); got != tc.want {
				t.Errorf("rect = %s, want %s (Chrome 159)", got, tc.want)
			}
		})
	}
}
