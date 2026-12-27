package js

import "testing"

// The label of an <input type=button|submit|reset> is in a shadow tree no
// script can see, and follows the value and the type however they change
// (BaseButtonInputType::ValueAttributeChanged, core/html/forms/
// base_button_input_type.cc:67-70 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestInputButtonLabelIsHiddenAndLive(t *testing.T) {
	if err := runChrome159Page(t, "input_button"); err != nil {
		t.Fatal(err)
	}
}
