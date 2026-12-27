package js

import (
	"slices"
	"testing"

	"github.com/dop251/goja"

	"louis14/pkg/html"
	"louis14/pkg/layout"
)

func TestCreateElement(t *testing.T) {
	doc := parseHTML(t, `<div id="root"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.createElement("span");
		if (el.tagName !== "SPAN") throw new Error("tagName: " + el.tagName);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestCreateTextNode(t *testing.T) {
	doc := parseHTML(t, `<div id="root"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var text = document.createTextNode("hello");
		if (text.nodeType !== 3) throw new Error("nodeType: " + text.nodeType);
		if (text.nodeValue !== "hello") throw new Error("nodeValue: " + text.nodeValue);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestAppendChild(t *testing.T) {
	doc := parseHTML(t, `<div id="root"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var root = document.getElementById("root");
		var child = document.createElement("p");
		root.appendChild(child);
		if (root.children.length !== 1) throw new Error("children.length: " + root.children.length);
		if (root.children[0].tagName !== "P") throw new Error("child tagName: " + root.children[0].tagName);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	// Verify Go-side
	root := doc.Root.ElementByID("root")
	if len(root.Children) != 1 || root.Children[0].TagName != "p" {
		t.Error("appendChild failed on Go side")
	}
}

func TestIframeContentDocumentCrossDocAppendChild(t *testing.T) {
	// Mirrors the WPT pattern from svg-relative-urls-001.html:
	//   var iframe = document.querySelector('iframe');
	//   var div_from_iframe = iframe.contentDocument.querySelector('div');
	//   iframe.remove();
	//   document.body.appendChild(div_from_iframe);
	// Verifies that contentDocument exposes the nested doc's querySelector,
	// that iframe.remove() detaches the iframe, and that cross-doc appendChild
	// adopts the node into the main document.
	//
	// Per LOU-137 v2: appendChild does NOT mutate the moved node's
	// inline style. The cross-document URL re-resolution semantic
	// (`Element::DidMoveToNewDocument` in Blink) is achieved by the
	// next cascade pass — the moved node, now in the outer document,
	// inherits the outer Document.BaseDir via Style.BaseDir, and
	// parseFilterList resolves its `url()` against that base on the
	// re-cascade. The DOM string stays verbatim.
	doc := parseHTML(t, `<html><body><iframe id="frame"></iframe></body></html>`)

	// Build the nested document the way openFrameOwnerURL would: the
	// inline style carries the ORIGINAL relative URL — no pre-baking.
	nested, err := html.Parse(`<html><body><div id="inner" style="filter: url(support/hueRotate.svg#f)">moved</div></body></html>`)
	if err != nil {
		t.Fatalf("nested parse: %v", err)
	}
	nested.BaseDir = "support"

	iframe := doc.Root.ElementByID("frame")
	if iframe == nil {
		t.Fatal("iframe not found in main doc")
	}
	iframe.NestedDocument = nested

	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var iframe = document.querySelector('iframe');
		if (!iframe) throw new Error("iframe not found");
		var nestedDoc = iframe.contentDocument;
		if (!nestedDoc) throw new Error("contentDocument is null");
		var div = nestedDoc.querySelector('div');
		if (!div) throw new Error("nested div not found via contentDocument.querySelector");
		if (div.id !== "inner") throw new Error("wrong div id: " + div.id);
		iframe.remove();
		document.body.appendChild(div);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}

	if iframe.Parent != nil {
		t.Errorf("iframe still has parent %q after remove()", iframe.Parent.TagName)
	}

	if movedFromNested := nested.Root.ElementByID("inner"); movedFromNested != nil {
		t.Errorf("inner div still found in nested doc after appendChild")
	}
	body := findBodyNode(doc.Root)
	if body == nil {
		t.Fatal("main body not found")
	}
	movedDiv := doc.Root.ElementByID("inner")
	if movedDiv == nil {
		t.Fatal("inner div not found in main doc after appendChild")
	}
	if movedDiv.Parent != body {
		t.Errorf("moved div parent = %v, want main body", movedDiv.Parent)
	}
	// The inline style is preserved verbatim across the move. The next
	// cascade pass will see this string and parseFilterList will
	// resolve it against the OUTER document's BaseDir (empty), leaving
	// the URL relative for the renderer's fetcher to resolve against
	// the outer basePath — which is exactly the post-move semantic
	// Blink's DidMoveToNewDocument hook produces.
	wantStyle := `filter: url(support/hueRotate.svg#f)`
	if got := movedDiv.Attributes["style"]; got != wantStyle {
		t.Errorf("moved div style:\n  got  = %q\n  want = %q", got, wantStyle)
	}
}

func TestAppendChildReparent(t *testing.T) {
	doc := parseHTML(t, `<div id="a"><span id="child">text</span></div><div id="b"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var a = document.getElementById("a");
		var b = document.getElementById("b");
		var child = document.getElementById("child");
		b.appendChild(child);
		if (a.children.length !== 0) throw new Error("a should be empty, got: " + a.children.length);
		if (b.children.length !== 1) throw new Error("b should have 1 child, got: " + b.children.length);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveChild(t *testing.T) {
	doc := parseHTML(t, `<div id="parent"><span id="child">text</span></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var parent = document.getElementById("parent");
		var child = document.getElementById("child");
		var removed = parent.removeChild(child);
		if (parent.children.length !== 0) throw new Error("parent should be empty");
		if (removed.tagName !== "SPAN") throw new Error("removed should be SPAN");
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestInsertBefore(t *testing.T) {
	doc := parseHTML(t, `<div id="parent"><span id="ref">ref</span></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var parent = document.getElementById("parent");
		var ref = document.getElementById("ref");
		var newEl = document.createElement("p");
		parent.insertBefore(newEl, ref);
		if (parent.children.length !== 2) throw new Error("expected 2 children, got: " + parent.children.length);
		if (parent.children[0].tagName !== "P") throw new Error("first child should be P");
		if (parent.children[1].tagName !== "SPAN") throw new Error("second child should be SPAN");
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestInsertBeforeNull(t *testing.T) {
	doc := parseHTML(t, `<div id="parent"><span>existing</span></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var parent = document.getElementById("parent");
		var newEl = document.createElement("p");
		parent.insertBefore(newEl, null);
		if (parent.children[parent.children.length - 1].tagName !== "P") throw new Error("should append when ref is null");
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestInnerHTMLGet(t *testing.T) {
	doc := parseHTML(t, `<div id="root"><span>hello</span></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var root = document.getElementById("root");
		var html = root.innerHTML;
		if (html !== "<span>hello</span>") throw new Error("innerHTML: " + html);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestInnerHTMLSet(t *testing.T) {
	doc := parseHTML(t, `<div id="root">old content</div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var root = document.getElementById("root");
		root.innerHTML = "<p>new</p><span>content</span>";
		if (root.children.length !== 2) throw new Error("expected 2 children, got: " + root.children.length);
		if (root.children[0].tagName !== "P") throw new Error("first child: " + root.children[0].tagName);
		if (root.children[1].tagName !== "SPAN") throw new Error("second child: " + root.children[1].tagName);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestInnerHTMLSetEmpty(t *testing.T) {
	doc := parseHTML(t, `<div id="root"><p>child</p></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var root = document.getElementById("root");
		root.innerHTML = "";
		if (root.children.length !== 0) throw new Error("should be empty, got: " + root.children.length);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestNodeIdentityCache(t *testing.T) {
	doc := parseHTML(t, `<div id="root"><span id="child">text</span></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el1 = document.getElementById("child");
		var el2 = document.getElementById("child");
		if (el1 !== el2) throw new Error("same node should return same proxy");
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestNodeType(t *testing.T) {
	doc := parseHTML(t, `<div id="root">text</div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var root = document.getElementById("root");
		if (root.nodeType !== 1) throw new Error("element nodeType: " + root.nodeType);
		if (root.nodeName !== "DIV") throw new Error("nodeName: " + root.nodeName);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestOuterHTML(t *testing.T) {
	doc := parseHTML(t, `<p id="target">hello</p>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.getElementById("target");
		var html = el.outerHTML;
		if (html !== '<p id="target">hello</p>') throw new Error("outerHTML: " + html);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestAppendChildTextNode(t *testing.T) {
	doc := parseHTML(t, `<div id="root"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var root = document.getElementById("root");
		var text = document.createTextNode("hello world");
		root.appendChild(text);
		if (root.textContent !== "hello world") throw new Error("textContent: " + root.textContent);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

func TestParseFragmentKeepsScripts(t *testing.T) {
	nodes, err := html.ParseFragment(`<p>text</p><script>var x = 1;</script>`)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(nodes))
	}
	if nodes[1].TagName != "script" {
		t.Errorf("second node should be script, got %s", nodes[1].TagName)
	}
}

// TestCreateDocumentFragment pins Document::createDocumentFragment
// (core/dom/document.cc:1571 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// document.idl:54): a DocumentFragment node (nodeType 11, nodeName
// "#document-fragment") that accepts children through ParentNode.append.
func TestCreateDocumentFragment(t *testing.T) {
	doc := parseHTML(t, `<div id="root"></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var frag = document.createDocumentFragment();
		if (frag.nodeType !== 11) throw new Error("nodeType: " + frag.nodeType);
		if (frag.nodeName !== "#document-fragment") throw new Error("nodeName: " + frag.nodeName);
		frag.append(document.createElement("a"), "t");
		if (frag.childNodes.length !== 2) throw new Error("fragment children: " + frag.childNodes.length);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

// TestInsertDocumentFragmentMovesChildren pins that inserting a
// DocumentFragment inserts its children, in order, and leaves the
// fragment empty — CollectChildrenAndRemoveFromOldParent
// (core/dom/container_node.cc:168-184 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) behind appendChild (:1199)
// and insertBefore (:515), and Node::ConvertNodeUnionsIntoNodes
// (core/dom/node.cc:915-997 @ the same SHA) behind append / prepend /
// replaceChildren.
func TestInsertDocumentFragmentMovesChildren(t *testing.T) {
	doc := parseHTML(t, `<div id="a"></div><div id="b"><i id="ref"></i></div><div id="c"></div><div id="d"><s></s></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		function frag() {
			var f = document.createDocumentFragment();
			var x = document.createElement("x"); x.id = "x";
			var y = document.createElement("y"); y.id = "y";
			f.append(x, y);
			return f;
		}
		function tags(el) {
			var s = [];
			for (var i = 0; i < el.childNodes.length; i++) s.push(el.childNodes[i].nodeName);
			return s.join(",");
		}
		var f = frag();
		var r = document.getElementById("a").appendChild(f);
		if (r !== f) throw new Error("appendChild should return the fragment");
		if (f.childNodes.length !== 0) throw new Error("fragment not emptied");
		if (tags(document.getElementById("a")) !== "X,Y") throw new Error("appendChild: " + tags(document.getElementById("a")));

		var b = document.getElementById("b");
		b.insertBefore(frag(), document.getElementById("ref"));
		if (tags(b) !== "X,Y,I") throw new Error("insertBefore: " + tags(b));

		var c = document.getElementById("c");
		c.append("t", frag());
		if (tags(c) !== "#text,X,Y") throw new Error("append: " + tags(c));

		var d = document.getElementById("d");
		d.replaceChildren(frag());
		if (tags(d) !== "X,Y") throw new Error("replaceChildren: " + tags(d));
		if (d.firstChild.parentNode !== d) throw new Error("moved child has wrong parent");
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

// TestIframeContentWindow pins HTMLFrameOwnerElement::contentWindow
// (core/html/html_frame_owner_element.cc:402 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; html_iframe_element.idl:37,
// html_object_element.idl:41): the content frame's window, whose
// .document is the same object contentDocument returns; null when the
// element has no content frame.
func TestIframeContentWindow(t *testing.T) {
	doc := parseHTML(t, `<html><body><iframe id="frame"></iframe><object id="obj"></object><iframe id="empty"></iframe></body></html>`)
	for _, id := range []string{"frame", "obj"} {
		nested, err := html.Parse(`<html><body><div id="inner">x</div></body></html>`)
		if err != nil {
			t.Fatalf("nested parse: %v", err)
		}
		doc.Root.ElementByID(id).NestedDocument = nested
	}
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		["frame", "obj"].forEach(function (id) {
			var el = document.getElementById(id);
			var win = el.contentWindow;
			if (!win) throw new Error(id + ": contentWindow is null");
			if (win.document !== el.contentDocument) throw new Error(id + ": contentWindow.document !== contentDocument");
			if (el.contentWindow !== win) throw new Error(id + ": contentWindow not [SameObject]");
			if (win.document.getElementById("inner") === null) throw new Error(id + ": nested lookup failed");
			if (typeof win.document.createDocumentFragment !== "function") throw new Error(id + ": no createDocumentFragment");
		});
		if (document.getElementById("empty").contentWindow !== null)
			throw new Error("contentWindow without a content frame should be null");
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

// A document registered in a runtime with no Engine throws the named errors
// of the DOM and gives a frame's window, with its document.
func TestDocumentWithoutEngine(t *testing.T) {
	doc := parseHTML(t, `<html><body><iframe id="frame"></iframe></body></html>`)
	doc.Root.ElementByID("frame").NestedDocument = parseHTML(t, `<p>nested</p>`)
	vm := goja.New()
	registerDocument(vm, doc, registerBindings(vm))
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("the script panicked: %v", r)
		}
	}()
	got, err := vm.RunString(`
		var Intrinsic = Error, thrown;
		Error = function () { throw "the script's own Error"; };
		try { document.body.replaceChild(document.createElement("p"), document.createElement("a")); } catch (e) { thrown = e; }
		var frame = document.getElementById("frame"), w = frame.contentWindow;
		[thrown instanceof Intrinsic, String(thrown), w.document === frame.contentDocument, w === frame.contentWindow, w.self === w].join()`)
	if err != nil {
		t.Fatal(err)
	}
	const want = "true,NotFoundError: The node to be replaced is not a child of this node.,true,true,true"
	if got.String() != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// TestIframeContentWindowStableAcrossLayout pins that contentWindow /
// contentDocument identity survives a forced layout: the owner keeps one
// content frame, which later layouts re-use rather than reload
// (HTMLFrameElementBase::AttachLayoutTree,
// core/html/html_frame_element_base.cc:198-203;
// HTMLPlugInElement::AttachLayoutTree, core/html/html_plugin_element.cc:209-237
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the documentProxies /
// windowProxies caches (keyed by *html.Document) hand back the same
// objects. getClientRects forces the layout, as the visualtest harness's
// layout updater does with a fresh engine.
func TestIframeContentWindowStableAcrossLayout(t *testing.T) {
	doc := parseHTML(t, `<html><body><iframe id="frame" src="child.html"></iframe><object id="obj" data="child.html"></object></body></html>`)
	layoutPass := func() map[*html.Node]*layout.Box {
		e := layout.NewLayoutEngine(400, 400)
		e.SetDocumentFetcher(func(uri string) (string, string, error) {
			return `<div id="inner">x</div>`, "", nil
		})
		e.Layout(doc)
		return e.NodeBoxes()
	}
	layoutPass()
	eng := New()
	eng.SetLayoutUpdater(layoutPass)
	doc.Scripts = append(doc.Scripts, `
		["frame", "obj"].forEach(function (id) {
			var el = document.getElementById(id);
			var win = el.contentWindow, cd = el.contentDocument;
			if (!win) throw new Error(id + ": contentWindow is null");
			cd.getElementById("inner").id = "mutated";
			el.getClientRects();
			if (el.contentWindow !== win) throw new Error(id + ": contentWindow changed across layout");
			if (el.contentDocument !== cd) throw new Error(id + ": contentDocument changed across layout");
			if (el.contentDocument.getElementById("mutated") === null) throw new Error(id + ": content document mutation lost across layout");
		});
	`)
	if err := eng.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

// Inserting a shadow root inserts its children and leaves it empty, as for
// any DocumentFragment: a ShadowRoot is one (CollectChildrenAndRemoveFromOldParent
// tests IsDocumentFragment, core/dom/container_node.cc:168-184 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and so does
// Node::ConvertNodeUnionsIntoNodes, core/dom/node.cc:915-997). The root's own
// node is never inserted.
func TestInsertingShadowRootInsertsItsChildren(t *testing.T) {
	doc := parseHTML(t, `<div id="host"></div><div id="target"></div>`)
	host := doc.Root.ElementByID("host")
	target := doc.Root.ElementByID("target")
	root, msg := doc.AttachShadow(host, html.ShadowRootInit{Mode: "open"})
	if root == nil {
		t.Fatalf("AttachShadow: %s", msg)
	}
	fill := func() []*html.Node {
		a := &html.Node{Type: html.ElementNode, TagName: "p"}
		b := &html.Node{Type: html.TextNode, Text: "b"}
		root.RootNode().AddChild(a)
		root.RootNode().AddChild(b)
		return []*html.Node{a, b}
	}

	// appendChild / insertBefore / replaceChild.
	want := fill()
	nodes := newDOMContext(goja.New(), doc).collectChildrenAndRemoveFromOldParent(root.RootNode())
	if !slices.Equal(nodes, want) || len(root.RootNode().Children) != 0 || want[0].Parent != nil {
		t.Errorf("collectChildrenAndRemoveFromOldParent(shadow root) = %v with %d children left; want its 2 children, detached",
			nodes, len(root.RootNode().Children))
	}

	// append / prepend / before / after / replaceWith / replaceChildren.
	want = fill()
	ctx := newDOMContext(goja.New(), doc)
	nodes = ctx.convertNodeUnionsIntoNodes(target, []goja.Value{ctx.elementProxy(root.RootNode())})
	if !slices.Equal(nodes, want) {
		t.Errorf("convertNodeUnionsIntoNodes(shadow root) = %v, want its 2 children", nodes)
	}
	ctx.insertNodesBefore(target, nodes, nil)
	if !slices.Equal(target.Children, want) || len(root.RootNode().Children) != 0 || root.RootNode().Parent != nil {
		t.Errorf("after inserting: target has %d children, the root %d; want 2 and 0", len(target.Children), len(root.RootNode().Children))
	}
}

// The document and script the sibling mutation tests start from: p holds a,
// b and c, o is outside p and x is in no tree. tags() is p's children and
// thrown(f) the name of the exception f throws.
const (
	siblingMutationMarkup = `<div id="p"><a></a><b></b><c></c></div><i id="o"></i>`
	siblingMutationSetup  = `
		var p = document.getElementById("p"), o = document.getElementById("o");
		var a = p.children[0], b = p.children[1], c = p.children[2], x = document.createElement("x");
		function tags() { return Array.prototype.map.call(p.childNodes, function(n) { return n.nodeType === 3 ? JSON.stringify(n.data) : n.tagName; }).join(); }
		function thrown(f) { try { f(); return "no error"; } catch (e) { return e.name; } }
	`
)

// replaceChild and replaceWith given the replaced node itself, its next
// sibling or a node that is not a child (ContainerNode::ReplaceChild,
// core/dom/container_node.cc:672-851; Node::replaceWith with
// FindViableNextSibling, core/dom/node.cc:857-866 and :1293-1310;
// CheckReferenceChildParent, container_node.cc:144-162 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestReplaceChildAndReplaceWithEdgeCases(t *testing.T) {
	for _, tc := range []struct{ name, script, want string }{
		{"replaceChild with itself", `log(p.replaceChild(b, b) === b); log(tags())`, "true;A,B,C;"},
		{"replaceChild with the next sibling", `log(p.replaceChild(c, b) === b); log(tags() + "," + b.parentNode)`, "true;A,C,null;"},
		{"replaceChild with the previous sibling", `p.replaceChild(a, b); log(tags())`, "A,C;"},
		{"replaceChild of a node that is not a child", `log(thrown(function() { p.replaceChild(x, o); })); log(tags() + "," + x.parentNode + "," + (o.parentNode !== null));
			var f = document.createDocumentFragment(); f.appendChild(x);
			log(thrown(function() { p.replaceChild(f, o); }) + "," + f.childNodes.length);
			log(thrown(function() { p.replaceChild(c, x); }) + "," + tags())`,
			"NotFoundError;A,B,C,null,true;NotFoundError,1;NotFoundError,A,B,C;"},
		// Node replaceChild(Node node, Node child): child is not nullable
		// (core/dom/node.idl:79 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{"replaceChild of null", `log(thrown(function() { p.replaceChild(x, null); })); log(tags())`, "TypeError;A,B,C;"},
		{"replaceWith itself", `b.replaceWith(b); log(tags())`, "A,B,C;"},
		{"replaceWith another and itself", `b.replaceWith(x, "t", b); log(tags())`, `A,X,"t",B,C;`},
		{"replaceWith the next sibling", `b.replaceWith(c); log(tags())`, "A,C;"},
		{"replaceWith every next sibling", `a.replaceWith(c, b, a); log(tags())`, "C,B,A;"},
		// The fragment is emptied, so the node after this one is no child of
		// it when ContainerNode::InsertBefore looks (CheckReferenceChildParent).
		{"replaceWith the fragment the node is in", `var f = document.createDocumentFragment(); f.append(a, b);
			log(thrown(function() { a.replaceWith(f); }) + "," + f.childNodes.length + "," + a.parentNode + "," + tags())`, "NotFoundError,0,null,C;"},
		{"replaceWith a node twice", `b.replaceWith(x, a, x); log(tags())`, "A,X,C;"},
	} {
		if got := runMarkupScript(t, New(), siblingMutationMarkup, siblingMutationSetup+tc.script); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The nearest sibling that is not among a method's arguments
// (FindViablePreviousSibling and FindViableNextSibling, core/dom/
// node.cc:846-866 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFindViableSibling(t *testing.T) {
	doc := parseHTML(t, `<div id="p"><a></a><b></b><c></c><d></d></div>`)
	children := doc.Root.ElementByID("p").Children
	a, b, c, d := children[0], children[1], children[2], children[3]
	for _, tc := range []struct {
		name           string
		node           *html.Node
		unions         []*html.Node
		previous, next *html.Node
	}{
		{"no arguments", b, nil, a, c},
		{"a string and another node", b, []*html.Node{nil, d}, a, c},
		{"the node itself", b, []*html.Node{b}, a, c},
		{"the adjacent siblings", c, []*html.Node{d, b}, a, nil},
		{"every sibling", b, []*html.Node{a, c, d}, nil, nil},
		{"the first child", a, []*html.Node{b}, nil, c},
	} {
		if got := findViablePreviousSibling(tc.node, tc.unions); got != tc.previous {
			t.Errorf("%s: findViablePreviousSibling = %v, want %v", tc.name, got, tc.previous)
		}
		if got := findViableNextSibling(tc.node, tc.unions); got != tc.next {
			t.Errorf("%s: findViableNextSibling = %v, want %v", tc.name, got, tc.next)
		}
	}
}

// insertBefore, prepend, before and after given the node itself, a sibling
// or a reference that is not a child (ContainerNode::InsertBefore,
// core/dom/container_node.cc:459-565, with CheckReferenceChildParent,
// :144-162; Node::prepend, before and after with FindViablePreviousSibling
// and FindViableNextSibling, core/dom/node.cc:846-866 and :999-1077 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestInsertBeforeItselfOrASibling(t *testing.T) {
	for _, tc := range []struct{ name, script, want string }{
		{"insertBefore itself", `log(p.insertBefore(b, b) === b); log(tags())`, "true;A,B,C;"},
		{"insertBefore the last child itself", `p.insertBefore(c, c); log(tags())`, "A,B,C;"},
		{"insertBefore the next sibling", `p.insertBefore(a, b); log(tags())`, "A,B,C;"},
		{"insertBefore a node that is not a child", `log(thrown(function() { p.insertBefore(x, o); })); log(tags() + "," + x.parentNode);
			log(thrown(function() { p.insertBefore(c, x); }) + "," + tags())`,
			"NotFoundError;A,B,C,null;NotFoundError,A,B,C;"},
		// The reference is checked before the fragment's children are
		// collected, so the fragment keeps them.
		{"insertBefore a fragment and a node that is not a child", `var f = document.createDocumentFragment(); f.appendChild(x);
			log(thrown(function() { p.insertBefore(f, o); }) + "," + f.childNodes.length + "," + tags())`, "NotFoundError,1,A,B,C;"},
		{"prepend the first child", `p.prepend(a); log(tags())`, "A,B,C;"},
		{"prepend the first child and another", `p.prepend(a, x); log(tags())`, "A,X,B,C;"},
		{"prepend another and the first child", `p.prepend(x, a); log(tags())`, "X,A,B,C;"},
		{"after itself", `b.after(b); log(tags())`, "A,B,C;"},
		{"after the next sibling", `b.after(c); log(tags())`, "A,B,C;"},
		{"after the next sibling and another", `b.after(c, x); log(tags())`, "A,B,C,X;"},
		{"after another and itself", `b.after(x, b); log(tags())`, "A,X,B,C;"},
		// The fragment is emptied, so the node after this one is no child of
		// it when ContainerNode::InsertBefore looks (CheckReferenceChildParent).
		{"after the fragment the node is in", `var f = document.createDocumentFragment(); f.append(a, b);
			log(thrown(function() { a.after(f); }) + "," + f.childNodes.length + "," + a.parentNode + "," + tags())`, "NotFoundError,0,null,C;"},
		{"before itself", `b.before(b); log(tags())`, "A,B,C;"},
		{"before the previous sibling", `b.before(a); log(tags())`, "A,B,C;"},
		{"before another and the previous sibling", `b.before(x, a); log(tags())`, "X,A,B,C;"},
		{"before itself and another", `b.before(b, x); log(tags())`, "A,B,X,C;"},
		{"before the previous sibling of a later child", `c.before(a); log(tags())`, "B,A,C;"},
	} {
		if got := runMarkupScript(t, New(), siblingMutationMarkup, siblingMutationSetup+tc.script); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

// focusB is a script that focuses b of siblingMutationSetup.
const focusB = `b.setAttribute("tabindex", "0"); b.focus(); `

// A node that an insertion moves is removed from its old parent first, with
// the removal steps: the focused element of the moved subtree loses the
// focus, as for removeChild. CollectChildrenAndRemoveFromOldParent calls
// Node::remove (core/dom/container_node.cc:182), as do the several-node
// InsertBefore (:491), ReplaceChild (:706) and AppendChildren (:1177), and
// ReplaceChild of one node calls RemoveChild itself (:794);
// ContainerNode::RemoveChild calls Document::RemoveFocusedElementOfSubtree
// (:982 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestMovedNodeRunsRemovalSteps(t *testing.T) {
	for _, tc := range []struct{ name, move string }{
		{"appendChild", `o.appendChild(b)`},
		{"appendChild to the same parent", `p.appendChild(b)`},
		{"appendChild of an ancestor", `o.appendChild(p)`},
		{"insertBefore", `p.insertBefore(b, a)`},
		{"insertBefore null", `o.insertBefore(b, null)`},
		{"insertBefore itself", `p.insertBefore(b, b)`},
		{"replaceChild", `p.replaceChild(b, a)`},
		{"replaceChild itself", `p.replaceChild(b, b)`},
		{"replaceChild in another parent", `o.appendChild(x); o.replaceChild(b, x)`},
		{"append", `o.append(b)`},
		{"append with another", `o.append(x, b)`},
		{"prepend", `p.prepend(b)`},
		{"prepend in another parent", `o.prepend(b)`},
		{"before", `a.before(b)`},
		{"before itself", `b.before(b)`},
		{"after", `c.after(b)`},
		{"after itself", `b.after(b)`},
		{"replaceWith", `a.replaceWith(b)`},
		{"replaceWith itself", `b.replaceWith(b)`},
		{"replaceChildren", `o.replaceChildren(b)`},
		{"replaceChildren of the same parent", `p.replaceChildren(b)`},
	} {
		got := runMarkupScript(t, New(), siblingMutationMarkup, siblingMutationSetup+`
			`+focusB+`
			log(document.activeElement === b && p.matches(":focus-within"));
			`+tc.move+`;
			log(document.activeElement.tagName + "," + b.matches(":focus") + "," + p.matches(":focus-within") + "," + o.matches(":focus-within"))`)
		if want := "true;BODY,false,false,false;"; got != want {
			t.Errorf("%s: got %q, want %q", tc.name, got, want)
		}
	}
}

// A node that is not moved keeps the focus: a rejected insertion, and a
// removeChild of a node that is not a child (ContainerNode::RemoveChild
// checks the parent before the focus, core/dom/container_node.cc:973-982 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRejectedMoveKeepsFocus(t *testing.T) {
	for _, tc := range []struct{ name, script, want string }{
		{"removeChild of a node that is not a child", `log(thrown(function() { o.removeChild(b); }))`, "NotFoundError;"},
		{"insertBefore a node that is not a child", `log(thrown(function() { p.insertBefore(b, o); }))`, "NotFoundError;"},
		{"appendChild into a descendant", `log(thrown(function() { b.appendChild(p); }))`, "HierarchyRequestError;"},
		{"insertBefore a value that is not a node", `log(thrown(function() { o.insertBefore(b, "a"); }))`, "TypeError;"},
	} {
		got := runMarkupScript(t, New(), siblingMutationMarkup, siblingMutationSetup+focusB+tc.script+`; log((document.activeElement === b) + "," + tags())`)
		if want := tc.want + "true,A,B,C;"; got != want {
			t.Errorf("%s: got %q, want %q", tc.name, got, want)
		}
	}
}

// The Node arguments of insertBefore, appendChild, replaceChild, removeChild
// and contains are converted as their IDL types say (core/dom/
// node.idl:71-80 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a value that
// is not a Node throws TypeError, null and undefined included unless the
// type is `Node?`, and so does a missing argument, none being optional.
func TestNodeArgumentConversion(t *testing.T) {
	for _, tc := range []struct{ name, script, want string }{
		{"insertBefore a string", `log(thrown(function() { p.insertBefore(x, "b"); }) + "," + tags())`, "TypeError,A,B,C;"},
		{"insertBefore an object", `log(thrown(function() { p.insertBefore(x, {}); }) + "," + tags())`, "TypeError,A,B,C;"},
		{"insertBefore a number", `log(thrown(function() { p.insertBefore(x, 0); }) + "," + tags())`, "TypeError,A,B,C;"},
		{"insertBefore without a reference", `log(thrown(function() { p.insertBefore(x); }) + "," + tags())`, "TypeError,A,B,C;"},
		{"insertBefore null", `p.insertBefore(x, null); log(tags())`, "A,B,C,X;"},
		{"insertBefore undefined", `p.insertBefore(x, undefined); log(tags())`, "A,B,C,X;"},
		{"insertBefore the document", `log(thrown(function() { p.insertBefore(x, document); }) + "," + tags())`, "NotFoundError,A,B,C;"},
		{"insertBefore of a string", `log(thrown(function() { p.insertBefore("x", a); }) + "," + thrown(function() { p.insertBefore(null, a); }) + "," + tags())`, "TypeError,TypeError,A,B,C;"},
		{"appendChild", `log([thrown(function() { p.appendChild("x"); }), thrown(function() { p.appendChild({}); }),
			thrown(function() { p.appendChild(null); }), thrown(function() { p.appendChild(); })].join() + "," + tags())`, "TypeError,TypeError,TypeError,TypeError,A,B,C;"},
		{"appendChild of the document", `log(thrown(function() { p.appendChild(document); }) + "," + thrown(function() { x.appendChild(document); }) + "," + x.childNodes.length)`,
			"HierarchyRequestError,HierarchyRequestError,0;"},
		{"replaceChild", `log([thrown(function() { p.replaceChild(x, "a"); }), thrown(function() { p.replaceChild(x, {}); }),
			thrown(function() { p.replaceChild(x, null); }), thrown(function() { p.replaceChild(x); }),
			thrown(function() { p.replaceChild("x", a); })].join() + "," + tags())`, "TypeError,TypeError,TypeError,TypeError,TypeError,A,B,C;"},
		{"removeChild", `log([thrown(function() { p.removeChild("a"); }), thrown(function() { p.removeChild({}); }),
			thrown(function() { p.removeChild(null); }), thrown(function() { p.removeChild(); }),
			thrown(function() { p.removeChild(document); })].join() + "," + tags())`, "TypeError,TypeError,TypeError,TypeError,NotFoundError,A,B,C;"},
		{"contains", `log([thrown(function() { p.contains("a"); }), thrown(function() { p.contains({}); }), thrown(function() { p.contains(); }),
			p.contains(null), p.contains(undefined), p.contains(document), p.contains(a), p.contains(p), p.contains(o)].join())`,
			"TypeError,TypeError,TypeError,false,false,false,true,true,false;"},
	} {
		if got := runMarkupScript(t, New(), siblingMutationMarkup, siblingMutationSetup+tc.script); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
