package js

import (
	"fmt"

	"louis14/pkg/html"
	"louis14/pkg/layout/svg"

	"github.com/dop251/goja"
)

// The SVG DOM's view of the `transform` attribute: SVGGraphicsElement.
// transform → SVGAnimatedTransformList → SVGTransformList → SVGTransform →
// SVGMatrix. Every Blink reference in this file is
// third_party/blink/renderer/core/svg/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
//
// The lists are read-only views of the attribute: the mutators of
// svg_transform_list.idl:36-46 (clear, initialize, insertItemBefore,
// replaceItem, removeItem, appendItem, createSVGTransformFromMatrix,
// consolidate, the indexed setter), SVGTransform's set* methods
// (svg_transform.idl:42-47), SVGMatrix's setters and methods
// (svg_matrix.idl), and the interface objects are not exposed.
//
// Two more differences from Blink, both from louis14 having no interface
// prototypes and no attribute-change hook here: the IDL attributes and
// constants are own properties of each object, not prototype members; and
// an item's SVGTransform object is replaced when the attribute's value
// changes, not at every write of the attribute.

// hasSVGTransformAttribute reports whether node has the `transform` IDL
// attribute: an SVG element whose interface inherits SVGGraphicsElement
// (svg_graphics_element.idl:35; in Blink blink::SVGTransformableElement,
// svg_transformable_element.h:41) or is SVGClipPathElement, which declares
// its own (svg_clip_path_element.idl:33). Tag names are the tokenizer's
// lowercase ones.
func hasSVGTransformAttribute(node *html.Node) bool {
	if node.Type != html.ElementNode || node.NamespaceURI() != html.SVGNamespaceURI {
		return false
	}
	switch node.TagName {
	case "a", "defs", "foreignobject", "g", "image", "svg", "switch", "symbol", "use", // SVGGraphicsElement
		"circle", "ellipse", "line", "path", "polygon", "polyline", "rect", // SVGGeometryElement
		"text", "textpath", "tspan", // SVGTextContentElement
		"clippath":
		return true
	}
	return false
}

// readOnlyAttribute defines an IDL `readonly attribute` on obj: assigning
// to it changes nothing.
func readOnlyAttribute(obj *goja.Object, name string, value goja.Value) {
	_ = obj.DefineDataProperty(name, value, goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_TRUE)
}

// transformList is SVGTransformableElement::transform
// (svg_transformable_element.h:41): the element's SVGAnimatedTransformList
// (svg_animated_transform_list.idl:29-32), made on first use and kept. Its
// baseVal and animVal are the two tear-offs of SVGAnimatedProperty::baseVal
// / animVal (properties/svg_animated_property.h:301-315). louis14 runs no
// SMIL animation of the attribute, so animVal's target is the base value
// too, as Blink's is when not animated.
func (e *elementAccessor) transformList() goja.Value {
	if e.transform == nil {
		vm := e.ctx.vm
		obj := vm.NewObject()
		readOnlyAttribute(obj, "baseVal", newSVGTransformListTearOff(e))
		readOnlyAttribute(obj, "animVal", newSVGTransformListTearOff(e))
		e.transform = obj
	}
	return e.transform
}

// svgTransformListTearOff is blink::SVGTransformListTearOff
// (svg_transform_list_tear_off.h; SVGTransformList in script,
// svg_transform_list.idl:32-47) over the element's `transform` attribute.
// Blink re-parses the base value when the attribute changes
// (SVGAnimatedProperty::AttributeChanged); here the list is parsed when
// read, and kept while the attribute's value stands so that an item's
// tear-off stays the same object.
//
// The indexed getter (getItem for the supported indices,
// svg_transform_list.idl:38), length and the key enumeration are liveList's;
// its item() is not part of SVGTransformList and is masked.
type svgTransformListTearOff struct {
	liveList
	element *elementAccessor
	// value is the attribute value target was parsed from.
	value string
	// target is SVGPropertyTearOff::Target: the SVGTransformList.
	target svg.SVGTransformList
	// itemTearOffs are the SVGTransform objects handed out for target's
	// items, nil until asked for.
	itemTearOffs []goja.Value
}

func newSVGTransformListTearOff(e *elementAccessor) goja.Value {
	l := &svgTransformListTearOff{element: e}
	l.liveList = liveList{vm: e.ctx.vm, length: func() int { return len(l.list()) }, at: l.item}
	return e.ctx.vm.NewDynamicObject(l)
}

// list returns the SVGTransformList of the attribute as it is now. The CSS
// `transform` property is not part of it: the list holds the attribute's
// functions only.
func (l *svgTransformListTearOff) list() svg.SVGTransformList {
	value, _ := l.element.node.GetAttribute("transform")
	if value != l.value {
		l.value = value
		l.target = svg.ParseSVGTransformList(value)
		l.itemTearOffs = make([]goja.Value, len(l.target))
	}
	return l.target
}

// item is SVGListPropertyTearOffHelper::AttachedItemTearOff
// (properties/svg_list_property_tear_off_helper.h:207-213): the SVGTransform
// object of the item at index, which is in range.
func (l *svgTransformListTearOff) item(index int) goja.Value {
	if l.itemTearOffs[index] == nil {
		l.itemTearOffs[index] = newSVGTransformTearOff(l.element.ctx.vm, l.target[index])
	}
	return l.itemTearOffs[index]
}

func (l *svgTransformListTearOff) Get(key string) goja.Value {
	vm := l.element.ctx.vm
	switch key {
	case "numberOfItems":
		// [ImplementedAs=length] (svg_transform_list.idl:33-34).
		key = "length"
	case "item":
		return goja.Undefined()
	case "getItem":
		// SVGListPropertyTearOffHelper::getItem (properties/
		// svg_list_property_tear_off_helper.h:82-91): IndexSizeError past
		// the end (SVGPropertyTearOffBase::ThrowIndexSize).
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				panic(vm.NewTypeError("Failed to execute 'getItem' on 'SVGTransformList': 1 argument required, but only 0 present."))
			}
			index := toUint32(call.Arguments[0])
			length := uint32(len(l.list()))
			if index >= length {
				orEqual := ""
				if index == length {
					orEqual = "or equal to "
				}
				l.element.ctx.throwNamedError("IndexSizeError", fmt.Sprintf(
					"Failed to execute 'getItem' on 'SVGTransformList': The index provided (%d) is greater than %sthe maximum bound (%d).",
					index, orEqual, length))
			}
			return l.item(int(index))
		})
	}
	return l.liveList.Get(key)
}

func (l *svgTransformListTearOff) Has(key string) bool {
	switch key {
	case "numberOfItems", "getItem":
		return true
	case "item":
		return false
	}
	return l.liveList.Has(key)
}

// svgTransformConstants are SVGTransform's constants (svg_transform.idl:
// 29-35), the values of svg.SVGTransformType.
var svgTransformConstants = []struct {
	name  string
	value svg.SVGTransformType
}{
	{"SVG_TRANSFORM_UNKNOWN", svg.SVGTransformUnknown},
	{"SVG_TRANSFORM_MATRIX", svg.SVGTransformMatrix},
	{"SVG_TRANSFORM_TRANSLATE", svg.SVGTransformTranslate},
	{"SVG_TRANSFORM_SCALE", svg.SVGTransformScale},
	{"SVG_TRANSFORM_ROTATE", svg.SVGTransformRotate},
	{"SVG_TRANSFORM_SKEWX", svg.SVGTransformSkewX},
	{"SVG_TRANSFORM_SKEWY", svg.SVGTransformSkewY},
}

// newSVGTransformTearOff builds the SVGTransform object of a list item
// (blink::SVGTransformTearOff, svg_transform_tear_off.h:64-68;
// svg_transform.idl:27-41): its type, its angle, its matrix
// — the SVGMatrix of SVGTransformTearOff::matrix (svg_transform_tear_off.cc:
// 62-66) with the attributes a to f of svg_matrix.idl:31-36 — and the
// interface's constants, which script reaches through any SVGTransform.
func newSVGTransformTearOff(vm *goja.Runtime, t svg.SVGTransform) goja.Value {
	matrix := vm.NewObject()
	for _, entry := range []struct {
		name  string
		value float64
	}{{"a", t.Matrix.A}, {"b", t.Matrix.B}, {"c", t.Matrix.C}, {"d", t.Matrix.D}, {"e", t.Matrix.E}, {"f", t.Matrix.F}} {
		readOnlyAttribute(matrix, entry.name, vm.ToValue(entry.value))
	}
	obj := vm.NewObject()
	readOnlyAttribute(obj, "type", vm.ToValue(uint16(t.Type)))
	readOnlyAttribute(obj, "matrix", matrix)
	readOnlyAttribute(obj, "angle", vm.ToValue(t.Angle))
	for _, c := range svgTransformConstants {
		_ = obj.DefineDataProperty(c.name, vm.ToValue(uint16(c.value)), goja.FLAG_FALSE, goja.FLAG_FALSE, goja.FLAG_FALSE)
	}
	return obj
}
