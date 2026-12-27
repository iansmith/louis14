package js

import "testing"

// The value of a text field is in a shadow tree no script can see, and follows
// the value and the type however they change (TextFieldInputType::UpdateView,
// core/html/forms/text_field_input_type.cc:847-859 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A selection in it is reported at
// the field.
func TestTextFieldValueIsHiddenAndLive(t *testing.T) {
	if err := runChrome159Page(t, "text_field"); err != nil {
		t.Fatal(err)
	}
}
