package css

import (
	"testing"

	"louis14/pkg/html"
)

// TestAdjustComputedStyle_Display covers StyleAdjuster's display
// adjustments (style_adjuster.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// blockification against the layout parent (skipping display:contents
// ancestors), float/out-of-flow blockification, math on non-MathML
// elements, and display:contents → none for unusual HTML and SVG elements.
func TestAdjustComputedStyle_Display(t *testing.T) {
	styles := cascadeHTML(t, `<!DOCTYPE html>
<div style="display:flex">
  <span id="item">x</span>
  <div id="c1" style="display:contents">
    <span id="through-contents">y</span>
    <div id="c2" style="display:contents"><i id="nested">z</i></div>
  </div>
  <br id="br">
  <span id="ib" style="display:inline-block">ib</span>
  <span id="if" style="display:inline-flex">if</span>
</div>
<div style="display:grid"><span id="grid-item" style="display:inline-grid">g</span></div>
<div><div style="display:contents"><span id="not-blockified">n</span></div></div>
<span id="float" style="float:left">f</span>
<span id="abs" style="position:absolute">a</span>
<span id="flow-root-float" style="display:inline-block; float:left">f</span>
<div id="math" style="display:math">m</div>
<div id="block-math" style="display:block math">m</div>
<img id="img" style="display:contents">
<input id="input" style="display:contents">
<br id="br-contents" style="display:contents">
<svg id="svg" style="display:contents"><g id="g" style="display:contents"><rect id="rect" style="display:contents"/></g></svg>
`, nil)
	cases := []struct {
		id   string
		want DisplayType
	}{
		{"item", DisplayBlock},
		{"c1", DisplayContents},
		{"through-contents", DisplayBlock},
		{"c2", DisplayContents},
		{"nested", DisplayBlock},
		{"br", DisplayBlock},
		{"ib", DisplayBlock},
		{"if", DisplayFlex},
		{"grid-item", DisplayGrid},
		{"not-blockified", DisplayInline},
		{"float", DisplayBlock},
		{"abs", DisplayBlock},
		{"flow-root-float", DisplayBlock},
		{"math", DisplayInline},
		{"block-math", DisplayBlock},
		{"img", DisplayNone},
		{"input", DisplayNone},
		{"br-contents", DisplayNone},
		{"svg", DisplayNone},
		{"g", DisplayContents},
		{"rect", DisplayNone},
	}
	for _, c := range cases {
		if got := styleByID(t, styles, c.id).GetDisplay(); got != c.want {
			t.Errorf("#%s display = %q, want %q", c.id, got, c.want)
		}
	}
	// OriginalDisplay keeps the pre-adjustment value: an out-of-flow box
	// that was inline-level takes an inline static position.
	if abs := styleByID(t, styles, "abs"); abs.OriginalDisplay() != DisplayInline || !abs.IsOriginalDisplayInlineType() {
		t.Errorf("#abs OriginalDisplay = %q, want inline", abs.OriginalDisplay())
	}
	if styleByID(t, styles, "if").IsOriginalDisplayInlineType() != true {
		t.Errorf("#if (inline-flex flex item) IsOriginalDisplayInlineType = false, want true")
	}
	if !styleByID(t, styles, "c1").IsInBlockifyingDisplay() {
		t.Errorf("#c1 (display:contents flex child) IsInBlockifyingDisplay = false, want true")
	}
	if !styleByID(t, styles, "c1").BlockifiesChildren() {
		t.Errorf("#c1 BlockifiesChildren = false, want true (contents && IsInBlockifyingDisplay)")
	}
}

// TestGetDisplay_Math pins the math display values (css_value_id_mappings.h
// kMath / kBlockMath @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and their
// EquivalentBlockDisplay mapping (style_adjuster.cc:271-272).
func TestGetDisplay_Math(t *testing.T) {
	for in, want := range map[string]DisplayType{
		"math": DisplayMath, "inline math": DisplayMath, "block math": DisplayBlockMath,
	} {
		s := NewStyle()
		s.Set("display", in)
		if got := s.GetDisplay(); got != want {
			t.Errorf("display:%s → %q, want %q", in, got, want)
		}
	}
	if got := EquivalentBlockDisplay(DisplayMath); got != DisplayBlockMath {
		t.Errorf("EquivalentBlockDisplay(math) = %q, want block math", got)
	}
	if !isSupportedDeclaration("display", "math") {
		t.Errorf("@supports (display: math) = false, want true")
	}
}

// TestAdjustComputedStyle_IsInBlockifyingDisplayComputedFresh: Blink computes
// IsInBlockifyingDisplay per style; a style cloned from a blockified one and
// adjusted under a non-blockifying layout parent must not keep it.
func TestAdjustComputedStyle_IsInBlockifyingDisplayComputedFresh(t *testing.T) {
	flex := NewStyle()
	flex.Set("display", "flex")
	s := NewStyle()
	s.Set("display", "contents")
	AdjustComputedStyle(nil, s, flex)
	if !s.IsInBlockifyingDisplay() {
		t.Fatalf("contents child of flex: IsInBlockifyingDisplay = false, want true")
	}
	clone := s.Clone()
	block := NewStyle()
	block.Set("display", "block")
	AdjustComputedStyle(nil, clone, block)
	if clone.IsInBlockifyingDisplay() || clone.BlockifiesChildren() {
		t.Errorf("clone under block parent: IsInBlockifyingDisplay=%v BlockifiesChildren=%v, want false/false",
			clone.IsInBlockifyingDisplay(), clone.BlockifiesChildren())
	}
}

// TestAdjustComputedStyle_Inlinifies: the computed display of an in-flow box
// whose layout parent is a ruby, a block ruby or a ruby-text box is its
// EquivalentInlineDisplay, and its float computes to none
// (StyleAdjuster::AdjustStyleForDisplay, css/resolver/style_adjuster.cc:
// 789-806 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An inlinified inline
// box or display:contents box inlinifies its own children in turn
// (ComputedStyle::InlinifiesChildren, style/computed_style.h:1805-1817);
// an out-of-flow box and a child of a fieldset are left alone
// (ShouldBeInlinified, style_adjuster.cc:160-172).
func TestAdjustComputedStyle_Inlinifies(t *testing.T) {
	styles := cascadeHTML(t, `<!DOCTYPE html>
<style>rbb { display: block ruby }</style>
<ruby><div id="in-ruby">a</div></ruby>
<ruby><rbb id="block-ruby-in-ruby">a</rbb></ruby>
<ruby><rt><rbb id="block-ruby-in-rt">a</rbb></rt></ruby>
<rbb><div id="in-block-ruby">a</div></rbb>
<span style="display:ruby-text"><div id="in-ruby-text">a</div></span>
<ruby><span id="span"><div id="through-inline">a</div></span></ruby>
<ruby><span style="display:contents"><div id="through-contents">a</div></span></ruby>
<ruby><span style="display:inline list-item"><div id="through-inline-list-item">a</div></span></ruby>
<ruby><span style="display:inline-block"><div id="under-inline-block">a</div></span></ruby>
<ruby><div id="float" style="float:left">a</div></ruby>
<ruby><div id="abs" style="position:absolute">a</div></ruby>
<ruby><div style="display:flex" id="flex"><span id="flex-item">a</span></div></ruby>
<fieldset style="display:ruby"><div id="in-fieldset">a</div></fieldset>
<div><div id="not-inlinified">a</div></div>
`, nil)
	for _, c := range []struct {
		id   string
		want DisplayType
	}{
		{"in-ruby", DisplayInlineBlock},
		{"block-ruby-in-ruby", DisplayRuby},
		{"block-ruby-in-rt", DisplayRuby},
		{"in-block-ruby", DisplayInlineBlock},
		{"in-ruby-text", DisplayInlineBlock},
		{"span", DisplayInline},
		{"through-inline", DisplayInlineBlock},
		{"through-contents", DisplayInlineBlock},
		{"through-inline-list-item", DisplayInlineBlock},
		{"under-inline-block", DisplayBlock},
		{"float", DisplayInlineBlock},
		{"abs", DisplayBlock},
		{"flex", DisplayInlineFlex},
		{"flex-item", DisplayBlock},
		{"in-fieldset", DisplayBlock},
		{"not-inlinified", DisplayBlock},
	} {
		if got := styleByID(t, styles, c.id).GetDisplay(); got != c.want {
			t.Errorf("#%s display = %q, want %q", c.id, got, c.want)
		}
	}
	if styleByID(t, styles, "float").IsFloating() {
		t.Errorf("#float in a ruby is still floating")
	}
	for id, want := range map[string]bool{"span": true, "in-ruby": true, "abs": false, "not-inlinified": false} {
		if got := styleByID(t, styles, id).IsInInlinifyingDisplay(); got != want {
			t.Errorf("#%s IsInInlinifyingDisplay = %v, want %v", id, got, want)
		}
	}
}

// The document element is blockified, whatever its name; the child of an
// element named <document> is not one.
func TestAdjustComputedStyle_DocumentElement(t *testing.T) {
	for _, tc := range []struct{ src, mimeType, id, want string }{
		{`<x id="t">a</x>`, "text/xml", "t", "block"},
		{`<document><x id="t">a</x></document>`, "text/xml", "t", "inline"},
		{`<!doctype html><body><document>a <span id="t">b</span></document></body>`, "text/html", "t", "inline"},
	} {
		doc, err := html.ParseDocument(tc.src, tc.mimeType, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		styles := ApplyStylesToDocument(doc, 800, 600)
		if got := string(styles[doc.Root.ElementByID(tc.id)].GetDisplay()); got != tc.want {
			t.Errorf("%s: display %q, want %q", tc.src, got, tc.want)
		}
	}
}

// An inline-type display of a <foreignObject> computes to block, whatever
// kind of box it asks for inside (StyleAdjuster::AdjustStyleForSvgElement,
// core/css/resolver/style_adjuster.cc:221-225 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome 159's getComputedStyle.
func TestAdjustStyleForSvgElement_ForeignObjectDisplay(t *testing.T) {
	for _, tt := range []struct{ specified, want string }{
		{"", "block"}, {"inline-block", "block"}, {"inline-flex", "block"},
		{"flex", "flex"}, {"grid", "grid"}, {"none", "none"}, {"contents", "none"},
	} {
		styles := cascadeHTML(t, `<svg><foreignObject id="fo" style="display:`+tt.specified+`"></foreignObject></svg>`, nil)
		if got, _ := styleByID(t, styles, "fo").Get("display"); got != tt.want {
			t.Errorf("display:%s of a foreignObject computes to %q, want %q", tt.specified, got, tt.want)
		}
	}
}

// An <svg> directly in a <foreignObject> is an outermost one, which honors
// position (SVGElement::IsOutermostSVGSVGElement, core/svg/
// svg_element.cc:116-140 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAdjustStyleForSvgElement_SVGInForeignObject(t *testing.T) {
	styles := cascadeHTML(t, `<style>svg { position: relative }</style>
	<svg><svg id="nested"></svg><foreignObject><svg id="outermost"></svg></foreignObject></svg>`, nil)
	for id, want := range map[string]string{"nested": "static", "outermost": "relative"} {
		if got, _ := styleByID(t, styles, id).Get("position"); got != want {
			t.Errorf("position of the %s svg = %q, want %q", id, got, want)
		}
	}
}

// TestAdjustComputedStyle_LineClamp: a vertical -webkit-box with a
// -webkit-line-clamp computes to flow-root, a -webkit-inline-box to
// inline-block, after the changes for its layout parent, and only these have a
// line clamp (StyleAdjuster::AdjustStyleForDisplay, css/resolver/
// style_adjuster.cc:850-862, and ComputedStyle::HasLineClamp, style/
// computed_style.h:646-651, @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestAdjustComputedStyle_LineClamp(t *testing.T) {
	styles := cascadeHTML(t, `<!DOCTYPE html>
<style>
.box { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2 }
.inline-box { display: -webkit-inline-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2 }
</style>
<div id="box" class="box">a</div>
<div id="inline-box" class="inline-box">a</div>
<div id="float" class="inline-box" style="float:left">a</div>
<div style="display:flex"><div id="item" class="box">a</div><div id="inline-item" class="inline-box">a</div></div>
<ruby>a<rt><div id="in-rt" class="box">a</div></rt></ruby>
<div id="block-axis" class="box" style="-webkit-box-orient:block-axis">a</div>
<div id="upper-case" class="box" style="display:-WEBKIT-BOX;-webkit-box-orient:VERTICAL">a</div>
<div id="horizontal" class="box" style="-webkit-box-orient:horizontal">a</div>
<div id="inline-axis" class="box" style="-webkit-box-orient:inline-axis">a</div>
<div id="no-orient" style="display:-webkit-box;-webkit-line-clamp:2">a</div>
<div id="no-clamp" class="box" style="-webkit-line-clamp:none">a</div>
<div id="inline-no-clamp" class="inline-box" style="-webkit-line-clamp:none">a</div>
<div style="display:flex"><div id="item-no-clamp" class="inline-box" style="-webkit-line-clamp:none">a</div></div>
<ruby>a<rt><div id="in-rt-no-clamp" class="box" style="-webkit-line-clamp:none">a</div></rt></ruby>
<div id="flex" class="box" style="display:flex">a</div>
<div id="flow-root" class="box" style="display:flow-root">a</div>
<div id="none" class="box" style="display:none">a</div>
`, nil)
	cases := []struct {
		id      string
		display string
		clamp   bool
	}{
		{"box", "flow-root", true},
		{"inline-box", "inline-block", true},
		{"float", "flow-root", true},
		{"item", "flow-root", true},
		{"inline-item", "flow-root", true},
		{"in-rt", "inline-block", true},
		{"block-axis", "flow-root", true},
		{"upper-case", "flow-root", true},
		{"horizontal", "-webkit-box", false},
		{"inline-axis", "-webkit-box", false},
		{"no-orient", "-webkit-box", false},
		{"no-clamp", "-webkit-box", false},
		{"inline-no-clamp", "-webkit-inline-box", false},
		{"item-no-clamp", "-webkit-box", false},
		{"in-rt-no-clamp", "-webkit-inline-box", false},
		{"flex", "flex", false},
		{"flow-root", "flow-root", false},
		{"none", "none", false},
	}
	for _, c := range cases {
		s := styleByID(t, styles, c.id)
		if got, _ := s.Get("display"); got != c.display || s.HasLineClamp() != c.clamp {
			t.Errorf("#%s: display %q, HasLineClamp %v, want %q, %v", c.id, got, s.HasLineClamp(), c.display, c.clamp)
		}
	}

	// A clone keeps the clamp; an anonymous box does not have it, nor a style
	// adjusted again without a -webkit-box.
	box := styleByID(t, styles, "box")
	if !box.Clone().HasLineClamp() {
		t.Error("clone of #box: HasLineClamp = false, want true")
	}
	if CreateAnonymousStyleWithDisplay(box, "block").HasLineClamp() {
		t.Error("anonymous box in #box: HasLineClamp = true, want false")
	}
	again := box.Clone()
	again.Set("display", "block")
	AdjustComputedStyle(nil, again, nil)
	if again.HasLineClamp() {
		t.Error("#box adjusted again as a block: HasLineClamp = true, want false")
	}
}
