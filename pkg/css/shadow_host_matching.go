package css

import (
	"strings"

	"louis14/pkg/html"
)

// Matching of the shadow host against the rules of its own shadow tree, to
// which it is featureless (https://drafts.csswg.org/css-shadow/#host-element-in-tree).
// Every Blink reference in this file is under
// third_party/blink/renderer/core/css/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// featurelessMatch is SelectorChecker::FeaturelessMatch: a simple selector
// that says nothing of a featureless element is unknown, which :not() does
// not turn into a match.
type featurelessMatch int

const (
	featurelessUnknown featurelessMatch = iota
	featurelessFails
	featurelessMatches
)

func featurelessResult(matches bool) featurelessMatch {
	if matches {
		return featurelessMatches
	}
	return featurelessFails
}

// matchShadowHostCompound matches the compound part against host, the
// shadowHost of ctx. Mirrors the walk over a compound of
// SelectorChecker::MatchesShadowHostInComplexSelector
// (selector_checker.cc:581-610); for the compounds of a complex selector it
// decides what CheckOne does simple selector by simple selector
// (:1497-1504).
func matchShadowHostCompound(host *html.Node, part SelectorPart, ctx matchContext) featurelessMatch {
	typeSelector := part.Element != "" && !part.isImplicitScopeAnchor()
	if typeSelector || part.ID != "" || len(part.Classes) > 0 || len(part.Attributes) > 0 {
		return featurelessUnknown
	}
	match := featurelessMatches
	for _, pc := range part.PseudoClasses {
		switch matchShadowHostPseudoClass(host, pc, part, ctx) {
		case featurelessUnknown:
			return featurelessUnknown
		case featurelessFails:
			match = featurelessFails
		}
	}
	return match
}

// isImplicitScopeAnchor reports whether part is the anchor
// scopedSelectorText writes, whose universal selector is not one the author
// wrote.
func (part *SelectorPart) isImplicitScopeAnchor() bool {
	return part.Element == "*" && part.hasNamespacePrefix && len(part.PseudoClasses) == 1 && part.PseudoClasses[0] == nestingParentPseudo
}

// matchShadowHostPseudoClass matches pc, a pseudo-class of the compound
// part, against host. Mirrors SelectorChecker::MatchShadowHost
// (selector_checker.cc:637-852).
func matchShadowHostPseudoClass(host *html.Node, pc string, part SelectorPart, ctx matchContext) featurelessMatch {
	name, arg := splitPseudoClass(pc)
	switch name {
	case "is", "where":
		return matchesShadowHostInList(host, arg, ctx)
	case "not":
		switch matchesShadowHostInList(host, arg, ctx) {
		case featurelessMatches:
			return featurelessFails
		case featurelessFails:
			return featurelessMatches
		}
		return featurelessUnknown
	case "scope", nestingParentPseudo:
		// CheckPseudoScope: with no @scope the scope is the shadow root,
		// where :scope is the document's root element.
		return featurelessResult(host == ctx.scope || ctx.scope == nil && isRootElement(host))
	case "host", "host-context":
		return featurelessResult(checkPseudoHost(host, pc, ctx))
	case "has":
		if containsHas(arg) {
			return featurelessFails
		}
		// In a compound with :host, :has() looks into the shadow tree
		// (HasArgumentMatchInShadowTree, parser/css_selector_parser.cc:
		// 1346-1353; CheckPseudoHas, selector_checker.cc:2166-2172).
		return featurelessResult(matchesHas(host, arg, ctx, part.hasHostPseudoClass()))
	case relativeAnchorPseudo:
		// Blink finds the :has() anchor element from the elements the
		// argument's leftmost compound matched, by the DOM
		// (CacheMatchedElementsAndReturnMatchedResult,
		// selector_checker.cc:1667-1690), so a host can be it.
		return featurelessResult(host == ctx.relativeAnchor)
	}
	return featurelessUnknown
}

// matchesShadowHostInList mirrors SelectorChecker::MatchesShadowHostInList
// (selector_checker.cc:612-635).
func matchesShadowHostInList(host *html.Node, list string, ctx matchContext) featurelessMatch {
	ctx.resistDefaultNamespace = true // parser/css_selector_parser.cc:1627, :1642, :1712
	match := featurelessUnknown
	for _, branch := range parseNestedArgument(list, ctx).branches {
		// A combinator before the host makes the selector false, even when
		// negated.
		if len(branch.Parts) != 1 || branch.namesPseudoElement() {
			continue
		}
		match = max(match, matchShadowHostCompound(host, branch.Parts[0], ctx))
	}
	return match
}

// checkPseudoHost matches pc, a `host`, `host(x)` or `host-context(x)`,
// against element: it must be the shadowHost of ctx, and match x, or for
// host-context() it or an ancestor of it in the flat tree must, as an
// element of the tree it is in. Mirrors SelectorChecker::CheckPseudoHost
// (selector_checker.cc:3576-3648).
func checkPseudoHost(element *html.Node, pc string, ctx matchContext) bool {
	if !isAtShadowHost(element, ctx.treeScope) {
		return false
	}
	name, arg := splitPseudoClass(pc)
	if arg == "" {
		return pc == "host"
	}
	ctx.resistDefaultNamespace = true
	parsed := parseNestedArgument(arg, ctx)
	// The argument is one compound selector.
	if len(parsed.branches) != 1 || len(parsed.branches[0].Parts) != 1 {
		return false
	}
	ctx.treeScope, ctx.scope = element.TreeScope(), nil
	for ; element != nil; element = html.FlatTreeTraversalParentElement(element) {
		if matchesAnyInList(element, parsed.branches, ctx) {
			return true
		}
		if name == "host" {
			break
		}
		ctx.treeScope = nil
	}
	return false
}

// splitPseudoClass splits a functional pseudo-class into its name and its
// argument; one with no argument is all name.
func splitPseudoClass(pc string) (name, arg string) {
	open := strings.IndexByte(pc, '(')
	if open < 0 {
		return pc, ""
	}
	return pc[:open], functionalPseudoArg(pc, pc[:open+1])
}

// hasHostPseudoClass reports whether one of the compound's pseudo-classes
// is :host, :host() or :host-context()
// (CSSSelector::IsHostPseudoClass).
func (part *SelectorPart) hasHostPseudoClass() bool {
	for _, pc := range part.PseudoClasses {
		if name, _ := splitPseudoClass(pc); name == "host" || name == "host-context" {
			return true
		}
	}
	return false
}

// mayMatchShadowHost reports whether the rule is one to match against the
// host of its shadow tree: its subject is or holds a host pseudo-class,
// :scope, or a `&` with no parent rule. Mirrors the shadow host bucket of
// RuleSet, and the rules for which it checks the universal bucket too
// (rule_set.cc:767-770, :799-814; CSSSelector::IsOrContainsHostPseudoClass,
// css_selector.cc:2049-2061). Blink then checks all of the rule set's
// universal bucket; here each rule answers for itself.
func (r *Rule) mayMatchShadowHost() bool {
	if len(r.Selector.Parts) == 0 {
		return false
	}
	return r.Selector.Parts[len(r.Selector.Parts)-1].isOrContainsHostPseudoClass()
}

func (part *SelectorPart) isOrContainsHostPseudoClass() bool {
	if part.hasHostPseudoClass() {
		return true
	}
	for _, pc := range part.PseudoClasses {
		switch name, arg := splitPseudoClass(pc); name {
		case "scope", nestingParentPseudo:
			return true
		case "is", "where", "not":
			for _, branch := range parseNestedArgument(arg, matchContext{}).branches {
				for i := range branch.Parts {
					if branch.Parts[i].isOrContainsHostPseudoClass() {
						return true
					}
				}
			}
		}
	}
	return false
}
