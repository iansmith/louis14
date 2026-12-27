package css

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"louis14/pkg/html"
)

// elementRuleCollector collects the author rules that match one element or
// one of its pseudo-elements, group by group. It mirrors Blink's
// ElementRuleCollector together with the tree-scope bookkeeping of the
// MatchResult it fills (core/css/element_rule_collector.h:148-329,
// core/css/resolver/match_result.h:263 and :282 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// A group is the rules one tree scope contributes: matchedRules is the
// group being collected (matched_rules_), and sortAndTransferMatchedRules
// moves it, in cascade order and stamped with the group's tree order, to
// result. matchAuthorRules runs the groups.
type elementRuleCollector struct {
	// element is the element whose rules are collected: for a
	// pseudo-element request, the originating element.
	element *html.Node
	// pseudoStyleRequest is the pseudo-element whose rules are collected
	// (pseudo_style_request_); nil for the element's own.
	pseudoStyleRequest *pseudoStyleRequest
	// frame is element's styleScopeFrame, in which scoped rules are
	// matched; nil for a probe.
	frame *styleScopeFrame
	// styles holds the ancestors' computed styles, which a rule's
	// @container query is evaluated against as the rule is collected, so
	// that it cascades with the rest (CollectMatchingRulesForListInternal,
	// core/css/element_rule_collector.cc:662-702, same SHA). It may be nil
	// (matchesContainerQuery).
	styles map[*html.Node]*Style
	// viewportWidth and viewportHeight are the frame size the rules' media
	// queries are evaluated against (styleViewport.width / height).
	viewportWidth, viewportHeight float64
	// evaluator is mediaQueryEvaluator's, nil until a rule needs it.
	evaluator *MediaQueryEvaluator
	// documentSheets are the active sheets of the document.
	documentSheets []*Stylesheet

	// stopAtFirstMatch makes the collector answer only whether any rule
	// matches, in anyRuleMatched: it stops at the first one and collects
	// nothing. This is the mechanism of CollectMatchingRulesInternal's
	// stop_at_first_match (element_rule_collector.h:256-269, same SHA),
	// kept on the collector so that matchAuthorRules walks the same groups
	// for the question as for the rules. Blink uses it for invalidation
	// only (StyleEngine, core/css/style_engine.cc:2161, same SHA); whether
	// an element has rules for a pseudo-element it learns while collecting
	// the element's own (MatchResult::SetHasPseudoElementStyle in
	// DidMatchRule, element_rule_collector.cc:1376, same SHA), where
	// louis14 asks per pseudo-element (checkIfAnyPseudoElementRuleMatches).
	stopAtFirstMatch bool
	anyRuleMatched   bool

	// matchedRules is the group being collected.
	matchedRules []Rule
	// result is the transferred groups, in tree order, each in cascade
	// order (MatchResult::matched_properties_).
	result []Rule
	// treeScopes holds the tree scope of each group begun, by tree order, and
	// currentTreeOrder is the tree order of the one being collected
	// (MatchResult::tree_scopes_ and current_tree_order_).
	treeScopes       []*html.TreeScope
	currentTreeOrder uint16
	// elementTreeOrder is the tree order of the element's own scope, which
	// its style attribute belongs to (MatchStyleAttribute in
	// MatchElementScopeRules).
	elementTreeOrder uint16
}

// pseudoStyleRequest is a pseudo-element whose rules a collector collects,
// as the StyleRequest of ElementRuleCollector::SetPseudoElementStyleRequest
// is (core/css/element_rule_collector.h:162-164 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink's names the
// pseudo-element by id and argument; louis14's callers ask in different
// ways, so it is a predicate.
type pseudoStyleRequest struct {
	// matches reports whether a rule whose selector names the
	// pseudo-element rulePseudo (Selector.PseudoElement) is one of the
	// request's.
	matches func(rulePseudo string) bool
	// rulesOfDescendants also takes a rule with a descendant combinator
	// before its pseudo-element (descendantPseudoElementPrefix, which is
	// cut before matches sees the name): it is matched against the
	// element's ancestors. Without it such a rule is not the request's.
	rulesOfDescendants bool
}

// pseudoElementNamed is a pseudoStyleRequest.matches for the rules that
// spell the pseudo-element name.
func pseudoElementNamed(name string) func(string) bool {
	return func(rulePseudo string) bool { return rulePseudo == name }
}

// matchRequest is the style sheets one group of rules is collected from.
// It mirrors MatchRequest (core/css/resolver/match_request.h:144-179 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose RuleSetGroup is sheets
// and whose scope node's tree scope is scope.
type matchRequest struct {
	sheets []*Stylesheet
	scope  *html.TreeScope
	// takes, when not nil, is the bucket of the rule sets the request
	// reads: only the rules it reports are matched.
	takes func(*Rule) bool
	// partNames are the element's names as a part in scope, when the rules
	// are the ::part() ones (the part_names of CollectMatchingRules).
	partNames *partNames
	// visitedDisallowed is matchContext.visitedDisallowed at the subject.
	visitedDisallowed bool
}

// beginAddingAuthorRulesForTreeScope starts the group of the next tree
// scope: the rules transferred from here on take the next tree order.
// Mirrors MatchResult::BeginAddingAuthorRulesForTreeScope
// (core/css/resolver/match_result.cc:85-90 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *elementRuleCollector) beginAddingAuthorRulesForTreeScope(scope *html.TreeScope) {
	c.currentTreeOrder = uint16(min(len(c.treeScopes), math.MaxUint16)) // ClampTo
	c.treeScopes = append(c.treeScopes, scope)
}

// scopeFromTreeOrder is the tree scope of the rules collected with
// treeOrder: the scope of the names in their declarations
// (MatchResult::ScopeFromTreeOrder, core/css/resolver/match_result.h:282 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *elementRuleCollector) scopeFromTreeOrder(treeOrder uint16) *html.TreeScope {
	return c.treeScopes[treeOrder]
}

// clearMatchedRules empties the group being collected
// (ElementRuleCollector::ClearMatchedRules,
// core/css/element_rule_collector.cc:454-456 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *elementRuleCollector) clearMatchedRules() {
	c.matchedRules = c.matchedRules[:0]
}

// mediaQueryEvaluator returns the evaluator of the frame the element's
// document is in, which a collector makes once.
func (c *elementRuleCollector) mediaQueryEvaluator() *MediaQueryEvaluator {
	if c.evaluator == nil {
		c.evaluator = NewMediaQueryEvaluator(newDocumentMediaValues(c.element.GetDocument(), c.viewportWidth, c.viewportHeight))
	}
	return c.evaluator
}

// collectMatchingRules adds to the group being collected the request's
// rules that match the element, or the pseudo-element requested; with
// stopAtFirstMatch it sets anyRuleMatched at the first and adds none.
// Mirrors ElementRuleCollector::CollectMatchingRules and
// CheckIfAnyRuleMatches, down to CollectMatchingRulesForListInternal
// (core/css/element_rule_collector.cc:561-726, :772-784 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a rule's selector is matched,
// then its container query evaluated, which the first-match question never
// reaches (:659-661). A rule's @media is checked here; Blink leaves such a
// rule out of the RuleSet.
func (c *elementRuleCollector) collectMatchingRules(request matchRequest) {
	if c.anyRuleMatched {
		return
	}
	pseudo := c.pseudoStyleRequest
	// Most rules name no pseudo-element: whether the request takes those
	// is asked once.
	takesElementRules := pseudo == nil || pseudo.matches("")
	for _, sheet := range request.sheets {
		for i := range sheet.Rules {
			rule := &sheet.Rules[i]
			if request.takes != nil && !request.takes(rule) {
				continue
			}
			ofDescendants := false
			if rule.Selector.PseudoElement == "" {
				if !takesElementRules {
					continue
				}
			} else {
				var ok bool
				if ofDescendants, ok = pseudo.takes(rule.Selector.PseudoElement); !ok {
					continue
				}
			}
			if len(rule.MediaQueries) > 0 && !RuleMediaApplies(rule, c.mediaQueryEvaluator()) {
				continue
			}
			var matched Rule
			var ok bool
			if ofDescendants {
				matched, ok = c.matchAncestors(rule, &request)
			} else {
				matched, ok = matchRule(c.element, rule, &request, c.frame)
			}
			if !ok {
				continue
			}
			if c.stopAtFirstMatch {
				c.anyRuleMatched = true
				return
			}
			if !c.matchesContainerQuery(rule) {
				continue
			}
			c.matchedRules = append(c.matchedRules, matched)
		}
	}
}

// matchesContainerQuery reports whether the @container query of rule, if any,
// matches. Without styles, a pseudo-element takes the rule and an element does
// not; Blink evaluates the query for both (element_rule_collector.cc:672-682 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// The first candidate for the container is the originating element for a
// pseudo-element, and the parent for an element (FromPseudoElementAncestors
// and FromAncestors, core/css/style_recalc_context.cc:112-124 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The pseudo-elements whose box is
// a sibling of the originating element's start at its parent too (:65-67, same
// SHA), but no caller has styles for those.
func (c *elementRuleCollector) matchesContainerQuery(rule *Rule) bool {
	if rule.ContainerQuery == nil {
		return true
	}
	if c.styles == nil {
		return c.pseudoStyleRequest != nil
	}
	first := c.element
	if c.pseudoStyleRequest == nil {
		first = styleParent(first)
	}
	return evaluateContainerQuery(first, rule.ContainerQuery, c.styles)
}

// takes reports whether a rule whose selector names the pseudo-element
// rulePseudo is one of the request's, and whether it is a rule of
// descendants (rulesOfDescendants). The element's own request (nil) takes
// no rule that names a pseudo-element.
func (r *pseudoStyleRequest) takes(rulePseudo string) (ofDescendants, ok bool) {
	if r == nil {
		return false, false
	}
	if r.rulesOfDescendants {
		rulePseudo, ofDescendants = strings.CutPrefix(rulePseudo, descendantPseudoElementPrefix)
	}
	return ofDescendants, r.matches(rulePseudo)
}

// matchAncestors matches rule, a rule of descendants
// (pseudoStyleRequest.rulesOfDescendants) of request, against the element's
// ancestors, the nearest first, each in its own scope frame: the first to
// match gives the matched copy. No Blink analog: there the descendant combinator is
// part of the selector, matched from the pseudo-element.
func (c *elementRuleCollector) matchAncestors(rule *Rule, request *matchRequest) (Rule, bool) {
	frame := c.frame
	ancestorRequest := *request
	// As matchesCompoundSelector and matchesAncestor do.
	ancestorRequest.visitedDisallowed = isHyperlink(c.element)
	for ancestor := parentElement(c.element, request.scope); ancestor != nil; ancestor = parentElement(ancestor, request.scope) {
		// The frames go along the flat tree, which has every ancestor of the
		// element that has a style, and more.
		ancestorFrame := frame.ancestorFrame(ancestor)
		if ancestorFrame != nil {
			frame = ancestorFrame
		}
		if matched, ok := matchRule(ancestor, rule, &ancestorRequest, ancestorFrame); ok {
			return matched, true
		}
		ancestorRequest.visitedDisallowed = ancestorRequest.visitedDisallowed || isHyperlink(ancestor)
	}
	return Rule{}, false
}

// sortAndTransferMatchedRules sorts the group being collected into cascade
// order (sortCascadeOrder: layer, specificity, scope proximity, then order
// of appearance) and appends it to result under the group's tree order.
// resolver is the group's: each rule gets its layer's priority in the layer
// order of that tree scope, which is comparable within the group only.
// Mirrors ElementRuleCollector::
// SortAndTransferMatchedRules (core/css/element_rule_collector.cc:
// 1233-1274), where MatchResult::AddMatchedProperties stamps the tree order
// (core/css/resolver/match_result.cc:55), both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func (c *elementRuleCollector) sortAndTransferMatchedRules(resolver *scopedStyleResolver) {
	if len(c.matchedRules) == 0 {
		return
	}
	layerOrder := resolver.layerOrder()
	for i := range c.matchedRules {
		rule := &c.matchedRules[i]
		rule.layerPriority = layerPriority(rule.LayerName, layerOrder)
		rule.treeOrder = c.currentTreeOrder
	}
	sortCascadeOrder(c.matchedRules)
	if c.result == nil {
		// The first group is handed over as it is, not copied.
		c.result, c.matchedRules = c.matchedRules, nil
		return
	}
	c.result = append(c.result, c.matchedRules...)
}

// matchAuthorRules collects into c.result the author rules of c's element
// or pseudo-element, one group per tree scope. Mirrors
// StyleResolver::MatchAuthorRules (core/css/resolver/style_resolver.cc:
// 1039-1049 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which runs
// MatchHostRules, MatchSlottedRules, MatchElementScopeRules and
// MatchOuterScopeRules in that order (and MatchVTTRules and
// MatchPositionTryRules, not ported).
func matchAuthorRules(c *elementRuleCollector) {
	matchHostRules(c)
	matchSlottedRules(c)
	matchElementScopeRules(c)
	matchOuterScopeRules(c)
}

// matchHostRules collects the group of the shadow tree the element hosts:
// its :host rules. Mirrors MatchHostRules
// (core/css/resolver/style_resolver.cc:716-730 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func matchHostRules(c *elementRuleCollector) {
	resolver := shadowHostResolverFor(c.element, c.viewportWidth, c.viewportHeight)
	if resolver == nil {
		return
	}
	c.beginAddingAuthorRulesForTreeScope(resolver.scope)
	c.clearMatchedRules()
	resolver.collectMatchingShadowHostRules(c)
	c.sortAndTransferMatchedRules(resolver)
}

// matchSlottedRules collects one group for each shadow tree in which the
// element is assigned to a slot, its ::slotted() rules: the innermost tree
// first, the tree of the element's own parent, the outermost, last. Mirrors
// MatchSlottedRules (core/css/resolver/style_resolver.cc:769-799 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func matchSlottedRules(c *elementRuleCollector) {
	var resolvers []*scopedStyleResolver
	for slot := c.element.AssignedSlot(); slot != nil; slot = slot.AssignedSlot() {
		if resolver := shadowTreeResolver(slot.TreeScope(), c.viewportWidth, c.viewportHeight); len(resolver.activeStyleSheets) > 0 {
			resolvers = append(resolvers, resolver)
		}
	}
	for _, resolver := range slices.Backward(resolvers) {
		c.beginAddingAuthorRulesForTreeScope(resolver.scope)
		c.clearMatchedRules()
		resolver.collectMatchingSlottedRules(c)
		c.sortAndTransferMatchedRules(resolver)
	}
}

// matchElementScopeRules collects the group of the tree scope the element
// is in, from that scope's sheets. Mirrors MatchElementScopeRules
// (core/css/resolver/style_resolver.cc:890-913 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and MatchHostPartRules
// (:857-877) for the `:host::part()` rules of that scope.
func matchElementScopeRules(c *elementRuleCollector) {
	resolver := scopedResolverFor(c.element, c.documentSheets, c.viewportWidth, c.viewportHeight)
	c.beginAddingAuthorRulesForTreeScope(resolver.scope)
	c.elementTreeOrder = c.currentTreeOrder
	c.clearMatchedRules()
	resolver.collectMatchingElementScopeRules(c)
	if names := newPartNames(c.element); names != nil {
		resolver.collectMatchingPartPseudoRules(c, names)
	}
	c.sortAndTransferMatchedRules(resolver)
}

// matchOuterScopeRules collects one group for each tree scope outside the
// element's own that sees it as a part, its ::part() rules, from the scope of
// its host outwards for as long as the hosts export it. Mirrors
// MatchOuterScopeRules (core/css/resolver/style_resolver.cc:916-1028 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whose other states are for the
// pseudo-elements of UA shadow trees, which louis14 does not match that way.
func matchOuterScopeRules(c *elementRuleCollector) {
	names := newPartNames(c.element)
	if names == nil {
		return
	}
	for host := c.element.OwnerShadowHost(); host != nil; host = host.OwnerShadowHost() {
		resolver := treeScopeResolver(host.TreeScope(), c.documentSheets, c.viewportWidth, c.viewportHeight)
		c.beginAddingAuthorRulesForTreeScope(resolver.scope)
		c.clearMatchedRules()
		resolver.collectMatchingPartPseudoRules(c, names)
		c.sortAndTransferMatchedRules(resolver)
		exported := host.PartNamesMap()
		if exported == nil {
			return
		}
		names.pushMap(exported)
	}
}

// treeScopedName is a property whose value holds names that are looked up
// from the tree scope of the declaration that gave them: the scope of a
// ScopedCSSName (core/style/scoped_css_name.h:27-57), which is the
// declaration's (StyleCascade::GetTreeScope, core/css/resolver/
// style_cascade.cc:3076-3085 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type treeScopedName struct {
	// longhand is the property, and shorthand the one that also sets it,
	// empty when there is none (`all` sets every one).
	longhand, shorthand string
	// treeOrderKey is the key a style being cascaded holds, beside the
	// longhand, the tree order of that declaration under. Kept as a
	// property, it goes back with the name when a `revert-layer` does.
	treeOrderKey string
}

// treeScopedNames are the names of @keyframes rules and of counter styles
// (Style.listStyleTypeTreeScope and contentTreeScope).
var (
	animationNameScope = treeScopedName{"animation-name", "animation", "-internal-animation-name-tree-order"}
	listStyleTypeScope = treeScopedName{"list-style-type", "list-style", "-internal-list-style-type-tree-order"}
	contentScope       = treeScopedName{"content", "", "-internal-content-tree-order"}

	treeScopedNames = [...]treeScopedName{animationNameScope, listStyleTypeScope, contentScope}
)

// treeScopedNameOf returns the treeScopedName of longhand, nil when its
// value holds no such names.
func treeScopedNameOf(longhand string) *treeScopedName {
	for i := range treeScopedNames {
		if treeScopedNames[i].longhand == longhand {
			return &treeScopedNames[i]
		}
	}
	return nil
}

// recordNameScope records in style that rule, or the style attribute when
// nil, has just set property. A CSS-wide keyword names nothing, so its
// declaration is not recorded and the earlier record is deleted: the value
// the keyword resolves to, inherited or of a UA rule, comes with its own
// scope or with none. `revert-layer` is recorded as itself, for the record
// of the layer below to come back with the value.
func (c *elementRuleCollector) recordNameScope(style *Style, property string, rule *Rule) {
	for i := range treeScopedNames {
		name := &treeScopedNames[i]
		if property != name.longhand && property != name.shorthand && property != "all" {
			continue
		}
		if rule != nil && selectorMatchesVisited(rule.Selector) {
			return // the declaration was dropped (applyDeclarationWithVisitedFilter)
		}
		switch keyword, _ := cssWideKeyword(style.Properties[name.longhand]); keyword {
		case "":
			treeOrder := c.elementTreeOrder
			if rule != nil {
				treeOrder = rule.treeOrder
			}
			style.Properties[name.treeOrderKey] = strconv.Itoa(int(treeOrder))
		case "revert-layer":
			style.Properties[name.treeOrderKey] = keyword
		default:
			delete(style.Properties, name.treeOrderKey)
		}
	}
}

// takeNameScope takes out of style the tree scope of the declaration that
// gave it the names of name; false when no author declaration did.
func (c *elementRuleCollector) takeNameScope(style *Style, name treeScopedName) (*html.TreeScope, bool) {
	recorded, ok := style.Properties[name.treeOrderKey]
	if !ok {
		return nil, false
	}
	delete(style.Properties, name.treeOrderKey)
	treeOrder, err := strconv.ParseUint(recorded, 10, 16)
	if err != nil {
		return nil, false // a `revert-layer` that no layer below answered
	}
	return c.scopeFromTreeOrder(uint16(treeOrder)), true
}

// takeAnimationNameScope moves from the key of the cascade into style, and
// returns, the tree scope of its animation names: the one `inherit` took
// with the names when no declaration gave them, and else the element's own.
func (c *elementRuleCollector) takeAnimationNameScope(style *Style) *html.TreeScope {
	scope, ok := c.takeNameScope(style, animationNameScope)
	switch {
	case ok:
		style.animationNameInherited = false
	case style.animationNameInherited:
		return style.animationNameTreeScope
	default:
		scope = c.scopeFromTreeOrder(c.elementTreeOrder)
	}
	style.animationNameTreeScope = scope
	return scope
}

// takeCounterStyleNameScopes moves from the keys of the cascade into style
// the tree scopes of the counter style names of its list-style-type and
// content, for the ones an author declaration gave: the others keep what
// style has, the scope inherited or none.
func (c *elementRuleCollector) takeCounterStyleNameScopes(style *Style) {
	for _, name := range [...]treeScopedName{listStyleTypeScope, contentScope} {
		if scope, ok := c.takeNameScope(style, name); ok {
			*style.counterStyleNameScope(name.longhand) = scope
		}
	}
}

// checkIfAnyPseudoElementRuleMatches reports whether an author rule the
// request takes matches node: matchAuthorRules stopped at the first match
// (elementRuleCollector.stopAtFirstMatch). The rule's @container, if any,
// is not evaluated, and scoped rules are matched without a scope frame.
// stylesheets are the active sheets of the document.
func checkIfAnyPseudoElementRuleMatches(node *html.Node, request pseudoStyleRequest, stylesheets []*Stylesheet, viewportWidth, viewportHeight float64) bool {
	c := elementRuleCollector{
		element:            node,
		pseudoStyleRequest: &request,
		viewportWidth:      viewportWidth,
		viewportHeight:     viewportHeight,
		documentSheets:     stylesheets,
		stopAtFirstMatch:   true,
	}
	matchAuthorRules(&c)
	return c.anyRuleMatched
}
