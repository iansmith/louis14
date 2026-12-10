package css

import (
	"slices"
	"strings"
)

// CSSAtRuleID identifies an at-rule by name. Mirrors Blink's CSSAtRuleID
// (core/css/parser/css_at_rule_id.h:17-72 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), in its order.
type CSSAtRuleID int

const (
	CSSAtRuleInvalid CSSAtRuleID = iota
	CSSAtRuleViewTransition
	CSSAtRuleCharset
	CSSAtRuleFontFace
	CSSAtRuleFontPaletteValues
	CSSAtRuleImport
	CSSAtRuleKeyframes
	CSSAtRuleLayer
	CSSAtRuleMedia
	CSSAtRuleNamespace
	CSSAtRulePage
	CSSAtRulePositionTry
	CSSAtRuleProperty
	CSSAtRuleRoute
	CSSAtRuleNavigation
	CSSAtRuleContainer
	CSSAtRuleCounterStyle
	CSSAtRuleScope
	CSSAtRuleStartingStyle
	CSSAtRuleSupports
	CSSAtRuleWebkitKeyframes
	// Font-feature-values related at-rule ids below:
	CSSAtRuleAnnotation
	CSSAtRuleCharacterVariant
	CSSAtRuleFontFeatureValues
	CSSAtRuleOrnaments
	CSSAtRuleStylistic
	CSSAtRuleStyleset
	CSSAtRuleSwash
	// https://www.w3.org/TR/css-page-3/#syntax-page-selector
	CSSAtRuleTopLeftCorner
	CSSAtRuleTopLeft
	CSSAtRuleTopCenter
	CSSAtRuleTopRight
	CSSAtRuleTopRightCorner
	CSSAtRuleBottomLeftCorner
	CSSAtRuleBottomLeft
	CSSAtRuleBottomCenter
	CSSAtRuleBottomRight
	CSSAtRuleBottomRightCorner
	CSSAtRuleLeftTop
	CSSAtRuleLeftMiddle
	CSSAtRuleLeftBottom
	CSSAtRuleRightTop
	CSSAtRuleRightMiddle
	CSSAtRuleRightBottom
	// CSS Functions and Mixins
	CSSAtRuleFunction
	CSSAtRuleMixin
	CSSAtRuleApplyMixin
	CSSAtRuleContents
	CSSAtRuleResult
	CSSAtRuleCustomMedia
)

// atRuleEntry is one at-rule's name and id.
type atRuleEntry struct {
	name string
	id   CSSAtRuleID
}

// atRuleEntries are the at-rules, sorted by name for binary search. Mirrors
// kAtRuleEntries (css_at_rule_id.cc:29-71 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with the entries of
// kFlaggedAtRuleEntries (:84-101) whose flag is stable at that SHA
// (platform/runtime_enabled_features.json5): function (CSSFunctions).
// The others have no entry: custom-media (CSSCustomMedia: test), apply,
// contents, mixin, result (CSSMixins: experimental), navigation and route
// (RouteMatching: experimental). louis14 does not parse @function yet, so
// the rule is dropped as an unknown at-rule is.
var atRuleEntries = []atRuleEntry{
	{"-webkit-keyframes", CSSAtRuleWebkitKeyframes},
	{"annotation", CSSAtRuleAnnotation},
	{"bottom-center", CSSAtRuleBottomCenter},
	{"bottom-left", CSSAtRuleBottomLeft},
	{"bottom-left-corner", CSSAtRuleBottomLeftCorner},
	{"bottom-right", CSSAtRuleBottomRight},
	{"bottom-right-corner", CSSAtRuleBottomRightCorner},
	{"character-variant", CSSAtRuleCharacterVariant},
	{"charset", CSSAtRuleCharset},
	{"container", CSSAtRuleContainer},
	{"counter-style", CSSAtRuleCounterStyle},
	{"font-face", CSSAtRuleFontFace},
	{"font-feature-values", CSSAtRuleFontFeatureValues},
	{"font-palette-values", CSSAtRuleFontPaletteValues},
	{"function", CSSAtRuleFunction},
	{"import", CSSAtRuleImport},
	{"keyframes", CSSAtRuleKeyframes},
	{"layer", CSSAtRuleLayer},
	{"left-bottom", CSSAtRuleLeftBottom},
	{"left-middle", CSSAtRuleLeftMiddle},
	{"left-top", CSSAtRuleLeftTop},
	{"media", CSSAtRuleMedia},
	{"namespace", CSSAtRuleNamespace},
	{"ornaments", CSSAtRuleOrnaments},
	{"page", CSSAtRulePage},
	{"position-try", CSSAtRulePositionTry},
	{"property", CSSAtRuleProperty},
	{"right-bottom", CSSAtRuleRightBottom},
	{"right-middle", CSSAtRuleRightMiddle},
	{"right-top", CSSAtRuleRightTop},
	{"scope", CSSAtRuleScope},
	{"starting-style", CSSAtRuleStartingStyle},
	{"styleset", CSSAtRuleStyleset},
	{"stylistic", CSSAtRuleStylistic},
	{"supports", CSSAtRuleSupports},
	{"swash", CSSAtRuleSwash},
	{"top-center", CSSAtRuleTopCenter},
	{"top-left", CSSAtRuleTopLeft},
	{"top-left-corner", CSSAtRuleTopLeftCorner},
	{"top-right", CSSAtRuleTopRight},
	{"top-right-corner", CSSAtRuleTopRightCorner},
	{"view-transition", CSSAtRuleViewTransition},
}

// CssAtRuleID is the id of the at-rule named name (without its `@`): the
// name is matched whole, ASCII case-insensitively. Mirrors CssAtRuleID
// (css_at_rule_id.cc:118-138 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func CssAtRuleID(name string) CSSAtRuleID {
	// Every entry is lower-case ASCII, so comparing it with the lowered name
	// is CodeUnitCompareIgnoringAsciiCase.
	name = asciiToLower(name)
	i, found := slices.BinarySearchFunc(atRuleEntries, name, func(entry atRuleEntry, target string) int {
		return strings.Compare(entry.name, target)
	})
	if !found {
		return CSSAtRuleInvalid
	}
	return atRuleEntries[i].id
}

// consumeAtKeyword reads the at-keyword token that text starts with (after
// any leading whitespace), returning the at-rule's id and the text after
// the token: the prelude and block. Text that starts with no at-keyword is
// returned whole with CSSAtRuleInvalid. The token is the tokenizer's, so an
// escape in the name counts (`@\6d edia` is @media). This is the lookup
// CSSParserImpl::ConsumeAtRule makes on the at-keyword token's value
// (css_parser_impl.cc:814-817 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func consumeAtKeyword(text string) (CSSAtRuleID, string) {
	start := 0
	for start < len(text) && isCSSWhitespace(text[start]) {
		start++
	}
	if start == len(text) || text[start] != '@' {
		return CSSAtRuleInvalid, text
	}
	tokenizer := CSSTokenizer{input: text[start:]}
	token := tokenizer.TokenizeSingle()
	if token.GetType() != AtKeywordToken {
		return CSSAtRuleInvalid, text
	}
	return CssAtRuleID(token.Value()), text[start+tokenizer.Offset():]
}

// atRuleID is the id of the at-rule that text starts with.
func atRuleID(text string) CSSAtRuleID {
	id, _ := consumeAtKeyword(text)
	return id
}
