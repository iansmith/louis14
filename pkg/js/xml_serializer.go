package js

import (
	"github.com/dop251/goja"
)

// registerXMLSerializer defines the XMLSerializer interface: its
// constructor, and serializeToString(root), the XML serialization of root
// and its descendants (XMLSerializer::serializeToString, core/xml/
// xml_serializer.cc:29-34 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// html.Node.SerializeXML is its MarkupAccumulator).
func (e *Engine) registerXMLSerializer(ctx *domContext) {
	constructor := e.vm.ToValue(func(goja.ConstructorCall) *goja.Object { return nil }).ToObject(e.vm)
	_ = constructor.Get("prototype").ToObject(e.vm).Set("serializeToString", func(call goja.FunctionCall) goja.Value {
		root := ctx.unwrapNode(call.Argument(0))
		if root == nil && call.Argument(0).StrictEquals(e.vm.Get("document")) {
			root = ctx.doc.Root
		}
		if root == nil {
			panic(e.vm.NewTypeError("Failed to execute 'serializeToString' on 'XMLSerializer': parameter 1 is not of type 'Node'."))
		}
		return e.vm.ToValue(root.SerializeXML())
	})
	e.vm.Set("XMLSerializer", constructor)
}
