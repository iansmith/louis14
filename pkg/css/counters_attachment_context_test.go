package css

import (
	"math"
	"testing"

	"louis14/pkg/html"
)

// An increment that would take the counter out of the int range is ignored:
// the counter keeps its value. Mirrors CalculateCounterValue
// (core/css/counters_attachment_context.cc:102-111 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which adds with
// base::CheckAdd(...).ValueOrDefault(counter_current_value). The page of
// css-lists/counter-reset-increment-overflow-underflow.html: a reset to
// 2000000000 followed by three increments of 50000000 reads 2050000000,
// 2100000000, 2100000000.
func TestCounterIncrementThatWouldOverflowIsIgnored(t *testing.T) {
	cases := []struct {
		name      string
		reset     int
		increment int
		want      []int
	}{
		{"overflow", 2000000000, 50000000, []int{2050000000, 2100000000, 2100000000, 2100000000}},
		{"underflow", -2000000000, -50000000, []int{-2050000000, -2100000000, -2100000000, -2100000000}},
		{"up to the limit", math.MaxInt32 - 2, 1, []int{math.MaxInt32 - 1, math.MaxInt32, math.MaxInt32}},
		{"down to the limit", math.MinInt32 + 2, -1, []int{math.MinInt32 + 1, math.MinInt32, math.MinInt32}},
		{"one step too far", 5, math.MaxInt32, []int{5, 5}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parent := &html.Node{Type: html.ElementNode, TagName: "div"}
			c := NewCountersAttachmentContext()
			c.CreateCounter(parent, "c", tc.reset, false)
			for i, want := range tc.want {
				c.UpdateCounterValue(parent, "c", CounterIncrementType, tc.increment)
				got := c.GetCounterValues(parent, "c", true)
				if len(got) != 1 || got[0] != want {
					t.Fatalf("after increment %d: counter = %v, want [%d]", i+1, got, want)
				}
			}
		})
	}
}

// counter-set is not an addition: it replaces the value whatever the counter
// holds (CalculateCounterValue's IsSetOrReset branch, :106-108).
func TestCounterSetAtTheLimitReplacesTheValue(t *testing.T) {
	parent := &html.Node{Type: html.ElementNode, TagName: "div"}
	c := NewCountersAttachmentContext()
	c.CreateCounter(parent, "c", math.MaxInt32, false)
	c.UpdateCounterValue(parent, "c", CounterSetType, math.MinInt32)
	if got := c.GetCounterValues(parent, "c", true); len(got) != 1 || got[0] != math.MinInt32 {
		t.Fatalf("counter = %v, want [%d]", got, math.MinInt32)
	}
}
