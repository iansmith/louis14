package html

import "testing"

func editingTestDoc(t testing.TB, src string) *Document {
	t.Helper()
	doc, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return doc
}

// TestUpdateSelectionOnFocus checks that focusing a root editable element
// collapses the selection at its first position, and that focusing anything
// else leaves the selection alone. Mirrors Element::UpdateSelectionOnFocus
// (core/dom/element.cc:8559-8600 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// SetSelection(Collapse(FirstPositionInOrBeforeNode(*this))) for a root
// editable element, unless the selection is already in it.
func TestUpdateSelectionOnFocus(t *testing.T) {
	doc := editingTestDoc(t, `<div id=plain>a</div>`+
		`<div id=root contenteditable>test<span id=inner>x</span></div>`+
		`<div id=off contenteditable=false>b</div>`)
	root := doc.Root.ElementByID("root")
	inner := doc.Root.ElementByID("inner")

	doc.UpdateSelectionOnFocus(doc.Root.ElementByID("plain"))
	if doc.Selection != nil {
		t.Fatalf("focusing a non-editable element set the selection to %+v", *doc.Selection)
	}
	doc.UpdateSelectionOnFocus(doc.Root.ElementByID("off"))
	if doc.Selection != nil {
		t.Fatalf("focusing a contenteditable=false element set the selection to %+v", *doc.Selection)
	}

	doc.UpdateSelectionOnFocus(root)
	want := Range{StartContainer: root, StartOffset: 0, EndContainer: root, EndOffset: 0}
	if doc.Selection == nil || *doc.Selection != want {
		t.Fatalf("selection after focusing the root editable = %+v, want collapsed at (root, 0)", doc.Selection)
	}

	// A selection already in the root editable element is kept.
	kept := &Range{StartContainer: inner.Children[0], StartOffset: 1, EndContainer: inner.Children[0], EndOffset: 1}
	doc.Selection = kept
	doc.UpdateSelectionOnFocus(root)
	if doc.Selection != kept {
		t.Errorf("focusing the root editable replaced a selection already in it")
	}

	// A nested editable element is not a root editable element.
	doc.Selection = nil
	doc.UpdateSelectionOnFocus(inner)
	if doc.Selection != nil {
		t.Errorf("focusing a non-root editable element set the selection")
	}
}

// TestUpdateSelectionOnFocusTextArea: focusing a <textarea> puts the
// selection in it (HTMLTextAreaElement::UpdateSelectionOnFocus, core/html/
// forms/html_text_area_element.cc:402-417 @
// feb46ee808abee961e9321277b70b55697d3f8ad: RestoreCachedSelection), at
// (0, 0) before any edit or selection in it, whatever the selection was
// elsewhere. A selection already in the control is what it has cached, and
// stays. Chrome 159 reports the same through selectionStart and selectionEnd.
func TestUpdateSelectionOnFocusTextArea(t *testing.T) {
	// A <textarea> takes its own path whether or not it is editable content.
	doc := editingTestDoc(t, `<p id=p>p</p><textarea id=filled>test</textarea>`+
		`<textarea id=empty></textarea><textarea id=own contenteditable>own</textarea>`+
		`<div contenteditable><textarea id=nested>n</textarea></div><input id=in value=v>`)
	p := doc.Root.ElementByID("p")
	for _, id := range []string{"filled", "empty", "own", "nested"} {
		ta := doc.Root.ElementByID(id)
		doc.Selection = &Range{StartContainer: p, EndContainer: p, EndOffset: 1}
		doc.UpdateSelectionOnFocus(ta)
		want := Range{StartContainer: ta, EndContainer: ta, TextControl: ta}
		if doc.Selection == nil || *doc.Selection != want {
			t.Errorf("#%s: selection %+v, want collapsed at (textarea, 0) in the control", id, doc.Selection)
		}
	}

	// select(), blur, focus: the selection in the control is kept.
	filled := doc.Root.ElementByID("filled")
	doc.SelectTextControl(filled)
	selected := *doc.Selection
	doc.SetFocusedElement(nil)
	doc.FocusElement(filled, false, true)
	if doc.Selection == nil || *doc.Selection != selected {
		t.Errorf("selection after focusing the control again = %+v, want %+v", doc.Selection, selected)
	}

	// A text field has its text in its inner editor.
	in := doc.Root.ElementByID("in")
	doc.Selection = nil
	doc.UpdateSelectionOnFocus(in)
	editor := innerEditorOfTest(t, in)
	want := Range{StartContainer: editor, EndContainer: editor, TextControl: in}
	if doc.Selection == nil || *doc.Selection != want {
		t.Errorf("selection after focusing an <input> = %+v, want collapsed at (inner editor, 0)", doc.Selection)
	}
}

// TestUpdateSelectionOnFocusHostOfTextArea: a selection inside a textarea is
// not in the editing host around it, as the inner editor is in the control's
// shadow tree: focusing the host puts the caret at its start.
func TestUpdateSelectionOnFocusHostOfTextArea(t *testing.T) {
	doc := editingTestDoc(t, `<div id=h contenteditable>ab<textarea id=t>x</textarea></div>`)
	host, ta := doc.Root.ElementByID("h"), doc.Root.ElementByID("t")
	doc.FocusElement(ta, false, true)
	doc.FocusElement(host, false, true)
	want := Range{StartContainer: host, EndContainer: host}
	if doc.Selection == nil || *doc.Selection != want {
		t.Errorf("selection %+v, want collapsed at (host, 0)", doc.Selection)
	}
}

// TestSetTextAreaValueSelectionInControl: the selection in an unfocused
// <textarea> stands for the range it has cached, which setting a new value
// moves to the end (HTMLTextAreaElement::SetValueCommon, core/html/forms/
// html_text_area_element.cc:622-682 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Setting the value the control
// already has changes nothing (:639-642).
//
// The range itself is not stored: once the selection has left the control, or
// before it was ever in it, focusing gives (0, 0), where Blink restores what
// the control cached.
func TestSetTextAreaValueSelectionInControl(t *testing.T) {
	doc := editingTestDoc(t, `<textarea id=ta>old</textarea>`)
	ta := doc.Root.ElementByID("ta")
	doc.FocusElement(ta, false, true)

	doc.SetTextAreaValue(ta, "old")
	start := Range{StartContainer: ta, EndContainer: ta, TextControl: ta}
	if doc.Selection == nil || *doc.Selection != start {
		t.Fatalf("selection after setting the same value = %+v, want it where it was, %+v", doc.Selection, start)
	}

	doc.SetFocusedElement(nil)
	doc.SetTextAreaValue(ta, "new")
	doc.FocusElement(ta, false, true)
	end := len(ta.Children)
	want := Range{StartContainer: ta, StartOffset: end, EndContainer: ta, EndOffset: end, TextControl: ta}
	if doc.Selection == nil || *doc.Selection != want {
		t.Errorf("selection after blur, new value, focus = %+v, want the caret at the end %+v", doc.Selection, want)
	}
}

// TestSupportsFocus checks which elements can take focus as far as the DOM
// alone tells, among them a control in a disabled <fieldset>
// (ListedElement::UpdateAncestorDisabledState,
// core/html/forms/listed_element.cc:692-720 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and an SVG link
// (SVGAElement::SupportsFocus, core/svg/svg_a_element.cc:250-265 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); and what counts as a tabindex
// (ParseHTMLInteger, core/html/parser/html_parser_idioms.cc:143-173 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSupportsFocus(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      bool
	}{
		{"button", `<button id=t></button>`, true},
		{"enabled fieldset", `<fieldset><button id=t></button></fieldset>`, true},
		{"disabled fieldset", `<fieldset disabled><p><button id=t></button></p></fieldset>`, false},
		{"outer disabled fieldset", `<fieldset disabled><fieldset><button id=t></button></fieldset></fieldset>`, false},
		{"its legend", `<fieldset disabled><legend><b><button id=t></button></b></legend></fieldset>`, true},
		{"its second legend", `<fieldset disabled><legend></legend><legend><button id=t></button></legend></fieldset>`, false},
		{"a legend further in", `<fieldset disabled><div><legend><button id=t></button></legend></div></fieldset>`, false},
		{"legend of a fieldset in a disabled one", `<fieldset disabled><fieldset disabled><legend><button id=t></button></legend></fieldset></fieldset>`, false},
		// HTMLFieldSetElement::IsDisabledFormControl is false whatever its
		// attribute (html/forms/html_field_set_element.cc:240-245).
		{"disabled fieldset with a tabindex", `<fieldset id=t disabled tabindex=0></fieldset>`, true},
		{"link in a disabled fieldset", `<fieldset disabled><a id=t href="#"></a></fieldset>`, true},
		{"SVG link", `<svg><a id=t href="#"></a></svg>`, true},
		{"SVG link with xlink:href", `<svg><a id=t xlink:href="#"></a></svg>`, true},
		{"SVG link with an empty href", `<svg><a id=t href=""></a></svg>`, true},
		{"SVG a without href", `<svg><a id=t></a></svg>`, false},
		{"SVG link in editable content", `<div contenteditable><svg><a id=t href="#"></a></svg></div>`, false},
		// Whether a dialog is open is a matter of style, not of support.
		{"dialog", `<dialog id=t></dialog>`, true},
		{"iframe", `<iframe id=t></iframe>`, true},
		{"output", `<output id=t></output>`, false},
		{"option", `<select size=3><option id=t></select>`, false},
		{"option with a tabindex", `<select disabled size=3><option id=t tabindex=0></select>`, true},
		{"option in a drop-down", `<select><option id=t tabindex=0></select>`, false},
		{"disabled option", `<select size=3><option id=t disabled tabindex=0></select>`, false},
		{"option in a disabled optgroup", `<select size=3><optgroup disabled><option id=t tabindex=0></optgroup></select>`, false},
		{"optgroup with a tabindex", `<select size=3><optgroup id=t tabindex=0></optgroup></select>`, true},
		{"optgroup in a drop-down", `<select><optgroup id=t tabindex=0></optgroup></select>`, false},
		{"disabled optgroup", `<select size=3><optgroup id=t disabled tabindex=0></optgroup></select>`, false},
		{"SVG shape", `<svg><rect id=t /></svg>`, false},
		{"SVG shape with a tabindex", `<svg><g><rect id=t tabindex=0 /></g></svg>`, true},
		{"SVG element that is not graphics", `<svg><title id=t tabindex=0></title></svg>`, false},
		{"MathML", `<math><mi id=t tabindex=0></mi></math>`, true},
		{"MathML link", `<math><mi id=t href="#"></mi></math>`, false},
		{"largest tabindex", `<p id=t tabindex=2147483647></p>`, true},
		{"tabindex too large", `<p id=t tabindex=2147483648></p>`, false},
		{"smallest tabindex", `<p id=t tabindex=-2147483648></p>`, true},
		{"tabindex too small", `<p id=t tabindex=-2147483649></p>`, false},
		{"tabindex between other characters", `<p id=t tabindex=" +3x"></p>`, true},
		{"tabindex with two signs", `<p id=t tabindex="+-3"></p>`, false},
		{"tabindex without digits", `<p id=t tabindex="- 3"></p>`, false},
	} {
		if got := SupportsFocus(editingTestDoc(t, tc.src).Root.ElementByID("t"), false, false); got != tc.want {
			t.Errorf("%s: SupportsFocus = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestSetTextAreaValueLineEndings: CR LF and a lone CR in the new value are
// LF, before it is compared with the value the control has (SetValueCommon's
// NormalizeLineEndingsToLf, core/html/forms/html_text_area_element.cc:628-642
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestSetTextAreaValueLineEndings(t *testing.T) {
	doc := editingTestDoc(t, `<textarea id=ta></textarea>`)
	ta := doc.Root.ElementByID("ta")
	doc.SetTextAreaValue(ta, "a\nb")
	doc.SelectTextControl(ta) // from the start: a new value would put the caret at the end

	for _, same := range []string{"a\r\nb", "a\rb"} {
		doc.SetTextAreaValue(ta, same)
		if got := ta.TextFromChildren(); got != "a\nb" || doc.Selection.StartOffset != 0 {
			t.Errorf("value %q: text %q, selection from %d, want nothing changed", same, got, doc.Selection.StartOffset)
		}
	}
	doc.SetTextAreaValue(ta, "c\r\nd\re\n\r")
	if got, want := ta.TextFromChildren(), "c\nd\ne\n\n"; got != want {
		t.Errorf("text %q, want %q", got, want)
	}
}

// TestSetTextAreaValueDropsElementChildren: a textarea a script has put an
// element in is not "unchanged" by a value equal to its text nodes: the value
// getter reports the text of all its descendants, so the children are
// replaced and what is read is what was set. Blink's value comes from the text
// children alone (HTMLTextAreaElement::defaultValue, core/html/forms/
// html_text_area_element.cc:718-726 @
// feb46ee808abee961e9321277b70b55697d3f8ad); matching that needs the getter
// in pkg/js to change with this.
func TestSetTextAreaValueDropsElementChildren(t *testing.T) {
	doc := editingTestDoc(t, `<textarea id=ta></textarea>`)
	ta := doc.Root.ElementByID("ta")
	span := &Node{Type: ElementNode, TagName: "span"}
	span.AppendText("x")
	ta.AddChild(span)

	doc.SetTextAreaValue(ta, "")
	if n := len(ta.Children); n != 0 {
		t.Fatalf("value set to \"\": %d children left, want none", n)
	}
}
