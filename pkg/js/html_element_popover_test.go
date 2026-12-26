package js

import "testing"

// The popover attribute, showPopover(), hidePopover(), togglePopover() and the
// style of a popover (HTMLElement, core/html/html_element.cc:1290-2660, and
// core/html/resources/html.css:1984-2016 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestPopover(t *testing.T) {
	runChrome159Scenario(t, "popover")
}

// The beforetoggle and toggle events, and the popovers that showing or hiding
// another one closes (HTMLElement::ShowPopoverInternal, HidePopoverInternal
// and HideAllPopoversUntil, core/html/html_element.cc:2002-2960 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestPopoverEvents(t *testing.T) {
	runChrome159Scenario(t, "popover_events")
}
