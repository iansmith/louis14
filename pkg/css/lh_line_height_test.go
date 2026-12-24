package css

import (
	"testing"

	"louis14/pkg/html"
)

// TestLhUnit_LineHeightResolvesAgainstParent: lh in line-height resolves
// against the parent's computed line-height (CSS Values 4 §6.1.1), as in
// font-size. Blink builds CSSToLengthConversionData's LineHeightSize from the
// parent style and only switches to the element's own after applying
// line-height (StyleCascade::Apply → StyleResolverState::UpdateLineHeight,
// style_cascade.cc:309-315 @ 5992657f556bcd9d207a4aca187488462f027cab).
// WPT css-values/lh-unit-001.html.
func TestLhUnit_LineHeightResolvesAgainstParent(t *testing.T) {
	doc, _ := html.Parse(`
		<style>
			div { font-size: 50px; line-height: 1; }
			aside { font-size: 42px; line-height: 2lh; }
			span { font-size: 10px; }
		</style>
		<div><aside><span>x</span></aside></div>
	`)
	styles := ApplyStylesToDocument(doc, 800, 600)

	for node, style := range styles {
		switch node.TagName {
		case "aside", "span":
			// span inherits aside's computed (absolute) line-height.
			if got := style.GetLineHeight(); got != 100 {
				t.Errorf("<%s> line-height = %v, want 100 (2 × parent's 50px)", node.TagName, got)
			}
		}
	}
}

// TestLineHeight_InheritsComputedLength: a length, percentage or calc()
// line-height computes to an absolute length, which descendants inherit;
// only a bare number inherits as a multiplier (CSS 2.1 §10.8.1). Mirrors
// Blink's StyleBuilderConverter::ConvertLineHeight
// (style_builder_converter.cc:2212 @ 5992657f556bcd9d207a4aca187488462f027cab).
func TestLineHeight_InheritsComputedLength(t *testing.T) {
	for _, tc := range []struct {
		lineHeight string
		want       float64 // span's line-height; div is 10px, span 40px
	}{
		{"2em", 20},
		{"200%", 20},
		{"calc(1em + 10px)", 20},
		{"calc(50% + 15px)", 20},
		{"2", 80},
		{"25px", 25},
	} {
		doc, _ := html.Parse(`<style>div { font-size: 10px; line-height: ` + tc.lineHeight +
			`; } span { font-size: 40px; }</style><div><span>x</span></div>`)
		for node, style := range ApplyStylesToDocument(doc, 800, 600) {
			if node.TagName == "span" {
				if got := style.GetLineHeight(); got != tc.want {
					t.Errorf("line-height %s: span = %v, want %v", tc.lineHeight, got, tc.want)
				}
			}
		}
	}
}

// TestLineHeight_VarFontShorthandInheritsComputedLength: a line-height set by
// a var() `font` shorthand, which the cascade expands after substitution, is
// absolutized too.
func TestLineHeight_VarFontShorthandInheritsComputedLength(t *testing.T) {
	doc, _ := html.Parse(`<style>div { --f: 10px/2em serif; font: var(--f); }
		span { font-size: 40px; }</style><div><span>x</span></div>`)
	for node, style := range ApplyStylesToDocument(doc, 800, 600) {
		if node.TagName == "span" {
			if got := style.GetLineHeight(); got != 20 {
				t.Errorf("span line-height = %v, want 20 (div's 2em at 10px)", got)
			}
		}
	}
}

// TestLineHeight_PseudoElementLhResolvesAgainstOriginating: lh in a
// pseudo-element's line-height resolves against the originating element's
// line-height, its inheritance parent.
func TestLineHeight_PseudoElementLhResolvesAgainstOriginating(t *testing.T) {
	stylesheet, err := ParseStylesheet(`
		p { font-size: 10px; line-height: 30px; }
		p::before { content: "x"; font-size: 40px; line-height: 2lh; }
	`, nil)
	if err != nil {
		t.Fatalf("ParseStylesheet: %v", err)
	}
	stylesheets := []*Stylesheet{stylesheet}
	node := &html.Node{Type: html.ElementNode, TagName: "p"}
	originating := ComputeStyle(node, stylesheets, 800, 600, nil)
	before := ComputePseudoElementStyle(node, "before", stylesheets, 800, 600, originating)
	if got := before.GetLineHeight(); got != 60 {
		t.Errorf("::before line-height = %v, want 60 (2 × p's 30px)", got)
	}
}

// TestLineHeight_SyntheticRootInheritsComputedLength: in a fragment parse
// (no <html>), :root's line-height reaches doc.Root's other children through
// the synthetic root style, which must carry the computed length too.
func TestLineHeight_SyntheticRootInheritsComputedLength(t *testing.T) {
	for _, tc := range []struct {
		rootFontSize string
		want         float64 // p's line-height: :root's 2em
	}{
		{"10px", 20},
		{"62.5%", 20}, // of the initial 16px
	} {
		doc := html.NewDocument()
		doc.Stylesheets = append(doc.Stylesheets, html.StylesheetSource{
			Text: ":root { font-size: " + tc.rootFontSize + "; line-height: 2em; } p { font-size: 40px; }"})
		first := &html.Node{Type: html.ElementNode, TagName: "div", Parent: doc.Root}
		p := &html.Node{Type: html.ElementNode, TagName: "p", Parent: doc.Root}
		doc.Root.Children = append(doc.Root.Children, first, p)

		style := ApplyStylesToDocument(doc, 800, 600)[p]
		if got := style.GetLineHeight(); got != tc.want {
			t.Errorf(":root font-size %s: p line-height = %v, want %v", tc.rootFontSize, got, tc.want)
		}
	}
}

// TestLineHeight_ExWithoutFontSelectorInheritsComputedLength (LOU-428): with
// no font selector the cascade still computes an ex line-height to px, using
// Blink's em/2 fallback for a font without an x-height
// (CSSToLengthConversionData::FontSizes::Ex,
// core/css/css_to_length_conversion_data.cc:95-99 @
// 5992657f556bcd9d207a4aca187488462f027cab), so the 40px child inherits the
// parent's 15px instead of re-resolving to 60px.
func TestLineHeight_ExWithoutFontSelectorInheritsComputedLength(t *testing.T) {
	doc, _ := html.Parse(`<style>div { font-size: 10px; line-height: calc(1em + 1ex); }
		span { font-size: 40px; }</style><div><span>x</span></div>`)
	for node, style := range ApplyStylesToDocument(doc, 800, 600) {
		if node.TagName == "span" {
			if got := style.GetLineHeight(); got != 15 {
				t.Errorf("span line-height = %v, want 15 (div's 10px + 0.5em ex)", got)
			}
		}
	}
}

// TestLineHeight_NumberTruncatesToLayoutUnit (LOU-516): a number line-height is
// a percent Length (ConvertLineHeight,
// core/css/resolver/style_builder_converter.cc:2205-2209), which
// ComputedStyle::ComputedLineHeightAsFixed evaluates against the font size
// rounded to a LayoutUnit, truncating the product (computed_style.cc:2451-2452;
// MinimumValueForLengthInternal, platform/geometry/length_functions.cc:60-69),
// all @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestLineHeight_NumberTruncatesToLayoutUnit(t *testing.T) {
	for _, tc := range []struct {
		fontSize, lineHeight string
		want                 float64
	}{
		{"16px", "1.2", 1228 / 64.0}, // 19.2
		// 16.01px rounds to 1025/64, four times that is 4100/64. The float
		// product is 4098.6/64, and a truncated font size gives 4096/64.
		{"16.01px", "4", 4100 / 64.0},
		// The other forms are fixed Lengths, rounded where layout reads them.
		{"16px", "19.2px", 19.2},
		{"16px", "120%", 19.2},
		{"16px", "1.2em", 19.2},
	} {
		s := NewStyle()
		s.Set("font-size", tc.fontSize)
		s.Set("line-height", tc.lineHeight)
		if got := s.GetLineHeight(); got != tc.want {
			t.Errorf("font-size %s line-height %s = %v, want %v", tc.fontSize, tc.lineHeight, got, tc.want)
		}
	}
}
