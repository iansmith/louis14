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
// itself, '.' the page.
const borderGray = "#808080"

var borderMapLetters = map[rune]uint8{'.': 255, 'D': 44, 'L': 212, 'S': 128}

// matchesBorderMapLetter reports whether the grey v is what letter stands
// for. '?' leaves an anti-aliased pixel unchecked, and '/' is a pixel the
// miter between a darkened and a lit side cuts: Chrome's blend there runs
// from 122 to 147 with the page position, so any blend passes. A clip's
// anti-aliased edge leaves its neighbours one level off, in Chrome too.
func matchesBorderMapLetter(letter rune, v uint8) bool {
	switch letter {
	case '?':
		return true
	case '/':
		return v > borderMapLetters['D']+1 && v < borderMapLetters['L']-1
	}
	want := borderMapLetters[letter]
	return max(v, want)-min(v, want) <= 1
}

// assertBorderMap compares img from its origin with a map of greys, one
// string per pixel row.
func assertBorderMap(t *testing.T, img *image.RGBA, want []string) {
	t.Helper()
	var got strings.Builder
	same := true
	for y, row := range want {
		for x, letter := range row {
			painted := rgbAt(img, x, y)
			same = same && painted.R == painted.G && painted.G == painted.B && matchesBorderMapLetter(letter, painted.R)
			fmt.Fprintf(&got, "%4d", painted.R)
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
// sides and very light ones stay as they are when lit.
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

// currentcolor in a three-dimensional border is rgb(238,238,238) whatever
// the element's color, except on the table display types
// (ComputedStyleUtils::BorderSideColor).
func TestBoxBorderPainter_CurrentColorOf3DBorders(t *testing.T) {
	grayDark, grayLit := color.RGBA{154, 154, 154, 255}, color.RGBA{238, 238, 238, 255}
	redDark, redLit := color.RGBA{108, 36, 36, 255}, color.RGBA{255, 85, 85, 255}
	red := color.RGBA{192, 64, 64, 255}
	cases := []struct {
		css         string
		top, bottom color.RGBA // the outer half of each side
	}{
		{"border:10px inset", grayDark, grayLit},
		{"border:10px outset currentcolor", grayLit, grayDark},
		{"border:10px groove", grayDark, grayLit},
		{"border:10px ridge", grayLit, grayDark},
		{"border:10px inset;display:flex", grayDark, grayLit},
		{"border:10px inset color-mix(in srgb,currentcolor 50%,black)", color.RGBA{34, 34, 34, 255}, color.RGBA{203, 203, 203, 255}},
		{"border:10px solid", red, red},
		{"border:10px double", red, red},
		{"border:10px inset;display:table", redDark, redLit},
		{"border:10px inset;display:inline-table", redDark, redLit},
		{"border:10px inset;display:table-cell", redDark, redLit},
		{"border:10px inset;display:table-caption", redDark, redLit},
	}
	var body strings.Builder
	for i, c := range cases {
		fmt.Fprintf(&body, `<div style="position:absolute;left:%dpx;top:0;width:50px;height:50px;color:#c04040"><div style="width:20px;height:20px;box-sizing:content-box;%s"></div></div>`, i*50, c.css)
	}
	img := render3DBorders(t, body.String(), len(cases)*50, 50)
	for i, c := range cases {
		assertPixel(t, img, i*50+20, 2, c.top, c.css+": top side")
		assertPixel(t, img, i*50+20, 37, c.bottom, c.css+": bottom side")
	}
}

// An inset border paints exactly as a solid one in the darkened and lit
// colours, straight or rounded. A half-transparent colour is darkened and
// lit as if opaque and keeps its alpha.
func TestBoxBorderPainter_InsetPaintsAsSolidSides(t *testing.T) {
	for _, c := range []struct{ rgb, dark, lit, alpha string }{
		{"128,128,128", "44,44,44", "212,212,212", "1"},
		{"0,0,255", "0,0,171", "0,0,255", ".5333"},
		{"0,0,0", "84,84,84", "168,168,168", ".5333"},
		{"255,255,255", "171,171,171", "255,255,255", ".5"},
		{"10,200,30", "5,116,17", "12,255,38", ".25"},
	} {
		dark, lit := "rgba("+c.dark+","+c.alpha+")", "rgba("+c.lit+","+c.alpha+")"
		for _, radius := range []string{"0", "9px"} {
			paint := func(border string) *image.RGBA {
				return render3DBorders(t, `<div style="width:12px;height:12px;border-radius:`+radius+`;border:5px `+border+`"></div>`, 24, 24)
			}
			inset := paint("inset rgba(" + c.rgb + "," + c.alpha + ")")
			solid := paint(fmt.Sprintf("solid;border-color:%s %s %s %s", dark, lit, lit, dark))
			if rgbAt(inset, 11, 2) == white {
				t.Errorf("rgba(%s,%s), radius %s: nothing painted", c.rgb, c.alpha, radius)
			}
			wantImagesWithin(t, inset, solid, 0, fmt.Sprintf("solid sides, rgba(%s,%s), radius %s", c.rgb, c.alpha, radius))
		}
	}
}

// Straight sides, on a 6x6 padding box. A groove or ridge one pixel wide
// is solid (BorderEdge::EffectiveStyle); wider ones give the odd pixel to
// the outer half (DrawRidgeOrGrooveBoxSide).
func TestBoxBorderPainter_Straight3DBorders(t *testing.T) {
	inset1 := []string{
		"DDDDDDD/",
		"D......L",
		"D......L",
		"D......L",
		"D......L",
		"D......L",
		"D......L",
		"/LLLLLLL",
	}
	inset3 := []string{
		"DDDDDDDDDDD/",
		"DDDDDDDDDD/L",
		"DDDDDDDDD/LL",
		"DDD......LLL",
		"DDD......LLL",
		"DDD......LLL",
		"DDD......LLL",
		"DDD......LLL",
		"DDD......LLL",
		"DD/LLLLLLLLL",
		"D/LLLLLLLLLL",
		"/LLLLLLLLLLL",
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
		"DDDDDDDDD/",
		"DLLLLLLL/L",
		"DL......DL",
		"DL......DL",
		"DL......DL",
		"DL......DL",
		"DL......DL",
		"DL......DL",
		"D/DDDDDDDL",
		"/LLLLLLLLL",
	}
	groove3 := []string{
		"DDDDDDDDDDD/",
		"DDDDDDDDDDDL",
		"DDLLLLLLL/DL",
		"DDL......DDL",
		"DDL......DDL",
		"DDL......DDL",
		"DDL......DDL",
		"DDL......DDL",
		"DDL......DDL",
		"DD/DDDDDDDDL",
		"DDDDDDDDDDDL",
		"/LLLLLLLLLLL",
	}
	groove5 := []string{
		"DDDDDDDDDDDDDDD/",
		"DDDDDDDDDDDDDD/L",
		"DDDDDDDDDDDDDDLL",
		"DDDLLLLLLLLL/DLL",
		"DDDLLLLLLLL/DDLL",
		"DDDLL......DDDLL",
		"DDDLL......DDDLL",
		"DDDLL......DDDLL",
		"DDDLL......DDDLL",
		"DDDLL......DDDLL",
		"DDDLL......DDDLL",
		"DDDL/DDDDDDDDDLL",
		"DDD/DDDDDDDDDDLL",
		"DDDDDDDDDDDDDDLL",
		"D/LLLLLLLLLLLLLL",
		"/LLLLLLLLLLLLLLL",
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
		// Off the page origin: textshape's DrawContextImpl.pathBoundingBox
		// leaves a path point at (0, 0) out of a clip's bounds.
		{"solid next to groove", "border:4px;border-style:solid groove;margin-left:1px", []string{
			".DSSSSSSSSSSSSS",
			".DDSSSSSSSSSSSL",
			".DDLSSSSSSSSSLL",
			".DDLLSSSSSSSDLL",
			".DDLL......DDLL",
			".DDLL......DDLL",
			".DDLL......DDLL",
			".DDLL......DDLL",
			".DDLL......DDLL",
			".DDLL......DDLL",
			".DDLLSSSSSSSDLL",
			".DDLSSSSSSSSSLL",
			".DDSSSSSSSSSSSL",
			".DSSSSSSSSSSSSS",
		}},
		{"groove without a left side", "border:4px groove;border-left:0", []string{
			"DDDDDDDDD/",
			"DDDDDDDD/L",
			"LLLLLLL/LL",
			"LLLLLL/DLL",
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
// pixel goes to the inner half, unlike a straight one's. '?' also stands
// for the arc-edge pixels a solid rounded border already covers otherwise
// than in Chrome; TestBoxBorderPainter_InsetPaintsAsSolidSides compares those.
func TestBoxBorderPainter_Rounded3DBorders(t *testing.T) {
	inset4 := []string{
		"....????DDDD????....",
		"..???DDDDDDDDDD???..",
		".??DDDDDDDDDDDDDD??.",
		".?DDDDDDDDDDDDDD?L?.",
		"??DDD???....????LL??",
		"?DDD??........??LLL?",
		"?DDD?..........?LLL?",
		"?DDD?..........?LLL?",
		"?DDD?..........?LLL?",
		"?DDD?..........?LLL?",
		"?DDD??........??LLL?",
		"??DD????....???LLL??",
		".?D?LLLLLLLLLLLLLL?.",
		".??LLLLLLLLLLLLLL?..",
		"..???LLLLLLLLLL???..",
		"....????LLLL????....",
	}
	groove4 := []string{
		"....????DDDD????....",
		"..???DDDDDDDDDD???..",
		".??DD???LLLL???DD??.",
		".?D??LLLLLLLLLL??L?.",
		"??D?L???....?????L??",
		"?D?L??........??D?L?",
		"?D?L?..........?D?L?",
		"?D?L?..........?D?L?",
		"?D?L?..........?D?L?",
		"?D?L?..........?D?L?",
		"?D?L??........??D?L?",
		"??D?????....???D?L??",
		".?D??DDDDDDDDDD??L?.",
		".??LL???DDDD???LL?..",
		"..???LLLLLLLLLL???..",
		"....????LLLL????....",
	}
	groove3 := []string{
		"...????DDDD????...",
		"..?????LLLL?????..",
		".???LLLLLLLLLL???.",
		"???L???....???????",
		"??L??........??D??",
		"??L?..........?D??",
		"??L?..........?D??",
		"??L?..........?D??",
		"??L?..........?D??",
		"??L??........??D??",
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
		"??.???........??SSS?",
		"??.??..........?SSS?",
		"??.??..........?SSS?",
		"??.??..........?SSS?",
		"??.??..........?SSS?",
		"??.???........??SSS?",
		"???.????....???LSS??",
		".???LLLLLLLLLLLLLS?.",
		".??LLLLLLLLLLLLLL??.",
		"..???LLLLLLLLLL???..",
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
