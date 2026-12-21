package layout

import (
	"strings"
	"testing"
)

// A counter style name is looked up in the tree scope of the element and
// then in the scopes around it (StyleEngine::FindCounterStyleAcrossScopes,
// core/css/style_engine.cc:4749-4771, and CounterStyleMap::GetAncestorMap,
// core/css/counter_style_map.cc:101-124, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCounterStyleOfATreeScope(t *testing.T) {
	const docFoo = `<style>@counter-style foo { system: cyclic; symbols: "D"; suffix: ""; }</style>`
	const shadowFoo = `<style>@counter-style foo { system: cyclic; symbols: "S"; suffix: ""; }</style>`
	for _, c := range []struct {
		name, page string
		shadows    [][2]string
		want       string
	}{
		{"the shadow tree's own rule, in a list marker",
			`<div id="host"></div>`,
			[][2]string{{"host", shadowFoo + `<ol style="list-style: foo"><li>a</li></ol>`}},
			`S`},
		{"the shadow tree's own rule, in counter()",
			`<div id="host"></div>`,
			[][2]string{{"host", shadowFoo + `<style>p { counter-reset: c 3 } p::before { content: counter(c, foo) }</style><p>a</p>`}},
			`S`},
		{"the document's rule from inside a shadow tree",
			docFoo + `<div id="host"></div>`,
			[][2]string{{"host", `<ol style="list-style: foo"><li>a</li></ol>`}},
			`D`},
		{"the document's rule from a shadow tree in a shadow tree with other rules",
			docFoo + `<div id="host"></div>`,
			[][2]string{
				{"host", `<style>@counter-style bar { system: cyclic; symbols: "B"; suffix: ""; }</style><div id="inner"></div>`},
				{"inner", `<ol style="list-style: foo"><li>a</li></ol><ol style="list-style: bar"><li>b</li></ol>`},
			},
			`D|B`},
		{"a shadow tree's rule hides the document's in that tree only",
			docFoo + `<ol style="list-style: foo"><li>a</li></ol><div id="host"></div><div id="other"></div>`,
			[][2]string{
				{"host", shadowFoo + `<ol style="list-style: foo"><li>b</li></ol>`},
				{"other", `<ol style="list-style: foo"><li>c</li></ol>`},
			},
			`D|S|D`},
		{"a shadow tree's rule is not seen from the document",
			`<ol style="list-style: foo"><li>a</li></ol><div id="host"></div>`,
			[][2]string{{"host", shadowFoo}},
			`1.`},
		{"extends and fallback are resolved from the rule's scope outwards",
			docFoo + `<style>@counter-style low { system: cyclic; symbols: "L"; suffix: ""; }</style><div id="host"></div>`,
			[][2]string{{"host", `<style>
				@counter-style low { system: cyclic; symbols: "l"; suffix: ""; }
				@counter-style ext { system: extends foo; prefix: "<"; }
				@counter-style fb { system: fixed; symbols: "x"; suffix: ""; fallback: low; }
				</style><ol style="list-style: ext"><li>a</li></ol><ol style="list-style: fb" start="2"><li>b</li><li>c</li></ol>`}},
			`<D|l|l`},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := shadowPageLayoutRoot(t, c.page, c.shadows...)
			if got := strings.Join(generatedTexts(root), "|"); got != c.want {
				t.Errorf("markers and ::before texts = %s, want %s", got, c.want)
			}
		})
	}
}

// generatedTexts returns the text of each list marker and ::before box under
// n, in tree order.
func generatedTexts(n *LayoutInputNode) []string {
	var out []string
	if n.markerNode != nil {
		out = append(out, strings.TrimSpace(markerText(n.markerNode)))
	}
	for _, c := range n.Children() {
		if c.TagName() == "::before" {
			out = append(out, markerText(c))
			continue
		}
		out = append(out, generatedTexts(c)...)
	}
	return out
}
