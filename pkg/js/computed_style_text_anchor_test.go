package js

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// getComputedStyle serializes text-anchor from the computed style: start
// when unset (TextAnchor::CSSValueFromComputedStyleInternal,
// css_properties.json5:6163 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestComputedStyle_TextAnchor(t *testing.T) {
	n := &html.Node{}
	styles := map[*html.Node]*css.Style{n: css.NewStyle()}
	c := &computedStyleAccessor{node: n, ctx: &domContext{layoutStyles: styles}}
	if got := c.resolve("text-anchor"); got != "start" {
		t.Errorf("unset text-anchor resolved to %q, want start", got)
	}
	styles[n].Set("text-anchor", "middle")
	if got := c.resolve("text-anchor"); got != "middle" {
		t.Errorf("text-anchor: middle resolved to %q, want middle", got)
	}
}
