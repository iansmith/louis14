package css

import (
	"slices"

	"louis14/pkg/html"
)

// The ::part() pseudo-element
// (https://drafts.csswg.org/css-shadow/#part). Every Blink reference in this
// file is under third_party/blink/renderer/core/css/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

const partPseudoElementName = "part"

// partNames are the names a part has in the tree scope whose rules are being
// matched. Mirrors PartNames (part_names.cc:23-52), which applies the maps
// only when a name is asked for.
type partNames struct {
	names       []string
	pendingMaps []*html.NamesMap
}

// newPartNames returns the part names of element in its own tree scope, nil
// when it is no part: it has none, or is in no shadow tree (set_part_names,
// resolver/style_resolver.cc:948-957).
func newPartNames(element *html.Node) *partNames {
	if names := element.PartNames(); len(names) > 0 && element.IsInShadowTree() {
		return &partNames{names: names}
	}
	return nil
}

// pushMap goes one tree scope out, through the exportparts of its host.
func (p *partNames) pushMap(m *html.NamesMap) {
	p.pendingMaps = append(p.pendingMaps, m)
}

func (p *partNames) contains(name string) bool {
	for _, m := range p.pendingMaps {
		var mapped []string
		for _, name := range p.names {
			mapped = append(mapped, m.Get(name)...)
		}
		p.names = mapped
	}
	p.pendingMaps = nil
	return slices.Contains(p.names, name)
}

// partSelector is a selector's ::part(): the names in its argument and the
// pseudo-classes after it, which the part matches. What comes before it, the
// selector's Parts, matches the part's host.
type partSelector struct {
	names         []string
	pseudoClasses string
}

// equal reports whether p and other are the same ::part(), or both none.
func (p *partSelector) equal(other *partSelector) bool {
	if p == nil || other == nil {
		return p == other
	}
	return p.pseudoClasses == other.pseudoClasses && slices.Equal(p.names, other.names)
}

// cutPart takes the ::part() and the pseudo-classes after it out of a
// selector: what is left has the part's host as its subject, `*` where
// nothing else names it.
func cutPart(selectorStr string) (rest string, part *partSelector) {
	before, argument, after, ok := cutPseudoElementFunction(selectorStr, partPseudoElementName)
	if !ok {
		return selectorStr, nil
	}
	part = &partSelector{names: partArgument(argument), pseudoClasses: after}
	walkTopLevel(after, func(i int) bool {
		if after[i] != ':' || !namesPseudoElementAt(after, i) {
			return true
		}
		part.pseudoClasses = after[:i]
		return false
	})
	return before + after[len(part.pseudoClasses):], part
}

// partArgument returns the names in the argument of a ::part(), nil when it
// is not a list of them: identifiers with whitespace between
// (parser/css_selector_parser.cc:1800-1813).
func partArgument(argument string) []string {
	var names []string
	tokenizer := NewCSSTokenizer(argument)
	for {
		switch token := tokenizer.TokenizeSingle(); token.GetType() {
		case EOFToken:
			return names
		case WhitespaceToken:
		case IdentToken:
			names = append(names, token.Value())
		default:
			return nil
		}
	}
}

// disallowedAfterPart are the pseudo-classes that may not follow ::part(),
// which says nothing of where the part is in its tree (CSSSelector::
// IsAllowedAfterPart, css_selector.cc:1819-2041).
var disallowedAfterPart = []string{
	"-webkit-any", "corner-present", "current", "decrement", "double-button",
	"empty", "end", "first-child", "first-of-type", "has", "horizontal",
	"host", "host-context", "increment", "last-child", "last-of-type",
	"no-button", "nth-child", "nth-last-child", "nth-last-of-type",
	"nth-of-type", "only-child", "only-of-type", "root", "scope",
	"single-button", "start", "vertical",
}

// isValidPart reports whether the ::part() at sel[start], whose `(` is
// sel[open], is valid where it stands: it is in no other pseudo's argument,
// its own argument is a list of names, no pseudo-element comes before it, and
// only pseudo-classes that disallowedAfterPart leaves and pseudo-elements
// after it (IsSimpleSelectorValidAfterPseudoElement,
// parser/css_selector_parser.cc:1260-1264).
func isValidPart(sel string, start, open int) bool {
	if afterPseudoElement, _ := scanPseudoElements(sel[:start]); afterPseudoElement || !isAtTopLevel(sel, start) {
		return false
	}
	argument, end := pseudoElementArgument(sel, open)
	if len(partArgument(argument)) == 0 {
		return false
	}
	_, part := cutPart(sel)
	if part.pseudoClasses == "" {
		return end == len(sel) || namesPseudoElementAt(sel, end)
	}
	return part.pseudoClasses[0] == ':' && isValidAfterPart(part.pseudoClasses)
}

// isValidAfterPart reports whether sel can stand after a ::part(), or in an
// :is(), :where() or :not() there: it is a compound of pseudo-classes that
// IsAllowedAfterPart takes. The branches of an :is() or :where() that are
// not only match nothing (matchesPseudoClassAfterPart); one in a :not() makes it
// invalid (restricting_pseudo_element_, parser/css_selector_parser.cc:
// 1268-1277, :1326-1332, :1441-1445).
func isValidAfterPart(sel string) bool {
	selector := parseSelector(sel)
	if len(selector.Parts) != 1 || len(selector.Combinators) != 0 || selector.namesPseudoElement() {
		return false
	}
	c := selector.Parts[0]
	if c.Element != "" || c.ID != "" || len(c.Classes) != 0 || len(c.Attributes) != 0 {
		return false
	}
	return !slices.ContainsFunc(c.PseudoClasses, func(pc string) bool {
		name, argument := splitPseudoClass(pc)
		if asciiToLower(name) == "not" {
			return slices.ContainsFunc(SplitTopLevelCommas(argument), func(sel string) bool { return !isValidAfterPart(sel) })
		}
		return slices.Contains(disallowedAfterPart, asciiToLower(name))
	})
}

// matchesPseudoClassAfterPart matches one of the pseudo-classes after a
// ::part(): in an :is() or :where(), only against the valid branches
// (isValidAfterPart).
func matchesPseudoClassAfterPart(node *html.Node, pc string, ctx matchContext) bool {
	name, argument := splitPseudoClass(pc)
	switch asciiToLower(name) {
	case "is", "where":
		return slices.ContainsFunc(SplitTopLevelCommas(argument), func(sel string) bool {
			return isValidAfterPart(sel) && matchesAfterPart(node, sel, ctx)
		})
	case "not":
		return !slices.ContainsFunc(SplitTopLevelCommas(argument), func(sel string) bool { return matchesAfterPart(node, sel, ctx) })
	}
	return matchesPseudoClass(node, pc, ctx)
}

// matchesAfterPart matches node against pseudoClasses, which
// isValidAfterPart.
func matchesAfterPart(node *html.Node, pseudoClasses string, ctx matchContext) bool {
	return !slices.ContainsFunc(parseSelector(pseudoClasses).Parts[0].PseudoClasses, func(pc string) bool {
		return !matchesPseudoClassAfterPart(node, pc, ctx)
	})
}

// isAtTopLevel reports whether sel[at] is in no block.
func isAtTopLevel(sel string, at int) bool {
	found := false
	walkTopLevel(sel, func(i int) bool {
		found = i == at
		return i < at
	})
	return found
}

// matchesPart matches node, one of whose names in the rule's tree scope is
// asked for in ctx.partNames, against part, and returns the host that the
// rest of the selector matches: the one among its shadow hosts that is in the
// rule's tree scope. With a :host before the ::part() that is the scope the
// host of node's own tree is in, for a rule of that tree. nil when there is
// none. Mirrors kPseudoPart of CheckPseudoElement (selector_checker.cc:
// 3334-3343) and kShadowPart of MatchForRelation (:1261-1289).
func matchesPart(node *html.Node, selector *Selector, ctx matchContext) *html.Node {
	names := ctx.partNames
	if names == nil || slices.ContainsFunc(selector.part.names, func(name string) bool { return !names.contains(name) }) {
		return nil
	}
	// They take no type selector, so no default namespace either: that is the
	// host's (PrependTypeSelectorIfNeeded, parser/css_selector_parser.cc:
	// 2346).
	if pseudoClasses := selector.part.pseudoClasses; pseudoClasses != "" && !matchesAfterPart(node, pseudoClasses, ctx) {
		return nil
	}
	hostScope := ctx.treeScope
	if node.TreeScope() == ctx.treeScope && selector.Parts[len(selector.Parts)-1].isDeeplyHostPseudoClass() {
		hostScope = ctx.treeScope.ParentTreeScope()
	}
	for host := node.OwnerShadowHost(); host != nil; host = host.OwnerShadowHost() {
		if host.TreeScope() == hostScope {
			return host
		}
	}
	return nil
}

// isDeeplyHostPseudoClass reports whether the compound is a :host, perhaps
// inside an :is() or :where() of nothing else (CSSSelector::
// IsDeeplyHostPseudoClass, css_selector.cc:2063-2071).
func (part *SelectorPart) isDeeplyHostPseudoClass() bool {
	if part.hasHostPseudoClass() {
		return true
	}
	for _, pc := range part.PseudoClasses {
		name, arg := splitPseudoClass(pc)
		if name != "is" && name != "where" {
			continue
		}
		if branches := parseNestedArgument(arg, matchContext{}).branches; len(branches) == 1 && len(branches[0].Parts) == 1 {
			return branches[0].Parts[0].isDeeplyHostPseudoClass()
		}
	}
	return false
}

// isPart reports whether the rule belongs in the ::part() bucket of a rule
// set (RuleSet::PartPseudoRules, rule_set.h:473).
func (r *Rule) isPart() bool {
	return r.Selector.part != nil
}
