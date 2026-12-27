package js

import (
	"strings"
	"testing"

	"louis14/pkg/html"
)

// A module script may await at its top level, is strict, and keeps its
// declarations to itself; one that throws stops neither the page nor the next
// module. Its exception is reported as a classic script's is.
func TestModuleScript(t *testing.T) {
	err := runChrome159Page(t, "module_script")
	if err == nil || !strings.Contains(err.Error(), "thrown by a module") {
		t.Errorf("reported %v, want the first exception a module threw", err)
	}
}

// Whatever ends a module, its exception is reported (V8ScriptRunner::
// EvaluateModule, bindings/core/v8/v8_script_runner.cc:1027-1036 @
// feb46ee808abee961e9321277b70b55697d3f8ad, for a rejected promise), with the
// line it has in the module. louis14 loads no module's imports: a module with
// a static import or an export is a syntax error, as before.
func TestModuleScriptReportsItsException(t *testing.T) {
	tests := []struct{ name, source, want string }{
		{"throws", "\n\nthrow new Error('oops');", "Error: oops at <eval>:3:"},
		{"throws a value", "throw 'oops';", "oops"},
		{"rejects", "await Promise.reject(new TypeError('oops'));", "TypeError: oops"},
		{"throws after a timer", "await new Promise(done => setTimeout(done, 10));\nthrow new Error('oops');", "Error: oops"},
		{"unknown name", "oops();", "ReferenceError: oops is not defined"},
		{"syntax error", "let = ;", "SyntaxError"},
		{"static import", "import x from './x.js';", "SyntaxError"},
		{"export", "export const x = 1;", "SyntaxError"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			doc, err := html.ParseWithScriptFetcher(
				`<script type="module" src="module.js"></script><p id="p"></p><script>document.getElementById("p").textContent = "ran"</script>`,
				nil, func(string) (string, error) { return test.source, nil })
			if err != nil {
				t.Fatal(err)
			}
			err = New().Execute(doc)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("reported %v, want %q", err, test.want)
			}
			if got := getTextContent(doc.Root.ElementByID("p")); got != "ran" {
				t.Errorf("the next script did not run: %q", got)
			}
		})
	}
}
