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
