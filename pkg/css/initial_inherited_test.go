package css

import (
	"fmt"
	"maps"
	"slices"
	"testing"
)

// inheritedNonInitialValues gives each inherited property a value other
// than its initial one, for a parent to hold.
var inheritedNonInitialValues = map[string]string{
	"accent-color":                "red",
	"border-collapse":             "collapse",
	"border-spacing":              "5px",
	"caret-animation":             "manual",
	"caret-color":                 "red",
	"caret-shape":                 "bar",
	"color":                       "red",
	"color-interpolation-filters": "srgb",
	"cursor":                      "pointer",
	"direction":                   "rtl",
	"empty-cells":                 "hide",
	"font-size":                   "40px",
	"font-synthesis-position":     "none",
	"font-synthesis-small-caps":   "none",
	"font-synthesis-style":        "none",
	"font-synthesis-weight":       "none",
	"hyphens":                     "auto",
	"image-orientation":           "none",
	"letter-spacing":              "3px",
	"line-break":                  "strict",
	"list-style-type":             "square",
	"orphans":                     "5",
	"overflow-wrap":               "anywhere",
	"quotes":                      "none",
	"ruby-overhang":               "none",
	"ruby-position":               "under",
	"tab-size":                    "4",
	"text-combine-upright":        "all",
	"text-decoration-skip-ink":    "none",
	"text-decoration-skip-spaces": "all",
	"text-emphasis-color":         "red",
	"text-emphasis-position":      "under",
	"text-emphasis-style":         "dot",
	"text-indent":                 "10px",
	"text-orientation":            "upright",
	"text-shadow":                 "1px 1px red",
	"text-transform":              "uppercase",
	"visibility":                  "hidden",
	"white-space-collapse":        "preserve",
	"widows":                      "5",
	"word-break":                  "break-all",
	"word-spacing":                "3px",
	"writing-mode":                "vertical-rl",
	"-webkit-text-security":       "disc",

	"-webkit-locale":          "'en'",
	"font-language-override":  "'TRK'",
	"font-variation-settings": "'wght' 400",
	"hyphenate-character":     "'='",
	"hyphenate-limit-chars":   "6",
	"text-autospace":          "normal",
	"text-fit":                "grow",
	"text-justify":            "inter-word",
	"text-spacing-trim":       "trim-start",
	"-webkit-text-fill-color": "red",
	"caption-side":            "bottom",
	"color-scheme":            "dark",
	"fill":                    "red",
	"fill-opacity":            "0.5",
	"fill-rule":               "evenodd",
	"font-family":             "serif",
	"font-feature-settings":   "'liga' 0",
	"font-kerning":            "none",
	"font-optical-sizing":     "none",
	"font-size-adjust":        "0.5",
	"font-stretch":            "condensed",
	"font-style":              "italic",
	"font-variant-alternates": "historical-forms",
	"font-variant-caps":       "small-caps",
	"font-variant-east-asian": "jis78",
	"font-variant-emoji":      "emoji",
	"font-variant-ligatures":  "none",
	"font-variant-numeric":    "tabular-nums",
	"font-variant-position":   "sub",
	"font-weight":             "bold",
	"image-rendering":         "pixelated",
	"line-height":             "3",
	"list-style-image":        "url(a.png)",
	"list-style-position":     "inside",
	"ruby-align":              "center",
	"scrollbar-color":         "red blue",
	"shape-rendering":         "crispedges",
	"stroke":                  "red",
	"stroke-dasharray":        "5",
	"stroke-dashoffset":       "5",
	"stroke-linecap":          "round",
	"stroke-linejoin":         "round",
	"stroke-miterlimit":       "2",
	"stroke-opacity":          "0.5",
	"stroke-width":            "3px",
	"text-align":              "end",
	"text-align-last":         "end",
	"text-anchor":             "middle",
	"text-underline-offset":   "2px",
	"text-underline-position": "under",
	"text-wrap-mode":          "nowrap",
	"text-wrap-style":         "balance",
	"word-wrap":               "break-word",
}

// `initial` on an inherited property gives the element the property's
// initial value, not the parent's: StyleBuilder::ApplyProperty applies a
// CSSInitialValue with ApplyInitial and only a CSSInheritedValue with
// ApplyInherit (core/css/resolver/style_builder.cc:104-130 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The same holds when a var()
// yields the keyword, which StyleCascade::Resolve substitutes before it asks
// for the keyword (core/css/resolver/style_cascade.cc:1174-1207 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The value wanted is the one
// nonDefaultInitialValues stores for the property, which this test does not
// check against the specification.
func TestInitialOnAnInheritedPropertyDoesNotInherit(t *testing.T) {
	for _, declared := range []string{"initial", "var(--u, initial)"} {
		for _, prop := range slices.Sorted(maps.Keys(inheritableProperties)) {
			t.Run(prop+": "+declared, func(t *testing.T) {
				parentValue, ok := inheritedNonInitialValues[prop]
				if !ok {
					t.Fatalf("inheritedNonInitialValues has no value for the inherited property %s", prop)
				}
				styles := cascadeHTML(t, fmt.Sprintf(
					`<div id="parent" style="%s: %s"><p id="child" style="%s: %s">a</p><p id="plain">b</p></div>`,
					prop, parentValue, prop, declared), nil)
				value := func(id string) (string, bool) {
					return styleByID(t, styles, id).Get(prop)
				}
				parent, _ := value("parent")
				if inherited, _ := value("plain"); inherited == "" || inherited != parent {
					t.Fatalf("an undeclared %s = %q beside the parent's %q: the property is not inherited as declared", prop, inherited, parent)
				}
				// font-family's initial value is the empty one, so the
				// value has to be set too.
				want, stored := nonDefaultInitialValues[prop]
				if prop == "font-size" {
					want = "16px" // medium, computed (convertFontSize)
				}
				if got, set := value("child"); got != want || !set || !stored {
					t.Errorf("%s: %s under a parent with %s computes to %q (set: %t), want the initial value %q (stored: %t)", prop, declared, parentValue, got, set, want, stored)
				}
			})
		}
	}
}

// A var() yields a CSS-wide keyword only when the whole substituted text is
// one, in any case; a custom property of an ancestor holds its computed
// value, never a keyword.
func TestVarYieldsACSSWideKeyword(t *testing.T) {
	const css = `#p{text-anchor:end; --fg:middle; --inherited:var(--u, Unset)}
		#t{text-anchor:middle; --own:var(--inherited); --cycle:var(--cycle) start}
		#t#t{text-anchor:%s}`
	initial := nonDefaultInitialValues["text-anchor"]
	var cases []cascadeCase
	for value, want := range map[string]string{
		"var(--fg)":                   "middle",
		"var(--cycle)":                "end",
		"var(--u, initial)":           initial,
		"var(--u, Initial)":           initial,
		"var(--u, Revert-Layer)":      "end",
		"var(--u, var(--v, INHERIT))": "end",
		"var(--u, inherit) middle":    "end",
		"var(--inherited)":            "end",
		"var(--inherited, middle)":    "middle",
		"var(--own, initial)":         initial,
		"var(--fg) var(--own)":        "end",
	} {
		cases = append(cases, cascadeCase{value, fmt.Sprintf(css, value), "text-anchor", want})
	}
	checkCascadeCases(t, cases)
}

// A custom property whose var() yields `inherit` takes the parent's value,
// and none when the parent has none: it is not left as its var() for a
// descendant to substitute into a keyword of its own
// (StyleCascade::Resolve on the custom property,
// core/css/resolver/style_cascade.cc:1174-1207 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A var() of it is then invalid
// at computed-value time, in a longhand and in a shorthand alike.
func TestCustomPropertyVarOfInheritIsResolvedWhereDeclared(t *testing.T) {
	for _, declaration := range []string{"border-top-style: var(--x)", "border-style: var(--x)"} {
		styles := cascadeHTML(t, `<div id="outer" style="--x: dotted"><div id="parent" style="border-top-style: solid; --x: var(--u, inherit)">
			<p id="child" style="`+declaration+`">a</p></div></div>
			<div id="none" style="border-top-style: solid; --x: var(--u, inherit)"><p id="invalid" style="`+declaration+`">a</p></div>`, nil)
		if got, _ := styleByID(t, styles, "parent").Get("--x"); got != "dotted" {
			t.Errorf("--x: var(--u, inherit) under a parent with --x: dotted = %q, want dotted", got)
		}
		if got, _ := styleByID(t, styles, "child").Get("border-top-style"); got != "dotted" {
			t.Errorf("%s with the inherited --x: dotted = %q, want dotted", declaration, got)
		}
		if got, set := styleByID(t, styles, "none").Get("--x"); set {
			t.Errorf("--x: var(--u, inherit) with no --x to inherit = %q, want it unset", got)
		}
		if got, _ := styleByID(t, styles, "invalid").Get("border-top-style"); got == "solid" {
			t.Errorf("%s of a --x with no value = %q, the parent's border style", declaration, got)
		}
	}
}

// The `inherit` a custom property is left with for its own keyword is not a
// value a var() of that property yields: the var() reads the property's
// inherited value, whatever keyword its own fallback names
// (StyleCascade::ResolveVarInto applying the custom property first,
// core/css/resolver/style_cascade.cc:1786-1800 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestVarOfACustomPropertyWithAKeywordReadsItsInheritedValue(t *testing.T) {
	for _, own := range []string{
		"--y: unset; --x: var(--y, initial)",
		"--y: inherit; --x: var(--y, unset)",
		"--y: var(--u, inherit); --x: var(--y, initial)",
		"--y: var(--u, inherit); --z: var(--y); --x: var(--z, initial)",
	} {
		styles := cascadeHTML(t, `<div style="--y: green; --x: red; color: blue; border-top-color: red">
			<p id="custom" style="`+own+`">a</p>
			<p id="color" style="`+own+`; color: var(--x, initial)">a</p>
			<p id="border" style="`+own+`; border-top-color: var(--x, inherit)">a</p></div>`, nil)
		for id, prop := range map[string]string{"custom": "--x", "color": "color", "border": "border-top-color"} {
			if got, _ := styleByID(t, styles, id).Get(prop); got != "green" {
				t.Errorf("%s: %s = %q, want green, the inherited --y", own, prop, got)
			}
		}
	}
}

// A custom property is computed where it is declared, so an inherited
// `--x: var(--y, initial)` holds the parent's circle whatever --y is on the
// element. circle is a list-style-type; it is no text-anchor, which is left
// inherited (StyleCascade::ResolveCustomProperty and Resolve,
// core/css/resolver/style_cascade.cc:1349 and :372-374 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestInheritedCustomPropertyIsNotSubstitutedAgain(t *testing.T) {
	styles := cascadeHTML(t, `<ul style="--y: circle; --x: var(--y, initial); list-style-type: square; text-anchor: end">
		<li id="item" style="--y: initial; list-style-type: var(--x); text-anchor: var(--x)">a</li></ul>`, nil)
	item := styleByID(t, styles, "item")
	for prop, want := range map[string]string{"list-style-type": "circle", "text-anchor": "end"} {
		if got, _ := item.Get(prop); got != want {
			t.Errorf("%s: var(--x) of an inherited --x: var(--y, initial) = %q, want %q", prop, got, want)
		}
	}
}
