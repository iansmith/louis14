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
	want := Range{StartContainer: ta, StartOffset: 0, EndContainer: ta, EndOffset: len(ta.Children)}
	if doc.Selection == nil || *doc.Selection != want {
		t.Fatalf("selection after select() = %+v, want the textarea's contents %+v", doc.Selection, want)
	}
	if want.EndOffset == 0 {
		t.Fatal("the textarea has no text child to select")
	}

	// An <input> that is not a text field has no text to select: select()
	// only focuses it (SetSelectionRange returns early for !IsTextControl,
	// text_control_element.cc:579-580), leaving the selection where it was.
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
