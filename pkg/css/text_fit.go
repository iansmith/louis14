package css

// TextFitType, TextFitTarget and TextFit mirror Blink's text-fit value
// (core/style/text_fit.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TextFitType string

const (
	TextFitNone   TextFitType = "none"
	TextFitGrow   TextFitType = "grow"
	TextFitShrink TextFitType = "shrink"
)

// TextFitTarget says which lines text-fit scales together.
type TextFitTarget string

const (
	TextFitConsistent TextFitTarget = "consistent"
	TextFitPerLine    TextFitTarget = "per-line"
	TextFitPerLineAll TextFitTarget = "per-line-all"
)

// TextFit is the computed text-fit value.
type TextFit struct {
	fitType  TextFitType
	target   TextFitTarget
	limit    float64
	hasLimit bool
}

func (f TextFit) Type() TextFitType     { return f.fitType }
func (f TextFit) Target() TextFitTarget { return f.target }

// ScaleFactorLimit returns the percentage limit as a factor (1 = 100%), and
// false when there is none.
func (f TextFit) ScaleFactorLimit() (float64, bool) { return f.limit, f.hasLimit }

// GetTextFit returns the text-fit value (ComputedStyle::GetTextFit, text-fit
// in core/css/css_properties.json5:7890 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) GetTextFit() TextFit {
	if value, ok := s.longhandValue("text-fit"); ok {
		return convertTextFit(s, value)
	}
	return TextFit{fitType: TextFitNone, target: TextFitConsistent}
}

// convertTextFit converts a parsed text-fit value (StyleBuilderConverter::
// ConvertTextFit, core/css/resolver/style_builder_converter.cc:4240 @
// feb46ee808abee961e9321277b70b55697d3f8ad): consumeTextFit's type, then
// an optional target and percentage.
func convertTextFit(s *Style, value string) TextFit {
	stream := NewCSSParserTokenStream(value)
	fitType, _ := ConsumeIdent(stream)
	fit := TextFit{fitType: TextFitType(fitType), target: TextFitConsistent}
	if target, ok := ConsumeIdent(stream); ok {
		fit.target = TextFitTarget(target)
	}
	if percent := ConsumePercent(stream, ValueRangeNonNegative); percent != nil {
		fit.limit = percent.ComputeValueInCanonicalUnit(s.cssToLengthConversionData()) / 100
		fit.hasLimit = true
	}
	return fit
}
