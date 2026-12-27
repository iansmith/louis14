package layout

import (
	"testing"

	"louis14/pkg/css"
)

// TestShouldApplyTextIndent checks which lines take 'text-indent' (Blink
// ShouldApplyTextIndent, core/layout/inline/line_breaker.cc:46-56 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestShouldApplyTextIndent(t *testing.T) {
	// want is for the first formatted line, a line after a forced break and
	// any other line.
	for _, c := range []struct {
		name   string
		length float64
		flags  css.TextIndentFlags
		want   [3]bool
	}{
		{"no keyword", 10, css.TextIndentDefault, [3]bool{true, false, false}},
		{"each-line", 10, css.TextIndentEachLine, [3]bool{true, true, false}},
		{"hanging", 10, css.TextIndentHanging, [3]bool{false, true, true}},
		{"each-line hanging", 10, css.TextIndentEachLine | css.TextIndentHanging, [3]bool{false, false, true}},
		{"negative", -10, css.TextIndentDefault, [3]bool{true, false, false}},
		{"no length", 0, css.TextIndentEachLine, [3]bool{false, false, false}},
		{"no length hanging", 0, css.TextIndentHanging, [3]bool{false, false, false}},
	} {
		got := [3]bool{
			shouldApplyTextIndent(c.length, c.flags, true, false),
			shouldApplyTextIndent(c.length, c.flags, false, true),
			shouldApplyTextIndent(c.length, c.flags, false, false),
		}
		if got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// The expected lines below are Chrome 159's.

// TestTextIndentOfEachLine checks that 'each-line' and 'hanging' choose the
// indented lines, after soft wraps and forced breaks.
func TestTextIndentOfEachLine(t *testing.T) {
	// afterFloat leaves 20px beside its float for the line after "a".
	afterFloat := `a<br>` + leftFloat(60, 15)
	const content = `xxxx xxxx<br>xxxx`
	checkLinePositions(t, []linePositionCase{
		{"80px", "text-indent:40px", content, "80x30 |0:@40xxxx |10:@0xxxx |20:@0xxxx"},
		{"80px", "text-indent:40px each-line", content, "80x30 |0:@40xxxx |10:@0xxxx |20:@40xxxx"},
		{"80px", "text-indent:40px hanging", content, "80x30 |0:@0xxxx |10:@40xxxx |20:@40xxxx"},
		{"80px", "text-indent:40px each-line hanging", content, "80x30 |0:@0xxxx |10:@40xxxx |20:@0xxxx"},
		{"80px", "text-indent:40px each-line;white-space:pre-wrap", "xxxx xxxx\nxxxx", "80x30 |0:@40xxxx |10:@0xxxx |20:@40xxxx"},
		// A line of nothing but a <br> is the first formatted line.
		{"80px", "text-indent:40px", `<br>xx`, "80x20 |10:@0xx"},
		{"80px", "text-indent:40px each-line", `<br>xx`, "80x20 |10:@40xx"},
		{"80px", "text-indent:40px hanging", `<br>xx`, "80x20 |10:@40xx"},
		// A block-in-inline ends its line with a forced break.
		{"80px", "text-indent:10px each-line", `<span><div>X</div>X</span>`, "80x20 |0:@10X |10:@10X"},
		{"80px", "text-indent:10px hanging", `X<div>X</div>X<br>X`, "80x40 |0:@0X |10:@0X |20:@10X |30:@10X"},
		// An indent that leaves no room beside a float moves its line below
		// it, where it is still the line after the forced break.
		{"80px", "text-indent:40px each-line", `a<br>` + wideFloat + `xx xx<br>xxxx`, "80x55 |0:@40a |25:@40xx |35:@0xx |45:@40xxxx"},
		{"80px", "text-indent:40px hanging", `a<br>` + wideFloat + `xx xx<br>xxxx`, "80x55 |0:@0a |25:@40xx |35:@40xx |45:@40xxxx"},
		{"80px", "text-indent:40px each-line", `a<br>` + wideFloat + `<br>xx`, "80x45 |0:@40a |35:@40xx"},
		// With no line after it there, the float's line moves nothing: the
		// block and what follows it are as with no indent.
		{"80px", "text-indent:40px hanging", `aa<br>` + wideFloat, "80x10 |0:@0aa"},
		{"80px", "text-indent:40px each-line", `aa<br>` + wideFloat, "80x10 |0:@40aa"},
		{"80px", "text-indent:40px hanging", `aa<br>` + wideFloat + `<div>d</div>`, "80x20 |0:@0aa |10:@70d"},
		// A word that with its indent does not fit below the float either
		// leaves the float a line of its own, which ends with no forced break.
		{"80px", "text-indent:40px each-line", afterFloat + `xxxxxx`, "80x35 |0:@40a |25:@0xxxxxx"},
		{"80px", "text-indent:70px each-line", afterFloat + `xx`, "80x20 |0:@70a |10:@60xx"},
		{"80px", "text-indent:90px each-line", afterFloat + `x`, "80x20 |0:@90a |10:@60x"},
		{"80px", "text-indent:40px each-line;overflow-wrap:anywhere", afterFloat + `xxxxxx`, "80x40 |0:@40a |10:@60xx |20:@60xx |30:@0xx"},
		{"80px", "text-indent:40px hanging each-line", afterFloat + `xxxxxxxxxx`, "80x35 |0:@0a |25:@40xxxxxxxxxx"},
	})
}

// wideFloat leaves 10px beside it in an 80px block.
var wideFloat = leftFloat(70, 15)

// TestTextIndentOfAnonymousBlocks checks which anonymous blocks hold a first
// formatted line (Blink LayoutBlockFlow::CanContainFirstFormattedLine,
// core/layout/layout_block_flow.cc:157-168 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTextIndentOfAnonymousBlocks(t *testing.T) {
	const summary = `<summary style="display:block">ss</summary>`
	checkLinePositions(t, []linePositionCase{
		{"80px", "text-indent:10px", `X<div>X</div>X`, "80x30 |0:@10X |10:@10X |20:@0X"},
		{"80px", "text-indent:40px", `<div>aa</div>bb<div>cc</div>dd`, "80x40 |0:@40aa |10:@0bb |20:@40cc |30:@0dd"},
		// The float is in the anonymous block of the text after it.
		{"80px", "text-indent:40px", `<div style="float:left;width:10px;height:5px"></div>bb<div>cc</div>`, "80x20 |0:@50bb |10:@40cc"},
		// Anonymous flex and grid items.
		{"200px", "display:flex;text-indent:10px", `X<div>Y</div>Z`, "200x10 |0:@10X@30Y@50Z"},
		{"80px", "display:grid;text-indent:10px", `X`, "80x10 |0:@10X"},
		// A details has its first summary apart from the block that holds
		// the rest of its content.
		{"80px", "text-indent:40px", `<details open>` + summary + `tt</details>`, "80x20 |0:@40ss |10:@40tt"},
		{"80px", "text-indent:40px", `<details open>` + summary + summary + `tt</details>`, "80x30 |0:@40ss |10:@40ss |20:@0tt"},
	})
}

// TestTextIndentAfterSiblingsWithoutABox checks the text after elements Blink
// makes no block box for.
func TestTextIndentAfterSiblingsWithoutABox(t *testing.T) {
	const indent = "text-indent:40px"
	cases := []linePositionCase{
		// hidden="until-found" keeps its box, unlike hidden below.
		{"80px", indent, `<div hidden="until-found"></div>tt<div>d</div>`, "80x20 |0:@0tt |10:@40d"},
	}
	for _, e := range []string{
		`<template></template>`, `<datalist></datalist>`, `<param>`, `<area>`, `<map></map>`, `<source>`, `<track>`,
		`<colgroup></colgroup>`, `<frameset></frameset>`, `<noembed></noembed>`, `<noframes></noframes>`, `<div hidden></div>`,
	} {
		cases = append(cases, linePositionCase{"80px", indent, e + `tt<div>d</div>`, "80x20 |0:@40tt |10:@40d"})
	}
	checkLinePositions(t, cases)
}

// TestTextIndentOnALineOfOnlyFloats checks a line left with only floats by an
// indent that does not fit beside them. The first formatted line does not
// overflow. A later one does, but takes no space. Both stay where they are,
// with what else is on them.
func TestTextIndentOnALineOfOnlyFloats(t *testing.T) {
	const abs = `<div id="a" style="position:absolute;width:10px;height:10px"></div>`
	full := leftFloat(80, 15)
	for _, c := range []struct {
		indent, content string
		y               float64
	}{
		{"40px", abs + full + "x", 0},
		{"40px", full + abs + "x", 0},
		{"40px hanging", "aa<br>" + abs + full, 10},
	} {
		root := layoutRootTestHTML(t, ahemBlockPage("width:80px;position:relative;text-indent:"+c.indent, c.content))
		assertBoxGeometry(t, c.content, findBoxByID(root, "a"), 0, c.y, 10, 10)
	}
}

// TestTextIndentAcrossColumns checks the lines of a block that resumes in the
// next column: whether the line before ended with a forced break.
func TestTextIndentAcrossColumns(t *testing.T) {
	const columns = "columns:2;column-gap:0;column-fill:auto;height:20px;"
	checkLinePositions(t, []linePositionCase{
		{"160px", columns + "text-indent:40px each-line", `aa<br>bb<br>cc<br>dd`, "160x20 |0:@40aa@120cc |10:@40bb@120dd"},
		{"160px", columns + "text-indent:40px each-line;white-space:pre", "aa\nbb\ncc\ndd", "160x20 |0:@40aa@120cc |10:@40bb@120dd"},
		{"160px", columns + "text-indent:40px hanging", `aa<br>bb<br>cc<br>dd`, "160x20 |0:@0aa@120cc |10:@40bb@120dd"},
	})
}

// TestTextIndentIntrinsicSizes checks the indents counted in min-content and
// max-content. A min-content line without an indent takes all the words of its
// text (HandleTextForFastMinContent), so no line after it is indented there.
func TestTextIndentIntrinsicSizes(t *testing.T) {
	const content, broken = `12 456 89012`, `12<br>456 89012`
	checkLinePositions(t, []linePositionCase{
		{"min-content", "text-indent:50px", content, "70x30 |0:@5012 |10:@0456 |20:@089012"},
		{"max-content", "text-indent:50px", content, "170x10 |0:@5012@80456@12089012"},
		{"min-content", "text-indent:50px hanging", content, "50x30 |0:@012 |10:@50456 |20:@5089012"},
		{"max-content", "text-indent:50px hanging", content, "120x10 |0:@012@30456@7089012"},
		{"min-content", "text-indent:50px hanging", broken, "100x30 |0:@012 |10:@50456 |20:@5089012"},
		{"min-content", "text-indent:50px each-line", broken, "80x30 |0:@5012 |10:@50456 |20:@089012"},
		{"max-content", "text-indent:50px each-line", broken, "140x20 |0:@5012 |10:@50456@9089012"},
		{"max-content", "text-indent:50px each-line hanging", broken, "90x20 |0:@012 |10:@0456@4089012"},
	})
}
