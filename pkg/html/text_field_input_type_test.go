package html

import "testing"

// innerEditorOfTest returns the inner editor of a text field, the one child
// of its user-agent shadow root.
func innerEditorOfTest(t *testing.T, input *Node) *Node {
	t.Helper()
	root := input.UserAgentShadowRoot()
	if root == nil || len(root.RootNode().Children) != 1 {
		t.Fatalf("the shadow tree is %s, want an inner editor", treeText(input))
	}
	return root.RootNode().Children[0]
}

// The inner editor holds the value as the type sanitizes it (SanitizeValue of
// TextFieldInputType, core/html/forms/text_field_input_type.cc:645-655, and
// NumberInputType, number_input_type.cc:367-373, both @
// feb46ee808abee961e9321277b70b55697d3f8ad; EmailInputType,
// email_input_type.cc:284-294, and URLInputType, url_input_type.cc:59-62, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and nothing when that is empty.
func TestInnerEditorValue(t *testing.T) {
	for _, tc := range []struct{ kind, value, want string }{
		{"text", "abc", "abc"},
		{"text", "", ""},
		{"text", " a  b ", " a  b "},
		{"text", "a\r\nb\nc\r", "abc"},
		{"foo", "a\nb", "ab"},
		{"search", " a\n", " a"},
		{"tel", " a\n", " a"},
		{"password", " a\nb ", " ab "},
		{"number", "12", "12"},
		{"number", "-1.5e3", "-1.5e3"},
		{"number", "abc", ""},
		{"number", " 5", ""},
		{"number", "1e999", ""},
		{"email", " a@b.c \n", "a@b.c"},
		{"email", " a , b ", "a , b"},
		{"url", "\t http://a/ b \n", "http://a/ b"},
	} {
		doc := editingTestDoc(t, `<input id=in>`)
		in := doc.Root.ElementByID("in")
		in.Attributes["type"], in.Attributes["value"] = tc.kind, tc.value
		doc.ProcessScheduledShadowTreeCreationsNow()
		editor := innerEditorOfTest(t, in)
		if got := editor.TextFromChildren(); got != tc.want {
			t.Errorf("type=%s value=%q: the inner editor has %q, want %q", tc.kind, tc.value, got, tc.want)
		}
		if children := len(editor.Children); (children > 0) != (tc.want != "") || children > 1 {
			t.Errorf("type=%s value=%q: the inner editor has %d children", tc.kind, tc.value, children)
		}
		if len(in.Children) != 0 {
			t.Errorf("type=%s: the <input> itself has children", tc.kind)
		}
	}

	doc := editingTestDoc(t, `<input id=in type=email multiple value=" a , b,c ">`)
	doc.ProcessScheduledShadowTreeCreationsNow()
	if got := innerEditorOfTest(t, doc.Root.ElementByID("in")).TextFromChildren(); got != "a,b,c" {
		t.Errorf("type=email multiple: the inner editor has %q, want %q", got, "a,b,c")
	}
}

// select() selects the content of the inner editor, which it may be the first
// to need. A new value puts the selection in the field at its end
// (TextFieldSelectionBehavior::kSetSelectionToEnd, text_field_input_type.cc:
// 209-212 @ feb46ee808abee961e9321277b70b55697d3f8ad); the same value leaves it alone.
func TestSelectionInTextField(t *testing.T) {
	doc := editingTestDoc(t, `<input id=in value=abc><input id=empty>`)
	in, empty := doc.Root.ElementByID("in"), doc.Root.ElementByID("empty")

	doc.SelectTextControl(empty)
	editor := innerEditorOfTest(t, empty)
	want := Range{StartContainer: editor, EndContainer: editor, TextControl: empty}
	if doc.Selection == nil || *doc.Selection != want {
		t.Errorf("select() on an empty field: %+v, want collapsed in its inner editor", doc.Selection)
	}

	doc.SelectTextControl(in)
	editor = innerEditorOfTest(t, in)
	selected := Range{StartContainer: editor, EndContainer: editor, EndOffset: 1, TextControl: in}
	if doc.Selection == nil || *doc.Selection != selected {
		t.Fatalf("select(): %+v, want the content of the inner editor", doc.Selection)
	}
	doc.ProcessScheduledShadowTreeCreationsNow()
	if *doc.Selection != selected {
		t.Errorf("selection after an update without a change: %+v", *doc.Selection)
	}

	in.Attributes["value"] = "defg"
	doc.ProcessScheduledShadowTreeCreationsNow()
	want = Range{StartContainer: editor, StartOffset: 1, EndContainer: editor, EndOffset: 1, TextControl: in}
	if *doc.Selection != want {
		t.Errorf("selection after a new value: %+v, want collapsed at the end", *doc.Selection)
	}

	// The inner editor goes, and the selection stays where it was.
	in.Attributes["type"] = "checkbox"
	doc.ProcessScheduledShadowTreeCreationsNow()
	root := in.UserAgentShadowRoot().RootNode()
	want = Range{StartContainer: root, EndContainer: root, TextControl: in}
	if doc.Selection == nil || *doc.Selection != want {
		t.Errorf("selection after the field became a checkbox: %+v, want collapsed at (shadow root, 0)", doc.Selection)
	}
}
