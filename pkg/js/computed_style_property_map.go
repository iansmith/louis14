package js

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// This file ports Blink's ComputedStylePropertyMap (core/css/cssom/
// computed_style_property_map.cc; the lines cited are the same at
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the map of an element's computed
// values. The values are computedCSSValue's, which getComputedStyle has too;
// a property that has no value there (LOU-669) is not in the map either.

// computedStylePropertyMap is the StylePropertyMapReadOnly of an element.
type computedStylePropertyMap struct {
	ctx  *domContext
	node *html.Node
}

// computedStyleMap returns the element's one map (Document::ComputedStyleMap,
// core/dom/document.cc:9639 @ feb46ee808abee961e9321277b70b55697d3f8ad, :9438
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) computedStyleMap(element *html.Node) *goja.Object {
	ctx.engine.mayReadStyleImages = true
	m := ctx.computedStyleMaps[element]
	if m == nil {
		m = ctx.stylePropertyMapReadOnlyType.wrap(&computedStylePropertyMap{ctx: ctx, node: element})
		ctx.computedStyleMaps[element] = m
	}
	return m
}

// updateStyle brings the element's computed style up to date and returns it,
// nil for an element that is not in the document (:67).
func (m *computedStylePropertyMap) updateStyle() *css.Style {
	m.ctx.updateStyleAndLayoutTree()
	return m.ctx.layoutStyles[m.node]
}

// getAll returns the typed values of the property, none when it has no value
// (GetProperty, :93, GetCustomProperty, :122, and SerializationForShorthand,
// :174).
func (m *computedStylePropertyMap) getAll(property string) []*cssStyleValue {
	return m.values(m.updateStyle(), property)
}

func (m *computedStylePropertyMap) values(style *css.Style, property string) []*cssStyleValue {
	if style == nil {
		return nil
	}
	text := computedCSSValue(style, property)
	if _, isSet := style.Properties[property]; text == "" && !(isSet && strings.HasPrefix(property, "--")) {
		return nil
	}
	return m.ctx.cssValueToStyleValueVector(m.node, property, text)
}

// forEachProperty calls visit for every property that has a value, in the
// order of their names (:134).
func (m *computedStylePropertyMap) forEachProperty(visit func(property string, values []*cssStyleValue)) {
	style := m.updateStyle()
	for _, property := range computableProperties(style) {
		if values := m.values(style, property); len(values) > 0 {
			visit(property, values)
		}
	}
}

// size returns the number of properties that have a value (:24).
func (m *computedStylePropertyMap) size() int {
	size := 0
	m.forEachProperty(func(string, []*cssStyleValue) { size++ })
	return size
}

// computableProperties returns the sorted names of the properties style may
// have a value for: the computable properties of CSSComputedStyleDeclaration::
// ComputableProperties and the custom ones.
func computableProperties(style *css.Style) []string {
	if style == nil {
		return nil
	}
	names := map[string]bool{}
	add := func(name string) {
		isComputable := strings.HasPrefix(name, "--")
		switch cssPropertyKinds[name] {
		case typedLonghand, unsupportedLonghand:
			isComputable = !uncomputableLonghands[name]
		case cssShorthand:
			isComputable = computableShorthands[name]
		}
		if isComputable {
			names[name] = true
		}
	}
	for name := range cssValueFromComputedStyle {
		add(name)
	}
	for name := range style.Properties {
		add(resolveCSSPropertyID(name))
	}
	return slices.SortedFunc(maps.Keys(names), comparePropertyNames)
}

// comparePropertyNames orders the properties without a prefix before those
// with one and the custom ones last, each group by code point
// (ComparePropertyNames, :41).
func comparePropertyNames(a, b string) int {
	group := func(name string) int {
		switch {
		case strings.HasPrefix(name, "--"):
			return 2
		case strings.HasPrefix(name, "-"):
			return 1
		}
		return 0
	}
	return cmp.Or(cmp.Compare(group(a), group(b)), cmp.Compare(a, b))
}
