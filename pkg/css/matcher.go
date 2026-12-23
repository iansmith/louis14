package css

import (
	"math"
	"strings"
	"sync"
	"sync/atomic"

	xbidi "golang.org/x/text/unicode/bidi"

	"louis14/pkg/html"
)

// Phase 3: Selector matching

// matchContext carries the per-match flags that change how certain
// pseudo-classes evaluate, mirroring Blink's
// SelectorChecker::SelectorCheckingContext (core/css/selector_checker.h @
// 4883d11fef4a): the :has() scope flag (per CSS Selectors 4 §6.6.1.1,
// inside :has() the :link / :visited pseudo-classes behave differently from
// general matching — history-leak privacy carve-out), plus the sheet's
// default namespace for the functional-pseudo arguments louis14 re-parses
// at match time.
type matchContext struct {
	// visitedDisallowed is true where a selector may not tell a visited link
	// from another: :visited matches none there, and :link any. That is so
	// in the argument of a :has(), and once matching has left a link or gone
	// across a combinator other than a descendant or child one. It is
	// !SelectorCheckingContext::match_visited after DisallowMatchVisited
	// (core/css/selector_checker.cc:492-496, :2565-2568 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	visitedDisallowed bool

	// namespaces are the namespaces of the sheet the outermost selector
	// came from (Selector.namespaces), applied to the functional-pseudo
	// arguments the matcher re-parses (parseNestedSelector). nil: the
	// selector was parsed in no sheet, and its arguments are not resolved.
	namespaces *sheetNamespaces

	// resistDefaultNamespace is true while matching the argument of a
	// :is/:where/:not/:has (and anything nested in it, :nth-child(of)
	// included): the type-less subject compound of a re-parsed argument then
	// ignores the default namespace (Selector.resolveNamespaces). Mirrors Blink
	// CSSSelectorParser::resist_default_namespace_
	// (core/css/parser/css_selector_parser.h:272, set by a base::AutoReset
	// for :is :1627, :where :1642, :has :1686 and :not :1712 of
	// css_selector_parser.cc @ d4ecdfed88f962439247c2ad36b8fe47805b1520).
	// Like that AutoReset, setting it on the by-value ctx scopes it to the
	// argument.
	resistDefaultNamespace bool

	// partNames are the names the element has as a part in treeScope, nil
	// when the rules matched are not the ::part() ones
	// (SelectorChecker::part_names_).
	partNames *partNames

	// scope is the scoping root :scope matches (SelectorCheckingContext::
	// scope, core/css/selector_checker.h @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an @scope activation's
	// root, or nil for the document or shadow root of the sheet, where :scope
	// is the document's root element.
	scope *html.Node

	// relativeAnchor is the :has() anchor element while the argument of a
	// :has() is matched, which relativeAnchorPseudo matches
	// (SelectorCheckingContext::relative_anchor_element, the same file).
	relativeAnchor *html.Node

	// siblingWalks records the walks over previous siblings made for the
	// relative selector being matched; nil when it has none to record.
	siblingWalks *relativeSiblingWalks

	// treeScope is the tree scope of the sheet the selector is in
	// (SelectorCheckingContext::tree_scope, the same file); nil outside a
	// sheet. In a shadow tree's, the selector does not go beyond the host.
	treeScope *html.TreeScope
}

// Phase 17: MatchesSelector returns true if the node matches the complex selector
func MatchesSelector(node *html.Node, selector Selector) bool {
	return MatchesSelectorInScope(node, selector, nil)
}

// MatchesSelectorInScope matches selector against node with :scope as
// scope (nil: the document, so the root element): the scope of Blink's
// SelectorChecker context, which a selector query sets to the node it runs
// on (core/css/selector_query.cc:102-113; CheckPseudoScope,
// core/css/selector_checker.cc:3650-3660 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func MatchesSelectorInScope(node *html.Node, selector Selector, scope *html.Node) bool {
	return matchesSelectorForRequest(node, selector, scope, &matchRequest{})
}

// matchesSelectorForRequest is MatchesSelectorInScope for a rule of request.
func matchesSelectorForRequest(node *html.Node, selector Selector, scope *html.Node, request *matchRequest) bool {
	return matchesSelectorCtx(node, selector, matchContext{
		namespaces: selector.namespaces, scope: scope, treeScope: request.scope, partNames: request.partNames,
		visitedDisallowed: request.visitedDisallowed,
	})
}

// parseNestedSelector parses one comma branch of a functional pseudo-class
// argument (:is/:where/:not/:has/:nth-child(of)) at match time and resolves
// its compounds against the outermost selector's default namespace, as
// Blink would have when parsing the nested selector list. The
// subject-compound exception (ctx.resistDefaultNamespace) applies only when
// atEnd, i.e. sel is the argument's last branch: Blink requires the compound
// to be AtEndIgnoringWhitespace of the argument block
// (core/css/parser/css_selector_parser.cc:1318-1322 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520), and an earlier branch is
// followed by a comma. No Blink analog for re-parsing: louis14 keeps those
// arguments as strings (SelectorPart.PseudoClasses).
//
// Parses are cached by their inputs (nestedSelectorCache): an argument is
// re-matched for every candidate element, and a parsed Selector is only
// read.
func parseNestedSelector(sel string, ctx matchContext, atEnd bool) Selector {
	key := nestedSelectorKey{sel, ctx.namespaces.cacheKey(), ctx.resistDefaultNamespace && atEnd}
	if s, ok := nestedSelectorCache.Load(key); ok {
		return s.(Selector)
	}
	s := parseNestedSelectorUncached(sel, ctx.namespaces, key.resist)
	storeNestedParse(key, s)
	return s
}

// parseNestedSelectorUncached is parseNestedSelector's parse. A branch
// that names an undeclared namespace prefix is invalid: it comes back with
// no compound, which matches no element, as a forgiving list drops it (an
// unforgiving list with one never reaches the matcher,
// Selector.resolveNamespaces).
func parseNestedSelectorUncached(sel string, namespaces *sheetNamespaces, resist bool) Selector {
	s := ParseSelector(sel)
	if namespaces != nil && !s.resolveNamespaces(namespaces, resist, false) {
		return Selector{Raw: s.Raw}
	}
	return s
}

// nestedSelectorKey is what a parseNestedSelector parse depends on:
// namespaces is sheetNamespaces.cacheKey.
type nestedSelectorKey struct {
	sel, namespaces string
	resist          bool
}

// nestedArgument is a functional pseudo-class argument (:is/:where/:not)
// parsed into its branches, whether a branch has one of the pseudo-elements
// matchesIsLike voids the whole list for (containsPseudoElementArg),
// whether a branch names any pseudo-element, and whether a branch is
// invalid (it has no compound), which only a forgiving list survives.
type nestedArgument struct {
	branches           []Selector
	hasPseudoElement   bool
	namesPseudoElement bool
	hasInvalidBranch   bool
}

// nestedArgumentKey is what a parseNestedArgument parse depends on.
type nestedArgumentKey struct {
	arg, namespaces string
	resist          bool
}

// parseNestedArgument parses a functional pseudo-class argument into its
// branches (parseNestedSelectorList), cached whole so a match allocates
// nothing once the argument has been seen.
func parseNestedArgument(arg string, ctx matchContext) nestedArgument {
	key := nestedArgumentKey{arg, ctx.namespaces.cacheKey(), ctx.resistDefaultNamespace}
	if a, ok := nestedSelectorCache.Load(key); ok {
		return a.(nestedArgument)
	}
	branches := SplitTopLevelCommas(arg)
	a := nestedArgument{hasPseudoElement: containsPseudoElementArg(branches)}
	// The branches are parsed uncached: the argument is cached whole.
	for i, sel := range branches {
		if sel != "" {
			branch := parseNestedSelectorUncached(sel, ctx.namespaces, ctx.resistDefaultNamespace && i == len(branches)-1)
			a.namesPseudoElement = a.namesPseudoElement || branch.namesPseudoElement()
			a.hasInvalidBranch = a.hasInvalidBranch || len(branch.Parts) == 0
			a.branches = append(a.branches, branch)
		}
	}
	storeNestedParse(key, a)
	return a
}

// nestedSelectorCache holds parseNestedSelector's, parseNestedArgument's and
// parseHasArgument's parses (a sync.Map keyed by nestedSelectorKey,
// nestedArgumentKey or hasArgumentKey, whose types keep one's entries from
// another's); the cascade matches from several goroutines. Parses are only
// read.
var nestedSelectorCache sync.Map

// storeNestedParse caches a parse unless the cache is full.
func storeNestedParse(key, parse any) {
	if nestedSelectorCacheSize.Load() < maxNestedSelectorCacheSize && nestedSelectorCacheSize.Add(1) <= maxNestedSelectorCacheSize {
		nestedSelectorCache.Store(key, parse)
	}
}

// nestedSelectorCacheSize counts parses offered to nestedSelectorCache,
// which stops growing at maxNestedSelectorCacheSize entries: the cache
// lives as long as the process, and its keys come from documents.
var nestedSelectorCacheSize atomic.Int64

const maxNestedSelectorCacheSize = 1 << 14

// parseNestedSelectorList parses the comma branches of a functional
// pseudo-class argument with parseNestedSelector, skipping empty branches.
// atEnd is judged against the unfiltered list, so only the argument's last
// branch can take the subject exemption. No Blink analog: Blink parses the
// list once (ConsumeNestedSelectorList / ConsumeForgivingNestedSelectorList),
// louis14 re-parses argument strings at match time.
func parseNestedSelectorList(selectors []string, ctx matchContext) []Selector {
	parsed := make([]Selector, 0, len(selectors))
	for i, sel := range selectors {
		sel = trimCSSSpace(sel)
		if sel == "" {
			continue
		}
		parsed = append(parsed, parseNestedSelector(sel, ctx, i == len(selectors)-1))
	}
	return parsed
}

// matchesSelectorCtx is MatchesSelector with an explicit match context, used
// by functional pseudo-classes (:is/:where/:not/:nth-child(of)/:has) that must
// propagate (or change) the context when re-entering the matcher.
func matchesSelectorCtx(node *html.Node, selector Selector, ctx matchContext) bool {
	if node.Type != html.ElementNode {
		return false
	}

	// Handle complex selector (with multiple parts and combinators)
	if len(selector.Parts) == 0 {
		return false
	}

	if selector.slotted != "" {
		if node = matchesSlotted(node, selector.slotted, ctx); node == nil {
			return false
		}
		ctx.visitedDisallowed = true
	}

	if selector.part != nil {
		if node = matchesPart(node, &selector, ctx); node == nil {
			return false
		}
		ctx.visitedDisallowed = true
	}

	// Start matching from the rightmost part (the target element)
	return matchesCompoundSelector(node, selector, len(selector.Parts)-1, ctx)
}

// matchesCompoundSelector checks if the node matches the selector at the given part index
// and all ancestor requirements
func matchesCompoundSelector(node *html.Node, selector Selector, partIndex int, ctx matchContext) bool {
	// Match the current part against the node
	if !matchesSelectorPart(node, selector.Parts[partIndex], ctx) {
		return false
	}

	// If this is the first part, we're done
	if partIndex == 0 {
		return true
	}

	// Check the combinator with the previous part
	combinator := selector.Combinators[partIndex-1]
	prevPartIndex := partIndex - 1

	// SelectorChecker::MatchForRelation (core/css/selector_checker.cc:
	// 1084-1089 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	ctx.visitedDisallowed = ctx.visitedDisallowed || isHyperlink(node) ||
		(combinator != DescendantCombinator && combinator != ChildCombinator)

	switch combinator {
	case DescendantCombinator:
		// Match any ancestor
		return matchesAncestor(node, selector, prevPartIndex, ctx)

	case ChildCombinator:
		// Match direct parent only
		if parent := parentElement(node, ctx.treeScope); parent != nil {
			return matchesCompoundSelector(parent, selector, prevPartIndex, ctx)
		}
		return false

	case AdjacentSiblingCombinator:
		// Match immediate previous sibling
		prevSibling := previousSiblingElement(node, ctx.treeScope, ctx.walksFor(&selector))
		if prevSibling != nil {
			return matchesCompoundSelector(prevSibling, selector, prevPartIndex, ctx)
		}
		return false

	case GeneralSiblingCombinator:
		// Match any previous sibling
		return matchesPreviousSibling(node, selector, prevPartIndex, ctx)
	}

	return false
}

// matchesSelectorPart checks if a node matches a single selector part
func matchesSelectorPart(node *html.Node, part SelectorPart, ctx matchContext) bool {
	// The host of the shadow tree the selector is in is featureless
	// (SelectorChecker::CheckOne, core/css/selector_checker.cc:1497-1504 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if isAtShadowHost(node, ctx.treeScope) {
		return matchShadowHostCompound(node, part, ctx) == featurelessMatches
	}
	// Match the type / universal selector: local name, then namespace
	// ("" = any). Mirrors Blink MatchesTagName / MatchesUniversalTagName
	// (core/css/selector_checker.cc:147-177 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520). Blink's LocalNameUpper
	// fallback for non-HTML elements in HTML documents (:152-162) is implicit
	// here: the HTML tokenizer and parseSelectorPart both lowercase names.
	if part.Element != "" && part.Element != "*" {
		if node.LocalName() != part.Element {
			return false
		}
	}
	if part.NamespaceURI != "" && node.NamespaceURI() != part.NamespaceURI {
		return false
	}

	// Match ID
	if part.ID != "" {
		if id, ok := node.GetAttribute("id"); !ok || id != part.ID {
			return false
		}
	}

	// Match classes
	if len(part.Classes) > 0 {
		classAttr, ok := node.GetAttribute("class")
		if !ok {
			return false
		}
		nodeClasses := strings.Split(classAttr, " ")
		for _, requiredClass := range part.Classes {
			found := false
			for _, nodeClass := range nodeClasses {
				if strings.TrimSpace(nodeClass) == requiredClass {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}

	// Match attributes
	for _, attrSel := range part.Attributes {
		if !matchesAttributeSelector(node, attrSel) {
			return false
		}
	}

	// Pseudo-classes
	for _, pc := range part.PseudoClasses {
		if !matchesPseudoClass(node, pc, ctx) {
			return false
		}
	}

	return true
}

// matchesAttributeSelector checks if a node matches an attribute selector
func matchesAttributeSelector(node *html.Node, attr AttributeSelector) bool {
	value, ok := node.GetAttribute(attr.Name)
	if !ok {
		return false
	}

	// If no operator, just check existence
	if attr.Operator == "" {
		return true
	}

	switch attr.Operator {
	case "=":
		// Exact match
		return value == attr.Value
	case "^=":
		// Starts with
		return strings.HasPrefix(value, attr.Value)
	case "$=":
		// Ends with
		return strings.HasSuffix(value, attr.Value)
	case "*=":
		// Contains
		return strings.Contains(value, attr.Value)
	case "~=":
		// Word match (whitespace-separated)
		words := strings.Fields(value)
		for _, word := range words {
			if word == attr.Value {
				return true
			}
		}
		return false
	case "|=":
		// Language prefix (starts with value or value-)
		return value == attr.Value || strings.HasPrefix(value, attr.Value+"-")
	}

	return false
}

// matchesAncestor checks if any ancestor matches the selector part
func matchesAncestor(node *html.Node, selector Selector, partIndex int, ctx matchContext) bool {
	for ancestor := parentElement(node, ctx.treeScope); ancestor != nil; ancestor = parentElement(ancestor, ctx.treeScope) {
		if matchesCompoundSelector(ancestor, selector, partIndex, ctx) {
			return true
		}
		if isHyperlink(ancestor) {
			ctx.visitedDisallowed = true
		}
	}
	return false
}

// matchesPreviousSibling checks if any previous sibling matches the selector part
func matchesPreviousSibling(node *html.Node, selector Selector, partIndex int, ctx matchContext) bool {
	// PreviousSiblingElement (selector_checker.cc:409-415 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the host of the scope's
	// tree has no sibling.
	if isAtShadowHost(node, ctx.treeScope) || node.Parent == nil {
		return false
	}
	// The compounds of a relative selector follow the :has() anchor
	// element, and its walks are recorded.
	relative := selector.isRelative()
	walks := ctx.walksFor(&selector)
	walk := siblingWalk{node.Parent, partIndex}
	start, failed := walks.indexOf(node)-1, -1
	if through, ok := walks.failedThrough(walk); ok {
		failed = through
	}
	siblings := node.Parent.Children
	for i := start; i > failed; i-- {
		if siblings[i].Type == html.ElementNode && matchesCompoundSelector(siblings[i], selector, partIndex, ctx) {
			return true
		}
		if relative && siblings[i] == ctx.relativeAnchor {
			break
		}
	}
	if start > failed {
		walks.setFailedThrough(walk, start)
	}
	return false
}

// matchesPseudoClass checks if a node matches a given pseudo-class.
func matchesPseudoClass(node *html.Node, pc string, ctx matchContext) bool {
	switch {
	case pc == "first-child":
		return isNthChild(node, 1)
	case pc == "last-child":
		return isLastChild(node)
	case pc == "only-child":
		return isNthChild(node, 1) && isLastChild(node)
	case pc == "root":
		return isRootElement(node)
	case pc == "empty":
		return len(node.Children) == 0
	case strings.HasPrefix(pc, "nth-child("):
		arg := functionalPseudoArg(pc, "nth-child(")
		anb, ofSel, hasOf := splitNthChildArg(arg)
		if hasOf {
			return matchesNthChildOf(node, anb, ofSel, false, ctx)
		}
		return matchesNthChild(node, anb)
	case strings.HasPrefix(pc, "not("):
		// kPseudoNot dispatch, core/css/selector_checker.cc:2310-2311 @
		// d4ecdfed88f962439247c2ad36b8fe47805b1520.
		return checkPseudoNot(node, functionalPseudoArg(pc, "not("), ctx)
	case pc == "hover", pc == "active":
		// Dynamic pseudo-classes never match in a static renderer
		return false
	case pc == "focus":
		// Mirrors Blink's SelectorChecker::CheckPseudoFocus, which consults
		// the per-Element IsFocused bit maintained by
		// Document::SetFocusedElement. louis14 sets that bit via the JS
		// Element.focus() binding in pkg/js/dom.go.
		return node.IsFocused
	case pc == "visited":
		// :visited reflects browsing history, which a static renderer has no
		// general model for — so an arbitrary link is treated as unvisited.
		// But a hyperlink with an *empty* href is defined to resolve to the
		// current document's own URL, which is unconditionally in history
		// whenever that document is being rendered. So `<a href="">` always
		// matches :visited; this is exact, not a heuristic. A fragment href
		// ("#name") resolves to current-URL-plus-fragment — a distinct URL
		// that a reftest run did not navigate to — so it stays unvisited.
		//
		// Privacy carve-out (CSS Selectors 4 §6.6.1.1): inside :has(),
		// :visited must NEVER match, to deny a history side channel. Mirrors
		// Blink SelectorChecker's has-context, which forces the visited bit
		// off when checking the :has() argument (@ 4883d11fef4a).
		if ctx.visitedDisallowed {
			return false
		}
		return isVisitedLink(node)
	case pc == "focus-visible":
		return MatchesFocusVisible(node)
	case pc == "focus-within":
		// Mirrors Blink's SelectorChecker::CheckPseudoFocusWithin, which
		// consults the per-Element HasFocusWithin bit maintained by
		// Document::SetFocusedElement walking up from the focused element.
		// louis14 sets that bit via the JS Element.focus() binding which
		// calls Document.SetFocusedElement.
		return node.HasFocusWithin
	case pc == "target":
		// :target matches element with matching URL fragment — not available in static renderer
		return false
	case pc == "placeholder-shown":
		// :placeholder-shown matches an <input> or <textarea> whose effective
		// "show placeholder" flag is set: the element accepts placeholder, has
		// a non-empty `placeholder` attribute, and the current value is empty.
		// Per HTML "the placeholder IDL attribute" and CSS Selectors 4 §6.4.
		// Mirrors Blink core/html/forms/html_input_element.cc::
		// ShouldShowPlaceholder @ 4883d11fef4a.
		return matchesPlaceholderShown(node)
	case pc == "required":
		// :required matches input/select/textarea with the `required` attribute.
		// Per CSS Selectors 4 §6.5 and HTML form-control validity. Mirrors
		// Blink core/html/forms/html_form_control_element.cc::IsRequiredFormControl
		// @ 4883d11fef4a.
		return canBeRequired(node) && hasAttribute(node, "required")
	case pc == "optional":
		// :optional is the negation of :required, restricted to controls that
		// can have a required state. CSS Selectors 4 §6.5.
		return canBeRequired(node) && !hasAttribute(node, "required")
	case pc == "read-write":
		// :read-write matches a user-editable control. For an <input> or
		// <textarea>, that means not disabled and not readonly (and for input,
		// a type that supports text editing). For contenteditable elements,
		// see the contenteditable branch. CSS Selectors 4 §6.6.
		return matchesReadWrite(node)
	case pc == "read-only":
		// :read-only matches anything that is not :read-write. Per spec,
		// elements that cannot be either are :read-only by default.
		return !matchesReadWrite(node)
	case pc == "autofill", pc == "-webkit-autofill":
		// Autofill state: never applies in static renderer
		return false
	case pc == "paused", pc == "playing":
		// Animation state pseudo-classes: not applicable in static renderer
		return false
	case pc == "muted", pc == "volume-locked":
		// Media element state: not applicable in static renderer
		return false
	case pc == "local-link":
		// :local-link matches anchors linking to current page — can't determine in static render
		return false
	case pc == "any-link", pc == "-webkit-any-link":
		// :any-link matches <a>, <area>, <link> elements that have an href
		// attribute — the union of :link and :visited, with no visitedness or
		// privacy distinction.
		return isHyperlink(node)
	case pc == relativeAnchorPseudo:
		// selector_checker.cc:3220-3222 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
		return node == ctx.relativeAnchor
	case pc == "scope", pc == nestingParentPseudo:
		// SelectorChecker::CheckPseudoScope (selector_checker.cc:3650-3659
		// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the scoping root, or
		// the root element when the scope is the document.
		if ctx.scope != nil {
			return node == ctx.scope
		}
		return isRootElement(node)
	case pc == "link":
		// Per CSS Selectors 4 §6.6.1, `:link` matches a non-visited hyperlink
		// and `:visited` matches a visited one — they are mutually exclusive
		// in general matching, keyed on the link's visitedness. §6.6.1.1
		// carves out a privacy exception for `:has()`: inside `:has()`,
		// `:link` must match ANY hyperlink and `:visited` must never match
		// (to avoid history-leak side channels). Mirrors Blink
		// SelectorChecker's has-context forcing :link to match all links
		// (@ 4883d11fef4a).
		href, isLink := hyperlinkHref(node)
		if !isLink {
			return false
		}
		if ctx.visitedDisallowed {
			return true
		}
		// General matching: :link is the negation of :visited over links —
		// matches an UNvisited hyperlink (one whose href is not empty).
		return strings.TrimSpace(href) != ""
	case strings.HasPrefix(pc, "is("):
		// :is() matches if ANY selector in the comma-separated list matches.
		// Per CSS Selectors 4 §3.7, pseudo-elements are not allowed inside
		// :is(); a branch containing one is invalid. Per CSS Nesting spec,
		// when nesting expansion produces an :is() that contains a pseudo-
		// element argument, the resulting selector is contextually invalid
		// for element matching. We apply the same rule to authored :is()
		// containing a pseudo-element (matches Blink behavior for tests like
		// `:is(*, ::before) *`).
		arg := functionalPseudoArg(pc, "is(")
		return matchesIsLike(node, arg, ctx)
	case strings.HasPrefix(pc, "where("):
		// :where() is identical to :is() but with zero specificity. Same
		// contextual-invalidation rule applies for pseudo-element arguments.
		arg := functionalPseudoArg(pc, "where(")
		return matchesIsLike(node, arg, ctx)
	case strings.HasPrefix(pc, "has("):
		arg := functionalPseudoArg(pc, "has(")
		// Per CSS Selectors 4 §17.1.4 and CSSWG resolution
		// (https://github.com/w3c/csswg-drafts/issues/9600), :has() inside
		// :has() is invalid — the whole selector matches nothing. Detect
		// this at the matcher (rather than the parser) so nesting
		// expansion (which can produce :has(> :is(... :has(...) ...)))
		// is handled uniformly with author-written nested :has(). Mirrors
		// Blink's CSSSelectorParser::RestrictedWhere / has-pseudo gating
		// at 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
		if containsHas(arg) {
			return false
		}
		return matchesHas(node, arg, ctx, false)
	case pc == "first-of-type":
		return nthOfTypeIndex(node) == 1
	case pc == "last-of-type":
		return nthOfTypeIndex(node) == countOfType(node)
	case pc == "only-of-type":
		return countOfType(node) == 1
	case strings.HasPrefix(pc, "nth-of-type("):
		arg := functionalPseudoArg(pc, "nth-of-type(")
		return matchesAnPlusB(nthOfTypeIndex(node), arg)
	case strings.HasPrefix(pc, "nth-last-of-type("):
		arg := functionalPseudoArg(pc, "nth-last-of-type(")
		posFromEnd := countOfType(node) - nthOfTypeIndex(node) + 1
		return matchesAnPlusB(posFromEnd, arg)
	case strings.HasPrefix(pc, "nth-last-child("):
		arg := functionalPseudoArg(pc, "nth-last-child(")
		anb, ofSel, hasOf := splitNthChildArg(arg)
		if hasOf {
			return matchesNthChildOf(node, anb, ofSel, true, ctx)
		}
		posFromEnd := totalElementChildren(node) - nthChildIndex(node) + 1
		return matchesAnPlusB(posFromEnd, anb)
	case pc == "enabled":
		return isFormElement(node) && !hasAttribute(node, "disabled")
	case pc == "disabled":
		return isFormElement(node) && hasAttribute(node, "disabled")
	case pc == "checked":
		// SelectorChecker's kPseudoChecked (core/css/selector_checker.cc:
		// 2838-2866 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2849-2877 @
		// feb46ee808abee961e9321277b70b55697d3f8ad). <option>'s
		// selectedness is not ported.
		return node.ShouldAppearChecked() && !node.ShouldAppearIndeterminate()
	case pc == "indeterminate":
		return node.ShouldAppearIndeterminate()
	case strings.HasPrefix(pc, "dir(") && strings.HasSuffix(pc, ")"):
		// :dir(ltr) / :dir(rtl) matches if the element's directionality
		// matches the argument. Per Selectors 4 §15, directionality follows
		// the HTML "directionality of an element" algorithm.
		//
		// elementDirectionality resolves it. Any value other than ltr/rtl on
		// the pseudo-class argument never matches (per the spec).
		arg := strings.ToLower(strings.TrimSpace(functionalPseudoArg(pc, "dir(")))
		switch arg {
		case "ltr":
			return elementDirectionality(node) == DirectionLTR
		case "rtl":
			return elementDirectionality(node) == DirectionRTL
		default:
			return false
		}
	default:
		return false
	}
}

// hyperlinkHref reports whether node is an HTML hyperlink — an <a>, <area>, or
// <link> element carrying an `href` attribute — and, if so, returns its href
// value. The single source of truth for "what is a link"; isHyperlink and
// isVisitedLink (and the :link arm) all build on it so the TagName switch and
// attribute lookup happen exactly once per query. Mirrors Blink's
// Element::IsLink (core/dom/element.cc @ 4883d11fef4a).
func hyperlinkHref(node *html.Node) (href string, isLink bool) {
	switch node.TagName {
	case "a", "area", "link":
		return node.GetAttribute("href")
	}
	return "", false
}

// isHyperlink reports whether node is an <a>/<area>/<link> with an href —
// the set matched by :any-link and the domain over which :link / :visited
// partition.
func isHyperlink(node *html.Node) bool {
	_, isLink := hyperlinkHref(node)
	return isLink
}

// isVisitedLink reports whether node is a hyperlink louis14 treats as visited.
// A static renderer has no general browsing-history model, so an arbitrary
// link is unvisited. The one exact case: a hyperlink with an *empty* href
// resolves to the current document's own URL, which is unconditionally in
// history while that document is being rendered — so `<a href="">` is visited.
// A fragment href ("#name") resolves to a distinct URL the reftest run never
// navigated to, so it stays unvisited.
func isVisitedLink(node *html.Node) bool {
	href, isLink := hyperlinkHref(node)
	return isLink && strings.TrimSpace(href) == ""
}

// toValidDirValue returns the dir keyword ("ltr", "rtl" or "auto") that dir
// spells exactly, ASCII case-insensitively and untrimmed, or "" for an
// invalid value (ToValidDirValue / IsValidDirAttribute,
// core/html/html_element.cc:357-361, 3620-3634 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func toValidDirValue(dir string) string {
	for _, kw := range [...]string{"ltr", "rtl", "auto"} {
		if strings.EqualFold(dir, kw) {
			return kw
		}
	}
	return ""
}

// elementDirectionality returns the element's directionality as Blink
// caches it (Element::CachedDirectionality, which :dir() reads,
// core/css/selector_checker.cc:2997 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), following the HTML
// "directionality of an element" algorithm
// (https://html.spec.whatwg.org/#the-directionality):
//
//  1. An HTML element with dir=ltr or dir=rtl has that directionality.
//  2. An HTML element in the auto state (hasDirectionAuto) has that of the
//     first strong character autoDirectionality finds, and ltr when it
//     finds none, whatever its ancestors are
//     (HTMLElement::CalculateAndAdjustAutoDirectionality,
//     core/html/html_element.cc:3690-3716 @ a9f50e52).
//  3. Any other element takes its parent's, ltr with no parent: an HTML
//     element with no valid dir, and every element of another namespace,
//     whose dir attribute sets no directionality
//     (HTMLElement::ElementAffectsDirectionality and
//     ElementInheritsDirectionality, core/html/html_element.cc:3662-3669,
//     core/html/html_element.h:185-187 @ a9f50e52; OnDirAttrChanged is
//     HTMLElement's, core/html/html_element.cc:4181-4241 @ a9f50e52).
//
// The parent of the child of a shadow root is the host: the search goes
// along parent nodes and from a shadow root to its host, so an element
// assigned to a slot takes its own parent's directionality and not the
// slot's (Element::ParentDirectionality, core/dom/element.cc:6260-6271 @
// a9f50e52).
//
// Not ported: an <input type=tel> with no valid dir does not inherit
// (ElementAffectsDirectionality), and a text control in the auto state reads
// its value and not its text (ResolveAutoDirectionality,
// core/dom/element.cc:6417-6420 @ a9f50e52). Nor the per-element cache and
// invalidation graph Blink keeps: louis14 recomputes per :dir() query, which
// is O(descendants) per match.
func elementDirectionality(node *html.Node) Direction {
	for n := node; n != nil; n = n.ParentOrShadowHostNode() {
		if !isHTMLElement(n) {
			continue
		}
		switch dir := readDirAttr(n).value; {
		case dir == "ltr":
			return DirectionLTR
		case dir == "rtl":
			return DirectionRTL
		case hasDirectionAuto(n, dir):
			// ltr when no strong character is found.
			direction, _ := autoDirectionality(n)
			return direction
		}
		// No valid dir: the parent's directionality.
	}
	return DirectionLTR
}

// isHTMLElement reports whether n is an element in the HTML namespace
// (Node::IsHTMLElement, core/dom/node.h:414-416 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isHTMLElement(n *html.Node) bool {
	return n.Type == html.ElementNode && n.NamespaceURI() == html.XHTMLNamespaceURI
}

// hasDirectionAuto reports whether n, an HTML element whose valid dir
// keyword is dir, is in the auto state: dir=auto, or a <bdi> with no valid
// dir (HTMLElement::HasDirectionAuto, core/html/html_element.cc:3671-3677 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasDirectionAuto(n *html.Node, dir string) bool {
	return dir == "auto" || (dir == "" && n.TagName == "bdi")
}

// autoDirectionality scans the element's descendant text content for the
// first character with a strong Unicode bidi class (L, R, or AL) and returns
// the corresponding direction. Per HTML "auto directionality" algorithm
// (https://html.spec.whatwg.org/#auto-directionality), descendant subtrees
// rooted at an HTML `bdi`, `script`, `style` or `textarea` element, or at an
// HTML element that itself has a valid `dir` attribute, are skipped. An
// element of another namespace is no boundary, whatever its name and its
// dir, and neither is an invalid dir: their text counts. Returns
// (ltr, false) if no strong character is found; elementDirectionality takes
// that ltr.
//
// A slot of a shadow tree found on the way ends the search with the
// directionality of the host, and when root is such a slot with assigned
// nodes, the search is in those and not in its children.
//
// Mirrors Blink's Element::ResolveAutoDirectionality (core/dom/element.cc:
// 6416-6507 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Uses
// golang.org/x/text/unicode/bidi for the class lookup.
func autoDirectionality(root *html.Node) (Direction, bool) {
	// includeInTraversal is the lambda of that name in
	// ResolveAutoDirectionality (core/dom/element.cc:6422-6442 @ a9f50e52):
	// its HasTagName tests are of HTML names, and it reads dir on an HTML
	// element only.
	includeInTraversal := func(n *html.Node) bool {
		if !isHTMLElement(n) {
			return true
		}
		switch n.TagName {
		case "bdi", "script", "style", "textarea":
			return false
		}
		return readDirAttr(n).value == ""
	}
	var walk func(n *html.Node, isRoot bool) (Direction, bool)
	walk = func(n *html.Node, isRoot bool) (Direction, bool) {
		if n.Type == html.TextNode {
			for _, r := range n.Text {
				props, _ := xbidi.LookupRune(r)
				switch props.Class() {
				case xbidi.L:
					return DirectionLTR, true
				case xbidi.R, xbidi.AL:
					return DirectionRTL, true
				}
			}
			return DirectionLTR, false
		}
		if n.Type != html.ElementNode {
			return DirectionLTR, false
		}
		if !isRoot {
			if !includeInTraversal(n) {
				return DirectionLTR, false
			}
			if n.SupportsAssignment() {
				return elementDirectionality(n.OwnerShadowHost()), true
			}
		}
		for _, c := range n.Children {
			if dir, found := walk(c, false); found {
				return dir, true
			}
		}
		return DirectionLTR, false
	}
	if assigned := root.AssignedNodes(); len(assigned) > 0 {
		for _, slotted := range assigned {
			if !includeInTraversal(slotted) {
				continue
			}
			// An assigned element is the root of its own search.
			if dir, found := walk(slotted, true); found {
				return dir, true
			}
		}
		return DirectionLTR, false
	}
	return walk(root, true)
}

// isNthChild returns true if the node is the nth element child (1-based).
func isNthChild(node *html.Node, n int) bool {
	if node.Parent == nil {
		return n == 1
	}
	count := 0
	for _, c := range node.Parent.Children {
		if c.Type == html.ElementNode {
			count++
			if c == node {
				return count == n
			}
		}
	}
	return false
}

// isLastChild returns true if the node is the last element child.
func isLastChild(node *html.Node) bool {
	if node.Parent == nil {
		return true
	}
	for i := len(node.Parent.Children) - 1; i >= 0; i-- {
		c := node.Parent.Children[i]
		if c.Type == html.ElementNode {
			return c == node
		}
	}
	return false
}

// matchesNthChild checks the An+B formula.
func matchesNthChild(node *html.Node, arg string) bool {
	arg = strings.TrimSpace(arg)

	if arg == "odd" {
		return nthChildIndex(node)%2 == 1
	}
	if arg == "even" {
		return nthChildIndex(node)%2 == 0
	}

	// Parse An+B; invalid arguments drop the selector (no element matches).
	a, b, ok := parseAnPlusBValid(arg)
	if !ok {
		return false
	}
	idx := nthChildIndex(node)
	if a == 0 {
		return idx == b
	}
	// Check if (idx - b) is divisible by a and non-negative
	diff := idx - b
	if a > 0 {
		return diff >= 0 && diff%a == 0
	}
	// a < 0: match when diff <= 0 and divisible
	return diff <= 0 && diff%a == 0
}

// splitNthChildArg parses a :nth-child / :nth-last-child argument into the
// An+B portion and the optional ` of <complex-selector-list>` portion, per
// CSS Selectors 4 §6.6.1. Mirrors the parser branch in Blink's
// CSSSelectorParser::ConsumeNth() at third_party/blink/renderer/core/css/
// parser/css_selector_parser.cc @ 4883d11fef4a, which extracts an optional
// selector_list payload on the pseudo-class CSSSelector.
//
// The `of` keyword is a CSS identifier token, so the split must respect
// token boundaries: an `of` that is part of a longer identifier (e.g.
// `software`) is NOT the keyword, but `of.x`, `of[x]`, `of#x`, `of:x` and
// `of *` are all valid splits because `.`/`[`/`#`/`:`/whitespace ends the
// identifier. The boundary before `of` must be whitespace or one of the
// An+B terminators (digit/`n`/`+`/`-`) because the only legal token
// preceding `of` per the grammar is a complete <an+b>.
//
// Returns (anPlusB, ofSelectorList, hasOf). When hasOf is false, ofSelectorList
// is empty and the caller should run the existing An+B-only path.
func splitNthChildArg(arg string) (string, string, bool) {
	of := -1
	walkTopLevel(arg, func(i int) bool {
		// Match the keyword `of` at this position. The character before must
		// be whitespace (StripComments emits a space and authors write
		// `2n+1 of`); the character after must end the identifier
		// (whitespace or a selector-start char; a bare trailing `of` is
		// malformed).
		if i == 0 || i+2 >= len(arg) || !strings.EqualFold(arg[i:i+2], "of") {
			return true
		}
		if !isCSSWhitespace(arg[i-1]) || !isNthOfRightBoundary(arg[i+2]) {
			return true
		}
		of = i
		return false
	})
	if of < 0 {
		return arg, "", false
	}
	anb := trimCSSSpace(arg[:of])
	ofSel := trimCSSSpace(arg[of+2:])
	if anb == "" || ofSel == "" {
		return arg, "", false
	}
	return anb, ofSel, true
}

// isNthOfRightBoundary reports whether ch can legally follow the `of`
// keyword in `:nth-child(An+B of S)`. CSS Syntax §4 ends an identifier on
// whitespace OR any non-ident code point; the legal selector-start
// characters after `of` are whitespace and any selector token start
// (`.`/`#`/`[`/`:`/`*`/alpha/`(`).
func isNthOfRightBoundary(ch byte) bool {
	switch ch {
	case ' ', '\t', '\n', '\f', '\r':
		return true
	case '.', '#', '[', ':', '*', '(':
		return true
	}
	// Alpha — start of a tag-name selector like `target`.
	if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') {
		return true
	}
	return false
}

// matchesNthChildOf implements `:nth-child(An+B of S)` and
// `:nth-last-child(An+B of S)` per CSS Selectors 4 §6.6.1. Mirrors Blink's
// SelectorChecker::CheckPseudoNthChild() at third_party/blink/renderer/core/
// css/selector_checker.cc @ 4883d11fef4a, which filters siblings by S
// BEFORE computing the index, rather than post-filtering the candidate.
//
// Semantics:
//  1. The candidate node must itself match the selector list S.
//  2. Among its element siblings, only those matching S contribute to the
//     index count. The candidate's 1-based position in that filtered list
//     (from start for nth-child, from end for nth-last-child) is checked
//     against An+B.
//
// S is a comma-separated complex-selector-list; a sibling matches S if it
// matches ANY branch. Pseudo-elements in S are disallowed by the grammar;
// any branch containing one is treated as a parse error (the branch never
// matches) — Blink's CSSSelectorParser rejects them at parse time, which
// has the same effect.
func matchesNthChildOf(node *html.Node, anb, ofSel string, fromEnd bool, ctx matchContext) bool {
	branches := SplitTopLevelCommas(ofSel)
	for i, b := range branches {
		// Per spec, pseudo-elements are not allowed inside the `of` list.
		// A branch containing one never matches anything; blanking it (rather
		// than dropping it) keeps the last-branch position for atEnd.
		if containsPseudoElementArg([]string{b}) {
			branches[i] = ""
		}
	}
	parsedBranches := parseNestedSelectorList(branches, ctx)
	if len(parsedBranches) == 0 {
		return false
	}
	// Candidate must itself match S.
	if !matchesAnyInList(node, parsedBranches, ctx) {
		return false
	}
	if node.Parent == nil {
		return matchesAnPlusB(1, anb)
	}
	// Collect filtered siblings in tree order, find candidate's position.
	pos := 0
	count := 0
	for _, c := range node.Parent.Children {
		if c.Type != html.ElementNode {
			continue
		}
		if !matchesAnyInList(c, parsedBranches, ctx) {
			continue
		}
		count++
		if c == node {
			pos = count
		}
	}
	if pos == 0 {
		return false
	}
	idx := pos
	if fromEnd {
		idx = count - pos + 1
	}
	return matchesAnPlusB(idx, anb)
}

// matchesAnyInList reports whether node matches any of the parsed complex
// selectors. Each branch is matched as a full complex selector (combinators
// resolved by walking ancestors/siblings), not just the rightmost compound.
// Mirrors Blink SelectorChecker::MatchesAnyInList, which runs MatchSelector
// on every branch of the list (core/css/selector_checker.cc:1573-1594, :875 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520) and backs :is/:where/:any
// (:2519-2522) and :not (:1567-1571). Its is_sub_selector /
// in_nested_complex_selector / pseudo_id settings have no louis14
// counterpart in matchContext.
func matchesAnyInList(node *html.Node, branches []Selector, ctx matchContext) bool {
	for i := range branches {
		// A branch naming a pseudo-element matches no element: Blink fails
		// its parse (pseudo-elements are disallowed in these arguments,
		// CSSSelectorParser::ConsumePseudo, css_selector_parser.cc:
		// 1632-1635 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if !branches[i].namesPseudoElement() && matchesSelectorCtx(node, branches[i], ctx) {
			return true
		}
	}
	return false
}

// nthChildIndex returns the 1-based index of node among element siblings.
func nthChildIndex(node *html.Node) int {
	if node.Parent == nil {
		return 1
	}
	count := 0
	for _, c := range node.Parent.Children {
		if c.Type == html.ElementNode {
			count++
			if c == node {
				return count
			}
		}
	}
	return 0
}

// parseAnPlusB parses an An+B expression like "2n+1", "3n", "5", "-n+3".
// parseAnPlusB parses an An+B production per CSS Syntax §3 / Selectors 4 §6.6.1.
// Returns (a, b, ok). When ok is false, the argument is not a valid An+B
// expression and the caller should treat the surrounding pseudo-class as a
// non-match (per the CSS error-recovery rule: an invalid selector is dropped).
// Mirrors Blink's CSSSelectorParser::ConsumeANPlusB @ 4883d11fef4a.
//
// Per the grammar, the only whitespace permitted is around the `+` / `-`
// joining the A-part dimension to the B-part integer — i.e. `An + B` or
// `An - B`. Whitespace BETWEEN the A coefficient and `n` (e.g. `1 n`) or
// inside the dimension is a parse error because A-and-n must form a single
// dimension token (`1n`, `2n`, `-n`). The strict check below tokenises
// around the central `+`/`-` separator before collapsing internal whitespace.
//
// Examples: "1" → (0, 1, true), "n" → (1, 0, true), "2n+1" → (2, 1, true),
// "-n+3" → (-1, 3, true), "1 n" → (_, _, false), "1 of" → (_, _, false).
func parseAnPlusBValid(s string) (a, b int, ok bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, 0, false
	}

	// Split the input into the A-part (dimension/identifier containing 'n')
	// and the B-part (integer), joined by `+` or `-` with optional whitespace
	// around the operator. CSS Syntax §4 tokenisation: the operator must be
	// surrounded by whitespace if it follows a dimension (`2n+1` is a single
	// dimension+signed-integer; `2n + 1` is dimension, ws, +, ws, integer).
	// Both forms parse to the same An+B value.
	aPart := s
	bPart := ""
	bSign := 1
	// Search for a `+`/`-` that joins the parts. Skip a leading sign on the
	// whole expression (e.g. `-n+3`).
	for i := 1; i < len(s); i++ {
		ch := s[i]
		if ch != '+' && ch != '-' {
			continue
		}
		// The operator must be preceded by `n`, an `n`+whitespace, or a digit
		// run (the An dimension can be just `n` with no leading number).
		left := strings.TrimRight(s[:i], " \t")
		if left == "" {
			continue
		}
		last := left[len(left)-1]
		if last != 'n' && last != 'N' {
			continue
		}
		aPart = left
		if ch == '-' {
			bSign = -1
		}
		bPart = strings.TrimLeft(s[i+1:], " \t")
		break
	}

	// The A-part must end in 'n' / 'N' to introduce the coefficient, OR be
	// just an integer (no n) — the B-only form.
	if strings.IndexAny(aPart, " \t") >= 0 {
		// Whitespace inside the A-part (e.g. "1 n") is invalid: the dimension
		// token must be contiguous.
		return 0, 0, false
	}

	nIdx := strings.IndexAny(aPart, "nN")
	if nIdx < 0 {
		// Pure B form: aPart must be an integer; bPart must be absent.
		if bPart != "" {
			return 0, 0, false
		}
		bVal, parsed := parseInt(aPart)
		if !parsed {
			return 0, 0, false
		}
		return 0, bVal, true
	}

	// A-part has 'n'. The portion after 'n' in aPart must be empty — the
	// integer after 'n' is the B-part split by `+`/`-`.
	if nIdx != len(aPart)-1 {
		return 0, 0, false
	}

	aStr := aPart[:nIdx]
	switch aStr {
	case "", "+":
		a = 1
	case "-":
		a = -1
	default:
		var parsed bool
		a, parsed = parseInt(aStr)
		if !parsed {
			return 0, 0, false
		}
	}

	if bPart == "" {
		return a, 0, true
	}
	bVal, parsed := parseInt(bPart)
	if !parsed {
		return 0, 0, false
	}
	return a, bSign * bVal, true
}

// parseAnPlusB is the legacy permissive entry point that returns (a, b)
// only. Existing callers that don't need validity (the An+B-only branches
// after splitNthChildArg has rejected `of`-form garbage) keep using it for
// brevity. Returns the same (a, b) as the strict parser for valid inputs and
// (0, 0) for invalid ones — equivalent to "match no element".
func parseAnPlusB(s string) (a, b int) {
	a, b, _ = parseAnPlusBValid(s)
	return a, b
}

func parseInt(s string) (int, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	neg := false
	if s[0] == '+' {
		s = s[1:]
	} else if s[0] == '-' {
		neg = true
		s = s[1:]
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	if neg {
		n = -n
	}
	return n, true
}

// matchesIsLike implements the matching logic shared by :is() and :where().
// Per CSS Selectors 4, pseudo-elements are disallowed inside :is()/:where();
// per CSS Nesting, an :is() that contains a pseudo-element argument makes the
// resulting selector contextually invalid for element matching. We implement
// the strict reading: if ANY argument contains a pseudo-element token (::xxx
// or legacy :before/:after/:first-letter/:first-line), the whole :is()/:where()
// fails to match elements. This matches Blink behavior on the WPT
// contextually-invalid-selectors-* tests.
func matchesIsLike(node *html.Node, arg string, ctx matchContext) bool {
	ctx.resistDefaultNamespace = true // css_selector_parser.cc:1627 / :1642 @ d4ecdfed88f9
	parsed := parseNestedArgument(arg, ctx)
	if parsed.hasPseudoElement {
		return false
	}
	// kPseudoIs/kPseudoWhere dispatch to MatchesAnyInList,
	// core/css/selector_checker.cc:2519-2522 @
	// d4ecdfed88f962439247c2ad36b8fe47805b1520. The match context (e.g.
	// inside-:has) propagates into each branch so :is(:link)/:is(:visited)
	// follow the same privacy rules as a bare :link/:visited there.
	return matchesAnyInList(node, parsed.branches, ctx)
}

// checkPseudoNot matches :not(arg): node must match none of the argument's
// branches, each a full complex selector. Mirrors Blink
// SelectorChecker::CheckPseudoNot, `!MatchesAnyInList(...)`
// (core/css/selector_checker.cc:1567-1571 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520). A pseudo-element in the
// argument makes :not() invalid (it disallows them and its list is not
// forgiving, css_selector_parser.cc:1632-1635 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so it matches nothing; so does
// a branch that is no selector.
func checkPseudoNot(node *html.Node, arg string, ctx matchContext) bool {
	ctx.resistDefaultNamespace = true // css_selector_parser.cc:1712 @ d4ecdfed88f9
	parsed := parseNestedArgument(arg, ctx)
	return !parsed.namesPseudoElement && !parsed.hasInvalidBranch && !matchesAnyInList(node, parsed.branches, ctx)
}

// containsPseudoElementArg returns true if any selector in the list contains a
// pseudo-element token at top level (not nested inside a functional pseudo-
// class). Pseudo-elements: ::before, ::after, ::first-letter, ::first-line,
// ::marker, and the legacy single-colon forms (:before, :after, :first-letter,
// :first-line). The parser's findTopLevelPseudoElement helper does the same
// paren-aware scan used during selector parsing.
func containsPseudoElementArg(selectors []string) bool {
	tokens := []string{"::marker"}
	for _, name := range legacyPseudoElements {
		tokens = append(tokens, "::"+name, ":"+name)
	}
	for _, sel := range selectors {
		sel = trimCSSSpace(sel)
		if sel == "" {
			continue
		}
		for _, tok := range tokens {
			if findTopLevelPseudoElement(sel, tok) >= 0 {
				return true
			}
		}
	}
	return false
}

// containsHas reports whether s contains a `:has(` token outside of a string
// literal — used to enforce the "no nested :has()" rule from CSS Selectors 4
// §17.1.4. We scan character-by-character (not regex) so attribute selectors
// like `[data-x="…has(…)…"]` don't false-positive. Brackets, parens, and
// quotes are tracked to skip non-selector context.
func containsHas(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' || c == '\'' {
			i, _ = stringTokenEnd(s, i)
			continue
		}
		// Look for `:has(` — only when preceded by selector-context
		// (not inside an identifier).
		if c == ':' && i+4 < len(s) && strings.EqualFold(s[i:i+5], ":has(") {
			return true
		}
	}
	return false
}

// relativeAnchorPseudo is the PseudoClasses entry of the compound
// parseHasArgument puts at the left of a :has() argument's selector, Blink's
// kPseudoRelativeAnchor (`:-internal-relative-anchor`, which
// CSSSelectorParser::ConsumeRelativeSelector prepends,
// core/css/parser/css_selector_parser.cc:688-702 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): it matches the :has() anchor
// element (matchContext.relativeAnchor). A combinator is not part of a
// compound, so no selector can be written with it.
const relativeAnchorPseudo = ">"

// splitRelativeSelector splits a relative selector, one selector of a
// :has() argument, into its leading combinator, which is the descendant one
// when none is written, and the complex selector after it: the
// ConsumeCombinator of ConsumeRelativeSelector (css_selector_parser.cc:
// 701-702 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func splitRelativeSelector(sel string) (CombinatorType, string) {
	sel = trimCSSSpace(sel)
	if sel != "" {
		if relation, ok := combinatorOf(sel[0]); ok {
			return relation, trimCSSSpace(sel[1:])
		}
	}
	return DescendantCombinator, sel
}

// isRelative reports whether s is a relative selector parseHasArgument made:
// its leftmost compound is the relative anchor.
func (s *Selector) isRelative() bool {
	return len(s.Parts[0].PseudoClasses) == 1 && s.Parts[0].PseudoClasses[0] == relativeAnchorPseudo
}

// relativeSiblingWalks records what the steps to previous siblings found
// while one relative selector is matched for one :has() anchor element: the
// elements tried come in tree order, and each would walk again over the
// siblings the one before it walked over. A nil record keeps nothing. No
// Blink analog: Blink spares the repeated work with its
// CheckPseudoHasResultCache and CheckPseudoHasFastRejectFilter
// (core/css/check_pseudo_has_cache_scope.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which louis14 does not have.
type relativeSiblingWalks struct {
	// failed is, for a walk, the index among the parent's children at and
	// before which no child matches the compound, as far back as the
	// anchor.
	failed map[siblingWalk]int

	// lastNode is the furthest node a step started from and lastIndex its
	// index among its parent's children: the next one is likely just after.
	lastNode  *html.Node
	lastIndex int
}

// siblingWalk is a walk over the children of parent before some node, for a
// match of the compound at partIndex of the relative selector.
type siblingWalk struct {
	parent    *html.Node
	partIndex int
}

// walksFor returns the record for the steps of selector: that of the
// relative selector being matched, nil for a selector nested in it.
func (ctx *matchContext) walksFor(selector *Selector) *relativeSiblingWalks {
	if selector.isRelative() {
		return ctx.siblingWalks
	}
	return nil
}

// indexOf returns node's index among its parent's children.
func (w *relativeSiblingWalks) indexOf(node *html.Node) int {
	if w == nil {
		return node.IndexInParent()
	}
	sameParent := w.lastNode != nil && w.lastNode.Parent == node.Parent
	if sameParent {
		// A few nodes ahead: text between two elements.
		siblings := node.Parent.Children
		for i := w.lastIndex; i < len(siblings) && i < w.lastIndex+4; i++ {
			if siblings[i] == node {
				w.lastNode, w.lastIndex = node, i
				return i
			}
		}
	}
	index := node.IndexInParent()
	if !sameParent || index > w.lastIndex {
		w.lastNode, w.lastIndex = node, index
	}
	return index
}

func (w *relativeSiblingWalks) failedThrough(walk siblingWalk) (int, bool) {
	if w == nil {
		return 0, false
	}
	through, ok := w.failed[walk]
	return through, ok
}

func (w *relativeSiblingWalks) setFailedThrough(walk siblingWalk, index int) {
	if w == nil {
		return
	}
	if w.failed == nil {
		w.failed = make(map[siblingWalk]int)
	}
	w.failed[walk] = index
}

// infiniteDepth and infiniteAdjacentDistance are the relativeSelector limits
// of a selector with a descendant, or a subsequent-sibling, combinator
// (kInfiniteDepth and kInfiniteAdjacentDistance,
// core/css/check_pseudo_has_argument_context.h:154-155 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const (
	infiniteDepth            = math.MaxInt
	infiniteAdjacentDistance = math.MaxInt
)

// relativeSelector is one selector of a :has() argument as the complex
// selector Blink makes of it: the relative anchor compound
// (relativeAnchorPseudo), the leading combinator, then the selector as
// written, so that matching it from its rightmost compound ends at the
// :has() anchor element. Combinators[0] is Blink's leftmost relation.
//
// The limits say which elements the rightmost compound can be, as those of
// CheckPseudoHasArgumentContext do: adjacentDistanceLimit is how far after
// the anchor the sibling it is, or is in, can be (0: the selector stays in
// the anchor's subtree), depthLimit how deep in the subtree of the anchor,
// or of that sibling (0: it is the sibling).
type relativeSelector struct {
	Selector
	adjacentDistanceLimit, depthLimit int

	// walksSiblings is true when a combinator after the leading one is a
	// sibling one, whose walks matchesHas records (relativeSiblingWalks).
	walksSiblings bool
}

// setLimits derives the limits, and walksSiblings, from the combinators,
// rightmost first, as the CheckPseudoHasArgumentContext constructor does
// (core/css/check_pseudo_has_argument_context.cc:246-396 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *relativeSelector) setLimits() {
	for i := len(r.Combinators) - 1; i >= 0; i-- {
		switch r.Combinators[i] {
		case DescendantCombinator:
			r.depthLimit = infiniteDepth
			r.adjacentDistanceLimit = 0
		case ChildCombinator:
			if r.depthLimit != infiniteDepth {
				r.depthLimit++
			}
			r.adjacentDistanceLimit = 0
		case AdjacentSiblingCombinator:
			if r.adjacentDistanceLimit != infiniteAdjacentDistance {
				r.adjacentDistanceLimit++
			}
			r.walksSiblings = r.walksSiblings || i > 0
		case GeneralSiblingCombinator:
			r.adjacentDistanceLimit = infiniteAdjacentDistance
			r.walksSiblings = r.walksSiblings || i > 0
		}
	}
}

// hasArgumentKey is what a parseHasArgument parse depends on.
type hasArgumentKey nestedArgumentKey

// parseHasArgument parses the argument of a :has() into its relative
// selectors (parseNestedSelectorUncached); like parseNestedArgument it is
// cached whole. The list is not forgiving: one selector that does not parse
// makes the :has() invalid, which has no relative selector and matches
// nothing (CSSSelectorParser::ConsumeRelativeSelectorList,
// css_selector_parser.cc:621-633, and kPseudoHas, :1728-1739 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Each Selector keeps the
// Specificity of the selector as written, which nothing reads.
func parseHasArgument(arg string, ctx matchContext) []relativeSelector {
	key := hasArgumentKey{arg, ctx.namespaces.cacheKey(), ctx.resistDefaultNamespace}
	if a, ok := nestedSelectorCache.Load(key); ok {
		return a.([]relativeSelector)
	}
	var relatives []relativeSelector
	selectors := SplitTopLevelCommas(arg)
	for i, sel := range selectors {
		relation, complex := splitRelativeSelector(sel)
		s := parseNestedSelectorUncached(complex, ctx.namespaces, ctx.resistDefaultNamespace && i == len(selectors)-1)
		// Empty, or a combinator that joins no two compounds: not a
		// selector.
		if len(s.Parts) == 0 || len(s.Combinators) != len(s.Parts)-1 {
			relatives = nil
			break
		}
		s.Parts = append([]SelectorPart{{PseudoClasses: []string{relativeAnchorPseudo}}}, s.Parts...)
		s.Combinators = append([]CombinatorType{relation}, s.Combinators...)
		relative := relativeSelector{Selector: s}
		relative.setLimits()
		relatives = append(relatives, relative)
	}
	storeNestedParse(key, relatives)
	return relatives
}

// matchesHas implements the :has() pseudo-class on anchor, the :has()
// anchor element: one of the argument's relative selectors must match, whole,
// an element its limits reach (a descendant, or a following sibling or one's
// descendant), with the anchor at its left end. matchInShadowTree is
// CSSSelector::HasArgumentMatchInShadowTree: the :has() is in a compound
// with :host, and looks at the host's shadow tree, where the host has no
// sibling. Mirrors SelectorChecker::CheckPseudoHas
// (core/css/selector_checker.cc:2116-2275 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and the elements
// CheckPseudoHasArgumentTraversalIterator visits
// (core/css/check_pseudo_has_argument_context.cc:398-521 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), without their caches.
//
// The argument is evaluated with visitedDisallowed: per CSS Selectors 4
// §6.6.1.1, :link there matches any hyperlink and :visited never matches, to
// deny a browsing-history side channel.
func matchesHas(anchor *html.Node, arg string, ctx matchContext, matchInShadowTree bool) bool {
	ctx.visitedDisallowed = true
	ctx.resistDefaultNamespace = true // css_selector_parser.cc:1686 @ d4ecdfed88f9
	ctx.relativeAnchor = anchor
	traversalRoot := anchor
	if matchInShadowTree {
		shadowRoot := anchor.GetShadowRoot()
		if shadowRoot == nil {
			return false
		}
		traversalRoot = shadowRoot.RootNode()
	}
	for _, relative := range parseHasArgument(arg, ctx) {
		ctx.siblingWalks = nil
		if relative.walksSiblings {
			ctx.siblingWalks = &relativeSiblingWalks{}
		}
		if relative.adjacentDistanceLimit == 0 {
			if hasMatchingDescendant(traversalRoot, relative.Selector, relative.depthLimit, ctx) {
				return true
			}
			continue
		}
		// In the shadow tree: kInvalidShadowRootTraversalScope
		// (check_pseudo_has_argument_context.cc:383-395 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		if matchInShadowTree || anchor.Parent == nil {
			continue
		}
		siblings := anchor.Parent.Children
		distance := 0
		for i := anchor.IndexInParent() + 1; i < len(siblings) && distance < relative.adjacentDistanceLimit; i++ {
			sibling := siblings[i]
			if sibling.Type != html.ElementNode {
				continue
			}
			distance++
			// At a fixed distance only that sibling can hold the match.
			if relative.adjacentDistanceLimit != infiniteAdjacentDistance && distance < relative.adjacentDistanceLimit {
				continue
			}
			if relative.depthLimit == 0 {
				if matchesSelectorCtx(sibling, relative.Selector, ctx) {
					return true
				}
			} else if hasMatchingDescendant(sibling, relative.Selector, relative.depthLimit, ctx) {
				return true
			}
		}
	}
	return false
}

// hasMatchingDescendant reports whether selector matches a descendant
// element of node at most depthLimit levels below it.
func hasMatchingDescendant(node *html.Node, selector Selector, depthLimit int, ctx matchContext) bool {
	if depthLimit == 0 {
		return false
	}
	if depthLimit != infiniteDepth {
		depthLimit--
	}
	for _, child := range node.Children {
		if child.Type == html.ElementNode && (matchesSelectorCtx(child, selector, ctx) || hasMatchingDescendant(child, selector, depthLimit, ctx)) {
			return true
		}
	}
	return false
}

// isSameElementType reports whether c is an element with node's local name
// and namespace, which the of-type pseudo-classes count by
// (NthIndexData::NthOfTypeIndex, core/dom/nth_index_cache.cc:316 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :317 @
// feb46ee808abee961e9321277b70b55697d3f8ad: HasTagName(element.TagQName()),
// which ignores the prefix).
func isSameElementType(c, node *html.Node) bool {
	return c.Type == html.ElementNode && c.TagName == node.TagName && c.NamespaceURI() == node.NamespaceURI()
}

// nthOfTypeIndex returns the 1-based index among siblings of the same type
func nthOfTypeIndex(node *html.Node) int {
	if node.Parent == nil {
		return 1
	}
	count := 0
	for _, c := range node.Parent.Children {
		if isSameElementType(c, node) {
			count++
			if c == node {
				return count
			}
		}
	}
	return 0
}

// countOfType returns total siblings of the same type
func countOfType(node *html.Node) int {
	if node.Parent == nil {
		return 1
	}
	count := 0
	for _, c := range node.Parent.Children {
		if isSameElementType(c, node) {
			count++
		}
	}
	return count
}

// totalElementChildren returns total element children of parent
func totalElementChildren(node *html.Node) int {
	if node.Parent == nil {
		return 1
	}
	count := 0
	for _, c := range node.Parent.Children {
		if c.Type == html.ElementNode {
			count++
		}
	}
	return count
}

// matchesAnPlusB checks if position matches An+B formula
func matchesAnPlusB(position int, arg string) bool {
	arg = strings.TrimSpace(arg)
	if arg == "odd" {
		return position%2 == 1
	}
	if arg == "even" {
		return position%2 == 0
	}
	a, b, ok := parseAnPlusBValid(arg)
	if !ok {
		// Invalid An+B — the surrounding selector is a parse error and
		// matches no element. Mirrors CSS Syntax §4 invalid-selector recovery.
		return false
	}
	if a == 0 {
		return position == b
	}
	diff := position - b
	if a > 0 {
		return diff >= 0 && diff%a == 0
	}
	return diff <= 0 && diff%a == 0
}

func isFormElement(node *html.Node) bool {
	switch node.TagName {
	case "input", "select", "textarea", "button":
		return true
	}
	return false
}

func hasAttribute(node *html.Node, name string) bool {
	_, exists := node.GetAttribute(name)
	return exists
}

// canBeRequired reports whether the element is a form control to which the
// `required` attribute applies. Per HTML §form-control-content-attributes,
// `required` applies to <input> (most types), <select>, and <textarea>.
// Mirrors Blink core/html/forms/html_form_control_element.cc::IsRequiredFormControl
// @ 4883d11fef4a — `:required` and `:optional` only match elements that *can*
// be either; otherwise neither pseudo matches.
func canBeRequired(node *html.Node) bool {
	switch node.TagName {
	case "select", "textarea":
		return true
	case "input":
		// Per HTML "the input element": required does NOT apply to type=
		// hidden, range, color, submit, image, reset, button.
		switch html.InputTypeName(node) {
		case "hidden", "range", "color", "submit", "image", "reset", "button":
			return false
		}
		return true
	}
	return false
}

// matchesPlaceholderShown reports whether the element is currently showing its
// placeholder. The element must be an <input> or <textarea> whose type accepts
// a placeholder, has a non-empty `placeholder` attribute, and whose current
// value is empty. Mirrors Blink core/html/forms/html_input_element.cc::
// IsPlaceholderVisible / TextControlElement::IsPlaceholderVisible @
// 4883d11fef4a.
//
// Scope: static reftests start from the parsed initial state. The current
// value is read from the `value` attribute (textarea uses text content as the
// default). JS-driven mutation of the value flips via the engine's existing
// attribute path.
func matchesPlaceholderShown(node *html.Node) bool {
	// Only text controls (a <textarea>, or an <input> whose type is a text
	// field) show a placeholder (TextFieldInputType::SupportsPlaceholder).
	if !html.IsTextControl(node) {
		return false
	}
	placeholder, ok := node.GetAttribute("placeholder")
	if !ok || placeholder == "" {
		return false
	}
	if node.TagName == "textarea" {
		// textarea default value is its text content.
		for _, c := range node.Children {
			if c.Type == html.TextNode && c.Text != "" {
				return false
			}
		}
		return true
	}
	value, _ := node.GetAttribute("value")
	return value == ""
}

// matchesReadWrite reports whether the element is editable for :read-write
// purposes. Per CSS Selectors 4 §6.6, the user-editable controls are:
//   - <input> whose type accepts text editing and that is neither :disabled
//     nor :readonly,
//   - <textarea> that is neither :disabled nor :readonly,
//   - any element with `contenteditable` (other than "false").
//
// All other elements are :read-only. Mirrors Blink core/html/forms/
// html_form_control_element.cc::MatchesReadWritePseudoClass and
// core/dom/element.cc::MatchesReadOnlyPseudoClass @ 4883d11fef4a.
func matchesReadWrite(node *html.Node) bool {
	switch node.TagName {
	case "input":
		// Only text-editable input types are :read-write.
		switch html.InputTypeName(node) {
		case "text", "search", "url", "tel", "email", "password",
			"number", "date", "datetime-local", "month", "time", "week":
			// editable types
		default:
			return false
		}
		if hasAttribute(node, "disabled") || hasAttribute(node, "readonly") {
			return false
		}
		return true
	case "textarea":
		if hasAttribute(node, "disabled") || hasAttribute(node, "readonly") {
			return false
		}
		return true
	}
	// contenteditable: matches if the element is user-editable.
	if ce, ok := node.GetAttribute("contenteditable"); ok {
		switch strings.ToLower(strings.TrimSpace(ce)) {
		case "false":
			return false
		}
		return true
	}
	return false
}

// FindMatchingRules returns the stylesheet's rules that match node, in
// sheet order. Rules whose @media does not match a viewport of the given
// size, @container rules (there are no ancestor styles to evaluate them
// against) and pseudo-element rules are left out.
func FindMatchingRules(node *html.Node, stylesheet *Stylesheet, viewportWidth, viewportHeight float64) []Rule {
	c := elementRuleCollector{
		element:        node,
		viewportWidth:  viewportWidth,
		viewportHeight: viewportHeight,
		matchedRules:   make([]Rule, 0), // the result is never nil
	}
	c.collectMatchingRules(matchRequest{sheets: []*Stylesheet{stylesheet}})
	return c.matchedRules
}

// MatchesFocusVisible reports whether node matches :focus-visible, as Blink's
// SelectorChecker::MatchesFocusVisiblePseudoClass decides it
// (core/css/selector_checker.cc:3826-3866 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a focused element matches
// unless focus({focusVisible: false}) forced it invisible, and otherwise when
// it is editable, the last focus was not from the mouse, or a keyboard event
// happened. louis14 has no mouse input, so the last focus never came from it
// and every remaining focused element matches.
func MatchesFocusVisible(node *html.Node) bool {
	return node.IsFocused && !node.FocusVisibleSuppressed
}
