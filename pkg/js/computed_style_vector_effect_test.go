package js

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// getComputedStyle serializes vector-effect from the computed style: none
// when unset, and the keyword in lower case
// (VectorEffect::CSSValueFromComputedStyleInternal, css_properties.json5:6704
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestComputedStyle_VectorEffect(t *testing.T) {
	n := &html.Node{}
	styles := map[*html.Node]*css.Style{n: css.NewStyle()}
	c := &computedStyleAccessor{node: n, ctx: &domContext{layoutStyles: styles}}
	if got := c.resolve("vector-effect"); got != "none" {
		t.Errorf("unset vector-effect resolved to %q, want none", got)
	}
	set := css.NewStyle()
	set.Set("vector-effect", "Non-Scaling-Stroke")
	styles[n] = set
	if got := c.resolve("vector-effect"); got != "non-scaling-stroke" {
		t.Errorf("vector-effect: Non-Scaling-Stroke resolved to %q, want non-scaling-stroke", got)
	}
}
