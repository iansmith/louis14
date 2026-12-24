package css

import "testing"

// halfWayCSS shows the keyframes k half way through a second.
const halfWayCSS = "animation: k 1s linear paused -0.5s; "

// LOU-449: a length that a CSS animation interpolates is of the font the
// element has in that frame. Blink keeps the units of a keyframe's length and
// resolves them when the cascade applies the value
// (CSSLengthInterpolationType::ApplyStandardPropertyValue,
// core/animation/css_length_interpolation_type.cc:240-262 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), after the interpolations of the
// font's own properties and UpdateFont (StyleCascade::Apply,
// core/css/resolver/style_cascade.cc:297-334 @ the same, :294-331 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
//
// Every value was measured in Chrome 159 (feb46ee8), those in ex and rex with
// another font, as multiples of its x-height: rootface's is 0.45em.
func TestAnimationInCascade(t *testing.T) {
	// The font-size is 30px half way.
	const font = `@keyframes font { from { font-size: 20px; } to { font-size: 40px; } } `
	for _, tc := range []struct {
		name, sheet, property string
		want                  float64
	}{
		{"ex of the element's font", `#t { font-family: rootface; font-size: 20px; }
			@keyframes k { from { width: 10ex; } to { width: 20ex; } }`, "width", 135},
		{"em of the font-size the keyframes animate", `#t { font-size: 10px; }
			@keyframes k { from { width: 1em; font-size: 20px; } to { width: 3em; font-size: 40px; } }`, "width", 60},
		{"em of the font-size another animation animates", font + `#t { animation-name: font, k; }
			@keyframes k { from { letter-spacing: 1em; } to { letter-spacing: 3em; } }`, "letter-spacing", 60},
		{"em in a math function", `@keyframes k { from { width: max(1em, 10px); font-size: 20px; } to { width: calc(3em + 10px); font-size: 40px; } }`, "width", 65},
		{"em in a border width", `#t { border: 1px solid; }
			@keyframes k { from { border-left-width: 1em; font-size: 20px; } to { border-left-width: 3em; font-size: 40px; } }`, "border-left-width", 60},
		{"em line-height", `@keyframes k { from { line-height: 1em; font-size: 20px; } to { line-height: 3em; font-size: 40px; } }`, "line-height", 60},
		{"em of a font-size from an animated custom property", `#t { font-size: var(--size); }
			@keyframes k { from { --size: 40px; width: 1em; } to { --size: 40px; width: 3em; } }`, "width", 80},
		{"ex of the font-family the keyframes animate", `#t { font-size: 20px; }
			@keyframes k { from { font-family: childface; width: 10ex; } to { font-family: rootface; width: 20ex; } }`, "width", 135},
		{"lh of the line-height the keyframes animate", `@keyframes k { from { line-height: 20px; width: 1lh; } to { line-height: 40px; width: 3lh; } }`, "width", 60},
		{"lh of an animated font", font + `#t { line-height: 2; animation-name: font, k; }
			@keyframes k { from { width: 1lh; } to { width: 3lh; } }`, "width", 120},
		{"font-size against !important", `#t { font-size: 10px !important; }
			@keyframes k { from { width: 1em; font-size: 20px; } to { width: 3em; font-size: 40px; } }`, "width", 20},
		// The keyframe left out is the value under the animation: 20px, of
		// the font under it.
		{"neutral keyframe", `#t { font-size: 10px; width: 2em; }
			@keyframes k { to { width: 3em; font-size: 40px; } }`, "width", 47.5},
		{"keyframe that inherits", `body { width: 100px; } @keyframes k { from { width: inherit; font-size: 20px; } to { width: 3em; font-size: 40px; } }`, "width", 95},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newChildDocument(t, "#t { "+halfWayCSS+"} "+tc.sheet)
			wantLength(t, "half way", styleByID(t, f.recalc(), "t"), tc.property, tc.want)
		})
	}
}

// What a keyframe leaves out is the computed value under the animation, also
// an inherited one, and a border width's whole pixels (LOU-1387).
func TestAnimationInCascade_UnderlyingValue(t *testing.T) {
	f := newChildDocument(t, `body { text-indent: 10px; } #t { border: 1.9px solid; `+halfWayCSS+`}
@keyframes k { from { border-left-width: 20.2px; } to { text-indent: 30px; } }`)
	style := styleByID(t, f.recalc(), "t")
	wantLength(t, "half way", style, "text-indent", 20)
	wantLength(t, "half way", style, "border-left-width", 10)
}

// A child inherits the computed length.
func TestAnimationInCascade_Child(t *testing.T) {
	f := newChildDocument(t, `#t { `+halfWayCSS+`} #c { font-size: 10px; }
@keyframes k { from { letter-spacing: 1em; font-size: 20px; } to { letter-spacing: 3em; font-size: 40px; } }`)
	wantLength(t, "half way", styleByID(t, f.recalc(), "c"), "letter-spacing", 60)
}

// The lengths in a transform list are of the same font, and those of the
// keyframe left out are of the font under the animation.
func TestAnimationInCascade_Transform(t *testing.T) {
	for _, tc := range []struct{ name, sheet, want string }{
		{"two keyframes", `@keyframes k {
			from { transform: translateX(1em); font-size: 20px; }
			to { transform: translateX(3em); font-size: 40px; } }`, "translateX(60px)"},
		{"neutral keyframe", `#t { font-size: 10px; transform: translateX(2em); }
			@keyframes k { to { transform: translateX(3em); font-size: 40px; } }`, "translateX(47.5px)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newChildDocument(t, "#t { "+halfWayCSS+"} "+tc.sheet)
			got, _ := styleByID(t, f.recalc(), "t").Get("transform")
			assertTransformsEqual(t, got, tc.want)
		})
	}
}

// The root element's own animation takes root-font units from the root's font
// in that frame.
func TestAnimationInCascade_Root(t *testing.T) {
	for _, tc := range []struct {
		name, sheet string
		want        float64
	}{
		{"rex", `:root { font-family: rootface; font-size: 20px; ` + halfWayCSS + `}
			@keyframes k { from { width: 10rex; } to { width: 20rex; } }`, 135},
		{"rem of an animated font-size", `:root { ` + halfWayCSS + `}
			@keyframes k { from { width: 1rem; font-size: 10px; } to { width: 3rem; font-size: 30px; } }`, 40},
	} {
		wantLength(t, tc.name, styleByTag(t, rootUnitsStyles(t, tc.sheet), "html"), "width", tc.want)
	}
}

// The same holds for the animation of a pseudo-element.
func TestAnimationInCascade_PseudoElement(t *testing.T) {
	f := newChildDocument(t, `#t::before { content: "x"; font-size: 10px; `+halfWayCSS+`}
@keyframes k { from { width: 1em; font-size: 20px; } to { width: 3em; font-size: 40px; } }`)
	wantLength(t, "half way", f.recalcBefore(f.target), "width", 60)
}

// A keyframe's em is of the font-size that a transition has reached.
func TestAnimationInCascade_TransitionedFont(t *testing.T) {
	f := newChildDocument(t, fontTransitionCSS+`#t { `+halfWayCSS+`}
@keyframes k { from { letter-spacing: 1em; } to { letter-spacing: 2em; } }`)
	f.wantLengths(t, lengthAt{"t", "letter-spacing", 15, 22.5})
}

// The animations are those of the finished base style: `inherit` in an
// animation property is the parent's value.
func TestAnimationInCascade_InheritedAnimation(t *testing.T) {
	const keyframes = `#t { ` + halfWayCSS + `} @keyframes k { from { letter-spacing: 1px; } to { letter-spacing: 3px; } } `
	for _, sheet := range []string{
		`#c { letter-spacing: 9px; animation: inherit; }`,
		`#c { animation: k 1s linear paused; animation-delay: inherit; }`,
	} {
		f := newChildDocument(t, keyframes+sheet)
		wantLength(t, sheet, styleByID(t, f.recalc(), "c"), "letter-spacing", 2)
	}
}

// Filter functions, too, take the font of the frame. Measured in Chrome 159
// (feb46ee8).
func TestAnimationInCascade_Filter(t *testing.T) {
	for _, tc := range []struct{ name, sheet, property, want string }{
		{"neutral keyframe", `#t { font-size: 10px; filter: blur(1em); }
			@keyframes k { to { font-size: 30px; filter: blur(2em); } }`, "filter", "blur(25px)"},
		{"drop-shadow", `@keyframes k { from { font-size: 10px; filter: drop-shadow(1em 1em red); } to { font-size: 30px; filter: drop-shadow(2em 2em red); } }`,
			"filter", "drop-shadow(30px 30px 0px rgba(255,0,0,1))"},
		{"none", `@keyframes k { from { font-size: 10px; backdrop-filter: blur(1em); } to { font-size: 30px; backdrop-filter: none; } }`,
			"backdrop-filter", "blur(10px)"},
		{"viewport unit", `@keyframes k { from { filter: blur(1vw); } to { filter: blur(3vw); } }`, "filter", "blur(16px)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newChildDocument(t, "#t { "+halfWayCSS+"} "+tc.sheet)
			wantProperty(t, styleByID(t, f.recalc(), "t"), tc.property, tc.want)
		})
	}
}

// A keyframe left out is the value of the animations before it, or the base
// style's when the property has no interpolation type but the discrete default
// (InvalidatableInterpolation::ApplyStack,
// core/animation/invalidatable_interpolation.cc:332-399 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). `revert-layer` is always the base
// style's. Measured in Chrome 159 (feb46ee8).
func TestAnimationInCascade_StackedAnimations(t *testing.T) {
	for _, tc := range []struct{ property, declared, first, second, want string }{
		{"display", "", "display: flex", "to { display: block }", "flex"},
		{"float", "", "float: left", "to { float: right }", ""},
		{"color", "", "color: rgb(0,0,100)", "to { color: rgb(0,0,200) }", "rgb(0, 0, 130)"},
		{"color", "", "color: blue", "to { color: unset }", "rgb(77, 0, 179)"},
		{"color", "", "color: inherit", "to { color: rgb(0,0,200) }", "rgb(179, 0, 60)"},
		{"line-height", "", "line-height: 30px", "to { line-height: 40px }", "33px"},
		{"width", "", "width: 50px", "to { width: auto }", "50px"},
		{"width", "", "width: 50px", "to { width: 100px }", "65px"},
		{"width", "width: 10px", "width: 50px", "to { width: 100px }", "65px"},
		{"width", "", "width: 50px", "to { width: revert-layer }", "50px"},
		{"width", "width: 10px", "width: 50px", "from, to { width: revert-layer }", "10px"},
		{"width", "", "width: 50px", "from, to { width: revert-layer }", ""},
		{"width", "width: 10px !important", "width: 50px", "to { width: 100px }", "10px"},
		{"width", "font-size: 20px", "width: 5em; font-size: 10px", "to { width: 100px; font-size: 40px }", "96.5px"},
		{"font-size", "font-size: 20px", "font-size: 10px", "to { font-size: 40px }", "19px"},
		{"margin-left", "", "margin: 20px", "to { margin-left: 40px }", "26px"},
		{"border-radius", "", "border-radius: 20px", "to { border-radius: 40px }", "26px"},
		{"border-top-left-radius", "", "border-top-left-radius: 20px", "to { border-radius: 40px }", "26px"},
		{"border-top-right-radius", "", "border-top-left-radius: 20px", "to { border-radius: 40px }", "12px"},
		{"border-top-left-radius", "", "border-radius: 20px", "to { border-top-left-radius: 40px }", "26px"},
		{"border-top-right-radius", "", "border-radius: 20px", "to { border-top-left-radius: 40px }", "20px"},
		{"border-spacing", "", "border-spacing: 20px", "to { border-spacing: 40px }", "26px"},
		{"text-decoration-inset", "text-decoration-inset: 5px", "text-decoration-inset: 10px", "to { text-decoration-inset: 20px }", "13px"},
		{"color", "", "color: currentcolor", "to { color: rgb(0,0,200) }", "rgb(179, 0, 60)"},
		{"width", "width: 10px", "width: auto", "to { width: 20px }", "auto"},
		{"max-width", "max-width: 10px", "max-width: min-content", "to { max-width: 20px }", "min-content"},
		{"grid-template-columns", "grid-template-columns: 10px", "grid-template-columns: auto", "to { grid-template-columns: 20px }", "auto"},
		// A value that is not of the property's own interpolation type.
		{"max-width", "max-width: 10px", "max-width: none", "to { max-width: 20px }", "10px"},
		{"aspect-ratio", "aspect-ratio: 1 / 2", "aspect-ratio: auto", "to { aspect-ratio: 3 / 1 }", "1 / 2"},
		{"font-variation-settings", "font-variation-settings: 'wght' 1", "font-variation-settings: normal", "to { font-variation-settings: 'wght' 9 }", `"wght" 1`},
		{"fill", "fill: rgb(255,0,0)", "fill: none", "to { fill: rgb(0,0,200) }", "rgb(255,0,0)"},
		{"display", "display: flex", "display: inline-table", "to { display: grid }", "flex"},
		{"background-image", "background-image: url(c.png)", "background-image: linear-gradient(red, blue)", "to { background-image: url(b.png) }", "url(c.png)"},
		{"filter", "", "filter: blur(10px)", "to { filter: blur(20px) }", "blur(13px)"},
	} {
		f := newChildDocument(t, `body { color: red; font-size: 10px; } #t { `+tc.declared+`; animation: k 1s linear paused -0.5s, j 1s linear paused -0.3s; }
@keyframes k { from, to { `+tc.first+` } } @keyframes j { `+tc.second+` }`)
		t.Run(tc.second+" over "+tc.first, func(t *testing.T) {
			wantProperty(t, styleByID(t, f.recalc(), "t"), tc.property, tc.want)
		})
	}
}

// The value of the animations before it is the base style's when the last of
// them goes back to that.
func TestAnimationInCascade_StackedOverRevertLayer(t *testing.T) {
	f := newChildDocument(t, `#t, #c { animation: k 1s linear paused, r 1s linear paused, j 1s linear paused -0.3s; } #c { margin-left: 10px; width: 10px; }
@keyframes k { from, to { margin-left: 50px; width: 50px; } } @keyframes r { from, to { margin-left: revert-layer; width: revert-layer; } } @keyframes j { to { margin-left: 100px; width: 100px; } }`)
	styles := f.recalc()
	wantLength(t, "undeclared", styleByID(t, styles, "t"), "margin-left", 30)
	if got, ok := styleByID(t, styles, "t").Get("width"); ok {
		t.Errorf("undeclared: width = %q, want none", got)
	}
	wantLength(t, "declared", styleByID(t, styles, "c"), "margin-left", 37)
	wantLength(t, "declared", styleByID(t, styles, "c"), "width", 37)
}

// The number that the next animation continues from is not rounded, and an
// animation with no effect of its own up to the midpoint leaves the value that
// one with a neutral keyframe gave. Measured in Chrome 159 (feb46ee8).
func TestAnimationInCascade_StackedValue(t *testing.T) {
	f := newChildDocument(t, `#t { z-index: 0; max-width: 10px; animation: k 1s linear paused -0.5s, j 1s linear paused -0.4s; }
@keyframes k { from { z-index: 0; } to { z-index: 1; max-width: none; } } @keyframes j { to { z-index: 0; max-width: 20px; } }`)
	styles := f.recalc()
	wantProperty(t, styleByID(t, styles, "t"), "z-index", "0")
	wantProperty(t, styleByID(t, styles, "t"), "max-width", "none")
}

// An element that its animation hides through a custom property is not
// displayed: shown again, it starts no transition, and while it is hidden none
// starts either. Measured in Chrome 159 (feb46ee8).
func TestAnimationInCascade_DisplayFromCustomProperty(t *testing.T) {
	f := newChildDocument(t, `
#t { display: var(--d); --d: block; width: 10px; transition: width 1s linear; }
#t:not(.on) { `+halfWayCSS+`}
#t.on, #t.wide { width: 20px; }
@keyframes k { from, to { --d: none; } }`)
	for _, class := range []string{"", "wide", "", "on"} {
		style := f.restyle(class)
		if hidden := class != "on"; f.target.HasDisplayedStyle == hidden {
			t.Errorf("class %q: HasDisplayedStyle = %t", class, hidden)
		}
		if running(f.target, "width") != nil {
			t.Errorf("class %q: a transition of width runs", class)
		}
		if class == "on" {
			wantLength(t, "shown", style, "width", 20)
		}
	}
}
