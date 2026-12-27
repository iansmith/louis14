package js

import "testing"

// The slider of an <input type=range> is in a shadow tree no script can see,
// and is there only as long as the input is a range (HTMLInputElement::
// UpdateType, core/html/forms/html_input_element.cc:453-534 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRangeInputSliderIsHiddenAndLive(t *testing.T) {
	if err := runChrome159Page(t, "range_input"); err != nil {
		t.Fatal(err)
	}
}
