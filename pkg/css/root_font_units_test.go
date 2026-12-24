package css

import (
	"strings"
	"testing"

	"louis14/pkg/html"
)

// rootUnitsFontSelector gives each family its own ratios, none of them a
// fallback's, so a root-font unit that read the element's own font cannot be
// mistaken for one that read the root's. "bare" has no x-height, cap-height or
// 水 glyph; any other family, the initial style's "" and monospace included,
// takes the default ratios.
type rootUnitsFontSelector struct{}

func (rootUnitsFontSelector) CreateFont(s *Style) Font {
	f := fakeFontSelector{}.CreateFont(s)
	fs := f.AdjustedSize
	switch fam, _ := s.Get("font-family"); strings.TrimSpace(fam) {
	case "rootface":
		f.XHeight, f.CapHeight, f.ZeroWidth, f.IdeographicInlineSize = 0.45*fs, 0.75*fs, 0.65*fs, 0.85*fs
	case "childface":
		f.XHeight, f.CapHeight, f.ZeroWidth, f.IdeographicInlineSize = 0.3*fs, 0.55*fs, 0.35*fs, 0.95*fs
	case "bare":
		f.XHeight, f.CapHeight, f.IdeographicInlineSize, f.HasIdeographicInlineSize = 0, 0, 0, false
	}
	return f
}

func rootUnitsStyles(t *testing.T, sheet string) map[*html.Node]*Style {
	t.Helper()
	return cascadeHTML(t, "<style>"+sheet+"</style><div></div>", rootUnitsFontSelector{})
}

// wantChildWidth checks the width value computes to on a childface child of a
// rootFamily root at 20px.
func wantChildWidth(t *testing.T, rootFamily, value string, want float64) {
	t.Helper()
	styles := rootUnitsStyles(t, `:root { font-family: `+rootFamily+`; font-size: 20px; }
		div { font-family: childface; font-size: 10px; width: `+value+`; }`)
	wantLength(t, value, styleByTag(t, styles, "div"), "width", want)
}

// TestRootFontUnits_Child: rex, rch, ric and rcap are the root element's font
// metrics, whatever the element's own font. CSSToLengthConversionData::
// FontSizes::Rex / Rch / Ric / Rcap read root_font_
// (core/css/css_to_length_conversion_data.cc:112/134/160/186 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :106/128/154/180 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestRootFontUnits_Child(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  float64 // rootface at 20px
	}{
		{"10rex", 90},
		{"10rcap", 150},
		{"10rch", 130},
		{"10ric", 170},
		{"10REX", 90},
		{"calc(10rex + 1px)", 91},
		{"calc(10rcap - 10rch)", 20},
		{"max(10ric, 10rex)", 170},
	} {
		wantChildWidth(t, "rootface", tc.value, tc.want)
	}
}

// TestRootFontUnits_Inherited: a line-height in a root-font unit computes to
// px, a var() holding one resolves, and a font-size in one is the root's
// metric, not the parent's.
func TestRootFontUnits_Inherited(t *testing.T) {
	styles := rootUnitsStyles(t, `:root { font-family: rootface; font-size: 20px; }
		body { font-family: childface; font-size: 10px; line-height: 2rcap; --w: calc(1rch + 1px); }
		div { font-size: 1rex; width: var(--w); height: calc(var(--w) * 2); }`)
	body, div := styleByTag(t, styles, "body"), styleByTag(t, styles, "div")
	if got, _ := body.Get("line-height"); got != "30px" {
		t.Errorf("body line-height: 2rcap computes to %q, want 30px", got)
	}
	if got := div.GetLineHeight(); got != 30 {
		t.Errorf("div inherited line-height = %v, want 30", got)
	}
	wantFontSize(t, "div 1rex", div, 9)
	wantLength(t, "var()", div, "width", 14)
	wantLength(t, "calc(var())", div, "height", 28)

	// A box with no element of its own keeps the root's metrics.
	if got, ok := CreateAnonymousStyleWithDisplay(div, "block").GetLengthForVal("10rex"); !ok || got != 90 {
		t.Errorf("anonymous box 10rex = (%v, %v), want 90", got, ok)
	}
}

// TestRootFontUnits_NotAbsolute: of the root units only rem makes a font-size
// absolute, so a monospace element still scales a rex size by 13/16
// (StyleBuilderConverterBase::ConvertFontSize,
// core/css/resolver/style_builder_converter.cc:963-965 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :965-967 @
// feb46ee808abee961e9321277b70b55697d3f8ad). 10rex of a 16px rootface root is
// 72.
func TestRootFontUnits_NotAbsolute(t *testing.T) {
	styles := rootUnitsStyles(t, `:root { font-family: rootface; }
		div { font-family: monospace; font-size: 10rex; }`)
	wantFontSize(t, "monospace 10rex", styleByTag(t, styles, "div"), 58.5)
}

// TestRootFontUnits_InvalidMath: the units are lengths, so a sum with a <time>
// is invalid at computed-value time.
func TestRootFontUnits_InvalidMath(t *testing.T) {
	for _, unit := range []string{"rex", "rch", "ric", "rcap"} {
		styles := rootUnitsStyles(t, `div { --w: calc(1`+unit+` + 1s); width: var(--w); }`)
		if got, ok := styleByTag(t, styles, "div").Get("width"); ok {
			t.Errorf("width: calc(1%s + 1s) = %q, want unset", unit, got)
		}
	}
}

// TestRootFontUnits_OnRoot: on the root element the unit reads the root's own
// font, except in font-size, which reads the initial style's: the root has no
// root_element_style_ (core/css/resolver/element_resolve_context.cc:109-113 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
// feb46ee808abee961e9321277b70b55697d3f8ad), so FontSizes takes the parent
// style's font (css_to_length_conversion_data.cc:90-99 and :84-93).
func TestRootFontUnits_OnRoot(t *testing.T) {
	styles := rootUnitsStyles(t, `:root { font-family: rootface; font-size: 20px; width: 10rex; height: 10rcap; }`)
	root := styleByTag(t, styles, "html")
	wantLength(t, ":root", root, "width", 90)
	wantLength(t, ":root", root, "height", 150)

	// The initial style: 16px with the default x-height, 0.4em.
	styles = rootUnitsStyles(t, `:root { font-family: rootface; font-size: 2rex; }`)
	wantFontSize(t, ":root 2rex", styleByTag(t, styles, "html"), 12.8)
}

// TestRootFontUnits_Fallbacks: without an x-height rex is half the root's
// font-size, and without a 水 glyph ric is all of it
// (css_to_length_conversion_data.cc:115-117 and :167-169 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :109-111 and :161-163 @
// feb46ee808abee961e9321277b70b55697d3f8ad). rcap without a cap-height takes
// louis14's cap fallback, 0.7em, of the root's size.
func TestRootFontUnits_Fallbacks(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  float64 // bare at 20px
	}{
		{"10rex", 100},
		{"10rcap", 140},
		{"10ric", 200},
	} {
		wantChildWidth(t, "bare", tc.value, tc.want)
	}
}

// TestRootFontUnits_MonospaceRoot: the root's metrics are taken at its own
// font-size, the 13px default of the lone generic monospace.
func TestRootFontUnits_MonospaceRoot(t *testing.T) {
	styles := rootUnitsStyles(t, `:root { font-family: monospace; }
		div { font-family: childface; font-size: 40px; width: 10rex; }`)
	wantLength(t, "monospace root", styleByTag(t, styles, "div"), "width", 52)
}

// TestRootFontUnits_SyntheticRoot: in a fragment DOM the root's metrics reach
// its siblings, and theirs, through the synthetic doc.Root style.
func TestRootFontUnits_SyntheticRoot(t *testing.T) {
	doc := html.NewDocument()
	doc.Stylesheets = append(doc.Stylesheets, html.StylesheetSource{
		Text: `:root { font-family: rootface; font-size: 20px; }
		p, span { font-family: childface; font-size: 10px; width: 10rex; }`})
	first := &html.Node{Type: html.ElementNode, TagName: "div", Parent: doc.Root}
	p := &html.Node{Type: html.ElementNode, TagName: "p", Parent: doc.Root}
	span := &html.Node{Type: html.ElementNode, TagName: "span", Parent: p}
	p.Children = []*html.Node{span}
	doc.Root.Children = []*html.Node{first, p}

	styles := ApplyStylesToDocumentWithFontSelector(doc, 800, 600, rootUnitsFontSelector{})
	wantLength(t, "root's sibling", styles[p], "width", 90)
	wantLength(t, "its child", styles[span], "width", 90)
}

// TestRootFontUnits_PseudoElement: a pseudo-element reads the root's metrics
// too.
func TestRootFontUnits_PseudoElement(t *testing.T) {
	doc, err := html.Parse(`<style>:root { font-family: rootface; font-size: 20px; }
		div::before { content: "x"; font-family: childface; font-size: 10px; width: 10rex; }</style><div></div>`)
	if err != nil {
		t.Fatal(err)
	}
	styles := ApplyStylesToDocumentWithFontSelector(doc, 800, 600, rootUnitsFontSelector{})
	div := elementsByTag(doc, "div")[0]
	before := ComputePseudoElementStyle(div, "before", ParseDocumentStylesheets(doc), 800, 600, styles[div])
	wantLength(t, "::before", before, "width", 90)
}

// TestRootFontUnits_TransitionedRootFont: when a transition changes the root's
// font, the root and the descendants that inherit it read the font in use.
func TestRootFontUnits_TransitionedRootFont(t *testing.T) {
	doc, err := html.Parse(`<style>:root { font-family: rootface; font-size: 20px; transition: font-size 1s; width: 10rex; }
		div { width: 10rex; }</style><div></div>`)
	if err != nil {
		t.Fatal(err)
	}
	styles := transitionedFrom10px(doc, "html")
	// The transition starts from 10px, where rootface's x-height is 4.5px.
	wantLength(t, "transitioned root", styleByTag(t, styles, "html"), "width", 45)
	wantLength(t, "descendant", styleByTag(t, styles, "div"), "width", 45)
}

// transitionedFrom10px cascades doc and then runs the frame in which the
// font-size of its root element, a rootTag, starts a change from 10px.
func transitionedFrom10px(doc *html.Document, rootTag string) map[*html.Node]*Style {
	styles := ApplyStylesToDocumentWithFontSelector(doc, 800, 600, rootUnitsFontSelector{})
	prev := make(map[*html.Node]*Style, len(styles))
	for node, style := range styles {
		c := style.Clone()
		if node.TagName == rootTag {
			c.Properties["font-size"] = "10px"
		}
		prev[node] = c
	}
	updateTransitionsFrom(doc, styles, prev)
	return styles
}

// TestRootFontUnits_TransitionedSyntheticRoot: the same where the root element
// sits under the synthetic doc.Root style (an SVG document, a fragment with no
// <html>), and rem with it. The root's font parent is still the initial style,
// so the root records its new font.
func TestRootFontUnits_TransitionedSyntheticRoot(t *testing.T) {
	const rootDecls = `font-family: rootface; font-size: 20px; transition: font-size 1s; width: 10rex; height: 10rem;`
	const childDecls = `width: 10rex; height: 10rem;`
	svg, err := html.ParseSVGDocument(`<svg xmlns="http://www.w3.org/2000/svg"><style>svg {` +
		rootDecls + `} rect {` + childDecls + `}</style><rect/></svg>`)
	if err != nil {
		t.Fatal(err)
	}
	fragment := html.NewDocument()
	fragment.Stylesheets = append(fragment.Stylesheets, html.StylesheetSource{
		Text: `:root {` + rootDecls + `} p {` + childDecls + `}`})
	div := &html.Node{Type: html.ElementNode, TagName: "div"}
	fragment.Root.AddChild(div)
	div.AddChild(&html.Node{Type: html.ElementNode, TagName: "p"})

	for _, tc := range []struct {
		doc         *html.Document
		root, child string
	}{
		{svg, "svg", "rect"},
		{fragment, "div", "p"},
	} {
		styles := transitionedFrom10px(tc.doc, tc.root)
		for _, tag := range []string{tc.root, tc.child} {
			s := styleByTag(t, styles, tag)
			wantLength(t, "transitioned "+tag, s, "width", 45)
			wantLength(t, "transitioned "+tag, s, "height", 100)
		}
	}
}

// TestRootFontUnits_Animation: the cascade applies animations before the font
// step, and a keyframe length in a root-font unit reads the root's font there
// too. Half way from 10rex to 20rex of rootface at 20px.
func TestRootFontUnits_Animation(t *testing.T) {
	styles := rootUnitsStyles(t, `:root { font-family: rootface; font-size: 20px; }
		@keyframes k { from { width: 10rex } to { width: 20rex } }
		div { font-family: childface; font-size: 10px; animation: k 10s linear -5s paused; }`)
	wantLength(t, "animated width", styleByTag(t, styles, "div"), "width", 135)
}

// TestRootFontUnits_NoElement: with no root element (media queries, parsers
// with no Style) the units take the initial style's fallbacks, and they are
// length units to the token-stream consumers.
func TestRootFontUnits_NoElement(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  float64
	}{
		{"1rex", 8},
		{"1rch", 8},
		{"1ric", 16},
		{"1rcap", 11.2},
	} {
		if got, ok := ParseLength(tc.value); !ok || !closeTo(got, tc.want) {
			t.Errorf("ParseLength(%q) = (%v, %v), want %v", tc.value, got, ok, tc.want)
		}
	}
	for _, unit := range []string{"rex", "rch", "ric", "rcap"} {
		if !isFontRelativeLength(unit) || unitTypeToUnitCategory(unit) != UnitCategoryLength {
			t.Errorf("%s: want a font-relative length unit", unit)
		}
	}
}
