package css

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"louis14/pkg/html"
)

// computedValueCase is a style sheet for computedValueBody, an element of it
// (#g, #p, #t, #c, #a, the list #u, or "b" for #t::before) with a property, and the value
// that Chrome 158 computes for it.
type computedValueCase struct {
	css, target, want string
}

type computedColorCase struct{ color, want string }

// #t goes from class t to class "t on" when the sheet has a rule for .on.
const computedValueBody = `<style>* {border-style: solid; outline-style: solid} #t::before {content: "x"}</style>
	<div id="g"><div id="p"><div id="t" class="t" data-l="6" data-n="2">a<div id="c">b</div><a id="a" href="http://unvisited.invalid/">l</a></div></div><ul id="u"></ul></div>`

func checkComputedValues(t *testing.T, cases []computedValueCase) {
	t.Helper()
	for _, tc := range cases {
		doc, err := html.Parse(`<!DOCTYPE html>` + strings.Replace(computedValueBody, `</style>`, `</style><style>`+tc.css+`</style>`, 1))
		if err != nil {
			t.Fatalf("html.Parse: %v", err)
		}
		f := transitionFixtureOf(t, doc, nil)
		styles := f.recalc()
		if strings.Contains(tc.css, ".on") {
			f.target.Attributes["class"] = "t on"
			styles = f.recalc()
		}
		id, property, _ := strings.Cut(tc.target, " ")
		style := styles[doc.Root.ElementByID(id)]
		if id == "b" {
			style = ComputePseudoElementStyle(f.target, "before", ParseDocumentStylesheets(doc), 800, 600, styles[f.target])
		}
		if got := computedValue(style, property); got != tc.want {
			t.Errorf("%s: %s = %q, want %q", tc.css, tc.target, got, tc.want)
		}
	}
}

func computedColor(c Color) string {
	return fmt.Sprintf("rgba(%d,%d,%d,%g)", c.R, c.G, c.B, c.A)
}

// computedValue is style's value of property as getComputedStyle writes it, a
// colour as rgba() and an absent value as the initial one.
func computedValue(style *Style, property string) string {
	if corner := slices.Index(borderRadiusLonghands, property); corner >= 0 {
		return fmt.Sprintf("%gpx", style.GetBorderRadiiResolved(100, 100)[corner].Rx)
	}
	switch property {
	case "border-top-width":
		return fmt.Sprintf("%gpx", style.GetBorderWidth().Top)
	case "border-left-width":
		return fmt.Sprintf("%gpx", style.GetBorderWidth().Left)
	case "border-right-width":
		return fmt.Sprintf("%gpx", style.GetBorderWidth().Right)
	case "flex-grow":
		return fmt.Sprint(style.GetFlexGrow())
	case "flex-shrink":
		return fmt.Sprint(style.GetFlexShrink())
	case "color":
		return computedColor(style.GetColor())
	}
	value, ok := style.Get(property)
	switch {
	case strings.HasPrefix(property, "--"):
		return value
	case strings.HasSuffix(property, "-color"):
		if !ok {
			value = "currentcolor"
		}
		if c, ok := ParseColorWithCurrentColor(value, style.GetColor()); ok {
			return computedColor(c)
		}
		return value
	case !ok && (strings.HasPrefix(property, "margin-") || strings.HasPrefix(property, "padding-")):
		return "0px"
	case !ok:
		return map[string]string{
			"left": "auto", "top": "auto", "z-index": "auto", "text-underline-offset": "auto", "column-gap": "normal", "line-height": "normal",
			"font-size": "16px", "outline-width": "3px", "overflow-x": "visible", "overflow-y": "visible",
			"border-top-style": "none", "border-left-style": "none", "outline-style": "none",
		}[property]
	case property == "order" || property == "z-index" || value == "0":
		return value
	}
	if length, ok := style.GetLength(property); ok {
		return fmt.Sprintf("%gpx", length)
	}
	return value
}

// A substituted value that the property does not take is invalid at
// computed-value time, for every longhand of a shorthand, and a component
// keeps its place among the others.
func TestSubstitutedValuesAreChecked(t *testing.T) {
	checkComputedValues(t, []computedValueCase{
		{`#t{border-width:2px 8px calc(0 + 1em)}`, "t border-top-width", "3px"},
		{`#t{--x:2px 8px calc(0 + 1em);border-width:var(--x)}`, "t border-top-width", "3px"},
		{`#t{padding-block:1px 2px 3px}`, "t padding-bottom", "0px"},
		{`#t{--x:1px 2px 3px;padding-block:var(--x)}`, "t padding-bottom", "0px"},
		{`#t{--x:1px 2px 3px;margin-inline:var(--x)}`, "t margin-left", "0px"},
		{`#t{--x:1px 2px 3px;inset-inline:var(--x)}`, "t left", "auto"},
		{`#t{--x:red;font-size:var(--x)}`, "t font-size", "16px"},
		{`a{flex:auto 2 3}`, "a flex-shrink", "3"},
		{`a{flex:3px 2}`, "a flex-shrink", "1"},
		{`a{flex:2 3px 4}`, "a flex-grow", "0"},
		{`a{flex:2 3 4}`, "a flex-shrink", "1"},
		{`a{flex:1px 2px 3px 1 4px}`, "a flex-grow", "0"},
		{`a{--a:1px 2px 3px;flex:var(--a) 1 4px}`, "a flex-grow", "0"},
		{`#t{--x:5px;text-decoration-color:var(--x)}`, "t text-decoration-color", "rgba(0,0,0,1)"},
		{`#t{--x:5px;outline-color:var(--x)}`, "t outline-color", "rgba(0,0,0,1)"},
		{`#g{--l3:5px} #p{--c2:var(--l2, var(--c2,));--l2:var(--l3)} #t{text-decoration-color:var(--c2)}`, "t text-decoration-color", "rgba(0,0,0,1)"},
		{`#g{text-underline-offset:1px} #t{--l:block 1em;text-underline-offset:var(--l)}`, "t text-underline-offset", "1px"},
		{`#g{--l:block 1em} *{text-underline-offset:var(--l)}`, "t text-underline-offset", "auto"},
		{`#t{--c1:#00f; overflow:var(--c1)}`, "t overflow-y", "visible"},
		{`#t{--c1:solid; overflow:var(--c1)}`, "t overflow-y", "visible"},
		{`#c{--l3:1px;--l2:3px; --l1:0px; border-left:calc(var(--l1, 5px) + var(--l3)) solid var(--l2)}`, "c border-left-width", "0px"},
		{`#t{--l3:0px; border-left:var(--l3) solid var(--l3, #00f)}`, "t border-left-style", "none"},
		{`@layer a{#t::before{border-left-color:var(--no); border:calc(0 + 5px) dotted rgba(0, 0, 0, 0.5)}}`, "b border-left-color", "rgba(0,0,0,1)"},
		{`#a{--c2:currentcolor; border-width:1px 1px 1px var(--c2)}`, "a border-left-width", "3px"},
		{`#g{--n1:0; --k1:solid} #t::before{flex:1 var(--n1) var(--k1, inherit)}`, "b flex-shrink", "1"},
		{`@layer a{*{border-left:var(--l1) solid rgb(1, 2, 3)}} #p{--l1:env(nope); --l1:attr(data-n type(<number>), 2)}`, "t border-left-color", "rgba(0,0,0,1)"},
		{`*{border-left:var(--l1) solid rgb(1, 2, 3)} #p{--l1:2}`, "t border-left-width", "0px"},
		{`#p{--a:rgb(1, 2, 3);padding-block:var(--a)}`, "p padding-top", "0px"},
		{`#g{--l2:none 1em} div{border-top-width:var(--l2, 2px)}`, "p border-top-width", "3px"},
		{`#t{--a:2px;outline:3px solid var(--a)}`, "t outline-width", "3px"},
		{`#t{--a:lime;line-height:calc(var(--a) * 2)}`, "t line-height", "normal"},
		{`#t{--a:rgb(1, 2, 3);padding:var(--a)}`, "t padding-top", "0px"},
		{`#t{--a:rgb(1, 2, 3);margin:var(--a)}`, "t margin-top", "0px"},
		{`#p{--k:clip} #t{border-style:var(--k)}`, "t border-top-style", "none"},
		{`#p{--k:auto} #t{border:3px solid;border-top-style:var(--k);border-left:3px var(--k);outline:3px var(--k)}`, "t border-top-style", "none"},
	})
}

// The flex shorthand gives an omitted basis 0%, a written 0 stays a length
// (Flex::ParseShorthand, shorthands_custom.cc:3030-3033 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :3150-3153 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The values are Chrome 159's.
func TestFlexShorthandOmittedBasis(t *testing.T) {
	checkComputedValues(t, []computedValueCase{
		{`a{flex:1}`, "a flex-basis", "0%"},
		{`a{flex:2 3}`, "a flex-basis", "0%"},
		{`a{--n:1;flex:var(--n)}`, "a flex-basis", "0%"},
		{`a{flex:1 1 0px}`, "a flex-basis", "0px"},
		{`a{flex:3px}`, "a flex-basis", "3px"},
		{`a{flex:none}`, "a flex-basis", "auto"},
	})
}

// A math function is a value of the property when its type is one the property
// takes, whatever the types and functions inside it, and only then.
func TestMathFunctionsAreChecked(t *testing.T) {
	checkComputedValues(t, []computedValueCase{
		{`#t{--x:4px;font-size:calc(16px + var(--x) * (800px - 320px) / 480px)}`, "t font-size", "20px"},
		{`#t{--x:4px;font-size:clamp(1px, calc(16px + var(--x) * (800px - 320px) / 480px), 90px)}`, "t font-size", "20px"},
		{`#t{margin:calc(4px * (800px - 320px) / 480px)}`, "t margin-top", "4px"},
		{`#t{border-radius:calc(4px * (800px - 320px) / 480px)}`, "t border-top-left-radius", "4px"},
		{`#t{--x:4px;border-top-width:calc(var(--x) * (8px / 4px))}`, "t border-top-width", "8px"},
		{`#t{--x:calc(100px * (200px / 100px));padding-left:var(--x)}`, "t padding-left", "200px"},
		{`#t{--x:2px;padding-left:min(var(--x) * (8px / 4px), 9px)}`, "t padding-left", "4px"},
		{`#t{padding:calc(1px * pow(2,3)) 2px}`, "t padding-left", "2px"},
		{`#t{margin:calc(1rch + 1px) 2px}`, "t margin-left", "2px"},
		{`#t{--x:calc(2px * (8px / 4px)) 3px;padding-left:var(--x)}`, "t padding-left", "0px"},
		{`#t{--x:4px;margin-left:calc(var(--x) * 8px)}`, "t margin-left", "0px"},
		{`#t{--x:2px;padding-left:calc(var(--x) * 4px / 2)}`, "t padding-left", "0px"},
		{`#t{--x:2px;padding-left:calc(var(--x) * foo(1))}`, "t padding-left", "0px"},
		{`#t{--x:2zz;padding-left:calc(var(--x) * 2)}`, "t padding-left", "0px"},
	})
}

// The keywords of a border or outline shorthand match in any case.
func TestLineStyleKeywordsMatchInAnyCase(t *testing.T) {
	checkComputedValues(t, []computedValueCase{
		{`#t{border:1px SOLID red}`, "t border-top-width", "1px"},
		{`#t{border:1px solid red;border:2px Dashed blue}`, "t border-top-style", "dashed"},
		{`#t{border-inline-start:2px DOTTED red}`, "t border-left-style", "dotted"},
		{`#t{--x:SOLID;border:1px var(--x) red}`, "t border-top-color", "rgba(255,0,0,1)"},
		{`#t{outline:1px SOLID red}`, "t outline-width", "1px"},
		{`#t{outline:AUTO 2px}`, "t outline-width", "2px"},
	})
}

// A part of a border or outline shorthand is a width, a style or a colour, and
// invalid when it is none of them: a math function is a width whatever its
// value and the case of its name.
func TestLineShorthandComponents(t *testing.T) {
	checkComputedValues(t, []computedValueCase{
		{`#t{border:CALC(2px + 3PX) solid red}`, "t border-top-width", "5px"},
		{`#t{--x:MIN(4px, 5px);border:var(--x) solid red}`, "t border-top-width", "4px"},
		{`#t{border:calc(1px / 0) solid red}`, "t border-top-color", "rgba(255,0,0,1)"},
		{`#t{border-inline:MIN(4px, 5px) solid red}`, "t border-left-width", "4px"},
		{`#t{outline:CALC(2px + 3PX) solid red}`, "t outline-width", "5px"},
		{`#t{outline:lime MIN(4px, 5px) dotted}`, "t outline-color", "rgba(0,255,0,1)"},
		{`#t{outline:1px solid red;outline:calc(1px * 2px) solid lime}`, "t outline-color", "rgba(255,0,0,1)"},
		{`#t{border-inline-start:1px solid red;border-inline-start:foo solid}`, "t border-left-color", "rgba(255,0,0,1)"},
		{`#t{--x:10%;border-inline-start:var(--x) solid}`, "t border-left-style", "none"},
		{`#t{border:calc(1px - 5px) solid red}`, "t border-top-width", "0px"},
	})
}

// A border or outline shorthand takes every colour that Blink does, written out
// or through var(), and keeps its width and style. #t's color is currentcolor;
// Chrome 158's oklab() is given in the sRGB of louis14's Color.
func TestLineShorthandColors(t *testing.T) {
	const open = "#t{color:rgb(0,100,50);"
	lines := []struct{ shorthand, longhand string }{{"border", "border-top"}, {"border-left", "border-left"}, {"outline", "outline"}}
	var cases []computedValueCase
	for _, tc := range []computedColorCase{
		{"-webkit-link", "rgba(0,0,238,1)"},
		{"-WEBKIT-ActiveLink", "rgba(255,0,0,1)"},
		{"alpha(from red / .5)", "rgba(255,0,0,0.5)"},
		{"ALPHA(FROM red/50%)", "rgba(255,0,0,0.5)"},
		{"alpha(from red / none)", "rgba(255,0,0,0)"},
		{"alpha(from red / 2)", "rgba(255,0,0,1)"},
		{"alpha(from red / -1)", "rgba(255,0,0,0)"},
		{"alpha(from red / calc(10% + 40%))", "rgba(255,0,0,0.5)"},
		{"alpha(from rgb(0 128 0 / .4) / alpha)", "rgba(0,128,0,0.4)"},
		{"alpha(from rgb(0 128 0 / .4) / calc(Alpha * .5))", "rgba(0,128,0,0.2)"},
		{"alpha(from red / min(alpha, .3))", "rgba(255,0,0,0.3)"},
		{"alpha(from red / calc(sin(90deg)))", "rgba(255,0,0,1)"},
		{"alpha(from currentcolor / .5)", "rgba(0,100,50,0.5)"},
		{"alpha(from -webkit-link / .5)", "rgba(0,0,238,0.5)"},
		{"alpha(from alpha(from red / .5) / calc(alpha / 2))", "rgba(255,0,0,0.25)"},
		{"alpha(from color-mix(red, blue) / .5)", "rgba(140,83,162,0.5)"},
		{"color-mix(red, blue)", "rgba(140,83,162,1)"},
		{"COLOR-MIX(30% RED, Blue)", "rgba(93,75,200,1)"},
		{"color-mix(red, blue 30%)", "rgba(186,77,121,1)"},
		{"color-mix(red calc(10% + 20%), blue)", "rgba(93,75,200,1)"},
		{"color-mix(red calc(-10%), blue)", "rgba(0,0,255,1)"},
		{"color-mix(red calc(50% * sin(90deg)), blue)", "rgba(140,83,162,1)"},
		{"color-mix(30%red,blue)", "rgba(93,75,200,1)"},
		{"color-mix(red 30%, blue 30%)", "rgba(140,83,162,0.6)"},
		{"color-mix(red 0%, blue 0%)", "rgba(140,83,162,0)"},
		{"color-mix(rgb(255 0 0 / .5), blue)", "rgba(101,78,194,0.75)"},
		{"color-mix(transparent 25%, red)", "rgba(255,0,0,0.75)"},
		{"color-mix(red, currentcolor)", "rgba(156,90,39,1)"},
		{"color-mix(-webkit-link, lime)", "rgba(0,166,182,1)"},
		// 125, 174, 131 in Chrome: Color rounds the inner one to 8 bits.
		{"color-mix(color-mix(red, blue), lime)", "rgba(124,174,130,1)"},
		{"color-mix(in srgb, currentcolor, color-mix(red, blue))", "rgba(70,92,106,1)"},
		{"color-mix(in srgb, alpha(from currentcolor / 1), blue)", "rgba(0,50,153,1)"},
		{"rgb(from color-mix(red, currentcolor) r g b)", "rgba(156,90,39,1)"},
		{"rgb(from alpha(from currentcolor / .5) r g b / alpha)", "rgba(0,100,50,0.5)"},
		{"contrast-color(-webkit-link)", "rgba(255,255,255,1)"},
	} {
		for _, line := range lines {
			for _, css := range []string{
				open + line.shorthand + ":1px dotted " + tc.color + "}",
				open + "--c:" + tc.color + ";" + line.shorthand + ":1px dotted var(--c)}",
			} {
				cases = append(cases, computedValueCase{css, "t " + line.longhand + "-width", "1px"},
					computedValueCase{css, "t " + line.longhand + "-style", "dotted"},
					computedValueCase{css, "t " + line.longhand + "-color", tc.want})
			}
		}
	}
	for _, color := range []string{
		"-webkit-text", "-internal-light-dark(red, blue)",
		"alpha(from red)", "alpha(red / .5)", "alpha(from red .5)", "alpha(from red /)", "alpha(from foo / .5)",
		"alpha(from red / 1px)", "alpha(from red / r)", "alpha(from red / alpha%)", "alpha(from red / calc(alpha + 20%))",
		"alpha(from red / .5 .5)", "alpha(from red / foo(sin(1)))", "alpha(from red / 10/**/%)", "alpha()",
		"color-mix(red)", "color-mix(red, blue, lime)", "color-mix(red blue)", "color-mix(foo, blue)", "color-mix(red, blue,)",
		"color-mix(red -10%, blue)", "color-mix(110% red, blue)", "color-mix(red 30, blue)", "color-mix(10% red 20%, blue)",
	} {
		for _, line := range lines {
			literal := open + line.shorthand + ":2px dotted red;" + line.shorthand + ":1px solid " + color + "}"
			substituted := open + "--c:" + color + ";" + line.shorthand + ":1px solid var(--c)}"
			cases = append(cases, computedValueCase{literal, "t " + line.longhand + "-width", "2px"},
				computedValueCase{literal, "t " + line.longhand + "-style", "dotted"},
				computedValueCase{literal, "t " + line.longhand + "-color", "rgba(255,0,0,1)"},
				computedValueCase{substituted, "t " + line.longhand + "-style", "none"},
				computedValueCase{substituted, "t " + line.longhand + "-color", "rgba(0,100,50,1)"})
		}
	}
	checkComputedValues(t, cases)
}

// A border or outline shorthand keeps its width and style when its colour is one
// that Blink takes and louis14 cannot compute, and is invalid when Blink does
// not take the colour. Every verdict is Chrome 158's.
func TestLineShorthandColorSyntax(t *testing.T) {
	lines := []struct{ shorthand, longhand string }{
		{"border", "border-top"}, {"border-left", "border-left"}, {"border-inline-start", "border-left"}, {"outline", "outline"},
	}
	valid := []string{
		"hsl(30, 50%, calc(10% + 20%))", "rgb(max(1, 2) 0 0)", "rgb(1 2 3 / max(1, 2))", "rgba(1, 2, 3, max(1, 2))",
		"hsl(30 max(1, 2) 50%)", "hsl(30 50% max(1, 2))", "hsl(30 50% 50% / max(1, 2))", "color(from red display-p3-linear r g b)",
		"hsl(from red calc(h + 1) s l)", "hsla(from red calc(h + 1) s l)", "hsl(calc(sibling-index() * 10) 50% 50%)",
		// The colour functions.
		"HSL(calc(10)50% 50%/1)", "hsl(calc(30) none none / none)", "hwb(calc(30) 10% 20%)", "lch(50 20 calc(10deg + 20deg))",
		"oklch(.5 .2 calc(30))", "lab(calc(30) max(1, 2) 3)", "rgb(max(1%, 2%), 0%, 0%)", "rgb(max(1, 2) 0% 0)",
		"color(xyz max(0, 1) 0 0)", "color(display-p3-linear max(0, 1) 0 0)", "alpha(from hsl(calc(30) 1% 2%) / .5)",
		"color-mix(hsl(calc(30) 1% 2%) calc(110%), blue)", "color-mix(in hsl longer hue, hsl(calc(30) 1% 2%), blue)",
		"color-mix(in LCH LONGER HUE, hsl(calc(30) 1% 2%), blue)", "contrast-color(hsl(calc(30) 1% 2%) )",
		"color-mix(in srgb, red, light-dark(hsl(calc(30) 1% 2%), blue))", "light-dark(hsl(calc(30) 1% 2%) , blue )",
		// The components of a relative colour.
		"hsl(from red calc(H + 1) S L / calc(alpha * 50%))", "hsl(from red alpha s l)", "hsl(from red 10deg 10 10%)",
		"hsl(from red calc(1deg * 1% / 1%) s l)", "hsl(from hsl(calc(30) 1% 2%) calc(h + 1) s l)",
		"hsl(from currentcolor calc(sin(h)) s l)", "color(from red xyz calc(X) Y z)", "color(from red srgb calc(r / 2) g b / calc(alpha / 2))",
		// The types of math.
		"hsl(calc(pi) 50% 50%)", "hsl(calc(10px * 2deg / 1px) 50% 50%)", "hsl(calc(1px / 1%) 50% 50%)",
		"hsl(calc((1px + 1%) / 1px) 50% 50%)", "hsl(calc(10rcap / 1rex) 50% 50%)", "hsl(calc(10hz / 1khz) 50% 50%)",
		"hsl(30 calc(1px * 1% / 1px) 50%)", "hsl(calc(max(1px * 1px) / 1px / 1px) 50% 50%)", "hsl(clamp(none, 20, 30) 50% 50%)",
		"hsl(asin(1) 50% 50%)", "hsl(atan2(1px * 1px, 1px * 1px) 50% 50%)", "hsl(30 pow(2, 3) 50%)", "hsl(30 sqrt(4%) 50%)",
		"hsl(calc(sqrt(4em) / 1em) 50% 50%)", "hsl(exp(2em) 50% 50%)", "hsl(30 hypot(3%, 4%) 50%)", "hsl(30 log(2, 3) 50%)",
		"hsl(round(UP, 10deg, 3deg) 50% 50%)", "hsl(round(10.5) 50% 50%)", "hsl(mod(10, 3) 50% 50%)", "hsl(sign(-10px) 50% 50%)",
		"hsl(abs(-10deg) 50% 50%)", "hsl(30 progress(1px, 0px, 2px) 50%)", "hsl(30 random(1%, 3%) 50%)",
		"hsl(random(--a element-scoped property-scoped, 1, 3) 50% 50%)", "hsl(random(fixed calc(.5), 1, 3, 1) 50% 50%)",
	}
	for _, hue := range []string{"calc(10 + 20)", "calc(30)", "calc(10deg + 20deg)", "calc(.1turn)", "max(10, 20)", "CALC(30)", "sin(1)"} {
		valid = append(valid, "hsl("+hue+" 100% 50%)", "hsl("+hue+", 100%, 50%)", "hsla("+hue+", 100%, 50%, .5)")
	}
	// Those louis14 can compute: #t is a first child.
	computed := []computedColorCase{
		{"alpha(from red / calc(sibling-index() * .1))", "rgba(255,0,0,0.1)"},
		{"alpha(from red / sibling-index())", "rgba(255,0,0,1)"},
		{"color-mix(red calc(sibling-index() * 10%), blue)", "rgba(41,48,237,1)"},
	}
	for _, tc := range computed {
		valid = append(valid, tc.color)
	}
	var cases []computedValueCase
	for _, line := range lines {
		width, style, color := "t "+line.longhand+"-width", "t "+line.longhand+"-style", "t "+line.longhand+"-color"
		for _, tc := range computed {
			cases = append(cases, computedValueCase{"#t{" + line.shorthand + ":1px dotted " + tc.color + "}", color, tc.want},
				computedValueCase{"#t{--c:" + tc.color + ";" + line.shorthand + ":1px dotted var(--c)}", color, tc.want})
		}
		for _, valid := range valid {
			literal := "#t{" + line.shorthand + ":7px solid lime;" + line.shorthand + ":1px dotted " + valid + "}"
			substituted := "#t{--c:" + valid + ";" + line.shorthand + ":1px dotted var(--c)}"
			cases = append(cases, computedValueCase{literal, width, "1px"}, computedValueCase{literal, style, "dotted"},
				computedValueCase{substituted, width, "1px"}, computedValueCase{substituted, style, "dotted"})
		}
		for _, invalid := range []string{
			// The colour functions.
			"color(rec2100-linear max(0, 1) 0 0)", "color(rec2100-pq 1 0 0)", "color(rec2100-hlg 1 0 0)", "color(from red rec2100-pq r g b)",
			"color(foo max(0, 1) 0 0)", "color(max(0, 1) 0 0)", "color(srgb max(0, 1), 0, 0)", "color(srgb max(0, 1) 0)",
			"hsl(30, 50%, calc(30))", "hsl(calc(30), none, 50%)", "hsl(calc(30), 100%, 50%, none)", "hsl(calc(30) 100%, 50%)",
			"hsl(calc(30), 100% 50%)", "hsl(calc(30), 100%, 50% / 1)", "hsl(calc(30) 100% 50% , 1)", "hsl(calc(30) 100% 50% 1)",
			"hsl(calc(30) 100% 50% /)", "hsl(calc(30) 100% 50% / 1px)", "hsl(calc(30), 100%, 50%,)", "hsl(calc(30) 100%)",
			"hwb(calc(30), 10%, 20%)", "rgb(max(1, 2), 0%, 0)", "rgb(max(1deg, 2deg) 0 0)", "lch(50 20 calc(10%))", "lab(calc(30deg) 1 2)",
			"foo(calc(30) 100% 50%)", "device-cmyk(0 1 1 0)", "alpha(from hsl(calc(30px) 1% 2%) / .5)", "alpha(from red / asin(1))",
			"color-mix(red sin(1), blue)", "color-mix(red calc(sibling-index() * 10), blue)", "color-mix(red calc(1px / 1px), blue)",
			"color-mix(hypot(10%, 20%) red 10%, blue)", "color-mix(hsl(calc(30) 1% 2%) 110%, blue)", "color-mix(hsl(calc(30) 1% 2%))",
			"color-mix(in hsl longer, hsl(calc(30) 1% 2%), blue)", "color-mix(in lab longer hue, hsl(calc(30) 1% 2%), blue)",
			"color-mix(in foo, hsl(calc(30) 1% 2%), blue)", "color-mix(in, hsl(calc(30) 1% 2%), blue)",
			"color-mix(in rec2100-linear, hsl(calc(30) 1% 2%), blue)", "color-mix(in srgb hsl(calc(30) 1% 2%), blue)",
			"color-mix(in srgb, hsl(calc(30) 1% 2%), blue, red)", "contrast-color(hsl(calc(30px) 1% 2%))",
			"contrast-color(hsl(calc(30) 1% 2%) max)", "light-dark(hsl(calc(30px) 1% 2%), blue)", "light-dark(hsl(calc(30) 1% 2%))",
			"red hsl(calc(30) 100% 50%)", "hsl(calc(30) 100% 50%) hsl(calc(30) 100% 50%)",
			// The components of a relative colour.
			"hsl(from red calc(h + 1), s, l)", "hsl(from red calc(h + 10deg) s l)", "hsl(from red calc(h + 1) s)",
			"hsl(from red calc(h + 1) s l l)", "hsl(from red calc(r + 1) s l)", "hsl(from red 10% s l)", "hsl(from foo calc(h + 1) s l)",
			"hsl(red calc(h + 1) s l)", "color(from red xyz calc(r) y z)", "color(from red calc(r) g b)", "rgb(calc(r) 0 0)",
			// The types of math.
			"hsl(calc(10px) 50% 50%)", "hsl(calc(10%) 50% 50%)", "hsl(calc(1deg + 1%) 50% 50%)", "hsl(calc(1deg * (1% / 1%)) 50% 50%)",
			"hsl(30 calc(1 + 1%) 50%)", "hsl(calc(10+20) 50% 50%)", "hsl(calc(10 20) 50% 50%)", "hsl(calc() 50% 50%)", "hsl(calc(foo) 50% 50%)",
			"hsl(calc(10deg * 1deg) 50% 50%)", "hsl(calc(1 / 1deg) 50% 50%)", "hsl(calc(1fr / 1fr) 50% 50%)", "hsl((10) 50% 50%)",
			"hsl(pi 50% 50%)", "hsl(max(1, ) 50% 50%)", "hsl(max(1 2) 50% 50%)", "hsl(min(10deg, 20) 50% 50%)", "hsl(-webkit-max(10) 50% 50%)",
			"hsl(max(1px * 1px, 1px * 1px) 50% 50%)", "hsl(clamp(1, none, 2) 50% 50%)", "hsl(clamp((none), 1, 2) 50% 50%)",
			"hsl(sin(1px) 50% 50%)", "hsl(sin(1, 2) 50% 50%)", "hsl(asin(1deg) 50% 50%)", "hsl(atan2(1px, 2) 50% 50%)",
			"hsl(30 pow(2px, 3) 50%)", "hsl(sqrt(4deg) 50% 50%)", "hsl(calc(sqrt(4px) / 1px) 50% 50%)", "hsl(exp(1s) 50% 50%)",
			"hsl(30 hypot() 50%)", "hsl(30 log(2, 3, 4) 50%)", "hsl(round(10deg) 50% 50%)", "hsl(round(foo, 10deg, 3deg) 50% 50%)",
			"hsl(rem(10) 50% 50%)", "hsl(sign(1px * 1px) 50% 50%)", "hsl(abs(1, 2) 50% 50%)", "hsl(30 progress(1px, 0, 2px) 50%)",
			"hsl(random(1, 2px) 50% 50%)", "hsl(random(fixed 2, 1, 3) 50% 50%)", "hsl(random(--a auto, 1, 3) 50% 50%)",
			"hsl(sibling-index(1) 50% 50%)", "hsl(30 anchor(top) 50%)", "hsl(30 calc-size(auto, 3px) 50%)", "hsl(30 media-progress(width, 0px, 100px) 50%)",
		} {
			literal := "#t{" + line.shorthand + ":7px solid lime;" + line.shorthand + ":1px dotted " + invalid + "}"
			cases = append(cases, computedValueCase{literal, width, "7px"}, computedValueCase{literal, style, "solid"},
				computedValueCase{literal, color, "rgba(0,255,0,1)"},
				computedValueCase{"#t{--c:" + invalid + ";" + line.shorthand + ":1px dotted var(--c)}", style, "none"})
		}
	}
	checkComputedValues(t, cases)
}

// Math in a channel or the alpha of a colour function is computed, with the values
// of Chrome 158, and in a percentage of color-mix(). A border whose colour louis14
// cannot compute is in currentcolor, not in a colour that Chrome does not have there
// either.
func TestMathInColorChannels(t *testing.T) {
	var cases []computedValueCase
	for _, tc := range []computedColorCase{
		{"rgb(1 2 3 / calc(10 + 20))", "rgba(1,2,3,1)"}, {"rgba(1, 2, 3, calc(1 / 2))", "rgba(1,2,3,0.5)"},
		{"rgb(1 2 3/calc(1 / 2))", "rgba(1,2,3,0.5)"}, {"rgb(max(1, 2), 0, 0)", "rgba(2,0,0,1)"},
		{"rgb(calc(10% + 20%) 0 0)", "rgba(77,0,0,1)"}, {"hsl(calc(10 + 20) 100% 50%)", "rgba(255,128,0,1)"},
		{"HSL(CALC(10 + 20), 100%, 50%)", "rgba(255,128,0,1)"},
		{"hsl(30 50% calc(10 + 20))", "rgba(115,77,38,1)"}, {"hsl(30, 50%, calc(10% + 20%))", "rgba(115,77,38,1)"},
		{"hwb(30 0% 0% / calc(30))", "rgba(255,128,0,1)"}, {"color(srgb calc(10% + 30%) 0 0)", "rgba(102,0,0,1)"},
		{"color(srgb 1 0 0 / max(1, 2))", "rgba(255,0,0,1)"},
		{"color-mix(in srgb, hsl(calc(10 + 20) 100% 50%), blue)", "rgba(128,64,128,1)"},
		{"color-mix(in srgb, red calc(10% + 20%), blue)", "rgba(77,0,179,1)"}, {"color-mix(in srgb, 30% red, blue)", "rgba(77,0,179,1)"},
		{"color-mix(in srgb, calc(sibling-index() * 10%) red, blue)", "rgba(26,0,230,1)"},
	} {
		cases = append(cases, computedValueCase{"#t{border:1px solid " + tc.color + "}", "t border-top-color", tc.want})
	}
	for _, color := range []string{
		"rgb(1 2 3 / sin(1))", "rgba(1, 2, 3, sin(1))", "color(srgb 1 0 0 / sin(1))", "oklab(from red calc(l + 1) a b)",
		"hsl(calc(10deg + 20deg) 100% 50%)", "color(from red display-p3-linear r g b)",
		// In a nested colour.
		"color-mix(in srgb, hsl(calc(10deg + 20deg) 100% 50%), blue)", "color-mix(hsl(calc(10deg + 20deg) 100% 50%), blue)",
		"color-mix(in srgb, color-mix(in srgb, rgb(1 2 3 / sin(1)), red), blue)", "rgb(from hsl(calc(10deg + 20deg) 100% 50%) r g b)",
		"light-dark(rgb(1 2 3 / sin(1)), blue)", "light-dark(blue, color(from red display-p3-linear r g b))",
		"contrast-color(hsl(calc(10deg + 20deg) 100% 50%))", "color-mix(in srgb, color(from red display-p3-linear r g b), blue)",
		"alpha(from hsl(calc(10deg + 20deg) 100% 50%) / .5)", "color-mix(in srgb, hsl(from red calc(h + 10) s l), blue)",
	} {
		for _, border := range []string{"border:7px solid lime;border:1px solid " + color, "--c:" + color + ";border:1px solid var(--c)"} {
			cases = append(cases, computedValueCase{"#t{color:rgb(0,100,50);" + border + "}", "t border-top-color", "rgba(0,100,50,1)"},
				computedValueCase{"#t{color:rgb(0,100,50);" + border + "}", "t border-top-width", "1px"})
		}
	}
	checkComputedValues(t, cases)
}

// color-mix() goes round the hue circle as its hue interpolation method says, in
// a longhand and in a shorthand. The values are those of Chrome 158.
func TestColorMixHueInterpolationMethod(t *testing.T) {
	checkComputedColors(t, []computedColorCase{
		{"color-mix(in hsl shorter hue, red, lime)", "rgba(255,255,0,1)"}, {"color-mix(in hsl longer hue, red, lime)", "rgba(0,0,255,1)"},
		{"color-mix(in hsl increasing hue, red, lime)", "rgba(255,255,0,1)"}, {"color-mix(in hsl increasing hue, lime, red)", "rgba(0,0,255,1)"},
		{"color-mix(in hsl decreasing hue, lime, red)", "rgba(255,255,0,1)"}, {"color-mix(in hsl decreasing hue, red, lime)", "rgba(0,0,255,1)"},
		{"color-mix(in hsl longer hue, red, red)", "rgba(0,255,255,1)"}, {"color-mix(in hsl increasing hue, red, red)", "rgba(255,0,0,1)"},
		{"color-mix(in hsl decreasing hue, red 30%, blue)", "rgba(153,0,255,1)"}, {"color-mix(in hsl longer hue, red 30%, blue)", "rgba(0,255,204,1)"},
		{"color-mix(in hwb increasing hue, blue, red)", "rgba(255,0,255,1)"}, {"color-mix(in hwb longer hue, blue, red)", "rgba(0,255,0,1)"},
		{"color-mix(in lch decreasing hue, rgb(200 100 50), rgb(50 100 200))", "rgba(194,64,143,1)"},
		{"color-mix(in lch increasing hue, rgb(200 100 50), rgb(50 100 200))", "rgba(0,138,88,1)"},
		{"color-mix(in oklch decreasing hue, rgb(200 100 50), rgb(50 100 200))", "rgba(171,79,156,1)"},
		{"COLOR-MIX(IN HSL INCREASING HUE, RED, LIME)", "rgba(255,255,0,1)"},
		{"color-mix(in srgb, blue, color-mix(in hsl longer hue, red, lime))", "rgba(0,0,255,1)"},
		{"rgb(from color-mix(in hwb increasing hue, red, lime) r g b)", "rgba(255,255,0,1)"},
	})
}

// In color-mix(), an achromatic colour that is converted to the interpolation
// space has no hue, and neither has one written with none: the mix has the hue of
// the other colour, or 0 when both are missing. A colour written in that space
// keeps its hue. The values are those of Chrome 158.
func TestColorMixMissingHue(t *testing.T) {
	checkComputedColors(t, []computedColorCase{
		{"color-mix(in hsl increasing hue, white, #ff0014)", "rgba(223,159,164,1)"}, {"color-mix(in hsl decreasing hue, #ff0014, white)", "rgba(223,159,164,1)"},
		{"color-mix(in hsl decreasing hue, blue, gray)", "rgba(64,64,191,1)"}, {"color-mix(in hsl longer hue, white, blue)", "rgba(223,223,159,1)"},
		{"color-mix(in hsl, gray, blue)", "rgba(64,64,191,1)"}, {"color-mix(in hwb longer hue, black, blue)", "rgba(128,128,0,1)"},
		{"color-mix(in lch increasing hue, white, red)", "rgba(255,159,128,1)"}, {"color-mix(in lch decreasing hue, red, black)", "rgba(122,27,11,1)"},
		{"color-mix(in lch longer hue, blue, white)", "rgba(116,173,42,1)"}, {"color-mix(in lch, gray, blue)", "rgba(110,79,192,1)"},
		{"color-mix(in oklch decreasing hue, red, gray)", "rgba(198,99,86,1)"},
		{"color-mix(in hsl increasing hue, hsl(none 0% 50%), #ff0014)", "rgba(191,64,74,1)"}, {"color-mix(in lch, lch(50 0 none), red)", "rgba(195,93,67,1)"},
		{"color-mix(in hsl longer hue, gray, hsl(none 100% 50%))", "rgba(191,64,64,1)"}, {"color-mix(in oklch longer hue, rgb(128 128 135), gray)", "rgba(131,127,128,1)"},
		{"color-mix(in lch decreasing hue, red, lch(from gray l c h))", "rgba(200,97,71,1)"},
		{"color-mix(in hsl increasing hue, #ff0014, hsl(0 0% 50%))", "rgba(191,64,69,1)"}, {"color-mix(in hsl, HSLA(200, 0%, 50%, 1), red)", "rgba(149,64,191,1)"},
		{"color-mix(in hsl, red, hsl(calc(100 + 100) 0% 50%))", "rgba(149,64,191,1)"}, {"color-mix(in lch, lch(50 0 200), red)", "rgba(94,136,35,1)"},
		{"color-mix(in oklch, oklch(0.6 0 0) 50%, red)", "rgba(197,96,108,1)"},
	})
}

// A relative colour written in the interpolation space of a color-mix() has the
// hue that its channel gives, also when it is gray; that of a gray origin is
// missing.
func TestColorMixRelativeHue(t *testing.T) {
	checkComputedColors(t, []computedColorCase{
		{"color-mix(in hsl, hsl(from red h 0% l), blue)", "rgba(191,64,191,1)"}, {"color-mix(in hsl longer hue, #ff0014, hsla(from orange h 0% l))", "rgba(64,155,191,1)"},
		{"color-mix(in hsl, hsl(from green 120 0% 50%), orange)", "rgba(150,191,64,1)"}, {"color-mix(in hwb, hwb(from red h 40% 60%) 20%, blue)", "rgba(102,20,224,1)"},
		{"color-mix(in lch, lch(from red l 0 h), blue)", "rgba(185,23,118,1)"}, {"color-mix(in lch longer hue, blue, lch(from red l c none))", "rgba(0,120,0,1)"},
		{"color-mix(in oklch, orange, oklch(from red l 0 h))", "rgba(205,146,113,1)"},
		{"color-mix(in hsl, hsl(from gray h 100% l), blue)", "rgba(0,0,255,1)"}, {"color-mix(in lch, lch(from gray l 40 h), blue)", "rgba(108,71,222,1)"},
		{"color-mix(in oklch, oklch(from gray l 0.1 h), orange)", "rgba(210,141,43,1)"}, {"color-mix(in hwb longer hue, hwb(from gray h w b), blue)", "rgba(192,192,64,1)"},
	})
}

// checkComputedColors compares colors in a longhand and in two shorthands.
func checkComputedColors(t *testing.T, colors []computedColorCase) {
	t.Helper()
	var cases []computedValueCase
	for _, tc := range colors {
		css := "#t{background-color:" + tc.color + ";border:1px solid " + tc.color + ";outline:1px solid " + tc.color + "}"
		for _, property := range []string{"background-color", "border-top-color", "outline-color"} {
			cases = append(cases, computedValueCase{css, "t " + property, tc.want})
		}
	}
	checkComputedValues(t, cases)
}

// A light-dark() inside a colour is the colour of the element's color-scheme,
// and currentcolor in the color property the inherited color: the initial black
// in the root, rgb(0,100,50) in #t and its ::before.
func TestNestedLightDark(t *testing.T) {
	const open = "#p{color:rgb(0,100,50)} #t{color-scheme:dark;"
	checkComputedValues(t, []computedValueCase{
		{open + `background-color:alpha(from light-dark(red, blue) / .5)}`, "t background-color", "rgba(0,0,255,0.5)"},
		{open + `background-color:alpha(from light-dark(red, currentcolor) / .5)}`, "t background-color", "rgba(0,100,50,0.5)"},
		{open + `background-color:light-dark(red, alpha(from Light-Dark(red, blue) / .5))}`, "t background-color", "rgba(0,0,255,0.5)"},
		{open + `background-color:lime;background-color:rgb(from light-dark(red, blue) r g b)}`, "t background-color", "rgba(0,0,255,1)"},
		{open + `--c:light-dark(red, blue);border:1px solid color-mix(var(--c), lime)}`, "t border-top-color", "rgba(0,170,191,1)"},
		{open + `--c:alpha(from light-dark(red, blue) / .5);background-color:var(--c)}`, "t background-color", "rgba(0,0,255,0.5)"},
		{open + `color:alpha(from light-dark(red, currentcolor) / .5)}`, "t color", "rgba(0,100,50,0.5)"},
		{open + `color:color-mix(light-dark(red, blue), currentcolor)}`, "t color", "rgba(0,89,157,1)"},
		{`#t{background-color:alpha(from light-dark(red, blue) / .5)}`, "t background-color", "rgba(255,0,0,0.5)"},
		{open + `background-color:lime;background-color:alpha(from light-dark(red, foo) / .5)}`, "t background-color", "rgba(0,255,0,1)"},
		{`:root{color:alpha(from currentcolor / .5)}`, "t color", "rgba(0,0,0,0.5)"},
		{`:root{color:color-mix(red, currentcolor)}`, "t color", "rgba(99,0,0,1)"},
		{open + `} #t::before{content:"";color:alpha(from currentcolor / .5)}`, "b color", "rgba(0,100,50,0.5)"},
		{open + `} #t::before{content:"";color:color-mix(light-dark(red, blue), currentcolor)}`, "b color", "rgba(0,89,157,1)"},
	})
}

// finishesWithin runs f and reports whether it ended within limit. Nothing can
// stop f, so a test must not go on after false.
func finishesWithin(limit time.Duration, f func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
		return true
	case <-time.After(limit):
		return false
	}
}

// A nested colour, valid or not, does not take time exponential in its depth.
func TestNestedColorsAreNotExponential(t *testing.T) {
	const depth = 200
	for _, level := range []struct{ open, close string }{
		{"alpha(from ", " / .5)"},
		{"color-mix(", ", red)"},
		{"color-mix(in srgb, ", ", red)"},
		{"rgb(from alpha(from ", " / .5) r g b)"},
		{"color-mix(in srgb, color-mix(", ", foo), red)"},
		{"alpha(from light-dark(red, ", ") / .5)"},
		{"rgb(from light-dark(", ", red) r g b)"},
		{"light-dark(from ", " (r), red)"},
		{"contrast-color(from ", " (r))"},
		{"hsl(from ", " calc(h + 1) s l)"},
		{"color-mix(in srgb, hsl(from ", " calc(h + 1) s l), red)"},
		{"color-mix(in srgb, hsl(from ", " h s l) 200%, red)"},
	} {
		for _, inner := range []string{"blue", "foo"} {
			value := strings.Repeat(level.open, depth) + inner + strings.Repeat(level.close, depth)
			doc, err := html.Parse(`<!DOCTYPE html><style>#t{border:1px solid ` + value + `;--c:` + value + `;outline:1px solid var(--c)}</style><p id=t>`)
			if err != nil {
				t.Fatalf("html.Parse: %v", err)
			}
			if !finishesWithin(20*time.Second, func() {
				ParseColorWithCurrentColor(value, Color{})
				ApplyStylesToDocument(doc, 800, 600)
			}) {
				t.Fatalf("%s…%s…%s, %d deep, takes more than 20s", level.open, inner, level.close, depth)
			}
		}
	}
}

// A function of the wrong type makes a box shorthand invalid, and one of the
// right type is evaluated whatever the case of its name.
func TestBoxShorthandChecksFunctions(t *testing.T) {
	checkComputedValues(t, []computedValueCase{
		{`#t{border:1px solid;border-width:CALC(2px + 3PX) 1px}`, "t border-top-width", "5px"},
		{`#t{border:1px solid lime;border-color:max(2px, 3px) red}`, "t border-left-color", "rgba(0,255,0,1)"},
		{`#t{border:1px solid lime;border-color:MIN(4px, 5px) red}`, "t border-left-color", "rgba(0,255,0,1)"},
		{`#t{border:1px solid;border-width:5px rgb(1 2 3 / 50%)}`, "t border-top-width", "1px"},
		{`#t{border:1px solid;border-style:rgb(1 2 3 / 50%) dotted}`, "t border-top-style", "solid"},
	})
}

// attr() is substituted with its fallback in a longhand, a shorthand and a
// keyframe, and is invalid without a value; a fallback that is not used is
// not looked into. A number is no length.
func TestAttrFallbacks(t *testing.T) {
	checkComputedValues(t, []computedValueCase{
		{`#t{padding:0px attr(data-no px, attr(data-no px, attr(data-l px, 4px))) 1em}`, "t padding-left", "0px"},
		{`@keyframes k{50%{padding:0px attr(data-no px, attr(data-no px, 4px)) 1em}} #t{animation:k 4s -3s linear paused}`, "t padding-left", "0px"},
		{`@keyframes k{50%{padding:0px attr(data-no px, 4px) 1em}} #t{animation:k 4s -3s linear paused}`, "t padding-left", "2px"},
		{`@keyframes k{50%{padding-left:attr(data-no px, attr(data-no px, 4px))}} #t{animation:k 4s -3s linear paused}`, "t padding-left", "0px"},
		{`#t{padding-left:attr(data-no px, attr(data-no px, 4px))}`, "t padding-left", "0px"},
		{`#t{--l3:attr(data-no px, var(--l1));gap:8px attr(data-no px, var(--l3,))}`, "t column-gap", "normal"},
		{`#t{padding-left:attr(data-n px, var(--nope))}`, "t padding-left", "2px"},
		{`#t{text-underline-offset:var(--l2, attr(data-n type(<number>), 2));row-gap:var(--l2, attr(data-n type(<number>), 2))}`, "t text-underline-offset", "auto"},
		{`#t{text-underline-offset:var(--l2, 2);row-gap:var(--l2, 2)}`, "t text-underline-offset", "auto"},
		{`#t{text-underline-offset:attr(data-n type(<number>), 2);row-gap:attr(data-n type(<number>), 2)}`, "t text-underline-offset", "auto"},
		{`#t{text-underline-offset:attr(data-n type(<length>), 2);row-gap:attr(data-no px, 2)}`, "t text-underline-offset", "auto"},
		{`div{border-top-width:var(--l2, attr(data-n type(<number>), 2))}`, "p border-top-width", "3px"},
		{`div{border-top-width:attr(data-n type(<number>), 2)}`, "p border-top-width", "3px"},
		{`#a,#t{ top:attr(data-l px);}`, "a top", "auto"},
		{`#t{margin-left:5px} #t{ margin-left:attr(data-zz px)}`, "t margin-left", "0px"},
	})
}

// What a keyframe interpolates from and to: calc() numbers, inherited values
// and font sizes, the initial value of a property the element does not set, an
// integer property's rounding, the physical longhand of a logical one, and the
// declaration that wins in the cascade.
func TestKeyframeValues(t *testing.T) {
	checkComputedValues(t, []computedValueCase{
		{`@keyframes k{to{margin:0;margin-inline:5px}} #t{animation:k 4s -2s linear paused}`, "t margin-left", "2.5px"},
		{`@keyframes k{to{margin-left:1px;margin-inline-start:5px}} #t{animation:k 4s -2s linear paused}`, "t margin-left", "2.5px"},
		{`@keyframes k{to{margin:var(--z,1px);margin-inline:var(--z,5px)}} #t{animation:k 4s -2s linear paused}`, "t margin-left", "2.5px"},
		{`@keyframes k{from{margin:0;margin-inline-start:5px} to{margin:1px}} #t{animation:k 4s 0s linear paused}`, "t margin-left", "5px"},
		{`#t{margin-inline-start:revert !important} @keyframes k{to{margin-left:3px}} #t{animation:k 4s -2s linear paused}`, "t margin-left", "0px"},
		{`#t{margin-left:unset !important} @keyframes k{to{margin-inline-start:3px}} #t{animation:k 4s -2s linear paused}`, "t margin-left", "0px"},
		{`@keyframes k{to{border:7px solid lime}} #t::before{animation:k 4s -2s linear paused}`, "b border-top-width", "5px"},
		{`#p{--l2:1px} @keyframes k{to{inset:var(--l2) 0 calc(5px + 0)}} #t{animation:k 4s -3s linear paused}`, "t left", "auto"},
		{`@keyframes k{from{padding:13px 2px; padding-block:0px} to{color:red}} #p{animation:k 4s -2s linear paused}`, "p padding-top", "0px"},
		{`@keyframes k{from{padding:var(--l3) 2px; padding-block:0px} to{color:red}} #p{--l3:13px;animation:k 4s -2s linear paused}`, "p padding-top", "0px"},
		{`@keyframes k{from{margin-left:8px; margin-inline:0} to{color:red}} #t{animation:k 4s -2s linear paused}`, "t margin-left", "0px"},
		{`div{all:inherit} @keyframes k{to{border-width:5px 1px 2px}} #t{animation:k 4s -2s linear paused}`, "t border-left-width", "2px"},
		{`div{all:inherit} @keyframes k{to{border-width:var(--l3) 1px 2px}} #t{--l3:5px;animation:k 4s -2s linear paused}`, "t border-left-width", "2px"},
		{`div{all:inherit} @keyframes k{to{border-width:var(--l3, inherit) 1px 2px}} #t{animation:k 4s -2s linear paused}`, "c border-left-width", "3px"},
		{`@keyframes k{from{margin-inline:0} to{margin-left:8px}} #t{animation:k 4s -2s linear paused}`, "t margin-left", "4px"},
		{`@keyframes k{from{margin-inline:4px} to{margin-left:var(--a)}} #t{--a:8px;margin-inline:2px;animation:k 4s -2s linear paused}`, "t margin-left", "6px"},
		{`#g{font-size:10px} #p{padding:1px} @keyframes k{to{padding:2em}} #p{animation:k 4s -2s linear paused}`, "p padding-top", "10.5px"},
		{`#g{font-size:10px;--a:2em} #p{padding:1px} @keyframes k{to{padding:var(--a)}} #p{animation:k 4s -2s linear paused}`, "p padding-top", "10.5px"},
		{`#g{font-size:10px} @keyframes k{to{padding:2em}} #p{animation:k 4s -2s linear paused}`, "p padding-top", "10px"},
		{`#g{font-size:0} #p{padding:1px} @keyframes k{to{padding:2em}} #p{animation:k 4s -2s linear paused}`, "p padding-top", "0.5px"},
		{`#g{color:rgb(0,0,200)} @keyframes k{to{color:rgb(200,0,0)}} #p{animation:k 4s -2s linear paused}`, "p text-decoration-color", "rgba(100,0,100,1)"},
		{`#g{letter-spacing:3px} @keyframes k{to{letter-spacing:5px}} #p{animation:k 4s -1s linear paused}`, "p letter-spacing", "3.5px"},
		{`#g{word-spacing:3px} @keyframes k{to{word-spacing:5px}} #p{animation:k 4s -1s linear paused}`, "p word-spacing", "3.5px"},
		{`#g{text-indent:3px} @keyframes k{to{text-indent:7px}} #p{animation:k 4s -1s linear paused}`, "p text-indent", "4px"},
		{`#g{line-height:3px} @keyframes k{to{line-height:7px}} #p{animation:k 4s -1s linear paused}`, "p line-height", "4px"},
		{`#g{font-size:10px} @keyframes k{to{font-size:20px}} #p{animation:k 4s -1s linear paused}`, "p font-size", "12.5px"},
		{`#g{font-size:10px} @keyframes k{to{font-size:2em}} #p{animation:k 4s -1s linear paused}`, "p font-size", "12.5px"},
		{`#g{font-size:10px} @keyframes k{from{margin-top:1em} to{margin-top:2em}} #p{animation:k 4s -2s linear paused}`, "p margin-top", "15px"},
		{`@keyframes k{to{ flex:calc(1 * 2) 0.5 3px;}} #t{animation:k 4s -2s linear paused}`, "t flex-grow", "1"},
		{`@keyframes k{to{ flex-grow:calc(1 * 2)}} #t{animation:k 4s -2s linear paused}`, "t flex-grow", "1"},
		{`@keyframes k{to{ flex-grow:calc(var(--n) * 2)}} #t{--n:1;animation:k 4s -2s linear paused}`, "t flex-grow", "1"},
		{`@keyframes k{from{order:1;z-index:1}} #t{animation:k 4s -2s linear paused}`, "t z-index", "auto"},
		{`@keyframes k{from{order:-1;z-index:-1} to{z-index:-2;order:-2}} #t{animation:k 4s -2s linear paused}`, "t order", "-1"},
		{`@keyframes k{from{order:1;z-index:1} to{z-index:10;order:10}} #t{animation:k 4s -1s linear paused}`, "t order", "3"},
		{`#t{order:1;transition:order 100s steps(2,start)} #t.on{order:4}`, "t order", "3"},
		{`@keyframes k{from{flex-grow:calc(1 * 2);flex-shrink:calc(4);opacity:calc(.5)}} #t{animation:k 4s -2s linear paused}`, "t flex-grow", "1"},
	})
}

// A custom property that an animation sets is read by the declarations below
// the animation, not by the ones it replaces, and in a cycle is as unset. A
// registered one interpolates; an unregistered one flips at the midpoint, which
// louis14 does for the values here (interpolatesCustomProperty).
func TestKeyframesAndCustomProperties(t *testing.T) {
	const registered = `@property --l1{syntax:"<length>";inherits:true;initial-value:0px} `
	checkComputedValues(t, []computedValueCase{
		{`#t{--l1:3px} #t::before{--l2:var(--l1, unset)} @keyframes k{from,to{--l1:1px}} #t{animation:k 4s -2s linear paused}`, "b --l2", "1px"},
		{registered + `#t{--l1:2px} @keyframes k{from{--l1:10px} to{--l1:revert-layer}} #t{animation:k 4s -1s linear paused}`, "t --l1", "8px"},
		{registered + `#p{--l1:2px} @keyframes k{to{--l1:10px}} #t{animation:k 4s -1s linear paused}`, "t --l1", "4px"},
		{registered + `#t{--l1:var(--no,2px)} @keyframes k{to{--l1:10px}} #t{animation:k 4s -1s linear paused}`, "t --l1", "4px"},
		{registered + `#p{--l2:2px} @keyframes k{from{--l1:var(--l2)} to{--l1:10px}} #t{animation:k 4s -1s linear paused}`, "t --l1", "4px"},
		{registered + `#p{--l1:2px} @keyframes k{from{--l1:var(--no)} to{--l1:10px}} #t{animation:k 4s -1s linear paused}`, "t --l1", "4px"},
		{`#t{--l1:10px} @keyframes k{from{--l1:attr(data-no px,2px)}} #t{animation:k 4s -1s linear paused}`, "t --l1", "2px"},
		{`#t{--l2:attr(data-no px,2px)} @keyframes k{from{--l1:var(--l2)} to{--l1:10px}} #t{animation:k 4s -1s linear paused}`, "t --l1", "2px"},
		{`#t{--l1:attr(data-no px,2px)} @keyframes k{to{--l1:10px}} #t{animation:k 4s -1s linear paused}`, "t --l1", "2px"},
		{`#p{--l1:2px} @keyframes k{from{--l1:var(--l1)} to{--l1:10px}} #t{animation:k 4s -1s linear paused}`, "t --l1", "2px"},
		{`#p{--l1:2px} #t{--l1:10px} @keyframes k{from{--l1:unset}} #t{animation:k 4s -1s linear paused}`, "t --l1", "2px"},
		{`#t{--l2:1px;border-radius:var(--l2)} @keyframes k{from,to{border-top-right-radius:1px;--l2:5px}} #t{animation:k 4s -3s linear paused}`, "t border-top-left-radius", "5px"},
		{`#t{--l2:1px;border-radius:var(--l2)} @keyframes k{from,to{border-top-left-radius:1px;--l2:5px}} #t{animation:k 4s -3s linear paused}`, "t border-top-right-radius", "5px"},
		{`#t{--l1:3px} #t::before{--l2:var(--l1, unset)} @keyframes k{from{--l1:var(--l2)}} #t::before{animation:k 4s -2s linear paused}`, "b --l1", "3px"},
		{`#t{--l1:3px} #t::before{--l2:var(--l1, 7px)} @keyframes k{from{--l1:var(--l2)}} #t::before{animation:k 4s -2s linear paused}`, "b --l1", "3px"},
		{`#t{--l1:3px;animation:k 4s -2s linear paused} #t::before{--l2:var(--l1, unset)} #t::before{animation:inherit} @keyframes k{from{--l1:var(--l2)}}`, "b --l1", "3px"},
		{`#t{left:var(--k1)} @keyframes k{from{left:4px} to{--k1:8px}} #t{animation:k 4s -3s linear paused}`, "t left", "auto"},
		{`#t{overflow:var(--k1)} @keyframes k{from{overflow:auto} to{--k1:hidden}} #t{animation:k 4s -3s linear paused}`, "t overflow-x", "visible"},
		{`#t{margin:var(--k1)} @keyframes k{from{margin-left:4px} to{--k1:8px}} #t{animation:k 4s -3s linear paused}`, "t margin-left", "1px"},
		{`#g{text-underline-offset:1px} #t{--l:2px;text-underline-offset:var(--l)} @keyframes k{to{--l:block 1em}} #t{animation:k 4s -2s linear paused}`, "t text-underline-offset", "1px"},
		{`#g{text-underline-offset:1px} @keyframes k{from,to{text-underline-offset:var(--l)}} #t{--l:block 1em;animation:k 4s -2s linear paused}`, "t text-underline-offset", "1px"},
		{`#g{--l:1px;--k1:block} *{text-underline-offset:var(--l)} @keyframes k{to{--l:var(--k1) 1em}} #t{animation:k 4s -2s linear paused}`, "t text-underline-offset", "1px"},
		{`#p{--l1:P} @keyframes k{to{--l1:var(--l1)}} #t{animation:k 4s -1s linear paused}`, "t --l1", "P"},
		{`#p{--l1:P} @keyframes k{to{--l1:var(--l1)}} #t{animation:k 4s -3s linear paused}`, "t --l1", "P"},
		{`#p{--l1:P} @keyframes k{from,to{--l1:var(--l1)}} #t{animation:k 4s -1s linear paused}`, "t --l1", "P"},
		{`#p{--l1:P} @keyframes k{from{--l1:F} to{--l1:var(--l1)}} #t{animation:k 4s -1s linear paused}`, "t --l1", "F"},
		{`#p{--l1:P} @keyframes k{from{--l1:var(--l1)} to{--l1:F}} #t{animation:k 4s -3s linear paused}`, "t --l1", "F"},
		{`#p{--l1:P} @keyframes k{from,to{--l1:var(--l1,FB)}} #t{animation:k 4s -3s linear paused}`, "t --l1", "P"},
		{`#p{--l1:P} @keyframes k{to{--l1:var(--l2);--l2:var(--l1)}} #t{animation:k 4s -3s linear paused}`, "t --l1", "P"},
		{`#p{--l1:P} #t{--l2:var(--l1)} @keyframes k{to{--l1:var(--l2)}} #t{animation:k 4s -3s linear paused}`, "t --l1", "P"},
		{`#p{--l1:P} #t{--l1:T} @keyframes k{to{--l1:var(--l1)}} #t{animation:k 4s -1s linear paused}`, "t --l1", "T"},
		{`#p{--l1:P} #t{--l1:T} @keyframes k{to{--l1:var(--l1)}} #t{animation:k 4s -3s linear paused}`, "t --l1", "P"},
		{`#p{--l1:P} #t{--l1:T} @keyframes k{from{--l1:F} to{--l1:var(--l1)}} #t{animation:k 4s -3s linear paused}`, "t --l1", "P"},
		{`#p{--l1:P} #t{--l1:T} @keyframes k{from{--l1:var(--l1)} to{--l1:F}} #t{animation:k 4s -3s linear paused}`, "t --l1", "F"},
		{`#p{--l1:P} #t{--l1:T} @keyframes k{to{--l1:var(--l2);--l2:var(--l1)}} #t{animation:k 4s -3s linear paused}`, "t --l1", "P"},
		{`#p{--l1:P} #t{--l1:T} #t{--l2:var(--l1)} @keyframes k{to{--l1:var(--l2)}} #t{animation:k 4s -3s linear paused}`, "t --l1", "P"},
		{`#p{--l1:P} #t{--l1:T} #t{--l2:var(--l1)} @keyframes k{from,to{--l1:var(--l2)}} #t{animation:k 4s -3s linear paused}`, "t --l1", "P"},
	})
}

// A keyframe's logical longhand is on the side that the element's computed
// direction and writing-mode give it, inherited or declared.
func TestLogicalKeyframesInheritDirection(t *testing.T) {
	const animated = `{animation:k 4s -2s linear paused}`
	const start = `@keyframes k{from,to{margin-inline-start:6px}} `
	checkComputedValues(t, []computedValueCase{
		{`#p{direction:rtl} ` + start + `#t` + animated, "t margin-right", "6px"},
		{`#p{direction:rtl} ` + start + `#t` + animated, "t margin-left", "0px"},
		{`#p{direction:rtl} ` + start + `#c` + animated, "c margin-right", "6px"},
		{`#p{writing-mode:vertical-rl} ` + start + `#t` + animated, "t margin-top", "6px"},
		{`#p{direction:rtl} #t{direction:inherit} ` + start + `#t` + animated, "t margin-right", "6px"},
		{`#p{direction:rtl} #t{direction:unset} ` + start + `#t` + animated, "t margin-right", "6px"},
		{`#p{direction:rtl} #t{direction:initial} ` + start + `#t` + animated, "t margin-left", "6px"},
		{`#p{--d:rtl} #t{direction:var(--d)} ` + start + `#t` + animated, "t margin-right", "6px"},
		{`#p{direction:rtl} ` + start + `#t::before` + animated, "b margin-right", "6px"},
		{`#p{direction:rtl;--x:8px 2px} @keyframes k{from,to{margin-inline:var(--x)}} #t` + animated, "t margin-right", "8px"},
		{`#p{direction:rtl;--x:8px 2px} @keyframes k{from,to{margin-inline:var(--x)}} #t` + animated, "t margin-left", "2px"},
		{`#p{direction:rtl} @keyframes k{from,to{border-inline-start-width:6px}} #t` + animated, "t border-right-width", "6px"},
		// Halfway from the underlying value.
		{`#p{direction:rtl} #t{padding-inline-start:4px} @keyframes k{to{padding-inline-start:10px}} #t` + animated, "t padding-right", "7px"},
		{`#p{direction:rtl} #t{padding-inline-start:4px} @keyframes k{to{padding-right:10px}} #t` + animated, "t padding-right", "7px"},
		// Under an important declaration of the same side.
		{`#p{direction:rtl} #t{margin-inline-start:4px !important} @keyframes k{to{margin:0 10px}} #t` + animated, "t margin-right", "4px"},
		{`#p{direction:rtl} #t{margin-inline-start:4px !important} @keyframes k{to{margin:0 10px}} #t` + animated, "t margin-left", "5px"},
	})
}

// A logical longhand and the physical one it maps onto are one property: a
// declaration of either that goes back to a layer or origin below takes what
// the other has there, and one with nothing to go back to is unset.
func TestRollbackAcrossLogicalAndPhysical(t *testing.T) {
	const five = `@layer a{#t{margin-inline-start:5px}} `
	checkComputedValues(t, []computedValueCase{
		{five + `@layer b{#t{margin-left:revert-layer}}`, "t margin-left", "5px"},
		{five + `@layer b{#t{margin-left:var(--no,revert-layer)}}`, "t margin-left", "5px"},
		{five + `@layer b{#t{margin-left:revert-layer!important}} @layer c{#t{margin-inline-start:7px}}`, "t margin-left", "5px"},
		{five + `@layer b{#t{margin-inline-start:9px;margin-left:revert-layer}}`, "t margin-left", "5px"},
		{five + `@layer b{#t{margin-inline-start:9px;margin-left:revert-layer}} @layer c{#t{margin-left:revert-layer}}`, "t margin-left", "5px"},
		{five + `@layer b{#t{margin-inline-start:revert-layer}} @layer c{#t{margin-inline-start:revert-layer}} @layer d{#t{margin-left:revert-layer}}`, "t margin-left", "5px"},
		{five + `@layer b{#t{margin-inline-start:var(--no,revert-layer)}} @layer c{#t{margin-left:revert-layer}}`, "t margin-left", "5px"},
		{five + `@layer b{#t{margin-left:revert-layer}} @layer c{#t{margin-inline-start:8px}}`, "t margin-left", "8px"},
		{five + `@layer b{#t{margin-left:revert}}`, "t margin-left", "0px"},
		{`@layer a{#t{padding-inline:3px}} @layer b{#t{padding:revert-layer}}`, "t padding-right", "3px"},
		{`@layer a{#t{padding-inline-start:5px}} @layer b{#t{padding-inline-start:9px}} @layer c{#t{all:revert-layer;padding-left:revert-layer}}`, "t padding-left", "9px"},
		{`@layer a{#t{min-inline-size:50px}} @layer b{#t{min-width:revert-layer}}`, "t min-width", "50px"},
		{`@layer a{#t::before{margin-inline-start:5px}} @layer b{#t::before{margin-left:revert-layer}}`, "b margin-left", "5px"},
		// The direction and writing-mode are the computed ones.
		{`#t{direction:rtl} @layer a{#t{margin-inline-end:5px}} @layer b{#t{margin-left:revert-layer}}`, "t margin-left", "5px"},
		{`#p{direction:rtl} @layer a{#t{margin-inline-end:5px}} @layer b{#t{margin-left:revert-layer}}`, "t margin-left", "5px"},
		{`#p{direction:rtl} ` + five + `@layer b{#t{margin-left:revert-layer}}`, "t margin-left", "0px"},
		{`#t{--d:rtl;direction:var(--d)} @layer a{#t{margin-inline-end:5px}} @layer b{#t{margin-left:revert-layer}}`, "t margin-left", "5px"},
		{`#p{direction:rtl} @layer a{#t{margin-inline-end:5px}} @layer b{#t{direction:revert;margin-left:revert-layer}}`, "t margin-left", "5px"},
		{`#p{direction:rtl} ` + five + `@layer b{#t{direction:initial;margin-left:revert-layer}}`, "t margin-left", "5px"},
		{`#t{writing-mode:vertical-rl} ` + five + `@layer b{#t{margin-top:revert-layer}}`, "t margin-top", "5px"},
		// What it goes back to is computed.
		{`#t{--x:5px} @layer a{#t{margin-inline-start:var(--x)}} @layer b{#t{margin-left:revert-layer}}`, "t margin-left", "5px"},
		{`#t{--x:5px} @layer a{#t{margin-inline:var(--x) 1px}} @layer b{#t{margin-left:revert-layer}}`, "t margin-left", "5px"},
		{`#t{--x:5px} @layer a{#t{margin-inline:var(--x) 1px}} @layer b{#t{margin-left:var(--no,revert-layer)}}`, "t margin-left", "5px"},
		{`#t{--x:5px;animation:k 4s -2s linear paused} @layer a{#t{margin-inline-start:var(--x)}} @layer b{#t{margin-left:revert-layer}} @keyframes k{from,to{--x:9px}}`, "t margin-left", "9px"},
		{`#t{--x:1px;animation:k 4s -2s linear paused} @layer a{#t{margin-inline:var(--x) 2px}} @layer b{#t{margin-left:var(--no,revert-layer)}} @keyframes k{from,to{--x:9px}}`, "t margin-left", "9px"},
		{`#p{margin-left:4px} @layer a{#t{margin-inline-start:inherit}} @layer b{#t{margin-left:revert-layer}}`, "t margin-left", "4px"},
		{`@layer a{#t{margin-inline-start:unset}} @layer b{#t{margin-left:revert-layer}}`, "t margin-left", "0px"},
		// The logical one goes back.
		{`@layer a{#t{margin-left:3px}} @layer b{#t{margin-left:7px;margin-inline-start:revert-layer}}`, "t margin-left", "3px"},
		{`#t{--x:5px} @layer a{#t{margin:var(--x)}} @layer b{#t{margin-left:7px;margin-inline-start:revert-layer}}`, "t margin-left", "5px"},
		{`#t{margin-left:7px;margin-inline-start:revert-layer}`, "t margin-left", "0px"},
		{`#t{margin-left:7px;margin-inline-start:revert}`, "t margin-left", "0px"},
		// The user agent's padding of a list is logical.
		{`ul{padding-left:revert}`, "u padding-left", "40px"},
		{`ul{padding-left:revert-layer}`, "u padding-left", "40px"},
		{`ul{padding-left:var(--no,revert)}`, "u padding-left", "40px"},
		{`ul{padding-left:unset}`, "u padding-left", "0px"},
		{`ul{padding-left:9px;padding-inline-start:revert}`, "u padding-left", "40px"},
		{`@layer a{ul{padding-inline-start:4px}} @layer b{ul{padding-left:revert}}`, "u padding-left", "40px"},
		{`ul{animation:k 4s -2s linear paused} @keyframes k{from,to{padding-left:revert}}`, "u padding-left", "40px"},
		{`div{direction:rtl} ul{padding-right:revert}`, "u padding-right", "40px"},
		// Of the two in a layer, the later one is gone back to.
		{`@layer a{#t{margin-left:3px;margin-inline-start:5px}} @layer b{#t{margin-left:revert-layer}}`, "t margin-left", "5px"},
		{`@layer a{#t{margin-inline-start:5px;margin-left:3px}} @layer b{#t{margin-inline-start:revert-layer}}`, "t margin-left", "3px"},
	})
}

// An important revert-layer goes back to the layer below its own, not to one
// above it that the value text happens to be the same in.
func TestRevertLayerOfImportantDeclaration(t *testing.T) {
	const layers = `@layer a,b,c; `
	checkComputedValues(t, []computedValueCase{
		{layers + `@layer a{#t{z-index:3}} @layer b{#t{z-index:7} #t{z-index:revert-layer!important}} @layer c{#t{z-index:9}}`, "t z-index", "3"},
		{layers + `@layer a{#t{z-index:var(--y, revert-layer)}} @layer b{#t{z-index:7} #t{z-index:revert-layer!important}} @layer c{#t{z-index:var(--y, revert-layer)}}`, "t z-index", "auto"},
		{layers + `@layer a{#t{border-radius:var(--y, revert-layer)}} @layer b{#t{border-radius:7px} #t{border-radius:revert-layer!important}} @layer c{#t{border-radius:var(--y, revert-layer)}}`, "t border-top-left-radius", "0px"},
	})
}

// A style attribute is applied between the normal and the !important
// declarations of the sheets, and leaves the layers of those as they were.
func TestRevertLayerOfImportantDeclarationBesideStyleAttribute(t *testing.T) {
	const layer = `@layer a{#t{opacity:0.25;--x:2px}} `
	for _, tc := range []struct{ css, attribute, property, want string }{
		{layer + `#t{opacity:revert-layer!important}`, `fill:red`, "opacity", "0.25"},
		{layer + `#t{opacity:var(--y, revert-layer)!important}`, `fill:red`, "opacity", "0.25"},
		{layer + `#t{--x:revert-layer!important}`, `fill:red`, "--x", "2px"},
		{layer + `@layer b{#t{opacity:0.5;opacity:revert-layer!important}}`, `fill:red`, "opacity", "0.25"},
		{layer + `#t{opacity:revert-layer!important}`, `opacity:0.5`, "opacity", "0.25"},
		{layer + `#t{opacity:revert-layer!important}`, `opacity:revert-layer!important`, "opacity", "0.25"},
	} {
		styles := cascadeHTML(t, `<!DOCTYPE html><style>`+tc.css+`</style><svg><rect id="t" style="`+tc.attribute+`"/></svg>`, nil)
		if got := computedValue(styleByID(t, styles, "t"), tc.property); got != tc.want {
			t.Errorf("%s style=%q: %s = %q, want %q", tc.css, tc.attribute, tc.property, got, tc.want)
		}
	}
}

// A presentation attribute is below every layer: a revert-layer that its
// var() yields has nothing to go back to, however many went back to the
// attribute. Values are Chrome 158's, a colour as it was declared.
func TestRevertLayerOfPresentationAttribute(t *testing.T) {
	const (
		attribute = `<rect id="t" fill="var(--x, revert-layer)"/>`
		lime      = `<rect id="t" fill="var(--x, lime)"/>`
		styled    = `<rect id="t" style="--c:var(--n, revert-layer)"/>`
		fill      = `rect{fill:var(--y, revert-layer)} `
		layers    = `@layer a{` + fill + `} @layer b{` + fill + `} `
		fonts     = `@layer a{text{font:var(--y, revert-layer)}} @layer b{text{font:var(--y, revert-layer)}}`
		animated  = `rect{animation:k 4s -2s paused} `
	)
	for _, tc := range []struct{ css, element, property, want string }{
		{``, attribute, "fill", "red"},
		{``, `<rect id="t" fill="var(--x, revert)"/>`, "fill", "red"},
		{fill, attribute, "fill", "red"},
		{fill, lime, "fill", "lime"},
		{layers, attribute, "fill", "red"},
		{layers, lime, "fill", "lime"},
		{layers, `<rect id="t" fill="var(--y, revert-layer)"/>`, "fill", "red"},
		{`rect{fill:revert-layer}`, attribute, "fill", "red"},
		{`@layer a{rect{fill:revert-layer}} ` + fill, attribute, "fill", "red"},
		{`rect{fill:var(--y, revert-layer)!important}`, attribute, "fill", "red"},
		{``, `<rect id="t" fill="var(--x, revert-layer)" style="fill:var(--y, revert-layer)"/>`, "fill", "red"},
		{`rect{fill:var(--y, revert-layer)!important}`, `<rect id="t" fill="var(--x, revert-layer)" style="fill:var(--y, revert-layer)!important"/>`, "fill", "red"},
		{`rect{fill:var(--a, revert-layer);--a:var(--b);--b:var(--a)}`, `<rect id="t" fill="var(--a, revert-layer)"/>`, "fill", "red"},
		{`rect{visibility:var(--y, revert-layer)}`, `<rect id="t" visibility="var(--x, revert-layer)"/>`, "visibility", "hidden"},
		{`rect{direction:var(--y, revert-layer)}`, `<rect id="t" direction="var(--x, revert-layer)"/>`, "direction", "rtl"},
		// `revert` goes below the attributes.
		{`rect{fill:revert}`, lime, "fill", "red"},
		{`rect{fill:var(--y, revert)}`, lime, "fill", "red"},
		{``, `<rect id="t" fill="revert"/>`, "fill", "red"},
		{`rect{fill:var(--y, revert-layer)}`, `<rect id="t" fill="revert"/>`, "fill", "red"},
		{`rect{fill:revert}`, `<rect id="t" fill="initial"/>`, "fill", "red"},
		{`rect{fill:var(--y, revert)}`, `<rect id="t" fill="Revert-Layer"/>`, "fill", "red"},
		// Through a shorthand.
		{`rect{all:var(--y, revert-layer)}`, attribute, "fill", "red"},
		{`rect{all:var(--y, revert-layer)}`, lime, "fill", "lime"},
		{fonts, `<text id="t" font-size="var(--x, revert-layer)"/>`, "font-size", "33px"},
		{fonts, `<text id="t" font-size="var(--x, 12px)"/>`, "font-size", "12px"},
		// Animated, and substituted again for an animated custom property.
		{animated + `@keyframes k{from,to{fill:var(--y, revert-layer)}} ` + fill, attribute, "fill", "red"},
		{animated + `@keyframes k{from,to{fill:var(--y, revert-layer)}}`, lime, "fill", "lime"},
		{animated + `@keyframes k{from,to{fill:var(--y, revert)}}`, lime, "fill", "red"},
		{animated + `@keyframes k{from,to{--z:1px}} ` + fill, attribute, "fill", "red"},
		{animated + `@keyframes k{from,to{--x:blue}} ` + fill, attribute, "fill", "blue"},
		// A custom property.
		{`g{--c:red} @layer a{rect{--c:var(--n, revert-layer)}} @layer b{rect{--c:var(--n, revert-layer)}} rect{fill:var(--c)}`, styled, "fill", "red"},
		{`g{--c:red} @layer a{rect{--c:blue}} @layer b{rect{--c:var(--n, revert-layer)}} rect{fill:var(--c)} @keyframes k{from,to{--c:var(--n, revert-layer)}} ` + animated, styled, "fill", "blue"},
	} {
		doc, err := html.Parse(`<!DOCTYPE html><style>` + tc.css + `</style><svg><g fill="red" visibility="hidden" direction="rtl" font-size="33">` + tc.element + `</g></svg>`)
		if err != nil {
			t.Fatalf("html.Parse: %v", err)
		}
		var styles map[*html.Node]*Style
		if !finishesWithin(10*time.Second, func() { styles = ApplyStylesToDocument(doc, 800, 600) }) {
			t.Fatalf("%s %s: %s never computed", tc.css, tc.element, tc.property)
		}
		if got := computedValue(styleByID(t, styles, "t"), tc.property); got != tc.want {
			t.Errorf("%s %s: %s = %q, want %q", tc.css, tc.element, tc.property, got, tc.want)
		}
	}
}

// A border-radius and its corners win or lose against each other corner by
// corner, however the shorthand is written, inherited, reverted or animated.
func TestBorderRadiusAndItsCorners(t *testing.T) {
	checkComputedValues(t, []computedValueCase{
		{`#t{border-radius:3px solid red}`, "t border-top-left-radius", "0px"},
		{`#t{border-radius:3px / 2px / 1px}`, "t border-top-left-radius", "0px"},
		{`#t{border-radius:calc(0 + 3px)}`, "t border-top-left-radius", "0px"},
		{`#t{--l2:1px;border-radius:var(--l2)} @keyframes k{from{border-top-left-radius:5px}} #t{animation:k 4s -2s linear paused}`, "t border-top-left-radius", "3px"},
		{`#g{--l1:13px} #t{all:inherit} @keyframes k{from{border-top-left-radius:var(--l1)} to{margin:var(--s1)}} #t{animation:k 4s -3s linear paused}`, "t border-top-left-radius", "3.25px"},
		{`#p{--s1:3px solid red} #t{border-radius:var(--s1, 3px)}`, "t border-top-left-radius", "0px"},
		{`@keyframes k{from{border-top-left-radius:2em} to{border-radius:8px}} #t{animation:k 4s -2s linear paused}`, "t border-top-right-radius", "4px"},
		{`@keyframes k{from{border-top-left-radius:3px} to{border-radius:var(--a); border-radius:0}} #p{--a:8px;animation:k 4s -1s linear paused}`, "p border-top-left-radius", "2.25px"},
		{`@keyframes k{from{border-top-left-radius:3px} to{border-radius:8px; border-radius:0}} #p{--a:8px;animation:k 4s -1s linear paused}`, "p border-top-left-radius", "2.25px"},
		{`#t{--l2:2px} div{border-radius:var(--l2)} #c{all:inherit}`, "c border-top-left-radius", "2px"},
		{`#t{border-radius:2px} #c{all:inherit}`, "c border-top-left-radius", "2px"},
		{`#t{border-radius:2px} #c{border-radius:4px 5px;all:inherit}`, "c border-top-left-radius", "2px"},
		{`#t{border-radius:1em; border-bottom-right-radius:4px}`, "t border-top-left-radius", "16px"},
		{`#t{border-radius:5px;border-top-left-radius:2px}`, "t border-top-right-radius", "5px"},
		{`#t{border-top-left-radius:2px !important;} div#t{border-radius:5px}`, "t border-top-right-radius", "5px"},
		{`#t{border-radius:5px;border-top-left-radius:calc(1% - 2px)}`, "t border-top-right-radius", "5px"},
		{`@layer a{#t{border-radius:0;border-top-left-radius:5px}} @layer b{#t{border-top-left-radius:revert-layer}}`, "t border-top-left-radius", "5px"},
		{`@layer a{#t{border-radius:0;border-top-left-radius:5px}} @layer b{#t{border-radius:revert-layer}}`, "t border-top-left-radius", "5px"},
		{`@layer a{#t{border-radius:0;border-top-left-radius:5px}} @layer b{#t{all:revert-layer}}`, "t border-top-left-radius", "5px"},
		{`@layer a{#t{border-radius:0;border-top-left-radius:5px}} @layer b{#t{border-top-left-radius:revert-layer}}`, "t border-top-right-radius", "0px"},
		{`#t{border-radius:1em; border-bottom-right-radius:attr(data-l px, 4px)}`, "t border-top-left-radius", "16px"},
		{`#t{--a:4px;border-radius:1em; border-bottom-right-radius:var(--a)}`, "t border-top-left-radius", "16px"},
		{`#t{border-radius:1em; border-bottom-right-radius:var(--no)}`, "t border-bottom-right-radius", "0px"},
		{`#t{border-radius:2px} #c{border-radius:inherit}`, "c border-top-left-radius", "2px"},
		{`#t{--a:2px;border-radius:var(--a)} #c{border-radius:inherit}`, "c border-top-left-radius", "2px"},
		{`#t{border-radius:2px} #c{border-top-left-radius:inherit}`, "c border-top-left-radius", "2px"},
		{`div{border-radius:3px;} @keyframes k{from{ border-bottom-right-radius:2px}} #t{animation:k 4s -2s linear paused}`, "t border-top-left-radius", "3px"},
		{`div{border-radius:3px;} @keyframes k{from{ border-bottom-right-radius:attr(data-n px, 2px)}} #t{animation:k 4s -2s linear paused}`, "t border-top-left-radius", "3px"},
		{`#p{border-radius:8px;} #p{all:unset}`, "p border-top-left-radius", "0px"},
		{`*{all:inherit;} #p{ border-radius:8px;}`, "t border-top-left-radius", "8px"},
		{`#p{ border-radius:8px;} #p{all:unset !important} #t{border-radius:inherit}`, "p border-top-left-radius", "0px"},
		{`#t{border-radius:5px;border-top-left-radius:2px;border-radius:6px}`, "t border-top-left-radius", "6px"},
		{`#t{border-top-left-radius:2px;border-radius:6px}`, "t border-top-left-radius", "6px"},
		{`#t{border-radius:5px} #t{border-radius:inherit}`, "t border-top-left-radius", "0px"},
		{`#t{border-radius:5px} #t{border-radius:initial}`, "t border-top-left-radius", "0px"},
		{`#p{border-radius:5px} #t{border-radius:inherit;border-top-left-radius:1px}`, "t border-top-right-radius", "5px"},
		{`@layer a{#t{border-radius:5px}} @layer b{#t{border-top-left-radius:1px;}} @layer c{#t{border-radius:revert-layer}}`, "t border-top-right-radius", "5px"},
		{`#t{border-radius:5px} #t{all:unset}`, "t border-top-left-radius", "0px"},
		{`#t{border-radius:5px;border-top-left-radius:var(--no)}`, "t border-top-left-radius", "0px"},
		{`#p{--l:3px} #t{border-radius:5px;border-top-left-radius:var(--l)}`, "t border-top-right-radius", "5px"},
		{`@layer a{#t{border-radius:5px}} @layer b{#t{border-top-left-radius:1px;border-radius:var(--no,revert-layer)}}`, "t border-top-left-radius", "5px"},
		{`#t{border-radius:5px;animation:k 4s -2s linear paused} @keyframes k{to{border-top-left-radius:1px}}`, "t border-top-left-radius", "3px"},
		{`#t{border-radius:5px !important;border-top-left-radius:1px}`, "t border-top-left-radius", "5px"},
	})
}
