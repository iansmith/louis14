package resource

import (
	"strings"
	"testing"

	"louis14/pkg/html"
)

// activeCounterStyleNames is the names of the @counter-style rules the
// renderer takes from doc in a viewport of the given size.
func activeCounterStyleNames(doc *html.Document, viewportWidth, viewportHeight float64) string {
	var names []string
	for _, rule := range collectCounterStyles(doc) {
		names = append(names, rule.Name)
	}
	return strings.Join(names, " ")
}

// A sheet that is not active defines no counter style: the renderer's
// @counter-style rules are those of the active sheets
// (StyleEngine::RuleSetForSheet,
// third_party/blink/renderer/core/css/style_engine.cc:1016-1022 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, returns no rule set for a
// sheet whose media does not match).
func TestCollectCounterStylesReadsActiveSheets(t *testing.T) {
	doc, err := html.Parse(`<style>@counter-style a { system: cyclic; symbols: "A" }</style>
		<style media="print">@counter-style b { system: cyclic; symbols: "B" }</style>
		<style media="not all">@counter-style c { system: cyclic; symbols: "C" }</style>
		<style media="(max-width: 100px)">@counter-style d { system: cyclic; symbols: "D" }</style>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	if got := activeCounterStyleNames(doc, 800, 600); got != "a" {
		t.Errorf("counter styles at 800px: %q, want %q", got, "a")
	}
	if got := activeCounterStyleNames(doc, 100, 600); got != "a d" {
		t.Errorf("counter styles at 100px: %q, want %q", got, "a d")
	}
}
