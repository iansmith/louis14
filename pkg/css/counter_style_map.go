package css

import (
	"sync"
)

// CounterStyleMap maps counter style names to the counter styles of one
// scope: Blink's CounterStyleMap (core/css/counter_style_map.{h,cc} and
// ua_counter_style_map.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The
// UA map holds the predefined styles; an author map holds a document's
// @counter-style rules and falls back to the UA map. louis14 has no user
// sheets and no shadow tree scopes, so those two are the whole chain
// (CounterStyleMap::GetAncestorMap, counter_style_map.cc:101-124).
type CounterStyleMap struct {
	// ua is true for the UA map, Blink's map with no owner document.
	ua            bool
	counterStyles map[string]*CounterStyle
}

// uaCounterStyleMapMu guards the UA map, which creates its styles on demand
// (CreateUACounterStyle) while documents may lay out concurrently. A
// CounterStyle is immutable once its map has resolved its references.
var uaCounterStyleMapMu sync.Mutex

var uaCounterStyleMap = &CounterStyleMap{ua: true, counterStyles: map[string]*CounterStyle{}}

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
	uaCounterStyleMapMu.Lock()
	defer uaCounterStyleMapMu.Unlock()
	m := &CounterStyleMap{counterStyles: make(map[string]*CounterStyle, len(rules))}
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
	if !m.ua {
		return uaCounterStyleMap.findCounterStyleAcrossScopes(name)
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

// FindCounterStyleAcrossScopes is StyleEngine::FindCounterStyleAcrossScopes
// (core/css/style_engine.cc:4749-4771 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the counter style a counter()
// or list-style-type name refers to, 'decimal' when nothing defines it. A
// nil map is a document with no @counter-style rule. The name is matched as
// ConsumeCounterStyleName leaves it: ASCII-lowercased when that names a
// predefined style (core/css/properties/css_parsing_utils.cc:9812-9839,
// same commit).
func (m *CounterStyleMap) FindCounterStyleAcrossScopes(name string) *CounterStyle {
	uaCounterStyleMapMu.Lock()
	defer uaCounterStyleMapMu.Unlock()
	if m == nil {
		m = uaCounterStyleMap
	}
	if cs := m.findCounterStyleAcrossScopes(predefinedCounterStyleName(name)); cs != nil {
		return cs
	}
	return decimalCounterStyle()
}
