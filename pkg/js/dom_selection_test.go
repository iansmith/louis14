package js

import (
	"testing"

	"louis14/pkg/html"
)

// TestSelectNodeContentsAddRange mirrors the WPT idiom shared by all 26
// LOU-344 target tests (see support/selections.js's selectNodeContents,
// vendored from web-platform-tests/wpt):
//
//	const range = document.createRange();
//	range.selectNodeContents(node);
//	getSelection().addRange(range);
//
// After running, the engine's current selection should span all of node's
// children — Blink's Range::selectNodeContents sets startContainer/
// startOffset to (node, 0) and endContainer/endOffset to (node,
// node.childNodes.length) (core/dom/range.cc SelectNodeContents).
func TestSelectNodeContentsAddRange(t *testing.T) {
	doc := parseHTML(t, `<div id="test">Selected Text</div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var node = document.getElementById("test");
		var range = document.createRange();
		range.selectNodeContents(node);
		window.getSelection().addRange(range);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}

	sel := engine.CurrentSelection()
	if sel == nil {
		t.Fatal("CurrentSelection() returned nil after addRange")
	}
	testNode := doc.Root.ElementByID("test")
	if sel.StartContainer != testNode {
		t.Errorf("StartContainer = %v, want the #test div", sel.StartContainer)
	}
	if sel.StartOffset != 0 {
		t.Errorf("StartOffset = %d, want 0", sel.StartOffset)
	}
	if sel.EndContainer != testNode {
		t.Errorf("EndContainer = %v, want the #test div", sel.EndContainer)
	}
	if sel.EndOffset != len(testNode.Children) {
		t.Errorf("EndOffset = %d, want %d (child count)", sel.EndOffset, len(testNode.Children))
	}
}

// TestRangeConstructor covers `new Range()` (selection-text-decoration-currentcolor.html
// uses this form instead of document.createRange()) plus explicit
// setStart/setEnd on a text node, mirroring createRangeForTextOnly in the
// vendored support/selections.js.
func TestRangeConstructor(t *testing.T) {
	doc := parseHTML(t, `<p id="target">Selected text</p>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var range = new Range();
		var el = document.getElementById("target");
		var textNode = el.firstChild;
		range.setStart(textNode, 2);
		range.setEnd(textNode, 5);
		getSelection().addRange(range);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}

	sel := engine.CurrentSelection()
	if sel == nil {
		t.Fatal("CurrentSelection() returned nil after addRange")
	}
	target := doc.Root.ElementByID("target")
	textNode := target.Children[0]
	if sel.StartContainer != textNode || sel.StartOffset != 2 {
		t.Errorf("start = (%v, %d), want (text node, 2)", sel.StartContainer, sel.StartOffset)
	}
	if sel.EndContainer != textNode || sel.EndOffset != 5 {
		t.Errorf("end = (%v, %d), want (text node, 5)", sel.EndContainer, sel.EndOffset)
	}
}

// TestRemoveAllRanges mirrors selectRangeWith's removeAllRanges() call before
// adding a fresh range — the engine must clear any prior selection so a
// second addRange fully replaces rather than appending (louis14 only
// supports a single Range per Selection, matching every target test's usage,
// not full multi-range Selection — see Selection::addRange in
// third_party/blink/renderer/core/editing/frame_selection.h, which this
// ticket deliberately doesn't fully mirror; see LOU-344 ticket "Theory of
// root cause" for the single-highlight-type scope cut).
func TestRemoveAllRanges(t *testing.T) {
	doc := parseHTML(t, `<div id="a">AAA</div><div id="b">BBB</div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var selection = getSelection();
		var r1 = document.createRange();
		r1.selectNodeContents(document.getElementById("a"));
		selection.addRange(r1);
		selection.removeAllRanges();
		var r2 = document.createRange();
		r2.selectNodeContents(document.getElementById("b"));
		selection.addRange(r2);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}

	sel := engine.CurrentSelection()
	if sel == nil {
		t.Fatal("CurrentSelection() returned nil")
	}
	bNode := doc.Root.ElementByID("b")
	if sel.StartContainer != bNode {
		t.Errorf("StartContainer = %v, want #b (removeAllRanges should have cleared r1)", sel.StartContainer)
	}
}

// TestActiveElementDefaultsToBody covers document.activeElement, which
// support/selections.js's selectNodeContents reads to decide whether to
// blur() after selecting. Per HTML5 §6.5.1 "the activeElement attribute",
// it defaults to the body element when nothing has focus.
func TestActiveElementDefaultsToBody(t *testing.T) {
	doc := parseHTML(t, `<body><div id="test">hi</div></body>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		if (document.activeElement === null || document.activeElement === undefined) {
			throw new Error("activeElement should default to body, got " + document.activeElement);
		}
		if (document.activeElement.tagName !== "BODY") {
			throw new Error("activeElement.tagName = " + document.activeElement.tagName);
		}
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

// TestActiveElementTracksFocus confirms document.activeElement reflects the
// last .focus()ed element, and reverts once .blur() is called — mirrors
// Blink's Document::FocusedElement(), which louis14 already maintains via
// doc.FocusedElement (see Element.focus()/.blur() bindings in dom.go).
func TestActiveElementTracksFocus(t *testing.T) {
	doc := parseHTML(t, `<body><div id="test" tabindex="0">hi</div></body>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var el = document.getElementById("test");
		el.focus();
		if (document.activeElement !== el) {
			throw new Error("activeElement did not track focus()");
		}
		el.blur();
		if (document.activeElement.tagName !== "BODY") {
			throw new Error("activeElement did not revert to body after blur(): " + document.activeElement.tagName);
		}
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
}

// TestFocusPlacesCaretInRootEditable: HTMLElement.focus() on a root editable
// element collapses the selection at its first position (Element::Focus →
// Element::UpdateSelectionOnFocus, core/dom/element.cc:8559-8600 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and Selection.collapse(node,
// offset) then moves the caret (DOMSelection::collapse, core/editing/
// dom_selection.cc).
func TestFocusPlacesCaretInRootEditable(t *testing.T) {
	doc := parseHTML(t, `<div id="t" contenteditable>X<b>y</b></div>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var t = document.getElementById("t");
		t.focus();
		getSelection().getRangeAt(0); // throws unless focus() placed a range
		getSelection().collapse(t, 1);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	target := doc.Root.ElementByID("t")
	sel := engine.CurrentSelection()
	if sel == nil {
		t.Fatal("no selection after focus() and collapse()")
	}
	if sel.StartContainer != target || sel.StartOffset != 1 || sel.EndContainer != target || sel.EndOffset != 1 {
		t.Errorf("selection = (%v,%d)-(%v,%d), want collapsed at (#t, 1)",
			sel.StartContainer, sel.StartOffset, sel.EndContainer, sel.EndOffset)
	}
}

// TestSelectOnTextControls: HTMLTextAreaElement.select() and
// HTMLInputElement.select() (html_text_area_element.idl:57,
// html_input_element.idl:88 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// select the control's text and focus it. Other elements have no select().
func TestSelectOnTextControls(t *testing.T) {
	doc := parseHTML(t, `<body><textarea id="ta">Selected</textarea><input id="in" value="x"><div id="d">d</div></body>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var ta = document.getElementById("ta");
		if (typeof document.getElementById("d").select !== "undefined") {
			throw new Error("a <div> has a select() method");
		}
		if (typeof document.getElementById("in").select !== "function") {
			throw new Error("an <input> has no select() method");
		}
		if (ta.select() !== undefined) {
			throw new Error("select() returned a value");
		}
		if (document.activeElement !== ta) {
			throw new Error("select() did not focus the textarea");
		}
		// The selection is in the textarea's inner editor, a UA shadow tree:
		// getRangeAt reports it at the host, collapsed in the host's parent
		// (DomSelection::CreateRangeFromSelectionEditor, ShadowAdjustedNode
		// and ShadowAdjustedOffset, core/editing/dom_selection.cc:692-711,
		// 906-934 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		var r = getSelection().getRangeAt(0);
		if (r.startContainer !== document.body || r.startOffset !== 0 || !r.collapsed) {
			throw new Error("getRangeAt(0) after select() = (" + r.startContainer.nodeName + ", " + r.startOffset + "), collapsed " + r.collapsed);
		}
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	ta := doc.Root.ElementByID("ta")
	sel := engine.CurrentSelection()
	if sel == nil {
		t.Fatal("no selection after select()")
	}
	if sel.StartContainer != ta || sel.StartOffset != 0 || sel.EndContainer != ta || sel.EndOffset != len(ta.Children) {
		t.Errorf("selection = (%v,%d)-(%v,%d), want the textarea's contents",
			sel.StartContainer, sel.StartOffset, sel.EndContainer, sel.EndOffset)
	}
}

// TestSelectionOfTextControlInShadowTree: a selection in a textarea of a
// shadow tree, open or closed, is reported by the document's selection at the
// outermost shadow host, which is as far as the document's scope sees, so no
// node of a shadow tree reaches script (DomSelection::ShadowAdjustedNode and
// ShadowAdjustedOffset, core/editing/dom_selection.cc:895-929 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A textarea in the document tree
// is its own host. Chrome 159 reports the same offsets.
func TestSelectionOfTextControlInShadowTree(t *testing.T) {
	runDatasetScript(t, `<body><p>p</p><div id="open"></div><div id="closed"></div><div id="outer"></div><textarea id="ta">abc</textarea></body>`, checkAndThrowsScript+`
		function checkAt(label, index) {
			var s = getSelection();
			check(s.rangeCount, 1, label + " rangeCount");
			var r = s.getRangeAt(0);
			check(r.startContainer.nodeName, "BODY", label + " start container");
			check(r.startOffset, index, label + " start offset");
			check(r.endContainer.nodeName, "BODY", label + " end container");
			check(r.endOffset, index, label + " end offset");
		}
		function focusAndSelect(label, textarea, index) {
			textarea.focus();
			checkAt(label + " focus()", index);
			textarea.blur();
			getSelection().removeAllRanges();
			textarea.select();
			checkAt(label + " select()", index);
			textarea.blur();
			getSelection().removeAllRanges();
		}
		["open", "closed"].forEach(function (mode, i) {
			var root = document.getElementById(mode).attachShadow({mode: mode});
			root.innerHTML = "<span>s</span><textarea>abc</textarea>";
			focusAndSelect(mode, root.querySelector("textarea"), 1 + i);
		});
		var outer = document.getElementById("outer").attachShadow({mode: "open"});
		outer.innerHTML = "<i>i</i><div id=mid></div>";
		var deep = outer.getElementById("mid").attachShadow({mode: "closed"});
		deep.innerHTML = "<textarea>abc</textarea>";
		focusAndSelect("nested", deep.querySelector("textarea"), 3);
		focusAndSelect("document tree", document.getElementById("ta"), 4);
	`)
}

// TestSelectionOfTextControlOutsideDocument: a selection in a text control
// that is not under the document has no range there: rangeCount is 0 and
// getRangeAt throws. Blink has no visible selection for a disconnected
// position (DomSelection::rangeCount, core/editing/dom_selection.cc:221-242 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A removal clears
// Range.TextControl, so the state is built here by hand.
func TestSelectionOfTextControlOutsideDocument(t *testing.T) {
	alone := &html.Node{Type: html.ElementNode, TagName: "textarea"}
	child := &html.Node{Type: html.ElementNode, TagName: "textarea"}
	(&html.Node{Type: html.ElementNode, TagName: "div"}).AddChild(child)
	for name, control := range map[string]*html.Node{"no parent": alone, "detached subtree": child} {
		t.Run(name, func(t *testing.T) {
			doc := parseHTML(t, `<body></body>`)
			doc.Selection = &html.Range{StartContainer: control, EndContainer: control, TextControl: control}
			engine := New()
			doc.Scripts = append(doc.Scripts, checkAndThrowsScript+`
				var s = getSelection();
				check(s.rangeCount, 0, "rangeCount");
				// louis14 throws a TypeError where Blink throws IndexSizeError.
				throws(function () { s.getRangeAt(0); }, "TypeError", "getRangeAt(0)");
			`)
			if err := engine.Execute(doc); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestSelectOnInputs: select() focuses an <input> of any type; only a text
// field takes the selection (TextControlElement::SetSelectionRange returns
// early otherwise, core/html/forms/text_control_element.cc:579-580 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSelectOnInputs(t *testing.T) {
	doc := parseHTML(t, `<body><p id="p">para</p><input id="in" value="x"><input id="box" type="checkbox"></body>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		getSelection().selectAllChildren(document.getElementById("p"));
		var box = document.getElementById("box");
		box.select();
		if (document.activeElement !== box) {
			throw new Error("select() did not focus the checkbox");
		}
		if (getSelection().getRangeAt(0).startContainer !== document.getElementById("p")) {
			throw new Error("select() on a checkbox moved the selection");
		}
		var input = document.getElementById("in");
		input.select();
		if (document.activeElement !== input) {
			throw new Error("select() did not focus the text field");
		}
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	in := doc.Root.ElementByID("in")
	if sel := engine.CurrentSelection(); sel == nil || sel.TextControl != in {
		t.Errorf("selection after input.select() = %+v, want one in the text field", sel)
	}
}

// TestSettingATextareaValueMovesTheSelectionOut: setting value replaces the
// textarea's text, so a selection in the removed text collapses at
// (textarea, 0) instead of keeping offsets past its new children.
func TestSettingATextareaValueMovesTheSelectionOut(t *testing.T) {
	doc := parseHTML(t, `<body><textarea id="ta">Selected</textarea></body>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, `
		var ta = document.getElementById("ta");
		ta.select();
		ta.value = "";
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	ta := doc.Root.ElementByID("ta")
	sel := engine.CurrentSelection()
	if sel == nil || sel.StartContainer != ta || sel.StartOffset != 0 || sel.EndContainer != ta || sel.EndOffset != 0 {
		t.Errorf("selection = %+v, want collapsed at (textarea, 0)", sel)
	}
}

// TestSelectNode: Range#selectNode(node) puts the start before node and the
// end after it, both in node's parent (Range::selectNode,
// core/dom/range.cc:1191-1233 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSelectNode(t *testing.T) {
	doc := parseHTML(t, `<p id="p"><i>a</i><b id="b">two</b><u>c</u></p>`)
	engine := New()
	doc.Scripts = append(doc.Scripts, checkAndThrowsScript+`
		var p = document.getElementById("p");
		var b = document.getElementById("b");
		var range = document.createRange();
		check("selectNode" in range, true, "has selectNode");
		function selects(node, parent, start, what) {
			range.selectNode(node);
			check(range.startContainer, parent, what + " start container");
			check(range.startOffset, start, what + " start offset");
			check(range.endContainer, parent, what + " end container");
			check(range.endOffset, start + 1, what + " end offset");
		}
		selects(b.firstChild, b, 0, "text node");
		selects(p.firstChild, p, 0, "first child");
		selects(p.lastChild, p, 2, "last child");
		selects(document.documentElement, document, 0, "document element");
		// A parent is all it takes: the tree need not be in the document.
		var detached = document.createElement("div");
		detached.appendChild(document.createElement("span"));
		selects(detached.firstChild, detached, 0, "child of a detached element");
		selects(b, p, 1, "element with siblings");
		getSelection().addRange(range);
	`)
	if err := engine.Execute(doc); err != nil {
		t.Fatal(err)
	}
	p := doc.Root.ElementByID("p")
	sel := engine.CurrentSelection()
	if sel == nil {
		t.Fatal("CurrentSelection() returned nil after addRange")
	}
	if sel.StartContainer != p || sel.StartOffset != 1 || sel.EndContainer != p || sel.EndOffset != 2 {
		t.Errorf("selection = (%v,%d)-(%v,%d), want (#p,1)-(#p,2)",
			sel.StartContainer, sel.StartOffset, sel.EndContainer, sel.EndOffset)
	}
}

// TestSelectNodeErrors: a node with no parent, which a document and a
// document fragment always are, throws InvalidNodeTypeError, and a value
// that is not a Node throws TypeError; neither moves the range.
func TestSelectNodeErrors(t *testing.T) {
	runDatasetScript(t, `<div id="d">x</div>`, checkAndThrowsScript+`
		var d = document.getElementById("d");
		var range = document.createRange();
		range.selectNodeContents(d);
		function rejects(fn, name, what) {
			throws(fn, name, what);
			check(range.startContainer, d, what + " start container");
			check(range.startOffset, 0, what + " start offset");
			check(range.endContainer, d, what + " end container");
			check(range.endOffset, 1, what + " end offset");
		}
		rejects(() => range.selectNode(document.createElement("div")), "InvalidNodeTypeError", "detached element");
		rejects(() => range.selectNode(document.createTextNode("t")), "InvalidNodeTypeError", "detached text node");
		rejects(() => range.selectNode(document.createDocumentFragment()), "InvalidNodeTypeError", "document fragment");
		rejects(() => range.selectNode(document), "InvalidNodeTypeError", "document");
		rejects(() => range.selectNode(), "TypeError", "no argument");
		rejects(() => range.selectNode(null), "TypeError", "null");
		rejects(() => range.selectNode({}), "TypeError", "plain object");
	`)
}

// TestRangeDocumentBoundary: the document is a Node, so selectNodeContents,
// setStart and setEnd take it (`Node node`, core/dom/range.idl:28-36 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and it reads back as itself.
func TestRangeDocumentBoundary(t *testing.T) {
	runDatasetScript(t, `<div>x</div>`, checkAndThrowsScript+`
		var range = document.createRange();
		range.selectNodeContents(document);
		check(range.startContainer, document, "selectNodeContents start container");
		check(range.endContainer, document, "selectNodeContents end container");
		range = document.createRange();
		range.setStart(document, 0);
		range.setEnd(document, 1);
		check(range.startContainer, document, "setStart container");
		check(range.startOffset, 0, "setStart offset");
		check(range.endContainer, document, "setEnd container");
		check(range.endOffset, 1, "setEnd offset");
	`)
}

// The Selection methods that take a Node take the document, which a Range's
// boundary container can be.
func TestSelectionTakesDocument(t *testing.T) {
	runDatasetScript(t, `<div>x</div>`, checkAndThrowsScript+`
		var selection = window.getSelection();
		selection.collapse(document, 0);
		check(selection.getRangeAt(0).startContainer, document, "collapse container");
		selection.selectAllChildren(document);
		var range = selection.getRangeAt(0);
		check(range.endContainer, document, "selectAllChildren container");
		check(range.startOffset, 0, "selectAllChildren start offset");
		check(range.endOffset, 1, "selectAllChildren end offset");
	`)
}

// TestFrameTextAreaLeavesPageSelection: a page script that focuses a textarea
// of its frame, or sets its value, leaves the page's selection alone, since a
// frame's node is not in the page's tree. Chrome 159 does the same.
func TestFrameTextAreaLeavesPageSelection(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html>
<body><p id="p">para</p><iframe id="frame" src="child.html"></iframe><script>
window.addEventListener("load", function () {
  getSelection().selectAllChildren(document.getElementById("p"));
  var ta = document.getElementById("frame").contentDocument.querySelector("textarea");
  function state() {
    var s = getSelection();
    return s.rangeCount ? s.rangeCount + " " + s.getRangeAt(0).startContainer.nodeName : "0";
  }
  ta.focus();
  document.body.setAttribute("data-focus", state());
  ta.value = "new";
  document.body.setAttribute("data-value", state());
});
</script>`, map[string]string{"child.html": `<!DOCTYPE html><body><textarea>abc</textarea>`})
	expectBodyAttr(t, doc, "data-focus", "1 P")
	expectBodyAttr(t, doc, "data-value", "1 P")
}
