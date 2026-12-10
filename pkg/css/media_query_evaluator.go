package css

import (
	"math"

	"louis14/pkg/geometry/layoutunit"
)

// This file is blink's media_query_evaluator.h / media_query_evaluator.cc
// (third_party/blink/renderer/core/css/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

// applyRestrictor mirrors blink::ApplyRestrictor
// (media_query_evaluator.cc:91-97): `not` negates a known result and
// leaves an unknown one unknown; `only` changes nothing.
func applyRestrictor(r MediaQueryRestrictorType, value KleeneValue) KleeneValue {
	if r == RestrictorNot && value != KleeneUnknown {
		if value == KleeneFalse {
			return KleeneTrue
		}
		return KleeneFalse
	}
	return value
}

// mediaFeatureEvalFunc is blink's EvalFunc (media_query_evaluator.cc).
type mediaFeatureEvalFunc func(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool

// MediaQueryEvaluator is blink::MediaQueryEvaluator
// (media_query_evaluator.h): it evaluates media queries against a
// MediaValues.
//
// Not ported: the constructor taking a static media type, the result
// flags (MediaQueryResultFlags, DidResultsChange), custom media
// (EvalCustomMedia) and style() features (EvalStyleFeature).
type MediaQueryEvaluator struct {
	mediaValues *MediaValues
}

// NewMediaQueryEvaluator mirrors
// MediaQueryEvaluator::MediaQueryEvaluator(const MediaValues*)
// (media_query_evaluator.cc).
func NewMediaQueryEvaluator(mediaValues *MediaValues) *MediaQueryEvaluator {
	return &MediaQueryEvaluator{mediaValues: mediaValues}
}

// MediaType mirrors MediaQueryEvaluator::MediaType
// (media_query_evaluator.cc:133-143).
func (e *MediaQueryEvaluator) MediaType() string { return e.mediaValues.MediaType }

// MediaTypeMatch mirrors MediaQueryEvaluator::MediaTypeMatch
// (media_query_evaluator.cc:145-150).
func (e *MediaQueryEvaluator) MediaTypeMatch(mediaTypeToMatch string) bool {
	return mediaTypeToMatch == "" ||
		asciiToLower(mediaTypeToMatch) == mediaTypeAll ||
		asciiToLower(mediaTypeToMatch) == asciiToLower(e.MediaType())
}

// EvalQuery mirrors MediaQueryEvaluator::Eval(const MediaQuery&)
// (media_query_evaluator.cc).
func (e *MediaQueryEvaluator) EvalQuery(query *MediaQuery) KleeneValue {
	if !e.MediaTypeMatch(query.MediaType()) {
		return applyRestrictor(query.Restrictor(), KleeneFalse)
	}
	if query.ExpNode() == nil {
		return applyRestrictor(query.Restrictor(), KleeneTrue)
	}
	return applyRestrictor(query.Restrictor(), e.EvalNode(query.ExpNode()))
}

// Eval mirrors MediaQueryEvaluator::Eval(const MediaQuerySet&)
// (media_query_evaluator.cc).
func (e *MediaQueryEvaluator) Eval(querySet *MediaQuerySet) bool {
	queries := querySet.QueryVector()
	if len(queries) == 0 {
		return true // An empty query list evaluates to true.
	}

	// Iterate over queries, stop if any of them eval to true (OR semantics).
	result := KleeneFalse
	for i := 0; i < len(queries) && result != KleeneTrue; i++ {
		result = e.EvalQuery(queries[i])
	}
	return result == KleeneTrue
}

// EvalNode mirrors MediaQueryEvaluator::Eval(const ConditionalExpNode&)
// (media_query_evaluator.cc). The evaluator is the visitor, where
// Blink has a local Handler class forwarding to EvalFeature.
func (e *MediaQueryEvaluator) EvalNode(node ConditionalExpNode) KleeneValue {
	return node.Evaluate(e)
}

// EvaluateMediaQueryFeatureExpNode is the ConditionalExpNodeVisitor
// method: Handler::EvaluateMediaQueryFeatureExpNode in
// MediaQueryEvaluator::Eval (media_query_evaluator.cc).
func (e *MediaQueryEvaluator) EvaluateMediaQueryFeatureExpNode(feature *MediaQueryFeatureExpNode) KleeneValue {
	return e.EvalFeature(feature)
}

// handleNegativeMediaFeatureValue mirrors
// blink::HandleNegativeMediaFeatureValue (media_query_evaluator.cc:254-265).
// As per
// https://w3c.github.io/csswg-drafts/mediaqueries/#false-in-the-negative-range
func handleNegativeMediaFeatureValue(op MediaQueryOperator) bool {
	switch op {
	case MediaQueryOperatorGt, MediaQueryOperatorGe:
		return true
	}
	return false
}

// compareValue mirrors blink::CompareValue (media_query_evaluator.cc:268-286).
func compareValue[T int | float32](actualValue, queryValue T, op MediaQueryOperator) bool {
	if queryValue < 0 {
		return handleNegativeMediaFeatureValue(op)
	}
	switch op {
	case MediaQueryOperatorGe:
		return actualValue >= queryValue
	case MediaQueryOperatorLe:
		return actualValue <= queryValue
	case MediaQueryOperatorEq, MediaQueryOperatorNone:
		return actualValue == queryValue
	case MediaQueryOperatorLt:
		return actualValue < queryValue
	case MediaQueryOperatorGt:
		return actualValue > queryValue
	}
	return false
}

// compareDoubleValue mirrors blink::CompareDoubleValue
// (media_query_evaluator.cc:288-309).
func compareDoubleValue(actualValue, queryValue float64, op MediaQueryOperator) bool {
	if queryValue < 0 {
		return handleNegativeMediaFeatureValue(op)
	}
	const precision = layoutunit.Epsilon
	switch op {
	case MediaQueryOperatorGe:
		return actualValue >= (queryValue - precision)
	case MediaQueryOperatorLe:
		return actualValue <= (queryValue + precision)
	case MediaQueryOperatorEq, MediaQueryOperatorNone:
		return math.Abs(actualValue-queryValue) <= precision
	case MediaQueryOperatorLt:
		return actualValue < queryValue
	case MediaQueryOperatorGt:
		return actualValue > queryValue
	}
	return false
}

// compareAspectRatioValue mirrors blink::CompareAspectRatioValue
// (media_query_evaluator.cc:311-322).
func compareAspectRatioValue(value MediaQueryExpValue, width, height int, op MediaQueryOperator, mediaValues *MediaValues) bool {
	if value.IsRatio() {
		resolver := mediaValues.lengthResolver()
		return compareDoubleValue(
			float64(width)*value.Denominator(resolver),
			float64(height)*value.Numerator(resolver), op)
	}
	return false
}

// clampToFloat is WTF's ClampTo<float>(double): the value saturated to the
// range of float.
func clampToFloat(value float64) float32 {
	switch {
	case value >= math.MaxFloat32:
		return math.MaxFloat32
	case value <= -math.MaxFloat32:
		return -math.MaxFloat32
	}
	return float32(value)
}

// clampToInt is WTF's ClampTo<int>: the value truncated and saturated to
// the range of int.
func clampToInt[T float32 | float64](value T) int {
	switch {
	case float64(value) >= math.MaxInt32:
		return math.MaxInt32
	case float64(value) <= math.MinInt32:
		return math.MinInt32
	case value != value: // NaN
		return 0
	}
	return int(value)
}

// numberValue mirrors blink::NumberValue (media_query_evaluator.cc:324-332).
func numberValue(value MediaQueryExpValue, mediaValues *MediaValues) (result float32, ok bool) {
	if value.IsNumber() {
		return clampToFloat(value.Value(mediaValues.lengthResolver())), true
	}
	return 0, false
}

// colorMediaFeatureEval mirrors blink::ColorMediaFeatureEval
// (media_query_evaluator.cc:334-345).
func colorMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	bitsPerComponent := mediaValues.ColorBitsPerComponent
	if value.IsValid() {
		number, ok := numberValue(value, mediaValues)
		return ok && compareValue(bitsPerComponent, clampToInt(number), op)
	}
	return bitsPerComponent != 0
}

// colorIndexMediaFeatureEval mirrors blink::ColorIndexMediaFeatureEval
// (media_query_evaluator.cc:347-362).
func colorIndexMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	// FIXME: We currently assume that we do not support indexed displays,
	// as it is unknown how to retrieve the information if the display mode
	// is indexed. This matches Firefox.
	if !value.IsValid() {
		return false
	}
	// Acording to spec, if the device does not use a color lookup table,
	// the value is zero.
	number, ok := numberValue(value, mediaValues)
	return ok && compareValue(0, clampToInt(number), op)
}

// monochromeMediaFeatureEval mirrors blink::MonochromeMediaFeatureEval
// (media_query_evaluator.cc:364-374).
func monochromeMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	bitsPerComponent := mediaValues.MonochromeBitsPerComponent
	if value.IsValid() {
		number, ok := numberValue(value, mediaValues)
		return ok && compareValue(bitsPerComponent, clampToInt(number), op)
	}
	return bitsPerComponent != 0
}

// displayModeMediaFeatureEval mirrors blink::DisplayModeMediaFeatureEval
// (media_query_evaluator.cc:376-415). MediaValues holds the display mode
// as its keyword, so the switch over CSSValueID is one comparison.
func displayModeMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	// isValid() is false if there is no parameter. Without parameter we
	// should return true to indicate that displayModeMediaFeature is
	// enabled in the browser.
	if !value.IsValid() {
		return true
	}
	if !value.IsId() {
		return false
	}
	return value.Id() == mediaValues.DisplayMode
}

// orientationMediaFeatureEval mirrors blink::OrientationMediaFeatureEval
// (media_query_evaluator.cc:468-484).
func orientationMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	width := mediaValues.ViewportWidth
	height := mediaValues.ViewportHeight

	if value.IsId() {
		if width > height { // Square viewport is portrait.
			return value.Id() == "landscape"
		}
		return value.Id() == "portrait"
	}

	// Expression (orientation) evaluates to true if width and height >= 0.
	return height >= 0 && width >= 0
}

// aspectRatioMediaFeatureEval mirrors blink::AspectRatioMediaFeatureEval
// (media_query_evaluator.cc:486-497). As in Blink, the viewport size is
// truncated to int for the comparison.
func aspectRatioMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	if value.IsValid() {
		return compareAspectRatioValue(value, int(mediaValues.ViewportWidth), int(mediaValues.ViewportHeight), op, mediaValues)
	}
	// ({,min-,max-}aspect-ratio)
	// assume if we have a device, its aspect ratio is non-zero.
	return true
}

// deviceAspectRatioMediaFeatureEval mirrors
// blink::DeviceAspectRatioMediaFeatureEval (media_query_evaluator.cc:499-511).
func deviceAspectRatioMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	if value.IsValid() {
		return compareAspectRatioValue(value, mediaValues.DeviceWidth, mediaValues.DeviceHeight, op, mediaValues)
	}
	// ({,min-,max-}device-aspect-ratio)
	// assume if we have a device, its aspect ratio is non-zero.
	return true
}

// dynamicRangeMediaFeatureEval mirrors blink::DynamicRangeMediaFeatureEval
// (media_query_evaluator.cc:513-533).
func dynamicRangeMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	if !value.IsId() {
		return false
	}
	if value.Id() == "standard" {
		return true
	}
	// high
	return mediaValues.DeviceSupportsHDR
}

// evalResolution mirrors blink::EvalResolution
// (media_query_evaluator.cc:543-593).
func evalResolution(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	// According to MQ4, only 'screen', 'print' and 'speech' may match.
	// FIXME: What should speech match?
	// https://www.w3.org/Style/CSS/Tracker/issues/348
	var actualResolution float32

	// This checks the actual media type applied to the document, and we
	// know this method only got called if this media type matches the one
	// defined in the query. Thus, if if the document's media type is
	// "print", the media type of the query will either be "print" or "all".
	switch asciiToLower(mediaValues.MediaType) {
	case mediaTypeScreen:
		actualResolution = mediaValues.DevicePixelRatio
	case mediaTypePrint:
		// The resolution of images while printing should not depend on the
		// DPI of the screen. Until we support proper ways of querying this
		// info we use 300px which is considered minimum for current
		// printers.
		actualResolution = 300 / cssPixelsPerInch
	}

	if !value.IsValid() {
		return actualResolution != 0
	}

	resolver := mediaValues.lengthResolver()
	if value.IsNumber() {
		return compareValue(actualResolution, clampToFloat(value.Value(resolver)), op)
	}

	if !value.IsResolution() {
		return false
	}

	// The canonical resolution unit is dppx, whose
	// ConversionToCanonicalUnitsScaleFactor is 1.
	valueInDppx := clampToFloat(value.Value(resolver))
	if value.IsDotsPerCentimeter() {
		// To match DPCM to DPPX values, we limit to 2 decimal points. The
		// https://drafts.csswg.org/css-values/#absolute-lengths recommends
		// "that the pixel unit refer to the whole number of device pixels
		// that best approximates the reference pixel". With that in mind,
		// allowing 2 decimal point precision seems appropriate.
		return compareValue(
			float32(math.Floor(float64(0.5+100*actualResolution)))/100,
			float32(math.Floor(float64(0.5+100*valueInDppx)))/100, op)
	}

	return compareValue(actualResolution, valueInDppx, op)
}

// devicePixelRatioMediaFeatureEval mirrors
// blink::DevicePixelRatioMediaFeatureEval (media_query_evaluator.cc:595-603).
func devicePixelRatioMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	return (!value.IsValid() || value.IsNumber()) && evalResolution(value, op, mediaValues)
}

// resolutionMediaFeatureEval mirrors blink::ResolutionMediaFeatureEval
// (media_query_evaluator.cc:605-610).
func resolutionMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	return (!value.IsValid() || value.IsResolution()) && evalResolution(value, op, mediaValues)
}

// gridMediaFeatureEval mirrors blink::GridMediaFeatureEval
// (media_query_evaluator.cc:612-622).
func gridMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	// if output device is bitmap, grid: 0 == true
	// assume we have bitmap device
	if number, ok := numberValue(value, mediaValues); value.IsValid() && ok {
		return compareValue(clampToInt(number), 0, op)
	}
	return false
}

// computeLength mirrors blink::ComputeLength (media_query_evaluator.cc:624-638).
func computeLength(value MediaQueryExpValue, mediaValues *MediaValues) (result float64, ok bool) {
	if value.IsNumber() {
		result = float64(clampToInt(value.Value(mediaValues.lengthResolver())))
		return result, !mediaValues.StrictMode || result == 0
	}
	if value.IsValue() {
		return value.Value(mediaValues.lengthResolver()), true
	}
	return 0, false
}

// computeLengthAndCompare mirrors blink::ComputeLengthAndCompare
// (media_query_evaluator.cc:640-647).
func computeLengthAndCompare(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues, compareToValue float64) bool {
	length, ok := computeLength(value, mediaValues)
	return ok && compareDoubleValue(compareToValue, length, op)
}

// deviceHeightMediaFeatureEval mirrors blink::DeviceHeightMediaFeatureEval
// (media_query_evaluator.cc:649-660).
func deviceHeightMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	if value.IsValid() {
		return computeLengthAndCompare(value, op, mediaValues, float64(mediaValues.DeviceHeight))
	}
	// ({,min-,max-}device-height)
	// assume if we have a device, assume non-zero
	return true
}

// deviceWidthMediaFeatureEval mirrors blink::DeviceWidthMediaFeatureEval
// (media_query_evaluator.cc:662-673).
func deviceWidthMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	if value.IsValid() {
		return computeLengthAndCompare(value, op, mediaValues, float64(mediaValues.DeviceWidth))
	}
	// ({,min-,max-}device-width)
	// assume if we have a device, assume non-zero
	return true
}

// heightMediaFeatureEval mirrors blink::HeightMediaFeatureEval
// (media_query_evaluator.cc:675-684).
func heightMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	height := mediaValues.ViewportHeight
	if value.IsValid() {
		return computeLengthAndCompare(value, op, mediaValues, height)
	}
	return height != 0
}

// widthMediaFeatureEval mirrors blink::WidthMediaFeatureEval
// (media_query_evaluator.cc:686-695).
func widthMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	width := mediaValues.ViewportWidth
	if value.IsValid() {
		return computeLengthAndCompare(value, op, mediaValues, width)
	}
	return width != 0
}

// withOperator is one of Blink's min-/max- trampolines
// (media_query_evaluator.cc), "which set the prefix according to
// the media feature expression used": eval called with op in place of the
// expression's own operator.
func withOperator(eval mediaFeatureEvalFunc, op MediaQueryOperator) mediaFeatureEvalFunc {
	return func(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
		return eval(value, op, mediaValues)
	}
}

// transform3dMediaFeatureEval mirrors blink::Transform3dMediaFeatureEval
// (media_query_evaluator.cc:908-928).
func transform3dMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	threeDEnabled := mediaValues.ThreeDEnabled
	have3dRendering := 0
	if threeDEnabled {
		have3dRendering = 1
	}
	if value.IsValid() {
		number, ok := numberValue(value, mediaValues)
		return ok && compareValue(have3dRendering, clampToInt(number), op)
	}
	return threeDEnabled
}

// hoverMediaFeatureEval mirrors blink::HoverMediaFeatureEval
// (media_query_evaluator.cc:930-946).
func hoverMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	hover := mediaValues.PrimaryHoverType
	if !value.IsValid() {
		return hover != HoverNone
	}
	if !value.IsId() {
		return false
	}
	return (hover == HoverNone && value.Id() == "none") ||
		(hover == HoverHoverType && value.Id() == "hover")
}

// anyHoverMediaFeatureEval mirrors blink::AnyHoverMediaFeatureEval
// (media_query_evaluator.cc:948-970).
func anyHoverMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	availableHoverTypes := mediaValues.AvailableHoverTypes
	if !value.IsValid() {
		return availableHoverTypes&^int(HoverNone) != 0
	}
	if !value.IsId() {
		return false
	}
	if value.Id() == "none" {
		return availableHoverTypes&int(HoverNone) != 0
	}
	// hover
	return availableHoverTypes&int(HoverHoverType) != 0
}

// pointerMediaFeatureEval mirrors blink::PointerMediaFeatureEval
// (media_query_evaluator.cc:981-1000).
func pointerMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	pointer := mediaValues.PrimaryPointerType
	if !value.IsValid() {
		return pointer != PointerNone
	}
	if !value.IsId() {
		return false
	}
	return (pointer == PointerNone && value.Id() == "none") ||
		(pointer == PointerCoarseType && value.Id() == "coarse") ||
		(pointer == PointerFineType && value.Id() == "fine")
}

// prefersReducedMotionMediaFeatureEval mirrors
// blink::PrefersReducedMotionMediaFeatureEval
// (media_query_evaluator.cc:1002-1021).
func prefersReducedMotionMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	if !value.IsValid() {
		return mediaValues.PrefersReducedMotion
	}
	if !value.IsId() {
		return false
	}
	return (value.Id() == "no-preference") != mediaValues.PrefersReducedMotion
}

// prefersReducedTransparencyMediaFeatureEval mirrors
// blink::PrefersReducedTransparencyMediaFeatureEval
// (media_query_evaluator.cc:1042-1059).
func prefersReducedTransparencyMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	if !value.IsValid() {
		return mediaValues.PrefersReducedTransparency
	}
	if !value.IsId() {
		return false
	}
	return (value.Id() == "no-preference") != mediaValues.PrefersReducedTransparency
}

// anyPointerMediaFeatureEval mirrors blink::AnyPointerMediaFeatureEval
// (media_query_evaluator.cc:1061-1086).
func anyPointerMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	availablePointers := mediaValues.AvailablePointerTypes
	if !value.IsValid() {
		return availablePointers&^int(PointerNone) != 0
	}
	if !value.IsId() {
		return false
	}
	switch value.Id() {
	case "coarse":
		return availablePointers&int(PointerCoarseType) != 0
	case "fine":
		return availablePointers&int(PointerFineType) != 0
	}
	// none
	return availablePointers&int(PointerNone) != 0
}

// scanMediaFeatureEval mirrors blink::ScanMediaFeatureEval
// (media_query_evaluator.cc:1088-1109).
func scanMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	// Scan only applies to tv media.
	if asciiToLower(mediaValues.MediaType) != mediaTypeTv {
		return false
	}
	if !value.IsValid() {
		return true
	}
	if !value.IsId() {
		return false
	}
	// If a platform interface supplies progressive/interlace info for TVs
	// in the future, it needs to be handled here. For now, assume a modern
	// TV with progressive display.
	return value.Id() == "progressive"
}

// colorGamutMediaFeatureEval mirrors blink::ColorGamutMediaFeatureEval
// (media_query_evaluator.cc:1111-1151).
func colorGamutMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	// isValid() is false if there is no parameter. Without parameter we
	// should return true to indicate that colorGamutMediaFeature is enabled
	// in the browser.
	if !value.IsValid() {
		return true
	}
	if !value.IsId() {
		return false
	}
	switch mediaValues.ColorGamut {
	case ColorSpaceGamutP3:
		return value.Id() == "srgb" || value.Id() == "p3"
	case ColorSpaceGamutBT2020:
		return value.Id() == "srgb" || value.Id() == "p3" || value.Id() == "rec2020"
	}
	return value.Id() == "srgb"
}

// prefersColorSchemeMediaFeatureEval mirrors
// blink::PrefersColorSchemeMediaFeatureEval
// (media_query_evaluator.cc:1153-1174).
func prefersColorSchemeMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	preferredScheme := mediaValues.PreferredColorScheme
	if !value.IsValid() {
		return true
	}
	if !value.IsId() {
		return false
	}
	return (preferredScheme == PreferredColorSchemeDark && value.Id() == "dark") ||
		(preferredScheme == PreferredColorSchemeLight && value.Id() == "light")
}

// prefersContrastMediaFeatureEval mirrors
// blink::PrefersContrastMediaFeatureEval
// (media_query_evaluator.cc:1176-1205).
func prefersContrastMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	preferredContrast := mediaValues.PreferredContrast
	if !value.IsValid() {
		return preferredContrast != PreferredContrastNoPreference
	}
	if !value.IsId() {
		return false
	}
	switch value.Id() {
	case "more":
		return preferredContrast == PreferredContrastMore
	case "less":
		return preferredContrast == PreferredContrastLess
	case "no-preference":
		return preferredContrast == PreferredContrastNoPreference
	}
	// custom
	return preferredContrast == PreferredContrastCustom
}

// forcedColorsMediaFeatureEval mirrors blink::ForcedColorsMediaFeatureEval
// (media_query_evaluator.cc:1207-1228).
func forcedColorsMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	forcedColors := mediaValues.ForcedColors
	if !value.IsValid() {
		return forcedColors != ForcedColorsNone
	}
	if !value.IsId() {
		return false
	}
	return (forcedColors == ForcedColorsNone && value.Id() == "none") ||
		(forcedColors != ForcedColorsNone && value.Id() == "active")
}

// horizontalViewportSegmentsMediaFeatureEval mirrors
// blink::HorizontalViewportSegmentsMediaFeatureEval
// (media_query_evaluator.cc:1251-1268).
func horizontalViewportSegmentsMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	if !value.IsValid() {
		return true
	}
	number, ok := numberValue(value, mediaValues)
	return ok && compareValue(mediaValues.HorizontalViewportSegments, clampToInt(number), op)
}

// verticalViewportSegmentsMediaFeatureEval mirrors
// blink::VerticalViewportSegmentsMediaFeatureEval
// (media_query_evaluator.cc:1270-1286).
func verticalViewportSegmentsMediaFeatureEval(value MediaQueryExpValue, op MediaQueryOperator, mediaValues *MediaValues) bool {
	if !value.IsValid() {
		return true
	}
	number, ok := numberValue(value, mediaValues)
	return ok && compareValue(mediaValues.VerticalViewportSegments, clampToInt(number), op)
}

// canScroll is OverflowInlineMediaFeatureEval's and
// OverflowBlockMediaFeatureEval's can_scroll, and UpdateMediaFeatureEval's
// can_update: every media type but print.
func canScroll(mediaValues *MediaValues) bool {
	return asciiToLower(mediaValues.MediaType) != mediaTypePrint
}

// overflowInlineMediaFeatureEval mirrors
// blink::OverflowInlineMediaFeatureEval (media_query_evaluator.cc:1288-1310).
func overflowInlineMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	if !value.IsValid() {
		return canScroll(mediaValues)
	}
	if value.Id() == "none" {
		return !canScroll(mediaValues)
	}
	// scroll
	return canScroll(mediaValues)
}

// overflowBlockMediaFeatureEval mirrors blink::OverflowBlockMediaFeatureEval
// (media_query_evaluator.cc:1312-1336).
func overflowBlockMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	if !value.IsValid() {
		return true
	}
	switch value.Id() {
	case "none":
		return false
	case "scroll":
		return canScroll(mediaValues)
	}
	// paged
	return !canScroll(mediaValues)
}

// devicePostureMediaFeatureEval mirrors blink::DevicePostureMediaFeatureEval
// (media_query_evaluator.cc:1338-1363).
func devicePostureMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	if !value.IsValid() {
		return true
	}
	if value.Id() == "continuous" {
		return mediaValues.DevicePosture == DevicePostureContinuous
	}
	// folded
	return mediaValues.DevicePosture == DevicePostureFolded
}

// updateMediaFeatureEval mirrors blink::UpdateMediaFeatureEval
// (media_query_evaluator.cc:1365-1394).
func updateMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	canUpdate := canScroll(mediaValues)
	if !value.IsValid() {
		return canUpdate
	}
	switch value.Id() {
	case "none":
		return !canUpdate
	case "slow":
		return canUpdate && mediaValues.OutputDeviceUpdateAbility == OutputDeviceUpdateAbilitySlowType
	}
	// fast
	return canUpdate && mediaValues.OutputDeviceUpdateAbility == OutputDeviceUpdateAbilityFastType
}

// scriptingMediaFeatureEval mirrors blink::ScriptingMediaFeatureEval
// (media_query_evaluator.cc:1552-1576).
func scriptingMediaFeatureEval(value MediaQueryExpValue, _ MediaQueryOperator, mediaValues *MediaValues) bool {
	if !value.IsValid() {
		return mediaValues.Scripting == ScriptingEnabled
	}
	if !value.IsId() {
		return false
	}
	switch value.Id() {
	case "none":
		return mediaValues.Scripting == ScriptingNone
	case "initial-only":
		return mediaValues.Scripting == ScriptingInitialOnly
	}
	// enabled
	return mediaValues.Scripting == ScriptingEnabled
}

// reverseOperator mirrors blink::ReverseOperator
// (media_query_evaluator.cc:1618-1634).
func reverseOperator(op MediaQueryOperator) MediaQueryOperator {
	switch op {
	case MediaQueryOperatorLt:
		return MediaQueryOperatorGt
	case MediaQueryOperatorLe:
		return MediaQueryOperatorGe
	case MediaQueryOperatorGt:
		return MediaQueryOperatorLt
	case MediaQueryOperatorGe:
		return MediaQueryOperatorLe
	}
	return op
}

// mediaFeatureFunctionMap is blink's g_function_map, which
// MediaQueryEvaluator::Init (media_query_evaluator.cc) fills with
// one <Name>MediaFeatureEval per name in media_feature_names.json5.
//
// Not in the map, because the parser never yields them for @media: the
// container-query features (block-size, inline-size and their min-/max-
// forms, stuck, snapped, scrollable, scrolled, fallback), which
// MediaQueryFeatureSet::IsAllowed refuses, and the features whose runtime
// flag is off (display-state, resizable, navigation-controls,
// inverted-colors, video-dynamic-range, prefers-reduced-data,
// origin-trial-test), which take no value and no boolean form.
var mediaFeatureFunctionMap = map[string]mediaFeatureEvalFunc{
	anyHoverMediaFeature:                   anyHoverMediaFeatureEval,
	anyPointerMediaFeature:                 anyPointerMediaFeatureEval,
	colorMediaFeature:                      colorMediaFeatureEval,
	colorIndexMediaFeature:                 colorIndexMediaFeatureEval,
	colorGamutMediaFeature:                 colorGamutMediaFeatureEval,
	forcedColorsMediaFeature:               forcedColorsMediaFeatureEval,
	gridMediaFeature:                       gridMediaFeatureEval,
	monochromeMediaFeature:                 monochromeMediaFeatureEval,
	heightMediaFeature:                     heightMediaFeatureEval,
	hoverMediaFeature:                      hoverMediaFeatureEval,
	widthMediaFeature:                      widthMediaFeatureEval,
	orientationMediaFeature:                orientationMediaFeatureEval,
	aspectRatioMediaFeature:                aspectRatioMediaFeatureEval,
	deviceAspectRatioMediaFeature:          deviceAspectRatioMediaFeatureEval,
	dynamicRangeMediaFeature:               dynamicRangeMediaFeatureEval,
	devicePixelRatioMediaFeature:           devicePixelRatioMediaFeatureEval,
	deviceHeightMediaFeature:               deviceHeightMediaFeatureEval,
	deviceWidthMediaFeature:                deviceWidthMediaFeatureEval,
	displayModeMediaFeature:                displayModeMediaFeatureEval,
	maxColorMediaFeature:                   withOperator(colorMediaFeatureEval, MediaQueryOperatorLe),
	maxColorIndexMediaFeature:              withOperator(colorIndexMediaFeatureEval, MediaQueryOperatorLe),
	maxAspectRatioMediaFeature:             withOperator(aspectRatioMediaFeatureEval, MediaQueryOperatorLe),
	maxDeviceAspectRatioMediaFeature:       withOperator(deviceAspectRatioMediaFeatureEval, MediaQueryOperatorLe),
	maxDevicePixelRatioMediaFeature:        withOperator(devicePixelRatioMediaFeatureEval, MediaQueryOperatorLe),
	maxDeviceHeightMediaFeature:            withOperator(deviceHeightMediaFeatureEval, MediaQueryOperatorLe),
	maxDeviceWidthMediaFeature:             withOperator(deviceWidthMediaFeatureEval, MediaQueryOperatorLe),
	maxHeightMediaFeature:                  withOperator(heightMediaFeatureEval, MediaQueryOperatorLe),
	maxMonochromeMediaFeature:              withOperator(monochromeMediaFeatureEval, MediaQueryOperatorLe),
	maxWidthMediaFeature:                   withOperator(widthMediaFeatureEval, MediaQueryOperatorLe),
	maxResolutionMediaFeature:              withOperator(resolutionMediaFeatureEval, MediaQueryOperatorLe),
	minColorMediaFeature:                   withOperator(colorMediaFeatureEval, MediaQueryOperatorGe),
	minColorIndexMediaFeature:              withOperator(colorIndexMediaFeatureEval, MediaQueryOperatorGe),
	minAspectRatioMediaFeature:             withOperator(aspectRatioMediaFeatureEval, MediaQueryOperatorGe),
	minDeviceAspectRatioMediaFeature:       withOperator(deviceAspectRatioMediaFeatureEval, MediaQueryOperatorGe),
	minDevicePixelRatioMediaFeature:        withOperator(devicePixelRatioMediaFeatureEval, MediaQueryOperatorGe),
	minDeviceHeightMediaFeature:            withOperator(deviceHeightMediaFeatureEval, MediaQueryOperatorGe),
	minDeviceWidthMediaFeature:             withOperator(deviceWidthMediaFeatureEval, MediaQueryOperatorGe),
	minHeightMediaFeature:                  withOperator(heightMediaFeatureEval, MediaQueryOperatorGe),
	minMonochromeMediaFeature:              withOperator(monochromeMediaFeatureEval, MediaQueryOperatorGe),
	minWidthMediaFeature:                   withOperator(widthMediaFeatureEval, MediaQueryOperatorGe),
	minResolutionMediaFeature:              withOperator(resolutionMediaFeatureEval, MediaQueryOperatorGe),
	pointerMediaFeature:                    pointerMediaFeatureEval,
	prefersColorSchemeMediaFeature:         prefersColorSchemeMediaFeatureEval,
	prefersContrastMediaFeature:            prefersContrastMediaFeatureEval,
	prefersReducedMotionMediaFeature:       prefersReducedMotionMediaFeatureEval,
	prefersReducedTransparencyMediaFeature: prefersReducedTransparencyMediaFeatureEval,
	resolutionMediaFeature:                 resolutionMediaFeatureEval,
	transform3dMediaFeature:                transform3dMediaFeatureEval,
	scanMediaFeature:                       scanMediaFeatureEval,
	overflowInlineMediaFeature:             overflowInlineMediaFeatureEval,
	overflowBlockMediaFeature:              overflowBlockMediaFeatureEval,
	updateMediaFeature:                     updateMediaFeatureEval,
	devicePostureMediaFeature:              devicePostureMediaFeatureEval,
	horizontalViewportSegmentsMediaFeature: horizontalViewportSegmentsMediaFeatureEval,
	verticalViewportSegmentsMediaFeature:   verticalViewportSegmentsMediaFeatureEval,
	scriptingMediaFeature:                  scriptingMediaFeatureEval,
}

// EvalFeature mirrors MediaQueryEvaluator::EvalFeature
// (media_query_evaluator.cc:1646-1725).
func (e *MediaQueryEvaluator) EvalFeature(feature *MediaQueryFeatureExpNode) KleeneValue {
	exp := feature.GetMediaQueryExp()
	if !e.mediaValues.HasViewport && (exp.IsWidthDependent() || exp.IsHeightDependent()) {
		return KleeneUnknown
	}

	eval := mediaFeatureFunctionMap[feature.Name()]
	if eval == nil {
		return KleeneFalse
	}

	bounds := feature.Bounds()

	result := true

	if !bounds.IsRange() || bounds.right.IsValid() {
		result = result && eval(bounds.right.value, bounds.right.op, e.mediaValues)
	}

	if bounds.left.IsValid() {
		op := reverseOperator(bounds.left.op)
		result = result && eval(bounds.left.value, op, e.mediaValues)
	}

	if result {
		return KleeneTrue
	}
	return KleeneFalse
}
