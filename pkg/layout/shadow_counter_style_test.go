package layout

import (
	"strings"
	"testing"
)

// Sheets that define the counter style foo, of the single symbol D in a
// document's and S in a shadow tree's.
const (
	docFoo    = `<style>@counter-style foo { system: cyclic; symbols: "D"; suffix: ""; }</style>`
	shadowFoo = `<style>@counter-style foo { system: cyclic; symbols: "S"; suffix: ""; }</style>`
)

// A counter style name is looked up from a tree scope, in these cases the
// element's own, and then in the scopes around it (StyleEngine::FindCounterStyleAcrossScopes,
// core/css/style_engine.cc:4749-4771, and CounterStyleMap::GetAncestorMap,
// core/css/counter_style_map.cc:101-124, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCounterStyleOfATreeScope(t *testing.T) {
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
			wantGeneratedTexts(t, c.want, c.page, c.shadows...)
		})
	}
}

// The scope a counter style name is looked up from is the tree scope of the
// declaration that gave the name, which the computed value carries across
// inheritance (StyleCascade::GetTreeScope, core/css/resolver/
// style_cascade.cc:3076-3085; ListStyleTypeData::GetCounterStyle,
// core/style/list_style_type_data.cc:53-60; CounterContentData,
// core/css/properties/longhands/longhands_custom.cc:3293-3296, all @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCounterStyleNameIsScopedToItsDeclaration(t *testing.T) {
	for _, c := range []struct {
		name, page, shadow, want string
	}{
		{"a name inherited from the host is the document's",
			docFoo + `<div id="host" style="list-style-type: foo"></div>`,
			shadowFoo + `<li>a</li>`, `D`},
		{"a name inherited with the inherit keyword is the document's",
			docFoo + `<div id="host" style="list-style-type: foo"></div>`,
			shadowFoo + `<style>li { list-style-type: inherit }</style><li>a</li>`, `D`},
		{"a name inherited inside the shadow tree is the shadow tree's",
			docFoo + `<div id="host"></div>`,
			shadowFoo + `<div style="list-style-type: foo"><p><li>a</li></p></div>`, `S`},
		{"a :host rule names a style of its shadow tree",
			`<div id="host"></div>`,
			shadowFoo + `<style>:host { display: list-item; list-style-type: foo }</style>`, `S`},
		{"a ::slotted() rule names a style of its shadow tree",
			docFoo + `<div id="host"><li>a</li></div>`,
			shadowFoo + `<style>::slotted(li) { list-style-type: foo }</style><slot></slot>`, `S`},
		{"a ::part() rule names a style of the tree it is in",
			docFoo + `<style>#host::part(p) { list-style-type: foo }</style><div id="host"></div>`,
			shadowFoo + `<li part="p">a</li>`, `D`},
		{"counter() in a ::slotted() rule's content",
			docFoo + `<div id="host"><p>a</p></div>`,
			shadowFoo + `<style>::slotted(p)::before { content: counter(c, foo) }</style><slot></slot>`, `S`},
		{"counter() in the ::marker content of a ::part() rule",
			docFoo + `<style>#host::part(p)::marker { content: counter(list-item, foo) }</style><div id="host"></div>`,
			shadowFoo + `<li part="p">a</li>`, `D`},
		{"a ::before list item inherits the name with its scope",
			docFoo + `<div id="host" style="list-style-type: foo"></div>`,
			shadowFoo + `<style>p::before { display: list-item; content: "x" }</style><p>a</p>`, `D|x`},
		{"a name a rule reverts to is of the scope it had",
			docFoo + `<div id="host" style="list-style-type: foo"></div>`,
			shadowFoo + `<style>p::before { display: list-item; content: "x"; list-style-type: revert }</style><p>a</p>`, `D|x`},
		{"a name the list-style shorthand unsets is the inherited one, with its scope",
			docFoo + `<div id="host" style="list-style-type: foo"></div>`,
			shadowFoo + `<style>li { list-style: unset }</style><li>a</li>`, `D`},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantGeneratedTexts(t, c.want, c.page, [2]string{"host", c.shadow})
		})
	}
}

// wantGeneratedTexts checks the generatedTexts of shadowPageLayoutRoot's
// tree, joined by "|".
func wantGeneratedTexts(t *testing.T, want, page string, shadows ...[2]string) {
	t.Helper()
	root := shadowPageLayoutRoot(t, page, shadows...)
	if got := strings.Join(generatedTexts(root), "|"); got != want {
		t.Errorf("markers and ::before texts = %s, want %s", got, want)
	}
}

// generatedTexts returns the text of each list marker and ::before box under
// n, in tree order.
func generatedTexts(n *LayoutInputNode) []string {
	var out []string
	if n.markerNode != nil {
		out = append(out, strings.TrimSpace(markerText(n.markerNode)))
	}
	if n.TagName() == "::before" {
		return append(out, markerText(n))
	}
	for _, c := range n.Children() {
		out = append(out, generatedTexts(c)...)
	}
	return out
}
