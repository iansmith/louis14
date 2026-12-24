package css

import (
	"maps"
	"math"
	"slices"
	"strings"

	"louis14/pkg/html"
)

// maxVariableBytes is the most text a substitution may give; a longer one is
// invalid at computed-value time (CSSVariableData::kMaxVariableBytes,
// core/css/css_variable_data.h:158 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const maxVariableBytes = 2097152

// guaranteedInvalid is the guaranteed-invalid value of a custom property, for
// which var() takes its fallback (CSS Variables 1 §2.2). A custom property
// that is valid and empty holds emptyVariable instead, as parseDeclarations
// gives it for `--x:;`.
const (
	guaranteedInvalid = ""
	emptyVariable     = " "
)

// userAgentVariables are the env() variables set for a page with no safe
// area, title bar overlay or virtual keyboard
// (SetDefaultEnvironmentVariables,
// core/css/style_environment_variables.cc:21-52 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The titlebar-area ones are only
// set when there is an overlay (:100-107).
var userAgentVariables = map[string]string{
	"safe-area-inset-top":        "0px",
	"safe-area-inset-left":       "0px",
	"safe-area-inset-bottom":     "0px",
	"safe-area-inset-right":      "0px",
	"safe-area-max-inset-top":    "0px",
	"safe-area-max-inset-left":   "0px",
	"safe-area-max-inset-bottom": "0px",
	"safe-area-max-inset-right":  "0px",
	"keyboard-inset-top":         "0px",
	"keyboard-inset-left":        "0px",
	"keyboard-inset-bottom":      "0px",
	"keyboard-inset-right":       "0px",
	"keyboard-inset-width":       "0px",
	"keyboard-inset-height":      "0px",
	"preferred-text-scale":       "1",
}

// isCustomProperty reports whether property is a custom one.
func isCustomProperty(property string) bool { return strings.HasPrefix(property, "--") }

// substitutionFunctions is what a declared value has that decides whether it
// is parsed at once, once its references are substituted, or never.
type substitutionFunctions struct {
	// varOrEnv and attr are whether it holds a var() or env(), and an attr().
	varOrEnv, attr bool
	// badURL is whether it holds a bad-url token, as url(var(--x)) is, which
	// makes any declaration invalid.
	badURL bool
}

// scanSubstitutionFunctions returns what value holds. A var( in a string or a
// quoted url() is text. badURL is reported only for a value with the text of
// such a function. Mirrors CSSVariableParser::ConsumeUnparsedDeclaration's
// must_contain_variable_reference (core/css/parser/css_variable_parser.cc
// :686-736 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func scanSubstitutionFunctions(value string) (found substitutionFunctions) {
	if !mayHoldVarOrEnv(value) && !containsFoldASCII(value, "attr(") {
		return found
	}
	for tokenizer := NewCSSTokenizer(value); ; {
		token := tokenizer.TokenizeSingle()
		switch token.GetType() {
		case FunctionToken:
			switch asciiToLower(token.Value()) {
			case "var", "env":
				found.varOrEnv = true
			case "attr":
				found.attr = true
			}
		case BadUrlToken:
			found.badURL = true
		}
		if token.IsEOF() {
			return found
		}
	}
}

// containsSubstitutionFunction reports whether value holds a var(), env() or
// attr(), and so is parsed once they are substituted. A longhand's pending
// substitution always does.
func containsSubstitutionFunction(value string) bool {
	if strings.IndexByte(value, '(') < 0 {
		return false
	}
	if strings.HasPrefix(value, pendingSubstitutionPrefix) {
		return true
	}
	if !mayHoldVarOrEnv(value) && !containsFoldASCII(value, "attr(") {
		return false
	}
	for tokenizer := NewCSSTokenizer(value); ; {
		token := tokenizer.TokenizeSingle()
		if token.IsEOF() {
			return false
		}
		if token.GetType() == FunctionToken {
			switch asciiToLower(token.Value()) {
			case "var", "env", "attr":
				return true
			}
		}
	}
}

// isLiteralValue reports whether value is no CSS-wide keyword and has nothing
// to substitute.
func isLiteralValue(value string) bool {
	_, wide := cssWideKeyword(value)
	return !wide && !containsSubstitutionFunction(value)
}

// mayHoldVarOrEnv reports whether value has the text of a var() or env(): a
// cheap test before scanSubstitutionFunctions.
func mayHoldVarOrEnv(value string) bool {
	return containsFoldASCII(value, "var(") || containsFoldASCII(value, "env(")
}

// inheritCustomProperties gives style each custom property of parent that it
// does not have itself.
func inheritCustomProperties(style, parent *Style) {
	if parent == nil {
		return
	}
	if len(parent.Properties) > 2*len(style.Properties) {
		// Most of parent's are custom ones then: make room for them at once.
		properties := make(map[string]string, len(parent.Properties)+len(style.Properties))
		maps.Copy(properties, style.Properties)
		style.Properties = properties
	}
	for name, value := range parent.Properties {
		if !isCustomProperty(name) {
			continue
		}
		if _, own := style.Properties[name]; !own {
			style.Properties[name] = value
			if parent.animationTainted[name] {
				style.setAnimationTainted(name, true)
			}
		}
	}
}

// setAnimationTainted records whether the value of the custom property name is
// animation-tainted (Style.animationTainted). For a style being cascaded.
func (s *Style) setAnimationTainted(name string, tainted bool) {
	if !tainted {
		delete(s.animationTainted, name)
		return
	}
	if s.animationTainted == nil {
		s.animationTainted = make(map[string]bool)
	}
	s.animationTainted[name] = true
}

// styleCascade resolves the custom properties of one element and what
// refers to them. A custom property is computed on the element that declares
// it, its var() read there, and its descendants inherit the result. Mirrors
// StyleCascade (core/css/resolver/style_cascade.cc) for the winning
// declarations, which louis14 has already picked by applying them in cascade
// order.
type styleCascade struct {
	// style is the element's; it has the writing-mode and direction that map
	// logical longhands (resolveDirectionAwareProperty).
	style *Style
	// declared is the cascaded value of each custom property the element
	// declares.
	declared map[string]string
	// parent holds the computed custom properties the element inherits; nil
	// for none.
	parent *Style
	// revert holds what the `revert` and `revert-layer` that a substitution
	// gives go back to, and the node attr() reads.
	revert *revertLayerResolver
	// interpolate returns the value an animation gives a custom property, ok
	// false when none does; nil while no animation is applied.
	interpolate func(name string) (value string, ok bool)
	// transitions is the values that running transitions give custom
	// properties, nil while none is applied.
	transitions map[string]string

	resolver cascadeResolver
	// property is the one a value is being resolved of
	// (CascadeResolver::CurrentProperty).
	property string
	// tainted is whether an animation-tainted value was substituted in the
	// custom property being computed (TokenSequence::is_animation_tainted_).
	tainted bool
	// applied is the custom properties computed so far
	// (CascadePriority::IsAlreadyApplied).
	applied map[string]customPropertyValue
	// shorthands caches the longhands of each pending substitution
	// (CascadeResolver::shorthand_cache_, which keeps the last one only;
	// core/css/resolver/cascade_resolver.h:193-203 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	shorthands map[string]substitutedShorthand
}

// substitutedShorthand is what a pending substitution gives: a CSS-wide
// keyword for every longhand, or the value of each under its storage key. It
// is zero for one that is invalid at computed-value time.
type substitutedShorthand struct {
	keyword   string
	longhands map[string]string
}

// customPropertyValue is the computed value of a custom property; set is
// false when it is neither declared nor inherited, and inherited true when
// the element takes what its parent has. tainted is Style.animationTainted.
type customPropertyValue struct {
	value                   string
	set, inherited, tainted bool
}

// newStyleCascade returns the cascade of an element whose cascaded custom
// properties are in style and that inherits from parent. revert is nil when
// the declarations below style's are not known.
func newStyleCascade(style, parent *Style, revert *revertLayerResolver) *styleCascade {
	c := &styleCascade{style: style, parent: parent, revert: revert}
	if revert == nil {
		c.revert = &revertLayerResolver{cascade: c}
	}
	for property, value := range style.Properties {
		if isCustomProperty(property) {
			if c.declared == nil {
				c.declared = make(map[string]string)
			}
			c.declared[property] = value
		}
	}
	return c
}

// setInterpolations has the custom properties computed again, with the values
// interpolate gives those that are animated
// (StyleCascade::AddInterpolations, core/css/resolver/style_cascade.cc:290 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *styleCascade) setInterpolations(interpolate func(name string) (string, bool)) {
	c.interpolate, c.applied, c.shorthands = interpolate, nil, nil
}

// setTransitions is setInterpolations for the values running transitions have
// now.
func (c *styleCascade) setTransitions(values map[string]string) {
	c.transitions, c.applied, c.shorthands = values, nil, nil
}

// applyCustomProperties leaves in style the computed value of each custom
// property the element declares or transitions: what its descendants inherit.
// Which of the attr() and var() in a cycle through an attribute are invalid
// depends on the order, in Blink that of a hash map.
func (c *styleCascade) applyCustomProperties(style *Style) {
	names := make([]string, 0, len(c.declared))
	for name := range c.transitions {
		if _, declared := c.declared[name]; !declared {
			names = append(names, name)
		}
	}
	for name, value := range c.declared {
		if c.interpolate == nil && c.transitions == nil && isLiteralValue(value) {
			// A value on its own computes to itself.
			style.setExplicitInheritance(name, false)
			style.Properties[name] = value
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		computed := c.lookupAndApply(name)
		style.setExplicitInheritance(name, computed.inherited)
		style.setAnimationTainted(name, computed.tainted)
		if computed.set {
			style.Properties[name] = computed.value
		} else {
			delete(style.Properties, name)
		}
	}
}

// lookupAndApply computes the custom property name, unless that is done
// already, and returns its value. Mirrors StyleCascade::LookupAndApply and
// LookupAndApplyInterpolation (core/css/resolver/style_cascade.cc:940-1024 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :974-1058 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) lookupAndApply(name string) customPropertyValue {
	if computed, done := c.applied[name]; done {
		return computed
	}
	property, tainted := c.property, c.tainted
	c.property, c.tainted = name, false
	computed := c.resolveCustomProperty(name)
	computed.tainted = computed.tainted || c.tainted
	c.property, c.tainted = property, tainted
	if c.applied == nil {
		c.applied = make(map[string]customPropertyValue, len(c.declared))
	}
	c.applied[name] = computed
	return computed
}

// inherited is the value of name on the parent, already computed there
// (StyleCascade::GetInheritedVariableData, core/css/resolver/
// style_cascade.cc:2556 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2606 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) inherited(name string) customPropertyValue {
	if c.parent == nil {
		return customPropertyValue{inherited: true}
	}
	value, set := c.parent.Properties[name]
	return customPropertyValue{value: value, set: set, inherited: true, tainted: c.parent.animationTainted[name]}
}

// resolveCustomProperty computes the custom property name. It is
// guaranteed-invalid when a reference in its value fails or it is part of a
// cycle; a value that is one CSS-wide keyword, once substituted, is that
// keyword as if declared. Mirrors StyleCascade::ResolveCustomProperty
// (core/css/resolver/style_cascade.cc:1349-1404 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1392-1447 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and Resolve and ResolveRevert /
// ResolveRevertLayer for the keywords (:1174, :1524-1574 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1208, :1567-1630 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) resolveCustomProperty(name string) customPropertyValue {
	value, set := c.declared[name]
	declaration := c.revert.deferred[name].find(value)
	animated := false
	if transitioned, ok := c.transitions[name]; ok {
		value, set, declaration, animated = transitioned, true, nil, true
	}
	// A property that is being animated does not transition.
	if c.interpolate != nil {
		if interpolated, ok := c.interpolate(name); ok {
			value, set, declaration, animated = interpolated, true, nil, true
		}
	}
	c.tainted = animated
	for set {
		computed, ok := c.resolveAcyclic(name, value)
		if !ok && animated {
			break // a `revert` keyframe to an invalid value, as in resolve
		}
		if !ok {
			return customPropertyValue{value: guaranteedInvalid, set: true}
		}
		keyword, wide := cssWideKeyword(computed)
		if !wide {
			return customPropertyValue{value: computed, set: true}
		}
		switch keyword {
		case "initial":
			return customPropertyValue{value: guaranteedInvalid, set: true}
		case "revert":
			value, set = c.revert.origin[name]
			declaration = nil
		case "revert-layer":
			value, set, declaration = c.revert.belowLayer(name, declaration)
		default:
			set = false
		}
	}
	// A custom property inherits, so `unset` is `inherit`, and so is a
	// `revert` or `revert-layer` with no declaration to go back to.
	return c.inherited(name)
}

// resolveAcyclic is resolveVariableData for a value of the custom property
// name; ok is false too when the value makes name part of a cycle.
func (c *styleCascade) resolveAcyclic(name, value string) (resolved string, ok bool) {
	c.resolver.lock(cycleNode{name: name})
	defer c.resolver.unlock()

	resolved, ok = c.resolveVariableData(value)
	return resolved, ok && !c.resolver.inCycle()
}

// resolve returns the value the declared one gives property, a longhand under
// its storage key or a keyframe's custom property, once its references are
// substituted: a CSS-wide keyword (`unset` when it is invalid at
// computed-value time), which is property's as if declared, or a value that
// has been parsed as a declared one. Mirrors StyleCascade::Resolve for a
// value with references
// (core/css/resolver/style_cascade.cc:349-417 and :1310-1347 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :375-443 and :1353-1390 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) resolve(property, value string) string {
	c.property = property
	if shorthand, declared, pending := parsePendingSubstitution(value); pending {
		return c.resolvePendingSubstitution(property, value, shorthand, declared)
	}
	if !containsSubstitutionFunction(value) {
		return value
	}
	if isCustomProperty(property) {
		// A keyframe in a cycle is unset, and leaves the others as they are
		// (CSSInterpolationType::MaybeConvertCustomPropertyDeclaration,
		// core/animation/css_interpolation_type.cc:328-337 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if resolved, ok := c.resolveAcyclic(property, value); ok {
			return resolved
		}
		return "unset"
	}
	return c.resolveVariableReference(property, value)
}

// resolveVariableReference is resolve for a longhand's own value. attr() is
// copied in `content`, where ParseContentValues reads it. Mirrors
// StyleCascade::ResolveVariableReference (core/css/resolver/
// style_cascade.cc:1406-1442 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :1449-1485 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) resolveVariableReference(property, value string) string {
	resolved, ok := c.substituteForParser(value, property == "content")
	if !ok {
		return "unset"
	}
	if containsSubstitutionFunction(resolved) {
		return resolved // an attr() left for a later reader
	}
	if keyword, wide := cssWideKeyword(resolved); wide {
		return keyword
	}
	if parsed, ok := parseSubstitutedValue(longhandOfStorageKey(property), resolved)[property]; ok {
		return parsed
	}
	return "unset"
}

// resolvePendingSubstitution is resolve for a longhand whose shorthand was
// declared with value; pending is the two as the longhand holds them. A value
// that is invalid at computed-value time leaves every longhand unset, and a
// longhand that a valid one omits is initial.
// Mirrors StyleCascade::ResolvePendingSubstitution
// (core/css/resolver/style_cascade.cc:1444-1522 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1487-1565 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) resolvePendingSubstitution(property, pending, shorthand, value string) string {
	substituted, done := c.shorthands[pending]
	if !done {
		// An attr() is left when there is no element to read it from.
		if resolved, ok := c.substituteForParser(value, false); ok && !containsSubstitutionFunction(resolved) {
			if keyword, wide := cssWideKeyword(resolved); wide {
				substituted.keyword = keyword
			} else {
				substituted.longhands = parseSubstitutedValue(shorthand, resolved)
			}
		}
		if c.shorthands == nil {
			c.shorthands = make(map[string]substitutedShorthand)
		}
		c.shorthands[pending] = substituted
	}
	if substituted.keyword != "" {
		return substituted.keyword
	}
	if substituted.longhands == nil {
		return "unset"
	}
	if parsed, ok := substituted.longhands[property]; ok {
		return parsed
	}
	// The longhands of a logical shorthand are logical, and a keyframe's
	// property is physical (setLogicalPropertyResolutionContext).
	if parsed, ok := substituted.longhands[c.directionAwareCounterpart(property)]; ok {
		return parsed
	}
	return "initial"
}

// resolveDirectionAwareProperty returns the physical longhand that a logical
// one is for the element's computed writing-mode and direction, which may
// still be inherited or a keyword in style.
func (c *styleCascade) resolveDirectionAwareProperty(logical string) string {
	return physicalLonghandFor(logical, c.flowDirection("writing-mode"), c.flowDirection("direction") == "rtl")
}

// setsFlowDirection reports whether property is one of those
// resolveDirectionAwareProperty reads.
func setsFlowDirection(property string) bool {
	return property == "writing-mode" || property == "direction"
}

// flowDirection is the computed value of property, writing-mode or direction,
// "" for the initial one.
func (c *styleCascade) flowDirection(property string) string {
	value, set := c.style.Get(property)
	switch keyword, _ := cssWideKeyword(value); keyword {
	case "":
	case "initial":
		return ""
	case "revert":
		value, set = c.revert.originValue(property)
	default:
		set = false
	}
	if !set && c.parent != nil {
		value, _ = c.parent.Get(property)
	}
	return value
}

// directionAwareCounterpart returns the storage key of the longhand that is
// the same property as key's for the element's writing-mode and direction:
// the physical one of a logical longhand, or the logical one of a physical
// longhand. It is "" for a property that has none.
func (c *styleCascade) directionAwareCounterpart(key string) string {
	if logical := logicalLonghandStorageKeys[key]; logical != "" {
		return c.resolveDirectionAwareProperty(logical)
	}
	if directionAwareTargets[key] {
		writingMode, rtl := c.flowDirection("writing-mode"), c.flowDirection("direction") == "rtl"
		for counterpart, logical := range logicalLonghandStorageKeys {
			if physicalLonghandFor(logical, writingMode, rtl) == key {
				return counterpart
			}
		}
	}
	return ""
}

// parseSubstitutedValue parses the text a substitution gave property, a
// longhand or a shorthand (substituteForParser), as a declared value with the
// same checks (parseDeclarations), and returns the value of each longhand
// under its storage key. It returns nil for an invalid one: one that is not a
// single value (it holds a `;` or a priority), declares nothing, or sets a
// longhand the checks drop, an invalid colour in border for example. (From a
// literal declaration parseDeclarations drops only that longhand: LOU-841.)
func parseSubstitutedValue(property, value string) map[string]string {
	if _, important, ok := SplitPriority(value); !ok || important || len(SplitDeclarations(value)) != 1 {
		return nil
	}
	// The keywords on their own are the callers'; among other components
	// they are not a value of any property.
	if slices.ContainsFunc(splitShorthandParts(value), func(part string) bool { _, wide := cssWideKeyword(part); return wide }) {
		return nil
	}
	parsed := parseDeclarations(property + ": " + value)
	if len(parsed.Order) == 0 {
		return nil
	}
	for longhand, declared := range parsed.Declarations {
		if !isValidLonghandValue(longhand, declared) {
			return nil
		}
	}
	if !slices.ContainsFunc(pendingSubstitutionKeys(property), func(key string) bool { _, kept := parsed.Declarations[key]; return !kept }) {
		return parsed.Declarations // a longhand, or one with none dropped
	}
	expanded := NewStyle()
	expandShorthand(expanded, property, value)
	if len(expanded.Properties) == 0 {
		return nil // `all` with anything but a CSS-wide keyword
	}
	for longhand := range expanded.Properties {
		if _, kept := parsed.Declarations[longhand]; !kept {
			return nil
		}
	}
	copyBorderRadiusToCorners(parsed.Declarations)
	return parsed.Declarations
}

// longhandGrammar is what a longhand takes: one of keywords (any keyword, when
// they are nil), or what consume reads.
type longhandGrammar struct {
	keywords []string
	consume  func(*CSSParserTokenStream) bool
}

// isValidLonghandValue reports whether value is one that property, a
// storage key, takes. parseDeclarations keeps some that are not, which a
// literal declaration then loses where the value is used; a substituted one
// has to be invalid here, for the whole shorthand or keyframe it is in. True
// for a property that is no colour and that neither longhandGrammars nor
// supportsOnlyValueCheck has, and for a function that is neither a math function nor a colour.
func isValidLonghandValue(property, value string) bool {
	property = longhandOfStorageKey(property)
	grammar, ok := longhandGrammars[property]
	if !ok {
		if physical := physicalLonghandFor(property, "", false); physical != "" {
			property = physical
			grammar, ok = longhandGrammars[property]
		}
	}
	if !ok {
		if isColorProperty(property) {
			return isValidColorValue(value)
		}
		// expandOutlineShorthand gives `auto` when there is no colour.
		return property == "outline-color" && value == "auto" || supportsOnlyValueCheck(property, value)
	}
	if slices.Contains(grammar.keywords, value) {
		return true
	}
	if containsFoldASCII(value, "sibling-") {
		value = replaceTreeCountingFunctions(value, 1, 1)
	}
	stream := NewCSSParserTokenStream(value)
	stream.ConsumeWhitespace()
	switch token := stream.Peek(); token.GetType() {
	case IdentToken:
		keyword := asciiToLower(strings.Trim(value, cssWhitespace))
		if grammar.keywords == nil {
			return !strings.ContainsAny(keyword, cssWhitespace)
		}
		return slices.Contains(grammar.keywords, keyword)
	case FunctionToken:
		if name := asciiToLower(token.Value()); !isSupportedMathFunction(name) {
			return !isColorFunctionHead(name)
		}
	}
	return grammar.consume != nil && grammar.consume(stream) && stream.Peek().IsEOF()
}

// longhandGrammars has the grammar of a longhand's
// Longhand::ParseSingleValue (core/css/properties/longhands/
// longhands_custom.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the
// physical one for a flow-relative pair. The properties of
// longhandValueParsers have theirs there.
var longhandGrammars = func() map[string]longhandGrammar {
	length := func(valueRange CSSPrimitiveValueRange) func(*CSSParserTokenStream) bool {
		return func(stream *CSSParserTokenStream) bool {
			return ConsumeLength(stream, valueRange) != nil || consumeUnportedMath(stream)
		}
	}
	lengthOrPercent := func(valueRange CSSPrimitiveValueRange) func(*CSSParserTokenStream) bool {
		return func(stream *CSSParserTokenStream) bool {
			return ConsumeLengthOrPercent(stream, valueRange) != nil || consumeUnportedMath(stream)
		}
	}
	number := func(stream *CSSParserTokenStream) bool {
		return ConsumeNumber(stream, ValueRangeNonNegative) != nil || consumeUnportedMath(stream)
	}
	integer := func(stream *CSSParserTokenStream) bool {
		return ConsumeInteger(stream, -math.MaxFloat64) != nil || consumeUnportedMath(stream)
	}
	radii := func(stream *CSSParserTokenStream) bool {
		radius := lengthOrPercent(ValueRangeNonNegative)
		return radius(stream) && (stream.Peek().IsEOF() || radius(stream))
	}
	keywords := func(names string) []string { return strings.Fields(names) }

	grammars := make(map[string]longhandGrammar)
	for _, group := range []struct {
		properties string
		grammar    longhandGrammar
	}{
		{"margin-top margin-right margin-bottom margin-left top right bottom left",
			longhandGrammar{keywords("auto"), lengthOrPercent(ValueRangeAll)}},
		{"vertical-align", longhandGrammar{nil, lengthOrPercent(ValueRangeAll)}},
		{"text-underline-offset", longhandGrammar{keywords("auto"), lengthOrPercent(ValueRangeAll)}},
		{"text-decoration-thickness", longhandGrammar{keywords("auto from-font"), lengthOrPercent(ValueRangeAll)}},
		{"padding-top padding-right padding-bottom padding-left",
			longhandGrammar{keywords(""), lengthOrPercent(ValueRangeNonNegative)}},
		{"width height min-width min-height max-width max-height",
			longhandGrammar{nil, lengthOrPercent(ValueRangeNonNegative)}},
		{"font-size", longhandGrammar{
			keywords("xx-small x-small small medium large x-large xx-large xxx-large smaller larger -webkit-xxx-large math"),
			lengthOrPercent(ValueRangeNonNegative)}},
		{"flex-basis",
			longhandGrammar{keywords("auto content min-content max-content fit-content stretch"), lengthOrPercent(ValueRangeNonNegative)}},
		{"row-gap column-gap",
			longhandGrammar{keywords("normal"), lengthOrPercent(ValueRangeNonNegative)}},
		{"border-top-width border-right-width border-bottom-width border-left-width outline-width",
			longhandGrammar{keywords("thin medium thick"), length(ValueRangeNonNegative)}},
		{"line-height", longhandGrammar{keywords("normal"), func(stream *CSSParserTokenStream) bool {
			return ConsumeNumber(stream, ValueRangeNonNegative) != nil || lengthOrPercent(ValueRangeNonNegative)(stream)
		}}},
		{"column-width", longhandGrammar{keywords("auto"), length(ValueRangeNonNegative)}},
		{"outline-offset", longhandGrammar{keywords(""), length(ValueRangeAll)}},
		{"flex-grow flex-shrink", longhandGrammar{keywords(""), number}},
		{"order", longhandGrammar{keywords(""), integer}},
		{"z-index", longhandGrammar{keywords("auto"), integer}},
		{strings.Join(borderRadiusLonghands[:], " ") + " border-radius", longhandGrammar{keywords(""), radii}},
		{"border-top-style border-right-style border-bottom-style border-left-style",
			longhandGrammar{keywords("none hidden inset groove outset ridge dotted dashed solid double"), nil}},
		{"outline-style",
			longhandGrammar{keywords("auto none inset groove outset ridge dotted dashed solid double"), nil}},
		{"overflow-x overflow-y", longhandGrammar{keywords("visible hidden clip scroll auto overlay"), nil}},
	} {
		for _, property := range strings.Fields(group.properties) {
			grammars[property] = group.grammar
		}
	}
	return grammars
}()

// unportedMathFunctions are the math functions that
// CSSMathExpressionNodeParser::IsSupportedMathFunction
// (core/css/css_math_expression_node.cc:4377-4418 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) takes and isSupportedMathFunction
// does not. sibling-count() and sibling-index() are numbers by then
// (replaceTreeCountingFunctions).
var unportedMathFunctions = func() []string {
	unported := strings.Fields("anchor anchor-size calc-size media-progress container-progress")
	for name := range mathFunctionArguments {
		if !isSupportedMathFunction(name) && !strings.HasPrefix(name, "sibling-") {
			unported = append(unported, name)
		}
	}
	return unported
}()

// startsMathFunction reports whether value starts with a math function.
func startsMathFunction(value string) bool {
	name, _, found := strings.Cut(value, "(")
	name = asciiToLower(name)
	return found && (isSupportedMathFunction(name) || slices.Contains(unportedMathFunctions, name))
}

// unportedLengthUnits are the length units that unitTypeToUnitCategory does
// not have.
var unportedLengthUnits = strings.Fields("rex rch ric rcap")

// consumeUnportedMath consumes the math function at the head of the stream
// when hasUnportedMath: whether it is a value cannot be told.
func consumeUnportedMath(stream *CSSParserTokenStream) bool {
	if stream.Peek().GetType() != FunctionToken || !hasUnportedMath(stream) {
		return false
	}
	stream.skipBlock()
	stream.ConsumeWhitespace()
	return true
}

// hasUnportedMath reports whether the math function at the head of the stream
// uses what CSSMathExpressionNodeParser refuses because louis14 has not ported
// it: one of unportedMathFunctions or unportedLengthUnits, or a division by
// anything but a number, which takes CSSMathType
// (core/css/css_math_expression_node.h:108-180 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasUnportedMath(stream *CSSParserTokenStream) bool {
	end := stream.blockEnd[stream.index]
	divisorEnd := 0 // where what the last `/` divides by ends
	for i := stream.index; i < end; i++ {
		switch token := stream.tokens[i]; token.GetType() {
		case DelimiterToken:
			if token.Delimiter() != '/' {
				continue
			}
			divisor := i + 1
			if stream.tokens[divisor].GetType() == WhitespaceToken {
				divisor++
			}
			divisorEnd = max(divisorEnd, divisor+1)
			if stream.tokens[divisor].GetBlockType() == BlockStart {
				divisorEnd = max(divisorEnd, stream.blockEnd[divisor])
			}
		case FunctionToken:
			if slices.Contains(unportedMathFunctions, asciiToLower(token.Value())) {
				return true
			}
		case DimensionToken:
			if i < divisorEnd || slices.Contains(unportedLengthUnits, token.Unit()) {
				return true
			}
		case PercentageToken:
			if i < divisorEnd {
				return true
			}
		}
	}
	return false
}

// resolveVariableData substitutes every var(), env() and attr() in value; ok
// is false when one fails or the result is longer than maxVariableBytes. An
// empty result is emptyVariable. Mirrors StyleCascade::ResolveVariableData
// (core/css/resolver/style_cascade.cc:1645-1663 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1683-1701 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) resolveVariableData(value string) (resolved string, ok bool) {
	if !containsSubstitutionFunction(value) {
		return value, true
	}
	if resolved, ok = c.substitute(value, !c.hasAttributes()); !ok {
		return "", false
	}
	if strings.Trim(resolved, cssWhitespace) == "" {
		resolved = emptyVariable
	}
	return resolved, len(resolved) <= maxVariableBytes
}

// hasAttributes reports whether there is an element for attr() to read.
func (c *styleCascade) hasAttributes() bool {
	return c.revert.node != nil && c.revert.node.Type == html.ElementNode
}

// substituteForParser is resolveVariableData for a value that a property's
// parser reads, which gets the tokens apart from each other (separateTokens).
// With keepsAttr an attr() is left as it is.
func (c *styleCascade) substituteForParser(value string, keepsAttr bool) (resolved string, ok bool) {
	if !keepsAttr {
		resolved, ok = c.resolveVariableData(value)
	} else if scanSubstitutionFunctions(value).varOrEnv {
		resolved, ok = c.substitute(value, true)
	} else {
		return value, true
	}
	return separateTokens(resolved), ok
}

// substitute returns value with its references substituted, those of attr()
// only when keepsAttr is false.
func (c *styleCascade) substitute(value string, keepsAttr bool) (resolved string, ok bool) {
	out := tokenSequence{keepsAttr: keepsAttr}
	if !c.resolveTokensInto(NewCSSParserTokenStream(value), &out) {
		return "", false
	}
	return out.text.String(), true
}

// resolveTokensInto appends the rest of the block stream is in to out, each
// var(), env() and, unless out keeps it, attr() substituted. After one fails
// the others are still resolved, so that every cycle through them is found.
// Mirrors StyleCascade::ResolveTokensInto (core/css/resolver/
// style_cascade.cc:1665-1735 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :1703-1773 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) resolveTokensInto(stream *CSSParserTokenStream, out *tokenSequence) bool {
	success := true
	nesting := 0
	for {
		token := stream.Peek()
		if token.IsEOF() || token.GetBlockType() == BlockEnd && nesting == 0 {
			return success
		}
		if token.GetType() == FunctionToken {
			var resolveInto func(*CSSParserTokenStream, *tokenSequence) bool
			switch asciiToLower(token.Value()) {
			case "var":
				resolveInto = c.resolveVarInto
			case "env":
				resolveInto = c.resolveEnvInto
			case "attr":
				if !out.keepsAttr {
					resolveInto = c.resolveAttrInto
				}
			}
			if resolveInto != nil {
				guard := NewBlockGuard(stream)
				success = resolveInto(stream, out) && success
				guard.Close()
				continue
			}
		}
		switch token.GetBlockType() {
		case BlockStart:
			nesting++
		case BlockEnd:
			nesting--
		}
		// The range takes in the comments before the token, and those at the
		// end of the block are dropped.
		start := stream.Offset()
		stream.index++
		out.appendToken(token, stream.StringRangeAt(start, stream.Offset()-start))
	}
}

// resolveVarInto appends what the var() stream is in stands for
// (StyleCascade::ResolveVarInto, core/css/resolver/style_cascade.cc:1737-1819
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1775-1857 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) resolveVarInto(stream *CSSParserTokenStream, out *tokenSequence) bool {
	stream.ConsumeWhitespace()
	name := stream.ConsumeIncludingWhitespace().Value()
	// A custom property on the stack is not computed yet: it has no value
	// for this var(), and is invalid.
	value := guaranteedInvalid
	if !c.resolver.detectCycle(cycleNode{name: name}) {
		if computed := c.lookupAndApply(name); c.allowSubstitution(computed) {
			value = computed.value
			c.tainted = c.tainted || computed.tainted
		}
	}
	if c.resolver.inCycle() {
		// Either name is on the stack, or what it refers to is.
		return false
	}
	return c.appendDataWithFallback(stream, value, out)
}

// allowSubstitution reports whether a var() may take the value computed: one
// that is animation-tainted is invalid in the animation and transition
// properties, though not in a custom property that they use
// (CascadeResolver::AllowSubstitution, core/css/resolver/
// cascade_resolver.cc:20-29 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// :21-30 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) allowSubstitution(computed customPropertyValue) bool {
	return !computed.tainted || !isAnimationAffectingProperty(c.property)
}

// resolveEnvInto appends what the env() stream is in stands for. No variable
// that is set takes the integers that may follow the name
// (StyleCascade::ResolveEnvInto, core/css/resolver/style_cascade.cc:2331-2375
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2382-2421 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) resolveEnvInto(stream *CSSParserTokenStream, out *tokenSequence) bool {
	stream.ConsumeWhitespace()
	value := userAgentVariables[stream.ConsumeIncludingWhitespace().Value()]
	for stream.Peek().GetType() == NumberToken {
		stream.ConsumeIncludingWhitespace()
		value = guaranteedInvalid
	}
	return c.appendDataWithFallback(stream, value, out)
}

// appendDataWithFallback appends value or, when that is guaranteed-invalid,
// the fallback that stream is at the comma of. The fallback is only resolved
// when it is used (StyleCascade::AppendDataWithFallback,
// core/css/resolver/style_cascade.cc:2082-2108 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2128-2154 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (c *styleCascade) appendDataWithFallback(stream *CSSParserTokenStream, value string, out *tokenSequence) bool {
	if value != guaranteedInvalid {
		return out.append(value)
	}
	if !ConsumeCommaIncludingWhitespace(stream) {
		return false
	}
	return c.resolveFallbackInto(stream, out)
}

// resolveFallbackInto appends the fallback that is the rest of the function
// stream is in.
func (c *styleCascade) resolveFallbackInto(stream *CSSParserTokenStream, out *tokenSequence) bool {
	fallback := tokenSequence{keepsAttr: out.keepsAttr}
	return c.resolveTokensInto(stream, &fallback) && out.appendFallback(&fallback)
}

// resolveAttrInto appends what the attr() stream is in stands for. With no
// type, or raw-string, it is a string, the empty one for want of an attribute
// and a fallback
// (StyleCascade::ResolveAttrInto, core/css/resolver/style_cascade.cc:2377-2504
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2423-2552 @
// feb46ee808abee961e9321277b70b55697d3f8ad). As in resolveAttrInValue, a
// var(), env() or attr() in the attribute itself is not substituted.
func (c *styleCascade) resolveAttrInto(stream *CSSParserTokenStream, out *tokenSequence) bool {
	start := stream.Offset()
	stream.SkipUntilPeekedTypeIs(CommaToken)
	name, attrType, _ := parseAttrArgs(strings.TrimSpace(stream.StringRangeAt(start, stream.Offset()-start)))
	node := cycleNode{name: name, attribute: true}
	if c.resolver.detectCycle(node) {
		return false
	}
	c.resolver.lock(node)
	defer c.resolver.unlock()
	attribute, present := c.revert.node.Attributes[name]
	isString := attrType == rawStringAttrType
	if present && isString {
		return out.append(serializeString(attribute))
	}
	if present {
		if value, ok := resolveAttrTyped(attribute, attrType); ok {
			return out.append(value)
		}
	}
	if ConsumeCommaIncludingWhitespace(stream) {
		return c.resolveFallbackInto(stream, out)
	}
	return isString && out.append("''")
}

// tokenSequence is text put together from tokens, with a comment between two
// that would read as others side by side. Mirrors StyleCascade::TokenSequence
// (core/css/resolver/style_cascade.cc:1036-1165 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1070-1199 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
type tokenSequence struct {
	text strings.Builder
	// first and last are the tokens the text begins and ends with, comments
	// included. lastSolid is the last one that is neither whitespace nor a
	// comment, and solidEnd where it ends in the text.
	first, last, lastSolid CSSParserToken
	solidEnd               int
	// keepsAttr has resolveTokensInto copy an attr() here, not substitute it.
	keepsAttr bool
}

// append adds the value of a custom property or environment variable, false
// when that makes the text too long.
func (t *tokenSequence) append(value string) bool {
	if strings.Trim(value, cssWhitespace) == "" {
		return true
	}
	if t.text.Len()+len(value) > maxVariableBytes {
		return false
	}
	var tokens tokenSequence
	tokens.scan(value)
	t.add(&tokens, value, tokens.last)
	return true
}

// appendFallback adds the text of a fallback, without the whitespace and the
// comments at its end.
func (t *tokenSequence) appendFallback(fallback *tokenSequence) bool {
	if t.text.Len()+fallback.text.Len() > maxVariableBytes {
		return false
	}
	if fallback.solidEnd > 0 {
		t.add(fallback, fallback.text.String()[:fallback.solidEnd], fallback.lastSolid)
	}
	return true
}

// appendToken adds one token, text being it and the comments before it.
func (t *tokenSequence) appendToken(token CSSParserToken, text string) {
	one := tokenSequence{first: token, solidEnd: len(text)}
	if token.GetType() != WhitespaceToken {
		one.lastSolid = token
	} else {
		one.solidEnd = 0
	}
	t.add(&one, text, token)
}

// add adds text, whose tokens are described by tokens and which ends in last.
func (t *tokenSequence) add(tokens *tokenSequence, text string, last CSSParserToken) {
	if t.text.Len() == 0 {
		t.first = tokens.first
	} else if needsInsertedComment(t.last, tokens.first) {
		t.text.WriteString("/**/")
	}
	if tokens.solidEnd > 0 {
		t.lastSolid, t.solidEnd = tokens.lastSolid, t.text.Len()+tokens.solidEnd
	}
	t.last = last
	t.text.WriteString(text)
}

// scan sets t's tokens to those of text.
func (t *tokenSequence) scan(text string) {
	comment := CSSParserToken{tokenType: CommentToken}
	tokenizer := NewCSSTokenizer(text)
	end := 0
	for i := 0; ; i++ {
		token := tokenizer.TokenizeSingle()
		if token.IsEOF() {
			break
		}
		if i == 0 {
			t.first = token
			if token.start > 0 {
				t.first = comment
			}
		}
		t.last, end = token, token.end
		if token.GetType() != WhitespaceToken {
			t.lastSolid, t.solidEnd = token, token.end
		}
	}
	if end < len(text) {
		t.last = comment
	}
}

// needsInsertedComment reports whether a and b, side by side, would be read
// as other tokens (NeedsInsertedComment, core/css/parser/
// css_parser_token.cc:308-350 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func needsInsertedComment(a, b CSSParserToken) bool {
	aType, bType := a.GetType(), b.GetType()
	aDelimiter, bDelimiter := a.Delimiter(), b.Delimiter()
	switch {
	case aType == IdentToken || aType == AtKeywordToken || aType == HashToken || aType == DimensionToken ||
		aType == NumberToken || aDelimiter == '#' || aDelimiter == '-':
		if aType == IdentToken && bType == LeftParenthesisToken {
			return true
		}
		if aType == NumberToken && bType == DelimiterToken {
			return bDelimiter == '%'
		}
		switch bType {
		case IdentToken, FunctionToken, UrlToken, BadUrlToken, NumberToken, PercentageToken, DimensionToken, CDCToken:
			return true
		}
		return bDelimiter == '-'
	case aDelimiter == '@':
		switch bType {
		case IdentToken, FunctionToken, UrlToken, BadUrlToken, CDCToken:
			return true
		}
		return bDelimiter == '-'
	case aDelimiter == '.' || aDelimiter == '+':
		return bType == NumberToken || bType == PercentageToken || bType == DimensionToken
	}
	return aDelimiter == '/' && bDelimiter == '*'
}

// separateTokens returns value with a space for each comment, and one between
// two component values that touch, as `100%` and `50%` or `)` and `solid` may
// after a substitution. Blink's parsers read tokens; those here split text.
func separateTokens(value string) string {
	var out strings.Builder
	copied := 0
	last := CSSParserToken{tokenType: WhitespaceToken}
	for tokenizer := NewCSSTokenizer(value); ; {
		token := tokenizer.TokenizeSingle()
		if token.IsEOF() {
			out.WriteString(tokenizer.input[copied:last.end])
			return out.String()
		}
		if token.start > last.end || endsComponentValue(last) && startsComponentValue(token) {
			out.WriteString(tokenizer.input[copied:last.end])
			out.WriteByte(' ')
			copied = token.start
		}
		last = token
	}
}

// endsComponentValue reports whether token is, or closes, a component value.
func endsComponentValue(token CSSParserToken) bool {
	switch token.GetType() {
	case IdentToken, HashToken, StringToken, UrlToken, NumberToken, PercentageToken, DimensionToken,
		RightParenthesisToken, RightBracketToken:
		return true
	}
	return false
}

// startsComponentValue reports whether token is, or opens, a component value
// other than a bare block, which may follow a name it belongs to.
func startsComponentValue(token CSSParserToken) bool {
	switch token.GetType() {
	case IdentToken, FunctionToken, HashToken, StringToken, UrlToken, NumberToken, PercentageToken, DimensionToken,
		LeftBracketToken:
		return true
	}
	return false
}
