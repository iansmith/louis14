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

// ShouldTrimAdjacent reports whether the space between two full-width
// punctuation characters is trimmed (ShouldTrimAdjacent,
// platform/fonts/shaping/text_spacing_trim.h:25 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (v TextSpacingTrim) ShouldTrimAdjacent() bool { return v != TextSpacingTrimSpaceAll }

// ShouldTrimStartOfParagraph reports whether full-width opening punctuation is
// trimmed at the start of the first line and of a line after a forced break
// (ShouldTrimStartOfParagraph, :29 of the same file).
func (v TextSpacingTrim) ShouldTrimStartOfParagraph() bool { return v == TextSpacingTrimTrimStart }

// ShouldTrimStartOfWrappedLine reports whether full-width opening punctuation
// is trimmed at the start of the other lines (ShouldTrimStartOfWrappedLine,
// :33 of the same file).
func (v TextSpacingTrim) ShouldTrimStartOfWrappedLine() bool {
	return v == TextSpacingTrimSpaceFirst || v == TextSpacingTrimTrimStart
}

// ShouldTrimEnd reports whether full-width closing punctuation is trimmed at
// the end of a line it does not fit on (ShouldTrimEnd, :38 of the same file).
func (v TextSpacingTrim) ShouldTrimEnd() bool { return v != TextSpacingTrimSpaceAll }
