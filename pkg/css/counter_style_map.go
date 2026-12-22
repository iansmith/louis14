package css

import (
	"sync"

	"louis14/pkg/html"
)

// CounterStyleMap maps counter style names to the counter styles of one
// scope: Blink's CounterStyleMap (core/css/counter_style_map.{h,cc} and
// ua_counter_style_map.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The
// UA map holds the predefined styles; an author map holds the
// @counter-style rules of one tree scope and falls back to the author map
// of the nearest scope around it that has one, then to the UA map
// (CounterStyleMap::GetAncestorMap, counter_style_map.cc:101-124). louis14
// has no user sheets, so there is no user map between the two.
type CounterStyleMap struct {
	// ancestor is the map GetAncestorMap finds: nil for the UA map, Blink's
	// map with no owner document, alone.
	ancestor      *CounterStyleMap
	counterStyles map[string]*CounterStyle
}

// uaCounterStyleMapMu guards the UA map, which creates its styles on demand
// (CreateUACounterStyle) while documents may lay out concurrently. A
// CounterStyle is immutable once its map has resolved its references.
var uaCounterStyleMapMu sync.Mutex

var uaCounterStyleMap = &CounterStyleMap{counterStyles: map[string]*CounterStyle{}}

// decimalStyle is the 'decimal' counter style, created before anything can
// ask for a counter style so that a fallback loop reads it without the lock.
var decimalStyle *CounterStyle

func init() { decimalStyle = uaCounterStyleMap.findCounterStyleAcrossScopes(counterStyleDecimal) }

// decimalCounterStyle is CounterStyle::GetDecimal (counter_style.cc:589-596).
func decimalCounterStyle() *CounterStyle { return decimalStyle }

// NewAuthorCounterStyleMap is CounterStyleMap::CreateAuthorCounterStyleMap
// followed by AddCounterStyles and ResolveReferences (counter_style_map.cc:
// 55-59, :70-99, :249-274) for the document's @counter-style rules in order: a
// later rule of a name replaces an earlier one (no cascade layers here),
// and a rule with invalid symbols defines nothing.
func NewAuthorCounterStyleMap(rules []CounterStyleRule) *CounterStyleMap {
	return newAuthorCounterStyleMap(rules, nil)
}

// newAuthorCounterStyleMap is NewAuthorCounterStyleMap for the rules of any
// tree scope, with the author map its names fall back to; nil when that is
// the UA map.
func newAuthorCounterStyleMap(rules []CounterStyleRule, ancestor *CounterStyleMap) *CounterStyleMap {
	uaCounterStyleMapMu.Lock()
	defer uaCounterStyleMapMu.Unlock()
	if ancestor == nil {
		ancestor = uaCounterStyleMap
	}
	m := &CounterStyleMap{ancestor: ancestor, counterStyles: make(map[string]*CounterStyle, len(rules))}
	for i := range rules {
		if cs := newCounterStyle(&rules[i]); cs != nil {
			m.counterStyles[rules[i].Name] = cs
		}
	}
	for _, cs := range m.counterStyles {
		m.resolveReferences(cs)
	}
	return m
}

// resolveReferences resolves the 'extends' and 'fallback' names of one
// style, as ResolveReferences does for each (counter_style_map.cc:259-265).
func (m *CounterStyleMap) resolveReferences(cs *CounterStyle) {
	if cs.system == CounterStyleSystemUnresolvedExtends {
		m.resolveExtendsFor(cs)
	}
	if cs.fallbackStyle == nil {
		m.resolveFallbackFor(cs)
	}
}

// findCounterStyleAcrossScopes is CounterStyleMap::
// FindCounterStyleAcrossScopes (counter_style_map.cc:126-143): nil when no
// scope defines the name. The UA map creates its style on the first request
// (CreateUACounterStyle, ua_counter_style_map.cc:508-535).
func (m *CounterStyleMap) findCounterStyleAcrossScopes(name string) *CounterStyle {
	if cs, ok := m.counterStyles[name]; ok {
		return cs
	}
	if m.ancestor != nil {
		return m.ancestor.findCounterStyleAcrossScopes(name)
	}
	body, ok := uaCounterStyleRules[name]
	if !ok {
		return nil
	}
	rule := parseCounterStyleDescriptors(name, body, true)
	cs := newCounterStyle(&rule)
	m.counterStyles[name] = cs
	m.resolveReferences(cs)
	return cs
}

// resolveExtendsFor is CounterStyleMap::ResolveExtendsFor
// (counter_style_map.cc:145-193): the styles of an 'extends' cycle, and a
// style extending a name no scope defines, extend 'decimal'.
func (m *CounterStyleMap) resolveExtendsFor(counterStyle *CounterStyle) {
	extendsChain := []*CounterStyle{counterStyle}
	unresolved := map[*CounterStyle]bool{}
	for {
		back := extendsChain[len(extendsChain)-1]
		unresolved[back] = true
		next := m.findCounterStyleAcrossScopes(back.extendsName)
		extendsChain = append(extendsChain, next)
		if next == nil || next.system != CounterStyleSystemUnresolvedExtends || unresolved[next] {
			break
		}
	}
	back := func() *CounterStyle { return extendsChain[len(extendsChain)-1] }
	pop := func() { extendsChain = extendsChain[:len(extendsChain)-1] }

	if back() != nil && back().system == CounterStyleSystemUnresolvedExtends {
		cycleStart := back()
		for {
			back().resolveExtends(decimalCounterStyle())
			pop()
			if back() == cycleStart {
				break
			}
		}
	}

	next := back()
	for len(extendsChain) > 1 {
		pop()
		if next != nil {
			back().resolveExtends(next)
		} else {
			back().resolveExtends(decimalCounterStyle())
		}
		next = back()
	}
}

// resolveFallbackFor is CounterStyleMap::ResolveFallbackFor
// (counter_style_map.cc:195-210).
func (m *CounterStyleMap) resolveFallbackFor(counterStyle *CounterStyle) {
	counterStyle.fallbackStyle = m.findCounterStyleAcrossScopes(counterStyle.fallbackName)
	if counterStyle.fallbackStyle == nil {
		counterStyle.fallbackStyle = decimalCounterStyle()
	}
}

// FindCounterStyleAcrossScopes is the end of StyleEngine::
// FindCounterStyleAcrossScopes (core/css/style_engine.cc:4749-4771 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with m the map it chose: the
// counter style a counter() or list-style-type name refers to, 'decimal'
// when nothing defines it. A nil map is one of no scope with an
// @counter-style rule. name is as ConsumeCounterStyleName leaves it
// (counterStyleReference).
func (m *CounterStyleMap) FindCounterStyleAcrossScopes(name string) *CounterStyle {
	uaCounterStyleMapMu.Lock()
	defer uaCounterStyleMapMu.Unlock()
	if m == nil {
		m = uaCounterStyleMap
	}
	if cs := m.findCounterStyleAcrossScopes(name); cs != nil {
		return cs
	}
	return decimalCounterStyle()
}

// TreeScopeCounterStyleMaps holds the author counter style map of each tree
// scope of one document, built from the scope's active sheets when first
// asked for. No Blink type: there each scope's ScopedStyleResolver owns its
// map (ScopedStyleResolver::AddCounterStyleRules, core/css/resolver/
// scoped_style_resolver.cc:107-112, and CounterStyleMap::
// GetAuthorCounterStyleMap, core/css/counter_style_map.cc:40-46, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and the StyleEngine walks them;
// louis14 keeps no resolver between two questions.
type TreeScopeCounterStyleMaps struct {
	documentSheets                []*Stylesheet
	viewportWidth, viewportHeight float64
	// maps holds for a scope its author map, or that of the nearest scope
	// around it that has one: nil when none has. The document's scope has
	// the key nil.
	maps map[*html.TreeScope]*CounterStyleMap
}

// NewTreeScopeCounterStyleMaps returns the maps of a document whose active
// sheets (ActiveDocumentStylesheets) are documentSheets, in a viewport of
// the given size.
func NewTreeScopeCounterStyleMaps(documentSheets []*Stylesheet, viewportWidth, viewportHeight float64) *TreeScopeCounterStyleMaps {
	return &TreeScopeCounterStyleMaps{
		documentSheets: documentSheets,
		viewportWidth:  viewportWidth, viewportHeight: viewportHeight,
		maps: map[*html.TreeScope]*CounterStyleMap{},
	}
}

// FindCounterStyleAcrossScopes is StyleEngine::FindCounterStyleAcrossScopes
// (core/css/style_engine.cc:4749-4771 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the counter style name refers
// to in scope, looked up in the author map of scope or of the nearest scope
// around it that has one. scope is the one of the declaration that gave the
// name (Style.ListStyleTypeTreeScope); nil is taken for the document's.
func (s *TreeScopeCounterStyleMaps) FindCounterStyleAcrossScopes(name string, scope *html.TreeScope) *CounterStyle {
	return s.nearestAuthorCounterStyleMap(scope).FindCounterStyleAcrossScopes(name)
}

// nearestAuthorCounterStyleMap returns the author map of scope, one made
// only for a scope whose active sheets hold an @counter-style rule
// (CounterStyleMap::GetAuthorCounterStyleMap, core/css/counter_style_map.cc:
// 40-46 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), or else that of the
// nearest scope around it that has one, which is also the ancestor of
// scope's own (GetAncestorMap, :101-109); nil when none has.
func (s *TreeScopeCounterStyleMaps) nearestAuthorCounterStyleMap(scope *html.TreeScope) *CounterStyleMap {
	if scope != nil && !scope.RootNode().IsShadowRoot() {
		scope = nil // the document's, under one key
	}
	if m, ok := s.maps[scope]; ok {
		return m
	}
	var m *CounterStyleMap
	if scope != nil {
		// A shadow tree whose host is in no scope has no parent scope,
		// and nil is taken for the document's.
		m = s.nearestAuthorCounterStyleMap(scope.ParentTreeScope())
	}
	resolver := treeScopeResolver(scope, s.documentSheets, s.viewportWidth, s.viewportHeight)
	if rules := counterStyleRules(resolver.activeStyleSheets); len(rules) > 0 {
		m = newAuthorCounterStyleMap(rules, m)
	}
	s.maps[scope] = m
	return m
}

// counterStyleRules returns the @counter-style rules of sheets, in order.
func counterStyleRules(sheets []*Stylesheet) []CounterStyleRule {
	var rules []CounterStyleRule
	for _, sheet := range sheets {
		rules = append(rules, sheet.CounterStyles...)
	}
	return rules
}
