package js

import (
	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// registerStaticRange defines the interface StaticRange: a range whose
// boundary points stay where they were made, whatever happens to the tree
// (core/dom/static_range.{idl,cc} @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// It is an html.Range that is not one of the document's LiveRanges. Not
// ported: AbstractRange, which it inherits from, as an interface object of its
// own.
func registerStaticRange(ctx *domContext) *wrapperTypeInfo[html.Range] {
	vm := ctx.vm
	const name = "StaticRange"
	info := newWrapperTypeInfo(vm, name, 1, func(arguments []goja.Value) *html.Range {
		context := failedToConstruct(name)
		requireArgumentCount(vm, context, arguments, 1)
		init := toDictionary(vm, context, name+"Init", arguments[0])
		required := func(member string) goja.Value {
			v := init.get(member)
			if isUndefined(v) {
				init.throwForMember(member, "Required member is undefined.")
			}
			return v
		}
		node := func(member string) *html.Node {
			node := ctx.unwrapNodeOrDocument(required(member))
			if node == nil {
				init.throwForMember(member, "Failed to convert value to 'Node'.")
			}
			return node
		}
		// The members of a dictionary are read in the order of their names.
		r := &html.Range{}
		r.EndContainer = node("endContainer")
		r.EndOffset = int(toUint32(required("endOffset")))
		r.StartContainer = node("startContainer")
		r.StartOffset = int(toUint32(required("startOffset")))
		return r
	})
	node := func(name string, of func(r *html.Range) *html.Node) {
		info.attribute(name, func(r *html.Range) goja.Value { return ctx.nodeOrDocumentValue(of(r)) }, nil)
	}
	offset := func(name string, of func(r *html.Range) int) {
		info.attribute(name, func(r *html.Range) goja.Value { return vm.ToValue(of(r)) }, nil)
	}
	node("startContainer", func(r *html.Range) *html.Node { return r.StartContainer })
	offset("startOffset", func(r *html.Range) int { return r.StartOffset })
	node("endContainer", func(r *html.Range) *html.Node { return r.EndContainer })
	offset("endOffset", func(r *html.Range) int { return r.EndOffset })
	info.attribute("collapsed", func(r *html.Range) goja.Value {
		return vm.ToValue(r.StartContainer == r.EndContainer && r.StartOffset == r.EndOffset)
	}, nil)
	return info
}

// isValidStaticRange reports whether r's boundary points are positions of one
// tree, start first (StaticRange::IsValid, core/dom/static_range.cc:66-88 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isValidStaticRange(r *html.Range) bool {
	return r.StartOffset <= lengthOfContents(r.StartContainer) &&
		r.EndOffset <= lengthOfContents(r.EndContainer) &&
		inOrder(r)
}
