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

func newDatasetDOMStringMap(e *elementAccessor) goja.Value {
	return e.ctx.vm.NewDynamicObject(&datasetDOMStringMap{element: e})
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

// matchingAttribute returns the name of the attribute that name selects
// (DatasetDOMStringMap::item / Contains, dataset_dom_string_map.cc:161-178).
func (d *datasetDOMStringMap) matchingAttribute(name string) (string, bool) {
	for attr := range d.element.node.Attributes {
		if propertyNameMatchesAttributeName(name, attr) {
			return attr, true
		}
	}
	return "", false
}

// Get is DatasetDOMStringMap::item; a name with no attribute is undefined
// (the named property getter is not "supported" for it).
func (d *datasetDOMStringMap) Get(key string) goja.Value {
	if attr, ok := d.matchingAttribute(key); ok {
		return d.element.ctx.vm.ToValue(d.element.node.Attributes[attr])
	}
	return goja.Undefined()
}

// Set is DatasetDOMStringMap::SetItem (dataset_dom_string_map.cc:180-192).
func (d *datasetDOMStringMap) Set(key string, val goja.Value) bool {
	if !isValidPropertyName(key) {
		d.element.ctx.throwDOMException(&css.RuleMutationError{
			Name:    "SyntaxError",
			Message: "'" + key + "' is not a valid property name.",
		})
	}
	d.element.setAttribute(convertPropertyNameToAttributeName(key), val.String())
	return true
}

// Has is DatasetDOMStringMap::Contains.
func (d *datasetDOMStringMap) Has(key string) bool {
	_, ok := d.matchingAttribute(key)
	return ok
}

// Delete is DatasetDOMStringMap::DeleteItem
// (dataset_dom_string_map.cc:194-203).
func (d *datasetDOMStringMap) Delete(key string) bool {
	if !isValidPropertyName(key) {
		return false
	}
	attr := convertPropertyNameToAttributeName(key)
	if _, ok := d.element.node.Attributes[attr]; !ok {
		return false
	}
	d.element.removeAttribute(attr)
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
