package js

import "testing"

// Regular expressions with characters above U+FFFF find what they do in
// Chrome 159, and what is a syntax error there is one here (LOU-1588).
func TestRegExp(t *testing.T) { runChrome159Scenario(t, "regexp") }
