package layout

import (
	"testing"

	"louis14/pkg/css"
)

// Text in two languages is shaped apart: the language is part of the
// FontDescription, and ShouldBreakShapingBeforeText breaks at another font
// (third_party/blink/renderer/core/layout/inline/inline_node.cc:470-491 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestEqualFont_Languages(t *testing.T) {
	style := func(locale string) *css.Style {
		style := css.NewStyle()
		style.Set("-webkit-locale", locale)
		return style
	}
	if !equalFont(style(`"ja"`), style(`"ja"`)) {
		t.Error("text in one language is not shaped together")
	}
	if equalFont(style(`"ja"`), style("auto")) {
		t.Error("text in Japanese is shaped with text without a language")
	}
}
