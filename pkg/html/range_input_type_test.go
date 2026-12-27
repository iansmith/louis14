package html

import "testing"

// The user-agent shadow tree of an <input> is the one of its current type,
// whatever it was before: HTMLInputElement::UpdateType takes the old one out
// and makes the new one (core/html/forms/html_input_element.cc:453-534). A
// slider has a container, a track and a thumb (RangeInputType::
// CreateShadowSubtree, range_input_type.cc:273-291; the ids are those of
// core/html/shadow/shadow_element_names.json5:69-75), a button the text of its
// label. A type without a tree leaves the shadow root, empty (InputTypeView::
// DestroyShadowSubtree, input_type_view.cc:171-174). All @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestInputTypeChangeReplacesShadowTree(t *testing.T) {
	const slider, button, none = "input#input([div(div#track(div#thumb))])", "input#input(['30'])", "input#input([])"
	const innerEditor = "input#input([div('30')])"
	want := map[string]string{
		"range": slider, "RANGE": slider, "button": button, "submit": button, "reset": button,
		"text": innerEditor, "": innerEditor, "password": innerEditor, "number": innerEditor,
		"checkbox": none, "hidden": none, "date": none,
	}
	doc := editingTestDoc(t, `<input id=input value=30>`)
	input := doc.Root.ElementByID("input")
	previous := ""
	for _, kind := range []string{
		"range", "RANGE", "button", "range", "text", "range", "submit", "reset", "range", "checkbox",
		"button", "text", "range", "hidden", "range", "", "date", "password", "number", "button", "number", "checkbox",
	} {
		input.Attributes["type"] = kind
		// A second pass changes nothing.
		for range 2 {
			doc.ProcessScheduledShadowTreeCreationsNow()
			if got := treeText(input); got != want[kind] {
				t.Errorf("type %q after %q: the shadow tree is %s, want %s", kind, previous, got, want[kind])
			}
		}
		previous = kind
	}
}
