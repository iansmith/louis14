package html

import (
	"strings"
	"testing"
)

// Only a module's source is changed, inline or fetched, and its first line
// stays the first.
func TestParse_ModuleScripts(t *testing.T) {
	const source = "f(); // first\ng() // last"
	const module = `(async function() { "use strict"; ` + source + "\n})()"
	fetch := func(string) (string, error) { return source, nil }
	tests := []struct {
		attributes string
		isModule   bool
	}{
		{``, false},
		{` type="text/javascript"`, false},
		{` type="module"`, true},
		{` type=" Module "`, true},
	}
	for _, test := range tests {
		for _, markup := range []string{
			"<script" + test.attributes + ">" + source + "</script>",
			"<script" + test.attributes + ` src="a.js"></script>`,
		} {
			doc, err := ParseWithScriptFetcher(markup, nil, fetch)
			if err != nil {
				t.Fatal(err)
			}
			want := source
			if test.isModule {
				want = module
			}
			if len(doc.Scripts) != 1 || !strings.HasPrefix(doc.Scripts[0], want) || (!test.isModule && doc.Scripts[0] != source) {
				t.Errorf("%s: scripts = %q, want %q", markup, doc.Scripts, want)
			}
		}
	}
}
