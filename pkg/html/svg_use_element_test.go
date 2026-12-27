package html

import (
	"testing"
)

// useTestDocument parses markup and brings its <use> elements' instance
// trees up to date.
func useTestDocument(t *testing.T, markup string) *Document {
	t.Helper()
	doc, err := Parse(markup)
	if err != nil {
		t.Fatal(err)
	}
	doc.UpdateUseShadowTreesIfNeeded()
	return doc
}

func instanceRootOf(t *testing.T, doc *Document, id string) *Node {
	t.Helper()
	use := doc.TreeScope().GetElementByID(id)
	if use == nil {
		t.Fatalf("no element %q", id)
	}
	return use.InstanceRoot()
}

// A <use> holds a copy of its target in a user-agent shadow tree
// (SVGUseElement::AttachShadowTree, core/svg/svg_use_element.cc:481-512 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestUseInstanceTree(t *testing.T) {
	doc := useTestDocument(t, `<svg><defs><text id="S" x="20" y="21"><tspan>a</tspan>b</text></defs><use id="u" href="#S"/></svg>`)
	target := doc.TreeScope().GetElementByID("S")
	use := doc.TreeScope().GetElementByID("u")
	instance := use.InstanceRoot()
	if instance == nil {
		t.Fatal("no instance")
	}
	if instance == target || instance.TagName != "text" || instance.NamespaceURI() != SVGNamespaceURI {
		t.Errorf("instance root is %q in %q, want a copy of the <text>", instance.TagName, instance.NamespaceURI())
	}
	if x, _ := instance.GetAttribute("x"); x != "20" {
		t.Errorf("instance x is %q, want 20", x)
	}
	if got := instance.Children[0].Children[0].Text + instance.Children[1].Text; got != "ab" {
		t.Errorf("instance text is %q, want ab", got)
	}
	if root := use.UserAgentShadowRoot(); root == nil || instance.ContainingShadowRoot() != root || len(root.RootNode().Children) != 1 {
		t.Error("the instance is not the only child of the <use>'s user-agent shadow root")
	}
	if instance.CorrespondingElement() != target || instance.Children[0].CorrespondingElement() != target.Children[0] {
		t.Error("the instances do not name their corresponding elements")
	}
	if !instance.Children[0].InUseShadowTree() || use.InUseShadowTree() || target.InUseShadowTree() {
		t.Error("InUseShadowTree is not true of the instances alone")
	}
	if got := instance.OriginatingTreeScope(); got != doc.TreeScope() {
		t.Error("an instance's originating scope is not its corresponding element's")
	}
	if got := doc.TreeScope().GetElementByID("S"); got != target {
		t.Error("the document finds the instance by id, not the original")
	}
	if len(use.Children) != 0 {
		t.Error("the instance is among the children of the <use>")
	}
}

func TestUseTargetReference(t *testing.T) {
	for _, c := range []struct{ name, use, want string }{
		{"href", `<use id="u" href="#a"/>`, "a"},
		{"xlink:href", `<use id="u" xlink:href="#b"/>`, "b"},
		{"href wins", `<use id="u" xlink:href="#b" href="#a"/>`, "a"},
		{"escaped", `<use id="u" href="#%C3%A9"/>`, "é"},
		{"no target", `<use id="u" href="#none"/>`, ""},
		{"empty fragment", `<use id="u" href="#"/>`, ""},
		{"no reference", `<use id="u"/>`, ""},
		{"another document", `<use id="u" href="other.svg#a"/>`, ""},
		{"not an SVG element", `<use id="u" href="#p"/>`, ""},
		{"not a template object", `<use id="u" href="#grad"/>`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := useTestDocument(t, `<p id="p">x</p><svg><rect id="a"/><rect id="b"/><rect id="é"/><linearGradient id="grad"/>`+c.use+`</svg>`)
			got := ""
			if instance := instanceRootOf(t, doc, "u"); instance != nil {
				got, _ = instance.GetAttribute("id")
			}
			if got != c.want {
				t.Errorf("instance of %q, want %q", got, c.want)
			}
		})
	}
}

// What cannot be used more than once is left out of the copy
// (IsDisallowedElement, core/svg/svg_use_element.cc:291-317 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestUseLeavesOutDisallowedElements(t *testing.T) {
	doc := useTestDocument(t, `<svg><g id="g"><linearGradient><stop/></linearGradient><rect id="r"/><foreignObject><p>x</p></foreignObject><circle id="c"/></g><use id="u" href="#g"/></svg>`)
	instance := instanceRootOf(t, doc, "u")
	if len(instance.Children) != 2 {
		t.Fatalf("the instance has %d children, want the <rect> and the <circle>", len(instance.Children))
	}
	for i, id := range []string{"r", "c"} {
		if instance.Children[i].CorrespondingElement() != doc.TreeScope().GetElementByID(id) {
			t.Errorf("child %d is not the instance of #%s", i, id)
		}
	}
}

func TestUseNested(t *testing.T) {
	doc := useTestDocument(t, `<svg><use id="outer" href="#g"/><g id="g"><use id="inner" href="#r"/></g><rect id="r"/></svg>`)
	nested := instanceRootOf(t, doc, "outer").Children[0]
	if !nested.IsSVGUseElement() {
		t.Fatal("the <use> in the target is not copied")
	}
	if instance := nested.InstanceRoot(); instance == nil || instance.CorrespondingElement() != doc.TreeScope().GetElementByID("r") {
		t.Error("the copied <use> has no instance of the <rect>")
	}
}

// A <use> that would contain itself gets no instance (HasCycleUseReferencing,
// core/svg/svg_use_element.cc:562-578 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestUseCycles(t *testing.T) {
	t.Run("itself", func(t *testing.T) {
		doc := useTestDocument(t, `<svg><use id="u" href="#u"/></svg>`)
		if instanceRootOf(t, doc, "u") != nil {
			t.Error("a <use> of itself has an instance")
		}
	})
	t.Run("an ancestor", func(t *testing.T) {
		doc := useTestDocument(t, `<svg><g id="g"><use id="u" href="#g"/></g></svg>`)
		if instanceRootOf(t, doc, "u") != nil {
			t.Error("a <use> of its ancestor has an instance")
		}
	})
	t.Run("two steps", func(t *testing.T) {
		doc := useTestDocument(t, `<svg><g id="a"><use id="ub" href="#b"/></g><g id="b"><use id="ua" href="#a"/></g></svg>`)
		// The copy of #b in the <use> under #a would copy #a.
		if nested := instanceRootOf(t, doc, "ub").Children[0]; nested.InstanceRoot() != nil {
			t.Error("the cycle is not cut at the second step")
		}
	})
}

// replaceInstance makes change, checks that an update then replaces the
// instance of the <use> "u", and returns the new one.
func replaceInstance(t *testing.T, doc *Document, what string, change func()) *Node {
	t.Helper()
	before := instanceRootOf(t, doc, "u")
	change()
	doc.UpdateUseShadowTreesIfNeeded()
	after := instanceRootOf(t, doc, "u")
	if after == before {
		t.Errorf("%s: the instance is kept", what)
	}
	if n := len(doc.TreeScope().GetElementByID("u").UserAgentShadowRoot().RootNode().Children); n > 1 {
		t.Errorf("%s: the shadow root has %d children", what, n)
	}
	return after
}

// An update replaces the instance when its target has changed, and keeps it,
// with its animations and transitions, when not.
func TestUseUpdates(t *testing.T) {
	doc := useTestDocument(t, `<svg><g id="g"><rect id="r"/></g><use id="u" href="#g"/></svg>`)
	first := instanceRootOf(t, doc, "u")
	doc.UpdateUseShadowTreesIfNeeded()
	if instanceRootOf(t, doc, "u") != first {
		t.Error("the instance of an unchanged target is replaced")
	}
	update := func(what string, change func()) {
		t.Helper()
		replaceInstance(t, doc, what, change)
	}
	rect := doc.TreeScope().GetElementByID("r")
	update("attribute", func() { rect.Attributes["width"] = "10" })
	update("text", func() { rect.AppendText("x") })
	update("child added", func() { rect.Parent.AddChild(rect.CloneNode(false)) })
	update("child removed", func() { rect.Parent.RemoveChild(rect) })
	update("target removed", func() {
		g := doc.TreeScope().GetElementByID("g")
		g.Parent.RemoveChild(g)
	})
	if instanceRootOf(t, doc, "u") != nil {
		t.Error("the instance of a removed target stays")
	}
}

// The width and height of a <use> replace those of the <symbol> or <svg> it
// copies, and of no other element (TransferUseWidthAndHeightIfNeeded,
// core/svg/svg_use_element.cc:151-184 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestUseSizeOfViewport(t *testing.T) {
	for _, c := range []struct{ target, use, width string }{
		{`<symbol id="t" width="1"/>`, `width="5"`, "5"},
		{`<svg id="t" width="1"/>`, `width="5"`, "5"},
		{`<symbol id="t" width="1"/>`, ``, "1"},
		{`<symbol id="t"/>`, ``, ""},
		{`<rect id="t" width="1"/>`, `width="5"`, "1"},
	} {
		doc := useTestDocument(t, `<svg>`+c.target+`<use id="u" href="#t" `+c.use+`/></svg>`)
		instance := instanceRootOf(t, doc, "u")
		if got, _ := instance.GetAttribute("width"); got != c.width {
			t.Errorf("%s <use %s>: width is %q, want %q", c.target, c.use, got, c.width)
		}
		doc.UpdateUseShadowTreesIfNeeded()
		if instanceRootOf(t, doc, "u") != instance {
			t.Errorf("%s <use %s>: the instance is replaced without a change", c.target, c.use)
		}
	}
}

// An instance has its original's attribute namespaces, so a change of one
// alone replaces it, on the copied element and below it, and it is kept when
// nothing changes.
func TestUseAttributeNamespaceUpdates(t *testing.T) {
	doc := useTestDocument(t, `<svg><symbol id="s" data-a="1"><a data-b="2"/></symbol><use id="u" href="#s" width="5" height="6"/></svg>`)
	symbol := doc.TreeScope().GetElementByID("s")
	for _, c := range []struct {
		name     string
		original *Node
		copyOf   func(root *Node) *Node
	}{
		{"data-a", symbol, func(root *Node) *Node { return root }},
		{"data-b", symbol.Children[0], func(root *Node) *Node { return root.Children[0] }},
	} {
		after := replaceInstance(t, doc, c.name, func() { c.original.SetAttributeNamespace(c.name, "urn:x") })
		if got := c.copyOf(after).AttributeNamespace(c.name); got != "urn:x" {
			t.Errorf("%s: the copy's namespace is %q", c.name, got)
		}
		doc.UpdateUseShadowTreesIfNeeded()
		if instanceRootOf(t, doc, "u") != after {
			t.Errorf("%s: the new instance is replaced without a change", c.name)
		}
	}
}
