package render_test

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"testing"

	"louis14/pkg/render"
)

// LOU-1551: inset, outset, groove and ridge borders. Every expected pixel
// below was read from a Chrome 159 screenshot of the same markup
// (box_border_painter.cc @ feb46ee808abee961e9321277b70b55697d3f8ad).

// render3DBorders renders body on a page without margins.
func render3DBorders(t *testing.T, body string, w, h int) *image.RGBA {
	t.Helper()
	return render.RenderPage(t, `<!DOCTYPE html><html><body style="margin:0">`+body+`</body></html>`, w, h)
}

// borderGray is the border colour of the pixel maps; borderMapLetters names
// the greys it paints: D the darkened side, L the lit side, S the colour
// itself (also the even blend of D and L on an anti-aliased miter).
const borderGray = "#808080"

var borderMapLetters = map[color.RGBA]rune{
	white:                '.',
	{44, 44, 44, 255}:    'D',
	{212, 212, 212, 255}: 'L',
	{128, 128, 128, 255}: 'S',
}

// assertBorderMap compares img from its origin with a map of greys, one
// string per pixel row; '?' leaves an anti-aliased pixel unchecked.
func assertBorderMap(t *testing.T, img *image.RGBA, want []string) {
	t.Helper()
	var got strings.Builder
	same := true
	for y, row := range want {
		for x, letter := range row {
			painted, ok := borderMapLetters[rgbAt(img, x, y)]
			if !ok {
				painted = '?'
			}
			if letter != '?' && painted != letter {
				same = false
			}
			got.WriteRune(painted)
		}
		got.WriteByte('\n')
	}
	if !same {
		t.Errorf("painted\n%swant\n%s", got.String(), strings.Join(want, "\n"))
	}
}

// borderMapCase is a border's CSS, without its colour, and its pixel map.
type borderMapCase struct {
	name, css string
	want      []string
}

// runBorderMapCases paints each border in borderGray on a box of boxCSS.
func runBorderMapCases(t *testing.T, boxCSS string, cases []borderMapCase) {
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			img := render3DBorders(t, fmt.Sprintf(`<div style="%s;%s;border-color:%s"></div>`, boxCSS, c.css, borderGray), 24, 24)
			assertBorderMap(t, img, c.want)
		})
	}
}

// swapLight exchanges the lit and the darkened sides of a map: outset is
// inset lit from the other side, and ridge is such a groove.
func swapLight(rows []string) []string {
	swap := strings.NewReplacer("D", "L", "L", "D")
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = swap.Replace(row)
	}
	return out
}

// The darkened (top, left) and lit (bottom, right) colour of an inset side
// (CalculateInsetOutsetColor): very dark colours are lightened on both
// sides, very light ones stay as they are when lit, and alpha is kept.
func TestBoxBorderPainter_InsetOutsetColor(t *testing.T) {
	cases := []struct {
		color     string
		dark, lit color.RGBA
	}{
		{"black", color.RGBA{84, 84, 84, 255}, color.RGBA{168, 168, 168, 255}},
		{"white", color.RGBA{171, 171, 171, 255}, color.RGBA{255, 255, 255, 255}},
		{"#010101", color.RGBA{85, 85, 85, 255}, color.RGBA{169, 169, 169, 255}},
		{"#202020", color.RGBA{116, 116, 116, 255}, color.RGBA{200, 200, 200, 255}},
		{"#212121", color.RGBA{0, 0, 0, 255}, color.RGBA{117, 117, 117, 255}},
		{"#404040", color.RGBA{0, 0, 0, 255}, color.RGBA{148, 148, 148, 255}},
		{"#808080", color.RGBA{44, 44, 44, 255}, color.RGBA{212, 212, 212, 255}},
		{"#c0c0c0", color.RGBA{108, 108, 108, 255}, color.RGBA{255, 255, 255, 255}},
		{"#ebebeb", color.RGBA{151, 151, 151, 255}, color.RGBA{255, 255, 255, 255}},
		{"#ececec", color.RGBA{152, 152, 152, 255}, color.RGBA{236, 236, 236, 255}},
		{"#000100", color.RGBA{0, 85, 0, 255}, color.RGBA{0, 169, 0, 255}},
		{"#123456", color.RGBA{0, 1, 1, 255}, color.RGBA{35, 103, 170, 255}},
		{"red", color.RGBA{171, 0, 0, 255}, color.RGBA{255, 0, 0, 255}},
		{"blue", color.RGBA{0, 0, 171, 255}, color.RGBA{0, 0, 255, 255}},
		{"rgb(200,30,30)", color.RGBA{116, 17, 17, 255}, color.RGBA{255, 38, 38, 255}},
		{"#0000ff88", color.RGBA{118, 118, 210, 255}, color.RGBA{118, 118, 255, 255}},
		{"#00000088", color.RGBA{163, 163, 163, 255}, color.RGBA{208, 208, 208, 255}},
		{"rgba(255,255,255,.5)", color.RGBA{212, 212, 212, 255}, color.RGBA{255, 255, 255, 255}},
		{"rgba(10,200,30,.25)", color.RGBA{191, 219, 194, 255}, color.RGBA{193, 255, 199, 255}},
	}
	var body strings.Builder
	for i, c := range cases {
		fmt.Fprintf(&body, `<div style="position:absolute;left:%dpx;top:0;width:20px;height:20px;border:10px inset %s"></div>`, i*50, c.color)
	}
	img := render3DBorders(t, body.String(), len(cases)*50, 50)
	for i, c := range cases {
		assertPixel(t, img, i*50+20, 5, c.dark, c.color+": darkened side")
		assertPixel(t, img, i*50+20, 35, c.lit, c.color+": lit side")
	}
}

// Straight sides, on a 6x6 padding box. A groove or ridge one pixel wide
// is solid (BorderEdge::EffectiveStyle); wider ones give the odd pixel to
// the outer half (DrawRidgeOrGrooveBoxSide).
func TestBoxBorderPainter_Straight3DBorders(t *testing.T) {
	inset1 := []string{
		"DDDDDDDS",
		"D......L",
		"D......L",
		"D......L",
		"D......L",
		"D......L",
		"D......L",
		"SLLLLLLL",
	}
	inset3 := []string{
		"DDDDDDDDDDDS",
		"DDDDDDDDDDSL",
		"DDDDDDDDDSLL",
		"DDD......LLL",
		"DDD......LLL",
		"DDD......LLL",
		"DDD......LLL",
		"DDD......LLL",
		"DDD......LLL",
		"DDSLLLLLLLLL",
		"DSLLLLLLLLLL",
		"SLLLLLLLLLLL",
	}
	solid1 := []string{
		"SSSSSSSS",
		"S......S",
		"S......S",
		"S......S",
		"S......S",
		"S......S",
		"S......S",
		"SSSSSSSS",
	}
	groove2 := []string{
		"DDDDDDDDDS",
		"DLLLLLLLSL",
		"DL......DL",
		"DL......DL",
		"DL......DL",
		"DL......DL",
		"DL......DL",
		"DL......DL",
		"DSDDDDDDDL",
		"SLLLLLLLLL",
	}
	groove3 := []string{
		"DDDDDDDDDDDS",
		"DDDDDDDDDDDL",
		"DDLLLLLLLSDL",
		"DDL......DDL",
		"DDL......DDL",
		"DDL......DDL",
		"DDL......DDL",
		"DDL......DDL",
		"DDL......DDL",
		"DDSDDDDDDDDL",
		"DDDDDDDDDDDL",
		"SLLLLLLLLLLL",
	}
	groove5 := []string{
		"DDDDDDDDDDDDDDDS",
		"DDDDDDDDDDDDDDSL",
		"DDDDDDDDDDDDDDLL",
		"DDDLLLLLLLLLSDLL",
		"DDDLLLLLLLLSDDLL",
		"DDDLL......DDDLL",
		"DDDLL......DDDLL",
		"DDDLL......DDDLL",
		"DDDLL......DDDLL",
		"DDDLL......DDDLL",
		"DDDLL......DDDLL",
		"DDDLSDDDDDDDDDLL",
		"DDDSDDDDDDDDDDLL",
		"DDDDDDDDDDDDDDLL",
		"DSLLLLLLLLLLLLLL",
		"SLLLLLLLLLLLLLLL",
	}
	runBorderMapCases(t, "width:6px;height:6px", []borderMapCase{
		{"inset 1px", "border:1px inset", inset1},
		{"outset 1px", "border:1px outset", swapLight(inset1)},
		{"inset 3px", "border:3px inset", inset3},
		{"outset 3px", "border:3px outset", swapLight(inset3)},
		{"groove 1px", "border:1px groove", solid1},
		{"ridge 1px", "border:1px ridge", solid1},
		{"groove 2px", "border:2px groove", groove2},
		{"ridge 2px", "border:2px ridge", swapLight(groove2)},
		{"groove 3px", "border:3px groove", groove3},
		{"ridge 3px", "border:3px ridge", swapLight(groove3)},
		{"groove 5px", "border:5px groove", groove5},
		{"ridge 5px", "border:5px ridge", swapLight(groove5)},
		{"inset next to outset", "border:4px;border-style:inset outset", []string{
			"LDDDDDDDDDDDDD",
			"LLDDDDDDDDDDDD",
			"LLLDDDDDDDDDDD",
			"LLLLDDDDDDDDDD",
			"LLLL......DDDD",
			"LLLL......DDDD",
			"LLLL......DDDD",
			"LLLL......DDDD",
			"LLLL......DDDD",
			"LLLL......DDDD",
			"LLLLLLLLLLDDDD",
			"LLLLLLLLLLLDDD",
			"LLLLLLLLLLLLDD",
			"LLLLLLLLLLLLLD",
		}},
		{"groove next to ridge", "border:4px;border-style:groove ridge", []string{
			"LDDDDDDDDDDDDD",
			"LLDDDDDDDDDDDD",
			"LLDLLLLLLLLLDD",
			"LLDDLLLLLLLLDD",
			"LLDD......LLDD",
			"LLDD......LLDD",
			"LLDD......LLDD",
			"LLDD......LLDD",
			"LLDD......LLDD",
			"LLDD......LLDD",
			"LLDDDDDDDDLLDD",
			"LLDDDDDDDDDLDD",
			"LLLLLLLLLLLLDD",
			"LLLLLLLLLLLLLD",
		}},
		{"solid next to groove", "border:4px;border-style:solid groove", []string{
			"DSSSSSSSSSSSSS",
			"DDSSSSSSSSSSSL",
			"DDLSSSSSSSSSLL",
			"DDLLSSSSSSSDLL",
			"DDLL......DDLL",
			"DDLL......DDLL",
			"DDLL......DDLL",
			"DDLL......DDLL",
			"DDLL......DDLL",
			"DDLL......DDLL",
			"DDLLSSSSSSSDLL",
			"DDLSSSSSSSSSLL",
			"DDSSSSSSSSSSSL",
			"DSSSSSSSSSSSSS",
		}},
		{"groove without a left side", "border:4px groove;border-left:0", []string{
			"DDDDDDDDDS",
			"DDDDDDDDSL",
			"LLLLLLLSLL",
			"LLLLLLSDLL",
			"......DDLL",
			"......DDLL",
			"......DDLL",
			"......DDLL",
			"......DDLL",
			"......DDLL",
			"DDDDDDDDLL",
			"DDDDDDDDLL",
			"LLLLLLLLLL",
			"LLLLLLLLLL",
		}},
		{"groove of uneven widths", "border-style:groove;border-width:2px 7px 4px 3px", []string{
			"DDDDDDDDDDDD????",
			"DDLLLLLLL????LLL",
			"DDL......DDDDLLL",
			"DDL......DDDDLLL",
			"DDL......DDDDLLL",
			"DDL......DDDDLLL",
			"DDL......DDDDLLL",
			"DDL......DDDDLLL",
			"DD?DDDDDDDDDDLLL",
			"D??DDDDDDDDDDLLL",
			"??LLLLLLLLLLLLLL",
			"?LLLLLLLLLLLLLLL",
		}},
	})
}

// Rounded sides (DrawCurvedBoxSide). A curved groove or ridge meets its
// inner half at the border's centreline, half the width rounded down from
// the outer edge (DrawCurvedRidgeGrooveBoxSide, CenterOutsets), so its odd
// pixel goes to the inner half, unlike a straight one's.
func TestBoxBorderPainter_Rounded3DBorders(t *testing.T) {
	inset4 := []string{
		"....????DDDD????....",
		"..???DDDDDDDDDD???..",
		".??DDDDDDDDDDDDDD??.",
		".?DDDDDDDDDDDDDD?L?.",
		"??DDD???....????LLL?",
		"?DDD?..........?LLL?",
		"?DDD?..........?LLL?",
		"?DDD?..........?LLL?",
		"?DDD?..........?LLL?",
		"?DDD?..........?LLL?",
		"?DDD?..........?LLL?",
		"??DD????....???LLL??",
		".?D?LLLLLLLLLLLLLL?.",
		".??LLLLLLLLLLLLLL?..",
		"..??LLLLLLLLLLLL??..",
		"....????LLLL????....",
	}
	groove4 := []string{
		"....????DDDD????....",
		"..???DDDDDDDDDD???..",
		".??DD???LLLL???DD??.",
		".?D??LLLLLLLLLL??L?.",
		"??D?L???....?????LL?",
		"?D?L?..........?D?L?",
		"?D?L?..........?D?L?",
		"?D?L?..........?D?L?",
		"?D?L?..........?D?L?",
		"?D?L?..........?D?L?",
		"?D?L?..........?D?L?",
		"??D?????....???D?L??",
		".?D??DDDDDDDDDD??L?.",
		".??LL???DDDD???LL?..",
		"..??LLLLLLLLLLLL??..",
		"....????LLLL????....",
	}
	groove3 := []string{
		"...????DDDD????...",
		"..?????LLLL?????..",
		".???LLLLLLLLLL???.",
		"???L???....???????",
		"??L?..........?D??",
		"??L?..........?D??",
		"??L?..........?D??",
		"??L?..........?D??",
		"??L?..........?D??",
		"??L?..........?D??",
		"???????....???D???",
		".???DDDDDDDDDD???.",
		"..?????DDDD?????..",
		"...????LLLL????...",
	}
	mixed := []string{
		"....????DDDD????....",
		"..???DDDDDDDDDD???..",
		".??DD???LLLL???DD??.",
		".????LLLLLLLLLL??S?.",
		"???.L???....????SS??",
		"??.??..........?SSS?",
		"??.??..........?SSS?",
		"??.??..........?SSS?",
		"??.??..........?SSS?",
		"??.??..........?SSS?",
		"??.??..........?SSS?",
		"???.????....???LSS??",
		".???LLLLLLLLLLLLLS?.",
		".??LLLLLLLLLLLLLL??.",
		"..??LLLLLLLLLLLL??..",
		"....????LLLL????....",
	}
	runBorderMapCases(t, "width:12px;height:8px;border-radius:9px", []borderMapCase{
		{"inset", "border:4px inset", inset4},
		{"outset", "border:4px outset", swapLight(inset4)},
		{"groove", "border:4px groove", groove4},
		{"ridge", "border:4px ridge", swapLight(groove4)},
		{"groove of odd width", "border:3px groove", groove3},
		{"groove, solid, inset, double", "border:4px;border-style:groove solid inset double", mixed},
	})
}

// The collapsing border model and column rules paint outset as groove and
// inset as ridge (ComputedStyle::CollapsedBorderStyle).
func TestCollapsedBordersAndColumnRules3DStyles(t *testing.T) {
	collapsedGroove := []string{
		"DDDDDDDDDDDDDDLL",
		"DDDDDDDDDDDDDDLL",
		"LLLLLLLLLLLLDDLL",
		"LLLLLLLLLLLLDDLL",
		"DDLL........DDLL",
		"DDLL........DDLL",
		"DDLL........DDLL",
		"DDLL........DDLL",
		"DDLL........DDLL",
		"DDLL........DDLL",
		"DDLL........DDLL",
		"DDLL........DDLL",
		"DDDDDDDDDDDDDDDD",
		"DDDDDDDDDDDDDDDD",
		"LLLLLLLLLLLLLLLL",
		"LLLLLLLLLLLLLLLL",
	}
	verticalRuleGroove := []string{
		"......DDDLL.....",
		"......DDDLL.....",
		"......DDDLL.....",
		"......DDDLL.....",
		"................",
	}
	horizontalRuleGroove := []string{
		"....", "....", "....", "....", "....", "....",
		"DDDD",
		"DDDD",
		"LLLL",
		"LLLL",
		"....", "....", "....", "....", "....", "....",
	}
	contexts := []struct {
		name, html string
		groove     []string
	}{
		{"table", `<table style="border-collapse:collapse"><tr><td style="padding:0;width:8px;height:8px;border:4px %s"></table>`, collapsedGroove},
		{"rule between columns side by side", `<div style="width:16px;height:4px;column-fill:auto;columns:2;column-gap:8px;` +
			`column-rule:5px %s"><div style="height:8px"></div></div>`, verticalRuleGroove},
		{"rule in a vertical writing mode", `<div style="writing-mode:vertical-lr;height:16px;width:4px;column-fill:auto;columns:2;column-gap:8px;` +
			`column-rule:4px %s"><div style="width:8px"></div></div>`, horizontalRuleGroove},
	}
	for _, c := range contexts {
		for _, style := range []string{"groove", "outset", "ridge", "inset"} {
			t.Run(c.name+" "+style, func(t *testing.T) {
				want := c.groove
				if style == "ridge" || style == "inset" {
					want = swapLight(want)
				}
				assertBorderMap(t, render3DBorders(t, fmt.Sprintf(c.html, style+" "+borderGray), 24, 24), want)
			})
		}
	}
}
