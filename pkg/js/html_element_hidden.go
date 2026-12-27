package js

import (
	"github.com/dop251/goja"

	"louis14/pkg/html"
)

// This file is HTMLElement's hidden attribute, `(boolean or unrestricted
// double or DOMString)?` (core/html/html_element.idl:33 @
// feb46ee808abee961e9321277b70b55697d3f8ad).

// hidden mirrors HTMLElement::hidden (core/html/html_element.cc:1238-1250 @
// feb46ee808abee961e9321277b70b55697d3f8ad): false with no hidden content
// attribute, "until-found" when it has that keyword, and true for any other
// value.
func (e *elementAccessor) hidden() goja.Value {
	value, ok := e.node.GetAttribute("hidden")
	switch {
	case !ok:
		return e.ctx.vm.ToValue(false)
	case asciiLower(value) == html.HiddenUntilFound:
		return e.ctx.vm.ToValue(html.HiddenUntilFound)
	}
	return e.ctx.vm.ToValue(true)
}

// setHidden mirrors HTMLElement::setHidden (core/html/html_element.cc:
// 1252-1286 @ feb46ee808abee961e9321277b70b55697d3f8ad). As Web IDL converts a
// value to the union, null and undefined are null, a boolean or a number is
// that, and anything else, a Boolean or Number object too, is its string.
func (e *elementAccessor) setHidden(val goja.Value) {
	if goja.IsNull(val) || goja.IsUndefined(val) {
		e.removeAttribute("hidden")
		return
	}
	if _, isObject := val.(*goja.Object); !isObject {
		switch val.Export().(type) {
		case bool, int64, float64:
			// false, 0 and NaN, which are what ToBoolean makes false.
			e.setBooleanAttribute("hidden", val.ToBoolean())
			return
		}
	}
	s := val.String()
	if asciiLower(s) == html.HiddenUntilFound {
		e.setAttribute("hidden", html.HiddenUntilFound)
		return
	}
	e.setBooleanAttribute("hidden", s != "")
}
