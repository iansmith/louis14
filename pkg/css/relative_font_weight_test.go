package css

import (
	"testing"

	"louis14/pkg/html"
)

// wantFontWeight checks the weight s asks its font for, and that its computed
// font-weight is that number: a child that inherits it must not apply
// `bolder` or `lighter` again.
func wantFontWeight(t *testing.T, label string, s *Style, want float64) {
	t.Helper()
	if got := s.GetFontSelectionRequest().Weight.Float64(); got != want {
		t.Errorf("%s: requested weight = %v, want %v", label, got, want)
	}
	if got, _ := s.Get("font-weight"); got != formatCSSNumber(want) {
		t.Errorf("%s: font-weight = %q, want %v", label, got, want)
	}
}

// `bolder` and `lighter` compute to a number relative to the parent's weight
// (StyleBuilderConverterBase::ConvertFontWeight,
// core/css/resolver/style_builder_converter.cc:1155-1187 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :1154-1186 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; FontDescription::LighterWeight
// and ::BolderWeight). The values are Chrome 159's.
func TestRelativeFontWeight(t *testing.T) {
	for _, tc := range []struct {
		parent          string
		bolder, lighter float64
	}{
		{"1", 400, 1},
		{"99", 400, 99},
		{"100", 400, 100},
		{"349", 400, 100},
		{"350", 700, 100},
		{"549", 700, 100},
		{"550", 900, 400},
		{"749", 900, 400},
		{"750", 900, 700},
		{"899", 900, 700},
		{"900", 900, 700},
		{"1000", 1000, 700},
	} {
		styles := cascadeHTML(t, `<!DOCTYPE html><body><div style="font-weight: `+tc.parent+`">
			<span id="bolder" style="font-weight: bolder">a<i id="inherits">a</i></span>
			<span id="lighter" style="font-weight: lighter">a</span></div></body>`, nil)
		wantFontWeight(t, "bolder than "+tc.parent, styleByID(t, styles, "bolder"), tc.bolder)
		wantFontWeight(t, "inside bolder than "+tc.parent, styleByID(t, styles, "inherits"), tc.bolder)
		wantFontWeight(t, "lighter than "+tc.parent, styleByID(t, styles, "lighter"), tc.lighter)
	}
}

// The relative weights resolve however they are declared, and on the root
// element against the initial weight.
func TestRelativeFontWeightDeclarations(t *testing.T) {
	const src = `<!DOCTYPE html><html id="root" style="font-weight: bolder">
		<style>#pseudo::before { content: "x"; font-weight: bolder }</style>
		<body style="font-weight: bold">
		<span id="shorthand" style="font: bolder 20px serif">a</span>
		<span id="var" style="--w: LIGHTER; font-weight: var(--w)">a</span>
		<h1 id="heading" style="font-weight: bolder">a</h1>
		<div id="pseudo"></div></body></html>`
	doc, err := html.Parse(src)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	styles := ApplyStylesToDocumentWithFontSelector(doc, 800, 600, nil)
	wantFontWeight(t, "root", styleByID(t, styles, "root"), 700)
	wantFontWeight(t, "shorthand", styleByID(t, styles, "shorthand"), 900)
	wantFontWeight(t, "var()", styleByID(t, styles, "var"), 400)
	wantFontWeight(t, "heading", styleByID(t, styles, "heading"), 900)

	node := nodeByID(doc.Root, "pseudo")
	before := ComputePseudoElementStyle(node, "before", ParseDocumentStylesheets(doc), 800, 600, styles[node])
	wantFontWeight(t, "::before", before, 900)
}
