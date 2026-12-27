package css

import (
	"slices"
	"strings"
)

// lineStyleKeywords are the <line-style> keywords: the range kNone..kDouble
// of IsBorderStyleValue (core/css/parser/css_parser_fast_paths.cc:1124-1126 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var lineStyleKeywords = []string{
	string(BorderStyleNone), string(BorderStyleHidden), string(BorderStyleInset), string(BorderStyleGroove), string(BorderStyleOutset),
	string(BorderStyleRidge), string(BorderStyleDotted), string(BorderStyleDashed), string(BorderStyleSolid), string(BorderStyleDouble),
}

// outlineStyleKeywords are auto, none and kInset..kDouble, so not hidden
// (css_parser_fast_paths.cc:1277-1280 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var outlineStyleKeywords = append([]string{"auto", "none"}, lineStyleKeywords[2:]...)

// keywordPropertyValues are the keyword properties louis14 validates and
// the keywords each accepts, from CSSParserFastPaths::
// IsValidKeywordPropertyAndValue (core/css/parser/css_parser_fast_paths.cc:
// 1142 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A keyword property
// not listed here is not checked yet.
var keywordPropertyValues = map[string][]string{
	// The line-style properties, :1158-1168 and :1277 @
	// feb46ee808abee961e9321277b70b55697d3f8ad.
	"border-top-style":          lineStyleKeywords,
	"border-right-style":        lineStyleKeywords,
	"border-bottom-style":       lineStyleKeywords,
	"border-left-style":         lineStyleKeywords,
	"border-block-start-style":  lineStyleKeywords,
	"border-block-end-style":    lineStyleKeywords,
	"border-inline-start-style": lineStyleKeywords,
	"border-inline-end-style":   lineStyleKeywords,
	"column-rule-style":         lineStyleKeywords,
	"outline-style":             outlineStyleKeywords,

	"caret-shape":           {"auto", "bar", "block", "underscore"},                                                                // :1191-1194
	"direction":             {string(DirectionLTR), string(DirectionRTL)},                                                          // :1227-1228
	"font-variant-position": {string(FontVariantPositionNormal), string(FontVariantPositionSub), string(FontVariantPositionSuper)}, // :1599-1601
	"scroll-snap-stop":      {"normal", "always"},                                                                                  // :1697 @ feb46ee808abee961e9321277b70b55697d3f8ad, where `before` is behind a flag
	"text-anchor":           textAnchorKeywords[:],                                                                                 // :1406-1408
	// :1627 and :1630 @ feb46ee808abee961e9321277b70b55697d3f8ad.
	"text-autospace":    {string(TextAutospaceNormal), string(TextAutospaceNoAutospace)},
	"text-spacing-trim": {string(TextSpacingTrimNormal), string(TextSpacingTrimSpaceAll), string(TextSpacingTrimSpaceFirst), string(TextSpacingTrimTrimStart)},
	// :1641, :1643 and :1683 @ feb46ee808abee961e9321277b70b55697d3f8ad.
	"text-wrap-mode":  {string(TextWrapModeWrap), string(TextWrapModeNowrap)},
	"text-wrap-style": {string(TextWrapStyleAuto), string(TextWrapStyleBalance), string(TextWrapStylePretty), string(TextWrapStyleStable)},
	"white-space-collapse": {
		string(WhiteSpaceCollapseCollapse), string(WhiteSpaceCollapsePreserve),
		string(WhiteSpaceCollapsePreserveBreaks), string(WhiteSpaceCollapseBreakSpaces),
	},
	"unicode-bidi": { // :1439-1448
		"normal", "embed", "bidi-override", "-webkit-isolate", "-webkit-isolate-override", "-webkit-plaintext",
		"isolate", "isolate-override", "plaintext",
	},
	"vector-effect":         vectorEffectKeywords[:],              // :1449-1451
	"-webkit-text-security": {"none", "disc", "circle", "square"}, // :1638-1640 @ feb46ee808abee961e9321277b70b55697d3f8ad
	"writing-mode": { // :1676-1684
		"horizontal-tb", "vertical-rl", "vertical-lr", "sideways-rl", "sideways-lr",
		"lr-tb", "rl-tb", "tb-rl", "lr", "rl", "tb",
	},
}

// consumeKeywordPropertyValue returns the keyword value is, if it is one of
// the keywords of prop, a property in keywordPropertyValues. A keyword
// matches ASCII case-insensitively and is stored as Blink stores its
// CSSValueID: lower-case.
func consumeKeywordPropertyValue(prop, value string) (string, bool) {
	kw := asciiToLower(strings.TrimSpace(value))
	return kw, slices.Contains(keywordPropertyValues[prop], kw)
}
