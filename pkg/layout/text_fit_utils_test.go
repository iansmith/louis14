package layout

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"louis14/pkg/html"
)

// The property text-fit scales the text of a block's lines to the width of the
// block (text_fit_utils.go). The boxes in this file are those Chrome 159 has
// for the same page: Range.getClientRects of the texts, getBoundingClientRect
// of the elements.

// textFitBoxes returns the height of m, then the boxes of its texts and of the
// <b> in it, if any, as "text@x,y+WxH", from the top and the left.
func textFitBoxes(m *Box) string {
	round := func(v float64) float64 { return math.Round(v*100) / 100 }
	var s strings.Builder
	fmt.Fprintf(&s, "%g:", round(m.Height))
	describe := func(name string, b *Box) {
		fmt.Fprintf(&s, " %s@%g,%g+%gx%g", name,
			round(b.X-m.X), round(b.Y-m.Y), round(b.Width), round(b.Height))
	}
	for _, b := range textBoxesByLine(m) {
		describe(b.Text, b)
	}
	if b := findBox(m, func(n *html.Node) bool { return n.TagName == "b" }); b != nil {
		describe("<b>", b)
	}
	return s.String()
}

type textFitCase struct{ name, style, content, want string }

// checkTextFit lays out a block of 10px Ahem, 120px wide where the case does
// not say otherwise, for each case.
func checkTextFit(t *testing.T, cases []textFitCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			page := ahemBlockPage("width:120px;white-space:pre;"+c.style, c.content)
			if got := describeLayout(t, page, textFitBoxes); got != c.want {
				t.Errorf("%q, %s:\n got %s\nwant %s", c.content, c.style, got, c.want)
			}
		})
	}
}

// The scales of the three targets, in both directions.
func TestTextFitTargets(t *testing.T) {
	const two = "ABCD\nABCDEF"
	checkTextFit(t, []textFitCase{
		{"none", "text-fit:none", two, "20: ABCD@0,0+40x10 ABCDEF@0,10+60x10"},
		{"grow consistent", "text-fit:grow consistent", two, "40: ABCD@0,0+80x20 ABCDEF@0,20+120x20"},
		{"grow per-line-all", "text-fit:grow per-line-all", two, "50: ABCD@0,0+120x30 ABCDEF@0,30+120x20"},
		// A line that ends in a forced break is a last line, for
		// text-align-last and for per-line.
		{"grow per-line at a forced break", "text-fit:grow per-line", two, "20: ABCD@0,0+40x10 ABCDEF@0,10+60x10"},
		{"grow per-line at a soft break", "text-fit:grow per-line;white-space:normal", "ABCDEFGH ABCDEF", "25: ABCDEFGH@0,0+120x15 ABCDEF@0,15+60x10"},
		{"shrink consistent", "text-fit:shrink consistent;width:30px", two, "10: ABCD@0,0+20x5 ABCDEF@0,5+30x5"},
		{"grow with a limit", "text-fit:grow per-line-all 150%", two, "30: ABCD@0,0+60x15 ABCDEF@0,15+90x15"},
		{"grow with a limit below 1", "text-fit:grow per-line-all 50%", two, "20: ABCD@0,0+40x10 ABCDEF@0,10+60x10"},
		{"shrink with a limit", "text-fit:shrink per-line-all 75%;width:30px", two, "15: ABCD@0,0+30x7.5 ABCDEF@0,7.5+45x7.5"},
		{"grow does not shrink", "text-fit:grow per-line-all;width:50px", two, "22.5: ABCD@0,0+50x12.5 ABCDEF@0,12.5+60x10"},
		{"shrink does not grow", "text-fit:shrink per-line-all;width:50px", two, "18.33: ABCD@0,0+40x10 ABCDEF@0,10+50x8.31"},
		{"a line that is too long", "text-fit:grow consistent", "ABCDEFGHIJKLMN\nABCD", "20: ABCDEFGHIJKLMN@0,0+140x10 ABCD@0,10+40x10"},
		{"a line that is full", "text-fit:grow consistent", "ABCDEFGHIJKL\nABCD", "60: ABCDEFGHIJKL@0,0+360x30 ABCD@0,30+120x30"},
		{"a blank line", "text-fit:grow consistent", "ABCD\n\nABCD", "90: ABCD@0,0+120x30 ABCD@0,60+120x30"},
		// The size of the block is that of the text without the scale.
		{"fit-content", "text-fit:grow per-line-all;width:fit-content", "ABCD\nAB", "30: ABCD@0,0+40x10 AB@0,10+40x20"},
	})
}

// A line-height that is a number, or normal, scales with the text, and one
// that is a length or a percentage does not.
func TestTextFitLineHeight(t *testing.T) {
	const two = "ABCD\nABCDEF"
	checkTextFit(t, []textFitCase{
		{"length", "text-fit:grow per-line-all;line-height:20px", two, "40: ABCD@0,-5+120x30 ABCDEF@0,20+120x20"},
		{"percentage", "text-fit:grow per-line-all;line-height:200%", two, "40: ABCD@0,-5+120x30 ABCDEF@0,20+120x20"},
		{"normal", "text-fit:grow per-line-all;line-height:normal", two, "50: ABCD@0,0+120x30 ABCDEF@0,30+120x20"},
		{"number", "text-fit:grow per-line-all;line-height:2", two, "100: ABCD@0,15+120x30 ABCDEF@0,70+120x20"},
	})
}

// What is not text on a line keeps its size, and the text gets the rest.
func TestTextFitInlineBoxes(t *testing.T) {
	checkTextFit(t, []textFitCase{
		// An inline box has the scale of the text right in it, or none.
		{"text in a box in a box", "text-fit:grow consistent", `<b style="background:lime"><u>ABCD</u></b>`, "30: ABCD@0,0+120x30 <b>@0,16+120x10"},
		{"text in a box after a box", "text-fit:grow consistent", `<b style="background:lime"><u>AB</u>CD</b>`, "30: AB@0,0+60x30 CD@60,0+60x30 <b>@0,0+120x30"},
		{"an inline-block", "text-fit:grow consistent", `<i style="display:inline-block;width:20px;height:10px"></i>ABCD`, "25: ABCD@20,0+100x25"},
		{"padding", "text-fit:grow consistent", `<b style="background:lime;padding:0 10px">ABCD</b>`, "25: ABCD@10,0+100x25 <b>@0,0+120x25"},
		{"text-indent", "text-fit:grow consistent;text-indent:20px", "ABCD\nABCD", "60: ABCD@20,0+120x30 ABCD@0,30+120x30"},
		{"text-align", "text-fit:grow per-line-all 150%;text-align:right", "ABCD\nABCDEF", "30: ABCD@60,0+60x15 ABCDEF@30,15+90x15"},
	})
}

// A shift that comes from a font size or a line-height scales as they do.
func TestTextFitVerticalAlign(t *testing.T) {
	const content = `AB<span style="vertical-align:%s">CD</span>`
	checkTextFit(t, []textFitCase{
		{"length", "text-fit:grow consistent", fmt.Sprintf(content, "0.2em"), "32: CD@60,0+60x30 AB@0,2+60x30"},
		{"percentage", "text-fit:grow consistent", fmt.Sprintf(content, "20%"), "36: CD@60,0+60x30 AB@0,6+60x30"},
		{"super", "text-fit:grow consistent", fmt.Sprintf(content, "super"), "41: CD@60,0+60x30 AB@0,11+60x30"},
		{"sub", "text-fit:grow consistent", fmt.Sprintf(content, "sub"), "37: AB@0,0+60x30 CD@60,7+60x30"},
		// The descent of the parent's font is taken without the scale.
		{"text-bottom", "text-fit:grow consistent", fmt.Sprintf(content, "text-bottom"), "34: CD@60,0+60x30 AB@0,4+60x30"},
		{"text-bottom, of a smaller font", "text-fit:grow consistent", `A<span style="vertical-align:text-bottom;font-size:5px">C</span>`, "80: A@0,0+80x80 C@80,26+40x40"},
		{"text-bottom, shrunk", "text-fit:shrink consistent;width:30px", `ABC<span style="vertical-align:text-bottom">DEF</span>`, "6: ABC@0,0+15x5 DEF@15,1+15x5"},
	})
}

// A line whose other boxes leave no space for its text scales the text to
// nothing, which is not the same as no scale.
func TestTextFitScaleOfZero(t *testing.T) {
	const box = `<i style="display:inline-block;width:%dpx;height:10px"></i>`
	const style = "text-fit:shrink per-line-all;width:80px"
	checkTextFit(t, []textFitCase{
		{"no space", style, fmt.Sprintf(box, 80) + "ABCD", "10: ABCD@80,10+0x0"},
		{"no space, in an inline box", style, fmt.Sprintf(box, 80) + `<b style="background:lime">ABCD</b>`, "10: ABCD@80,10+0x0 <b>@80,10+0x0"},
		{"less than no space, with a limit", "text-fit:shrink per-line-all 0%;width:80px", fmt.Sprintf(box, 100) + "ABCD", "10: ABCD@100,10+0x0"},
		// The spacing keeps its length.
		{"letter-spacing", style + ";letter-spacing:1px", fmt.Sprintf(box, 76) + "ABCD", "10: ABCD@76,10+4x0"},
		{"a wide letter-spacing", style + ";letter-spacing:10px", fmt.Sprintf(box, 40) + "ABCD", "10: ABCD@40,10+40x0"},
	})
}

// Text spacing in lengths does not scale, and one in percentages of the font
// size does: the text is shaped again in the font of the size that fits.
func TestTextFitSpacing(t *testing.T) {
	checkTextFit(t, []textFitCase{
		{"length", "text-fit:grow per-line-all;letter-spacing:2px", "ABCD", "28: ABCD@0,0+120x27.98"},
		{"percentage", "text-fit:grow per-line-all;letter-spacing:50%", "ABCD", "20: ABCD@0,0+120x20"},
		{"shrink with a limit", "text-fit:shrink per-line-all 80%;letter-spacing:5px;width:30px", "ABCD", "8: ABCD@0,0+52x7.98"},
	})
}

// A tab keeps its width. The measuring of text-fit: consistent takes a tab for
// a space when the text has a spacing in lengths, and what that is wrong by the
// painting makes up for: the font is 44px, and painted 120/94 as large. The
// root inline box has the second scale alone.
func TestTextFitSpacingAndTab(t *testing.T) {
	const style = "tab-size:4;letter-spacing:3px;text-fit:grow consistent"
	checkTextFit(t, []textFitCase{
		{"one line", style, "A\t", "12.77: A@0,0+60x12.75"},
		{"in an inline box", style, "<b style=\"background:lime\">A</b>\t", "56.16: A@0,0+60x56.16 <b>@0,0+60x56.16"},
		{"a shorter line", style, "A\t\nA", "25.53: A@0,0+60x12.75 A@0,12.77+60x12.75"},
		// The limit is for the product of the scales.
		{"with a limit", style + " 400%", "A\t", "10: A@0,0+43x10"},
		{"no second scale", style + ";tab-size:2", "A\t", "57: A@0,0+60x56.98"},
		{"word-spacing", "tab-size:4;word-spacing:3px;text-fit:grow consistent", "A\t", "13.63: A@0,0+60x13.63"},
		{"a fixed line-height", style + ";line-height:20px", "A\t", "20: A@0,3+60x12.75"},
		// For the second scale every text is shaped, the tab without a spacing
		// of its own too.
		{"spacing beside the tab", "width:97px;tab-size:4;text-fit:grow consistent", "<b style=\"letter-spacing:3px\">A</b>\tB",
			"30.78: A@0,0+35.41x30.78 B@62.41,12.31+30.78x15.39 <b>@0,0+35.41x30.78"},
	})
}

// A text that text-overflow truncates loses the scale it is painted at, and
// keeps the font of the scaled size (LineTruncator::TruncateText,
// core/layout/inline/line_truncator.cc:612-631 @
// feb46ee808abee961e9321277b70b55697d3f8ad, whose LogicalLineItem has no
// text_fit_scale).
func TestTextFitTruncatedText(t *testing.T) {
	for _, c := range []struct{ name, style, content, want string }{
		{"left to right", "", "ABCDEFGHIJ", `"ABCD"@0+40 "…"@40+10 ellipsis`},
		{"right to left", "direction:rtl", "ABCDEFGHIJ", `"…"@0+10 ellipsis "GHIJ"@10+40`},
		{"the second text of the line", "", "<i>AB</i>CDEFGHIJ", `"AB"@0+16 "CD"@16+20 "…"@36+10 ellipsis`},
		{"letter-spacing", "letter-spacing:2px", "ABCDEFGHIJ", `"ABCD"@0+40 "…"@40+10 ellipsis`},
	} {
		t.Run(c.name, func(t *testing.T) {
			page := ahemBlockPage("width:50px;white-space:pre;overflow:hidden;text-overflow:ellipsis;text-fit:shrink per-line-all 80%;"+c.style, c.content)
			if got := describeLayout(t, page, paintedTextRuns); got != c.want {
				t.Errorf("got %s\nwant %s", got, c.want)
			}
		})
	}
}

// A block whose lines depend on more than its text is not fitted
// (ShouldApplyTextFit), and one scale is for all the lines of a block.
func TestTextFitBlocks(t *testing.T) {
	checkTextFit(t, []textFitCase{
		{"a float", "text-fit:grow consistent", `<i style="float:left;width:10px;height:5px"></i>ABCD`, "10: ABCD@10,0+40x10"},
		{"ruby", "text-fit:grow consistent", "ABCD<ruby>A<rt>BB</rt></ruby>", "15: BB@40,0+10x5 ABCD@0,5+40x10 A@40,5+10x10"},
		{"a block in an inline", "text-fit:grow consistent", "ABCD<span><div>ABCDEFGH</div></span>ABCDEF",
			"55: ABCD@0,0+80x20 ABCDEFGH@0,20+120x15 ABCDEF@0,35+120x20"},
		{"an absolutely positioned box", "text-fit:grow consistent;position:relative",
			`ABCD<i style="position:absolute;top:0;left:0">EF</i>`, "30: ABCD@0,0+120x30 EF@0,0+20x10"},
		{"columns", "text-fit:grow consistent;column-count:2;column-gap:20px;width:260px;height:40px;column-fill:auto", "ABCD\nABCDEF\nAB",
			"40: ABCD@0,0+80x20 AB@140,0+40x20 ABCDEF@0,20+120x20"},
	})
}

// The scale of a line with a text-indent is that of the full width without the
// indent: the indent decides only if the line has to grow or shrink
// (LineFitter::MeasureScale, core/layout/inline/text_fit_utils.cc:397-455 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTextFitTextIndent(t *testing.T) {
	const grow, shrink = "text-fit:grow per-line-all;text-indent:", "width:60px;text-fit:shrink per-line-all;text-indent:"
	checkTextFit(t, []textFitCase{
		{"grow", grow + "20px", "ABCD\nABCD", "60: ABCD@20,0+120x30 ABCD@0,30+120x30"},
		{"negative", grow + "-20px", "ABCD", "30: ABCD@-20,0+120x30"},
		{"no space left", grow + "80px", "ABCD", "10: ABCD@80,0+40x10"},
		{"shrink, a text that fits but for the indent", shrink + "20px", "ABCDEF", "10: ABCDEF@20,0+60x10"},
		{"shrink", shrink + "20px", "ABCDEFGH", "7.5: ABCDEFGH@20,0+60x7.5"},
		{"letter-spacing", grow + "20px;letter-spacing:5px", "ABCD", "25: ABCD@20,0+120x25"},
		{"right to left", grow + "20px;direction:rtl", "ABCD", "30: ABCD@-20,0+120x30"},
		{"centered", grow + "20px;text-align:center", "ABCD", "30: ABCD@20,0+120x30"},
	})
}

// A hyphen is not a text in the measuring of text-fit: consistent, whose cursor
// skips generated text (InlineCursorPosition::IsInlineLeaf, core/layout/inline/
// inline_cursor.cc:303-314 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Under a
// fixed spacing no target scales it, and the text that is shaped again loses the
// hyphen's width (LineFitter::FitLine, text_fit_utils.cc:496-522 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTextFitHyphen(t *testing.T) {
	const content = "ABCDEFG&shy;HIJKLMN"
	const grow, shrink = "white-space:normal;text-fit:grow ", "white-space:normal;text-fit:shrink "
	checkTextFit(t, []textFitCase{
		{"grow", grow + "consistent", content, "31.41: ABCDEFG@0,0+110x15.7 ‐@110,0+15.7x15.7 HIJKLMN@0,15.7+110x15.7"},
		{"shrink", shrink + "consistent;width:60px", content, "14.28: ABCDEFG@0,0+50x7.13 ‐@50,0+7.14x7.13 HIJKLMN@0,7.14+50x7.13"},
		{"per-line-all", grow + "per-line-all", content, "32.14: ABCDEFG@0,0+105x15 ‐@105,0+15x15 HIJKLMN@0,15+120x17.13"},
		{"grow, letter-spacing", grow + "consistent;width:122px;letter-spacing:1px", content, "30: ABCDEFG@0,0+102x15 ‐@102,0+10x15 HIJKLMN@0,15+112x15"},
		{"shrink, letter-spacing", shrink + "consistent;width:59px;letter-spacing:2px", content, "10: ABCDEFG@0,0+39x5 ‐@39,0+10x5 HIJKLMN@0,5+49x5"},
		// The first line is in 14px, and painted 80/70 as large.
		{"per-line-all, letter-spacing", grow + "per-line-all;width:90px;letter-spacing:2px", "ABCDE&shy;FGHIJ",
			"32: ABCDE@0,0+80x15.98 ‐@80,0+11.42x15.98 FGHIJ@0,16+90x15.98"},
		{"per-line-all with a limit, letter-spacing", grow + "per-line-all 150%;width:90px;letter-spacing:2px", "ABCDE&shy;FGHIJ",
			"29.98: ABCDE@0,0+75x14.97 ‐@75,0+10.7x14.97 FGHIJ@0,14.98+85x15"},
	})
}

// A block under text-fit: consistent is laid out twice, but nested ones do not
// double the layouts at every level: 14 levels take at most 4 times those of 7
// (quadratic in the depth). Blink's layout cache answers for the second one.
// Both depths overflow the viewport, whose scrollbar takes a second pass.
func TestTextFitNestedBlocksStayQuadratic(t *testing.T) {
	for _, tt := range []struct{ name, open string }{
		{"atomic inline", `X<div style="display:inline-block;width:90px">`},
		{"block in an inline", `X<span>X<div>`},
		{"table cell", `A<table style="display:inline-table"><tr><td>`},
		{"absolutely positioned", `X<div style="position:absolute;width:90px">`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			open := func(int) string { return tt.open }
			seven := nestedLayoutRuns(t, "width:100px;text-fit:grow consistent", open, 7)
			if fourteen := nestedLayoutRuns(t, "width:100px;text-fit:grow consistent", open, 14); fourteen > 4*seven {
				t.Errorf("14 levels take %d layouts, 7 take %d", fourteen, seven)
			}
		})
	}
}

// An auto scrollbar takes width from the lines, so the scale is measured again
// once a layout has added one, to the block or to a box in it.
func TestTextFitAutoScrollbar(t *testing.T) {
	const two, style = "ABCD\nABCDEF", "height:15px;text-fit:grow "
	// The <b> gets 15px wider, and the block 5px, in the same constraint space.
	const nested = `ABCDEFGH<b style="display:inline-block;overflow:hidden auto;height:20px;text-fit:none">X<br>X<br>X</b>`
	const minWidth = "display:inline-block;width:auto;min-width:100px;text-fit:grow consistent"
	checkTextFit(t, []textFitCase{
		{"consistent", style + "consistent;overflow:auto", two, "15: ABCD@0,0+70x17.5 ABCDEF@0,17.5+105x17.5"},
		{"per-line-all", style + "per-line-all;overflow:auto", two, "15: ABCD@0,0+105x26.25 ABCDEF@0,26.25+105x17.5"},
		{"consistent, of a box in the block", minWidth, nested, "22: X@80,0+10x10 X@80,10+10x10 ABCDEFGH@0,12+80x10 X@80,20+10x10 <b>@80,0+25x20"},
		{"consistent, of a box in a span", minWidth, "<span>" + nested + "</span>", "22: X@80,0+10x10 X@80,10+10x10 ABCDEFGH@0,12+80x10 X@80,20+10x10 <b>@80,0+25x20"},
	})
}

// The measuring layout stores no results on the boxes it lays out
// (DisableLayoutSideEffectsScope, core/layout/block_layout_algorithm.cc:676 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTextFitMeasuringStoresNoResults(t *testing.T) {
	for _, target := range []string{"per-line-all", "consistent"} {
		root := layoutRootTestHTML(t, `<!DOCTYPE html><body><div style="columns:3;column-fill:auto;height:20px;width:360px;font:10px/1 Ahem">`+
			`<i style="float:left;width:5px;height:55px"></i><div style="text-fit:grow `+target+`">ABCDEF<span><u style="display:block;text-fit:none">A<br>A<br>A<br>A</u></span></div></div>`)
		u := findBox(root, func(n *html.Node) bool { return n.TagName == "u" })
		if u == nil {
			t.Fatal("no <u>")
		}
		if got := len(u.LayoutNode.PhysicalFragments()); got < 2 {
			t.Errorf("%s: the <u> has %d fragments, want those of its columns", target, got)
		}
	}
}
