package css

import "louis14/pkg/wtf"

// TextTransform is not implemented yet.
type TextTransform uint8

const (
	TextTransformCapitalize TextTransform = 1 << iota
	TextTransformUppercase
	TextTransformLowercase
	TextTransformFullWidth
	TextTransformFullSizeKana
	TextTransformMathAuto
	TextTransformNone TextTransform = 0
)

// ApplyTextTransform is not implemented yet.
func (s *Style) ApplyTextTransform(text string, previousCharacter rune, offsetMap *wtf.TextOffsetMap) string {
	return text
}
