package css

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// longhandValueParser is one longhand's Longhand::ParseSingleValue and what
// its computed value is made of, as in Blink's core/css/properties/
// longhands/longhands_custom.cc @ feb46ee808abee961e9321277b70b55697d3f8ad.
type longhandValueParser struct {
	// parse consumes a value and returns it serialized as declared.
	parse func(stream *CSSParserTokenStream) (string, bool)
	// computed serializes the computed value of a parsed one, against style;
	// nil when parse's result is it, lengths aside (computedLengthProperties).
	computed func(style *Style, value string) string
}

// longhandValueParsers are the longhands checked with the token-stream
// consumers, at parse time (validateDeclaredLonghand) or, for a value with a
// var() or attr(), at computed-value time (parseSubstitutedValue).
var longhandValueParsers = map[string]longhandValueParser{
	"flex-basis":              {parse: parseSizingLonghand("auto content min-content max-content fit-content stretch")},
	"font-language-override":  {parse: parseFontLanguageOverride},
	"font-variation-settings": {parse: parseFontVariationSettings, computed: computeFontVariationSettings},
	"hyphenate-character":     {parse: parseHyphenateCharacter},
	"hyphenate-limit-chars":   {parse: parseHyphenateLimitChars, computed: computeHyphenateLimitChars},
	"letter-spacing":          {parse: parseSpacing},
	"scroll-snap-align":       {parse: parseScrollSnapAlign},
	"scroll-snap-stop":        {parse: parseKeywordLonghand("scroll-snap-stop")},
	"scroll-snap-type":        {parse: parseScrollSnapType},
	"tab-size":                {parse: parseTabSize, computed: computeTabSize},
	"text-autospace":          {parse: parseKeywordLonghand("text-autospace")},
	"text-fit":                {parse: parseTextFit, computed: computeTextFit},
	"text-indent":             {parse: parseTextIndent},
	"text-justify":            {parse: parseTextJustify},
	"text-spacing-trim":       {parse: parseKeywordLonghand("text-spacing-trim")},
	"text-transform":          {parse: parseTextTransform},
	"text-wrap-mode":          {parse: parseKeywordLonghand("text-wrap-mode")},
	"text-wrap-style":         {parse: parseKeywordLonghand("text-wrap-style")},
	"white-space-collapse":    {parse: parseKeywordLonghand("white-space-collapse")},
	"word-spacing":            {parse: parseSpacing},
}

// computedLonghands are the longhands with a computed form, as style.Set
// stores them: not the logical ones, which the cascade makes physical.
var computedLonghands []string

func init() {
	margin := longhandValueParser{parse: parseScrollMargin, computed: computeScrollLength}
	padding := longhandValueParser{parse: parseScrollPadding, computed: computeScrollLength}
	widthOrHeight := longhandValueParser{parse: parseSizingLonghand("auto " + widthOrHeightKeywords)}
	maxWidthOrHeight := longhandValueParser{parse: parseSizingLonghand("none " + widthOrHeightKeywords)}
	for _, side := range [...]string{"top", "right", "bottom", "left", "block-start", "block-end", "inline-start", "inline-end"} {
		longhandValueParsers["scroll-margin-"+side] = margin
		longhandValueParsers["scroll-padding-"+side] = padding
	}
	for _, size := range [...]string{"width", "height", "inline-size", "block-size"} {
		longhandValueParsers[size] = widthOrHeight
		longhandValueParsers["min-"+size] = widthOrHeight
		longhandValueParsers["max-"+size] = maxWidthOrHeight
	}
	for property, parser := range longhandValueParsers {
		if parser.computed != nil && storageKey(property) == property {
			computedLonghands = append(computedLonghands, property)
		}
	}
}

// parseLonghandValue parses the whole of value, white space aside, as
// property, one of longhandValueParsers.
func parseLonghandValue(property, value string) (string, bool) {
	stream := NewCSSParserTokenStream(value)
	stream.ConsumeWhitespace()
	parsed, ok := longhandValueParsers[property].parse(stream)
	if !ok || !stream.Peek().IsEOF() {
		return "", false
	}
	return parsed, true
}

// parseDeclaredLonghand is parseLonghandValue for a declared value, or for what
// var() gives one, which may hold what louis14 substitutes apart from the
// parser.
func parseDeclaredLonghand(property, value string) (string, bool) {
	// env() is substituted here, louis14's values being the same for every
	// element. As with any substitution, a result that does not parse is
	// invalid at computed-value time: the property is unset.
	env := ContainsEnvFunction(value)
	if env {
		value = resolveEnvValue(value)
	}
	// sibling-index() and sibling-count() are integers that the cascade writes
	// in (resolveTreeCountingFunctions): the value is checked with one in their
	// place and kept as declared.
	placed := value
	if containsFoldASCII(value, "sibling-") {
		placed = replaceTreeCountingFunctions(value, 1, 1)
	}
	parsed, ok := parseLonghandValue(property, placed)
	if placed != value {
		// Where the property's parser also reads it as written, it is put
		// in the order it serializes in.
		written, _ := parseLonghandValue(property, value)
		parsed = cmp.Or(written, value)
	}
	if !ok && env {
		return "unset", true
	}
	return parsed, ok
}

// longhandValue is s's value of property, one of longhandValueParsers,
// parsed: false when s has none that parses, and the property then has its
// initial value.
func (s *Style) longhandValue(property string) (string, bool) {
	value, ok := s.Get(property)
	if !ok {
		return "", false
	}
	return parseLonghandValue(property, value)
}

// computeLonghandValues rewrites each of computedLonghands to its computed
// form.
func computeLonghandValues(style *Style) {
	for _, property := range computedLonghands {
		if value, ok := style.longhandValue(property); ok {
			style.Set(property, longhandValueParsers[property].computed(style, value))
		}
	}
	// Not with the others: every box has these, and only a keyword changes.
	for _, property := range [...]string{"width", "height", "min-width", "min-height", "max-width", "max-height"} {
		if value, ok := style.Get(property); ok && strings.HasPrefix(value, "-webkit-") {
			style.Set(property, computeSizingKeyword(value))
		}
	}
}

// formatCSSNumber serializes a number at float precision.
func formatCSSNumber(value float64) string {
	return strconv.FormatFloat(float64(float32(value)), 'f', -1, 32)
}

// widthOrHeightKeywords are the keywords of ValidWidthOrHeightKeyword
// (core/css/properties/css_parsing_utils.cc:8273-8283 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
const widthOrHeightKeywords = "-webkit-min-content -webkit-max-content -webkit-fill-available -webkit-fit-content min-content max-content fit-content stretch"

// parseSizingLonghand parses one of keywords or a non-negative
// <length-percentage>, which is kept as written: ConsumeWidthOrHeight and
// ConsumeMaxWidthOrHeight (css_parsing_utils.cc:8898 and :8883 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and FlexBasis::ParseSingleValue
// (longhands_custom.cc:4386-4404 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func parseSizingLonghand(keywords string) func(*CSSParserTokenStream) (string, bool) {
	valid := strings.Fields(keywords)
	size := lengthOrPercent(ValueRangeNonNegative)
	return func(stream *CSSParserTokenStream) (string, bool) {
		if keyword, ok := ConsumeIdent(stream); ok {
			return keyword, slices.Contains(valid, keyword)
		}
		text := consumeComponentTextIf(stream, func() bool {
			return isUntypedDimension(stream.Peek()) || size(stream)
		})
		return text, text != ""
	}
}

// computeSizingKeyword returns the computed value of the physical sizing
// property set to value: a prefixed keyword is the unprefixed one
// (StyleBuilderConverter::ConvertLengthSizing, core/css/resolver/
// style_builder_converter.cc:2144-2171 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func computeSizingKeyword(value string) string {
	keyword, prefixed := strings.CutPrefix(value, "-webkit-")
	if prefixed && keyword == "fill-available" {
		return "stretch"
	}
	return keyword
}

func parseKeywordLonghand(property string) func(*CSSParserTokenStream) (string, bool) {
	return func(stream *CSSParserTokenStream) (string, bool) {
		keyword, ok := ConsumeIdent(stream)
		if !ok {
			return "", false
		}
		return consumeKeywordPropertyValue(property, keyword)
	}
}

// parseSpacing mirrors css_parsing_utils::ParseSpacing, the parser of
// letter-spacing and word-spacing (core/css/properties/css_parsing_utils.cc:
// 9677-9686 @ feb46ee808abee961e9321277b70b55697d3f8ad; :9670-9685 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which puts the percentage behind
// a flag): `normal | <length-percentage>`. The unitless length quirk, for
// quirks mode, is not ported.
func parseSpacing(stream *CSSParserTokenStream) (string, bool) {
	if ConsumeIfIdent(stream, "normal") {
		return "normal", true
	}
	value := ConsumeLengthOrPercent(stream, ValueRangeAll)
	if value == nil {
		return "", false
	}
	return value.CssText(), true
}

// parseTextJustify mirrors TextJustify::ParseSingleValue (:10380-10394 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func parseTextJustify(stream *CSSParserTokenStream) (string, bool) {
	keyword, _ := ConsumeIdent(stream)
	switch TextJustify(keyword) {
	case TextJustifyAuto, TextJustifyNone, TextJustifyInterWord, TextJustifyInterCharacter:
		return keyword, true
	case "distribute": // the legacy name of inter-character
		return string(TextJustifyInterCharacter), true
	}
	return "", false
}

// parseTextIndent mirrors TextIndent::ParseSingleValue (:10274-10321 @
// feb46ee808abee961e9321277b70b55697d3f8ad),
// `<length-percentage> && hanging? && each-line?`, and serializes it in the
// order of TextIndent::CSSValueFromComputedStyleInternal (:10323-10343 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func parseTextIndent(stream *CSSParserTokenStream) (string, bool) {
	var length, hanging, eachLine string
	for {
		if length == "" {
			if value := ConsumeLengthOrPercent(stream, ValueRangeAll); value != nil {
				length = value.CssText()
				continue
			}
			// A function that is no length as written is the length if it
			// is one with integers for the tree-counting functions in it.
			if stream.Peek().GetType() == FunctionToken {
				text := consumeComponentText(stream)
				placed := replaceTreeCountingFunctions(text, 1, 1)
				if ConsumeLengthOrPercent(NewCSSParserTokenStream(placed), ValueRangeAll) == nil {
					return "", false
				}
				length = strings.TrimRight(text, cssWhitespace)
				continue
			}
		}
		if hanging == "" && ConsumeIfIdent(stream, "hanging") {
			hanging = " hanging"
			continue
		}
		if eachLine == "" && ConsumeIfIdent(stream, "each-line") {
			eachLine = " each-line"
			continue
		}
		break
	}
	return length + hanging + eachLine, length != ""
}

// parseHyphenateCharacter mirrors HyphenateCharacter::ParseSingleValue
// (:11510-11518 @ feb46ee808abee961e9321277b70b55697d3f8ad):
// `auto | <string>`.
func parseHyphenateCharacter(stream *CSSParserTokenStream) (string, bool) {
	if ConsumeIfIdent(stream, "auto") {
		return "auto", true
	}
	value, ok := consumeString(stream)
	if !ok {
		return "", false
	}
	return serializeString(value), true
}

func parseHyphenateLimitChars(stream *CSSParserTokenStream) (string, bool) {
	list := consumeHyphenateLimitChars(stream)
	return strings.Join(list, " "), len(list) > 0
}

// computeHyphenateLimitChars mirrors HyphenateLimitChars::
// CSSValueFromComputedStyleInternal (:5506-5525 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func computeHyphenateLimitChars(style *Style, value string) string {
	chars := convertHyphenateLimitChars(style, value)
	if chars.IsAuto() {
		return "auto"
	}
	orAuto := func(count int) string {
		if count == 0 {
			return "auto"
		}
		return strconv.Itoa(count)
	}
	list := []string{orAuto(chars.MinWordChars())}
	if chars.MinBeforeChars() != 0 || chars.MinAfterChars() != 0 {
		list = append(list, orAuto(chars.MinBeforeChars()))
		if chars.MinAfterChars() != 0 {
			list = append(list, strconv.Itoa(chars.MinAfterChars()))
		}
	}
	return strings.Join(list, " ")
}

// parseTabSize mirrors TabSize::ParseSingleValue (:9970-9982 @
// feb46ee808abee961e9321277b70b55697d3f8ad):
// `<number [0,∞]> | <length [0,∞]>`.
func parseTabSize(stream *CSSParserTokenStream) (string, bool) {
	if value := ConsumeNumber(stream, ValueRangeNonNegative); value != nil {
		return value.CssText(), true
	}
	if value := ConsumeLength(stream, ValueRangeNonNegative); value != nil {
		return value.CssText(), true
	}
	return "", false
}

// computeTabSize resolves a <number> math function, which clamps to
// tab-size's range (StyleBuilderConverter::ConvertLengthOrTabSpaces,
// core/css/resolver/style_builder_converter.cc:2182 @
// feb46ee808abee961e9321277b70b55697d3f8ad); a length
// is computedLengthProperties's.
func computeTabSize(style *Style, value string) string {
	number := ConsumeNumber(NewCSSParserTokenStream(value), ValueRangeNonNegative)
	if number == nil {
		return value
	}
	return formatCSSNumber(number.ComputeValueInCanonicalUnit(style.cssToLengthConversionData()))
}

func parseTextFit(stream *CSSParserTokenStream) (string, bool) {
	list := consumeTextFit(stream)
	return strings.Join(list, " "), list != nil
}

// computeTextFit mirrors ComputedStyleUtils::ValueForTextFit (core/css/
// properties/computed_style_utils.cc:5296-5336 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func computeTextFit(style *Style, value string) string {
	fit := convertTextFit(style, value)
	if fit.Type() == TextFitNone {
		return string(TextFitNone)
	}
	list := []string{string(fit.Type())}
	if fit.Target() != TextFitConsistent {
		list = append(list, string(fit.Target()))
	}
	if limit, ok := fit.ScaleFactorLimit(); ok {
		list = append(list, formatCSSNumber(limit*100)+"%")
	}
	return strings.Join(list, " ")
}

func parseFontLanguageOverride(stream *CSSParserTokenStream) (string, bool) {
	if ConsumeIfIdent(stream, "normal") {
		return "normal", true
	}
	languageOverride, ok := parseFontLanguageOverrideString(stream)
	if !ok {
		return "", false
	}
	return serializeString(languageOverride), true
}

// parseFontVariationSettings mirrors FontVariationSettings::ParseSingleValue
// (:4940-4958 @ feb46ee808abee961e9321277b70b55697d3f8ad):
// `normal | [<string> <number>]#`.
func parseFontVariationSettings(stream *CSSParserTokenStream) (string, bool) {
	if ConsumeIfIdent(stream, "normal") {
		return "normal", true
	}
	list, ok := consumeFontVariationList(stream)
	if !ok {
		return "", false
	}
	axes := make([]string, len(list))
	for i, axis := range list {
		axes[i] = serializeString(axis.tag) + " " + axis.value.CssText()
	}
	return strings.Join(axes, ", "), true
}

// computeFontVariationSettings mirrors ComputedStyleUtils::
// ValueForFontVariationSettings (core/css/properties/
// computed_style_utils.cc:1479-1497 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func computeFontVariationSettings(style *Style, value string) string {
	axes := convertFontVariationSettings(style, value)
	if axes == nil {
		return "normal"
	}
	list := make([]string, len(axes))
	for i, axis := range axes {
		list[i] = serializeString(axis.Tag) + " " + formatCSSNumber(axis.Value)
	}
	return strings.Join(list, ", ")
}
