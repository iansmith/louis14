package css

// Tests for LOU-344: cascade resolution for the ::selection highlight
// pseudo-element. Mirrors the existing ::marker pattern in
// marker_properties_test.go and cascade.go's ComputePseudoElementStyle.
//
// Allowed-property list verified fresh (2026-06-30) against Blink
// css_properties.json5 `valid_for_highlight: true` flags, fetched at
// chromium/chromium GitHub mirror commit
// 15bace522cdc76c59f8dec8cea1aeb6fe25a8e36 (blob
// 8525eaca74436165e8403db0557ba6d8a2ec35f for css_properties.json5):
// color, background-color, fill, stroke, stroke-width,
// text-decoration-color/-line/-skip-ink/-skip-spaces/-style/-thickness,
// text-underline-offset, text-shadow, text-emphasis-color (plus the
// UA-internal -internal-visited-* counterparts, not author-facing). Notably
// NOT in the verified set despite being in LOU-344's conservative fallback
// list: caret-color, fill-opacity, stroke-opacity, -webkit-text-stroke-color,
// -webkit-text-stroke-width — none carry valid_for_highlight in current
// Blink, so they are excluded here.

import (
	"fmt"
	"louis14/pkg/html"
	"testing"
)

// TestSelectionAllowedProperty asserts the highlight-allowed property set
// matches the verified Blink valid_for_highlight flags (see file doc
// comment for the SHA). One representative case per property plus a
// disallowed control (display, explicitly excluded per CSS Pseudo-4
// §highlight-styling — ::selection cannot change box generation).
func TestSelectionAllowedProperty(t *testing.T) {
	cases := []struct {
		prop   string
		wantOK bool
	}{
		{"color", true},
		{"background-color", true},
		{"fill", true},
		{"stroke", true},
		{"stroke-width", true},
		{"text-decoration-color", true},
		{"text-decoration-line", true},
		{"text-decoration-skip-ink", true},
		{"text-decoration-skip-spaces", true},
		{"text-decoration-style", true},
		{"text-decoration-thickness", true},
		{"text-underline-offset", true},
		{"text-shadow", true},
		{"text-emphasis-color", true},
		// Disallowed: not in Blink's valid_for_highlight set.
		{"display", false},
		{"caret-color", false},
		{"fill-opacity", false},
		{"stroke-opacity", false},
		{"-webkit-text-stroke-color", false},
		{"-webkit-text-stroke-width", false},
		{"position", false},
		{"font-size", false},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.prop, func(t *testing.T) {
			got := selectionAllowedProperty(tc.prop)
			if got != tc.wantOK {
				t.Errorf("selectionAllowedProperty(%q) = %v, want %v", tc.prop, got, tc.wantOK)
			}
		})
	}
}

// TestSelectionPseudoStyle_AppliesAllowedAndIgnoresDisallowed mirrors
// active-selection-011.html's pattern: div::selection { color: green }
// should be picked up, and a disallowed property in the same rule must be
// silently ignored rather than applied.
func TestSelectionPseudoStyle_AppliesAllowedAndIgnoresDisallowed(t *testing.T) {
	stylesheet, err := ParseStylesheet(`
		div { color: red; }
		div::selection { color: green; display: block; }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*Stylesheet{stylesheet}

	node := &html.Node{Type: html.ElementNode, TagName: "div"}
	originatingStyle := ComputeStyle(node, stylesheets, 800, 600, nil)

	selStyle := ComputePseudoElementStyle(node, "selection", stylesheets, 800, 600, originatingStyle)

	if color, ok := selStyle.Get("color"); !ok || color != "green" {
		t.Errorf("::selection color = %q, %v; want \"green\", true", color, ok)
	}
	if display, ok := selStyle.Get("display"); ok && display == "block" {
		t.Errorf("::selection display = %q; disallowed property should have been ignored", display)
	}
}

// TestSelectionPseudoStyle_DoesNotInheritOriginatingColor verifies
// ::selection cascades against its own UA baseline rather than inheriting
// the originating element's computed color/background-color — mirrors how
// ::marker/::first-line don't inherit color from the originating element's
// *used* color either, only via normal inheritance (ApplyInheritedFrom in
// ComputePseudoElementStyle). The originating div sets color:transparent;
// ::selection (no author rule) must NOT pick up "transparent" as its
// color — that would defeat the highlight entirely, contradicting CSS
// Pseudo-4 §highlight-styling's "cascade against the UA default" model
// (see HighlightStyleUtils::DefaultForegroundColor /
// UseDefaultHighlightColors in Blink's
// third_party/blink/renderer/core/highlight/highlight_style_utils.cc,
// fetched at the SHA in this file's doc comment).
func TestSelectionPseudoStyle_DoesNotInheritOriginatingColor(t *testing.T) {
	stylesheet, err := ParseStylesheet(`div { color: transparent; }`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*Stylesheet{stylesheet}

	node := &html.Node{Type: html.ElementNode, TagName: "div"}
	originatingStyle := ComputeStyle(node, stylesheets, 800, 600, nil)

	selStyle := ComputePseudoElementStyle(node, "selection", stylesheets, 800, 600, originatingStyle)

	if color, ok := selStyle.Get("color"); ok && color == "transparent" {
		t.Errorf("::selection color = %q; should not inherit originating element's color, want a UA default", color)
	}
}

// A highlight pseudo's style is seeded from its highlight parent's style,
// never from the originating element's (StyleResolver::InitStyle,
// core/css/resolver/style_resolver.cc:1527-1540 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the originating element's
// inherited text-shadow is not the highlight's: the highlight has a
// text-shadow only where a highlight rule in its chain sets one. The
// originating shadow is painted once, as the originating shadow, below the
// highlight's background.
func TestHighlightPseudoStyle_DoesNotInheritOriginatingTextShadow(t *testing.T) {
	stylesheet, err := ParseStylesheet(`
		div { text-shadow: 5px 0 blue; }
		div::selection { background-color: yellow; }
		div::target-text { all: unset; }
		div::highlight(inherit) { text-shadow: inherit; }
		div::highlight(revert) { text-shadow: revert; }
		div::highlight(bare) { text-shadow: revert-layer; }
		div::highlight(var) { text-shadow: var(--unset, inherit); }
		div::highlight(invalid) { text-shadow: var(--unset); }
		div::highlight(own) { text-shadow: 1px 0 lime; }
		div::highlight(off) { text-shadow: none; }
		@layer below { div::highlight(layered) { text-shadow: 2px 0 red; } }
		@layer above { div::highlight(layered) { text-shadow: revert-layer; } }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*Stylesheet{stylesheet}
	node := &html.Node{Type: html.ElementNode, TagName: "div"}
	originatingStyle := ComputeStyle(node, stylesheets, 800, 600, nil)

	for pseudo, want := range map[string]string{
		"selection":          "",
		"target-text":        "",
		"highlight(none)":    "",
		"highlight(inherit)": "",
		"highlight(revert)":  "",
		"highlight(bare)":    "",
		"highlight(var)":     "",
		"highlight(invalid)": "",
		"highlight(own)":     "1px 0 lime",
		"highlight(off)":     "none",
		"highlight(layered)": "2px 0 red",
	} {
		style := ComputePseudoElementStyle(node, pseudo, stylesheets, 800, 600, originatingStyle)
		if shadow, _ := style.Get("text-shadow"); shadow != want {
			t.Errorf("::%s text-shadow = %q, want %q: the originating element's is not the highlight's", pseudo, shadow, want)
		}
	}
}

// TestSelectionPseudoStyle_ResolvesLightDark closes LOU-356
// (highlight-styling-004.html): `light-dark()` must be resolved for
// highlight-pseudo properties using the ORIGINATING element's own used
// color-scheme, mirroring the normal cascade's resolveInheritValues (which
// ComputePseudoElementStyle does not go through — it has its own separate
// inheritance pass). Before this fix, `color-scheme` was not in
// ComputePseudoElementStyle's inheritable-properties list at all, so
// UsedColorSchemeDark() always read false regardless of the originating
// element's own color-scheme, and no code path called resolveLightDark for
// pseudo-element styles — a `color: light-dark(a, b)` value stayed the
// literal unresolved string.
func TestSelectionPseudoStyle_ResolvesLightDark(t *testing.T) {
	stylesheet, err := ParseStylesheet(`
		p::selection { color: light-dark(green, blue); }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*Stylesheet{stylesheet}

	lightNode := &html.Node{Type: html.ElementNode, TagName: "p"}
	lightNode.Attributes = map[string]string{"style": "color-scheme: light"}
	lightOriginating := ComputeStyle(lightNode, stylesheets, 800, 600, nil)
	lightSel := ComputePseudoElementStyle(lightNode, "selection", stylesheets, 800, 600, lightOriginating)
	if color, ok := lightSel.Get("color"); !ok || color != "green" {
		t.Errorf("::selection color under color-scheme:light = %q, %v; want \"green\", true", color, ok)
	}

	darkNode := &html.Node{Type: html.ElementNode, TagName: "p"}
	darkNode.Attributes = map[string]string{"style": "color-scheme: dark"}
	darkOriginating := ComputeStyle(darkNode, stylesheets, 800, 600, nil)
	darkSel := ComputePseudoElementStyle(darkNode, "selection", stylesheets, 800, 600, darkOriginating)
	if color, ok := darkSel.Get("color"); !ok || color != "blue" {
		t.Errorf("::selection color under color-scheme:dark = %q, %v; want \"blue\", true", color, ok)
	}
}

// TestResolveLightDarkValues_ColorResolvedBeforeDependents mirrors a
// CodeRabbit finding on LOU-356 PR #153: resolveLightDarkValues used to
// iterate style.Properties (a Go map, undefined order) in a single pass, so
// a property whose light-dark()-selected operand is itself `currentColor`
// (e.g. `background-color: light-dark(white, currentColor)`) could read
// `color`'s STILL-unresolved "light-dark(...)" string when map iteration
// happened to visit it before `color`. Fixed by resolving `color` in its own
// pass first. Runs the resolution repeatedly (map iteration order varies
// per Go runtime execution) rather than trusting a single pass to catch a
// map-order-dependent regression.
func TestResolveLightDarkValues_ColorResolvedBeforeDependents(t *testing.T) {
	for i := 0; i < 20; i++ {
		style := NewStyle()
		style.Set("color-scheme", "dark")
		style.Set("color", "light-dark(green, blue)")
		style.Set("background-color", "light-dark(white, currentColor)")
		// Filler properties widen the map so iteration order actually varies
		// across runs instead of Go's small-map fast path masking it.
		for j := 0; j < 10; j++ {
			style.Set(fmt.Sprintf("--filler-%d", j), "1")
		}

		resolveLightDarkValues(style, nil)

		if color, ok := style.Get("color"); !ok || color != "blue" {
			t.Fatalf("run %d: color = %q, %v; want \"blue\", true", i, color, ok)
		}
		wantBG := formatColorAsRGBA(Color{R: 0, G: 0, B: 255, A: 1})
		if bg, ok := style.Get("background-color"); !ok || bg != wantBG {
			t.Fatalf("run %d: background-color = %q, %v; want %q (color's resolved blue, not a stale/black currentColor fallback)", i, bg, ok, wantBG)
		}
	}
}
