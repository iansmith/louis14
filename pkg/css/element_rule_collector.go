package css

import (
	"math"
	"slices"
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
	// core/css/element_rule_collector.cc:662-702, same SHA). With none (a
	// probe) no @container rule matches.
	styles map[*html.Node]*Style
	// skipContainerQueries collects a rule in an @container without
	// evaluating the query. Blink evaluates it for a pseudo-element's
	// style as for an element's (element_rule_collector.cc:672-682, same
	// SHA).
	skipContainerQueries bool
	// viewportWidth and viewportHeight are the frame size the rules' media
	// queries are evaluated against (styleViewport.width / height).
	viewportWidth, viewportHeight float64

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
	// treeScopeCount is the number of groups begun, and currentTreeOrder
	// the tree order of the one being collected (MatchResult::
	// tree_scopes_.size() and current_tree_order_).
	treeScopeCount   int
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
}

// beginAddingAuthorRulesForTreeScope starts the group of the next tree
// scope: the rules transferred from here on take the next tree order.
// Mirrors MatchResult::BeginAddingAuthorRulesForTreeScope
// (core/css/resolver/match_result.cc:85-90 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which takes the scope and
// records it, for the scope of a declaration's names
// (MatchResult::ScopeFromTreeOrder). Nothing here asks for it yet, so only
// the count is kept.
func (c *elementRuleCollector) beginAddingAuthorRulesForTreeScope() {
	c.currentTreeOrder = uint16(min(c.treeScopeCount, math.MaxUint16)) // ClampTo
	c.treeScopeCount++
}

// clearMatchedRules empties the group being collected
// (ElementRuleCollector::ClearMatchedRules,
// core/css/element_rule_collector.cc:454-456 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (c *elementRuleCollector) clearMatchedRules() {
	c.matchedRules = c.matchedRules[:0]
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
			if !RuleMediaApplies(rule, c.viewportWidth, c.viewportHeight) {
				continue
			}
			var matched Rule
			var ok bool
			if ofDescendants {
				matched, ok = c.matchAncestors(rule, request.scope)
			} else {
				matched, ok = matchRule(c.element, rule, request.scope, c.frame)
			}
			if !ok {
				continue
			}
			if c.stopAtFirstMatch {
				c.anyRuleMatched = true
				return
			}
			if rule.ContainerQuery != nil && !c.skipContainerQueries &&
				(c.styles == nil || !evaluateContainerQuery(c.element, rule.ContainerQuery, c.styles)) {
				continue
			}
			c.matchedRules = append(c.matchedRules, matched)
		}
	}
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
// (pseudoStyleRequest.rulesOfDescendants) in a sheet of scope, against the element's ancestors,
// the nearest first, each in its own scope frame: the first to match gives
// the matched copy. No Blink analog: there the descendant combinator is
// part of the selector, matched from the pseudo-element.
func (c *elementRuleCollector) matchAncestors(rule *Rule, scope *html.TreeScope) (Rule, bool) {
	frame := c.frame
	for ancestor := parentElement(c.element, scope); ancestor != nil; ancestor = parentElement(ancestor, scope) {
		// The frames go along the flat tree, which has every ancestor of the
		// element that has a style, and more.
		ancestorFrame := frame.ancestorFrame(ancestor)
		if ancestorFrame != nil {
			frame = ancestorFrame
		}
		if matched, ok := matchRule(ancestor, rule, scope, ancestorFrame); ok {
			return matched, true
		}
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
// MatchPositionTryRules, not ported). MatchOuterScopeRules is not ported
// yet. elementScope is the resolver of the element's own scope.
func matchAuthorRules(c *elementRuleCollector, elementScope *scopedStyleResolver) {
	matchHostRules(c)
	matchSlottedRules(c)
	matchElementScopeRules(c, elementScope)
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
	c.beginAddingAuthorRulesForTreeScope()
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
		c.beginAddingAuthorRulesForTreeScope()
		c.clearMatchedRules()
		resolver.collectMatchingSlottedRules(c)
		c.sortAndTransferMatchedRules(resolver)
	}
}

// matchElementScopeRules collects the group of the tree scope the element
// is in, from that scope's sheets. Mirrors MatchElementScopeRules
// (core/css/resolver/style_resolver.cc:890-913 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func matchElementScopeRules(c *elementRuleCollector, resolver *scopedStyleResolver) {
	c.beginAddingAuthorRulesForTreeScope()
	c.elementTreeOrder = c.currentTreeOrder
	c.clearMatchedRules()
	resolver.collectMatchingElementScopeRules(c)
	c.sortAndTransferMatchedRules(resolver)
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
		stopAtFirstMatch:   true,
	}
	matchAuthorRules(&c, scopedResolverFor(node, stylesheets, viewportWidth, viewportHeight))
	return c.anyRuleMatched
}
