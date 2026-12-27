package js

import (
	"louis14/pkg/js/bindings"

	"github.com/dop251/goja"
	"github.com/iansmith/catherine/jsbinding"
)

// maxCallStackSize is how deep script's calls may nest. At the limit goja
// stops the script with a *goja.StackOverflowError, which script cannot catch
// and which drops the promise jobs of the run: in Chrome it is a RangeError
// (LOU-1588).
// So the limit is well above what V8 allows, near 11,000 calls of a small
// function, and what a page does in Chrome it does here. It is no higher
// because goja takes a time that grows with the square of the depth to stop
// calls that re-enter it (a toString, a callback of forEach): 3 s at 10,000,
// 12 s at 20,000, over defaultTaskBudget at 30,000 (Apple M2 Max).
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
