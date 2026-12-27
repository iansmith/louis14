package html

import "testing"

// TestIsTextControl: a <textarea> is always a text control, an <input> when
// its type is a text field (HTMLInputElement::IsTextField →
// InputType::IsTextFieldInputType, core/html/forms/input_type.h:162-169 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b: email, password, search,
// telephone, url, text, number). A missing or unknown type is the text
// state.
func TestIsTextControl(t *testing.T) {
	doc := editingTestDoc(t, `<textarea id=ta></textarea><input id=none><input id=text type=TEXT>`+
		`<input id=unknown type=bogus><input id=number type=number><input id=password type=password>`+
		`<input id=search type=search><input id=tel type=tel><input id=url type=url><input id=email type=email>`+
		`<input id=checkbox type=checkbox><input id=range type=range><input id=button type=button>`+
		`<input id=hidden type=hidden><input id=date type=date><input id=file type=file>`+
		`<select id=select></select><div id=div></div>`)
	want := map[string]bool{
		"ta": true, "none": true, "text": true, "unknown": true, "number": true, "password": true,
		"search": true, "tel": true, "url": true, "email": true,
		"checkbox": false, "range": false, "button": false, "hidden": false, "date": false, "file": false,
		"select": false, "div": false,
	}
	for id, w := range want {
		if got := IsTextControl(doc.Root.ElementByID(id)); got != w {
			t.Errorf("IsTextControl(#%s) = %v, want %v", id, got, w)
		}
	}
}

// TestSelectTextControl: select() on a text control selects all of its text
// and focuses it; the focus does not replace that selection. Mirrors
// TextControlElement::select (core/html/forms/text_control_element.cc:
// 345-353 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSelectTextControl(t *testing.T) {
	doc := editingTestDoc(t, `<div id=ed contenteditable>edit</div>`+
		`<textarea id=ta>Selected Selected </textarea><input id=box type=checkbox>`)
	ta := doc.Root.ElementByID("ta")
	ed := doc.Root.ElementByID("ed")

	// A selection elsewhere is replaced: the frame has one selection.
	doc.Selection = &Range{StartContainer: ed, StartOffset: 0, EndContainer: ed, EndOffset: 1}
	doc.SelectTextControl(ta)
	if doc.FocusedElement != ta {
		t.Fatalf("focused element after select() = %v, want the textarea", doc.FocusedElement)
	}
	// The range is in the control's inner editor, a UA shadow tree;
	// TextControl records the host so the Selection API can report it at
	// the host, as Blink's DomSelection does.
	want := Range{StartContainer: ta, StartOffset: 0, EndContainer: ta, EndOffset: len(ta.Children), TextControl: ta}
	if doc.Selection == nil || *doc.Selection != want {
		t.Fatalf("selection after select() = %+v, want the textarea's contents %+v", doc.Selection, want)
	}
	if want.EndOffset == 0 {
		t.Fatal("the textarea has no text child to select")
	}

	// An <input> that is not a text field has no text to select: select()
	// only focuses it (SetSelectionRange returns early for !IsTextControl,
	// text_control_element.cc:579-580 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), leaving the selection where it
	// was.
	box := doc.Root.ElementByID("box")
	kept := doc.Selection
	doc.SelectTextControl(box)
	if doc.FocusedElement != box {
		t.Errorf("focused element after select() on a checkbox = %v, want the checkbox", doc.FocusedElement)
	}
	if doc.Selection != kept {
		t.Errorf("select() on a checkbox changed the selection to %+v", doc.Selection)
	}
}

// TestSelectTextControlNotFocusable: select() on a text control that cannot
// take focus changes neither focus nor the selection. Element::Focus returns
// for a node that is not connected or not focusable (core/dom/element.cc:
// 8305 and :8369 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a
// form control disabled by itself or by its <fieldset> is not focusable
// (HTMLFormControlElement::SupportsFocus, core/html/forms/
// html_form_control_element.cc:344-347 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// SetSelectionRange then only caches the range for an unfocused control
// (text_control_element.cc:593-598 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSelectTextControlNotFocusable(t *testing.T) {
	doc := editingTestDoc(t, `<div id=ed contenteditable>edit</div>`+
		`<textarea id=disabled disabled>a</textarea><input id=hidden type=hidden value=h>`+
		`<fieldset disabled><legend><textarea id=legend>l</textarea></legend><textarea id=fieldset>f</textarea></fieldset>`)
	ed := doc.Root.ElementByID("ed")
	detached := &Node{Type: ElementNode, TagName: "textarea"}
	detached.AppendText("x")
	for _, control := range []*Node{doc.Root.ElementByID("disabled"), doc.Root.ElementByID("hidden"), doc.Root.ElementByID("fieldset"), detached} {
		doc.FocusElement(ed, false, true)
		before := *doc.Selection
		doc.SelectTextControl(control)
		if doc.FocusedElement != ed {
			t.Errorf("select() on <%s> moved focus to %v", control.TagName, doc.FocusedElement)
		}
		if *doc.Selection != before {
			t.Errorf("select() on <%s> changed the selection to %+v", control.TagName, *doc.Selection)
		}
	}

	// A disabled <fieldset> does not disable the controls in its first
	// <legend> (ListedElement::UpdateAncestorDisabledState, core/html/forms/
	// listed_element.cc:692-720 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	legend := doc.Root.ElementByID("legend")
	doc.SelectTextControl(legend)
	if doc.FocusedElement != legend {
		t.Errorf("select() in the legend of a disabled fieldset left focus on %v", doc.FocusedElement)
	}
}

// TestFocusElementIgnoresWhatItCannotFocus: FocusElement on a node
// SetFocusedElement refuses (a text node) leaves its state and the
// selection alone.
func TestFocusElementIgnoresWhatItCannotFocus(t *testing.T) {
	doc := editingTestDoc(t, `<div id=root contenteditable>text</div>`)
	text := doc.Root.ElementByID("root").Children[0]
	doc.FocusElement(text, true, true)
	if doc.FocusedElement != nil || text.FocusVisibleSuppressed || doc.Selection != nil {
		t.Errorf("FocusElement(text node): focused %v, suppressed %v, selection %+v",
			doc.FocusedElement, text.FocusVisibleSuppressed, doc.Selection)
	}
	doc.FocusElement(nil, true, true) // must not panic
}

// TestRemoveChildren: removing all of a node's children detaches them and
// moves every live-range boundary inside the node to (node, 0). Mirrors
// ContainerNode::RemoveChildren → Document::NodeChildrenWillBeRemoved →
// Range::NodeChildrenWillBeRemoved (core/dom/container_node.cc:1105-1125,
// core/dom/document.cc:6319-6338 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRemoveChildren(t *testing.T) {
	doc := editingTestDoc(t, `<div id=d>a<b>bb</b>c</div><p id=p>p</p>`)
	d := doc.Root.ElementByID("d")
	p := doc.Root.ElementByID("p")
	b := d.Children[1]
	doc.Selection = &Range{StartContainer: b.Children[0], StartOffset: 1, EndContainer: d, EndOffset: 3}
	other := &Range{StartContainer: d, StartOffset: 2, EndContainer: p, EndOffset: 1}
	doc.LiveRanges = append(doc.LiveRanges, other)
	children := d.Children

	doc.RemoveChildren(d)

	if len(d.Children) != 0 {
		t.Fatalf("d still has %d children", len(d.Children))
	}
	for _, c := range children {
		if c.Parent != nil {
			t.Errorf("removed child %v keeps its parent", c)
		}
	}
	if want := (Range{StartContainer: d, EndContainer: d}); *doc.Selection != want {
		t.Errorf("selection = %+v, want collapsed at (d, 0)", *doc.Selection)
	}
	if want := (Range{StartContainer: d, EndContainer: p, EndOffset: 1}); *other != want {
		t.Errorf("live range = %+v, want (d, 0)-(p, 1)", *other)
	}
}

// TestRemovingATextControlEndsItsSelection: once the control leaves the
// tree the selection is no longer in its inner editor, so the range stops
// naming it.
func TestRemovingATextControlEndsItsSelection(t *testing.T) {
	doc := editingTestDoc(t, `<div id=w><textarea id=ta>abc</textarea></div>`)
	w := doc.Root.ElementByID("w")
	doc.SelectTextControl(doc.Root.ElementByID("ta"))
	doc.NotifyNodeDetached(w)
	if doc.Selection.TextControl != nil {
		t.Errorf("selection after removing the control's ancestor = %+v, still in the control", *doc.Selection)
	}
}

// TestSetTextAreaValue: setting a <textarea>'s value replaces its text and,
// when it is focused, puts the caret at the end of the new value
// (HTMLTextAreaElement::setValueForBinding → SetValueCommon with
// kSetSelectionToEnd → SetSelectionRange(end, end),
// core/html/forms/html_text_area_element.cc:547-560, 627-630 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An unfocused control only
// caches that range, so the selection elsewhere stays.
func TestSetTextAreaValue(t *testing.T) {
	doc := editingTestDoc(t, `<p id=p>p</p><textarea id=ta>Selected</textarea>`)
	ta := doc.Root.ElementByID("ta")
	p := doc.Root.ElementByID("p")

	elsewhere := &Range{StartContainer: p, EndContainer: p, EndOffset: 1}
	doc.Selection = elsewhere
	doc.SetTextAreaValue(ta, "new")
	if doc.Selection != elsewhere || ta.TextFromChildren() != "new" {
		t.Errorf("unfocused: selection %+v, text %q", doc.Selection, ta.TextFromChildren())
	}

	doc.SelectTextControl(ta)
	doc.SetTextAreaValue(ta, "hello")
	end := len(ta.Children)
	want := Range{StartContainer: ta, StartOffset: end, EndContainer: ta, EndOffset: end, TextControl: ta}
	if ta.TextFromChildren() != "hello" || doc.Selection == nil || *doc.Selection != want {
		t.Errorf("focused: text %q, selection %+v, want the caret at the end %+v", ta.TextFromChildren(), doc.Selection, want)
	}
}
