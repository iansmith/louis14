package layout

import (
	"strings"
	"testing"
)

// A <style> or <link> sheet whose media attribute does not match generates
// no pseudo-elements: the sheet is not active (StyleEngine::RuleSetForSheet,
// third_party/blink/renderer/core/css/style_engine.cc:1016-1022 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestStyleSheetMediaAttributeGatesPseudoElements(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{"no media", `<style>p::before { content: "X" }</style><p>a</p>`, []string{"X"}},
		{"screen", `<style media="screen">p::before { content: "X" }</style><p>a</p>`, []string{"X"}},
		{"print", `<style media="print">p::before { content: "X" }</style><p>a</p>`, nil},
		{"print link", `<link rel="stylesheet" media="print" href="data:text/css,p::before%7Bcontent:%22X%22%7D"><p>a</p>`, nil},
		{"screen link", `<link rel="stylesheet" media="screen" href="data:text/css,p::before%7Bcontent:%22X%22%7D"><p>a</p>`, []string{"X"}},
		{"viewport", `<style media="(max-width: 100px)">p::before { content: "X" }</style><p>a</p>`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fl := layoutFallbackHTML(t, `<!DOCTYPE html>`+tc.src, nil)
			if got := pseudoTexts(fl.root, "::before"); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("::before texts %v, want %v", got, tc.want)
			}
		})
	}
}
