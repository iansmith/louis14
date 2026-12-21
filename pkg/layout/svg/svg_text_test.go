package svg

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// expectOneFragment lays svgText out and checks that it is one fragment
// holding text, its baseline starting at (x, y).
func expectOneFragment(t *testing.T, svgText *SVGText, text string, x, y float64) {
	t.Helper()
	svgText.Layout(fakeTextMeasurer{})
	if len(svgText.Fragments) != 1 {
		t.Fatalf("%d fragments, want 1", len(svgText.Fragments))
	}
	if f := svgText.Fragments[0]; f.Text != text || f.X != x || f.Y != y {
		t.Errorf("fragment = %q at (%v,%v), want %q at (%v,%v)", f.Text, f.X, f.Y, text, x, y)
	}
}

// TestBuildSVGTree_Text confirms BuildSVGTree routes `<text>` to
// SVGText (not the generic SVGContainer fallback) and resolves its
// x/y attributes plus direct text-node content. Mirrors the LOU-345
// confirmed-root-cause scenario: `<text x="20" y="20">Text to
// select</text>` inside an `<svg>` — before this ticket, BuildSVGTree
// had no `case "text":` at all, so the tag fell through to
// NewSVGContainer, whose SVGChildren() recursion never sees the text
// node (SVGChildren filters to ElementNode only), producing a
// childless, contentless container.
func TestBuildSVGTree_Text(t *testing.T) {
	text := &fakeAdapter{
		tag:   "text",
		attrs: map[string]string{"x": "20", "y": "20"},
		text:  "Text to select",
	}
	lengthCtx := NewSVGLengthContext(geometry.SizeF{Width: 100, Height: 60})
	node := BuildSVGTree(text, lengthCtx, nil)

	svgText, ok := node.(*SVGText)
	if !ok {
		t.Fatalf("BuildSVGTree(<text>) type = %T, want *SVGText", node)
	}
	expectOneFragment(t, svgText, "Text to select", 20, 20)
	if svgText.TagName != "text" {
		t.Errorf("TagName = %q, want %q", svgText.TagName, "text")
	}
}

// TestBuildSVGTree_Text_DefaultsXY confirms missing x/y attributes
// resolve to 0 per SVG 1.1 §10.5 (the `<text>` x/y default value).
func TestBuildSVGTree_Text_DefaultsXY(t *testing.T) {
	text := &fakeAdapter{tag: "text", text: "hi"}
	lengthCtx := NewSVGLengthContext(geometry.SizeF{Width: 100, Height: 60})
	node := BuildSVGTree(text, lengthCtx, nil)

	svgText, ok := node.(*SVGText)
	if !ok {
		t.Fatalf("BuildSVGTree(<text>) type = %T, want *SVGText", node)
	}
	expectOneFragment(t, svgText, "hi", 0, 0)
}

// TestBuildSVGRoot_Text_ViaResourceAwareDispatch confirms
// buildSVGTreeWithResources (the resource-aware variant BuildSVGRoot
// actually calls) also dispatches `<text>` to SVGText — the ticket's
// root-cause investigation found BuildSVGTree AND
// buildSVGTreeWithResources both need the new case (they're separate
// dispatch switches).
func TestBuildSVGRoot_Text_ViaResourceAwareDispatch(t *testing.T) {
	text := &fakeAdapter{
		tag:   "text",
		attrs: map[string]string{"x": "20", "y": "20"},
		text:  "Text to select",
	}
	svgElt := &fakeAdapter{tag: "svg", children: []*fakeAdapter{text}}
	root := BuildSVGRoot(svgElt, geometry.SizeF{Width: 100, Height: 60}, nil)
	if len(root.Children) != 1 {
		t.Fatalf("root.Children len = %d, want 1", len(root.Children))
	}
	svgText, ok := root.Children[0].(*SVGText)
	if !ok {
		t.Fatalf("root.Children[0] type = %T, want *SVGText", root.Children[0])
	}
	expectOneFragment(t, svgText, "Text to select", 20, 20)
}

// TestBuildSVGTree_TextWithFilter_FallsBackToContainer reproduces the
// svg-visibility-hidden-element-with-filter-003.html regression: a
// `<text filter="url(#id)">` must fall back to SVGContainer too,
// because svgTextPainter (pkg/render/svg_text_painter.go) has no SVG
// filter-graph dispatch — only SVGContainer's paint path
// (trySVGFilterDispatch) applies `<filter>` presentation
// properties, and it does so even for a childless/empty container
// (e.g. a `<feFlood>`-only filter that produces its own output
// regardless of source content), which is exactly what this WPT test
// exercises: a hidden `<text>` whose filter output must still render.
func TestBuildSVGTree_TextWithFilter_FallsBackToContainer(t *testing.T) {
	text := &fakeAdapter{
		tag:   "text",
		attrs: map[string]string{"filter": "url(#myfilter)"},
		text:  "SVGText",
	}
	lengthCtx := NewSVGLengthContext(geometry.SizeF{Width: 100, Height: 60})
	styleResolver := func(elt ElementAdapter) *css.Style {
		s := css.NewStyle()
		s.Set("filter", "url(#myfilter)")
		return s
	}
	node := BuildSVGTree(text, lengthCtx, styleResolver)

	if _, ok := node.(*SVGText); ok {
		t.Fatalf("BuildSVGTree(<text filter=...>) type = *SVGText, want *SVGContainer (fallback)")
	}
	if _, ok := node.(*SVGContainer); !ok {
		t.Fatalf("BuildSVGTree(<text filter=...>) type = %T, want *SVGContainer", node)
	}
}
