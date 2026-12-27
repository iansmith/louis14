package css

import (
	"cmp"
	"fmt"
	"maps"
	"strings"
	"testing"

	"louis14/pkg/html"
)

// Every value wanted in this file is the one Chrome 158 computes for the
// same markup.

// cascadeCase is a target element, #t (class t), in a parent, #p; css styles
// both, and want is the value of prop on #t.
type cascadeCase struct {
	name, css, prop, want string
}

func checkCascadeCases(t *testing.T, cases []cascadeCase) {
	t.Helper()
	for _, tc := range cases {
		styles := cascadeHTML(t, `<style>`+tc.css+`</style><div id="p"><div id="t" class="t">a</div></div>`, nil)
		if got, _ := styleByID(t, styles, "t").Get(tc.prop); got != tc.want {
			t.Errorf("%s: %s = %q, want %q", tc.name, tc.prop, got, tc.want)
		}
	}
}

// A custom property is computed on the element that declares it, and its
// children inherit the computed value: what they set does not change it
// (StyleCascade::ResolveCustomProperty,
// core/css/resolver/style_cascade.cc:1349 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1392 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCustomPropertyIsComputedWhereDeclared(t *testing.T) {
	checkCascadeCases(t, []cascadeCase{
		{"the child sets the property referred to", `#p{--y:1px; --x:var(--y)} #t{--y:2px}`, "--x", "1px"},
		{"a var() of it", `#p{--y:1px; --x:var(--y)} #t{--y:2px; margin-left:var(--x)}`, "margin-left", "1px"},
		{"a shorthand's var() of it", `#p{--y:1px; --x:var(--y)} #t{--y:2px; margin:var(--x)}`, "margin-left", "1px"},
		{"its fallback was used at the parent", `#p{--x:var(--y,1px)} #t{--y:2px; margin-left:var(--x,3px)}`, "margin-left", "1px"},
		{"invalid at the parent stays invalid", `#p{--x:var(--y)} #t{--y:2px; margin-left:var(--x,3px)}`, "margin-left", "3px"},
		{"env()", `#p{--x:env(nope,1px)}`, "--x", "1px"},
		{"env() without a value is invalid", `#p{--x:env(nope)} #t{margin-left:var(--x,3px)}`, "margin-left", "3px"},
		{"an element's own keyword inherits", `#p{--y:1px; --x:var(--y)} #t{--y:2px; --x:unset; margin-left:var(--x)}`, "margin-left", "1px"},
	})
}

// A cycle makes every custom property in it invalid at computed-value time,
// and only those: one that points at the cycle uses its fallback. A fallback
// that is not used is not looked into, so it closes no cycle
// (CascadeResolver::DetectCycle and InCycle,
// core/css/resolver/cascade_resolver.cc, with StyleCascade::ResolveVarInto,
// core/css/resolver/style_cascade.cc:1775 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCustomPropertyCycles(t *testing.T) {
	checkCascadeCases(t, []cascadeCase{
		{"two properties", `#t{--a:var(--b); --b:var(--a); margin-left:var(--a,1px)}`, "margin-left", "1px"},
		{"two properties with fallbacks", `#t{--a:var(--b,2px); --b:var(--a,3px); margin-left:var(--a,1px)}`, "margin-left", "1px"},
		{"three properties", `#t{--a:var(--b); --b:var(--c); --c:var(--a); margin-left:var(--b,1px)}`, "margin-left", "1px"},
		{"one that points at the cycle", `#t{--a:var(--b); --b:var(--a); --c:var(--a,1px)}`, "--c", "1px"},
		{"one that points at a self-reference", `#t{--a:var(--a,2px); --c:var(--a,1px)}`, "--c", "1px"},
		{"a cycle through a used fallback", `#t{--a:var(--nope,var(--a)); margin-left:var(--a,1px)}`, "margin-left", "1px"},
		{"no cycle through an unused fallback", `#t{--e:1px; --a:var(--e,var(--a)); margin-left:var(--a,2px)}`, "margin-left", "1px"},
		{"the cycle hides the inherited value", `#p{--a:4px} #t{--a:var(--b); --b:var(--a); margin-left:var(--a,1px)}`, "margin-left", "1px"},
		{"no cycle between the parent's and the child's", `#p{--c:var(--a,1px)} #t{--a:var(--c)}`, "--a", "1px"},
	})
}

// The text substituted keeps the token boundaries, an empty value is a
// value, and the names are case-sensitive (StyleCascade::TokenSequence,
// core/css/resolver/style_cascade.cc:1070-1140 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCustomPropertySubstitutedText(t *testing.T) {
	checkCascadeCases(t, []cascadeCase{
		{"tokens do not fuse", `#t{--p:P; --x:var(--p)var(--p)}`, "--x", "P/**/P"},
		{"numbers do not fuse", `#t{--A:1; --a:2; --x:var(--A)var(--a)}`, "--x", "1/**/2"},
		{"an empty value", `#t{--e:; --x:[var(--e)]}`, "--x", "[]"},
		{"an empty value is not the fallback", `#t{--e:; --x:a var(--e,zz)b}`, "--x", "a b"},
		{"a var() in a string is text", `#t{--p:P; --x:"var(--p)" var(--p)}`, "--x", `"var(--p)" P`},
	})
}

// An env() name is case-sensitive, and an unknown one with no fallback is
// invalid at computed-value time (StyleCascade::ResolveEnvInto,
// core/css/resolver/style_cascade.cc:2382 @
// feb46ee808abee961e9321277b70b55697d3f8ad; the names set are
// core/css/style_environment_variables.cc:22-51 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestEnvSubstitution(t *testing.T) {
	checkCascadeCases(t, []cascadeCase{
		{"a known name", `#t{margin-left:env(safe-area-inset-top,9px)}`, "margin-left", "0px"},
		{"a maximum inset", `#t{margin-left:env(safe-area-max-inset-bottom,9px)}`, "margin-left", "0px"},
		{"another case", `#t{margin-left:env(SAFE-AREA-INSET-TOP,9px)}`, "margin-left", "9px"},
		{"a name that is not set", `#t{margin-left:env(titlebar-area-x,7px)}`, "margin-left", "7px"},
		{"a fallback with env()", `#t{margin-left:env(nope,env(nope2,7px))}`, "margin-left", "7px"},
		{"a shorthand is pending", `#t{margin-left:1px} #t#t{margin:env(nope,5px) 3px}`, "margin-left", "3px"},
		{"an invalid shorthand unsets", `#t{margin-left:1px} #t#t{margin:env(nope)}`, "margin-left", initialValue(t, "margin-left")},
	})
}

// shorthandSamples holds a value of each shorthand that sets its longhands
// to other values than their initial ones.
var shorthandSamples = map[string]string{
	"animation":              "k 2s linear 1s infinite reverse both paused",
	"background":             "green url(a.png) no-repeat 1px 2px / 3px 4px padding-box content-box fixed",
	"border":                 "4px dashed green",
	"border-block":           "4px dashed green",
	"border-block-end":       "4px dashed green",
	"border-block-start":     "4px dashed green",
	"border-bottom":          "4px dashed green",
	"border-color":           "green blue red lime",
	"border-image":           "url(a.png) 1 / 2px / 3px round",
	"border-inline":          "4px dashed green",
	"border-inline-end":      "4px dashed green",
	"border-inline-start":    "4px dashed green",
	"border-left":            "4px dashed green",
	"border-radius":          "1px 2px 3px 4px / 5px",
	"border-right":           "4px dashed green",
	"border-style":           "solid dashed dotted double",
	"border-top":             "4px dashed green",
	"border-width":           "1px 2px 3px 4px",
	"column-rule":            "4px dashed green",
	"columns":                "3 20px",
	"contain-intrinsic-size": "1px 2px",
	"flex":                   "2 3 4px",
	"flex-flow":              "column wrap",
	"font":                   "italic small-caps bold condensed 20px/2 serif",
	"font-synthesis":         "none",
	"font-variant":           "small-caps tabular-nums",
	"gap":                    "1px 2px",
	"grid":                   "1px / 2px",
	"grid-area":              "1 / 2 / 3 / 4",
	"grid-column":            "1 / 2",
	"grid-row":               "1 / 2",
	"grid-template":          "1px / 2px",
	"inset":                  "1px 2px 3px 4px",
	"inset-block":            "1px 2px",
	"inset-inline":           "1px 2px",
	"list-style":             "square inside url(a.png)",
	"margin":                 "1px 2px 3px 4px",
	"margin-block":           "1px 2px",
	"margin-inline":          "1px 2px",
	"outline":                "4px dashed green",
	"padding":                "1px 2px 3px 4px",
	"padding-block":          "1px 2px",
	"padding-inline":         "1px 2px",
	"place-content":          "center end",
	"place-items":            "center end",
	"place-self":             "center end",
	"scroll-margin":          "1px 2px 3px 4px",
	"scroll-margin-block":    "1px 2px",
	"scroll-margin-inline":   "1px 2px",
	"scroll-padding":         "1px 2px 3px 4px",
	"scroll-padding-block":   "1px 2px",
	"scroll-padding-inline":  "1px 2px",
	"text-decoration":        "underline 2px wavy green",
	"text-emphasis":          "open dot green",
	"text-wrap":              "balance",
	"white-space":            "pre",
}

// Every shorthand whose value holds var() is pending until the substitution
// and then sets each longhand as the literal value does, also over an
// earlier declaration (StyleCascade::ResolvePendingSubstitution,
// core/css/resolver/style_cascade.cc:1444 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :1487 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestEveryShorthandIsPending(t *testing.T) {
	computed := func(css string) *Style {
		return styleByID(t, cascadeHTML(t, `<div id="t" style="`+css+`">a</div>`, nil), "t")
	}
	unset := computed("")
	for shorthand := range shorthandLonghands {
		sample, ok := shorthandSamples[shorthand]
		if !ok {
			t.Errorf("%s has no value in shorthandSamples", shorthand)
			continue
		}
		literal := computed(shorthand + ": " + sample)
		if maps.Equal(literal.Properties, unset.Properties) {
			t.Errorf("%s: %s sets nothing", shorthand, sample)
		}
		viaVar := computed("--v: " + sample + "; " + shorthand + ": var(--v)")
		// Every property is compared, since a logical longhand is computed
		// under its physical name.
		properties := maps.Clone(literal.Properties)
		maps.Copy(properties, viaVar.Properties)
		delete(properties, "--v")
		for property := range properties {
			want, got := computedOrInitial(literal, property), computedOrInitial(viaVar, property)
			if got != want {
				t.Errorf("%s: var(--v) with --v: %s: %s = %q, want %q (as the literal)", shorthand, sample, property, got, want)
			}
		}
	}
}

// What a pending shorthand leaves when the substitution is invalid or yields
// a CSS-wide keyword, and what outranks it.
func TestPendingShorthandCascade(t *testing.T) {
	checkCascadeCases(t, []cascadeCase{
		{"revert-layer through outline", `@layer a{#t{outline:4px solid red}} @layer b{#t{outline:var(--nope,revert-layer)}}`, "outline-width", "4px"},
		{"an invalid outline", `#t{outline:4px solid red} #t#t{outline:var(--nope)}`, "outline-style", initialValue(t, "outline-style")},
		{"a later longhand", `#t{--v:1px; inset:var(--v); left:2px}`, "left", "2px"},
		{"transition", `#t{--v:margin-left 3s; transition:var(--v)}`, "transition", "margin-left 3s"},
		{"all", `#t{margin-left:4px} #t#t{all:var(--nope)}`, "margin-left", initialValue(t, "margin-left")},
		{"all with a keyword", `#p{margin-left:4px} #t{all:var(--nope,inherit)}`, "margin-left", "4px"},
	})
}

// checkVisitedCases checks what is in the Properties of #t, a visited link:
// getComputedStyle reads them (pkg/js/computed_style.go), so a value has to be
// there and not only in Get.
func checkVisitedCases(t *testing.T, cases []cascadeCase) {
	t.Helper()
	for _, tc := range cases {
		styles := cascadeHTML(t, `<style>#p{--c:green; color:red} `+tc.css+`</style><div id="p"><a id="t" href="">a</a></div>`, nil)
		if got := styleByID(t, styles, "t").Properties[tc.prop]; got != tc.want {
			t.Errorf("%s: %s = %q, want %q", cmp.Or(tc.name, tc.css), tc.prop, got, tc.want)
		}
	}
}

// A var() in a :visited rule is substituted like any other, also when no
// other declaration of the element has one.
func TestVisitedRuleVarIsResolved(t *testing.T) {
	var cases []cascadeCase
	for _, tc := range []struct{ declaration, prop, want string }{
		{"color: var(--c)", "color", "green"},
		{"color: var(--nope, initial)", "color", nonDefaultInitialValues["color"]},
		{"outline: medium solid var(--c)", "outline-color", "green"},
		{"outline-color: var(--c)", "outline-color", "green"},
		{"border: medium solid var(--c)", "border-left-color", "green"},
		{"border-inline: medium solid var(--c)", "border-left-color", "green"},
		{"border-block: medium solid var(--c)", "border-top-color", "green"},
		{"border-inline-start-color: var(--c)", "border-left-color", "green"},
		{"column-rule: medium solid var(--c)", "column-rule-color", "green"},
		{"text-decoration: solid underline var(--c)", "text-decoration-color", "green"},
	} {
		cases = append(cases, cascadeCase{css: `#t{color:red} #t:visited{` + tc.declaration + `}`, prop: tc.prop, want: tc.want})
	}
	checkVisitedCases(t, cases)
}

// What a :visited rule may not set does not override what the other rules do,
// whichever of a logical and a physical longhand each of them names.
func TestVisitedRuleDropsDeclarations(t *testing.T) {
	checkVisitedCases(t, []cascadeCase{
		{css: `#t{margin-inline-start: 10px} #t:visited{margin-left: 5px}`, prop: "margin-left", want: "10px"},
		{css: `#t{margin-left: 10px} #t:visited{margin-inline-start: 5px}`, prop: "margin-left", want: "10px"},
		{css: `#t{padding-inline: 10px} #t:visited{padding: 5px}`, prop: "padding-left", want: "10px"},
		{css: `#t{padding-inline: 10px} #t:visited{--v: 5px; padding: var(--v)}`, prop: "padding-left", want: "10px"},
		{css: `#t{inline-size: 10px} #t:visited{width: 5px}`, prop: "width", want: "10px"},
		{css: `#t{border-inline-start: 10px solid red} #t:visited{border: 5px dotted blue}`, prop: "border-left-width", want: "10px"},
		{css: `#t{border-inline-start: 10px solid red} #t:visited{border: 5px dotted blue}`, prop: "border-left-color", want: "blue"},
	})
}

// A CSS-wide keyword a substitution yields for a custom property is applied
// as if it were declared.
func TestCustomPropertyKeywords(t *testing.T) {
	checkCascadeCases(t, []cascadeCase{
		{"initial", `#t{--i:initial; margin-left:var(--i,1px)}`, "margin-left", "1px"},
		{"initial from a fallback", `#p{--i:2px} #t{--i:var(--nope,initial); margin-left:var(--i,1px)}`, "margin-left", "1px"},
		{"inherit from a fallback", `#p{--i:2px} #t{--i:var(--nope,inherit); margin-left:var(--i,1px)}`, "margin-left", "2px"},
		{"unset from a fallback", `#p{--i:2px} #t{--i:var(--nope,unset); margin-left:var(--i,1px)}`, "margin-left", "2px"},
		{"revert from a fallback", `#p{--i:2px} #t{--i:var(--nope,revert); margin-left:var(--i,1px)}`, "margin-left", "2px"},
		{"revert inherits", `#p{--i:2px} #t{--i:1px} #t#t{--i:revert}`, "--i", "2px"},
		{"a keyword in a longer value is text", `#t{--i:var(--nope,initial) 1px}`, "--i", "initial 1px"},
		{"revert-layer from a fallback", `@layer a{#t{--q:1px}} @layer b{#t{--q:var(--nope,revert-layer)}}`, "--q", "1px"},
		{"the layer below has a var()", `@layer a{#t{--y:1px; --q:var(--y)}} @layer b{#t{--q:var(--nope,revert-layer)}}`, "--q", "1px"},
	})
}

// computedOrInitial is st's value of longhand. An absent longhand is its
// initial value, which a var() shorthand may set explicitly so that an
// inherited longhand does not inherit.
func computedOrInitial(st *Style, longhand string) string {
	if v, ok := st.Get(longhand); ok {
		return v
	}
	return nonDefaultInitialValues[longhand]
}

// The text a substitution may give is limited to
// CSSVariableData::kMaxVariableBytes (core/css/css_variable_data.h:158 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so properties that each double
// the one before do not expand without end.
func TestSubstitutionLengthLimit(t *testing.T) {
	var css strings.Builder
	css.WriteString("--x0: aaaaaaaaaaaaaaaa;")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&css, "--x%d: var(--x%d) var(--x%d);", i, i-1, i-1)
	}
	styles := cascadeHTML(t, `<div id="t" style="`+css.String()+` margin-left: var(--x60, 1px)">a</div>`, nil)
	style := styleByID(t, styles, "t")
	if got, _ := style.Get("--x10"); len(got) != 1024*17-1 {
		t.Errorf("--x10 has %d bytes, want %d", len(got), 1024*17-1)
	}
	if got, _ := style.Get("margin-left"); got != "1px" {
		t.Errorf("margin-left = %q, want 1px, the fallback for a value over the limit", got)
	}
}

// A pseudo-element inherits the computed custom properties of its
// originating element and computes its own.
func TestPseudoElementCustomProperties(t *testing.T) {
	src := `<style>#c{--y:1px; --x:var(--y); --w:3px}
		#c::before{content:"x"; --y:2px; margin-left:var(--x); margin-right:var(--y); --w:revert; padding-left:var(--w)}
		#c::selection{--c:var(--d); --d:var(--c); background-color:var(--c, green)}</style><div id="c">y</div>`
	doc, err := html.Parse(src)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	c := doc.Root.ElementByID("c")
	originating := styleByID(t, ApplyStylesToDocument(doc, 800, 600), "c")
	sheets := ParseDocumentStylesheets(doc)
	for _, tc := range []struct{ pseudo, prop, want string }{
		{"before", "margin-left", "1px"},
		{"before", "margin-right", "2px"},
		{"before", "padding-left", "3px"},
		{"selection", "background-color", "green"},
	} {
		pseudo := ComputePseudoElementStyle(c, tc.pseudo, sheets, 800, 600, originating)
		if got, _ := pseudo.Get(tc.prop); got != tc.want {
			t.Errorf("::%s %s = %q, want %q", tc.pseudo, tc.prop, got, tc.want)
		}
	}
}

// An attr() without a type is a string, empty for want of an attribute and a
// fallback; one with a type is invalid then. In a pseudo-element it reads the
// originating element (StyleCascade::ResolveAttrInto,
// core/css/resolver/style_cascade.cc:2377 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :2423 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestAttrInCustomPropertiesAndShorthands(t *testing.T) {
	src := `<style>
		#p{--x:1px}
		#t{--untyped:attr(id); --missing:attr(nope); --quoted:attr(q); --typed:attr(w type(<length>));
			--nested:a attr(w type(<length>))b; --invalid:attr(nope type(<length>)); --fallback:attr(nope,2px);
			--var:attr(nope type(<length>), var(--x)); margin-left:var(--invalid, 3px);
			padding:var(--x) attr(nope type(<length>), 3px)}
		#t::before{--c:attr(id); content:var(--c)}
		</style><div id="p"><div id="t" w="5px" q='a"b\c '>a</div></div>`
	doc, err := html.Parse(src)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	element := styleByID(t, ApplyStylesToDocument(doc, 800, 600), "t")
	before := ComputePseudoElementStyle(doc.Root.ElementByID("t"), "before", ParseDocumentStylesheets(doc), 800, 600, element)
	for _, tc := range []struct {
		style      *Style
		prop, want string
	}{
		{element, "--untyped", `"t"`},
		{element, "--missing", `''`},
		{element, "--quoted", `"a\"b\\c "`},
		{element, "--typed", "5px"},
		{element, "--nested", "a 5px/**/b"},
		{element, "--fallback", "2px"},
		{element, "--var", "1px"},
		{element, "margin-left", "3px"},
		{element, "padding-right", "3px"},
		{before, "content", `"t"`},
	} {
		if got, _ := tc.style.Get(tc.prop); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.prop, got, tc.want)
		}
	}
}

// A custom property that refers to an animated one follows it, and one an
// animation puts in a cycle is invalid
// (StyleCascade::ApplyInterpolationMap,
// core/css/resolver/style_cascade.cc:859 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :892 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestAnimatedCustomPropertyIsRead(t *testing.T) {
	for _, tc := range []animatedVarCase{
		{
			name:  "through one that is not animated",
			decls: "--a: 1px; --b: var(--a); margin-left: var(--b)",
			frame: "--a: 2px",
			want:  map[string]string{"--b": "2px", "margin-left": "2px"},
		},
		{
			name:  "a cycle the animation closes",
			decls: "--a: 1px; --b: var(--a); margin-left: var(--b, 3px)",
			frame: "--a: var(--b)",
			want:  map[string]string{"margin-left": "3px"},
		},
		{
			name:   "an inherited one is computed",
			parent: "--a: 1px; --b: var(--a)",
			decls:  "margin-left: var(--b)",
			frame:  "--a: 2px",
			want:   map[string]string{"margin-left": "1px"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) { checkAnimatedVar(t, tc) })
	}
}

// Values put side by side by a substitution stay separate tokens for the
// parser of the property, while a custom property shows the comment put
// between them (StyleCascade::TokenSequence, core/css/resolver/
// style_cascade.cc:1070-1199 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestAdjacentSubstitutionsInPropertyValues(t *testing.T) {
	const vars = `#t{--a:1px; --b:2px; --c:red; --n:3; --h:120; --s:100%; --l:50%; --joined:var(--a)var(--b)} `
	checkCascadeCases(t, []cascadeCase{
		{"border", vars + `#t{border:var(--a)solid var(--c)}`, "border-left-width", "1px"},
		{"margin", vars + `#t{margin:var(--a)var(--b)}`, "margin-right", "2px"},
		{"gap", vars + `#t{gap:var(--a)var(--b)}`, "column-gap", "2px"},
		{"a longhand", vars + `#t{color:hsl(var(--h)var(--s)var(--l))}`, "color", "hsl(120 100% 50%)"},
		{"through a custom property", vars + `#t{margin:var(--joined)}`, "margin-right", "2px"},
		{"the custom property itself", vars, "--joined", "1px/**/2px"},
		{"percentages in a shorthand", vars + `#t{margin:var(--s)var(--l)}`, "margin-right", "50%"},
		{"a function before a keyword", vars + `#t{border:calc(var(--a))var(--c)solid}`, "border-left-style", "solid"},
	})
	styles := cascadeHTML(t, `<div id="t" style="--n:3; margin-left:var(--n)px"></div>`, nil)
	if got := styleByID(t, styles, "t").GetMargin().Left; got != 0 {
		t.Errorf("a number and a unit make a length: margin-left is %v, want 0", got)
	}
}

// A var() in a string is text, and url(var(--x)) is a bad-url token, which no
// property takes (CSSTokenizer::ConsumeUrlToken, core/css/parser/
// css_tokenizer.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestVarInStringsAndURLs(t *testing.T) {
	checkCascadeCases(t, []cascadeCase{
		{"a quoted url in a shorthand", `#t{background:url("var(--u)") red}`, "background-color", "red"},
		{"its image", `#t{background:url("var(--u)") red}`, "background-image", `url("var(--u)")`},
		{"beside a var()", `#t{--c:red; background:url("var(--u)") var(--c)}`, "background-color", "red"},
		{"its image beside a var()", `#t{--c:red; background:url("var(--u)") var(--c)}`, "background-image", `url("var(--u)")`},
		{"a longhand", `#t{background-image:url("var(--u)")}`, "background-image", `url("var(--u)")`},
		{"a family name", `#t{font:12px "var(--x)"}`, "font-size", "12px"},
		{"a family name from a custom property", `#t{--f:12px "var(--x)"; font:var(--f)}`, "font-size", "12px"},
		{"a bad url in a shorthand", `#t{--u:x.png; background:blue; background:url(var(--u)) red}`, "background-color", "blue"},
		{"a bad url in a longhand", `#t{--u:x.png; background-image:none; background-image:url(var(--u))}`, "background-image", "none"},
		{"a bad url beside a var()", `#t{--u:x.png; --c:red; background:blue; background:url(var(--u)) var(--c)}`, "background-color", "blue"},
	})
	// Such a shorthand is not pending, or no longer once substituted.
	styles := cascadeHTML(t, `<div id="t" style='font:12px "var(--x)"; list-style:url("var(--u)") inside; --f:12px "env(x)"'><p id="c" style="font:var(--f)"></p></div>`, nil)
	for _, id := range []string{"t", "c"} {
		assertNoPendingSubstitution(t, "#"+id, styleByID(t, styles, id))
	}
}

// A CSS-wide keyword in a keyframe, declared or given by a substitution, is
// the one of the animation origin: only `revert-layer` is the value from
// before the animation (StyleCascade::Resolve through
// CSSInterpolationEnvironment::Resolve,
// core/animation/css_interpolation_environment.cc:14-25 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestKeyframeCSSWideKeywords(t *testing.T) {
	const parent, decls = "color: green; --z: parent", "color: red; opacity: 0.25; margin-left: 4px; --z: own; --a: var(--b); --b: var(--a); --fs: 12px; font: italic 700 9px Q"
	for _, tc := range []animatedVarCase{
		{name: "initial", frame: "opacity: initial; margin-left: initial; --z: initial",
			want: map[string]string{"opacity": initialValue(t, "opacity"), "margin-left": initialValue(t, "margin-left"), "--z": ""}},
		{name: "unset", frame: "color: unset; margin-left: unset; --z: unset",
			want: map[string]string{"color": "green", "margin-left": initialValue(t, "margin-left"), "--z": "parent"}},
		{name: "inherit", frame: "color: inherit; --z: inherit",
			want: map[string]string{"color": "green", "--z": "parent"}},
		{name: "revert", frame: "color: revert; margin-left: revert; --z: revert",
			want: map[string]string{"color": "green", "margin-left": initialValue(t, "margin-left"), "--z": "parent"}},
		{name: "revert-layer", frame: "color: revert-layer; margin-left: revert-layer; --z: revert-layer",
			want: map[string]string{"color": "red", "margin-left": "4px", "--z": "own"}},
		{name: "invalid at computed-value time", frame: "color: var(--nope); margin-left: var(--nope); --z: var(--nope)",
			want: map[string]string{"color": "green", "margin-left": initialValue(t, "margin-left"), "--z": "parent"}},
		{name: "a cycle", frame: "color: var(--a); opacity: var(--a)",
			want: map[string]string{"color": "green", "opacity": initialValue(t, "opacity")}},
		{name: "a longhand the shorthand omits", frame: "font: var(--fs)/3 serif",
			want: map[string]string{"font-style": "normal", "font-weight": "normal", "font-size": "12px"}},
		{name: "an invalid shorthand", frame: "margin: var(--nope)",
			want: map[string]string{"margin-left": initialValue(t, "margin-left")}},
	} {
		tc.parent, tc.decls = parent, decls
		t.Run(tc.name, func(t *testing.T) { checkAnimatedVar(t, tc) })
	}
}

// Text that is already apart comes back unchanged, but for its comments.
func TestSeparateTokens(t *testing.T) {
	for _, tc := range []struct{ value, want string }{
		{"", ""},
		{"red", "red"},
		{"1px solid red", "1px solid red"},
		{"hsl(120 100%50%)", "hsl(120 100% 50%)"},
		{"1px/**/2px", "1px 2px"},
		{"rgb(1,2,3)solid#f00", "rgb(1,2,3) solid #f00"},
		{`"a""b"url(c)`, `"a" "b" url(c)`},
		{"[a]10px[b]", "[a] 10px [b]"},
		{"1/2", "1/2"},
		{"-1px", "-1px"},
	} {
		if got := separateTokens(tc.value); got != tc.want {
			t.Errorf("separateTokens(%q) = %q, want %q", tc.value, got, tc.want)
		}
	}
}

// cornerRadii is what #t rounds the corners of a 100px square to: top left, top
// right, bottom right and bottom left.
func cornerRadii(t *testing.T, styles map[*html.Node]*Style) [4]float64 {
	t.Helper()
	var radii [4]float64
	for i, corner := range styleByID(t, styles, "t").GetBorderRadiiResolved(100, 100) {
		radii[i] = corner.Rx
	}
	return radii
}

// A border-radius with var() and the corners win or lose against each other,
// and against its literal values, in cascade order.
func TestBorderRadiusCascade(t *testing.T) {
	const vars = `#t{--r:10px; --z:0px} `
	for _, tc := range []struct {
		name, css string
		want      [4]float64
	}{
		{"one value", vars + `#t{border-radius:var(--r)}`, [4]float64{10, 10, 10, 10}},
		{"a percentage", `#t{--r:20%; border-radius:var(--r)}`, [4]float64{20, 20, 20, 20}},
		{"env()", `#t{border-radius:env(nope,10px)}`, [4]float64{10, 10, 10, 10}},
		{"two values", vars + `#t{border-radius:var(--r) 4px}`, [4]float64{10, 4, 10, 4}},
		{"over an earlier value", `#t{border-radius:5px; border-radius:var(--no,4px)}`, [4]float64{4, 4, 4, 4}},
		{"zero over an earlier value", vars + `#t{border-radius:5px} #t#t{border-radius:var(--z)}`, [4]float64{}},
		{"invalid over an earlier value", `#t{border-radius:5px} #t#t{border-radius:var(--no)}`, [4]float64{}},
		{"a keyword over an earlier value", `#t{border-radius:5px} #t#t{border-radius:var(--no,initial)}`, [4]float64{}},
		{"under a later value", vars + `#t{border-radius:var(--r)} #t#t{border-radius:5px}`, [4]float64{5, 5, 5, 5}},
		{"under a later corner", vars + `#t{border-radius:var(--r)} #t#t{border-top-left-radius:1px}`, [4]float64{1, 10, 10, 10}},
		{"under a later zero corner", vars + `#t{border-radius:var(--r)} #t#t{border-top-left-radius:0}`, [4]float64{0, 10, 10, 10}},
		{"under four later zero corners", vars + `#t{border-radius:var(--r)} #t#t{border-top-left-radius:0; border-top-right-radius:0; border-bottom-right-radius:0; border-bottom-left-radius:0}`, [4]float64{}},
		{"two values under a later value", vars + `#t{border-radius:var(--r) 4px} #t#t{border-radius:5px}`, [4]float64{5, 5, 5, 5}},
		{"under two later values", vars + `#t{border-radius:var(--r)} #t#t{border-radius:0 0}`, [4]float64{}},
		{"under a later keyword", vars + `#t{border-radius:var(--r)} #t#t{border-radius:initial}`, [4]float64{}},
		{"under a corner that reverts", `@layer a{#t{--r:10px; border-radius:var(--r)}} @layer b{#t{border-top-left-radius:1px; border-top-left-radius:revert-layer}}`, [4]float64{10, 10, 10, 10}},
		{"a corner under a later value", vars + `#t{border-top-left-radius:1px} #t#t{border-radius:var(--r)}`, [4]float64{10, 10, 10, 10}},
		{"revert-layer", `@layer a{#t{border-radius:5px}} @layer b{#t{border-radius:7px} #t#t{border-radius:var(--no,revert-layer)}}`, [4]float64{5, 5, 5, 5}},
		{"a keyframe", `@keyframes k{from,to{border-radius:var(--r)}} ` + vars + `#t{border-radius:5px; animation:k 10s -5s linear}`, [4]float64{10, 10, 10, 10}},
		{"a literal keyframe", `@keyframes k{from,to{border-radius:3px}} ` + vars + `#t{border-radius:var(--r); animation:k 10s -5s linear}`, [4]float64{3, 3, 3, 3}},
		{"a literal keyframe and an animated variable", `@keyframes k{from,to{border-radius:3px; --r:6px}} ` + vars + `#t{border-radius:var(--r); animation:k 10s -5s linear}`, [4]float64{3, 3, 3, 3}},
		{"an animated variable", `@keyframes k{from,to{--r:6px}} ` + vars + `#t{border-radius:var(--r); animation:k 10s -5s linear}`, [4]float64{6, 6, 6, 6}},
		{"an animated variable beside a corner's keyframe", `@keyframes k{from,to{--r:6px; border-top-left-radius:1px}} ` + vars + `#t{border-radius:var(--r); animation:k 10s -5s linear}`, [4]float64{1, 6, 6, 6}},
		{"important over a keyframe", `@keyframes k{from,to{border-radius:3px}} ` + vars + `#t{border-radius:var(--r)!important; animation:k 10s -5s linear}`, [4]float64{10, 10, 10, 10}},
		{"a corner inherits a literal corner", `#p{border-radius:5px; border-top-left-radius:5px; border-top-right-radius:5px; border-bottom-right-radius:5px; border-bottom-left-radius:5px} #t{border-top-left-radius:inherit}`, [4]float64{5, 0, 0, 0}},
		{"inherit in a fallback", `#p{border-radius:7px} #t{border-radius:var(--no,inherit)}`, [4]float64{7, 7, 7, 7}},
	} {
		styles := cascadeHTML(t, `<style>`+tc.css+`</style><div id="p"><div id="t">a</div></div>`, nil)
		if got := cornerRadii(t, styles); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// border-radius animates by its corners, however many values each keyframe
// gives it and whether they have var(). Halfway through each animation.
func TestBorderRadiusKeyframes(t *testing.T) {
	const vars = `#t{--w:10px; --z:0px; animation:k 2s -1s linear paused} `
	for _, tc := range []struct {
		name, css string
		want      [4]float64
	}{
		{"one value to one value", vars + `@keyframes k{from{border-radius:0px} to{border-radius:10px}}`, [4]float64{5, 5, 5, 5}},
		{"one value to var()", vars + `@keyframes k{from{border-radius:0px} to{border-radius:var(--w)}}`, [4]float64{5, 5, 5, 5}},
		{"var() to one value", vars + `@keyframes k{from{border-radius:var(--w)} to{border-radius:0px}}`, [4]float64{5, 5, 5, 5}},
		{"var() to var()", vars + `@keyframes k{from{border-radius:var(--z)} to{border-radius:var(--w)}}`, [4]float64{5, 5, 5, 5}},
		{"one value to several", vars + `@keyframes k{from{border-radius:0px} to{border-radius:10px 20px}}`, [4]float64{5, 10, 5, 10}},
		{"several with var() to one value", vars + `@keyframes k{from{border-radius:var(--w) 20px} to{border-radius:0px}}`, [4]float64{5, 10, 5, 10}},
		{"one value to a corner", vars + `@keyframes k{from{border-radius:4px} to{border-top-left-radius:10px}}`, [4]float64{7, 2, 2, 2}},
		{"from one value", vars + `#t{border-radius:4px} @keyframes k{to{border-radius:10px}}`, [4]float64{7, 7, 7, 7}},
		{"from one value to var()", vars + `#t{border-radius:4px} @keyframes k{to{border-radius:var(--w)}}`, [4]float64{7, 7, 7, 7}},
		{"from several values", vars + `#t{border-radius:4px 2px} @keyframes k{to{border-radius:10px}}`, [4]float64{7, 6, 7, 6}},
		{"from corners to var()", vars + `#t{border-top-left-radius:4px; border-bottom-right-radius:2px} @keyframes k{to{border-radius:var(--w)}}`, [4]float64{7, 5, 6, 5}},
		{"over several values", vars + `#t{border-radius:3px 2px} @keyframes k{from{border-radius:0px} to{border-radius:10px}}`, [4]float64{5, 5, 5, 5}},
		{"under an important value", vars + `#t{border-radius:3px!important} @keyframes k{from{border-radius:0px} to{border-radius:var(--w)}}`, [4]float64{3, 3, 3, 3}},
		{"under important values", vars + `#t{border-radius:3px 2px!important} @keyframes k{from{border-radius:0px} to{border-radius:10px}}`, [4]float64{3, 2, 3, 2}},
		{"under an important corner", vars + `#t{border-top-left-radius:3px!important} @keyframes k{from{border-radius:0px} to{border-radius:var(--w)}}`, [4]float64{3, 5, 5, 5}},
		{"under four important corners", vars + `#t{border-top-left-radius:3px!important; border-top-right-radius:3px!important; border-bottom-right-radius:3px!important; border-bottom-left-radius:3px!important} @keyframes k{from{border-radius:0px} to{border-radius:var(--w)}}`, [4]float64{3, 3, 3, 3}},
		{"in two rules of one offset", vars + `@keyframes k{from{border-radius:0px} to{border-top-left-radius:20px} to{border-radius:10px}}`, [4]float64{5, 5, 5, 5}},
	} {
		styles := cascadeHTML(t, `<style>`+tc.css+`</style><div id="p"><div id="t">a</div></div>`, nil)
		if got := cornerRadii(t, styles); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The radius halfway from 10px to 20px, by the shorthand's transition or a
// corner's.
func TestBorderRadiusTransition(t *testing.T) {
	const corners = `border-top-left-radius:10px; border-top-right-radius:10px; border-bottom-right-radius:10px; border-bottom-left-radius:10px`
	for _, tc := range []struct {
		name, before, after, property string
		want                          [4]float64
	}{
		{"the shorthand", `border-radius:10px`, `border-radius:20px`, "border-radius", [4]float64{15, 15, 15, 15}},
		{"the shorthand from var()", `--r:10px; border-radius:var(--r)`, `--r:20px; border-radius:var(--r)`, "border-radius", [4]float64{15, 15, 15, 15}},
		{"all", `border-radius:10px`, `border-radius:20px`, "all", [4]float64{15, 15, 15, 15}},
		{"the shorthand to var()", `border-radius:10px`, `--r:20px; border-radius:var(--r)`, "border-radius", [4]float64{15, 15, 15, 15}},
		{"a corner", corners, strings.ReplaceAll(corners, "10px", "20px"), "border-top-left-radius", [4]float64{15, 20, 20, 20}},
	} {
		f := newTransitionFixture(t, `<style>#t.a{`+tc.before+`} #t.b{`+tc.after+`; transition-property:`+tc.property+`; transition-timing-function:steps(2, start)}</style><div id="t" class="a">a</div>`)
		styles := map[*html.Node]*Style{f.target: f.restyle("b")}
		if got := cornerRadii(t, styles); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// What getComputedStyle reads whole is there when a var() gave it.
func TestVarInShorthandsStoredWhole(t *testing.T) {
	checkCascadeCases(t, []cascadeCase{
		{"border-radius", `#t{--v:10px; border-radius:var(--v)}`, "border-radius", "10px"},
		{"an important corner beside a keyframe", `@keyframes k{from,to{border-radius:3px; --v:6px}} #t{--v:10px; border-radius:var(--v); border-top-left-radius:var(--v)!important; animation:k 10s -5s linear}`, "border-top-left-radius", "6px"},
		{"overflow", `#t{--v:hidden; overflow:var(--v)}`, "overflow", "hidden"},
		{"overflow with two values", `#t{--v:hidden; overflow:var(--v) scroll}`, "overflow", "hidden scroll"},
		{"overflow with a fallback", `#t{overflow:var(--no,clip)}`, "overflow-y", "clip"},
	})
}

// A function with spaces in it is one component of a shorthand.
func TestShorthandComponentsWithSpaces(t *testing.T) {
	const color, length = "rgba(0, 0, 0, 0.5)", "calc(1px + 2px)"
	for _, tc := range []struct{ shorthand, value, component, longhand, want string }{
		{"border", "20px solid %s", color, "border-left-color", color},
		{"border", "20px solid %s", color, "border-left-width", "20px"},
		{"border-left", "20px solid %s", color, "border-left-color", color},
		{"border-color", "red %s", color, "border-left-color", color},
		{"border-inline", "20px solid %s", color, "border-left-color", color},
		{"border-inline-start", "20px solid %s", color, "border-left-color", color},
		{"text-emphasis", "dot %s", color, "text-emphasis-color", color},
		{"inset", "0 %s", length, "left", length},
		{"margin-inline", "0 %s", length, "margin-right", length},
		{"flex", "1 1 %s", length, "flex-basis", length},
	} {
		literal := fmt.Sprintf(tc.value, tc.component)
		checkCascadeCases(t, []cascadeCase{
			{tc.shorthand, `#t{` + tc.shorthand + `:` + literal + `}`, tc.longhand, tc.want},
			{tc.shorthand + " with var()", `#t{--c:` + tc.component + `; ` + tc.shorthand + `:` + fmt.Sprintf(tc.value, "var(--c)") + `}`, tc.longhand, tc.want},
		})
	}
	checkCascadeCases(t, []cascadeCase{
		{"text-emphasis with a parenthesis in a string", `#t{text-emphasis:"(" red}`, "text-emphasis-color", "red"},
	})
}
