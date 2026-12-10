package css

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
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The flag-gated at-rules of
// kFlaggedAtRuleEntries (:84-101: apply, contents, custom-media, function,
// mixin, navigation, result, route) are all off, so they have no entry.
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

// CssAtRuleID is the id of the at-rule named name (without its `@`).
func CssAtRuleID(name string) CSSAtRuleID {
	return CSSAtRuleInvalid
}

// consumeAtKeyword reads the at-keyword token that text starts with (after
// any leading whitespace), returning the at-rule's id and the text after
// the token.
func consumeAtKeyword(text string) (CSSAtRuleID, string) {
	return CSSAtRuleInvalid, text
}
