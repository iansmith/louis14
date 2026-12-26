package svg

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
)

// Every Blink reference in this file is under core/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// fakeTextMeasurer gives every code point an advance of 10 and every font
// an ascent of 8 and a descent of 2.
type fakeTextMeasurer struct{}

func (fakeTextMeasurer) Advance(text string, _ *css.Style) float64 {
	return 10 * float64(utf8.RuneCountInString(text))
}
func (fakeTextMeasurer) FontHeight(*css.Style) (ascent, descent float64) { return 8, 2 }

// fakeStyles resolves the style of each fakeAdapter from its "style"
// attribute, a declaration list.
func fakeStyles(elt ElementAdapter) *css.Style {
	decls, _ := elt.Attribute("style")
	return css.ParseInlineStyle(decls, nil)
}

// wantFragment is the text and baseline start of one fragment.
type wantFragment struct {
	text string
	x, y float64
}

// layoutFakeText builds the SVGText of text, with the styles fakeStyles
// gives, lays it out with fakeTextMeasurer and checks its fragments.
func layoutFakeText(t *testing.T, text *fakeAdapter, want ...wantFragment) *SVGText {
	t.Helper()
	lengthCtx := NewSVGLengthContext(geometry.SizeF{Width: 100, Height: 60})
	svgText := NewSVGText(text, lengthCtx, fakeStyles)
	if svgText == nil {
		t.Fatalf("NewSVGText = nil, want an SVGText with %d fragments", len(want))
	}
	svgText.Layout(fakeTextMeasurer{})
	if len(svgText.Fragments) != len(want) {
		t.Fatalf("fragments = %+v, want %+v", svgText.Fragments, want)
	}
	for i, w := range want {
		got := svgText.Fragments[i]
		if got.Text != w.text || got.X != w.x || got.Y != w.y {
			t.Errorf("fragment %d = %q at (%v,%v), want %q at (%v,%v)", i, got.Text, got.X, got.Y, w.text, w.x, w.y)
		}
	}
	return svgText
}

func fakeTextElement(attrs map[string]string, nodes ...SVGChildNode) *fakeAdapter {
	return &fakeAdapter{tag: "text", attrs: attrs, nodes: nodes}
}

func fakeTSpan(attrs map[string]string, nodes ...SVGChildNode) SVGChildNode {
	return fakeInline("tspan", attrs, nodes...)
}

func fakeInline(tag string, attrs map[string]string, nodes ...SVGChildNode) SVGChildNode {
	return fakeElement(&fakeAdapter{tag: tag, attrs: attrs, nodes: nodes})
}

// The case of css-display/display-contents-svg-elements: a display:contents
// <tspan> has no layout object, so no inline item and no frame for its dx
// (layout/svg/svg_text_layout_attributes_builder.cc:264-266), and its text
// is a child of the <text>'s inline formatting context, with a style
// inherited from the <tspan> (dom/layout_tree_builder.cc:151-163, :187-190).
func TestSVGText_DisplayContentsTSpan(t *testing.T) {
	tspan := fakeTSpan(map[string]string{"dx": "2000", "style": "display:contents;fill:green"}, fakeText("A"))
	svgText := layoutFakeText(t, fakeTextElement(map[string]string{"x": "10", "y": "20"}, tspan),
		wantFragment{"A", 10, 20})
	if fill, _ := svgText.Fragments[0].Style.Get("fill"); fill != "green" {
		t.Errorf("fragment fill = %q, want the <tspan>'s green", fill)
	}
}

// Each text node is an inline item of its own, and the line breaker ends an
// item result at the end of every item (layout/inline/line_breaker.cc:
// 1512-1528): the <tspan>'s text and the <text>'s are two fragments, one
// after the other on the line.
func TestSVGText_TSpanThenText(t *testing.T) {
	layoutFakeText(t, fakeTextElement(nil, fakeTSpan(nil, fakeText("A")), fakeText(" B")),
		wantFragment{"A", 0, 0}, wantFragment{" B", 10, 0})
}

// An x on a <tspan> moves the current text position, and the text after the
// <tspan> goes on from there (SvgTextLayoutAlgorithm::AdjustPositionsXY,
// layout/svg/svg_text_layout_algorithm.cc:425-497).
func TestSVGText_TSpanX(t *testing.T) {
	layoutFakeText(t, fakeTextElement(nil, fakeText("a"), fakeTSpan(map[string]string{"x": "50"}, fakeText("b")), fakeText("c")),
		wantFragment{"a", 0, 0}, wantFragment{"b", 50, 0}, wantFragment{"c", 60, 0})
}

// A text item is cut before every character that has an x, y, dx or
// dy (LineBreaker::ShouldCreateNewSvgSegment, line_breaker.cc:
// 1581-1601), dx and dy add up along the line and an x or y restarts them
// (AdjustPositionsDxDy, svg_text_layout_algorithm.cc:194-237).
func TestSVGText_PositionLists(t *testing.T) {
	layoutFakeText(t, fakeTextElement(map[string]string{"x": "10 50", "y": "20", "dx": "5"},
		fakeText("abc"), fakeTSpan(map[string]string{"dy": "3"}, fakeText("d"))),
		wantFragment{"a", 15, 20}, wantFragment{"bc", 50, 20}, wantFragment{"d", 70, 23})
}

// White space collapses across the text nodes of the <text>: the spaces
// before the first character and after the last go, and a space after a
// space goes whatever elements lie between them
// (InlineItemsBuilder::AppendCollapseWhitespace, layout/inline/
// inline_items_builder.cc:802-905, and ExitBlock's
// RemoveTrailingCollapsibleSpaceIfExists, :1640-1646). Tab, LF and CR are
// spaces (layout/svg/layout_svg_inline_text.cc:46-55).
func TestSVGText_CollapsesWhiteSpaceAcrossNodes(t *testing.T) {
	svgText := layoutFakeText(t, fakeTextElement(nil,
		fakeText("\n "), fakeTSpan(nil, fakeText(" A\t")), fakeText(" "), fakeTSpan(nil, fakeText("B")), fakeText(" ")),
		wantFragment{"A ", 0, 0}, wantFragment{"B", 20, 0})
	if svgText.TextContent != "A B" {
		t.Errorf("text content = %q, want %q", svgText.TextContent, "A B")
	}
}

// A text whose style preserves white space keeps every space of the text
// as it was written, which a parsed text node holds beside the text the
// parser collapsed (SVGChildNode.RawText).
func TestSVGText_PreservesWhiteSpace(t *testing.T) {
	parsed := SVGChildNode{Text: " a b ", RawText: " a  b\n"}
	// fakeStyles does not inherit, so the <tspan> has the property too.
	pre := map[string]string{"style": "white-space:pre"}
	layoutFakeText(t, fakeTextElement(pre, parsed, fakeTSpan(pre, fakeText(" c "))),
		wantFragment{" a  b ", 0, 0}, wantFragment{" c ", 60, 0})
	layoutFakeText(t, fakeTextElement(nil, parsed), wantFragment{"a b", 0, 0})
}

// A fragment's node offsets are into the text the parser collapsed, which a
// selection's are too, also when it shows the text as it was written.
func TestSVGText_NodeOffsetsOfPreservedText(t *testing.T) {
	pre := map[string]string{"style": "white-space:pre"}
	for _, c := range []struct {
		text, raw string
		want      []int
	}{
		{"a b", "a    b", []int{0, 1, 1, 1, 1, 2, 3}},
		{" a b ", " a \n b\n", []int{0, 1, 2, 2, 2, 3, 4, 5}},
		{"ab", "ab", []int{0, 1, 2}},
		// Data set by a script, or parsed in a <pre>, is not collapsed.
		{"a  b", "a  b", []int{0, 1, 2, 3, 4}},
		// " &#32;" is collapsed before the reference is replaced.
		{"a  b", "a   b", []int{0, 1, 2, 2, 3, 4}},
	} {
		svgText := layoutFakeText(t, fakeTextElement(pre, SVGChildNode{Text: c.text, RawText: c.raw}),
			wantFragment{strings.ReplaceAll(c.raw, "\n", " "), 0, 0})
		if got := svgText.Fragments[0].NodeOffsets; !slices.Equal(got, c.want) {
			t.Errorf("node offsets of %q = %v, want %v", c.raw, got, c.want)
		}
	}
}

// An <a> in a <text> is an SVG inline (SVGAElement::CreateLayoutObject,
// svg/svg_a_element.cc:111-117): its text is part of the line. Any other
// element is not a child a text content element takes
// (LayoutSVGText::IsChildAllowed, layout/svg/layout_svg_text.cc:96-101;
// LayoutSVGInline::IsChildAllowed, layout_svg_inline.cc:37-60), nor is a
// display:none <tspan>.
func TestSVGText_InlineChildren(t *testing.T) {
	a := fakeElement(&fakeAdapter{tag: "a", nodes: []SVGChildNode{fakeText("b"), fakeTSpan(map[string]string{"x": "40"}, fakeText("c"))}})
	title := fakeElement(&fakeAdapter{tag: "title", nodes: []SVGChildNode{fakeText("T")}})
	hidden := fakeTSpan(map[string]string{"style": "display:none"}, fakeText("H"))
	layoutFakeText(t, fakeTextElement(nil, fakeText("a"), title, a, hidden, fakeText("d")),
		wantFragment{"a", 0, 0}, wantFragment{"b", 10, 0}, wantFragment{"c", 40, 0}, wantFragment{"d", 50, 0})
}

// The object bounding box unites the fragments' boxes, each its inline
// size by its font's ascent and descent around its baseline
// (SvgTextLayoutAlgorithm::WriteBackToFragmentItems,
// svg_text_layout_algorithm.cc:819-885; LayoutSVGText::ObjectBoundingBox,
// layout_svg_text.cc:285-310).
func TestSVGText_ObjectBoundingBoxUnitesFragments(t *testing.T) {
	svgText := layoutFakeText(t, fakeTextElement(map[string]string{"x": "10", "y": "20"},
		fakeText("ab"), fakeTSpan(map[string]string{"x": "50", "y": "40"}, fakeText("c"))),
		wantFragment{"ab", 10, 20}, wantFragment{"c", 50, 40})
	if got, want := svgText.ObjectBoundingBox(), geometry.NewRectF(10, 12, 50, 30); got != want {
		t.Errorf("ObjectBoundingBox = %+v, want %+v", got, want)
	}
}

// A <tspan> whose parent is not a text content element has no layout
// object (SVGTSpanElement::LayoutObjectIsNeeded, svg/
// svg_tspan_element.cc:38-46).
func TestBuildSVGTree_TSpanOutsideTextBuildsNothing(t *testing.T) {
	g := &fakeAdapter{tag: "g", nodes: []SVGChildNode{fakeTSpan(nil, fakeText("A"))}}
	lengthCtx := NewSVGLengthContext(geometry.SizeF{Width: 100, Height: 60})
	for name, node := range map[string]SVGNode{
		"BuildSVGTree": BuildSVGTree(g, lengthCtx, nil),
		"BuildSVGRoot": BuildSVGRoot(&fakeAdapter{tag: "svg", nodes: []SVGChildNode{fakeElement(g)}}, geometry.SizeF{Width: 100, Height: 60}, nil).Children[0],
	} {
		container, ok := node.(*SVGContainer)
		if !ok {
			t.Fatalf("%s(<g>) = %T, want *SVGContainer", name, node)
		}
		if n := len(container.Children); n != 0 {
			t.Errorf("%s: <g><tspan> has %d children, want none", name, n)
		}
	}
}

// A text item is cut between glyph clusters only (SplitTextIntoSegments,
// line_breaker.cc:1535-1557), and a rotate, which is not painted, cuts
// nothing.
func TestSVGText_KeepsClustersWhole(t *testing.T) {
	layoutFakeText(t, fakeTextElement(map[string]string{"x": "10 20 30"}, fakeText("e\u0301bcd")),
		wantFragment{"e\u0301", 10, 0}, wantFragment{"bcd", 30, 0})
	layoutFakeText(t, fakeTextElement(map[string]string{"rotate": "0"}, fakeText("abc")), wantFragment{"abc", 0, 0})
}

// The children of a display:contents element attach to its layout parent
// (Element::AttachLayoutTree, dom/element.cc), so a <text> takes their text.
// A <tspan> in a <g> has no layout object even so: its DOM parent is not a
// text content element (SVGTSpanElement::LayoutObjectIsNeeded,
// svg/svg_tspan_element.cc:38-46).
func TestSVGText_DisplayContentsGroup(t *testing.T) {
	group := func(style string) SVGChildNode {
		return fakeInline("g", map[string]string{"style": style}, fakeText("b"), fakeTSpan(nil, fakeText("c")))
	}
	layoutFakeText(t, fakeTextElement(nil, fakeText("a"), group("display:contents"), fakeText("d")),
		wantFragment{"a", 0, 0}, wantFragment{"b", 10, 0}, wantFragment{"d", 20, 0})
	layoutFakeText(t, fakeTextElement(nil, fakeText("a"), group(""), fakeText("d")),
		wantFragment{"a", 0, 0}, wantFragment{"d", 10, 0})
}

// An <a> under an <a> has no layout object, also when only a
// display:contents <tspan> is between them: the check is on the layout parent
// (LayoutSVGInline::IsChildAllowed, layout/svg/layout_svg_inline.cc:37-60).
func TestSVGText_NestedAnchors(t *testing.T) {
	anchor := func(nodes ...SVGChildNode) SVGChildNode {
		return fakeInline("a", nil, nodes...)
	}
	contents := map[string]string{"style": "display:contents"}
	layoutFakeText(t, fakeTextElement(nil, anchor(fakeText("x"), fakeTSpan(contents, anchor(fakeText("y"))))),
		wantFragment{"x", 0, 0})
	layoutFakeText(t, fakeTextElement(nil, anchor(fakeText("x"), fakeTSpan(nil, anchor(fakeText("y"))))),
		wantFragment{"x", 0, 0}, wantFragment{"y", 10, 0})
}

// no Blink analog: <textPath> is not ported, and a <text> that lays one out
// keeps the container with nothing to paint that it was before <tspan> was.
func TestBuildSVGTree_TextWithTextPathStaysAContainer(t *testing.T) {
	textPath := fakeInline("textpath", nil, fakeText("on a path"))
	lengthCtx := NewSVGLengthContext(geometry.SizeF{Width: 100, Height: 60})
	inAnchor := fakeInline("a", nil, textPath)
	for name, child := range map[string]SVGChildNode{"child": textPath, "in an <a>": inAnchor} {
		text := fakeTextElement(nil, fakeText("a"), child)
		container, ok := BuildSVGTree(text, lengthCtx, nil).(*SVGContainer)
		if !ok {
			t.Fatalf("%s: BuildSVGTree(<text> with a <textPath>) is not an *SVGContainer", name)
		}
		if container.TagName != "text" {
			t.Errorf("%s: container.TagName = %q, want %q", name, container.TagName, "text")
		}
	}
}

// A <textPath> has a layout object only as a displayed child of a <text> or
// an <a> (SVGTextPathElement::LayoutObjectIsNeeded,
// svg/svg_text_path_element.cc:118-124).
func TestSVGText_SkipsTextPathWithoutLayoutObject(t *testing.T) {
	textPath := func(attrs map[string]string) SVGChildNode {
		return fakeInline("textpath", attrs, fakeText("y"))
	}
	layoutFakeText(t, fakeTextElement(nil, fakeText("a"), textPath(map[string]string{"style": "display:none"})),
		wantFragment{"a", 0, 0})
	layoutFakeText(t, fakeTextElement(nil, fakeText("a"), fakeTSpan(nil, fakeText("b"), textPath(nil))),
		wantFragment{"a", 0, 0}, wantFragment{"b", 10, 0})
}

// An inline of a <text> that fails its conditional processing attributes has no
// layout object (SVGElement::LayoutObjectIsNeeded, svg/svg_element.cc:873-875),
// so neither has its text, and it takes no position of the <text>'s lists. A
// display:contents one has none anyway, and its text stays.
func TestSVGText_ConditionalProcessing(t *testing.T) {
	inline := func(tag, style string) SVGChildNode {
		return fakeInline(tag, map[string]string{"requiredextensions": "x", "style": style}, fakeText("B"))
	}
	for _, tag := range []string{"tspan", "a", "textpath"} {
		t.Run(tag, func(t *testing.T) {
			layoutFakeText(t, fakeTextElement(map[string]string{"x": "0 50", "y": "20"}, fakeText("A"), inline(tag, ""), fakeText("C")),
				wantFragment{"A", 0, 20}, wantFragment{"C", 50, 20})
		})
	}
	t.Run("display:contents", func(t *testing.T) {
		layoutFakeText(t, fakeTextElement(map[string]string{"x": "0 50", "y": "20"}, fakeText("A"), inline("tspan", "display:contents")),
			wantFragment{"A", 0, 20}, wantFragment{"B", 50, 20})
	})
}
