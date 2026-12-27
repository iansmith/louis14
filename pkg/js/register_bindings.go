package js

import (
	"louis14/pkg/js/bindings"

	"github.com/dop251/goja"
	"github.com/iansmith/catherine/jsbinding"
)

// maxCallStackSize is how deep script's calls may nest. At the limit a call
// throws a RangeError, as in Chrome 159, which takes the goja that go.mod puts
// in goja's place (LOU-1588). The limit is well above what V8 allows, near 11,000
// calls of a small function, so what a page does in Chrome it does here.
const maxCallStackSize = 20_000

// registerBindings defines the generated interfaces (package bindings), and
// DOMException, on the global object of vm. It is called once for a runtime,
// before any script runs in it: it notes the built-ins the interfaces are
// made with, which script can replace. It sets the runtime's
// maxCallStackSize, in place of the one catherine sets.
func registerBindings(vm *goja.Runtime) *jsbinding.Ctx {
	ctx := bindings.Register(vm, &bindingsEnv{})
	vm.SetMaxCallStackSize(maxCallStackSize)
	return ctx
}

// bindingsEnv is what the generated interfaces ask of the engine: the objects
// their constructors make.
type bindingsEnv struct {
	// ctx is the context of the document script runs in (registerDocument).
	ctx *domContext
}

func (*bindingsEnv) Root() any { return nil }

// Construct is `new` of the interface name. Those that have a constructor are
// the event interfaces.
func (env *bindingsEnv) Construct(name string, arguments []any) any {
	return env.ctx.constructEvent(arguments)
}
