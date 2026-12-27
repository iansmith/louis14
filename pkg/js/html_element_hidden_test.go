package js

import "testing"

// HTMLElement.hidden (core/html/html_element.idl:33, HTMLElement::hidden and
// ::setHidden, core/html/html_element.cc:1238-1286 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and the box the element has then.
func TestHTMLElementHidden(t *testing.T) { runChrome159Scenario(t, "html_element_hidden") }
