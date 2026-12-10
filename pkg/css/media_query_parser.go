package css

// This file is blink's media_query_parser.h / media_query_parser.cc
// (third_party/blink/renderer/core/css/parser/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

// mediaQueryParserFeatureSet is blink::MediaQueryParser::FeatureSet
// (media_query_parser.h): the features a conditional rule's
// feature expressions may use. @media has MediaQueryFeatureSet.
//
// Not ported: IsCaseSensitive, SupportsStyleRange and
// SupportsElementDependent, which are false for every feature set but the
// container style() query's, which louis14 does not parse with this
// parser.
type mediaQueryParserFeatureSet interface {
	// IsAllowed returns true if the feature name is allowed in this set.
	IsAllowed(feature string) bool
	// IsAllowedWithoutValue returns true if the feature name can be
	// queried without a value.
	IsAllowedWithoutValue(feature string) bool
	// IsAllowedWithValue returns true if the feature name can be queried
	// with a value.
	IsAllowedWithValue(feature string) bool
	// IsRangeTypeFeature reports whether the feature may be queried using
	// the range syntax.
	IsRangeTypeFeature(feature string) bool
}

// MediaQueryFeatureSet is blink::MediaQueryParser::MediaQueryFeatureSet
// (media_query_parser.h): the feature set of @media.
type MediaQueryFeatureSet struct{}

// IsAllowed mirrors MediaQueryParser::MediaQueryFeatureSet::IsAllowed
// (media_query_parser.cc:30-48): every name but the container-query-only
// features and, with CSSCustomMedia off, custom property names.
func (MediaQueryFeatureSet) IsAllowed(feature string) bool {
	if oneOf(feature,
		inlineSizeMediaFeature, minInlineSizeMediaFeature, maxInlineSizeMediaFeature,
		blockSizeMediaFeature, minBlockSizeMediaFeature, maxBlockSizeMediaFeature,
		stuckMediaFeature, snappedMediaFeature, scrollableMediaFeature) ||
		(feature == scrolledMediaFeature && cssScrolledContainerQueriesEnabled) ||
		(isValidVariableName(feature) && !cssCustomMediaEnabled) {
		return false
	}
	return true
}

// IsAllowedWithoutValue mirrors
// MediaQueryParser::MediaQueryFeatureSet::IsAllowedWithoutValue
// (media_query_parser.cc:50-111). Media features that are prefixed by
// min/max cannot be used without a value.
func (MediaQueryFeatureSet) IsAllowedWithoutValue(feature string) bool {
	return oneOf(feature,
		monochromeMediaFeature, colorMediaFeature, colorIndexMediaFeature, gridMediaFeature,
		heightMediaFeature, widthMediaFeature, deviceHeightMediaFeature, deviceWidthMediaFeature,
		orientationMediaFeature, aspectRatioMediaFeature, deviceAspectRatioMediaFeature,
		hoverMediaFeature, anyHoverMediaFeature, transform3dMediaFeature,
		pointerMediaFeature, anyPointerMediaFeature, devicePixelRatioMediaFeature,
		resolutionMediaFeature, displayModeMediaFeature, scanMediaFeature, colorGamutMediaFeature,
		prefersColorSchemeMediaFeature, prefersContrastMediaFeature, prefersReducedMotionMediaFeature,
		overflowInlineMediaFeature, overflowBlockMediaFeature, updateMediaFeature,
		prefersReducedTransparencyMediaFeature, scriptingMediaFeature) ||
		(feature == prefersReducedDataMediaFeature && prefersReducedDataEnabled) ||
		(feature == forcedColorsMediaFeature && forcedColorsEnabled) ||
		(feature == navigationControlsMediaFeature && mediaQueryNavigationControlsEnabled) ||
		(feature == originTrialTestMediaFeature && originTrialsSampleAPIEnabled) ||
		(feature == horizontalViewportSegmentsMediaFeature && viewportSegmentsEnabled) ||
		(feature == verticalViewportSegmentsMediaFeature && viewportSegmentsEnabled) ||
		(feature == devicePostureMediaFeature && devicePostureEnabled) ||
		(feature == invertedColorsMediaFeature && invertedColorsEnabled) ||
		isValidVariableName(feature) ||
		(desktopPWAsAdditionalWindowingControlsEnabled && feature == displayStateMediaFeature) ||
		(desktopPWAsAdditionalWindowingControlsEnabled && feature == resizableMediaFeature)
}

// IsAllowedWithValue mirrors
// MediaQueryParser::MediaQueryFeatureSet::IsAllowedWithValue
// (media_query_parser.cc:113-117).
func (MediaQueryFeatureSet) IsAllowedWithValue(feature string) bool {
	return !cssCustomMediaEnabled || !isValidVariableName(feature)
}

// IsRangeTypeFeature mirrors
// MediaQueryParser::MediaQueryFeatureSet::IsRangeTypeFeature
// (media_query_parser.cc:119-135).
func (MediaQueryFeatureSet) IsRangeTypeFeature(feature string) bool {
	return oneOf(feature,
		heightMediaFeature, widthMediaFeature, deviceHeightMediaFeature, deviceWidthMediaFeature,
		aspectRatioMediaFeature, deviceAspectRatioMediaFeature, resolutionMediaFeature,
		colorMediaFeature, colorIndexMediaFeature, monochromeMediaFeature, devicePixelRatioMediaFeature,
		horizontalViewportSegmentsMediaFeature, verticalViewportSegmentsMediaFeature)
}

// isValidVariableName mirrors blink::CSSVariableParser::IsValidVariableName
// (third_party/blink/renderer/core/css/parser/css_variable_parser.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a custom property name, `--`
// followed by at least one character.
func isValidVariableName(name string) bool {
	return len(name) >= 3 && name[0] == '-' && name[1] == '-'
}

// MediaQueryParser is blink::MediaQueryParser
// (media_query_parser.h): the ConditionalParser for media queries.
//
// Not ported: ParserType's kMediaConditionParser with ParseMediaCondition
// and ConsumeSingleCondition (the `sizes` attribute's media conditions),
// ParseCustomMediaDefinition (@custom-media), ConsumeStyleFeatureRange
// with ConsumeUnparsed (style() range queries), and the use counter.
type MediaQueryParser struct {
	ConditionalParser
}

// newMediaQueryParser mirrors MediaQueryParser::MediaQueryParser
// (media_query_parser.cc:165-174).
func newMediaQueryParser() *MediaQueryParser {
	parser := &MediaQueryParser{}
	parser.leaves = parser
	return parser
}

// ParseMediaQuerySet mirrors MediaQueryParser::ParseMediaQuerySet(StringView,
// ExecutionContext*) (media_query_parser.cc).
func ParseMediaQuerySet(queryString string) *MediaQuerySet {
	return ParseMediaQuerySetFromStream(NewCSSParserTokenStream(queryString))
}

// ParseMediaQuerySetFromStream mirrors
// MediaQueryParser::ParseMediaQuerySet(CSSParserTokenStream&,
// ExecutionContext*) (media_query_parser.cc).
func ParseMediaQuerySetFromStream(stream *CSSParserTokenStream) *MediaQuerySet {
	return newMediaQueryParser().parseImpl(stream)
}

// isRestrictorOrLogicalOperator mirrors blink::IsRestrictorOrLogicalOperator
// (media_query_parser.cc:178-185).
func isRestrictorOrLogicalOperator(token CSSParserToken) bool {
	return oneOf(asciiToLower(token.Value()), "not", "and", "or", "only", "layer")
}

// consumeUntilCommaInclusive mirrors blink::ConsumeUntilCommaInclusive
// (media_query_parser.cc:187-195).
func consumeUntilCommaInclusive(stream *CSSParserTokenStream) bool {
	stream.SkipUntilPeekedTypeIs(CommaToken)
	if stream.Peek().GetType() == CommaToken {
		stream.ConsumeIncludingWhitespace()
		return true
	}
	return false
}

// isComparisonDelimiter mirrors blink::IsComparisonDelimiter
// (media_query_parser.cc:197-199).
func isComparisonDelimiter(c byte) bool {
	return c == '<' || c == '>' || c == '='
}

// skipUntilComparisonOrColon mirrors blink::SkipUntilComparisonOrColon
// (media_query_parser.cc:201-219).
func skipUntilComparisonOrColon(stream *CSSParserTokenStream) {
	for !stream.AtEnd() {
		stream.SkipUntilPeekedTypeIs(DelimiterToken, ColonToken)
		if stream.AtEnd() {
			return
		}
		token := stream.Peek()
		if token.GetType() != DelimiterToken {
			// A colon.
			return
		}
		if isComparisonDelimiter(token.Delimiter()) {
			return
		}
		stream.Consume()
	}
}

// isLtLe mirrors blink::IsLtLe (media_query_parser.cc:221-223).
func isLtLe(op MediaQueryOperator) bool {
	return op == MediaQueryOperatorLt || op == MediaQueryOperatorLe
}

// isGtGe mirrors blink::IsGtGe (media_query_parser.cc:225-227).
func isGtGe(op MediaQueryOperator) bool {
	return op == MediaQueryOperatorGt || op == MediaQueryOperatorGe
}

// consumeRestrictor mirrors MediaQueryParser::ConsumeRestrictor
// (media_query_parser.cc:263-272).
func (p *MediaQueryParser) consumeRestrictor(stream *CSSParserTokenStream) MediaQueryRestrictorType {
	if ConsumeIfIdent(stream, "not") {
		return RestrictorNot
	}
	if ConsumeIfIdent(stream, "only") {
		return RestrictorOnly
	}
	return RestrictorNone
}

// consumeType mirrors MediaQueryParser::ConsumeType
// (media_query_parser.cc:274-282). ok is false where Blink returns the
// null atom.
func (p *MediaQueryParser) consumeType(stream *CSSParserTokenStream) (mediaType string, ok bool) {
	if stream.Peek().GetType() != IdentToken {
		return "", false
	}
	if isRestrictorOrLogicalOperator(stream.Peek()) {
		return "", false
	}
	return stream.ConsumeIncludingWhitespace().Value(), true
}

// consumeComparison mirrors MediaQueryParser::ConsumeComparison
// (media_query_parser.cc:284-312). `<=` and `>=` are two delimiter tokens
// with nothing between them.
func (p *MediaQueryParser) consumeComparison(stream *CSSParserTokenStream) MediaQueryOperator {
	first := stream.Peek()
	if first.GetType() != DelimiterToken || !isComparisonDelimiter(first.Delimiter()) {
		return MediaQueryOperatorNone
	}
	switch first.Delimiter() {
	case '=':
		stream.ConsumeIncludingWhitespace()
		return MediaQueryOperatorEq
	case '<':
		stream.Consume()
		if ConsumeIfDelimiter(stream, '=') {
			return MediaQueryOperatorLe
		}
		stream.ConsumeWhitespace()
		return MediaQueryOperatorLt
	default: // '>'
		stream.Consume()
		if ConsumeIfDelimiter(stream, '=') {
			return MediaQueryOperatorGe
		}
		stream.ConsumeWhitespace()
		return MediaQueryOperatorGt
	}
}

// consumeAllowedName mirrors MediaQueryParser::ConsumeAllowedName
// (media_query_parser.cc:314-329): the feature name at the head of the
// stream, ASCII-lower-cased, if featureSet allows it. ok is false where
// Blink returns the null atom.
func (p *MediaQueryParser) consumeAllowedName(stream *CSSParserTokenStream, featureSet mediaQueryParserFeatureSet) (name string, ok bool) {
	if stream.Peek().GetType() != IdentToken {
		return "", false
	}
	name = asciiToLower(stream.Peek().Value())
	if !featureSet.IsAllowed(name) {
		return "", false
	}
	stream.ConsumeIncludingWhitespace()
	return name, true
}

// consumeRangeContextFeatureName mirrors
// MediaQueryParser::ConsumeRangeContextFeatureName
// (media_query_parser.cc:331-339). Like ConsumeAllowedName, but only for
// features that may be queried with the range syntax.
func (p *MediaQueryParser) consumeRangeContextFeatureName(stream *CSSParserTokenStream, featureSet mediaQueryParserFeatureSet) (name string, ok bool) {
	name, ok = p.consumeAllowedName(stream, featureSet)
	if ok && featureSet.IsRangeTypeFeature(name) {
		return name, true
	}
	return "", false
}

// consumeFeature mirrors MediaQueryParser::ConsumeFeature
// (media_query_parser.cc:397-564). It returns nil when the block's content
// is no media feature.
func (p *MediaQueryParser) consumeFeature(stream *CSSParserTokenStream, featureSet mediaQueryParserFeatureSet) ConditionalExpNode {
	// There are several possible grammars for media queries, and we don't
	// know where <mf-name> appears. Thus, our only strategy is to just try
	// them one by one and restart if we got it wrong.
	start := stream.Save()

	{
		featureName, ok := p.consumeAllowedName(stream, featureSet)

		// <mf-boolean> = <mf-name>
		if ok && stream.AtEnd() && featureSet.IsAllowedWithoutValue(featureName) {
			return &MediaQueryFeatureExpNode{exp: newMediaQueryExp(featureName, MediaQueryExpBounds{})}
		}

		// <mf-plain> = <mf-name> : <mf-value>
		if ok && stream.Peek().GetType() == ColonToken && featureSet.IsAllowedWithValue(featureName) {
			stream.ConsumeIncludingWhitespace()

			// NOTE: We do not check for stream.AtEnd() here, as an empty
			// mf-value is legal.
			exp := newMediaQueryExpFromStream(featureName, stream)
			if exp.IsValid() && stream.AtEnd() {
				return &MediaQueryFeatureExpNode{exp: exp}
			}
		}

		stream.Restore(start)
	}

	// Otherwise <mf-range>:
	//
	// <mf-range> = <mf-name> <mf-comparison> <mf-value>
	//            | <mf-value> <mf-comparison> <mf-name>
	//            | <mf-value> <mf-lt> <mf-name> <mf-lt> <mf-value>
	//            | <mf-value> <mf-gt> <mf-name> <mf-gt> <mf-value>

	{
		// Try: <mf-name> <mf-comparison> <mf-value> (e.g., "width <= 10px")
		featureName, ok := p.consumeRangeContextFeatureName(stream, featureSet)
		if ok && !stream.AtEnd() {
			op := p.consumeComparison(stream)
			if op != MediaQueryOperatorNone {
				value, hasValue := consumeMediaQueryExpValue(featureName, stream)
				if hasValue && stream.AtEnd() {
					right := MediaQueryExpComparison{value: value, op: op}
					return &MediaQueryFeatureExpNode{exp: newMediaQueryExp(featureName, MediaQueryExpBounds{right: right})}
				}
			}
		}
		stream.Restore(start)
	}

	// It must be one of these three:
	//
	// <mf-value> <mf-comparison> <mf-name>  (e.g., "10px = width")
	// <mf-value> <mf-lt> <mf-name> <mf-lt> <mf-value>
	// <mf-value> <mf-gt> <mf-name> <mf-gt> <mf-value>
	//
	// We don't know how to parse <mf-value> yet, so we need to skip it and
	// parse <mf-name> first, then return to (the first) <mf-value>
	// afterwards.
	//
	// Local variables names from here on are chosen with the expectation
	// that we are heading towards the most complicated form of <mf-range>
	// (the latter in the list), which corresponds to the local variables:
	//
	//  <value1> <op1> <feature_name> <op2> <value2>
	skipUntilComparisonOrColon(stream)
	if stream.AtEnd() {
		return nil
	}
	offsetAfterValue1 := stream.LookAheadOffset()

	op1 := p.consumeComparison(stream)
	if op1 == MediaQueryOperatorNone {
		return nil
	}

	featureName, ok := p.consumeRangeContextFeatureName(stream, featureSet)
	if !ok {
		return nil
	}

	stream.ConsumeWhitespace()
	afterFeatureName := stream.Save()

	stream.Restore(start)
	value1, ok := consumeMediaQueryExpValue(featureName, stream)
	if !ok {
		return nil
	}

	if stream.LookAheadOffset() != offsetAfterValue1 {
		// There was junk between <value1> and <op1>.
		return nil
	}

	// Skip over the comparison and name again.
	stream.Restore(afterFeatureName)

	if stream.AtEnd() {
		// Must be: <mf-value> <mf-comparison> <mf-name>
		left := MediaQueryExpComparison{value: value1, op: op1}
		return &MediaQueryFeatureExpNode{exp: newMediaQueryExp(featureName, MediaQueryExpBounds{left: left})}
	}

	// Parse the last <mf-value>.
	op2 := p.consumeComparison(stream)
	if op2 == MediaQueryOperatorNone {
		return nil
	}

	// Mixing [lt, le] and [gt, ge] is not allowed by the grammar.
	bothLtLe := isLtLe(op1) && isLtLe(op2)
	bothGtGe := isGtGe(op1) && isGtGe(op2)
	if !(bothLtLe || bothGtGe) {
		return nil
	}

	value2, ok := consumeMediaQueryExpValue(featureName, stream)
	if !ok {
		return nil
	}

	return &MediaQueryFeatureExpNode{exp: newMediaQueryExp(featureName, MediaQueryExpBounds{
		left:  MediaQueryExpComparison{value: value1, op: op1},
		right: MediaQueryExpComparison{value: value2, op: op2},
	})}
}

// ConsumeLeaf mirrors MediaQueryParser::ConsumeLeaf
// (media_query_parser.cc:566-577): ( <media-feature> ).
func (p *MediaQueryParser) ConsumeLeaf(stream *CSSParserTokenStream) ConditionalExpNode {
	stream.ConsumeWhitespace()
	if feature := p.consumeFeature(stream, MediaQueryFeatureSet{}); feature != nil {
		stream.ConsumeWhitespace()
		return feature
	}
	return nil
}

// ConsumeFunction mirrors MediaQueryParser::ConsumeFunction
// (media_query_parser.cc:579-582): media queries have no functions.
func (p *MediaQueryParser) ConsumeFunction(*CSSParserTokenStream) ConditionalExpNode {
	return nil
}

// consumeQuery mirrors MediaQueryParser::ConsumeQuery
// (media_query_parser.cc:600-628). It returns nil for an invalid query.
func (p *MediaQueryParser) consumeQuery(stream *CSSParserTokenStream) *MediaQuery {
	savepoint := stream.Save()

	// First try to parse following grammar:
	//
	// [ not | only ]? <media-type> [ and <media-condition-without-or> ]?
	restrictor := p.consumeRestrictor(stream)
	if mediaType, ok := p.consumeType(stream); ok {
		if !ConsumeIfIdent(stream, "and") {
			return NewMediaQuery(restrictor, mediaType, nil)
		}
		if node := p.ConsumeCondition(stream, ParseModeWithoutOr); node != nil {
			return NewMediaQuery(restrictor, mediaType, node)
		}
		return nil
	}
	stream.Restore(savepoint)

	// Otherwise, <media-condition>
	if node := p.ConsumeCondition(stream, ParseModeNormal); node != nil {
		return NewMediaQuery(RestrictorNone, mediaTypeAll, node)
	}
	return nil
}

// parseImpl mirrors MediaQueryParser::ParseImpl
// (media_query_parser.cc:630-655) for kMediaQuerySetParser.
func (p *MediaQueryParser) parseImpl(stream *CSSParserTokenStream) *MediaQuerySet {
	stream.ConsumeWhitespace()

	// Note that we currently expect an empty input to evaluate to an empty
	// MediaQuerySet, rather than "not all".
	if stream.AtEnd() {
		return &MediaQuerySet{}
	}

	var queries []*MediaQuery
	for {
		query := p.consumeQuery(stream)
		ok := query != nil && (stream.AtEnd() || stream.Peek().GetType() == CommaToken)
		if !ok {
			query = mediaQueryCreateNotAll()
		}
		queries = append(queries, query)
		if stream.AtEnd() || !consumeUntilCommaInclusive(stream) {
			break
		}
	}
	return &MediaQuerySet{queries: queries}
}
