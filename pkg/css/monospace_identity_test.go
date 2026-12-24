package css

import "testing"

// The computed font-family is monospace when it is the one generic family
// monospace: Blink's FontDescription::IsMonospace
// (platform/fonts/font_description.h:257-260 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :256-259 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A longer list, a quoted name
// and a name that only contains "mono" or names a fixed font are not
// (LOU-1176).
func TestIsMonospaceFamilyIsTheLoneGenericFamily(t *testing.T) {
	for _, tc := range []struct {
		declaration string
		want        bool
	}{
		{`font-family: monospace`, true},
		{`font-family: MonoSpace`, true},
		{`font: 72px monospace`, true},
		{`font-family: monospace, serif`, false},
		{`font-family: serif, monospace`, false},
		{`font-family: monospace, monospace`, false},
		{`font-family: "monospace"`, false},
		{`font: 72px "monospace"`, false},
		{`font-family: "Courier New"`, false},
		{`font-family: Courier New`, false},
		{`font-family: courier`, false},
		{`font-family: ".SF NS Mono"`, false},
		{`font-family: "My Monospace Face"`, false},
		{`font-family: Consolas`, false},
		{`font-family: Menlo`, false},
		{`font-family: Monaco`, false},
		{`font-family: serif`, false},
		{``, false},
	} {
		styles := cascadeHTML(t, `<!DOCTYPE html><div id="t" style='`+tc.declaration+`'>a</div>`, nil)
		style := styleByID(t, styles, "t")
		if got := style.IsMonospaceFamily(); got != tc.want {
			family, _ := style.Get("font-family")
			t.Errorf("%q (font-family %q): IsMonospaceFamily = %v, want %v", tc.declaration, family, got, tc.want)
		}
	}
}

// The identity is that of the computed family, inherited or from the user
// agent style sheet.
func TestIsMonospaceFamilyFollowsTheComputedFamily(t *testing.T) {
	styles := cascadeHTML(t, `<!DOCTYPE html><div style="font-family: monospace">
		<div id="inherits">a<div id="other" style='font-family: "Courier New"'>b<div id="back" style="font-family: monospace">c</div></div></div></div>
		<pre id="pre">d</pre>`, nil)
	for id, want := range map[string]bool{"inherits": true, "other": false, "back": true, "pre": true} {
		if got := styleByID(t, styles, id).IsMonospaceFamily(); got != want {
			t.Errorf("#%s: IsMonospaceFamily = %v, want %v", id, got, want)
		}
	}
}
