package css

import (
	"testing"

	"louis14/pkg/html"
)

// TestCSSWideKeywordASCIICaseInsensitive: CSS-wide keywords match ASCII
// case-insensitively (CSS Syntax 3 §4.3, identifiers; Blink's
// css_parsing_utils::IsCSSWideKeyword @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). "İnitial" (U+0130) is not
// `initial`: substituted into color it is invalid at computed-value time,
// so color is unset and inherits the parent's green (WPT
// css-variables/variable-declaration-60). Only CSS whitespace trims, so a
// no-break space is part of the token.
func TestCSSWideKeywordASCIICaseInsensitive(t *testing.T) {
	for _, v := range []string{"İnitial", "ınitial", "İNHERIT", "unſet", "\u00a0initial"} {
		if _, wide := cssWideKeyword(v); wide {
			t.Errorf("cssWideKeyword(%q) = wide, want not a CSS-wide keyword", v)
		}
	}
	for _, v := range []string{"INITIAL", " Inherit ", "Revert-Layer"} {
		if _, wide := cssWideKeyword(v); !wide {
			t.Errorf("cssWideKeyword(%q) = not wide, want a CSS-wide keyword", v)
		}
	}
	doc, _ := html.Parse(`<style>.p { color: green } .c { --c: İnitial; color: var(--c) }</style><div class="p"><div class="c"></div></div>`)
	for node, style := range ApplyStylesToDocument(doc, 800, 600) {
		if cls, _ := node.GetAttribute("class"); node.Type == html.ElementNode && cls == "c" {
			if got, _ := style.Get("color"); got != "green" {
				t.Errorf(`--c: İnitial; color: var(--c): color = %q, want "green" (invalid at computed-value time, inherited)`, got)
			}
			return
		}
	}
	t.Fatal(".c not found")
}

// The cascade resolves a CSS-wide keyword of any ASCII case, in a
// declaration and in a presentation attribute, which the CSS parser parses
// too (css_parsing_utils::IsCSSWideKeyword, core/css/properties/
// css_parsing_utils.cc:4396-4415; Element::
// AddPropertyToPresentationAttributeStyle, core/dom/element.cc:12528-12538
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCSSWideKeywordCaseInCascade(t *testing.T) {
	stylesheet, err := ParseStylesheet(`div { direction: rtl } div::before { content: "x"; direction: INHERIT }`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*Stylesheet{stylesheet}
	host := &html.Node{Type: html.ElementNode, TagName: "div"}
	before := ComputePseudoElementStyle(host, "before", stylesheets, 800, 600, ComputeStyle(host, stylesheets, 800, 600, nil))
	if got, _ := before.Get("direction"); got != "rtl" {
		t.Errorf("::before { direction: INHERIT } computes to %q, want the originating element's rtl", got)
	}

	styles := cascadeHTML(t, `<svg><g text-anchor="end" font-style="italic" fill="green" color="red" direction="rtl">
<text id="attribute" text-anchor="INHERIT" font-style="Inherit" fill="INHERIT" color="INHERIT" direction="INHERIT"/>
<text id="declared" style="text-anchor: INHERIT; font-style: Inherit; fill: INHERIT; color: INHERIT; direction: INHERIT"/>
<text id="initial" text-anchor="INITIAL" font-style="Initial"/>
<text id="unset" text-anchor="UNSET" font-style="Unset" direction="UNSET"/>
</g></svg>`, nil)
	inherited := map[string]string{"text-anchor": "end", "font-style": "italic", "fill": "green", "color": "red", "direction": "rtl"}
	for id, want := range map[string]map[string]string{
		"attribute": inherited,
		"declared":  inherited,
		"initial":   {"text-anchor": "start", "font-style": "normal"},
		"unset":     {"text-anchor": "end", "font-style": "italic", "direction": "rtl"},
	} {
		style := styleByID(t, styles, id)
		for property, w := range want {
			if got, _ := style.Get(property); got != w {
				t.Errorf("#%s: %s = %q, want %q", id, property, got, w)
			}
		}
	}
}
