package css

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// consumeNamespaceRule parses a body-less `@namespace [prefix] <string|url()>;`
// statement (CSS Namespaces 3 §2), returning the optional prefix and the
// namespace URI verbatim (no base-URL resolution). ok is false on a parse
// error: no URI, or anything after it. Mirrors Blink
// CSSParserImpl::ConsumeNamespaceRule (core/css/parser/css_parser_impl.cc:
// 1209-1230 @ d4ecdfed88f962439247c2ad36b8fe47805b1520).
func consumeNamespaceRule(ruleText string) (prefix, uri string, ok bool) {
	if atRuleID(ruleText) != CSSAtRuleNamespace {
		return "", "", false // a different at-keyword, e.g. @namespaces
	}
	prelude := statementAtRulePrelude(ruleText)
	// Optional <namespace-prefix> ident. `url(` is a URL/function token,
	// not an ident.
	n := 0
	for n < len(prelude) && isNameCodePoint(prelude[n]) {
		n++
	}
	if n > 0 && !strings.HasPrefix(prelude[n:], "(") {
		prefix = prelude[:n]
		prelude = strings.TrimSpace(prelude[n:])
	}
	uri, rest, ok := consumeStringOrURI(prelude)
	if !ok || rest != "" {
		return "", "", false
	}
	return prefix, uri, true
}

// parserAddNamespace records a parsed @namespace rule: the default
// namespace when it has no prefix, else the prefix's namespace, a later
// rule for the same prefix replacing an earlier one. Mirrors Blink
// StyleSheetContents::ParserAddNamespace
// (core/css/style_sheet_contents.cc:419-427 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ss *Stylesheet) parserAddNamespace(prefix, uri string) {
	next := &sheetNamespaces{prefixes: map[string]string{}}
	if ss.namespaces != nil {
		next.defaultURI = ss.namespaces.defaultURI
		maps.Copy(next.prefixes, ss.namespaces.prefixes)
	}
	if prefix == "" {
		next.defaultURI = uri
	} else {
		next.prefixes[unescapeName(prefix)] = uri
	}
	var key strings.Builder
	fmt.Fprintf(&key, "%q", next.defaultURI)
	for _, p := range slices.Sorted(maps.Keys(next.prefixes)) {
		fmt.Fprintf(&key, " %q=%q", p, next.prefixes[p])
	}
	next.key = key.String()
	ss.namespaces = next
}

// sheetNamespaces is what a sheet's @namespace rules declare, as a
// selector parsed in the sheet sees it: StyleSheetContents'
// default_namespace_ and namespaces_ (core/css/style_sheet_contents.h:
// 302-303 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is immutable: each
// @namespace rule makes a new one. A nil *sheetNamespaces is a parse with
// no style sheet (CSSSelectorParser's null style_sheet_,
// core/css/parser/css_selector_parser.cc:2339-2342 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type sheetNamespaces struct {
	// defaultURI is the default namespace; "" when the sheet has none
	// (any namespace, Blink's g_star_atom).
	defaultURI string
	prefixes   map[string]string
	// key spells the declarations, for the matcher's parse cache: sheets
	// that declare the same namespaces share their cached parses. It is
	// never "".
	key string
}

// noNamespaces are the namespaces of a sheet with no @namespace rule.
var noNamespaces = &sheetNamespaces{key: `""`}

// selectorNamespaces returns the sheet's namespaces for a selector parse;
// nil for no sheet. The @namespace ordering gate (allowedRules) makes them
// final before the sheet's first style rule.
func (ss *Stylesheet) selectorNamespaces() *sheetNamespaces {
	switch {
	case ss == nil:
		return nil
	case ss.namespaces == nil:
		return noNamespaces
	}
	return ss.namespaces
}

// DefaultNamespace is the URI of the sheet's default-namespace
// `@namespace <uri>;` rule; "" when it has none (Blink's g_star_atom, any
// namespace). Mirrors StyleSheetContents::DefaultNamespace
// (core/css/style_sheet_contents.h:76 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ss *Stylesheet) DefaultNamespace() string {
	return ss.selectorNamespaces().defaultURI
}

// cacheKey identifies n in the matcher's parse cache; "" only for nil.
func (n *sheetNamespaces) cacheKey() string {
	if n == nil {
		return ""
	}
	return n.key
}

// namespaceURIFromPrefix is the namespace a named prefix stands for; false
// when no @namespace rule declares it, or with no style sheet, where a
// named prefix is a syntax error. Mirrors the named-prefix tail of
// CSSSelectorParser::DetermineNamespace
// (core/css/parser/css_selector_parser.cc:2327-2344) and
// StyleSheetContents::NamespaceURIFromPrefix
// (core/css/style_sheet_contents.cc:429-433), both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func (n *sheetNamespaces) namespaceURIFromPrefix(prefix string) (string, bool) {
	if n == nil {
		return "", false
	}
	uri, ok := n.prefixes[prefix]
	return uri, ok
}

// resolveNamespaces resolves the selector's namespaces against the sheet
// it was parsed in, as Blink's CSSSelectorParser does at parse time, and
// reports whether the selector is valid: false when it names a prefix no
// @namespace rule declares (DetermineNamespace's null namespace fails the
// parse, css_selector_parser.cc:1377-1382, :1549-1552 and :2361-2365 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
//   - A type or universal selector written with a named `prefix|` takes
//     that prefix's namespace; `*|` is any namespace. Divergence: `|tag`
//     (no namespace, Blink's g_empty_atom) and a prefix declared as ""
//     keep meaning any namespace (SelectorPart.NamespaceURI).
//   - One written without a `prefix|` takes the default namespace:
//     DetermineNamespace(null prefix) -> DefaultNamespace()
//     (:2327-2331), for a type-only compound (:1368-1389) and for a type
//     selector PrependTypeSelectorIfNeeded prepends to a longer compound
//     (:2346-2371).
//   - A compound without a type selector takes it too, as the implicit
//     `ns|*` PrependTypeSelectorIfNeeded prepends whenever
//     DefaultNamespace() is not `*`, so under an XHTML default
//     `.container` is `xhtml|*.container`.
//   - Except the subject compound of a functional pseudo-class argument
//     with no type selector: with resistDefaultNamespace (Blink
//     resist_default_namespace_, set for :is/:where/:has/:not) the last
//     compound ignores the default namespace (ignore_default_namespace_,
//     :1363-1366), so `*|*:is(:disabled)` still matches in any namespace
//     (is-default-ns-002). Like Blink's AtEndIgnoringWhitespace check, only
//     the last branch of the argument list qualifies: parseNestedSelector
//     passes resistDefaultNamespace false for the others.
//   - An attribute selector's named prefix must be declared
//     (ConsumeAttribute, :1549-1552). Divergence: a declared one still
//     matches no attribute, louis14's attributes having no namespace.
//   - The argument of :not(), :has() and :nth-child(of) is resolved too:
//     an invalid branch there invalidates the selector. A forgiving list
//     (:is(), :where()) only loses the branch, which the matcher drops
//     when it re-parses the argument (parseNestedSelector) and which no
//     longer counts in the selector's specificity; with unforgiving
//     (@supports selector(), where no list forgives:
//     CSSSelectorParser::in_supports_parsing_) it invalidates too.
//
// With a nil namespaces (no style sheet) there is no default namespace and
// every named prefix is invalid. No Blink analog for running this after
// parsing: louis14's parseSelector takes no sheet context because it also
// serves context-free callers (ParseSelector for pkg/js).
func (s *Selector) resolveNamespaces(namespaces *sheetNamespaces, resistDefaultNamespace, unforgiving bool) bool {
	s.namespaces = namespaces
	subject := len(s.Parts) - 1
	recount := false
	for i := range s.Parts {
		p := &s.Parts[i]
		switch {
		case p.hasNamespacePrefix:
			if p.namespacePrefix != "" {
				uri, ok := namespaces.namespaceURIFromPrefix(p.namespacePrefix)
				if !ok {
					return false
				}
				p.NamespaceURI = uri
			}
		case namespaces != nil && (p.Element != "" || !resistDefaultNamespace || i != subject):
			p.NamespaceURI = namespaces.defaultURI
		}
		for _, attr := range p.Attributes {
			if attr.namespacePrefix == "" {
				continue
			}
			if _, ok := namespaces.namespaceURIFromPrefix(attr.namespacePrefix); !ok {
				return false
			}
		}
		for _, pc := range p.PseudoClasses {
			// Only a prefix can fail to resolve.
			if !strings.Contains(pc, "|") {
				continue
			}
			if !nestedSelectorsResolve(pc, namespaces, unforgiving) {
				return false
			}
			recount = true
		}
	}
	// Only a prefix can fail to resolve here too.
	arguments := []string{s.slotted}
	if s.part != nil {
		arguments = append(arguments, s.part.pseudoClasses)
	}
	for _, text := range arguments {
		if !strings.Contains(text, "|") {
			continue
		}
		argument := parseSelector(text)
		if !argument.resolveNamespaces(namespaces, false, unforgiving) {
			return false
		}
		recount = true
	}
	if recount {
		// A forgiving list may have lost its most specific selector.
		s.Specificity = s.computeSpecificity(func(sel string) (int, bool) {
			nested := parseSelector(sel)
			ok := nested.resolveNamespaces(namespaces, true, unforgiving)
			return nested.Specificity, ok
		})
	}
	return true
}

// nestedSelectorsResolve reports whether the selectors in the argument of
// the pseudo-class pc resolve against namespaces
// (Selector.resolveNamespaces), those of a forgiving list only when
// unforgiving.
func nestedSelectorsResolve(pc string, namespaces *sheetNamespaces, unforgiving bool) bool {
	open := strings.IndexByte(pc, '(')
	if open < 0 {
		return true
	}
	// A pseudo-class name is ASCII case-insensitive.
	name := asciiToLower(pc[:open])
	arg := functionalPseudoArg(pc, pc[:open+1])
	switch {
	case name == "nth-child" || name == "nth-last-child":
		var hasOf bool
		if _, arg, hasOf = splitNthChildArg(arg); !hasOf {
			return true
		}
	case !pseudoClassUsesSelectorArg(name):
		return true
	case (name == "is" || name == "where") && !unforgiving:
		return true
	}
	for _, branch := range SplitTopLevelCommas(arg) {
		// :has() takes relative selectors: the leading combinator is not
		// part of the compound it precedes (matchesHas).
		if name == "has" && branch != "" && strings.IndexByte(">+~", branch[0]) >= 0 {
			branch = trimCSSSpace(branch[1:])
		}
		if branch == "" {
			continue
		}
		nested := parseSelector(branch)
		if !nested.resolveNamespaces(namespaces, true, unforgiving) {
			return false
		}
	}
	return true
}

// resolveNamespaces resolves the scope's <scope-start> and <scope-end>
// selectors (Selector.resolveNamespaces), which are parsed with the
// sheet's context too (StyleScope::Consume, style_scope.cc:86-139 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and reports whether all are
// valid.
func (scope *StyleScope) resolveNamespaces(namespaces *sheetNamespaces) bool {
	ok := true
	for _, list := range [][]Selector{scope.from, scope.to} {
		for i := range list {
			ok = list[i].resolveNamespaces(namespaces, false, false) && ok
		}
	}
	return ok
}

// selectorResolves reports whether the selector text sel is valid in
// namespaces (Selector.resolveNamespaces).
func selectorResolves(sel string, namespaces *sheetNamespaces, unforgiving bool) bool {
	// Only a prefix can fail to resolve.
	if !strings.Contains(sel, "|") {
		return true
	}
	parsed := parseSelector(sel)
	return parsed.resolveNamespaces(namespaces, false, unforgiving)
}

// topLevelRuleResolves reports whether namespaces leave the top-level rule
// text, which isValidTopLevelRule accepts, a rule: false for a style rule
// with a selector that names an undeclared prefix, and for an @scope with
// one in its prelude (StyleScope.resolveNamespaces).
func topLevelRuleResolves(text string, namespaces *sheetNamespaces) bool {
	// Only a prefix can fail to resolve.
	if !strings.Contains(text, "|") {
		return true
	}
	openPos := indexTopLevel(text, '{')
	if openPos < 0 {
		return true
	}
	if !strings.HasPrefix(text, "@") {
		for _, sel := range SplitTopLevelCommas(text[:openPos]) {
			if !selectorResolves(sel, namespaces, false) {
				return false
			}
		}
		return true
	}
	id, prelude := consumeAtKeyword(text[:openPos])
	if id != CSSAtRuleScope {
		return true
	}
	scope, ok := consumeStyleScope(prelude)
	return !ok || scope.resolveNamespaces(namespaces)
}

// parserAppendRules resolves rules' selectors against this sheet's
// namespaces and appends the valid ones. Every own-sheet style rule
// (including rules nested in @media/@supports/@container/@layer) enters the
// sheet here, and the @namespace ordering gate in ParseStylesheet guarantees
// the namespaces are final before the first one does. @import'ed rules are
// appended by resolveAtImport already resolved against their own sheet.
// Mirrors Blink StyleSheetContents::ParserAppendRule
// (core/css/style_sheet_contents.cc:183 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// One invalid selector invalidates its whole list, and so the rule
// (CSSSelectorParser::ConsumeComplexSelectorList, css_selector_parser.cc:277
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the flat Rules of one
// selector list are those sharing a declaration block (parseRules; the
// rules reach here through conditional bodies parsed with no sheet, so the
// list is voided here, not there). An
// @scope whose <scope-start> or <scope-end> is invalid is no rule either
// (StyleScope::Consume, style_scope.cc:86-139), taking its rules with it.
func (ss *Stylesheet) parserAppendRules(rules []Rule) {
	namespaces := ss.selectorNamespaces()
	// scopeValid holds whether a scope and its ancestors resolve; an
	// @scope's rules share it.
	scopeValid := map[*StyleScope]bool{}
	var scopeResolves func(scope *StyleScope) bool
	scopeResolves = func(scope *StyleScope) bool {
		if scope == nil {
			return true
		}
		ok, seen := scopeValid[scope]
		if !seen {
			ok = scopeResolves(scope.parent)
			ok = scope.resolveNamespaces(namespaces) && ok
			scopeValid[scope] = ok
		}
		return ok
	}
	var invalidLists map[*DeclarationResult]bool
	for i := range rules {
		if rules[i].Selector.resolveNamespaces(namespaces, false, false) && scopeResolves(rules[i].Scope) {
			continue
		}
		if invalidLists == nil {
			invalidLists = map[*DeclarationResult]bool{}
		}
		invalidLists[rules[i].DeclarationResult] = true
	}
	if invalidLists == nil {
		ss.Rules = append(ss.Rules, rules...)
		return
	}
	for i := range rules {
		if !invalidLists[rules[i].DeclarationResult] {
			ss.Rules = append(ss.Rules, rules[i])
		}
	}
}
