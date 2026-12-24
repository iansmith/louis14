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
