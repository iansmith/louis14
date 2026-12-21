package css

import (
	"testing"

	"louis14/pkg/html"
)

// styleUsePage styles a page after its <use> elements got their instances,
// and returns the instance root of #u.
func styleUsePage(t *testing.T, page string) (*shadowStyleTest, *html.Node) {
	t.Helper()
	doc, err := html.Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	doc.UpdateUseShadowTreesIfNeeded()
	s := &shadowStyleTest{t: t, doc: doc, styles: ApplyStylesToDocument(doc, 800, 600)}
	return s, s.node("u").InstanceRoot()
}

// An instance takes the rules of the tree its original is in
// (ScopedResolverFor, core/css/resolver/style_resolver.cc:659-672 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), where its parent element is the
// <use> (ParentElement, core/css/selector_checker.cc:396-405 @ the same SHA),
// not the original's.
func TestUseInstanceMatchesDocumentRules(t *testing.T) {
	const svg = `<svg><defs><g id="g"><rect/><rect/></g></defs><use id="u" class="u" href="#g"/></svg>`
	for _, c := range []struct {
		selector string
		want     [2]bool // the first and second <rect> of the instance
	}{
		{"rect", [2]bool{true, true}},
		{"rect:nth-of-type(2)", [2]bool{false, true}},
		{"#g rect", [2]bool{true, true}},
		{".u rect", [2]bool{true, true}},
		{"use > g > rect", [2]bool{true, true}},
		{"defs rect", [2]bool{false, false}},
		{"@scope (.u) { rect", [2]bool{true, true}},
		{"@scope (defs) { rect", [2]bool{false, false}},
	} {
		rule := c.selector + " { fill: green }"
		if c.selector[0] == '@' {
			rule += " }"
		}
		s, instance := styleUsePage(t, `<style>`+rule+`</style>`+svg)
		for i, rect := range instance.Children {
			fill, _ := s.styles[rect].Get("fill")
			if got := fill == "green"; got != c.want[i] {
				t.Errorf("%s: <rect> %d of the instance matches: %v, want %v", rule, i+1, got, c.want[i])
			}
		}
	}
}

func TestUseInstanceInheritsFromUse(t *testing.T) {
	s, instance := styleUsePage(t, `<svg><defs fill="red"><rect id="r"/></defs><use id="u" href="#r" fill="green" opacity="0.5"/></svg>`)
	style := s.styles[instance]
	if style == nil {
		t.Fatal("the instance has no style")
	}
	if fill, _ := style.Get("fill"); fill != "green" {
		t.Errorf("fill is %q, want the <use>'s green", fill)
	}
	if opacity, ok := style.Get("opacity"); ok {
		t.Errorf("opacity %q is inherited", opacity)
	}
}

// The x and y attributes of a <use> are presentation attributes
// (SVGUseElement::CollectExtraStyleForPresentationAttribute,
// core/svg/svg_use_element.cc:696-702 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestUsePositionIsStyle(t *testing.T) {
	s, _ := styleUsePage(t, `<style>.y { y: 9px }</style><svg><use id="u" x="5" y="1em" width="7"/><use id="v" class="y" y="3"/></svg>`)
	s.want("u", "x", "5px")
	s.want("u", "y", "1em")
	s.want("v", "y", "9px")
	if width, ok := s.styles[s.node("u")].Get("width"); ok {
		t.Errorf("width is %q, want none", width)
	}
}

// The copy of an <svg> is never an outermost <svg>
// (SVGElement::IsOutermostSVGSVGElement, core/svg/svg_element.cc:116-140 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): its display may stay contents.
func TestUseInstanceSVGIsNotOutermost(t *testing.T) {
	s, instance := styleUsePage(t, `<svg><svg id="s" style="display: contents"/><use id="u" href="#s"/></svg>`)
	if got := s.styles[instance].GetDisplay(); got != DisplayContents {
		t.Errorf("display is %v, want contents", got)
	}
}
