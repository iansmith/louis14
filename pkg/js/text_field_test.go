package js

import (
	"testing"

	"louis14/pkg/html"
)

// The value of a text field is in a shadow tree no script can see, and follows
// the value and the type however they change (TextFieldInputType::UpdateView,
// core/html/forms/text_field_input_type.cc:847-859 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A selection in it is reported at
// the field.
func TestTextFieldValueIsHiddenAndLive(t *testing.T) {
	if err := runChrome159Page(t, "text_field"); err != nil {
		t.Fatal(err)
	}
}

// A script scrolls a text field's inner editor, whose box is the field's for
// scrolling (HTMLInputElement::GetLayoutBoxForScrolling,
// core/html/forms/html_input_element.cc:2600-2605 @
// feb46ee808abee961e9321277b70b55697d3f8ad); any other element scrolls its own.
func TestTextFieldScrollsItsInnerEditor(t *testing.T) {
	if err := runChrome159Page(t, "text_field_scroll"); err != nil {
		t.Fatal(err)
	}
}

// focus() scrolls a text field back to its caret, which is at the start of the
// value (HTMLInputElement::UpdateSelectionOnFocus,
// core/html/forms/html_input_element.cc:362-391 @
// feb46ee808abee961e9321277b70b55697d3f8ad); select() and scrollIntoView()
// leave its offset alone.
func TestTextFieldFocusScrollsToCaret(t *testing.T) {
	if err := runChrome159Page(t, "text_field_focus_scroll"); err != nil {
		t.Fatal(err)
	}
}

// -webkit-text-security is inherited (core/css/css_properties.json5:8138-8148 @
// feb46ee808abee961e9321277b70b55697d3f8ad), a password's is always disc, and
// no script reads the marks.
func TestTextSecurity(t *testing.T) {
	if err := runChrome159Page(t, "text_security"); err != nil {
		t.Fatal(err)
	}
}

// The offset is the inner editor's alone, with layout and without: two nodes
// that both had one would scroll twice.
func TestTextFieldKeepsNoScrollOffsetItself(t *testing.T) {
	const page = `<input id="field" style="width: 20px" value="a long value"><script>
		var field = document.getElementById("field");
		field.scrollLeft = 7;
		if (field.scrollLeft !== 7) throw new Error("scrollLeft = " + field.scrollLeft);
	</script>`
	for _, withLayout := range []bool{true, false} {
		doc := parseHTML(t, page)
		first, newEngine := firstLayout(doc, nil)
		var err error
		if withLayout {
			_, err = New().ExecuteWithLayout(doc, first, newEngine)
		} else {
			err = New().Execute(doc)
		}
		if err != nil {
			t.Fatal(err)
		}
		field := doc.Root.ElementByID("field")
		if got := field.ScrollOffset; got != (html.ScrollOffset{}) {
			t.Errorf("with layout %t: the field's own offset = %v, want none", withLayout, got)
		}
		if got, want := html.InnerEditor(field).ScrollOffset, (html.ScrollOffset{X: 7}); got != want {
			t.Errorf("with layout %t: the inner editor's offset = %v, want %v", withLayout, got, want)
		}
	}
}
