package css

import (
	"louis14/pkg/html"
	"testing"
)

func TestComputeStyle_ElementSelector(t *testing.T) {
	stylesheet, _ := ParseStylesheet(`div { color: red; }`, nil)
	stylesheets := []*Stylesheet{stylesheet}

	node := &html.Node{
		Type:    html.ElementNode,
		TagName: "div",
	}

	style := ComputeStyle(node, stylesheets, 800, 600, nil)

	if color, ok := style.Get("color"); !ok || color != "red" {
		t.Errorf("expected color='red', got '%s'", color)
	}
}

func TestComputeStyle_SpecificityOverride(t *testing.T) {
	stylesheet, _ := ParseStylesheet(`
		div { color: red; }
		.highlight { color: blue; }
	`, nil)
	stylesheets := []*Stylesheet{stylesheet}

	node := &html.Node{
		Type:    html.ElementNode,
		TagName: "div",
		Attributes: map[string]string{
			"class": "highlight",
		},
	}

	style := ComputeStyle(node, stylesheets, 800, 600, nil)

	// Class selector (.highlight) should override element selector (div)
	if color, ok := style.Get("color"); !ok || color != "blue" {
		t.Errorf("expected color='blue' (class overrides element), got '%s'", color)
	}
}

func TestComputeStyle_IDHasHighestSpecificity(t *testing.T) {
	stylesheet, _ := ParseStylesheet(`
		div { color: red; }
		.highlight { color: blue; }
		#header { color: green; }
	`, nil)
	stylesheets := []*Stylesheet{stylesheet}

	node := &html.Node{
		Type:    html.ElementNode,
		TagName: "div",
		Attributes: map[string]string{
			"class": "highlight",
			"id":    "header",
		},
	}

	style := ComputeStyle(node, stylesheets, 800, 600, nil)

	// ID selector should override both class and element
	if color, ok := style.Get("color"); !ok || color != "green" {
		t.Errorf("expected color='green' (ID has highest specificity), got '%s'", color)
	}
}

func TestComputeStyle_InlineStyleOverridesAll(t *testing.T) {
	stylesheet, _ := ParseStylesheet(`
		div { color: red; }
		.highlight { color: blue; }
		#header { color: green; }
	`, nil)
	stylesheets := []*Stylesheet{stylesheet}

	node := &html.Node{
		Type:    html.ElementNode,
		TagName: "div",
		Attributes: map[string]string{
			"class": "highlight",
			"id":    "header",
			"style": "color: purple",
		},
	}

	style := ComputeStyle(node, stylesheets, 800, 600, nil)

	// Inline style should override everything
	if color, ok := style.Get("color"); !ok || color != "purple" {
		t.Errorf("expected color='purple' (inline style overrides all), got '%s'", color)
	}
}

func TestComputeStyle_MultipleProperties(t *testing.T) {
	stylesheet, _ := ParseStylesheet(`
		div { color: red; width: 100px; }
		.highlight { color: blue; height: 50px; }
	`, nil)
	stylesheets := []*Stylesheet{stylesheet}

	node := &html.Node{
		Type:    html.ElementNode,
		TagName: "div",
		Attributes: map[string]string{
			"class": "highlight",
		},
	}

	style := ComputeStyle(node, stylesheets, 800, 600, nil)

	// Should have color from .highlight (overrides div)
	if color, ok := style.Get("color"); !ok || color != "blue" {
		t.Errorf("expected color='blue', got '%s'", color)
	}

	// Should have width from div (no override)
	if width, ok := style.Get("width"); !ok || width != "100px" {
		t.Errorf("expected width='100px', got '%s'", width)
	}

	// Should have height from .highlight
	if height, ok := style.Get("height"); !ok || height != "50px" {
		t.Errorf("expected height='50px', got '%s'", height)
	}
}

func TestApplyStylesToDocument(t *testing.T) {
	doc, _ := html.Parse(`
		<style>
			div { color: red; }
			.special { color: blue; }
		</style>
		<div></div>
		<div class="special"></div>
	`)

	// Phase 22: Pass viewport dimensions for media query evaluation
	styles := ApplyStylesToDocument(doc, 800, 600)

	// The parser creates implicit <html>, <head> and <body> wrappers per
	// HTML5 §8.2.6.4, and the <style> is an HTMLStyleElement in <head>
	// (LOU-569). All 6 elements (html, head, style, body, 2 divs) are styled.
	// Only the 2 divs should have color set (from the CSS rules).
	elementCount := 0
	divCount := 0
	for node, style := range styles {
		if node.Type == html.ElementNode {
			elementCount++
			if node.TagName == "div" {
				divCount++
				if _, ok := style.Get("color"); !ok {
					t.Errorf("expected color to be set on div (class=%q)", node.Attributes["class"])
				}
			}
		}
		_ = style
	}

	if elementCount != 6 {
		t.Errorf("expected 6 styled elements (html, head, style, body, 2 divs), got %d", elementCount)
	}
	if divCount != 2 {
		t.Errorf("expected 2 divs, got %d", divCount)
	}
}

// TestRootPercentageFontSizeResolvesAgainstInitial guards the doc.Root-style
// gate: the root <html> element's parent is the non-element document, which has
// no style entry in the normal (parser-wrapped) case, but the root still
// resolves a % / em font-size against the INITIAL 16px (Blink: documentElement
// resolves font-relative values against InitialStyleForElement, not a
// document-node style). Without this, `html { font-size: 150% }` is left as the
// raw "150%" and GetFontSize() falls back to 16px.
func TestRootPercentageFontSizeResolvesAgainstInitial(t *testing.T) {
	doc, err := html.Parse(`<style>html { font-size: 150%; }</style><body></body>`)
	if err != nil {
		t.Fatalf("failed to parse test HTML: %v", err)
	}
	styles := ApplyStylesToDocument(doc, 800, 600)

	foundHTML := false
	for node, style := range styles {
		if node.Type == html.ElementNode && node.TagName == "html" {
			foundHTML = true
			if got := style.GetFontSize(); got != 24 {
				t.Errorf("expected root font-size 24px (150%% of initial 16px), got %v", got)
			}
		}
	}
	if !foundHTML {
		t.Fatal("test fixture missing <html> element — assertion never ran")
	}
}

func TestInheritKeyword_FloatInherit(t *testing.T) {
	doc, _ := html.Parse(`
		<style>
			.parent { float: left; }
			.child { float: inherit; }
		</style>
		<div class="parent"><div class="child"></div></div>
	`)

	styles := ApplyStylesToDocument(doc, 800, 600)

	// Find child node
	for node, style := range styles {
		if node.TagName == "div" {
			if cls, _ := node.GetAttribute("class"); cls == "child" {
				if val, ok := style.Get("float"); !ok || val != "left" {
					t.Errorf("expected float='left' (inherited from parent), got '%s' ok=%v", val, ok)
				}
			}
		}
	}
}

func TestInheritKeyword_ColorInherit(t *testing.T) {
	doc, _ := html.Parse(`
		<style>
			.parent { color: red; }
			.child { color: inherit; }
		</style>
		<div class="parent"><span class="child"></span></div>
	`)

	styles := ApplyStylesToDocument(doc, 800, 600)

	for node, style := range styles {
		if cls, _ := node.GetAttribute("class"); cls == "child" {
			if val, ok := style.Get("color"); !ok || val != "red" {
				t.Errorf("expected color='red' (inherited), got '%s'", val)
			}
		}
	}
}

func TestInheritKeyword_NoParentValue(t *testing.T) {
	doc, _ := html.Parse(`
		<style>
			.child { float: inherit; }
		</style>
		<div class="parent"><div class="child"></div></div>
	`)

	styles := ApplyStylesToDocument(doc, 800, 600)

	for node, style := range styles {
		if cls, _ := node.GetAttribute("class"); cls == "child" {
			// "inherit" should be resolved away (deleted), not left as literal "inherit"
			if val, ok := style.Get("float"); ok {
				t.Errorf("expected float to be unset (no parent value), got '%s'", val)
			}
		}
	}
}

func TestInheritKeyword_DeepNesting(t *testing.T) {
	doc, _ := html.Parse(`
		<style>
			.grandparent { display: inline; }
			.parent { display: inherit; }
			.child { display: inherit; }
		</style>
		<div class="grandparent"><div class="parent"><div class="child"></div></div></div>
	`)

	styles := ApplyStylesToDocument(doc, 800, 600)

	for node, style := range styles {
		if cls, _ := node.GetAttribute("class"); cls == "child" {
			if val, ok := style.Get("display"); !ok || val != "inline" {
				t.Errorf("expected display='inline' (inherited through chain), got '%s'", val)
			}
		}
	}
}

func TestInheritKeyword_InlineStyle(t *testing.T) {
	doc, _ := html.Parse(`
		<style>
			.parent { color: blue; }
		</style>
		<div class="parent"><div style="color: inherit"></div></div>
	`)

	styles := ApplyStylesToDocument(doc, 800, 600)

	for node, style := range styles {
		if node.Parent != nil {
			if cls, _ := node.Parent.GetAttribute("class"); cls == "parent" && node.TagName == "div" {
				if val, ok := style.Get("color"); !ok || val != "blue" {
					t.Errorf("expected color='blue' (inherited via inline style), got '%s'", val)
				}
			}
		}
	}
}

// TestInitialKeyword_TextAlignResetsNotInherits is the Phase-0 red test for
// LOU-315 cluster 5. CSS Cascade §7.3: `text-align: initial` resolves to the
// property's INITIAL value (`start`), NOT the inherited parent value. text-align
// is an inherited property, so without an explicit nonDefaultInitialValues entry
// the `initial`-induced deletion in resolveCSSWideKeywords is clobbered by the
// later ApplyInheritedProperties pass re-filling the slot from the parent.
// Regression: marker-text-align-001, where `li > div { text-align: initial }`
// must compute `start` even under an `end`-aligned `li`.
func TestInitialKeyword_TextAlignResetsNotInherits(t *testing.T) {
	doc, err := html.Parse(`
		<style>
			.parent { text-align: end; }
			.child { text-align: initial; }
		</style>
		<div class="parent"><div class="child"></div></div>
	`)
	if err != nil {
		t.Fatalf("failed to parse test HTML: %v", err)
	}

	styles := ApplyStylesToDocument(doc, 800, 600)

	foundChild := false
	for node, style := range styles {
		if cls, _ := node.GetAttribute("class"); cls == "child" {
			foundChild = true
			if val, ok := style.Get("text-align"); !ok || val != "start" {
				t.Errorf("expected text-align='start' (initial value, not inherited 'end'), got '%s' (ok=%v)", val, ok)
			}
		}
	}
	if !foundChild {
		t.Fatal("test fixture missing .child node — assertion never ran")
	}
}

// TestInherit_TextShadowInherits is the Phase-0 red test for LOU-315 cluster 4a.
// CSS Text Decor 4: `text-shadow` is an inherited property. A child with no
// text-shadow of its own must inherit the parent's. Regression:
// css-pseudo/marker-text-shadow — the `inherit` column and the reference both
// rely on text-shadow inheriting to descendant text. Before the fix, text-shadow
// was absent from inheritableProperties so it never inherited.
func TestInherit_TextShadowInherits(t *testing.T) {
	doc, err := html.Parse(`
		<style>
			.parent { text-shadow: green 1px 2px 3px; }
		</style>
		<div class="parent"><span class="child"></span></div>
	`)
	if err != nil {
		t.Fatalf("failed to parse test HTML: %v", err)
	}

	styles := ApplyStylesToDocument(doc, 800, 600)

	foundChild := false
	for node, style := range styles {
		if cls, _ := node.GetAttribute("class"); cls == "child" {
			foundChild = true
			if val, ok := style.Get("text-shadow"); !ok || val == "" {
				t.Errorf("expected child to inherit text-shadow from parent, got '%s' (ok=%v)", val, ok)
			}
		}
	}
	if !foundChild {
		t.Fatal("test fixture missing .child node — assertion never ran")
	}
}

// TestInherit_ColorInterpolationFiltersInherits guards LOU-332.
// color-interpolation-filters is an inherited SVG presentation attribute
// (Filter Effects Module Level 1 §6.4 property table "Inherited: yes"; initial
// value linearRGB). An ancestor <svg color-interpolation-filters="sRGB"> must
// propagate the value to a descendant <filter>, which the filter builders read
// (filter_effect_builder.go, svg_filter_painter.go, svg_filter_container_painter.go)
// to pick the operating color space. Without inheritance the filter wrongly
// defaults to linearRGB and over-brightens output (green 128 -> 188).
func TestInherit_ColorInterpolationFiltersInherits(t *testing.T) {
	doc, err := html.Parse(`
		<svg color-interpolation-filters="sRGB">
			<filter id="f1"></filter>
		</svg>
	`)
	if err != nil {
		t.Fatalf("failed to parse test HTML: %v", err)
	}

	styles := ApplyStylesToDocument(doc, 800, 600)

	foundFilter := false
	for node, style := range styles {
		if node.TagName == "filter" {
			foundFilter = true
			if val, ok := style.Get("color-interpolation-filters"); !ok || val != "sRGB" {
				t.Errorf("expected <filter> to inherit color-interpolation-filters=sRGB from <svg>, got '%s' (ok=%v)", val, ok)
			}
		}
	}
	if !foundFilter {
		t.Fatal("test fixture missing <filter> node — assertion never ran")
	}
}

// TestSVGWidthHeightAttrsMapToCSS guards the second half of LOU-332. The
// width/height presentation attributes on an <svg> map to the CSS width/height
// used values (Blink SVGSVGElement::CollectStyleForPresentationAttribute). SVG
// user units are CSS px, so height="0" -> "0px" — a 0-height replaced box, not
// the 300x150 default that an unrepresentable "intrinsic 0" falls back to. The
// mapping is gated to <svg>: width/height on <div>/<td>/<img> keep their legacy
// HTML semantics and must NOT be turned into CSS lengths by this path.
func TestSVGWidthHeightAttrsMapToCSS(t *testing.T) {
	doc, err := html.Parse(`
		<svg width="120" height="0"></svg>
		<div height="0" width="55"></div>
	`)
	if err != nil {
		t.Fatalf("failed to parse test HTML: %v", err)
	}

	styles := ApplyStylesToDocument(doc, 800, 600)

	var svgStyle, divStyle *Style
	for node, style := range styles {
		switch node.TagName {
		case "svg":
			svgStyle = style
		case "div":
			divStyle = style
		}
	}

	if svgStyle == nil {
		t.Fatal("test fixture missing <svg> node — assertion never ran")
	}
	if v, ok := svgStyle.Get("height"); !ok || v != "0px" {
		t.Errorf(`<svg height="0">: got height=%q (ok=%v), want "0px"`, v, ok)
	}
	if v, ok := svgStyle.Get("width"); !ok || v != "120px" {
		t.Errorf(`<svg width="120">: got width=%q (ok=%v), want "120px"`, v, ok)
	}

	if divStyle == nil {
		t.Fatal("test fixture missing <div> node — assertion never ran")
	}
	if v, ok := divStyle.Get("height"); ok {
		t.Errorf(`<div height="0"> must NOT get a CSS height from the svg mapping, got %q`, v)
	}
	if v, ok := divStyle.Get("width"); ok {
		t.Errorf(`<div width="55"> must NOT get a CSS width from the svg mapping, got %q`, v)
	}
}

// An <image>'s x, y, width and height map to CSS only for an SVG <image>
// (svg_image_element.cc:41-64 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b);
// an HTML-namespace <image> keeps them as attributes.
func TestSVGImageGeometryAttrsMapToCSS(t *testing.T) {
	doc, err := html.Parse(`<?xml version="1.0"?><div xmlns="http://www.w3.org/1999/xhtml">` +
		`<image x="5" y="5" width="40" height="20"/>` +
		`<svg xmlns="http://www.w3.org/2000/svg"><image x="-5" y="-6" width="40" height="20"/></svg></div>`)
	if err != nil {
		t.Fatal(err)
	}
	var seen int
	for node, style := range ApplyStylesToDocument(doc, 800, 600) {
		if node.TagName != "image" {
			continue
		}
		seen++
		var got [4]string
		mapped := false
		for i, p := range [...]string{"x", "y", "width", "height"} {
			v, ok := style.Get(p)
			got[i], mapped = v, mapped || ok
		}
		if node.NamespaceURI() == html.SVGNamespaceURI {
			if got != [4]string{"-5px", "-6px", "40px", "20px"} {
				t.Errorf("SVG <image>: x, y, width, height = %q, want -5px -6px 40px 20px", got)
			}
		} else if mapped {
			t.Errorf("HTML <image>: x, y, width, height = %q mapped to CSS, want none", got)
		}
	}
	if seen != 2 {
		t.Fatalf("saw %d <image> elements, want 2", seen)
	}
}

// TestSVGRectGeometryAttrsMapToCSS checks a <rect>'s x, y, width and height
// attributes map to the CSS properties of those names, as SVGRectElement
// binds its SVGAnimatedLengths to CSSPropertyID::kX/kY/kWidth/kHeight
// (core/svg/svg_rect_element.cc:32-56 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which LayoutSVGRect reads.
// Author CSS beats the attribute; a negative width is an error and maps
// nothing (LOU-907).
func TestSVGRectGeometryAttrsMapToCSS(t *testing.T) {
	styles := cascadeHTML(t, `<style>#css { width: 200px }</style><svg>
		<rect id="r" x="-5" y="6" width="40%" height="20"/>
		<rect id="css" width="40" height="20"/>
		<rect id="neg" width="-3" height="20"/>
		<rect id="negh" width="20" height="-3"/></svg>
		<rect id="html" x="1" y="2" width="40" height="20"></rect>`, nil)
	for _, tt := range []struct {
		id   string
		want [4]string // x, y, width, height
	}{
		{"r", [4]string{"-5px", "6px", "40%", "20px"}},
		{"css", [4]string{"", "", "200px", "20px"}},
		{"neg", [4]string{"", "", "", "20px"}},
		{"negh", [4]string{"", "", "20px", ""}},
		{"html", [4]string{}}, // an HTML-namespace <rect> maps nothing
	} {
		s := styleByID(t, styles, tt.id)
		var got [4]string
		for i, p := range [...]string{"x", "y", "width", "height"} {
			got[i], _ = s.Get(p)
		}
		if got != tt.want {
			t.Errorf("#%s x, y, width, height = %q, want %q", tt.id, got, tt.want)
		}
	}
}

// vector-effect is a presentation attribute (SVGElement::
// CssPropertyIdForSVGAttributeName, core/svg/svg_element.cc:326-386 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) that a declaration overrides,
// is not inherited, and is reset by `all` (css_properties.json5:6703-6711).
// An attribute value is parsed as a declaration's is, so an invalid one is
// dropped (AddPropertyToPresentationAttributeStyle, svg_element.cc:547-592).
func TestSVGVectorEffectAttrMapsToCSS(t *testing.T) {
	styles := cascadeHTML(t, `<svg>
<g style="vector-effect: non-scaling-stroke"><rect id="child"/></g>
<rect id="attribute" vector-effect="non-scaling-stroke"/>
<rect id="declared" vector-effect="non-scaling-stroke" style="vector-effect: none"/>
<rect id="all" style="vector-effect: non-scaling-stroke; all: initial"/>
<rect id="upper" vector-effect="Non-Scaling-Stroke"/>
<rect id="invalid-attribute" vector-effect="non-scaling-size"/>
<rect id="invalid-declared" vector-effect="non-scaling-stroke" style="vector-effect: non-scaling-size"/>
</svg>`, nil)
	for id, want := range map[string]string{
		"child": "", "attribute": "non-scaling-stroke", "declared": "none", "all": "",
		"upper": "non-scaling-stroke", "invalid-attribute": "", "invalid-declared": "non-scaling-stroke",
	} {
		if got, _ := styleByID(t, styles, id).Get("vector-effect"); got != want {
			t.Errorf("#%s: vector-effect = %q, want %q", id, got, want)
		}
	}
}

// text-anchor is an inherited presentation attribute with the keywords
// start, middle and end and the initial value start (css_properties.json5:
// 6162-6171 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; SVGElement::
// CssPropertyIdForSVGAttributeName, core/svg/svg_element.cc:326-386). An
// attribute value is parsed as a declaration's is, so an invalid one is
// dropped (AddPropertyToPresentationAttributeStyle, svg_element.cc:547-592).
func TestSVGTextAnchorAttrMapsToCSS(t *testing.T) {
	styles := cascadeHTML(t, `<svg>
<text id="initial"/>
<text id="attribute" text-anchor="middle"><tspan id="child"/></text>
<g style="text-anchor: end"><text><tspan id="grandchild"/></text>
<text id="declared" text-anchor="middle" style="text-anchor: start"/>
<text id="all" style="all: initial"/>
<text id="upper" text-anchor="MIDDLE"/>
<text id="invalid-attribute" text-anchor="center"/>
<text id="invalid-declared" text-anchor="middle" style="text-anchor: center"/>
</g>
</svg>
<div id="html" text-anchor="end"><svg><text id="in-html"/></svg></div>`, nil)
	for id, want := range map[string]string{
		"initial": "", "attribute": "middle", "child": "middle",
		"grandchild": "end", "declared": "start", "all": "start",
		"upper": "middle", "invalid-attribute": "end", "invalid-declared": "middle",
		// Only an SVG element has the presentation attribute
		// (SVGElement::CollectStyleForPresentationAttribute,
		// svg_element.cc:578-587).
		"html": "", "in-html": "",
	} {
		if got, _ := styleByID(t, styles, id).Get("text-anchor"); got != want {
			t.Errorf("#%s: text-anchor = %q, want %q", id, got, want)
		}
	}
}

// fill-opacity and stroke-opacity are inherited (css_properties.json5:
// 3520-3524, 6056-6060 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a
// <tspan> or a shape takes them from its <text> or <g>, and `initial` gives
// their initial value, 1.
func TestSVGFillAndStrokeOpacityInherit(t *testing.T) {
	styles := cascadeHTML(t, `<svg>
<text fill-opacity="0.5" stroke-opacity="0.25"><tspan id="tspan"/><tspan id="own" fill-opacity="0.75"/></text>
<g style="fill-opacity: 0.5; stroke-opacity: 0.25"><rect id="rect"/></g>
<g fill-opacity="0.5" stroke-opacity="0.25"><rect id="reset" style="fill-opacity: initial; stroke-opacity: initial"/>
<rect id="all" style="all: initial"/></g>
<rect id="initial"/>
</svg>`, nil)
	for id, want := range map[string][2]float64{
		"tspan": {0.5, 0.25}, "own": {0.75, 0.25}, "rect": {0.5, 0.25}, "initial": {1, 1},
		"reset": {1, 1}, "all": {1, 1},
	} {
		style := styleByID(t, styles, id)
		if got := [2]float64{style.GetFillOpacity(), style.GetStrokeOpacity()}; got != want {
			t.Errorf("#%s: fill-opacity, stroke-opacity = %v, want %v", id, got, want)
		}
	}
}

// direction, unicode-bidi and writing-mode are presentation attributes of
// an SVG element (SVGElement::CssPropertyIdForSVGAttributeName,
// core/svg/svg_element.cc:340, :382, :386 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), parsed as a declaration's
// value is: a keyword matches ASCII case-insensitively and an invalid
// value is dropped (CSSParserFastPaths::IsValidKeywordPropertyAndValue,
// core/css/parser/css_parser_fast_paths.cc:1227-1228, :1439-1448,
// :1676-1684). Only an SVG element has them (SVGElement::
// CollectStyleForPresentationAttribute, svg_element.cc:578-587).
func TestSVGDirectionAttrsMapToCSS(t *testing.T) {
	styles := cascadeHTML(t, `<svg>
<text id="initial"/>
<text id="attribute" direction="rtl" unicode-bidi="bidi-override" writing-mode="vertical-lr"><tspan id="child"/></text>
<text id="upper" direction="RTL" unicode-bidi="Bidi-Override" writing-mode="VERTICAL-LR"/>
<text id="declared" direction="rtl" unicode-bidi="bidi-override" writing-mode="vertical-lr"
  style="direction: ltr; unicode-bidi: embed; writing-mode: sideways-rl"/>
<g direction="rtl" unicode-bidi="embed" writing-mode="vertical-rl">
<text id="invalid" direction="right" unicode-bidi="override" writing-mode="vertical"/>
<text id="wide" direction="inherit" unicode-bidi="INHERIT" writing-mode="unset"/>
</g>
</svg>
<div id="html" direction="rtl" unicode-bidi="bidi-override" writing-mode="vertical-rl"><svg><text id="in-html"/></svg></div>`, nil)
	type want struct{ direction, unicodeBidi, writingMode string }
	for id, want := range map[string]want{
		"initial":   {"", "", ""},
		"attribute": {"rtl", "bidi-override", "vertical-lr"},
		// unicode-bidi is not inherited (css_properties.json5:6686-6701).
		"child":    {"rtl", "", "vertical-lr"},
		"upper":    {"rtl", "bidi-override", "vertical-lr"},
		"declared": {"ltr", "embed", "sideways-rl"},
		"invalid":  {"rtl", "", "vertical-rl"},
		// A CSS-wide keyword is a value of the attribute: the
		// not inherited unicode-bidi takes the <g>'s.
		"wide":    {"rtl", "embed", "vertical-rl"},
		"html":    {"", "isolate", ""},
		"in-html": {"", "", ""},
	} {
		style := styleByID(t, styles, id)
		for property, w := range map[string]string{
			"direction": want.direction, "unicode-bidi": want.unicodeBidi, "writing-mode": want.writingMode,
		} {
			if got, _ := style.Get(property); got != w {
				t.Errorf("#%s: %s = %q, want %q", id, property, got, w)
			}
		}
	}
}

// The writing-mode keywords of SVG 1.1 compute to the CSS ones, in the
// attribute and in a declaration: lr, lr-tb, rl and rl-tb to horizontal-tb,
// tb and tb-rl to vertical-rl
// (CssValueIDToPlatformEnum<WritingMode>, core/css/css_value_id_mappings.h:
// 123-138 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSVGWritingModeAttrLegacyKeywords(t *testing.T) {
	wants := map[string]string{
		"lr": "horizontal-tb", "lr-tb": "horizontal-tb", "rl": "horizontal-tb", "rl-tb": "horizontal-tb",
		"tb": "vertical-rl", "tb-rl": "vertical-rl", "TB-RL": "vertical-rl",
		"horizontal-tb": "horizontal-tb", "vertical-rl": "vertical-rl", "sideways-lr": "sideways-lr",
		// No such keyword: the attribute is dropped and the parent's
		// value inherited.
		"bt-rl": "vertical-lr",
	}
	src := `<svg writing-mode="vertical-lr">`
	for value := range wants {
		src += `<text id="` + value + `" writing-mode="` + value + `"/>` +
			`<text id="declared-` + value + `" style="writing-mode: ` + value + `"/>`
	}
	styles := cascadeHTML(t, src+`</svg>`, nil)
	for value, want := range wants {
		if got, _ := styleByID(t, styles, value).Get("writing-mode"); got != want {
			t.Errorf(`writing-mode="%s" computes to %q, want %q`, value, got, want)
		}
		if got, _ := styleByID(t, styles, "declared-"+value).Get("writing-mode"); got != want {
			t.Errorf(`writing-mode: %s computes to %q, want %q`, value, got, want)
		}
	}
}

// The prefixed unicode-bidi keywords compute to the unprefixed ones
// (CssValueIDToPlatformEnum<UnicodeBidi>, core/css/css_value_id_mappings.h:
// 29-41 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestUnicodeBidiPrefixedKeywords(t *testing.T) {
	styles := cascadeHTML(t, `<svg><text id="attribute" unicode-bidi="-webkit-isolate"/></svg>
<span id="isolate-override" style="unicode-bidi: -WEBKIT-isolate-override"></span>
<span id="plaintext" style="unicode-bidi: -webkit-plaintext"></span>
<span id="invalid" style="unicode-bidi: plaintext; unicode-bidi: -webkit-embed"></span>
<div style="--inherited: -webkit-isolate-override"><span id="var" style="--own: -Webkit-Plaintext; unicode-bidi: var(--own)"></span>
<span id="inherited-var" style="unicode-bidi: var(--inherited)"></span>
<span id="fallback" style="unicode-bidi: var(--inherited, -webkit-plaintext)"></span>
<span id="fallback-used" style="unicode-bidi: var(--none, -webkit-plaintext)"></span></div>`, nil)
	for id, want := range map[string]string{
		"attribute": "isolate", "isolate-override": "isolate-override", "plaintext": "plaintext", "invalid": "plaintext",
		// var() is substituted before the value is computed.
		"var": "plaintext", "inherited-var": "isolate-override",
		"fallback": "isolate-override", "fallback-used": "plaintext",
	} {
		if got, _ := styleByID(t, styles, id).Get("unicode-bidi"); got != want {
			t.Errorf("#%s: unicode-bidi = %q, want %q", id, got, want)
		}
	}
}

// TestSVGLengthAttrToCSS covers the bare-number conversion and the rejection of
// values that are not valid CSS lengths. strconv.ParseFloat parses "Inf"/
// "Infinity", so without the math.IsInf guard width="Infinity" would become the
// bogus CSS length "+Infpx" (CodeRabbit, PR #142); NaN and negatives are rejected
// by the n >= 0 test. Unit and percentage values map as the SVG <length> they
// are (Blink's SVGSVGElement presentation-attribute mapping; Chrome 152 lays
// out <svg width="100%" height="100%"> in a 50px-high max-content div at
// 300x50, exactly as style="width:100%;height:100%" — css-sizing
// svg-intrinsic-size-005 and its reference).
func TestSVGLengthAttrToCSS(t *testing.T) {
	cases := []struct {
		in         string
		want       string
		ok         bool
		negativeOK bool // an <image>'s x or y
	}{
		{"0", "0px", true, false},
		{"120", "120px", true, false},
		{"  55  ", "55px", true, false},
		{"-5", "", false, false},
		{"Infinity", "", false, false},
		{"+Inf", "", false, false},
		{"-Inf", "", false, false},
		{"NaN", "", false, false},
		{"1e400", "", false, false}, // overflows to +Inf via ErrRange
		{"abc", "", false, false},
		{"50%", "50%", true, false},
		{"100px", "100px", true, false},
		{"10em", "10em", true, false},
		{"-5%", "", false, false},
		{"%", "", false, false},
		{"-5", "-5px", true, true},
		{"-5%", "-5%", true, true},
		{"-Inf", "", false, true},
	}
	for _, c := range cases {
		got, ok := svgLengthAttrToCSS(c.in, c.negativeOK)
		if got != c.want || ok != c.ok {
			t.Errorf("svgLengthAttrToCSS(%q, %v) = (%q, %v), want (%q, %v)", c.in, c.negativeOK, got, ok, c.want, c.ok)
		}
	}
}

// TestComputeStyle_RubyUADisplays verifies the ruby UA rules mirror Blink's
// html.css (third_party/blink/renderer/core/html/resources/html.css @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
//
//   - <ruby>             → display: ruby (:1739-1741)
//   - <ruby><rt>         → display: ruby-text, font-size: 50%, text-align:
//     start (`ruby > rt`, :1748-1752)
//   - <rt> elsewhere     → no UA display: the initial value, inline
//   - <rb>, <rbc>, <rtc> → no UA rule at all: inline (Blink's EDisplay has
//     no kRubyBase / kRubyBaseContainer / kRubyTextContainer)
//   - <rp>               → display: none whatever its parent (the flat
//     hidden-elements rule, :983-986)
func TestComputeStyle_RubyUADisplays(t *testing.T) {
	// Build a ruby tree by hand: <ruby><rb>base</rb><rt>anno</rt><rp>(</rp></ruby>
	// plus a standalone <rt> outside any ruby, plus <rbc>/<rtc>.
	ruby := &html.Node{Type: html.ElementNode, TagName: "ruby"}
	rb := &html.Node{Type: html.ElementNode, TagName: "rb", Parent: ruby}
	rt := &html.Node{Type: html.ElementNode, TagName: "rt", Parent: ruby}
	rp := &html.Node{Type: html.ElementNode, TagName: "rp", Parent: ruby}
	rbc := &html.Node{Type: html.ElementNode, TagName: "rbc", Parent: ruby}
	rtc := &html.Node{Type: html.ElementNode, TagName: "rtc", Parent: ruby}
	ruby.Children = []*html.Node{rb, rt, rp, rbc, rtc}

	// <rt> whose parent is <rtc> or <rb>, not <ruby>. The UA rule is the
	// child selector `ruby > rt` (third_party/blink/renderer/core/html/
	// resources/html.css:1748-1752 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so it does not match.
	rtInRtc := &html.Node{Type: html.ElementNode, TagName: "rt", Parent: rtc}
	rtc.Children = []*html.Node{rtInRtc}
	rtInRb := &html.Node{Type: html.ElementNode, TagName: "rt", Parent: rb}
	rb.Children = []*html.Node{rtInRb}

	// <rb> with a block or a form control inside. No UA rule gives rb a
	// display (third_party/blink/renderer/core/html/resources/html.css @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b has none), so it is inline
	// whatever it contains; its children are inlinified instead
	// (blink::StyleAdjuster::AdjustStyleForDisplay,
	// core/css/resolver/style_adjuster.cc:789-806 @ same SHA).
	ruby2 := &html.Node{Type: html.ElementNode, TagName: "ruby"}
	rbWithDiv := &html.Node{Type: html.ElementNode, TagName: "rb", Parent: ruby2}
	rbWithDiv.Children = []*html.Node{{Type: html.ElementNode, TagName: "div", Parent: rbWithDiv}}
	rbWithInput := &html.Node{Type: html.ElementNode, TagName: "rb", Parent: ruby2}
	span := &html.Node{Type: html.ElementNode, TagName: "span", Parent: rbWithInput}
	span.Children = []*html.Node{{Type: html.ElementNode, TagName: "input", Parent: span}}
	rbWithInput.Children = []*html.Node{span}
	ruby2.Children = []*html.Node{rbWithDiv, rbWithInput}

	// Standalone <rt> outside a ruby parent.
	body := &html.Node{Type: html.ElementNode, TagName: "body"}
	rtBare := &html.Node{Type: html.ElementNode, TagName: "rt", Parent: body}
	body.Children = []*html.Node{rtBare}

	cases := []struct {
		node      *html.Node
		wantDisp  DisplayType
		wantFontS string // "" = unset
		wantTAlig string // "" = unset
	}{
		{ruby, DisplayRuby, "", ""},
		{rt, DisplayRubyText, "50%", "start"},
		{rp, DisplayNone, "", ""},
		// rb / rbc / rtc take the initial display, inline: html.css has no
		// rule for them. Inside a ruby, AdjustStyleForDisplay
		// inlinifies their contents.
		{rb, DisplayInline, "", ""},
		{rbc, DisplayInline, "", ""},
		{rtc, DisplayInline, "", ""},
		// Standalone <rt> (parent is body, not ruby) gets no UA display
		// (matches Blink: `ruby > rt` is parent-scoped); defaults to inline.
		{rtBare, DisplayInline, "", ""},
		{rtInRtc, DisplayInline, "", ""},
		{rtInRb, DisplayInline, "", ""},
		{rbWithDiv, DisplayInline, "", ""},
		{rbWithInput, DisplayInline, "", ""},
	}

	for _, c := range cases {
		style := ComputeStyle(c.node, nil, 800, 600, nil)
		gotDisp := style.GetDisplay()
		if gotDisp != c.wantDisp {
			t.Errorf("<%s>: display = %q, want %q", c.node.TagName, gotDisp, c.wantDisp)
		}
		gotFS, _ := style.Get("font-size")
		if gotFS != c.wantFontS {
			t.Errorf("<%s>: font-size = %q, want %q", c.node.TagName, gotFS, c.wantFontS)
		}
		gotTA, _ := style.Get("text-align")
		if gotTA != c.wantTAlig {
			t.Errorf("<%s>: text-align = %q, want %q", c.node.TagName, gotTA, c.wantTAlig)
		}
	}
}

// TestComputeStyle_RubyTextResetsTextEmphasis: the UA sheet gives every <rt>
// `text-emphasis: none` (third_party/blink/renderer/core/html/resources/
// html.css:1743-1746 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the
// emphasis marks of the text a ruby is in are not drawn on its annotations
// (css-text-decor/text-emphasis-ruby-001.html, -002.html). The shorthand
// resets both longhands; both are inherited, so the reset reaches the
// annotation's descendants.
func TestComputeStyle_RubyTextResetsTextEmphasis(t *testing.T) {
	const emphasized = `<style>p{text-emphasis-style:circle;text-emphasis-color:red}</style>`
	for _, tc := range []struct {
		name, html, class    string
		wantStyle, wantColor string
	}{
		{"rt in a ruby", emphasized + `<p><ruby>b<rt class="t">t</rt></ruby></p>`, "t", "none", "currentcolor"},
		// The rule's selector is `rt`, not `ruby > rt`.
		{"rt outside a ruby", emphasized + `<p><rt class="t">t</rt></p>`, "t", "none", "currentcolor"},
		{"inline box in rt", emphasized + `<p><ruby>b<rt><span class="t">t</span></rt></ruby></p>`, "t", "none", "currentcolor"},
		// A mark turned on again inside the annotation is in the
		// annotation's colour, not the outer text-emphasis-color.
		{"inline box in rt with its own style", emphasized + `<p><ruby>b<rt><span class="t" style="text-emphasis-style:dot">t</span></rt></ruby></p>`, "t", "dot", "currentcolor"},
		{"author rule on rt wins", emphasized + `<style>rt{text-emphasis-style:dot;text-emphasis-color:blue}</style><p><ruby>b<rt class="t">t</rt></ruby></p>`, "t", "dot", "blue"},
		// Only <rt> is reset: the ruby, its base, and another element made
		// a ruby-text box inherit as usual.
		{"ruby", emphasized + `<p><ruby class="t">b<rt>t</rt></ruby></p>`, "t", "circle", "red"},
		{"rb", emphasized + `<p><ruby><rb class="t">b</rb><rt>t</rt></ruby></p>`, "t", "circle", "red"},
		{"span with display: ruby-text", emphasized + `<p><ruby>b<span class="t" style="display:ruby-text">t</span></ruby></p>`, "t", "circle", "red"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc, err := html.Parse(tc.html)
			if err != nil {
				t.Fatalf("html.Parse: %v", err)
			}
			styles := ApplyStylesToDocument(doc, 800, 600)
			var match *html.Node
			var walk func(n *html.Node)
			walk = func(n *html.Node) {
				if match == nil && n.Type == html.ElementNode && n.Attributes["class"] == tc.class {
					match = n
				}
				for _, c := range n.Children {
					walk(c)
				}
			}
			walk(doc.Root)
			if match == nil {
				t.Fatalf("no element with class %q", tc.class)
			}
			style := styles[match]
			if got := style.GetTextEmphasisStyle(); got != tc.wantStyle {
				t.Errorf("text-emphasis-style = %q, want %q", got, tc.wantStyle)
			}
			if got, _ := style.Get("text-emphasis-color"); got != tc.wantColor {
				t.Errorf("text-emphasis-color = %q, want %q", got, tc.wantColor)
			}
		})
	}
}

// TestGetDisplay_TwoKeywordRuby verifies that GetDisplay accepts the
// CSS Display L3 two-keyword forms `block ruby` and `inline ruby`,
// and that `ruby-base` (deleted in Phase 1, since modern Blink has no
// kRubyBase) is no longer recognized.
func TestGetDisplay_TwoKeywordRuby(t *testing.T) {
	cases := []struct {
		input string
		want  DisplayType
	}{
		{"ruby", DisplayRuby},
		{"inline ruby", DisplayRuby},
		{"block ruby", DisplayBlockRuby},
		// Extra whitespace normalizes to the canonical form.
		{"  block   ruby ", DisplayBlockRuby},
		{"ruby-text", DisplayRubyText},
		// ruby-base is no longer a recognized keyword — falls through
		// to the default DisplayBlock.
		{"ruby-base", DisplayBlock},
	}
	for _, c := range cases {
		s := NewStyle()
		s.Set("display", c.input)
		if got := s.GetDisplay(); got != c.want {
			t.Errorf("GetDisplay(%q) = %q, want %q", c.input, got, c.want)
		}
	}
}

// TestEquivalentInlineDisplay covers the inlinification mapping used by
// AdjustStyleForDisplay. Mirrors Blink
// `core/css/resolver/style_adjuster.cc:303-356 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b`.
func TestEquivalentInlineDisplay(t *testing.T) {
	cases := []struct {
		in, want DisplayType
	}{
		{DisplayBlock, DisplayInlineBlock},
		{DisplayFlowRoot, DisplayInlineBlock},
		{DisplayListItem, DisplayInlineBlock},
		{DisplayFlex, DisplayInlineFlex},
		{DisplayGrid, DisplayInlineGrid},
		{DisplayTable, DisplayInlineTable},
		{DisplayBlockRuby, DisplayRuby},
		// Already inline — identity.
		{DisplayInline, DisplayInline},
		{DisplayInlineBlock, DisplayInlineBlock},
		{DisplayRuby, DisplayRuby},
		{DisplayRubyText, DisplayRubyText},
	}
	for _, c := range cases {
		if got := EquivalentInlineDisplay(c.in); got != c.want {
			t.Errorf("EquivalentInlineDisplay(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestEquivalentBlockDisplay covers the blockification mapping. Mirrors Blink
// `core/css/resolver/style_adjuster.cc:248-299` `EquivalentBlockDisplay`
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b: block-level displays (including
// kListItem and kFlowRoot, :250-261) are returned unchanged, and
// kInlineListItem maps to kListItem (:277-278) — list-item-ness survives
// blockification, so a floated `display: list-item` pseudo keeps generating
// its ::marker (LOU-358). Internal table displays and contents map to kBlock
// (:284-296).
func TestEquivalentBlockDisplay(t *testing.T) {
	cases := []struct {
		in, want DisplayType
	}{
		{DisplayInline, DisplayBlock},
		{DisplayInlineBlock, DisplayBlock},
		{DisplayTableCell, DisplayBlock},
		{DisplayTableRow, DisplayBlock},
		{DisplayTableColumn, DisplayBlock},
		{DisplayTableColumnGroup, DisplayBlock},
		{DisplayContents, DisplayBlock},
		{DisplayMath, DisplayBlockMath},
		{DisplayInlineFlex, DisplayFlex},
		{DisplayInlineGrid, DisplayGrid},
		{DisplayInlineTable, DisplayTable},
		{DisplayRuby, DisplayBlockRuby},
		{DisplayRubyText, DisplayBlock},
		{DisplayInlineListItem, DisplayListItem},
		// Already block-level — identity.
		{DisplayBlock, DisplayBlock},
		{DisplayTable, DisplayTable},
		{DisplayFlex, DisplayFlex},
		{DisplayGrid, DisplayGrid},
		{DisplayListItem, DisplayListItem},
		{DisplayBlockRuby, DisplayBlockRuby},
		{DisplayFlowRoot, DisplayFlowRoot},
		{DisplayBlockMath, DisplayBlockMath},
	}
	for _, c := range cases {
		if got := EquivalentBlockDisplay(c.in); got != c.want {
			t.Errorf("EquivalentBlockDisplay(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// CSS Cascade 5 §6.2 + §6.1.3: each anonymous @layer block is its own
// distinct layer, and revert-layer rolls back to the value the property
// held at the start of the current layer.
func TestComputeStyle_RevertLayer_AnonymousLayers(t *testing.T) {
	stylesheet, _ := ParseStylesheet(`
		@layer { #target { background-color: green; } }
		@layer { #target { background-color: red; background-color: revert-layer; } }
	`, nil)
	if len(stylesheet.LayerOrder) != 2 {
		t.Fatalf("expected 2 anonymous layers in LayerOrder, got %d: %v",
			len(stylesheet.LayerOrder), stylesheet.LayerOrder)
	}
	stylesheets := []*Stylesheet{stylesheet}
	node := &html.Node{
		Type:       html.ElementNode,
		TagName:    "div",
		Attributes: map[string]string{"id": "target"},
	}
	style := ComputeStyle(node, stylesheets, 800, 600, nil)
	if bg, _ := style.Get("background-color"); bg != "green" {
		t.Errorf("expected background-color=green (revert-layer to first @layer), got %q", bg)
	}
}

// CSS Cascade 5 §6.1.3 + §6.4.1: !important revert-layer also rolls back to
// the declaration-order predecessor layer's value (revert-layer-005). The
// !important layer ordering is reversed for cascade precedence, but the
// revert-layer snapshot is still the declaration-order one.
func TestComputeStyle_RevertLayer_ImportantPreservesDeclarationOrder(t *testing.T) {
	stylesheet, _ := ParseStylesheet(`
		@layer { #target { background-color: green; } }
		@layer { #target {
			background-color: red;
			background-color: red !important;
			background-color: revert-layer !important;
		} }
		@layer { #target {
			background-color: red;
			background-color: red !important;
		} }
	`, nil)
	stylesheets := []*Stylesheet{stylesheet}
	node := &html.Node{
		Type:       html.ElementNode,
		TagName:    "div",
		Attributes: map[string]string{"id": "target"},
	}
	style := ComputeStyle(node, stylesheets, 800, 600, nil)
	if bg, _ := style.Get("background-color"); bg != "green" {
		t.Errorf("expected background-color=green (important revert-layer should revert to first @layer), got %q", bg)
	}
}

// CSS Cascade 5 §6.1.3: revert-layer inside an inline `style` attribute
// rolls back to the pre-inline cascaded value (revert-layer-009).
func TestComputeStyle_RevertLayer_InlineStyle(t *testing.T) {
	stylesheet, _ := ParseStylesheet(`
		#target { background-color: green; }
	`, nil)
	stylesheets := []*Stylesheet{stylesheet}
	node := &html.Node{
		Type:    html.ElementNode,
		TagName: "div",
		Attributes: map[string]string{
			"id":    "target",
			"style": "background-color: red; background-color: revert-layer",
		},
	}
	style := ComputeStyle(node, stylesheets, 800, 600, nil)
	if bg, _ := style.Get("background-color"); bg != "green" {
		t.Errorf("expected background-color=green (revert-layer in inline style), got %q", bg)
	}
}

// CSS Cascade 5 §6.1.3: chained revert-layer across multiple layers must
// resolve transitively — each layer's revert-layer should restore the
// previous layer's RESOLVED value, not the literal sentinel
// (revert-layer-007).
func TestComputeStyle_RevertLayer_ChainedAcrossLayers(t *testing.T) {
	stylesheet, _ := ParseStylesheet(`
		@layer { #target { background-color: green; } }
		@layer { #target { background-color: red; background-color: revert-layer; } }
		@layer { #target { background-color: red; background-color: revert-layer; } }
		@layer { #target { background-color: red; background-color: revert-layer; } }
	`, nil)
	stylesheets := []*Stylesheet{stylesheet}
	node := &html.Node{
		Type:       html.ElementNode,
		TagName:    "div",
		Attributes: map[string]string{"id": "target"},
	}
	style := ComputeStyle(node, stylesheets, 800, 600, nil)
	if bg, _ := style.Get("background-color"); bg != "green" {
		t.Errorf("expected background-color=green (chained revert-layer), got %q", bg)
	}
}

// TestAppliedTextDecorations_PropagationBoundaries exercises the CSS
// Text Decor 4 §1.3 propagation boundary rules wired into
// ResolveAppliedTextDecorations: atomic inlines, replaced elements,
// out-of-flow descendants reset the inherited vector; display:contents
// passes the vector through but contributes nothing of its own.
func TestAppliedTextDecorations_PropagationBoundaries(t *testing.T) {
	cases := []struct {
		name     string
		html     string
		findTag  string // first element matching this tag receives the assertion
		findAttr string // optional class= attribute filter on the matched element
		wantLen  int    // expected len(AppliedTextDecorations) on that element
	}{
		{
			name:    "plain inline span inherits parent decoration",
			html:    `<style>.outer{text-decoration:underline}</style><div class="outer"><span class="t">hi</span></div>`,
			findTag: "span",
			wantLen: 1,
		},
		{
			name:    "atomic inline-block resets parent decoration",
			html:    `<style>.outer{text-decoration:underline}.t{display:inline-block}</style><div class="outer"><span class="t">hi</span></div>`,
			findTag: "span",
			wantLen: 0,
		},
		{
			name:    "replaced svg resets parent decoration",
			html:    `<style>.outer{text-decoration:underline}</style><span class="outer"><svg></svg></span>`,
			findTag: "svg",
			wantLen: 0,
		},
		{
			name:     "absolute-positioned descendant resets parent decoration",
			html:     `<style>.outer{text-decoration:underline}.t{position:absolute}</style><div class="outer"><div class="t">hi</div></div>`,
			findTag:  "div",
			findAttr: "t",
			wantLen:  0,
		},
		{
			name:     "float descendant resets parent decoration",
			html:     `<style>.outer{text-decoration:underline}.t{float:left}</style><div class="outer"><div class="t">hi</div></div>`,
			findTag:  "div",
			findAttr: "t",
			wantLen:  0,
		},
		{
			name: "display:contents skips own contribution, passes parent through",
			// Parent overline; contents-span declares underline but contributes nothing;
			// inner span inherits only overline.
			html:     `<style>p{text-decoration:overline}.c{text-decoration:underline;display:contents}</style><p><span class="c"><span class="t">hi</span></span></p>`,
			findTag:  "span",
			findAttr: "t",
			wantLen:  1,
		},
		{
			name:     "nested block-level decorations DO accumulate (in-flow, not atomic)",
			html:     `<style>.outer{text-decoration:underline}.inner{text-decoration:overline}</style><div class="outer"><div class="inner">hi</div></div>`,
			findTag:  "div",
			findAttr: "inner",
			wantLen:  2,
		},
		// A ruby-text box stops propagation
		// (`builder.Display() == EDisplay::kRubyText`,
		// StopPropagateTextDecorations, third_party/blink/renderer/core/css/
		// resolver/style_adjuster.cc:384-390 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an underline on the
		// paragraph is drawn under the ruby bases, not under the annotations
		// (css-text-decor/ruby-text-decoration-01.html).
		{
			name:    "ruby text resets parent decoration",
			html:    `<style>p{text-decoration:underline}</style><p><ruby>b<rt>t</rt></ruby></p>`,
			findTag: "rt",
			wantLen: 0,
		},
		{
			name:     "display: ruby-text on another element resets parent decoration",
			html:     `<style>p{text-decoration:underline}.t{display:ruby-text}</style><p><ruby>b<span class="t">t</span></ruby></p>`,
			findTag:  "span",
			findAttr: "t",
			wantLen:  0,
		},
		{
			name:     "inline box inside ruby text gets none of the outer decoration",
			html:     `<style>p{text-decoration:underline}</style><p><ruby>b<rt><span class="t">t</span></rt></ruby></p>`,
			findTag:  "span",
			findAttr: "t",
			wantLen:  0,
		},
		{
			name:    "ruby text keeps its own decoration",
			html:    `<style>p{text-decoration:underline}rt{text-decoration:overline}</style><p><ruby>b<rt>t</rt></ruby></p>`,
			findTag: "rt",
			wantLen: 1,
		},
		// The ruby and its base are ordinary inline boxes.
		{
			name:    "ruby inherits parent decoration",
			html:    `<style>p{text-decoration:underline}</style><p><ruby>b<rt>t</rt></ruby></p>`,
			findTag: "ruby",
			wantLen: 1,
		},
		{
			name:    "ruby base inherits parent decoration",
			html:    `<style>p{text-decoration:underline}</style><p><ruby><rb>b</rb><rt>t</rt></ruby></p>`,
			findTag: "rb",
			wantLen: 1,
		},
		// An rt whose parent is not a ruby is not a ruby-text box (UA sheet:
		// `ruby > rt { display: ruby-text }`).
		{
			name:    "rt outside a ruby inherits parent decoration",
			html:    `<style>p{text-decoration:underline}</style><p><rt>t</rt></p>`,
			findTag: "rt",
			wantLen: 1,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc, _ := html.Parse(c.html)
			styles := ApplyStylesToDocument(doc, 800, 600)

			var match *html.Node
			var walk func(n *html.Node)
			walk = func(n *html.Node) {
				if match != nil {
					return
				}
				if n.Type == html.ElementNode && n.TagName == c.findTag {
					if c.findAttr == "" || n.Attributes["class"] == c.findAttr {
						match = n
						return
					}
				}
				for _, child := range n.Children {
					walk(child)
				}
			}
			walk(doc.Root)
			if match == nil {
				t.Fatalf("element %q (class=%q) not found in DOM", c.findTag, c.findAttr)
			}
			style := styles[match]
			if style == nil {
				t.Fatalf("no style computed for %q (class=%q)", c.findTag, c.findAttr)
			}
			got := len(style.GetAppliedTextDecorations())
			if got != c.wantLen {
				t.Errorf("AppliedTextDecorations length: got %d, want %d", got, c.wantLen)
			}
		})
	}
}

// TestFontSizeZeroEmMarginResolvesToZero verifies the style layer for LOU-204.
//
// CSS spec: em margins resolve against the element's own computed font-size
// (Blink: StyleRef().FontSize() in ComputedCSSValueFor / ResolveToLength,
// verified at Chromium SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
// When font-size:0, 1em == 0px — the computed block margins must be 0, not 16px.
// The layout-level indicator is TestBlockLayout_FontSizeZeroIFCHeight.
func TestFontSizeZeroEmMarginResolvesToZero(t *testing.T) {
	doc, _ := html.Parse(`<!DOCTYPE html>
<style>
p { margin: 1em 0 }
p.zero { font-size: 0 }
</style>
<p class="zero">zero</p>`)

	styles := ApplyStylesToDocument(doc, 800, 600)

	for node, style := range styles {
		if node.TagName != "p" {
			continue
		}
		cls, _ := node.GetAttribute("class")
		if cls != "zero" {
			continue
		}
		// Element's own font-size must be 0.
		if fs := style.GetFontSize(); fs != 0 {
			t.Errorf("p.zero GetFontSize() = %v, want 0", fs)
		}
		// em margins must resolve to 0 * 1 = 0, not parent's 16px * 1 = 16px.
		margins := style.GetAllMarginsForWidth(800)
		if margins.Top != 0 {
			t.Errorf("p.zero margin-top = %v, want 0 (1em with font-size:0 must be 0px)", margins.Top)
		}
		if margins.Bottom != 0 {
			t.Errorf("p.zero margin-bottom = %v, want 0 (1em with font-size:0 must be 0px)", margins.Bottom)
		}
		return
	}
	t.Error("p.zero element not found in styles map")
}

// TestApplyMarkerUADefaults_NoAuthorRules verifies that the no-author-rule fast
// path in createMarkerPseudoElement applies UA ::marker defaults so that an li
// with text-transform:uppercase still gets text-transform:none on its marker.
// This is the indicator test for LOU-209.
func TestApplyMarkerUADefaults_NoAuthorRules(t *testing.T) {
	// Simulate the state of a cloned list-item style that has text-transform:uppercase
	// inherited (as happens when the li itself has that property).
	liStyle := NewStyle()
	liStyle.Set("text-transform", "uppercase")

	markerStyle := liStyle.Clone()
	// Simulate what the no-author fast path does: also sets unicode-bidi and display.
	markerStyle.Set("unicode-bidi", "isolate")
	markerStyle.Set("display", "inline")

	// Before the fix, applyMarkerCascade is NOT called here, so text-transform
	// remains "uppercase" (inherited from li).  After the fix, calling
	// ApplyMarkerUADefaults resets it to "none".
	ApplyMarkerUADefaults(markerStyle)

	if v, ok := markerStyle.Get("text-transform"); !ok || v != "none" {
		t.Errorf("marker text-transform = %q, want %q (UA default must override inherited value)", v, "none")
	}
	// Blink core/css/marker.css @ 43cee02dc59fdad798675a735737510ecf0c9064 does
	// NOT set white-space on ::marker — only OUTSIDE markers get white-space:pre,
	// stamped by StyleAdjuster::AdjustStyleForMarker (style_adjuster.cc:502-507
	// @ 43cee02d; louis14: resolveMarkerStyle's !markerInside branch). The UA
	// defaults must leave the inherited value alone so an inside marker's
	// trailing suffix space is end-of-line-collapsible (WPT css-pseudo/
	// marker-text-decoration-skip-ink).
	if v, ok := markerStyle.Get("white-space"); ok && v == "pre" {
		t.Errorf("marker white-space = %q; the UA ::marker defaults must not stamp white-space", v)
	}
	if v, ok := markerStyle.Get("font-variant-numeric"); !ok || v != "tabular-nums" {
		t.Errorf("marker font-variant-numeric = %q, want %q (UA default must be set)", v, "tabular-nums")
	}
	// marker.css @ 43cee02d: text-align-last: auto !important.
	if v, ok := markerStyle.Get("text-align-last"); !ok || v != "auto" {
		t.Errorf("marker text-align-last = %q, want %q (UA default must be set)", v, "auto")
	}
}

// TestWideKeywordFallback verifies that a custom property whose var() fallback
// is a CSS-wide keyword collapses that keyword at the declaring element, so the
// computed value (not the raw token list) is inherited. This tests WI-1 of
// LOU-266: --color: var(--foo, unset) should compute to the inherited green
// (because unset→inherit for custom properties), not to black (initial color).
func TestWideKeywordFallback(t *testing.T) {
	// Parse HTML with a three-element tree:
	//   .outer1 { --color: green; }          [parent of outer2]
	//   .outer2 { --color: var(--foo, unset); }  [--foo undefined, fallback is unset]
	//   .inner { color: var(--color); }       [child of outer2]
	//
	// Per CSS Custom Properties §2.2, custom properties are inherited by default.
	// For outer2, unset on a custom property behaves as inherit, so --color should
	// resolve to the parent's (outer1's) computed value, green.
	// Then, inner's color: var(--color) should inherit green from outer2.

	doc, _ := html.Parse(`
		<style>
			.outer1 { --color: green; }
			.outer2 { --color: var(--foo, unset); }
			.inner { color: var(--color); }
		</style>
		<div class="outer1">
			<div class="outer2">
				<div class="inner"></div>
			</div>
		</div>
	`)

	styles := ApplyStylesToDocument(doc, 800, 600)

	var outer1Style, outer2Style, innerStyle *Style

	// Find the three nodes and their computed styles
	for node, style := range styles {
		if node.Type != html.ElementNode || node.TagName != "div" {
			continue
		}
		cls, _ := node.GetAttribute("class")
		switch cls {
		case "outer1":
			outer1Style = style
		case "outer2":
			outer2Style = style
		case "inner":
			innerStyle = style
		}
	}

	if outer1Style == nil || outer2Style == nil || innerStyle == nil {
		t.Fatal("failed to find nodes outer1, outer2, or inner in parsed document")
	}

	// Verify outer2's computed --color is the inherited green (not the raw var token list).
	// After WI-1, the var()-substituted unset is rewritten to inherit, which copies outer1's green.
	if outer2Comp, ok := outer2Style.Get("--color"); !ok || outer2Comp != "green" {
		t.Errorf("outer2 computed --color = %q, want %q (var(--foo, unset) → unset → inherit → green)", outer2Comp, "green")
	}

	// Verify inner's color is green (inherited from outer2's --color).
	// If outer2's --color were still the raw var token list, inner would resolve
	// var(--color) to var(--foo, unset) → unset → initial → black.
	if innerColor, ok := innerStyle.Get("color"); !ok || innerColor != "green" {
		t.Errorf("inner color = %q, want %q (inherited from outer2's computed --color)", innerColor, "green")
	}
}

// HTML §4.5.1 / Blink UA stylesheet (html.css:1683-1687 @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f): link color and underline apply
// via `a:-webkit-any-link` — an <a> WITH an href. A bare <a> (no href) is
// not a link and gets neither.
func TestUAStyles_AnchorOnlyStyledWhenLink(t *testing.T) {
	link := &html.Node{Type: html.ElementNode, TagName: "a", Attributes: map[string]string{"href": "https://example.com/"}}
	linkStyle := NewStyle()
	applyUserAgentStyles(link, linkStyle)
	if v, ok := linkStyle.Get("text-decoration-line"); !ok || v != "underline" {
		t.Errorf("a[href]: expected UA underline, got %q (ok=%v)", v, ok)
	}
	if _, ok := linkStyle.Get("color"); !ok {
		t.Error("a[href]: expected UA link color")
	}

	plain := &html.Node{Type: html.ElementNode, TagName: "a"}
	plainStyle := NewStyle()
	applyUserAgentStyles(plain, plainStyle)
	if v, ok := plainStyle.Get("text-decoration-line"); ok {
		t.Errorf("bare <a> (no href): must not get UA underline, got %q", v)
	}
	if v, ok := plainStyle.Get("color"); ok {
		t.Errorf("bare <a> (no href): must not get UA link color, got %q", v)
	}
}

// Blink html.css:175-183 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b (LOU-600):
// img/video/canvas clip to the content box by default (author can override);
// iframe/embed/object/fencedframe do so with !important, which outranks every
// author declaration.
func TestUAStyles_ReplacedOverflowClip(t *testing.T) {
	ss, err := ParseStylesheet("img, object, embed { overflow: visible !important; overflow-x: auto; overflow-clip-margin: padding-box; }", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		tag      string
		wantX    OverflowType
		wantClip OverflowClipMarginBox
	}{
		{"object", OverflowClip, OverflowClipMarginContentBox},
		{"embed", OverflowClip, OverflowClipMarginContentBox},
		{"img", OverflowVisible, OverflowClipMarginPaddingBox}, // author !important overflow beats overflow-x: auto
	} {
		n := &html.Node{Type: html.ElementNode, TagName: tc.tag}
		s := ComputeStyle(n, []*Stylesheet{ss}, 800, 600, nil)
		m, _ := s.GetOverflowClipMargin()
		if got := s.GetOverflowX(); got != tc.wantX || m.Box != tc.wantClip {
			t.Errorf("<%s>: overflow-x %v, overflow-clip-margin %v; want %v, %v", tc.tag, got, m.Box, tc.wantX, tc.wantClip)
		}
	}
	plain := &html.Node{Type: html.ElementNode, TagName: "canvas"}
	if s := ComputeStyle(plain, nil, 800, 600, nil); s.GetOverflowX() != OverflowClip {
		t.Errorf("<canvas>: overflow-x %v, want clip", s.GetOverflowX())
	}
}

// A var() in a custom property substitutes the referenced property's computed
// value, so that property is applied first (StyleCascade::ResolveVarInto
// calls LookupAndApply before reading the variable data,
// core/css/resolver/style_cascade.cc:1786-1800 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Neither result may depend on
// declaration-map order: `--b: unset` is the inherited green before
// `--a: var(--b)` reads it (WPT css-variables/variable-declaration-58), and
// `--c: var(--a)` reads `--a` after `var(--x, unset)` collapsed it to
// the inherited blue. A `VAR(` function token is the same var().
func TestCustomPropertyReferencesSeeAppliedValue(t *testing.T) {
	const src = `<style>
		.outer { --b: green; --a: blue; }
		.inner { --a: var(--x, unset); --b: unset; --c: var(--a); --d: VAR(--b); color: var(--d); }
	</style>
	<div class="outer"><div class="inner" id="inner"></div></div>`
	for i := 0; i < 200; i++ {
		style := styleByID(t, cascadeHTML(t, src, nil), "inner")
		for prop, want := range map[string]string{"--c": "blue", "color": "green"} {
			if got, _ := style.Get(prop); got != want {
				t.Fatalf("run %d: %s = %q, want %q", i, prop, got, want)
			}
		}
	}
}

// A custom property's name is its ident with escapes resolved, wherever it
// is spelled: `--a\,b`, `--a\2c b` are all `--a,b`, as a declaration and
// inside var() (CSSTokenizer::ConsumeName / ConsumeEscape,
// core/css/parser/css_tokenizer.cc:594-691 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An escaped `,`, `)` or
// trailing space stays inside the ident; it never splits var()'s name from
// its fallback, and a self-reference through another spelling is still a
// cycle.
func TestCustomPropertyEscapedNames(t *testing.T) {
	for _, decls := range []string{
		`--a\,b: green; color: var(--a\2c b);`,
		`--a\,b: green; color: var(--a\,b);`,
		`--a\2c b: green; color: var(--a\,b);`,
		`--a\,b: var(--a\2c b); color: var(--a\,b, green);`,
		`--a\)b: green; color: var(--a\29 b);`,
		`--a\20 : green; color: var(--a\20 );`,
	} {
		src := `<style>#t { ` + decls + ` }</style><div id="t"></div>`
		if got, _ := styleByID(t, cascadeHTML(t, src, nil), "t").Get("color"); got != "green" {
			t.Errorf("%s color = %q, want green", decls, got)
		}
	}
}
