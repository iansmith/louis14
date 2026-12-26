package css

import (
	"fmt"
	"testing"

	"louis14/pkg/html"
)

// colorSchemeTests are values of color-scheme and what Chrome 159.0.8154.59
// measures for each: the value getComputedStyle gives ("" for a declaration
// that is dropped) and whether the used scheme is dark.
var colorSchemeTests = []struct {
	value, computed string
	dark            bool
}{
	{"light", "light", false},
	{"dark", "dark", true},
	{"DARK Foo", "dark Foo", true},
	{"light dark", "light dark", false},
	{"dark light", "dark light", false},
	{"dark/**/light", "dark light", false},
	{"light light", "light light", false},
	{"foo", "foo", false},
	{"foo dark", "foo dark", true},
	{"foo only", "foo only", false},
	{"dark only", "dark only", true},
	{"only dark", "dark only", true},
	{"only light", "light only", false},
	{"none", "none", false},
	// invalid
	{"only", "", false},
	{"only only dark", "", false},
	{"foo only bar", "", false},
	{"dark only light", "", false},
	{"normal dark", "", false},
	{"dark normal", "", false},
	{"dark, light", "", false},
	{"default", "", false},
	{"dark inherit", "", false},
	{"dark 1px", "", false},
	{"'dark'", "", false},
}

// color-scheme is parsed as ColorScheme::ParseSingleValue does
// (core/css/properties/longhands/longhands_custom.cc:2676 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and the used scheme is dark for a
// list with dark and without light when light is preferred
// (ComputedStyleBuilder::SetUsedColorScheme, core/style/computed_style.cc:3305
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestColorScheme_ParseAndUsedScheme(t *testing.T) {
	for _, tt := range colorSchemeTests {
		for _, declared := range []string{"color-scheme:" + tt.value, "--s:" + tt.value + "; color-scheme:var(--s)"} {
			style := styleByID(t, cascadeHTML(t, `<!DOCTYPE html><html><body><p id="t" style="`+declared+`; background-color:light-dark(green, red)">x</p></body></html>`, nil), "t")
			if got, _ := style.Get("color-scheme"); got != tt.computed {
				t.Errorf("%s: computed %q, want %q", declared, got, tt.computed)
			}
			wantUsedScheme(t, declared, style, tt.dark)
		}
	}
}

// wantUsedScheme checks the used colour scheme of style, whose
// background-color is light-dark(green, red).
func wantUsedScheme(t *testing.T, what string, style *Style, dark bool) {
	t.Helper()
	if got := style.UsedColorSchemeDark(); got != dark {
		t.Errorf("%s: used scheme dark = %v, want %v", what, got, dark)
	}
	want := "green"
	if dark {
		want = "red"
	}
	if got, _ := style.Get("background-color"); got != want {
		t.Errorf("%s: light-dark(green, red) = %q, want %q", what, got, want)
	}
}

// The scheme of <meta name=color-scheme> is the used one of an element whose
// color-scheme is normal (ApplyColorSchemeValue, longhands_custom.cc:2746 @
// feb46ee808abee961e9321277b70b55697d3f8ad); one that says nothing has its
// parent's. As Chrome 159.0.8154.59 gives them.
func TestColorScheme_PageColorSchemes(t *testing.T) {
	type used struct{ root, inDark bool }
	light, dark, inherits := used{}, used{true, true}, used{inDark: true}
	declarations := []struct {
		declared             string
		inPage, inPageOfDark used
	}{
		{"", inherits, dark},
		{"color-scheme:inherit", inherits, dark},
		{"color-scheme:unset", inherits, dark},
		{"color-scheme:only", inherits, dark}, // dropped
		{"color-scheme:normal", light, dark},
		{"color-scheme:initial", light, dark},
		{"color-scheme:light dark", light, light},
		{"color-scheme:foo", light, light},
		{"color-scheme:dark", dark, dark},
	}
	const dropped = `<meta name="color-scheme" content="normal dark">`
	for _, tt := range []struct {
		name, head string
		dark       bool // the page's schemes are dark ones
	}{
		{"no meta", "", false},
		{"light", `<meta name="color-scheme" content="light">`, false},
		{"light dark", `<meta name="color-scheme" content="light dark">`, false},
		{"unknown", `<meta name="color-scheme" content="foo">`, false},
		{"invalid", dropped, false},
		{"no content", `<meta name="color-scheme">`, false},
		{"other name", `<meta name="theme" content="dark">`, false},
		{"in a template", `<template><meta name="color-scheme" content="dark"></template>`, false},
		{"first that parses is light", dropped + `<meta name="color-scheme" content="normal"><meta name="color-scheme" content="dark">`, false},
		{"dark", `<meta name="color-scheme" content="dark">`, true},
		{"dark in any case, in white space", `<meta name="Color-Scheme" content=" DARK ">`, true},
		{"only dark", `<meta name="color-scheme" content="only dark">`, true},
		{"no-break space is not white space", `<meta name="color-scheme" content="&nbsp;dark">`, false},
		{"other white space around it", "<meta name=color-scheme content='\u2003dark\v'>", true},
		{"escaped", `<meta name="color-scheme" content="\64 ark">`, true},
		{"first that parses is dark", dropped + `<meta name="color-scheme" content="dark"><meta name="color-scheme" content="light">`, true},
	} {
		for _, d := range declarations {
			want := d.inPage
			if tt.dark {
				want = d.inPageOfDark
			}
			styles := cascadeHTML(t, fmt.Sprintf(`<!DOCTYPE html><html><head>%s<style>p{background-color:light-dark(green, red)}</style></head>
				<body><p id="root" style="%s">x</p><div style="color-scheme:dark"><p id="in-dark" style="%s">x</p></div></body></html>`, tt.head, d.declared, d.declared), nil)
			wantUsedScheme(t, fmt.Sprintf("meta %s, %q", tt.name, d.declared), styleByID(t, styles, "root"), want.root)
			wantUsedScheme(t, fmt.Sprintf("meta %s, %q in a dark parent", tt.name, d.declared), styleByID(t, styles, "in-dark"), want.inDark)
		}
	}
}

// A pseudo-element, a highlight one too, has the page's schemes as its
// originating element does.
func TestColorScheme_PageColorSchemesOfPseudoElements(t *testing.T) {
	const sheet = `p::before{content:"x"; background-color:light-dark(green, red)} p::selection{background-color:light-dark(green, red)}`
	doc, err := html.Parse(`<!DOCTYPE html><html><head><meta name="color-scheme" content="dark"><style>` + sheet + `</style></head><body><p id="t">x</p></body></html>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	node := nodeByID(doc.Root, "t")
	parent := ApplyStylesToDocument(doc, 800, 600)[node]
	for _, pseudo := range []string{"before", "selection"} {
		style := ComputePseudoElementStyle(node, pseudo, ActiveDocumentStylesheets(doc, 800, 600), 800, 600, parent)
		wantUsedScheme(t, "::"+pseudo, style, true)
	}
}
