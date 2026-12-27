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

// Script that calls too deep gets a RangeError it can catch, as in Chrome:
// its finally blocks and its promise jobs run and it goes on (LOU-1588).
// A forEach calls through Go, which once took 12 s to stop.
func TestScriptCatchesAStackOverflow(t *testing.T) {
	for name, endless := range map[string]string{
		"function": `(function f() { f(); })()`,
		"forEach":  `(function f() { [1].forEach(f); })()`,
		"toString": `(function () { var o = { toString: function () { return String(o); } }; return String(o); })()`,
	} {
		t.Run(name, func(t *testing.T) {
			doc := parseHTML(t, `<html><body><div id="log"></div></body></html>`)
			doc.Scripts = append(doc.Scripts, `
				var log = document.getElementById("log");
				Promise.resolve().then(function () { log.append(",job"); });
				try {
					try { `+endless+` } finally { log.append("finally,"); }
				} catch (e) {
					log.append((e instanceof RangeError) + "," + e.message);
				}
			`)
			if err := New().Execute(doc); err != nil {
				t.Error(err)
			}
			if got, want := getTextContent(doc.Root.ElementByID("log")), "finally,true,Maximum call stack size exceeded,job"; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}
