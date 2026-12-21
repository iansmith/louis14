package layout

import (
	"testing"

	"louis14/pkg/css"
)

// Text in two languages is shaped apart: the language is part of the
// FontDescription, and ShouldBreakShapingBeforeText breaks at another font
// (third_party/blink/renderer/core/layout/inline/inline_node.cc:470-491 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCanMergeShapingContextAcrossLanguages(t *testing.T) {
	item := func(locale string) *InlineItem {
		style := css.NewStyle()
		style.Set("-webkit-locale", locale)
		return &InlineItem{Style: style}
	}
	if !canMergeShapingContext(item(`"ja"`), item(`"ja"`)) {
		t.Error("text in one language is not shaped together")
	}
	if canMergeShapingContext(item(`"ja"`), item("auto")) {
		t.Error("text in Japanese is shaped with text without a language")
	}
}
