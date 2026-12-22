package css

// TextJustify is the text-justify value (Blink TextJustify,
// platform/text/text_justify.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TextJustify string

const (
	TextJustifyAuto           TextJustify = "auto"
	TextJustifyNone           TextJustify = "none"
	TextJustifyInterCharacter TextJustify = "inter-character"
	TextJustifyInterWord      TextJustify = "inter-word"
)

// GetTextJustify returns the text-justify value (ComputedStyle::
// GetTextJustify, text-justify in core/css/css_properties.json5:6355 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetTextJustify() TextJustify {
	if value, ok := s.longhandValue("text-justify"); ok {
		return TextJustify(value)
	}
	return TextJustifyAuto
}
