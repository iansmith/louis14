package css

import "strings"

// TextIndentFlags are text-indent's keywords (Blink TextIndentFlags,
// core/style/text_indent_flags.h:12 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TextIndentFlags uint8

const (
	TextIndentEachLine TextIndentFlags = 1 << iota
	TextIndentHanging

	TextIndentDefault TextIndentFlags = 0
)

// GetTextIndentFlags returns text-indent's hanging and each-line keywords
// (ComputedStyle::GetTextIndentFlags, core/style/computed_style.h:1309-1312 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). GetTextIndent
// returns its length.
func (s *Style) GetTextIndentFlags() TextIndentFlags {
	_, flags := s.textIndent()
	return flags
}

// textIndent splits text-indent into its length, "" when s has none, and its
// keywords.
func (s *Style) textIndent() (length string, flags TextIndentFlags) {
	value, ok := s.Get("text-indent")
	if !ok {
		return "", TextIndentDefault
	}
	// One component is the length, keywords only coming beside it: layout
	// reads it as it stands, without tokenizing.
	if !strings.ContainsAny(value, cssWhitespace) {
		return value, TextIndentDefault
	}
	if value, ok = parseLonghandValue("text-indent", value); !ok {
		return "", TextIndentDefault
	}
	// parseTextIndent's order: the length, which may be a math function with
	// spaces in it, then the keywords.
	parts := splitShorthandParts(value)
	for _, keyword := range parts[1:] {
		switch keyword {
		case "hanging":
			flags |= TextIndentHanging
		case "each-line":
			flags |= TextIndentEachLine
		}
	}
	return parts[0], flags
}
