package js

import (
	"strings"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// This file ports Blink's StylePropertyMapReadOnly (core/css/cssom/
// style_property_map_read_only.idl) as StylePropertyMapReadOnlyMainThread
// implements it (style_property_map_read_only_main_thread.cc). The lines
// cited are of feb46ee808abee961e9321277b70b55697d3f8ad;
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b has the same code 10 to 16 lines
// earlier.

const stylePropertyMapReadOnlyInterface = "StylePropertyMapReadOnly"

// registerStylePropertyMapReadOnly defines the StylePropertyMapReadOnly
// interface.
func registerStylePropertyMapReadOnly(ctx *domContext) {
	vm := ctx.vm
	info := newWrapperTypeInfo[computedStylePropertyMap](vm, stylePropertyMapReadOnlyInterface, 0, nil)
	wrapValues := func(values []*cssStyleValue) *goja.Object {
		wrappers := make([]any, len(values))
		for i, value := range values {
			wrappers[i] = ctx.wrapCSSStyleValue(value)
		}
		return vm.NewArray(wrappers...)
	}

	info.attribute("size", func(m *computedStylePropertyMap) goja.Value { return vm.ToValue(m.size()) }, nil)
	// lookup defines a method that takes the name of a property and returns
	// what result makes of the property's values.
	lookup := func(name string, result func(values []*cssStyleValue) goja.Value) {
		info.method(name, 1, func(m *computedStylePropertyMap, call goja.FunctionCall) goja.Value {
			context := failedToExecute(name, stylePropertyMapReadOnlyInterface)
			requireArgumentCount(vm, context, call.Arguments, 1)
			propertyName := toDOMString(vm, context, call.Arguments[0]).String()
			property, ok := cssPropertyName(propertyName)
			if !ok {
				throwTypeError(vm, context+"Invalid propertyName: "+propertyName)
			}
			return result(m.getAll(property))
		})
	}
	lookup("get", func(values []*cssStyleValue) goja.Value { // :80
		if len(values) == 0 {
			return goja.Undefined()
		}
		return ctx.wrapCSSStyleValue(values[0])
	})
	lookup("getAll", func(values []*cssStyleValue) goja.Value { return wrapValues(values) })       // :121
	lookup("has", func(values []*cssStyleValue) goja.Value { return vm.ToValue(len(values) > 0) }) // :153
	// CreateIterationSource, :161.
	info.pairIterable(func(m *computedStylePropertyMap) []iterationPair {
		var pairs []iterationPair
		m.forEachProperty(func(property string, values []*cssStyleValue) {
			pairs = append(pairs, iterationPair{key: vm.ToValue(property), value: wrapValues(values)})
		})
		return pairs
	})
	ctx.stylePropertyMapReadOnlyType = info

	ctx.computedStyleMapFunction = operationOf(vm, "computedStyleMap", 0, func(this goja.Value) *html.Node {
		if node := ctx.unwrapNode(this); node != nil && node.Type == html.ElementNode {
			return node
		}
		return nil
	}, func(element *html.Node, _ goja.FunctionCall) goja.Value { return ctx.computedStyleMap(element) })
}

// cssPropertyName returns the name of the property that script calls name,
// an alias resolved, and whether there is one. Mirrors CSSPropertyName::From
// (core/css/css_property_name.cc) with UnresolvedCSSPropertyID.
func cssPropertyName(name string) (string, bool) {
	if strings.HasPrefix(name, "--") {
		return name, len(name) > len("--")
	}
	name = resolveCSSPropertyID(asciiLower(name))
	return name, cssPropertyKinds[name] != unknownProperty
}
