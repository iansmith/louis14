package text

import "louis14/pkg/css"

// variationSelectorMode is what the shaper does with the variation selectors
// of the text, and of font-variant-emoji, when it looks a character's glyph
// up. Mirrors VariationSelectorMode (platform/fonts/shaping/
// variation_selector_mode.h:13-46 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type variationSelectorMode uint8

const (
	// kUseSpecifiedVariationSelector: font-variant-emoji: normal. The
	// selectors of the text count, and a character without one has the
	// first font of the list that has it.
	kUseSpecifiedVariationSelector variationSelectorMode = iota
	// kIgnoreVariationSelector: fonts are chosen by their order alone,
	// whatever selectors the text has.
	kIgnoreVariationSelector
	// kForceVariationSelector15: font-variant-emoji: text. An emoji without
	// a selector is looked up as if U+FE0E followed it.
	kForceVariationSelector15
	// kForceVariationSelector16: font-variant-emoji: emoji, the same with
	// U+FE0F.
	kForceVariationSelector16
	// kUseUnicodeDefaultPresentation: font-variant-emoji: unicode, the same
	// with the selector of the character's default presentation.
	kUseUnicodeDefaultPresentation
)

// shouldIgnoreVariationSelector reports whether the selectors of the text do
// not count. Mirrors ShouldIgnoreVariationSelector
// (platform/fonts/shaping/variation_selector_mode.cc:9-11 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func shouldIgnoreVariationSelector(mode variationSelectorMode) bool {
	return mode == kIgnoreVariationSelector
}

// useFontVariantEmojiVariationSelector reports whether font-variant-emoji
// gives an emoji without a selector one. Mirrors
// UseFontVariantEmojiVariationSelector (platform/fonts/shaping/
// variation_selector_mode.cc:13-17 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func useFontVariantEmojiVariationSelector(mode variationSelectorMode) bool {
	return mode == kForceVariationSelector15 || mode == kForceVariationSelector16 || mode == kUseUnicodeDefaultPresentation
}

// getVariationSelectorModeFromFontVariantEmoji returns the mode a segment is
// first shaped in. Mirrors
// GetVariationSelectorModeFromFontVariantEmoji (platform/fonts/shaping/
// variation_selector_mode.cc:19-32 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b
// and feb46ee808abee961e9321277b70b55697d3f8ad).
func getVariationSelectorModeFromFontVariantEmoji(fontVariantEmoji css.FontVariantEmoji) variationSelectorMode {
	switch fontVariantEmoji {
	case css.FontVariantEmojiText:
		return kForceVariationSelector15
	case css.FontVariantEmojiEmoji:
		return kForceVariationSelector16
	case css.FontVariantEmojiUnicode:
		return kUseUnicodeDefaultPresentation
	}
	return kUseSpecifiedVariationSelector
}
