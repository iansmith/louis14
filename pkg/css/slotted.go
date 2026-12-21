package css

import (
	"slices"
	"strings"

	"louis14/pkg/html"
)

// The ::slotted() pseudo-element
// (https://drafts.csswg.org/css-shadow/#slotted-pseudo). Every Blink
// reference in this file is under third_party/blink/renderer/core/css/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

const slottedPseudoElementName = "slotted"

// cutSlotted takes the ::slotted() out of a selector: what is left has the
// slot as its subject, `*` where nothing else names it. Blink keeps the
// argument as the selector list of the ::slotted() simple selector, which the
// kShadowSlot relation ties to the slot's compound
// (parser/css_selector_parser.cc:69-70, :1897-1915).
func cutSlotted(selectorStr string) (rest, argument string) {
	before, argument, after, ok := cutPseudoElementFunction(selectorStr, slottedPseudoElementName)
	if !ok {
		return selectorStr, ""
	}
	return before + after, argument
}

// cutPseudoElementFunction splits a selector around its first `::name(`
// function: before is what precedes it, `*` for a compound of nothing else,
// and after what follows its `)`.
func cutPseudoElementFunction(selectorStr, name string) (before, argument, after string, ok bool) {
	if !strings.Contains(selectorStr, "::") {
		return "", "", "", false
	}
	start, open := -1, -1
	walkTopLevel(selectorStr, func(i int) bool {
		if strings.HasPrefix(selectorStr[i:], "::") {
			end := pseudoElementNameEnd(selectorStr, i+2)
			if strings.HasPrefix(selectorStr[end:], "(") && strings.EqualFold(unescapeName(selectorStr[i+2:end]), name) {
				start, open = i, end
			}
		}
		return start < 0
	})
	if start < 0 {
		return "", "", "", false
	}
	argument, end := pseudoElementArgument(selectorStr, open)
	before = trimCSSSpace(selectorStr[:start])
	if len(before) < start {
		before += " "
	}
	if before == "" || strings.IndexByte(" >+~", before[len(before)-1]) >= 0 {
		before += "*"
	}
	return before, argument, selectorStr[end:], true
}

// isValidSlotted reports whether the ::slotted() at sel[start], whose `(` is
// sel[open], is valid where it stands: its argument is, no pseudo-element
// comes before it, and only a tree-abiding one after it
// (IsSimpleSelectorValidAfterPseudoElement, parser/css_selector_parser.cc:
// 1255-1256, for what follows).
func isValidSlotted(sel string, start, open int) bool {
	arg, end := pseudoElementArgument(sel, open)
	if afterPseudoElement, _ := scanPseudoElements(sel[:start]); afterPseudoElement {
		return false
	}
	return isSlottedArgument(arg) && (end == len(sel) || namesTreeAbidingPseudoElementAt(sel, end))
}

// isSlottedArgument reports whether arg is one compound selector with no
// pseudo-element, the only argument ::slotted() takes
// (parser/css_selector_parser.cc:1897-1915).
func isSlottedArgument(arg string) bool {
	if branches := SplitTopLevelCommas(arg); len(branches) != 1 {
		return false
	}
	selector := parseSelector(arg)
	return len(selector.Parts) == 1 && len(selector.Combinators) == 0 && !selector.namesPseudoElement()
}

// treeAbidingPseudoElements are the pseudo-elements that may follow
// ::slotted() (CSSSelector::IsTreeAbidingPseudoElement, css_selector.cc:
// 1786-1812).
var treeAbidingPseudoElements = []string{
	"after", "backdrop", "before", "checkmark", "details-content",
	"file-selector-button", "interest-button", "marker", "permission-icon",
	"picker", "picker-icon", "placeholder", "view-transition",
	"view-transition-group", "view-transition-group-children",
	"view-transition-image-pair", "view-transition-new", "view-transition-old",
}

// namesTreeAbidingPseudoElementAt reports whether sel names a tree-abiding
// pseudo-element at i.
func namesTreeAbidingPseudoElementAt(sel string, i int) bool {
	if sel[i] != ':' || !namesPseudoElementAt(sel, i) {
		return false
	}
	start := i + len(sel[i:]) - len(strings.TrimLeft(sel[i:], ":"))
	name := sel[start:pseudoElementNameEnd(sel, start)]
	return slices.Contains(treeAbidingPseudoElements, strings.ToLower(name))
}

// matchesSlotted matches node against `::slotted(argument)` in a rule of
// ctx.treeScope and returns the slot of that tree node is assigned to, which
// the rest of the selector matches; nil when there is none. Mirrors
// kShadowSlot of SelectorChecker::MatchForRelation (selector_checker.cc:
// 1246-1259) and kPseudoSlotted of CheckPseudoElement (:3372-3389).
func matchesSlotted(node *html.Node, argument string, ctx matchContext) *html.Node {
	if node.SupportsAssignment() {
		return nil
	}
	slot := findSlotElementInScope(node, ctx.treeScope)
	if slot == nil {
		return nil
	}
	ctx.scope, ctx.treeScope = nil, nil
	if !matchesAnyInList(node, parseNestedArgument(argument, ctx).branches, ctx) {
		return nil
	}
	return slot
}

// findSlotElementInScope returns the slot in scope that element is assigned
// to, directly or through the slots of inner trees. Mirrors
// FindSlotElementInScope (selector_checker.cc:417-430), where only
// pseudo-element matching of the UA sheets has no scope; here that is a
// selector of no shadow tree, for which there is no such slot.
func findSlotElementInScope(element *html.Node, scope *html.TreeScope) *html.Node {
	if scope == nil {
		return nil
	}
	for slot := element.AssignedSlot(); slot != nil; slot = slot.AssignedSlot() {
		if slot.TreeScope() == scope {
			return slot
		}
	}
	return nil
}

// isSlotted reports whether the rule belongs in the slotted bucket of a rule
// set (RuleSet::SlottedPseudoElementRules, rule_set.h:515-517).
func (r *Rule) isSlotted() bool {
	return r.Selector.slotted != ""
}
