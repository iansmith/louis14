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
	hostShadowCases{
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
	}.run(t)
}

// hostShadowCases are pages whose element of id host gets the shadow tree
// given, each with the generatedTexts wanted.
type hostShadowCases []struct {
	name, page, shadow, want string
}

func (cases hostShadowCases) run(t *testing.T) {
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantGeneratedTexts(t, c.want, c.page, [2]string{"host", c.shadow})
		})
	}
}

// wantGeneratedTexts checks generatedTextOf the page.
func wantGeneratedTexts(t *testing.T, want, page string, shadows ...[2]string) {
	t.Helper()
	if got := generatedTextOf(t, page, shadows...); got != want {
		t.Errorf("markers and ::before texts = %s, want %s", got, want)
	}
}

// generatedTextOf returns the generatedTexts of shadowPageLayoutRoot's
// tree, joined by "|".
func generatedTextOf(t *testing.T, page string, shadows ...[2]string) string {
	t.Helper()
	return strings.Join(generatedTexts(shadowPageLayoutRoot(t, page, shadows...)), "|")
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

// A name a keyframe gives is one of the tree of its @keyframes rule, not of
// the declaration of the underlying value (ProcessKeyframesRule making each
// StringKeyframe with the tree scope FindKeyframesRule found the rule in,
// core/animation/css/css_animations.cc:418, :574 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCounterStyleNameOfAKeyframe(t *testing.T) {
	hostShadowCases{
		{"list-style-type of the document's @keyframes over a shadow tree's value",
			docFoo + `<style>@keyframes k { from, to { list-style-type: foo } } #host::part(p) { animation: k 1s }</style><div id="host"></div>`,
			shadowFoo + `<style>li { list-style-type: decimal }</style><li part="p">a</li>`, `D`},
		{"list-style-type of a shadow tree's @keyframes over the document's value",
			docFoo + `<div id="host" style="display: list-item; list-style-type: decimal"></div>`,
			shadowFoo + `<style>@keyframes k { from, to { list-style-type: foo } } :host { animation: k 1s }</style>`, `S`},
		{"the list-style shorthand of the document's @keyframes",
			docFoo + `<style>@keyframes k { from, to { list-style: foo } } #host::part(p) { animation: k 1s }</style><div id="host"></div>`,
			shadowFoo + `<style>li { list-style-type: decimal }</style><li part="p">a</li>`, `D`},
		{"a keyframe that leaves the property alone leaves the scope alone",
			docFoo + `<style>@keyframes k { from, to { color: green } } #host::part(p) { animation: k 1s }</style><div id="host"></div>`,
			shadowFoo + `<style>li { list-style-type: foo }</style><li part="p">a</li>`, `S`},
	}.run(t)
}

// The list-style shorthand sets every longhand, the ones its value omits to
// their initial values (ListStyle::ParseShorthand, core/css/properties/
// shorthands/shorthands_custom.cc:4233-4267 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): its declaration does not take
// over a name an earlier one gave.
func TestListStyleShorthandResetsListStyleType(t *testing.T) {
	disc := generatedTextOf(t, `<li style="list-style-type: disc">a</li>`)
	hostShadowCases{
		{"a position alone",
			docFoo + `<div id="host" style="list-style-type: foo"></div>`,
			shadowFoo + `<style>li { list-style-type: foo; list-style: inside }</style><li>a</li>`, disc},
		{"a position alone in the style attribute",
			docFoo + `<div id="host"></div>`,
			shadowFoo + `<li style="list-style-type: foo; list-style: outside">a</li>`, disc},
		{"a ::part() rule's shorthand over the shadow tree's name",
			docFoo + `<style>#host::part(p) { list-style: outside }</style><div id="host"></div>`,
			shadowFoo + `<style>li { list-style-type: foo }</style><li part="p">a</li>`, disc},
	}.run(t)
}

// A CSS-wide keyword that a var() yields, from its fallback, is known only
// when the var() is substituted, and the value the keyword resolves to comes
// with the scope of the declaration that gave it, not with the one of the
// var() declaration (StyleCascade::Resolve substituting before it asks for
// the keyword, then ResolveRevert and ResolveRevertLayer passing GetTreeScope
// of the priority gone back to, core/css/resolver/style_cascade.cc:
// 1524-1574 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCounterStyleNameAVarRevertsTo(t *testing.T) {
	disc := generatedTextOf(t, `<li style="list-style-type: disc">a</li>`)
	hostShadowCases{
		{"list-style-type: var() of revert is the UA rule's value",
			docFoo + `<div id="host"></div>`,
			shadowFoo + `<style>ul { list-style-type: var(--u, revert) }</style><ul><li>a</li></ul>`, disc},
		{"list-style: var() of revert is the inherited name, with its scope",
			docFoo + `<div id="host" style="list-style-type: foo"></div>`,
			shadowFoo + `<style>li { list-style: var(--u, revert) }</style><li>a</li>`, `D`},
		{"list-style: var() of inherit is the inherited name, with its scope",
			docFoo + `<div id="host" style="list-style-type: foo"></div>`,
			shadowFoo + `<style>li { list-style: var(--u, inherit) }</style><li>a</li>`, `D`},
		{"list-style-type: var() of revert-layer is the name of the layer below, with its scope",
			docFoo + `<style>#host::part(p) { list-style-type: var(--u, revert-layer) }</style><div id="host"></div>`,
			shadowFoo + `<style>li { list-style-type: foo }</style><li part="p">a</li>`, `S`},
		{"list-style: var() of revert-layer is the name of the layer below, with its scope",
			docFoo + `<style>#host::part(p) { list-style: var(--u, revert-layer) }</style><div id="host"></div>`,
			shadowFoo + `<style>li { list-style-type: foo }</style><li part="p">a</li>`, `S`},
		{"var() of revert-layer goes back to the layer below its own, not below the last",
			docFoo + `<div id="host"></div>`,
			shadowFoo + `<style>@layer a, b, c;
				@layer a { li { list-style-type: foo } }
				@layer b { li { list-style-type: var(--u, revert-layer) } }
				@layer c { li { color: green } }</style><li>a</li>`, `S`},
		{"var() of revert-layer in the style attribute",
			docFoo + `<style>#host::part(p) { color: green }</style><div id="host"></div>`,
			shadowFoo + `<style>li { list-style-type: foo }</style><li part="p" style="list-style-type: var(--u, revert-layer)">a</li>`, `S`},
		{"content: var() of revert-layer",
			docFoo + `<style>#host::part(p)::before { content: var(--u, revert-layer) }</style><div id="host"></div>`,
			shadowFoo + `<style>p { counter-reset: c 3 } p::before { content: counter(c, foo) }</style><p part="p">a</p>`, `S`},
		{"a var() of a name is of the var() declaration's scope",
			docFoo + `<style>#host::part(p) { list-style-type: var(--k) }</style><div id="host"></div>`,
			shadowFoo + `<style>li { --k: foo; list-style-type: foo }</style><li part="p">a</li>`, `D`},
	}.run(t)
}

// A pseudo-element's `animation-name: inherit` takes the originating
// element's names with the scope they have there: ScopedCSSName carries the
// scope (core/style/scoped_css_name.h:27-57 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and inheritance copies the
// names as they are.
func TestPseudoElementInheritsAnimationNameWithItsScope(t *testing.T) {
	hostShadowCases{
		{"names a ::part() rule of the document gave the element",
			`<style>@keyframes k { from, to { list-style-type: "D" } } #host::part(p) { animation-name: k }</style><div id="host"></div>`,
			`<style>@keyframes k { from, to { list-style-type: "S" } }
				p::before { display: list-item; content: "x"; animation-name: inherit; animation-duration: 1s }</style><p part="p">a</p>`,
			`D|x`},
		{"names a rule of the shadow tree gave a slotted element",
			`<style>@keyframes k { from, to { list-style-type: "D" } }
				p::before { display: list-item; content: "x"; animation-name: inherit; animation-duration: 1s }</style><div id="host"><p>a</p></div>`,
			`<style>@keyframes k { from, to { list-style-type: "S" } } ::slotted(p) { animation-name: k }</style><slot></slot>`,
			`S|x`},
	}.run(t)
}

// What a var() of `revert-layer` goes back to may itself wait for a
// substitution, and may yield `revert-layer` again: each is resolved as the
// declaration it is (StyleCascade::ResolveRevertLayer calling Resolve on
// the value found, core/css/resolver/style_cascade.cc:1558-1574 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCounterStyleNameUnderAVarOfRevertLayer(t *testing.T) {
	hostShadowCases{
		{"a pending substitution of the layer below",
			docFoo + `<div id="host"></div>`,
			shadowFoo + `<style>@layer a, b;
				@layer a { li { --x: foo; list-style: var(--x) } }
				@layer b { li { list-style-type: var(--u, revert-layer) } }</style><li>a</li>`, `S`},
		{"a var() of revert-layer in the layer below",
			docFoo + `<div id="host"></div>`,
			shadowFoo + `<style>@layer a, b, c;
				@layer a { li { list-style-type: foo } }
				@layer b { li { list-style-type: var(--u, revert-layer) } }
				@layer c { li { list-style-type: var(--v, revert-layer) } }</style><li>a</li>`, `S`},
		{"a var() of a name in the layer below, in another scope",
			docFoo + `<style>#host::part(p) { list-style-type: var(--u, revert-layer) }</style><div id="host"></div>`,
			shadowFoo + `<style>li { --x: foo; list-style-type: var(--x) }</style><li part="p">a</li>`, `S`},
	}.run(t)
}

// A var() that yields a CSS-wide keyword from the element's own custom
// properties reads the animated value of a custom property an animation
// animates (the interpolations of custom properties are in the cascade
// before a var() is substituted, StyleCascade::ApplyInterpolationMap,
// core/css/resolver/style_cascade.cc:859-892 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestVarOfAnAnimatedCustomPropertyIsNotAKeyword(t *testing.T) {
	wantGeneratedTexts(t, `Z`, `<style>@keyframes k { from, to { --c: "Z" } }
		li { animation: k 1s; list-style-type: var(--c, inherit) }</style><ol><li>a</li></ol>`)
}

// Between a neutral keyframe and one that gives the same name, the name is
// the underlying one, with its scope, up to the midpoint and the keyframe's
// from there (the flip of a property that does not interpolate,
// CSSDefaultInterpolationType, core/animation/interpolation_types_map.cc:
// 503-504 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCounterStyleNameOfAKeyframeFlipsAtTheMidpoint(t *testing.T) {
	const shadow = shadowFoo + `<style>li { list-style-type: foo }</style><li part="p">a</li>`
	page := func(delay string) string {
		return docFoo + `<style>@keyframes k { to { list-style-type: foo } }
			#host::part(p) { animation: k 1s linear ` + delay + ` }</style><div id="host"></div>`
	}
	hostShadowCases{
		{"before the midpoint", page("-0.25s"), shadow, `S`},
		{"after the midpoint", page("-0.75s"), shadow, `D`},
	}.run(t)
}

// A var() of a custom property reads that property's computed value: a
// CSS-wide keyword the custom property's own var() yields is the custom
// property's, not the keyword of the property that refers to it
// (StyleCascade::ResolveVarInto applying the custom property first,
// core/css/resolver/style_cascade.cc:1786-1800 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestVarOfACustomPropertyThatYieldsAKeyword(t *testing.T) {
	for _, c := range []struct{ name, page, want string }{
		{"unset on the custom property inherits it",
			`<style>li { --k: var(--u, unset); list-style-type: var(--k) }</style>
			<ol style="--k: 'P'; list-style-type: decimal"><li>a</li></ol>`, `P`},
		{"initial on the custom property makes the var() invalid, and the property inherits",
			`<style>li { --k: var(--u, initial); list-style-type: var(--k) }</style>
			<ol style="list-style-type: 'P'"><li>a</li></ol>`, `P`},
	} {
		t.Run(c.name, func(t *testing.T) { wantGeneratedTexts(t, c.want, c.page) })
	}
}

// The declaration a var() of `revert-layer` goes back to is found whichever
// declaration of the property was applied last.
func TestVarOfRevertLayerUnderALosingVar(t *testing.T) {
	wantGeneratedTexts(t, `Z`, `<style>@layer z, a, b;
		@layer z { li { list-style-type: "Z" } }
		@layer a { li { list-style-type: var(--u, revert-layer) } }
		@layer b { li { list-style-type: var(--v, revert-layer) } ol li { list-style-type: revert-layer } }
		</style><ol><li>a</li></ol>`)
}

// The var() put back for an animated custom property is the one of the
// declaration the keyword came from, with the scope of that declaration.
func TestVarOfAnAnimatedCustomPropertyUnderRevertLayer(t *testing.T) {
	wantGeneratedTexts(t, `Z`, `<style>@keyframes k { from, to { --c: "Z" } } @layer a, b;
		@layer a { li { list-style-type: var(--c, inherit) } }
		@layer b { li { list-style-type: var(--u, revert-layer) } }
		li { animation: k 1s }</style><ol><li>a</li></ol>`)
	wantGeneratedTexts(t, `S`, docFoo+`<div id="host"></div>`,
		[2]string{"host", shadowFoo + `<style>@keyframes k { from, to { --c: foo } }
			li { animation: k 1s; list-style-type: var(--c, inherit) }</style><li>a</li>`})
}

// The var() put back for an animated custom property is the one that refers
// to it, whichever declaration the keyword it yielded went back to.
func TestVarOfAnAnimatedCustomPropertyOverAVarOfAKeyword(t *testing.T) {
	wantGeneratedTexts(t, `Z`, `<style>@keyframes k { from, to { --c: "Z" } } @layer a, b;
		@layer a { li { list-style-type: var(--u, inherit) } }
		@layer b { li { list-style-type: var(--c, revert-layer) } }
		li { animation: k 1s }</style><ol><li>a</li></ol>`)
}

// A var() that yields a CSS-wide keyword is resolved in the cascade only for
// the properties whose names have a scope; any other keeps its var() to be
// substituted when read, where `initial` on an inherited property does not
// take the parent's value.
func TestVarOfInitialOnAnInheritedPropertyDoesNotInherit(t *testing.T) {
	root := shadowPageLayoutRoot(t, `<div style="visibility: hidden"><p style="visibility: var(--u, initial)">a</p></div>`)
	var visit func(n *LayoutInputNode) bool
	visit = func(n *LayoutInputNode) bool {
		if n.TagName() == "p" {
			if got := n.Style().GetVisibility(); got == "hidden" {
				t.Errorf("visibility of p = %s, want the initial value", got)
			}
			return true
		}
		for _, c := range n.Children() {
			if visit(c) {
				return true
			}
		}
		return false
	}
	if !visit(root) {
		t.Fatal("no box for p")
	}
}
