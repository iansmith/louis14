package js

import "testing"

// The popover attribute, showPopover(), hidePopover(), togglePopover() and the
// style of a popover (HTMLElement, core/html/html_element.cc:1290-2660, and
// core/html/resources/html.css:1984-2016 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestPopover(t *testing.T) {
	runChrome159Scenario(t, "popover",
		// The DOMExceptions script catches have no code.
		"NotSupportedError 9:", "NotSupportedError undefined:",
		"InvalidStateError 11:", "InvalidStateError undefined:",
		// getComputedStyle has the border box for the used width and height
		// of any element, and nothing for the initial position and
		// background-color or for the overflow of an <input>.
		"0px 0px 293px", "14px 14px 293px",
		"clip clip", " ",
		"inline static", "inline ",
		"rgba(0, 0, 0, 0)", "",
		// The font size of a form control is 13.3333px, not 40px / 3.
		"3.33333px", "3.33332px",
	)
}

// The beforetoggle and toggle events, and the popovers that showing or hiding
// another one closes (HTMLElement::ShowPopoverInternal, HidePopoverInternal
// and HideAllPopoversUntil, core/html/html_element.cc:2002-2960 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestPopoverEvents(t *testing.T) {
	runChrome159Scenario(t, "popover_events")
}
