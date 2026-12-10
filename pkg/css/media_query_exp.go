package css

import (
	"math"
	"strings"
)

// This file is blink's media_query_exp.h / media_query_exp.cc
// (third_party/blink/renderer/core/css/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Not ported, because louis14 has no user of them: the style() container
// query forms (a custom property as the feature name, MediaQueryExp's
// kStyleRange type and CSSUnparsedDeclarationValue reference value), the
// `fallback` anchored query value (ConsumeAnchoredFallbackQueryValue),
// custom media (Type::kCustomMedia; CSSCustomMedia is off), GetUnitFlags
// and IsViewportDependent / IsDeviceDependent (MediaQueryResultFlags),
// and random() / element-dependent values, which the math function parser
// here does not parse.

// oneOf reports whether s is one of values.
func oneOf(s string, values ...string) bool {
	for _, v := range values {
		if s == v {
			return true
		}
	}
	return false
}

// featureWithValidIdent mirrors blink::FeatureWithValidIdent
// (media_query_exp.cc:58-261). ident is the identifier ASCII-lower-cased,
// where Blink has its CSSValueID.
func featureWithValidIdent(mediaFeature, ident string) bool {
	switch mediaFeature {
	case displayModeMediaFeature:
		return oneOf(ident, "fullscreen", "unframed", "standalone", "minimal-ui",
			"window-controls-overlay", "browser", "tabbed", "picture-in-picture")
	case displayStateMediaFeature:
		return desktopPWAsAdditionalWindowingControlsEnabled &&
			oneOf(ident, "fullscreen", "normal", "minimized", "maximized")
	case resizableMediaFeature:
		return desktopPWAsAdditionalWindowingControlsEnabled && oneOf(ident, "true", "false")
	case orientationMediaFeature:
		return oneOf(ident, "portrait", "landscape")
	case pointerMediaFeature, anyPointerMediaFeature:
		return oneOf(ident, "none", "coarse", "fine")
	case hoverMediaFeature, anyHoverMediaFeature:
		return oneOf(ident, "none", "hover")
	case scanMediaFeature:
		return oneOf(ident, "interlace", "progressive")
	case colorGamutMediaFeature:
		return oneOf(ident, "srgb", "p3", "rec2020")
	case invertedColorsMediaFeature:
		return invertedColorsEnabled && oneOf(ident, "inverted", "none")
	case prefersColorSchemeMediaFeature:
		return oneOf(ident, "dark", "light")
	case prefersContrastMediaFeature:
		return oneOf(ident, "no-preference", "more", "less", "custom")
	case prefersReducedMotionMediaFeature:
		return oneOf(ident, "no-preference", "reduce")
	case dynamicRangeMediaFeature:
		return oneOf(ident, "standard", "high")
	case videoDynamicRangeMediaFeature:
		return cssVideoDynamicRangeMediaQueriesEnabled && oneOf(ident, "standard", "high")
	case prefersReducedDataMediaFeature:
		return prefersReducedDataEnabled && oneOf(ident, "no-preference", "reduce")
	case prefersReducedTransparencyMediaFeature:
		return oneOf(ident, "no-preference", "reduce")
	case forcedColorsMediaFeature:
		return forcedColorsEnabled && oneOf(ident, "none", "active")
	case navigationControlsMediaFeature:
		return mediaQueryNavigationControlsEnabled && oneOf(ident, "none", "back-button")
	case devicePostureMediaFeature:
		return devicePostureEnabled && oneOf(ident, "continuous", "folded")
	case overflowInlineMediaFeature:
		return oneOf(ident, "none", "scroll")
	case overflowBlockMediaFeature:
		return oneOf(ident, "none", "scroll", "paged")
	case updateMediaFeature:
		return oneOf(ident, "none", "fast", "slow")
	case stuckMediaFeature:
		return oneOf(ident, "none", "top", "left", "bottom", "right",
			"block-start", "block-end", "inline-start", "inline-end")
	case scriptingMediaFeature:
		return oneOf(ident, "enabled", "initial-only", "none")
	case snappedMediaFeature:
		return oneOf(ident, "none", "block", "inline", "x", "y", "both")
	case scrollableMediaFeature:
		return oneOf(ident, "none", "top", "left", "bottom", "right",
			"block-start", "block-end", "inline-start", "inline-end", "block", "inline", "x", "y")
	case scrolledMediaFeature:
		return cssScrolledContainerQueriesEnabled && oneOf(ident, "none", "top", "left", "bottom", "right",
			"block-start", "block-end", "inline-start", "inline-end", "block", "inline", "x", "y")
	case fallbackMediaFeature:
		return ident == "none"
	}
	return false
}

// valueIfKnownIs reports whether value's GetValueIfKnown() is want: Blink's
// `value->GetValueIfKnown() == want` on a std::optional<double>.
func valueIfKnownIs(value CSSPrimitiveValue, want float64) bool {
	known, ok := value.GetValueIfKnown()
	return ok && known == want
}

// featureWithValidLength mirrors blink::FeatureWithValidLength
// (media_query_exp.cc:263-288).
func featureWithValidLength(mediaFeature string, value CSSPrimitiveValue) bool {
	if !(value.IsLength() || (value.IsNumber() && valueIfKnownIs(value, 0))) {
		return false
	}
	return oneOf(mediaFeature,
		heightMediaFeature, maxHeightMediaFeature, minHeightMediaFeature,
		widthMediaFeature, maxWidthMediaFeature, minWidthMediaFeature,
		blockSizeMediaFeature, maxBlockSizeMediaFeature, minBlockSizeMediaFeature,
		inlineSizeMediaFeature, maxInlineSizeMediaFeature, minInlineSizeMediaFeature,
		deviceHeightMediaFeature, maxDeviceHeightMediaFeature, minDeviceHeightMediaFeature,
		deviceWidthMediaFeature, minDeviceWidthMediaFeature, maxDeviceWidthMediaFeature)
}

// featureWithValidDensity mirrors blink::FeatureWithValidDensity
// (media_query_exp.cc:290-303).
func featureWithValidDensity(mediaFeature string, value CSSPrimitiveValue) bool {
	// NOTE: The allowed range of <resolution> values always excludes
	// negative values, in addition to any explicit ranges that might be
	// specified. https://drafts.csswg.org/css-values/#resolution
	if !value.IsResolution() {
		return false
	}
	if known, ok := value.GetValueIfKnown(); ok && known < 0 {
		return false
	}
	return oneOf(mediaFeature, resolutionMediaFeature, minResolutionMediaFeature, maxResolutionMediaFeature)
}

// featureExpectingInteger mirrors blink::FeatureExpectingInteger
// (media_query_exp.cc:305-330).
func featureExpectingInteger(mediaFeature string) bool {
	if oneOf(mediaFeature,
		colorMediaFeature, maxColorMediaFeature, minColorMediaFeature,
		colorIndexMediaFeature, maxColorIndexMediaFeature, minColorIndexMediaFeature,
		monochromeMediaFeature, maxMonochromeMediaFeature, minMonochromeMediaFeature) {
		return true
	}
	return viewportSegmentsEnabled &&
		oneOf(mediaFeature, horizontalViewportSegmentsMediaFeature, verticalViewportSegmentsMediaFeature)
}

// featureWithInteger mirrors blink::FeatureWithInteger
// (media_query_exp.cc:332-339).
func featureWithInteger(mediaFeature string, value CSSPrimitiveValue) bool {
	return value.IsInteger() && featureExpectingInteger(mediaFeature)
}

// featureWithNumber mirrors blink::FeatureWithNumber
// (media_query_exp.cc:341-351).
func featureWithNumber(mediaFeature string, value CSSPrimitiveValue) bool {
	return value.IsNumber() && oneOf(mediaFeature, transform3dMediaFeature,
		devicePixelRatioMediaFeature, maxDevicePixelRatioMediaFeature, minDevicePixelRatioMediaFeature)
}

// featureWithZeroOrOne mirrors blink::FeatureWithZeroOrOne
// (media_query_exp.cc:353-362).
func featureWithZeroOrOne(mediaFeature string, value CSSPrimitiveValue) bool {
	if !value.IsInteger() {
		return false
	}
	if known, ok := value.GetValueIfKnown(); ok && known != 1 && known != 0 {
		return false
	}
	return mediaFeature == gridMediaFeature
}

// featureWithAspectRatio mirrors blink::FeatureWithAspectRatio
// (media_query_exp.cc:364-371).
func featureWithAspectRatio(mediaFeature string) bool {
	return oneOf(mediaFeature,
		aspectRatioMediaFeature, deviceAspectRatioMediaFeature,
		minAspectRatioMediaFeature, maxAspectRatioMediaFeature,
		minDeviceAspectRatioMediaFeature, maxDeviceAspectRatioMediaFeature)
}

// mediaQueryExpValueType is blink::MediaQueryExpValue::Type
// (media_query_exp.h).
type mediaQueryExpValueType int

const (
	mediaQueryExpValueInvalid mediaQueryExpValueType = iota
	mediaQueryExpValueID
	mediaQueryExpValueValue
	mediaQueryExpValueRatio
)

// MediaQueryExpValue is blink::MediaQueryExpValue (media_query_exp.h):
// the value of a media feature, an identifier, a numeric value or a ratio
// of two. The zero value is the invalid value.
type MediaQueryExpValue struct {
	valueType mediaQueryExpValueType
	// id is the identifier ASCII-lower-cased: Blink's CSSValueID.
	id string
	// value is the numeric value; for a ratio, the numerator.
	value CSSPrimitiveValue
	// denominator is a ratio's second value (cssvalue::CSSRatioValue).
	denominator CSSPrimitiveValue
}

func mediaQueryExpValueFromID(id string) MediaQueryExpValue {
	return MediaQueryExpValue{valueType: mediaQueryExpValueID, id: id}
}

func mediaQueryExpValueFromValue(value CSSPrimitiveValue) MediaQueryExpValue {
	return MediaQueryExpValue{valueType: mediaQueryExpValueValue, value: value}
}

func mediaQueryExpValueFromRatio(numerator, denominator CSSPrimitiveValue) MediaQueryExpValue {
	return MediaQueryExpValue{valueType: mediaQueryExpValueRatio, value: numerator, denominator: denominator}
}

func (v MediaQueryExpValue) IsValid() bool { return v.valueType != mediaQueryExpValueInvalid }
func (v MediaQueryExpValue) IsId() bool    { return v.valueType == mediaQueryExpValueID }
func (v MediaQueryExpValue) IsRatio() bool { return v.valueType == mediaQueryExpValueRatio }
func (v MediaQueryExpValue) IsValue() bool { return v.valueType == mediaQueryExpValueValue }

// IsNumber mirrors MediaQueryExpValue::IsNumber.
func (v MediaQueryExpValue) IsNumber() bool { return v.IsValue() && v.value.IsNumber() }

// IsResolution mirrors MediaQueryExpValue::IsResolution.
func (v MediaQueryExpValue) IsResolution() bool { return v.IsValue() && v.value.IsResolution() }

// IsDotsPerCentimeter mirrors MediaQueryExpValue::IsDotsPerCentimeter.
func (v MediaQueryExpValue) IsDotsPerCentimeter() bool {
	literal, ok := v.value.(*CSSNumericLiteralValue)
	return v.IsValue() && ok && literal.GetType() == "dpcm"
}

// Id mirrors MediaQueryExpValue::Id.
func (v MediaQueryExpValue) Id() string { return v.id }

// Value mirrors MediaQueryExpValue::Value(const CSSLengthResolver&).
func (v MediaQueryExpValue) Value(lengthResolver calcContext) float64 {
	return v.value.ComputeValueInCanonicalUnit(lengthResolver)
}

// Numerator mirrors MediaQueryExpValue::Numerator(const CSSLengthResolver&).
func (v MediaQueryExpValue) Numerator(lengthResolver calcContext) float64 {
	return v.value.ComputeValueInCanonicalUnit(lengthResolver)
}

// Denominator mirrors
// MediaQueryExpValue::Denominator(const CSSLengthResolver&).
func (v MediaQueryExpValue) Denominator(lengthResolver calcContext) float64 {
	return v.denominator.ComputeValueInCanonicalUnit(lengthResolver)
}

// CssText mirrors MediaQueryExpValue::CssText (media_query_exp.cc:706-725).
func (v MediaQueryExpValue) CssText() string {
	switch v.valueType {
	case mediaQueryExpValueValue:
		return v.value.CssText()
	case mediaQueryExpValueRatio:
		return v.value.CssText() + " / " + v.denominator.CssText()
	case mediaQueryExpValueID:
		return v.id
	}
	return ""
}

// isResolvableBeforeLayout reports whether value can be computed with a
// length resolver alone: it is no math function with an operand that mixes
// a length and a percentage (CSSMathFunctionValue.IsResolvableBeforeLayout).
// no Blink analog: MediaQueryExpValue::Consume takes such a value, and
// evaluating it trips DCHECK(optional_value.has_value()) in
// CSSMathFunctionValue::ComputeValueInCanonicalUnit
// (css_math_function_value.cc:126-135). louis14 refuses the value, which
// makes the feature a <general-enclosed>: unknown, not a made-up number.
func isResolvableBeforeLayout(value CSSPrimitiveValue) bool {
	mathFunction, isMathFunction := value.(*CSSMathFunctionValue)
	return !isMathFunction || mathFunction.IsResolvableBeforeLayout()
}

// consumeMediaQueryExpValue mirrors MediaQueryExpValue::Consume
// (media_query_exp.cc:491-600): the value of mediaFeature (lower-case) at
// the head of the stream. ok is false when there is no value the feature
// takes.
func consumeMediaQueryExpValue(mediaFeature string, stream *CSSParserTokenStream) (result MediaQueryExpValue, ok bool) {
	value := ConsumeInteger(stream, -math.MaxFloat64)
	if value == nil && !featureExpectingInteger(mediaFeature) {
		value = ConsumeNumber(stream, ValueRangeAll)
	}
	if value == nil {
		value = ConsumeLength(stream, ValueRangeAll)
	}
	if value == nil {
		value = ConsumeResolution(stream)
	}

	if value == nil {
		if ident, isIdent := ConsumeIdent(stream); isIdent {
			if !featureWithValidIdent(mediaFeature, ident) {
				return MediaQueryExpValue{}, false
			}
			return mediaQueryExpValueFromID(ident), true
		}
		return MediaQueryExpValue{}, false
	}
	if !isResolvableBeforeLayout(value) {
		return MediaQueryExpValue{}, false
	}

	// Now we have |value| as a number, length or resolution. Create value
	// for media query expression that must have 1 or more values.
	if featureWithAspectRatio(mediaFeature) {
		if known, isKnown := value.GetValueIfKnown(); isKnown && known < 0 {
			return MediaQueryExpValue{}, false
		}
		if !ConsumeSlashIncludingWhitespace(stream) {
			return mediaQueryExpValueFromRatio(value, newCSSNumericLiteralValue(1, "", false)), true
		}
		denominator := ConsumeNumber(stream, ValueRangeNonNegative)
		if denominator == nil || !isResolvableBeforeLayout(denominator) {
			return MediaQueryExpValue{}, false
		}
		if valueIfKnownIs(value, 0) && valueIfKnownIs(denominator, 0) {
			return mediaQueryExpValueFromRatio(
				newCSSNumericLiteralValue(1, "", false), newCSSNumericLiteralValue(0, "", false)), true
		}
		return mediaQueryExpValueFromRatio(value, denominator), true
	}

	if featureWithInteger(mediaFeature, value) ||
		featureWithNumber(mediaFeature, value) ||
		featureWithZeroOrOne(mediaFeature, value) ||
		featureWithValidLength(mediaFeature, value) ||
		featureWithValidDensity(mediaFeature, value) {
		return mediaQueryExpValueFromValue(value), true
	}
	return MediaQueryExpValue{}, false
}

// MediaQueryOperator is blink::MediaQueryOperator (media_query_exp.h).
type MediaQueryOperator int

const (
	MediaQueryOperatorNone MediaQueryOperator = iota
	MediaQueryOperatorEq
	MediaQueryOperatorLt
	MediaQueryOperatorLe
	MediaQueryOperatorGt
	MediaQueryOperatorGe
)

// mediaQueryOperatorToString mirrors blink::MediaQueryOperatorToString
// (media_query_exp.cc:604-621).
func mediaQueryOperatorToString(op MediaQueryOperator) string {
	switch op {
	case MediaQueryOperatorEq:
		return "="
	case MediaQueryOperatorLt:
		return "<"
	case MediaQueryOperatorLe:
		return "<="
	case MediaQueryOperatorGt:
		return ">"
	case MediaQueryOperatorGe:
		return ">="
	}
	return ""
}

// MediaQueryExpComparison is blink::MediaQueryExpComparison
// (media_query_exp.h): a value with the operator comparing the
// feature to it.
type MediaQueryExpComparison struct {
	value MediaQueryExpValue
	op    MediaQueryOperator
}

// IsValid mirrors MediaQueryExpComparison::IsValid.
func (c MediaQueryExpComparison) IsValid() bool { return c.value.IsValid() }

// MediaQueryExpBounds is blink::MediaQueryExpBounds
// (media_query_exp.h): there exist three types of <mf-range>
// (https://drafts.csswg.org/mediaqueries-4/#typedef-mf-range), and a
// feature in a boolean or plain context is described with the same
// bounds: no left bound, and a right bound that is invalid (boolean) or
// has no operator (plain).
type MediaQueryExpBounds struct {
	left  MediaQueryExpComparison
	right MediaQueryExpComparison
}

// IsRange mirrors MediaQueryExpBounds::IsRange.
func (b MediaQueryExpBounds) IsRange() bool {
	return b.left.op != MediaQueryOperatorNone || b.right.op != MediaQueryOperatorNone
}

// MediaQueryExp is blink::MediaQueryExp (media_query_exp.h): a
// media feature with its bounds. The zero value is MediaQueryExp::Invalid().
type MediaQueryExp struct {
	valid        bool
	mediaFeature string
	bounds       MediaQueryExpBounds
}

// newMediaQueryExpFromStream mirrors MediaQueryExp::Create(media_feature,
// stream, context, supports_element_dependent) (media_query_exp.cc):
// the <mf-plain> form.
func newMediaQueryExpFromStream(mediaFeature string, stream *CSSParserTokenStream) MediaQueryExp {
	value, ok := consumeMediaQueryExpValue(mediaFeature, stream)
	if !ok {
		return MediaQueryExp{}
	}
	return newMediaQueryExp(mediaFeature, MediaQueryExpBounds{right: MediaQueryExpComparison{value: value}})
}

// newMediaQueryExp mirrors MediaQueryExp::Create(media_feature, bounds)
// (media_query_exp.cc).
func newMediaQueryExp(mediaFeature string, bounds MediaQueryExpBounds) MediaQueryExp {
	return MediaQueryExp{valid: true, mediaFeature: mediaFeature, bounds: bounds}
}

// IsValid mirrors MediaQueryExp::IsValid.
func (e MediaQueryExp) IsValid() bool { return e.valid }

// MediaFeature mirrors MediaQueryExp::MediaFeature.
func (e MediaQueryExp) MediaFeature() string { return e.mediaFeature }

// Bounds mirrors MediaQueryExp::Bounds.
func (e MediaQueryExp) Bounds() MediaQueryExpBounds { return e.bounds }

// Serialize mirrors MediaQueryExp::Serialize (media_query_exp.cc:656-693).
// The feature name is written as it is: SerializeIdentifier's escaping is
// not needed for the names the parser accepts, which are all plain
// identifiers.
func (e MediaQueryExp) Serialize() string {
	var result strings.Builder
	if !e.bounds.IsRange() {
		// <mf-boolean> e.g. (color)
		// <mf-plain>  e.g. (width: 100px)
		result.WriteString(e.mediaFeature)
		if e.bounds.right.IsValid() {
			result.WriteString(": ")
			result.WriteString(e.bounds.right.value.CssText())
		}
		return result.String()
	}
	if e.bounds.left.IsValid() {
		result.WriteString(e.bounds.left.value.CssText())
		result.WriteString(" ")
		result.WriteString(mediaQueryOperatorToString(e.bounds.left.op))
		result.WriteString(" ")
	}
	result.WriteString(e.mediaFeature)
	if e.bounds.right.IsValid() {
		result.WriteString(" ")
		result.WriteString(mediaQueryOperatorToString(e.bounds.right.op))
		result.WriteString(" ")
		result.WriteString(e.bounds.right.value.CssText())
	}
	return result.String()
}

// MediaQueryFeatureExpNode is blink::MediaQueryFeatureExpNode
// (media_query_exp.h): the ConditionalExpNode leaf holding one
// media feature expression.
type MediaQueryFeatureExpNode struct{ exp MediaQueryExp }

// Name mirrors MediaQueryFeatureExpNode::Name.
func (n *MediaQueryFeatureExpNode) Name() string { return n.exp.MediaFeature() }

// Bounds mirrors MediaQueryFeatureExpNode::Bounds.
func (n *MediaQueryFeatureExpNode) Bounds() MediaQueryExpBounds { return n.exp.Bounds() }

// GetMediaQueryExp mirrors MediaQueryFeatureExpNode::GetMediaQueryExp.
func (n *MediaQueryFeatureExpNode) GetMediaQueryExp() MediaQueryExp { return n.exp }

// Evaluate mirrors MediaQueryFeatureExpNode::Evaluate
// (media_query_exp.cc:811-814).
func (n *MediaQueryFeatureExpNode) Evaluate(visitor ConditionalExpNodeVisitor) KleeneValue {
	return visitor.EvaluateMediaQueryFeatureExpNode(n)
}

// SerializeTo mirrors MediaQueryFeatureExpNode::SerializeTo
// (media_query_exp.cc:816-818).
func (n *MediaQueryFeatureExpNode) SerializeTo(builder *strings.Builder) {
	builder.WriteString(n.exp.Serialize())
}

// IsWidthDependent mirrors MediaQueryExp::IsWidthDependent
// (media_query_exp.cc).
func (e MediaQueryExp) IsWidthDependent() bool {
	return e.valid && oneOf(e.mediaFeature,
		widthMediaFeature, minWidthMediaFeature, maxWidthMediaFeature,
		aspectRatioMediaFeature, minAspectRatioMediaFeature, maxAspectRatioMediaFeature,
		orientationMediaFeature)
}

// IsHeightDependent mirrors MediaQueryExp::IsHeightDependent
// (media_query_exp.cc).
func (e MediaQueryExp) IsHeightDependent() bool {
	return e.valid && oneOf(e.mediaFeature,
		heightMediaFeature, minHeightMediaFeature, maxHeightMediaFeature,
		aspectRatioMediaFeature, minAspectRatioMediaFeature, maxAspectRatioMediaFeature,
		orientationMediaFeature)
}
