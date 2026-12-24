package css

import (
	"strings"
	"unicode/utf8"

	"louis14/pkg/text/character"
	"louis14/pkg/wtf"
)

// TextTransform is ETextTransform (core/style/computed_style_constants.h @
// feb46ee808abee961e9321277b70b55697d3f8ad): the keywords of text-transform
// as flags, since a case keyword, full-width and full-size-kana combine.
type TextTransform uint8

const (
	TextTransformCapitalize TextTransform = 1 << iota
	TextTransformUppercase
	TextTransformLowercase
	TextTransformFullWidth
	TextTransformFullSizeKana
	TextTransformMathAuto
	TextTransformNone TextTransform = 0

	textTransformCaseKeywords = TextTransformCapitalize | TextTransformUppercase | TextTransformLowercase
)

// textTransformKeywords are the keywords of text-transform that set a flag,
// in the order a value is serialized in: the case keyword, full-width,
// full-size-kana. The one table of them, for the parser and for
// GetTextTransform.
var textTransformKeywords = [...]struct {
	keyword string
	flag    TextTransform
}{
	{"capitalize", TextTransformCapitalize},
	{"uppercase", TextTransformUppercase},
	{"lowercase", TextTransformLowercase},
	{"full-width", TextTransformFullWidth},
	{"full-size-kana", TextTransformFullSizeKana},
	{"math-auto", TextTransformMathAuto},
}

// textTransformFlag is the flag of a text-transform keyword in lower case,
// and none for `none` and for anything else.
func textTransformFlag(keyword string) TextTransform {
	for _, entry := range textTransformKeywords {
		if entry.keyword == keyword {
			return entry.flag
		}
	}
	return TextTransformNone
}

// parseTextTransform is css_parsing_utils::ConsumeTextTransform (core/css/
// properties/css_parsing_utils.cc:9325-9383 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :9318 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): `none | [capitalize |
// uppercase | lowercase] || full-width || full-size-kana | math-auto`,
// serialized with the case keyword first, then full-width, then
// full-size-kana. Blink has full-width, full-size-kana and their
// combinations behind CSSTextTransformFullWidth, CSSTextTransformFullSizeKana
// and CSSTextTransformMultiKeyword (experimental @ feb46ee8,
// platform/runtime_enabled_features.json5:2285-2306); they are on here, as
// they are where the tests of them run.
func parseTextTransform(stream *CSSParserTokenStream) (string, bool) {
	// none and math-auto stand alone.
	for _, alone := range [...]string{"none", "math-auto"} {
		if ConsumeIfIdent(stream, alone) {
			return alone, true
		}
	}

	var transform TextTransform
	for stream.Peek().GetType() == IdentToken {
		flag := textTransformFlag(asciiToLower(stream.Peek().Value()))
		kind := flag
		if flag&textTransformCaseKeywords != 0 {
			kind = textTransformCaseKeywords
		}
		// Not a keyword that combines, or a second one of its kind.
		if flag == TextTransformNone || flag == TextTransformMathAuto || transform&kind != 0 {
			break
		}
		transform |= flag
		stream.ConsumeIncludingWhitespace()
	}
	if transform == TextTransformNone {
		return "", false
	}

	var keywords []string
	for _, entry := range textTransformKeywords {
		if transform&entry.flag != 0 {
			keywords = append(keywords, entry.keyword)
		}
	}
	return strings.Join(keywords, " "), true
}

// GetTextTransform is ComputedStyle::TextTransform: the flags of the
// keywords of the computed value, which parseTextTransform wrote.
func (s *Style) GetTextTransform() TextTransform {
	value, _ := s.Get("text-transform")
	var transform TextTransform
	for keyword := range strings.FieldsSeq(value) {
		transform |= textTransformFlag(keyword)
	}
	return transform
}

// ApplyTextTransform is ComputedStyle::ApplyTextTransform (core/style/
// computed_style.cc:1969-2034 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// :1968 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): text as text-transform
// makes it, in the order case keyword, full-width, full-size-kana, with the
// case mapping of the content language. previousCharacter is the character
// before the text, which says whether capitalize is at the start of a word.
// The places where the length changes are added to offsetMap, which may be
// nil.
//
// Blink's offsets are UTF-16 code units, in which full-width changes no
// length; the offsets here are bytes, in which it does, so full-width has a
// map of its own and composes it as Blink does that of full-size-kana.
func (s *Style) ApplyTextTransform(text string, previousCharacter rune, offsetMap *wtf.TextOffsetMap) string {
	transform := s.GetTextTransform()
	if transform == TextTransformNone {
		return text
	}
	if transform == TextTransformMathAuto {
		return applyMathAutoTransform(text, offsetMap)
	}

	result := text
	caseMap := wtf.NewCaseMap(wtf.NewCaseMapLocale(s.Locale()))
	switch {
	case transform&TextTransformCapitalize != 0:
		result = caseMap.ToTitle(result, offsetMap, previousCharacter)
	case transform&TextTransformUppercase != 0:
		result = caseMap.ToUpper(result, offsetMap)
	case transform&TextTransformLowercase != 0:
		result = caseMap.ToLower(result, offsetMap)
	}

	if transform&TextTransformFullWidth != 0 {
		preserveWhiteSpace := s.GetWhiteSpace().ShouldPreserveWhiteSpaces()
		result = composeTextTransform(text, result, offsetMap, func(codePoint rune) rune {
			// Non-BMP characters are not affected by full-width, and a
			// space that white space processing can collapse stays a space
			// (ApplyFullwidthTransform, computed_style.cc:1890-1916 @
			// feb46ee8).
			if codePoint > 0xffff || codePoint == ' ' && !preserveWhiteSpace {
				return codePoint
			}
			return character.FullwidthVariant(codePoint)
		})
	}
	if transform&TextTransformFullSizeKana != 0 {
		result = composeTextTransform(text, result, offsetMap, character.FullSizeKanaVariant)
	}
	return result
}

// composeTextTransform maps each character of intermediate, which the
// transforms before made of source with offsetMap, through variant, and
// makes offsetMap the map from source to the result. It is
// ApplyFullSizeKanaTransform with the composing of its caller
// (computed_style.cc:1918-1945 and 2014-2031 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func composeTextTransform(source, intermediate string, offsetMap *wtf.TextOffsetMap, variant func(rune) rune) string {
	var stepMap wtf.TextOffsetMap
	var result strings.Builder
	result.Grow(len(intermediate))
	for offset := 0; offset < len(intermediate); {
		codePoint, size := utf8.DecodeRuneInString(intermediate[offset:])
		offset += size
		transformed := variant(codePoint)
		if transformed == codePoint {
			// The bytes themselves, which need not be a character.
			result.WriteString(intermediate[offset-size : offset])
			continue
		}
		result.WriteRune(transformed)
		if utf8.RuneLen(transformed) != size {
			stepMap.Append(offset, result.Len())
		}
	}
	if offsetMap != nil && !stepMap.IsEmpty() {
		*offsetMap = wtf.NewTextOffsetMap(len(source), offsetMap, len(intermediate), &stepMap, result.Len())
	}
	return result.String()
}

// applyMathAutoTransform is ApplyMathAutoTransform (computed_style.cc:
// 1947-1965 @ feb46ee808abee961e9321277b70b55697d3f8ad): a text of one
// character of the BMP becomes its italic mathematical form.
func applyMathAutoTransform(text string, offsetMap *wtf.TextOffsetMap) string {
	codePoint, size := utf8.DecodeRuneInString(text)
	if size != len(text) || codePoint > 0xffff || codePoint == utf8.RuneError {
		return text
	}
	transformed := wtf.ItalicMathVariant(codePoint)
	if transformed == codePoint {
		return text
	}
	result := string(transformed)
	if offsetMap != nil {
		offsetMap.Append(len(text), len(result))
	}
	return result
}
