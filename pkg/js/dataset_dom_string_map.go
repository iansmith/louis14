package js

import (
	"sort"
	"strings"

	"louis14/pkg/css"

	"github.com/dop251/goja"
)

// datasetDOMStringMap is HTMLElement.dataset: a live DOMStringMap over the
// element's data-* attributes. Mirrors DatasetDOMStringMap
// (core/dom/dataset_dom_string_map.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type datasetDOMStringMap struct {
	element *elementAccessor
}

// datasetProxy returns e's dataset, one object per element
// (HTMLElement.dataset is [SameObject]).
func (e *elementAccessor) datasetProxy() goja.Value {
	if e.dataset == nil {
		e.dataset = e.ctx.vm.NewDynamicObject(&datasetDOMStringMap{element: e})
	}
	return e.dataset
}

const dataAttributePrefix = "data-"

func isASCIILower(c byte) bool { return c >= 'a' && c <= 'z' }
func isASCIIUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

// isValidAttributeName mirrors IsValidAttributeName
// (dataset_dom_string_map.cc:36-49).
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

// convertAttributeNameToPropertyName mirrors
// ConvertAttributeNameToPropertyName (dataset_dom_string_map.cc:51-70): a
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

// propertyNameMatchesAttributeName mirrors PropertyNameMatchesAttributeName
// (dataset_dom_string_map.cc:72-121).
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

// isValidPropertyName mirrors IsValidPropertyName
// (dataset_dom_string_map.cc:123-131).
func isValidPropertyName(name string) bool {
	for i := 0; i+1 < len(name); i++ {
		if name[i] == '-' && isASCIILower(name[i+1]) {
			return false
		}
	}
	return true
}

// convertPropertyNameToAttributeName mirrors
// ConvertPropertyNameToAttributeName (dataset_dom_string_map.cc:135-151).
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

// isValidAttributeLocalName mirrors Document::IsValidAttributeLocalName
// (core/dom/document.cc:7377-7383, ParseAttributeLocalName :572-585 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): at least one character, and no
// ASCII whitespace, NUL, "/", "=" or ">".
func isValidAttributeLocalName(name string) bool {
	return name != "" && !strings.ContainsAny(name, "\t\n\f\r \x00/=>")
}

// matchingAttribute returns the name of the attribute that name selects
// (DatasetDOMStringMap::item / Contains, dataset_dom_string_map.cc:161-178).
// Blink matches against every attribute, but an HTML element's attribute
// names are ASCII-lowercased when set (Element::LowercaseIfNecessary), which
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

// Get is DatasetDOMStringMap::item. A name with no attribute is not
// intercepted: nil sends the lookup on to the prototype chain.
func (d *datasetDOMStringMap) Get(key string) goja.Value {
	if attr, ok := d.matchingAttribute(key); ok {
		return d.element.ctx.vm.ToValue(d.element.node.Attributes[attr])
	}
	return nil
}

// Set is DatasetDOMStringMap::SetItem (dataset_dom_string_map.cc:180-192).
func (d *datasetDOMStringMap) Set(key string, val goja.Value) bool {
	if !isValidPropertyName(key) {
		d.element.ctx.throwDOMException(&css.RuleMutationError{
			Name:    "SyntaxError",
			Message: "'" + key + "' is not a valid property name.",
		})
	}
	// Element::setAttribute's check (SetAttributeHinted,
	// core/dom/element.cc:13535-13541).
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

// Has is DatasetDOMStringMap::Contains.
func (d *datasetDOMStringMap) Has(key string) bool {
	_, ok := d.matchingAttribute(key)
	return ok
}

// Delete is DatasetDOMStringMap::DeleteItem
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

// Keys is DatasetDOMStringMap::GetNames (dataset_dom_string_map.cc:153-159).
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
