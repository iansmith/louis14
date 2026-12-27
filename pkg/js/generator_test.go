package js

import "testing"

// What the consumer of a generator reads of the results its yield* passes on
// (LOU-1588).
func TestGeneratorDelegate(t *testing.T) { runChrome159Scenario(t, "generator_delegate") }
