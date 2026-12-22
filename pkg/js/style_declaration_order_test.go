package js

import (
	"strconv"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// A set through CSSOM must take effect although a later declaration of the
// block covers the same longhand. Blink stores longhands, so the set reaches
// that longhand itself (MutableCSSPropertyValueSet::SetLonghandProperty,
// core/css/css_property_value_set.cc:588-625 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the block here stores a
// shorthand whole, so the declaration being set moves behind the later one.
// The cssText strings are therefore of the block as louis14 stores it, not of
// Blink's serialization.
func TestStyleSetDeclarationOrder(t *testing.T) {
	const wrapping = "white-space: normal; text-wrap: balance"
	for _, tc := range []struct {
		name string
		// style is the element's style attribute, script what runs on s, its
		// CSSStyleDeclaration, and cssText what that then reads.
		style, script, cssText string
		computed               map[string]string
	}{
		{
			name:     "white-space before text-wrap",
			style:    wrapping,
			script:   `s.whiteSpace = "nowrap"`,
			cssText:  "text-wrap: balance; white-space: nowrap;",
			computed: map[string]string{"white-space": "nowrap", "text-wrap-style": "balance"},
		},
		{
			name:     "setProperty",
			style:    wrapping,
			script:   `s.setProperty("white-space", "nowrap")`,
			cssText:  "text-wrap: balance; white-space: nowrap;",
			computed: map[string]string{"white-space": "nowrap", "text-wrap-style": "balance"},
		},
		{
			name:     "a longhand before a shorthand",
			style:    "margin-left: 1px; margin: 2px",
			script:   `s.marginLeft = "3px"`,
			cssText:  "margin: 2px; margin-left: 3px;",
			computed: map[string]string{"margin-left": "3px", "margin-top": "2px"},
		},
		{
			name:     "a longhand before a wrapping shorthand",
			style:    "text-wrap-mode: nowrap; white-space: pre",
			script:   `s.textWrapMode = "wrap"`,
			cssText:  "white-space: pre; text-wrap-mode: wrap;",
			computed: map[string]string{"text-wrap-mode": "wrap", "white-space-collapse": "preserve"},
		},
		{
			name:     "a shorthand before a longhand",
			style:    "margin: 2px; margin-left: 1px",
			script:   `s.margin = "5px"`,
			cssText:  "margin-left: 1px; margin: 5px;",
			computed: map[string]string{"margin-left": "5px"},
		},
		{
			name:     "both important",
			style:    "white-space: normal !important; text-wrap: balance !important",
			script:   `s.setProperty("white-space", "nowrap", "important")`,
			cssText:  "text-wrap: balance !important; white-space: nowrap !important;",
			computed: map[string]string{"white-space": "nowrap", "text-wrap-style": "balance"},
		},
		{
			name:     "a physical longhand before the logical one",
			style:    "margin-left: 1px; margin-inline-start: 2px",
			script:   `s.marginLeft = "3px"`,
			cssText:  "margin-inline-start: 2px; margin-left: 3px;",
			computed: map[string]string{"margin-left": "3px"},
		},
		{
			name:     "a logical longhand before the physical one",
			style:    "margin-inline-start: 1px; margin-left: 2px",
			script:   `s.marginInlineStart = "3px"`,
			cssText:  "margin-left: 2px; margin-inline-start: 3px;",
			computed: map[string]string{"margin-left": "3px"},
		},
		{
			name:     "a physical shorthand before a logical one",
			style:    "margin: 2px; margin-block: 1px",
			script:   `s.margin = "5px"`,
			cssText:  "margin-block: 1px; margin: 5px;",
			computed: map[string]string{"margin-top": "5px"},
		},
		{
			name:     "a longhand before all",
			style:    "margin-left: 1px; all: unset",
			script:   `s.marginLeft = "3px"`,
			cssText:  "all: unset; margin-left: 3px;",
			computed: map[string]string{"margin-left": "3px"},
		},
		{
			name:     "all before a longhand",
			style:    "all: initial; margin-left: 4px",
			script:   `s.setProperty("all", "unset")`,
			cssText:  "margin-left: 4px; all: unset;",
			computed: map[string]string{"margin-left": ""},
		},
		// Reading the block back and writing it must keep what it computed to.
		{
			name:     "a parsed block with a name declared twice",
			style:    "white-space: normal; text-wrap: balance; white-space: nowrap",
			script:   `s.color = "red"`,
			cssText:  "text-wrap: balance; white-space: nowrap; color: red;",
			computed: map[string]string{"white-space": "nowrap", "text-wrap-style": "balance"},
		},
		{
			name:     "cssText with a name declared twice",
			script:   `s.cssText = "margin-left: 1px; margin: 2px; margin-left: 3px"`,
			cssText:  "margin: 2px; margin-left: 3px;",
			computed: map[string]string{"margin-left": "3px"},
		},

		// Nothing below changes the order.
		{
			name:     "a later declaration of other longhands",
			style:    "white-space: pre; text-wrap-style: balance",
			script:   `s.whiteSpace = "nowrap"`,
			cssText:  "white-space: nowrap; text-wrap-style: balance;",
			computed: map[string]string{"white-space": "nowrap", "text-wrap-style": "balance"},
		},
		{
			name:    "unrelated properties",
			style:   "color: red; margin-left: 1px; width: 2px",
			script:  `s.color = "blue"`,
			cssText: "color: blue; margin-left: 1px; width: 2px;",
		},
		{
			name:    "custom properties differing in case",
			style:   "--a: 1; --A: 2",
			script:  `s.setProperty("--a", "3")`,
			cssText: "--a: 3; --A: 2;",
		},
		{
			name:    "a custom property before all",
			style:   "--a: 1; all: unset",
			script:  `s.setProperty("--a", "3")`,
			cssText: "--a: 3; all: unset;",
		},
		{
			name:    "direction before all",
			style:   "direction: rtl; all: unset",
			script:  `s.direction = "ltr"`,
			cssText: "direction: ltr; all: unset;",
		},
		{
			name:     "an important set over a later normal declaration",
			style:    wrapping,
			script:   `s.setProperty("white-space", "nowrap", "important")`,
			cssText:  "white-space: nowrap !important; text-wrap: balance;",
			computed: map[string]string{"white-space": "nowrap"},
		},
		// Blink replaces the longhand's importance with its value, so the set
		// wins there. A shorthand stored whole keeps its own, and no order
		// of the two declarations gets past it.
		{
			name:     "a later important declaration",
			style:    "white-space: normal; text-wrap: balance !important",
			script:   `s.whiteSpace = "nowrap"`,
			cssText:  "white-space: nowrap; text-wrap: balance !important;",
			computed: map[string]string{"white-space": "normal", "text-wrap-style": "balance"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := parseHTML(t, `<div id="el"></div>`)
			el := doc.Root.ElementByID("el")
			el.Attributes["style"] = tc.style
			doc.Scripts = append(doc.Scripts, `var s = document.getElementById("el").style; `+tc.script+`;
				if (s.cssText !== `+strconv.Quote(tc.cssText)+`) throw new Error("cssText = " + s.cssText);`)
			if err := New().Execute(doc); err != nil {
				t.Error(err)
			}
			styles := css.ApplyStylesToDocument(doc, 800, 600)
			for property, want := range tc.computed {
				if got, _ := styles[el].Get(property); got != want {
					t.Errorf("computed %s = %q, want %q", property, got, want)
				}
			}
		})
	}
}

// The animation channel writes a map of values through set, whose result
// depends on the order of the calls: the block must not depend on the map's.
// Within a keyframe a longhand outlasts a shorthand, a physical property a
// logical one, and a shorthand of fewer longhands one of more
// (PropertyResolver::HasLowerPriority,
// core/animation/string_keyframe.cc:390-409 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Of two shorthands of as many
// longhands, the earlier IDL name outlasts the later (Web Animations 1,
// computing keyframes), which Blink's comparison leaves to the order of a
// hash map. `all` has the most longhands, so anything outlasts it.
func TestMergeInlineStyleKeyframePriority(t *testing.T) {
	for _, tc := range []struct {
		style  string
		values map[string]string
		want   string
	}{
		{"margin: 1px; margin-left: 1px", map[string]string{"margin": "2px", "margin-left": "3px"}, "margin: 2px; margin-left: 3px"},
		{"", map[string]string{"inset": "1px", "bottom": "2px"}, "inset: 1px; bottom: 2px"},
		{"", map[string]string{"margin-left": "1px", "margin-inline-start": "2px"}, "margin-inline-start: 2px; margin-left: 1px"},
		{"", map[string]string{"margin": "1px", "margin-block": "2px"}, "margin-block: 2px; margin: 1px"},
		{"", map[string]string{"border-width": "1px", "border": "solid"}, "border: solid; border-width: 1px"},
		{"", map[string]string{"white-space": "pre", "text-wrap": "balance"}, "white-space: pre; text-wrap: balance"},
		{"", map[string]string{"all": "unset", "align-items": "center"}, "all: unset; align-items: center"},
		{"", map[string]string{"all": "unset", "margin-block": "1px"}, "all: unset; margin-block: 1px"},
	} {
		// Map iteration order differs from run to run.
		for range 20 {
			el := &html.Node{Attributes: map[string]string{"style": tc.style}}
			mergeInlineStyle(el, tc.values)
			if got := el.Attributes["style"]; got != tc.want {
				t.Errorf("merge %v into %q = %q, want %q", tc.values, tc.style, got, tc.want)
				break
			}
		}
	}
}
