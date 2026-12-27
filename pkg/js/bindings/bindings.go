package bindings

import (
	"reflect"

	"github.com/dop251/goja"
	rt "github.com/iansmith/catherine/jsbinding"
)

func dOMTokenListInterface(ctx *rt.Ctx, i *rt.Interface) {
	rt.Attribute(i, "length", func(impl DOMTokenList) goja.Value {
		return ctx.VM().ToValue(impl.LengthAttr())
	}, nil)
	rt.Operation(i, "item", 1, func(impl DOMTokenList, call goja.FunctionCall) goja.Value {
		ctx.RequireArgs(len(call.Arguments), 1, "DOMTokenList.item")
		return rt.WrapAs[*string](ctx, impl.Index(rt.ToInteger[uint32](ctx, call.Argument(0))))
	})
	rt.Operation(i, "contains", 1, func(impl DOMTokenList, call goja.FunctionCall) goja.Value {
		ctx.RequireArgs(len(call.Arguments), 1, "DOMTokenList.contains")
		return ctx.VM().ToValue(impl.Contains(rt.ToDOMString[string](ctx, call.Argument(0))))
	})
	rt.Operation(i, "add", 0, func(impl DOMTokenList, call goja.FunctionCall) goja.Value { // [CEReactions] recognized, not implemented (CATH-65)
		impl.Add(rt.ConvertArgs(ctx, call.Arguments, 0, rt.ToDOMString[string])...)
		return goja.Undefined()
	})
	rt.Operation(i, "remove", 0, func(impl DOMTokenList, call goja.FunctionCall) goja.Value { // [CEReactions] recognized, not implemented (CATH-65)
		impl.Remove(rt.ConvertArgs(ctx, call.Arguments, 0, rt.ToDOMString[string])...)
		return goja.Undefined()
	})
	rt.Operation(i, "toggle", 1, func(impl DOMTokenList, call goja.FunctionCall) goja.Value { // [CEReactions] recognized, not implemented (CATH-65)
		ctx.RequireArgs(len(call.Arguments), 1, "DOMTokenList.toggle")
		return ctx.VM().ToValue(impl.Toggle(rt.ToDOMString[string](ctx, call.Argument(0)), rt.Optional(ctx, call.Argument(1), func(c *rt.Ctx, v goja.Value) any {
			switch {
			case goja.IsUndefined(v):
				return nil
			}
			return rt.Coerce[bool](c, v)
		})))
	})
	rt.Operation(i, "replace", 2, func(impl DOMTokenList, call goja.FunctionCall) goja.Value { // [CEReactions] recognized, not implemented (CATH-65)
		ctx.RequireArgs(len(call.Arguments), 2, "DOMTokenList.replace")
		return ctx.VM().ToValue(impl.Replace(rt.ToDOMString[string](ctx, call.Argument(0)), rt.ToDOMString[string](ctx, call.Argument(1))))
	})
	rt.Operation(i, "supports", 1, func(impl DOMTokenList, call goja.FunctionCall) goja.Value {
		ctx.RequireArgs(len(call.Arguments), 1, "DOMTokenList.supports")
		return ctx.VM().ToValue(impl.Supports(rt.ToDOMString[string](ctx, call.Argument(0))))
	})
	rt.Attribute(i, "value", func(impl DOMTokenList) goja.Value { // [CEReactions] recognized, not implemented (CATH-65)
		return ctx.VM().ToValue(impl.ValueAttr())
	}, func(impl DOMTokenList, val goja.Value) {
		impl.SetValueAttr(rt.ToDOMString[string](ctx, val))
	})
	rt.Operation(i, "toString", 0, func(impl DOMTokenList, call goja.FunctionCall) goja.Value {
		return ctx.VM().ToValue(impl.String())
	})
	i.ArrayIteration("values", "keys", "entries", "forEach")
	rt.Instances(i, func(impl DOMTokenList, own *rt.OwnProperties) goja.DynamicObject {
		return newDOMTokenListBinding(ctx, impl, own)
	})
}

type DOMTokenListBinding struct {
	ctx  *rt.Ctx
	impl DOMTokenList
	own  *rt.OwnProperties
}

func newDOMTokenListBinding(ctx *rt.Ctx, impl DOMTokenList, own *rt.OwnProperties) *DOMTokenListBinding {
	return &DOMTokenListBinding{ctx: ctx, impl: impl, own: own}
}

func (b *DOMTokenListBinding) Get(key string) goja.Value {
	ctx := b.ctx
	impl := b.impl
	if i, ok := rt.AsArrayIndex(key); ok {
		if i >= uint32(impl.LengthAttr()) {
			return nil
		}
		return rt.WrapAs[*string](ctx, impl.Index(i))
	}
	return b.own.Get(key)
}

func (b *DOMTokenListBinding) Set(key string, val goja.Value) bool {
	if rt.IsArrayIndex(key) {
		return false
	}
	return b.own.Set(key, val)
}

func (b *DOMTokenListBinding) Has(key string) bool {
	impl := b.impl
	if i, ok := rt.AsArrayIndex(key); ok {
		return i < uint32(impl.LengthAttr())
	}
	return b.own.Has(key)
}

func (b *DOMTokenListBinding) Delete(key string) bool {
	impl := b.impl
	if i, ok := rt.AsArrayIndex(key); ok {
		return i >= uint32(impl.LengthAttr())
	}
	return b.own.Delete(key)
}

func (b *DOMTokenListBinding) Keys() []string {
	impl := b.impl
	var keys []string
	keys = append(keys, rt.IndexKeys(uint32(impl.LengthAttr()))...)
	return append(keys, b.own.Keys()...)
}

func Register(vm *goja.Runtime, env rt.Env) *rt.Ctx {
	ctx := rt.NewCtx(vm, env)
	ctx.Expose(ExposedBindings)
	return ctx
}

var ExposedBindings = []rt.ExposedBinding{
	{Name: "DOMTokenList", Indexed: true, Globals: []string{"Window"}, Type: reflect.TypeFor[DOMTokenList](), Define: dOMTokenListInterface},
}
