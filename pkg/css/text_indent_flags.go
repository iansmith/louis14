package css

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
// (ComputedStyle::TextIndentFlags). GetTextIndent returns its length.
func (s *Style) GetTextIndentFlags() TextIndentFlags {
	return TextIndentDefault
}
