package css

// TextSpacingTrim is the text-spacing-trim value (Blink TextSpacingTrim,
// platform/fonts/shaping/text_spacing_trim.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TextSpacingTrim string

const (
	TextSpacingTrimNormal     TextSpacingTrim = "normal"
	TextSpacingTrimSpaceAll   TextSpacingTrim = "space-all"
	TextSpacingTrimSpaceFirst TextSpacingTrim = "space-first"
	TextSpacingTrimTrimStart  TextSpacingTrim = "trim-start"
)

// GetTextSpacingTrim returns the text-spacing-trim value
// (FontDescription::GetTextSpacingTrim,
// platform/fonts/font_description.h:261 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetTextSpacingTrim() TextSpacingTrim {
	if value, ok := s.longhandValue("text-spacing-trim"); ok {
		return TextSpacingTrim(value)
	}
	return TextSpacingTrimNormal
}
