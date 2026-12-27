package layout

import (
	"math"
	"testing"

	"louis14/pkg/css"
)

// A block with no ::first-line rules of its own takes those of the nearest
// ancestor whose first line it starts, resolved with the block's own style as
// the parent: LayoutObject::FirstLineStyleWithoutFallback
// (core/layout/layout_object.cc:4856-4948 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :4320-4415 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) loops over
// LayoutBlock::FirstLineStyleParentBlock (core/layout/layout_block.cc:454-484
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). All values are Chrome 159's.

var (
	firstLineRed   = css.Color{R: 255, A: 1}
	firstLineBlue  = css.Color{B: 255, A: 1}
	firstLineLime  = css.Color{G: 255, A: 1}
	firstLineBlack = css.Color{A: 1}
)

func TestFirstLineStyle_AncestorRules(t *testing.T) {
	const red = `#d::first-line { color: red; }`
	for _, tc := range []struct {
		name, sheet, body string
		size, weight      float64
		color             css.Color
	}{
		{"heading", red, `<div id=d><h1>X</h1></div>`, 32, 700, firstLineRed},
		{"bold paragraph", red, `<div id=d><p style="font-weight: bold">X</p></div>`, 16, 700, firstLineRed},
		{"font size", red, `<div id=d><p style="font-size: 30px">X</p></div>`, 30, 400, firstLineRed},
		{"own color", red, `<div id=d><p style="color: blue">X</p></div>`, 16, 400, firstLineRed},
		// The heading's own style is the parent, not the section's first line.
		{"two levels", red, `<div id=d><section style="font-size: 20px"><h1>X</h1></section></div>`, 40, 700, firstLineRed},
		{"two levels, relative rule", `#d::first-line { font-size: 2em; }`,
			`<div id=d><section style="font-size: 20px"><h1>X</h1></section></div>`, 80, 700, firstLineBlack},
		{"nearest rules only", `#d::first-line { color: red; font-size: 40px; } section::first-line { color: lime; }`,
			`<div id=d><section><h1>X</h1></section></div>`, 32, 700, firstLineLime},
		{"own rules only", `#d::first-line { font-size: 40px; } p::first-line { color: blue; }`,
			`<div id=d><p>X</p></div>`, 16, 400, firstLineBlue},
		{"em rule", `#d::first-line { font-size: 2em; }`, `<div id=d><p style="font-size: 30px">X</p></div>`, 60, 400, firstLineBlack},
		{"bolder rule", `#d::first-line { font-weight: bolder; }`, `<div id=d><p style="font-weight: 100">X</p></div>`, 16, 400, firstLineBlack},
		{"relative element", `#d::first-line { font-size: 40px; }`,
			`<div id=d><p style="font-size: 30px"><small>X</small></p></div>`, 40 / 1.2, 400, firstLineBlack},
		{"display: contents on the way", red,
			`<div id=d><div style="display: contents; font-size: 24px"><p>X</p></div></div>`, 24, 400, firstLineRed},
		{"after an anonymous block", red, `<div id=d>A<p style="font-size: 30px">X</p></div>`, 30, 400, firstLineBlack},
		{"after a pseudo-element block", red + `#d::before { display: block; content: "A"; }`,
			`<div id=d><p style="font-size: 30px">X</p></div>`, 30, 400, firstLineBlack},
		// The generated block that is first takes the rules.
		{"anonymous block", red, `<div id=d>X<p>A</p></div>`, 16, 400, firstLineRed},
		{"pseudo-element block", red + `#d::before { display: block; content: "X"; font-size: 30px; }`,
			`<div id=d><p>A</p></div>`, 30, 400, firstLineRed},
		// Only block containers hand their first line down.
		{"flex parent", red, `<div id=d style="display: flex"><p>X</p></div>`, 16, 400, firstLineBlack},
		{"grid parent", red, `<div id=d style="display: grid"><p>X</p></div>`, 16, 400, firstLineBlack},
		{"flex between", red, `<div id=d><div style="display: flex"><p>X</p></div></div>`, 16, 400, firstLineBlack},
		{"flow-root between", red, `<div id=d><div style="display: flow-root"><p>X</p></div></div>`, 16, 400, firstLineRed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			style := firstLineTexts(t, tc.sheet, tc.body, "X")[0].Style
			if got := style.GetFontSize(); math.Abs(got-tc.size) > fontSizeTolerance {
				t.Errorf("font-size = %v, want %v", got, tc.size)
			}
			if got := style.GetFontSelectionRequest().Weight.Float64(); got != tc.weight {
				t.Errorf("font-weight = %v, want %v", got, tc.weight)
			}
			if got := style.GetColor(); got != tc.color {
				t.Errorf("color = %v, want %v", got, tc.color)
			}
		})
	}
}

// A heading that wraps under an ancestor's rules keeps its size on every
// line, and the block's line-height is computed with its own style.
func TestFirstLineStyle_AncestorRulesLineHeights(t *testing.T) {
	for _, tc := range []struct {
		firstLine, body string
		want            float64
	}{
		{"color: red", `<div id=d><h1 id=p style="width: 60px">XXX XXX</h1></div>`, 40 + 40},
		{"color: red", `<div id=d><p id=p style="font-size: 30px; line-height: 2em"><span>X</span></p></div>`, 60},
		{"font-size: 2em", `<div id=d><p id=p style="font-size: 30px; line-height: 2em"><span>X</span></p></div>`, 60},
		{"line-height: 3", `<div id=d><p id=p style="font-size: 30px"><span>X</span></p></div>`, 90},
	} {
		root := layoutFirstLinePage(t, "#d::first-line { "+tc.firstLine+"; }", tc.body)
		if got := findBoxByID(root, "p").Height; got != tc.want {
			t.Errorf("%s, %s: height = %v, want %v", tc.firstLine, tc.body, got, tc.want)
		}
	}
}
