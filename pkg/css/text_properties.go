package css

// Typed getters of the CSS text properties whose values need no file of their
// own. The others are beside their types, in files named as Blink's.

// GetHyphenationString returns the hyphenate-character string, and false
// for auto, which Blink holds as a null string (ComputedStyle::
// HyphenationString).
func (s *Style) GetHyphenationString() (string, bool) {
	return "", false
}

// TextAutospace is the text-autospace value (Blink ETextAutospace,
// text-autospace in css_properties.json5:6343 @
// feb46ee808abee961e9321277b70b55697d3f8ad, whose initial value is
// no-autospace).
type TextAutospace string

const (
	TextAutospaceNormal      TextAutospace = "normal"
	TextAutospaceNoAutospace TextAutospace = "no-autospace"
)

// GetTextAutospace returns the text-autospace value (ComputedStyle::
// TextAutospace).
func (s *Style) GetTextAutospace() TextAutospace {
	return TextAutospaceNoAutospace
}

// FontVariationAxis is one `<string> <number>` of font-variation-settings.
type FontVariationAxis struct {
	Tag   string
	Value float64
}

// GetFontVariationSettings returns the font-variation-settings axes sorted by
// tag, nil for normal (Blink FontDescription::VariationSettings).
func (s *Style) GetFontVariationSettings() []FontVariationAxis {
	return nil
}

// GetFontLanguageOverride returns the OpenType language system of
// font-language-override, "" for normal (Blink FontDescription::
// FontLanguageOverride).
func (s *Style) GetFontLanguageOverride() string {
	return ""
}
