package js

import (
	"louis14/pkg/js/bindings"

	"github.com/dop251/goja"
	"github.com/iansmith/catherine/jsbinding"
)

// registerBindings defines the generated interfaces (package bindings), and
// DOMException, on the global object of vm. It is called once for a runtime,
// before any script runs in it: it notes the built-ins the interfaces are
// made with, which script can replace.
func registerBindings(vm *goja.Runtime) *jsbinding.Ctx {
	return bindings.Register(vm, bindingsEnv{})
}

// bindingsEnv is what the generated interfaces ask of the engine: nothing,
// while none has a constructor.
type bindingsEnv struct{}

func (bindingsEnv) Root() any                   { return nil }
func (bindingsEnv) Construct(string, []any) any { return nil }
