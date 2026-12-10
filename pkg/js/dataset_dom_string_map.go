package js

import (
	"sort"
	"strings"

	"louis14/pkg/css"

	"github.com/dop251/goja"
)

// Every Blink reference in this file is at Chromium
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; "dataset_dom_string_map.cc" is
// third_party/blink/renderer/core/dom/dataset_dom_string_map.cc.

// datasetDOMStringMap is blink::DatasetDOMStringMap
// (third_party/blink/renderer/core/dom/dataset_dom_string_map.h): the live
// DOMStringMap over an element's data-* attributes that HTMLElement.dataset
// returns. Its goja.DynamicObject methods are the named-property
// operations: Get is item, Has is Contains, Set is SetItem, Delete is
// DeleteItem and Keys is GetNames.
type datasetDOMStringMap struct {
	// element is blink::DatasetDOMStringMap::element_.
	element *elementAccessor
}

// datasetMap is blink::Element::dataset
// (third_party/blink/renderer/core/dom/element.cc:11457-11465): the
// element's DatasetDOMStringMap, made on first use and kept
// (HTMLElement.dataset is [SameObject]). Named datasetMap because Go does
// not allow a method and the field holding its result to share a name.
func (e *elementAccessor) datasetMap() goja.Value {
	if e.dataset == nil {
		e.dataset = e.ctx.vm.NewDynamicObject(&datasetDOMStringMap{element: e})
	}
	return e.dataset
}

// dataAttributePrefix is the "data-" literal of dataset_dom_string_map.cc
// (the 5 its loops start from).
const dataAttributePrefix = "data-"

// isASCIILower is blink::IsAsciiLower and isASCIIUpper is
// blink::IsAsciiUpper
// (third_party/blink/renderer/platform/wtf/text/ascii_ctype.h).
func isASCIILower(c byte) bool { return c >= 'a' && c <= 'z' }
func isASCIIUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

// isValidAttributeName is blink::IsValidAttributeName, file-static in
// dataset_dom_string_map.cc:36-49.
func isValidAttributeName(name string) bool {
	if !strings.HasPrefix(name, dataAttributePrefix) {
		return false
	}
	for i := len(dataAttributePrefix); i < len(name); i++ {
		if isASCIIUpper(name[i]) {
			return false
		}
	}
	return true
}

// convertAttributeNameToPropertyName is
// blink::ConvertAttributeNameToPropertyName, file-static in
// dataset_dom_string_map.cc:51-70: a
// "-" followed by an ASCII lowercase letter becomes that letter in
// uppercase.
func convertAttributeNameToPropertyName(name string) string {
	var b strings.Builder
	for i := len(dataAttributePrefix); i < len(name); i++ {
		c := name[i]
		if c == '-' && i+1 < len(name) && isASCIILower(name[i+1]) {
			b.WriteByte(name[i+1] - 'a' + 'A')
			i++
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// propertyNameMatchesAttributeName is
// blink::PropertyNameMatchesAttributeName, file-static in
// dataset_dom_string_map.cc:72-121.
func propertyNameMatchesAttributeName(propertyName, attributeName string) bool {
	if !strings.HasPrefix(attributeName, dataAttributePrefix) {
		return false
	}
	a, p := len(dataAttributePrefix), 0
	wordBoundary := false
	for a < len(attributeName) && p < len(propertyName) {
		c := attributeName[a]
		if c == '-' && a+1 < len(attributeName) && isASCIILower(attributeName[a+1]) {
			wordBoundary = true
		} else {
			if wordBoundary && isASCIILower(c) {
				c = c - 'a' + 'A'
			}
			if c != propertyName[p] {
				return false
			}
			p++
			wordBoundary = false
		}
		a++
	}
	return a == len(attributeName) && p == len(propertyName)
}

// isValidPropertyName is blink::IsValidPropertyName, file-static in
// dataset_dom_string_map.cc:123-131.
func isValidPropertyName(name string) bool {
	for i := 0; i+1 < len(name); i++ {
		if name[i] == '-' && isASCIILower(name[i+1]) {
			return false
		}
	}
	return true
}

// convertPropertyNameToAttributeName is
// blink::ConvertPropertyNameToAttributeName, file-static in
// dataset_dom_string_map.cc:135-151.
func convertPropertyNameToAttributeName(name string) string {
	var b strings.Builder
	b.WriteString(dataAttributePrefix)
	for i := 0; i < len(name); i++ {
		c := name[i]
		if isASCIIUpper(c) {
			b.WriteByte('-')
			c = c - 'A' + 'a'
		}
		b.WriteByte(c)
	}
	return b.String()
}

// isValidAttributeLocalName is blink::Document::IsValidAttributeLocalName
// (third_party/blink/renderer/core/dom/document.cc:7377-7383) with the
// blink::ParseAttributeLocalName it calls (document.cc:572-585): at least
// one character, and no ASCII whitespace, NUL, "/", "=" or ">".
func isValidAttributeLocalName(name string) bool {
	return name != "" && !strings.ContainsAny(name, "\t\n\f\r \x00/=>")
}

// matchingAttribute returns the name of the attribute that name selects.
// No Blink analog as a function: it is the attribute loop that
// blink::DatasetDOMStringMap::item and ::Contains each run
// (dataset_dom_string_map.cc:161-178), shared here by Get and Has.
// Blink matches against every attribute, but an HTML element's attribute
// names are ASCII-lowercased when set (blink::Element::LowercaseIfNecessary,
// third_party/blink/renderer/core/dom/element.cc:2220), which
// louis14's setAttribute does not do; the IsValidAttributeName filter keeps
// an attribute with uppercase after "data-" from backing a property, as
// GetNames already does, and leaves at most one attribute per name.
func (d *datasetDOMStringMap) matchingAttribute(name string) (string, bool) {
	for attr := range d.element.node.Attributes {
		if isValidAttributeName(attr) && propertyNameMatchesAttributeName(name, attr) {
			return attr, true
		}
	}
	return "", false
}

// Get is blink::DatasetDOMStringMap::item
// (dataset_dom_string_map.cc:161-169). A name with no attribute is not
// intercepted: nil sends the lookup on to the prototype chain.
func (d *datasetDOMStringMap) Get(key string) goja.Value {
	if attr, ok := d.matchingAttribute(key); ok {
		return d.element.ctx.vm.ToValue(d.element.node.Attributes[attr])
	}
	return nil
}

// Set is blink::DatasetDOMStringMap::SetItem
// (dataset_dom_string_map.cc:180-192).
func (d *datasetDOMStringMap) Set(key string, val goja.Value) bool {
	if !isValidPropertyName(key) {
		d.element.ctx.throwDOMException(&css.RuleMutationError{
			Name:    "SyntaxError",
			Message: "'" + key + "' is not a valid property name.",
		})
	}
	// The name check of blink::Element::SetAttributeHinted
	// (third_party/blink/renderer/core/dom/element.cc:13535-13541), which
	// SetItem reaches through Element::setAttribute.
	attr := convertPropertyNameToAttributeName(key)
	if !isValidAttributeLocalName(attr) {
		d.element.ctx.throwDOMException(&css.RuleMutationError{
			Name:    "InvalidCharacterError",
			Message: "'" + attr + "' is not a valid attribute name.",
		})
	}
	d.element.setAttribute(attr, val.String())
	return true
}

// Has is blink::DatasetDOMStringMap::Contains
// (dataset_dom_string_map.cc:171-178).
func (d *datasetDOMStringMap) Has(key string) bool {
	_, ok := d.matchingAttribute(key)
	return ok
}

// Delete is blink::DatasetDOMStringMap::DeleteItem
// (dataset_dom_string_map.cc:194-203). A DeleteItem that removes nothing is
// not intercepted, and the ordinary delete of an absent property succeeds.
func (d *datasetDOMStringMap) Delete(key string) bool {
	if isValidPropertyName(key) {
		attr := convertPropertyNameToAttributeName(key)
		if _, ok := d.element.node.Attributes[attr]; ok {
			d.element.removeAttribute(attr)
		}
	}
	return true
}

// Keys is blink::DatasetDOMStringMap::GetNames
// (dataset_dom_string_map.cc:153-159).
// Blink lists the names in attribute order; html.Node keeps its attributes
// in an unordered map, so they are listed in attribute-name order.
func (d *datasetDOMStringMap) Keys() []string {
	var attrs []string
	for attr := range d.element.node.Attributes {
		if isValidAttributeName(attr) {
			attrs = append(attrs, attr)
		}
	}
	sort.Strings(attrs)
	names := make([]string, len(attrs))
	for i, attr := range attrs {
		names[i] = convertAttributeNameToPropertyName(attr)
	}
	return names
}
