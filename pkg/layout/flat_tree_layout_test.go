package layout

import (
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/layout/svg"
	"louis14/pkg/text"
)

// parseShadowPage parses page and attaches to each host of shadows, by its
// id and in order, an open shadow root holding the given markup. A host may
// be in a shadow tree attached before it.
func parseShadowPage(t *testing.T, page string, shadows ...[2]string) *html.Document {
	t.Helper()
	doc, err := html.Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	for _, shadow := range shadows {
		root, message := doc.AttachShadow(elementByIDInAnyScope(t, doc, shadow[0]), html.ShadowRootInit{Mode: "open"})
		if message != "" {
			t.Fatalf("AttachShadow(#%s): %s", shadow[0], message)
		}
		nodes, err := html.ParseFragment(shadow[1])
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range nodes {
			root.RootNode().AddChild(n)
		}
	}
	doc.UpdateActiveStyleSheets()
	return doc
}

// elementByIDInAnyScope returns the element with the id in the document or
// in one of its shadow trees.
func elementByIDInAnyScope(t *testing.T, doc *html.Document, id string) *html.Node {
	t.Helper()
	if n := doc.Root.ElementByID(id); n != nil {
		return n
	}
	for _, root := range doc.ShadowRoots() {
		if n := root.GetElementByID(id); n != nil {
			return n
		}
	}
	t.Fatalf("no element with id %q", id)
	return nil
}

// layoutTreeOfShadowPage returns the layout tree of the <body> of
// parseShadowPage's document: "tag(children)" for an element and its text
// for a text node, white space and anonymous boxes left out.
func layoutTreeOfShadowPage(t *testing.T, page string, shadows ...[2]string) string {
	t.Helper()
	return dumpLayoutTree(shadowPageLayoutRoot(t, page, shadows...).Children())
}

// shadowPageLayoutRoot returns the layout tree of the <body> of
// parseShadowPage's document.
func shadowPageLayoutRoot(t *testing.T, page string, shadows ...[2]string) *LayoutInputNode {
	t.Helper()
	doc := parseShadowPage(t, page, shadows...)
	return layoutTreeOf(doc, findDOMElement(doc.Root, byTag("body")), text.FontConfig{})
}

// layoutTreeOf returns the layout tree of node, styled as doc's stylesheets
// say, with the fonts of fonts.
func layoutTreeOf(doc *html.Document, node *html.Node, fonts text.FontConfig) *LayoutInputNode {
	builder := &LayoutTreeBuilder{
		styles:        css.ApplyStylesToDocument(doc, 800, 600),
		stylesheets:   css.ActiveDocumentStylesheets(doc, 800, 600),
		viewportWidth: 800, viewportHeight: 600,
		fontConfig: fonts,
	}
	return builder.BuildLayoutTree(node)
}

func dumpLayoutTree(nodes []*LayoutInputNode) string {
	var parts []string
	for _, n := range nodes {
		children := dumpLayoutTree(n.Children())
		switch {
		case n.IsText():
			parts = append(parts, strings.TrimSpace(n.DOMNode.Text))
		case n.DOMNode != nil:
			parts = append(parts, n.DOMNode.TagName+"("+children+")")
		default:
			parts = append(parts, children)
		}
	}
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), "|")
}

// Boxes are built from the flat tree: a host's box holds its shadow tree, a
// slot's its assigned nodes, and a host's child that no slot takes has none
// (Element::AttachLayoutTree, core/dom/element.cc:4706-4718 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestBoxesFollowTheFlatTree(t *testing.T) {
	for _, c := range []struct {
		name, page string
		shadows    [][2]string
		want       string
	}{
		{"shadow tree for light children",
			`<div id="host"><b>light</b></div>`,
			[][2]string{{"host", `<i>shadow</i>`}},
			"div(i(shadow))"},
		{"slot takes its nodes, the rest have no box",
			`<div id="host"><b slot="s">one</b><u>two</u></div>`,
			[][2]string{{"host", `<i>shadow</i><slot name="s"></slot>`}},
			"div(i(shadow)|b(one))"},
		{"fallback content",
			`<div id="host"></div>`,
			[][2]string{{"host", `<slot><i>fallback</i></slot>`}},
			"div(i(fallback))"},
		{"inline slot has a box",
			`<div id="host"><b>one</b></div>`,
			[][2]string{{"host", `<slot style="display: inline"></slot>`}},
			"div(slot(b(one)))"},
		{"display: contents host",
			`<div><span id="host" style="display: contents"><b>light</b></span><i>after</i></div>`,
			[][2]string{{"host", `<u>shadow</u>`}},
			"div(u(shadow)|i(after))"},
		{"::before and ::after of the host",
			`<style>#host::before { content: "x" } #host::after { content: "y" }</style><div id="host"><b>light</b></div>`,
			[][2]string{{"host", `<i>shadow</i>`}},
			"div(::before(x)|i(shadow)|::after(y))"},
		{"nested hosts",
			`<div id="host"><div id="inner">light</div></div>`,
			[][2]string{{"host", `<slot></slot>`}, {"inner", `<i>deep</i><slot></slot>`}},
			"div(div(i(deep)|light))"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := layoutTreeOfShadowPage(t, c.page, c.shadows...); got != c.want {
				t.Errorf("the tree is %s, want %s", got, c.want)
			}
		})
	}
}

// Counters and list items are counted along the flat tree
// (LayoutTreeBuilderTraversal in CountersAttachmentContext,
// core/css/counters_attachment_context.cc:24-31, :138-184, :505-506, and in
// ListItemOrdinal, core/html/list_item_ordinal.cc:84-145, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCountersFollowTheFlatTree(t *testing.T) {
	const items = `<style>#host { counter-reset: c } p { counter-increment: c } p::before { content: counter(c) }
		ol { list-style-position: inside } </style>`
	for _, c := range []struct {
		name, page string
		shadow     string
		want       string
	}{
		// The slots show the light children in another order than the DOM's.
		{"counter()",
			items + `<div id="host"><p slot="b">B</p><p slot="a">A</p></div>`,
			`<slot name="a"></slot><slot name="b"></slot>`,
			"div(p(::before(1)|A)|p(::before(2)|B))"},
		// The two resets are layout siblings, whatever slot each is in
		// (LayoutParentElement skips display: contents).
		{"counters() of siblings in two slots",
			`<style>p { counter-reset: d 1 } p::before { content: counters(d, ".") }</style>
				<div id="host"><p slot="a">A</p><p slot="b">B</p></div>`,
			`<slot name="a"></slot><slot name="b"></slot>`,
			"div(p(::before(1)|A)|p(::before(1)|B))"},
		{"reversed counter",
			items + `<div id="host" style="counter-reset: reversed(c)"><p slot="b" style="counter-increment: c -1">B</p><p style="counter-increment: c -1">none</p><p slot="a" style="counter-increment: c -1">A</p></div>`,
			`<slot name="a"></slot><slot name="b"></slot>`,
			"div(p(::before(2)|A)|p(::before(1)|B))"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := layoutTreeOfShadowPage(t, c.page, [2]string{"host", c.shadow}); got != c.want {
				t.Errorf("the tree is %s, want %s", got, c.want)
			}
		})
	}
}

// The node of a text's box is the element the text is in in the flat tree,
// whose style and decorations it is painted with.
func TestTextBoxNodeIsTheFlatTreeParent(t *testing.T) {
	for _, c := range []struct{ name, page, shadow, wantTag string }{
		{"text of a shadow tree", `<div id="host"></div>`, `text`, "div"},
		{"text in a slot", `<div id="host">text</div>`, `<b><slot style="display: inline"></slot></b>`, "slot"},
		// The text after a ::first-letter is in a node of the layout tree
		// builder's, which is no child of the host's.
		{"text after a first letter", `<style>#host::first-letter { color: red }</style><div id="host"></div>`, `atext`, "div"},
		{"justified text", `<div id="host" style="width: 80px; text-align: justify"></div>`, `text text text`, "div"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := parseShadowPage(t, c.page, [2]string{"host", c.shadow})
			text := 0
			var visit func(b *Box)
			visit = func(b *Box) {
				if strings.Contains(b.Text, "text") {
					text++
					if b.Node == nil || b.Node.TagName != c.wantTag {
						t.Errorf("the node of %q is %+v, want the <%s>", b.Text, b.Node, c.wantTag)
					}
				}
				for _, child := range b.Children {
					visit(child)
				}
			}
			visit(NewLayoutEngine(800, 600).Layout(doc)[0])
			if text == 0 {
				t.Error("no box shows the text")
			}
		})
	}
}

// An <svg> finds the resources of its own tree scope (a resource's target is
// LocalSVGResource's TreeScope::getElementById, core/svg/svg_resource.cc:196
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSVGResourcesAreOfTheTreeScope(t *testing.T) {
	doc := parseShadowPage(t,
		`<svg id="light"><linearGradient id="a"></linearGradient><linearGradient id="b"></linearGradient></svg><div id="host"></div>`,
		[2]string{"host", `<svg id="shadow"><linearGradient id="a"></linearGradient><linearGradient id="c"></linearGradient></svg>`})
	root := NewLayoutEngine(800, 600).Layout(doc)[0]
	for id, want := range map[string]string{"light": "ab", "shadow": "ac"} {
		box := findBox(root, byID(id))
		if box == nil {
			t.Fatalf("no box for <svg id=%s>", id)
		}
		resources := box.LayoutNode.SVGRoot.(*svg.SVGRoot).Resources
		got := ""
		for _, name := range []string{"a", "b", "c"} {
			if _, ok := resources.Lookup(name); ok {
				got += name
			}
		}
		if got != want {
			t.Errorf("<svg id=%s> has the resources %q, want %q", id, got, want)
		}
	}
}

// A slot's nodes are content of the ruby base it is in.
func TestRubyStandaloneFormsBaseOfASlot(t *testing.T) {
	doc := parseShadowPage(t, `<div id="host">text</div>`, [2]string{"host", `<rb><slot></slot></rb>`})
	doc.RecalcSlotAssignments()
	if rb := doc.ShadowRoots()[0].RootNode().Children[0]; !rubyStandaloneFormsBase(rb) {
		t.Error("an <rb> whose slot takes text forms no base")
	}
}

// The rules of a shadow tree's sheets make pseudo-elements in a page whose
// document has no sheet.
func TestPseudoElementsOfAShadowTreeAlone(t *testing.T) {
	got := layoutTreeOfShadowPage(t, `<body><div id=host></div></body>`, [2]string{"host", `<style>
		p::before { content: "before" }
		b { display: block } b::first-letter { color: red }
		li { list-style-position: inside } li::marker { content: "marker" }
		div { overflow: scroll }
		div::scroll-button(right) { content: "button" }
	</style><p>text</p><b>text</b><ul><li>item</li></ul><div>scroller</div>`})
	for _, want := range []string{"::before(before)", "b(::first-letter(t)|ext)", "marker", "(button)"} {
		if !strings.Contains(got, want) {
			t.Errorf("the layout tree has no %s: %s", want, got)
		}
	}
}
