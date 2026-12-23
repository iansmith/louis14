package text

import (
	"testing"

	"louis14/pkg/css"
)

// fonts/shaping/variation_selector_mode.cc:9-32 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestVariationSelectorModeFromFontVariantEmoji(t *testing.T) {
	for _, tc := range []struct {
		variantEmoji         css.FontVariantEmoji
		want                 variationSelectorMode
		usesFontVariantEmoji bool
	}{
		{css.FontVariantEmojiNormal, kUseSpecifiedVariationSelector, false},
		{css.FontVariantEmojiText, kForceVariationSelector15, true},
		{css.FontVariantEmojiEmoji, kForceVariationSelector16, true},
		{css.FontVariantEmojiUnicode, kUseUnicodeDefaultPresentation, true},
	} {
		mode := getVariationSelectorModeFromFontVariantEmoji(tc.variantEmoji)
		if mode != tc.want {
			t.Errorf("mode of %v = %v, want %v", tc.variantEmoji, mode, tc.want)
		}
		if got := useFontVariantEmojiVariationSelector(tc.want); got != tc.usesFontVariantEmoji {
			t.Errorf("useFontVariantEmojiVariationSelector(%v) = %v", tc.want, got)
		}
		if shouldIgnoreVariationSelector(tc.want) {
			t.Errorf("shouldIgnoreVariationSelector(%v) = true", tc.want)
		}
	}
	if !shouldIgnoreVariationSelector(kIgnoreVariationSelector) {
		t.Error("shouldIgnoreVariationSelector(kIgnoreVariationSelector) = false")
	}
	if useFontVariantEmojiVariationSelector(kIgnoreVariationSelector) {
		t.Error("useFontVariantEmojiVariationSelector(kIgnoreVariationSelector) = true")
	}
}
