package js

import (
	"errors"
	"testing"

	"github.com/dop251/goja"
)

// isStackOverflow is whether err is what script that calls too deep throws.
func isStackOverflow(err error) bool {
	var thrown *goja.Exception
	return errors.As(err, &thrown) && thrown.Value().String() == "RangeError: Maximum call stack size exceeded"
}

// Script that calls too deep gets a RangeError it can catch, as in Chrome 159:
// its finally blocks and its promise jobs run and it goes on (LOU-1588).
// A forEach calls through Go, which once took 12 s to stop, and the last three
// ended the process.
func TestScriptCatchesAStackOverflow(t *testing.T) {
	for name, endless := range map[string]string{
		"function": `(function f() { f(); })()`,
		"forEach":  `(function f() { [1].forEach(f); })()`,
		"yield*":   `(function () { function* g() { yield* g(); } g().next(); })()`,
		"toString": `(function () { var o = { toString: function () { return String(o); } }; return String(o); })()`,
		"built-in": `(function () { var a = []; a.join = Array.prototype.toString; a.toString(); })()`,
		"proxy":    `(function () { var t = {}, p = new Proxy(t, {}); Object.setPrototypeOf(t, p); p.x; })()`,
		"flat":     `(function () { var a = []; a[0] = a; a.flat(Infinity); })()`,
	} {
		t.Run(name, func(t *testing.T) {
			got := runImageScript(t, New(), `
				Promise.resolve().then(function () { log("job"); });
				try {
					try { `+endless+` } finally { log("finally"); }
				} catch (e) {
					log((e instanceof RangeError) + "," + e.message);
				}
			`)
			if want := "finally;true,Maximum call stack size exceeded;job;"; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}
