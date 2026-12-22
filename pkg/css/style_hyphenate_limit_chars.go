package css

import "math"

// StyleHyphenateLimitChars is the computed hyphenate-limit-chars value; a
// zero count is auto. Mirrors Blink StyleHyphenateLimitChars
// (core/style/style_hyphenate_limit_chars.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which saturates each count at
// 255.
type StyleHyphenateLimitChars struct {
	minWordChars, minBeforeChars, minAfterChars uint8
}

func (l StyleHyphenateLimitChars) MinWordChars() int   { return int(l.minWordChars) }
func (l StyleHyphenateLimitChars) MinBeforeChars() int { return int(l.minBeforeChars) }
func (l StyleHyphenateLimitChars) MinAfterChars() int  { return int(l.minAfterChars) }

// IsAuto reports whether every count is auto.
func (l StyleHyphenateLimitChars) IsAuto() bool { return l == StyleHyphenateLimitChars{} }

// GetHyphenateLimitChars returns the hyphenate-limit-chars value
// (ComputedStyle::HyphenateLimitChars,
// hyphenate-limit-chars in core/css/css_properties.json5:3950 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetHyphenateLimitChars() StyleHyphenateLimitChars {
	if value, ok := s.longhandValue("hyphenate-limit-chars"); ok {
		return convertHyphenateLimitChars(s, value)
	}
	return StyleHyphenateLimitChars{}
}

// convertHyphenateLimitChars mirrors StyleBuilderConverter::
// ConvertHyphenateLimitChars (core/css/resolver/
// style_builder_converter.cc:1923-1951 @
// feb46ee808abee961e9321277b70b55697d3f8ad): auto, and a count not given,
// is 0.
func convertHyphenateLimitChars(s *Style, value string) StyleHyphenateLimitChars {
	var counts [3]uint8
	stream := NewCSSParserTokenStream(value)
	ctx := s.cssToLengthConversionData()
	for i := range counts {
		if ConsumeIfIdent(stream, "auto") {
			continue
		}
		count := ConsumeInteger(stream, 1)
		if count == nil {
			break
		}
		counts[i] = uint8(min(count.ComputeValueInCanonicalUnit(ctx), math.MaxUint8))
	}
	return StyleHyphenateLimitChars{counts[0], counts[1], counts[2]}
}
