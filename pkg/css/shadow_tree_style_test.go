package css

import (
	"testing"

	"louis14/pkg/html"
)

// shadowStyleTest styles a page some of whose elements host shadow trees.
type shadowStyleTest struct {
	t      *testing.T
	doc    *html.Document
	styles map[*html.Node]*Style
}

// styleShadowPage parses page, attaches to each host of shadows, by its id
// and in order, an open shadow root holding the given markup, and styles the
// document.
func styleShadowPage(t *testing.T, page string, shadows ...[2]string) *shadowStyleTest {
	t.Helper()
	doc, err := html.Parse(page)
	if err != nil {
		t.Fatal(err)
	}
	s := &shadowStyleTest{t: t, doc: doc}
	for _, shadow := range shadows {
		root, message := doc.AttachShadow(s.node(shadow[0]), html.ShadowRootInit{Mode: "open"})
		if message != "" {
			t.Fatalf("AttachShadow(#%s): %s", shadow[0], message)
		}
		nodes, err := html.ParseFragment(shadow[1])
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range nodes {
			root.RootNode().AddChild(n)
		}
	}
	doc.UpdateActiveStyleSheets()
	s.styles = ApplyStylesToDocument(doc, 800, 600)
	return s
}

func (s *shadowStyleTest) node(id string) *html.Node {
	s.t.Helper()
	if n := s.doc.Root.ElementByID(id); n != nil {
		return n
	}
	for _, root := range s.doc.ShadowRoots() {
		if n := root.GetElementByID(id); n != nil {
			return n
		}
	}
	s.t.Fatalf("no element with id %q", id)
	return nil
}

func (s *shadowStyleTest) want(id, property, want string) {
	s.t.Helper()
	style := s.styles[s.node(id)]
	if style == nil {
		s.t.Errorf("#%s has no style, want %s: %s", id, property, want)
		return
	}
	if got, _ := style.Get(property); got != want {
		s.t.Errorf("#%s: %s is %q, want %q", id, property, got, want)
	}
}

func (s *shadowStyleTest) wantUnstyled(id string) {
	s.t.Helper()
	if s.styles[s.node(id)] != nil {
		s.t.Errorf("#%s has a style, want none: it is not in the flat tree", id)
	}
}

// Style recalc visits the flat tree, and an element inherits from its flat
// tree parent (Element::RecalcStyle and StyleRecalcContext,
// third_party/blink/renderer/core/dom/element.cc:5284-5294; ElementResolveContext,
// core/css/resolver/element_resolve_context.cc:58-108, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestStyleInheritsAlongTheFlatTree(t *testing.T) {
	t.Run("slotted content inherits from the slot", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host style="color: red"><p id=light style="color: inherit"></p><p id=plain>x</p></div>`,
			[2]string{"host", `<div id=wrap style="color: green"><slot id=slot></slot></div>`})
		s.want("wrap", "color", "green")
		s.want("slot", "color", "green")
		s.want("light", "color", "green")
		s.want("plain", "color", "green")
	})
	t.Run("a shadow tree inherits from its host", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host style="color: green; font-size: 20px; --x: 1px"></div>`,
			[2]string{"host", `<b id=in style="line-height: 2em; border-left-width: var(--x)">x</b>`})
		s.want("in", "color", "green")
		s.want("in", "font-size", "20px")
		s.want("in", "line-height", "40px")
		s.want("in", "border-left-width", "1px")
	})
	t.Run("only the flat tree has styles", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host><i id=unslotted>x</i><i id=slotted slot=a>y</i></div>`,
			[2]string{"host", `<slot name=a><u id=hidden>f</u></slot><slot name=b><u id=fallback>f</u></slot>`})
		s.wantUnstyled("unslotted")
		s.wantUnstyled("hidden")
		s.want("slotted", "font-style", "italic")
		s.want("fallback", "text-decoration-line", "underline")
	})
	t.Run("a nested slot passes styles on", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=outer><i id=light>x</i></div>`,
			[2]string{"outer", `<div id=inner style="color: red"><slot id=s1></slot></div>`},
			[2]string{"inner", `<p style="color: green"><slot id=s2></slot></p>`})
		s.want("s1", "color", "green")
		s.want("light", "color", "green")
	})
	t.Run("em of font-size", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host style="font-size: 10px"><i id=light style="font-size: 2em">x</i></div>`,
			[2]string{"host", `<div style="font-size: 30px"><slot></slot></div>`})
		s.want("light", "font-size", "60px")
	})
	t.Run("text decorations propagate along the flat tree", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host><i id=light>x</i></div>`,
			[2]string{"host", `<div style="text-decoration: underline"><slot></slot></div>`})
		if got := len(s.styles[s.node("light")].AppliedTextDecorations); got != 1 {
			t.Errorf("the slotted element has %d text decorations, want the one of the shadow tree", got)
		}
	})
	t.Run("blockified by the layout parent", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host><i id=light>x</i></div>`,
			[2]string{"host", `<div style="display: flex"><slot></slot></div>`})
		s.want("light", "display", "block")
	})
	t.Run("a container of the shadow tree", func(t *testing.T) {
		s := styleShadowPage(t, `<style>@container (min-width: 100px) { i { color: green } }</style><div id=host><i id=light>x</i></div>`,
			[2]string{"host", `<div style="container-type: inline-size; width: 200px"><slot></slot></div>`})
		s.want("light", "color", "green")
	})
	// NameMatches (core/css/container_query_evaluator.cc:45-63 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) compares no tree scopes.
	t.Run("a named container of the shadow tree", func(t *testing.T) {
		s := styleShadowPage(t, `<style>@container c (min-width: 100px) { i { color: green } }</style><div id=host><i id=light>x</i></div>`,
			[2]string{"host", `<div style="container-type: inline-size; container-name: c; width: 200px"><slot></slot></div>`})
		s.want("light", "color", "green")
	})
}

// A slot has display: contents (third_party/blink/renderer/core/html/
// resources/html.css:1928-1930 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// in a document tree too.
func TestSlotDisplaysContents(t *testing.T) {
	s := styleShadowPage(t, `<slot id=outside>x</slot><slot id=shown style="display: block">x</slot><div id=host></div>`,
		[2]string{"host", `<slot id=inside></slot>`})
	s.want("outside", "display", "contents")
	s.want("inside", "display", "contents")
	s.want("shown", "display", "block")
}

// The document's rules style the elements of the document's tree scope,
// slotted ones included, and none in a shadow tree (MatchElementScopeRules,
// third_party/blink/renderer/core/css/resolver/style_resolver.cc:890-913 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDocumentRulesStopAtTheShadowBoundary(t *testing.T) {
	s := styleShadowPage(t, `<style>
		p { color: red; font-size: 40px }
		i { color: green }
		p::before { content: "b" }
		</style><div id=host><i id=light>x</i></div><p id=out>x</p>`,
		[2]string{"host", `<p id=in style="margin-left: 3px"><slot></slot></p>`})
	s.want("out", "font-size", "40px")
	if got := s.styles[s.node("in")].GetFontSize(); got != 16 {
		t.Errorf("#in: font size is %v, want the initial 16", got)
	}
	s.want("in", "margin-left", "3px")
	s.want("light", "color", "green")
	sheets := ActiveDocumentStylesheets(s.doc, 800, 600)
	if !HasPseudoElementRules(s.node("out"), "before", sheets, 800, 600) {
		t.Error("the document's ::before rule does not match its own paragraph")
	}
	if HasPseudoElementRules(s.node("in"), "before", sheets, 800, 600) {
		t.Error("the document's ::before rule matches a paragraph in a shadow tree")
	}
}

// The walks over every element of a document go into shadow trees.
func TestDocumentWalksEnterShadowTrees(t *testing.T) {
	s := styleShadowPage(t, `<div id=host></div>`, [2]string{"host", `<p style="transition: color 1s">x</p>`})
	if !DocumentMayAnimate(s.doc) {
		t.Error("a transition declared in a shadow tree's style attribute is not seen")
	}
}

// Each tree scope has its own style sheets, and their rules reach the
// elements of that scope (StyleResolver::MatchElementScopeRules and
// ScopedResolverFor, core/css/resolver/style_resolver.cc:659-672, :890-913 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestShadowTreeStyleSheets(t *testing.T) {
	t.Run("style their own tree", func(t *testing.T) {
		s := styleShadowPage(t, `<style>.x { color: red }</style><p id=out class=x></p><div id=a></div><div id=b></div>`,
			[2]string{"a", `<style>.x { color: green }</style><p id=in-a class=x></p>`},
			[2]string{"b", `<style>.x { color: blue }</style><p id=in-b class=x></p>`})
		s.want("out", "color", "red")
		s.want("in-a", "color", "green")
		s.want("in-b", "color", "blue")
	})
	t.Run("leave the host and slotted content alone", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host><i id=light></i></div>`,
			[2]string{"host", `<style>div, i { color: red } slot { font-size: 30px }</style><slot></slot>`})
		s.want("host", "color", "")
		s.want("light", "color", "")
		s.want("light", "font-size", "30px")
	})
	t.Run("a nested shadow tree is another scope", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=outer></div>`,
			[2]string{"outer", `<style>p { font-size: 30px }</style><div id=inner></div>`},
			[2]string{"inner", `<p id=in></p>`})
		s.want("in", "font-size", "")
	})
	// ParentElement stops at the host, which is featureless there
	// (core/css/selector_checker.cc:396-407, :1497-1504).
	t.Run("selectors stop at the host", func(t *testing.T) {
		s := styleShadowPage(t, `<section><div id=host></div></section>`,
			[2]string{"host", `<style>
				p { color: green }
				div > p, div p, section p, :not(b) > p, * > p, :not(section) p { color: red }
				@scope (section) { p { color: red } }
			</style><p id=in></p>`})
		s.want("in", "color", "green")
	})
	t.Run("layers have an order of their own", func(t *testing.T) {
		s := styleShadowPage(t, `<style>@layer a, b; @layer b { p { color: green } } @layer a { p { color: red } }</style><p id=out></p><div id=host></div>`,
			[2]string{"host", `<style>@layer b, a; @layer b { p { color: red } } @layer a { p { color: green } }</style><p id=in></p>`})
		s.want("out", "color", "green")
		s.want("in", "color", "green")
	})
	t.Run("media", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host></div>`,
			[2]string{"host", `<style>p { color: green }</style><style media="(max-width: 100px)">p { color: red }</style><p id=in></p>`})
		s.want("in", "color", "green")
	})
	t.Run("keyframes", func(t *testing.T) {
		s := styleShadowPage(t, `<style>@keyframes k { from, to { color: red } } @keyframes only-out { from, to { color: red } }</style><div id=host></div>`,
			[2]string{"host", `<style>
				@keyframes k { from, to { color: green } }
				p { color: green; animation: k 1s } b { color: green; animation: only-out 1s }
			</style><p id=in></p><b id=missing></b>`})
		s.want("in", "color", "green")
		s.want("missing", "color", "green")
	})
	t.Run("pseudo-elements", func(t *testing.T) {
		s := styleShadowPage(t, `<style>p::before { content: "out" }</style><div id=host></div>`,
			[2]string{"host", `<style>p::before { content: "in" }</style><p id=in></p>`})
		in, sheets := s.node("in"), ActiveDocumentStylesheets(s.doc, 800, 600)
		if !HasPseudoElementRules(in, "before", sheets, 800, 600) {
			t.Error("the shadow tree's ::before rule is not found")
		}
		if got := pseudoContent(in, "before", sheets, 800, s.styles[in]); got != `"in"` {
			t.Errorf("::before content is %s, want \"in\"", got)
		}
	})
	// ScopedStyleResolver::AddFontFaceRules takes the document's only
	// (core/css/resolver/scoped_style_resolver.cc:83-88).
	t.Run("font faces are the document's", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host></div>`,
			[2]string{"host", `<style>@font-face { font-family: f; src: url(x) }</style>`})
		if faces := DocumentFontFaces(s.doc, 800, 600); len(faces) != 0 {
			t.Errorf("the document has %d font faces, want none", len(faces))
		}
	})
	t.Run("may animate", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host></div>`, [2]string{"host", `<style>p { transition: color 1s }</style>`})
		if !DocumentMayAnimate(s.doc) {
			t.Error("DocumentMayAnimate = false with a transition in a shadow tree's sheet")
		}
	})
}

// The rules of a shadow tree see its host as featureless: :host and its like
// match it, and so do the logical pseudo-classes that hold one
// (SelectorChecker::CheckOne, MatchShadowHost and CheckPseudoHost,
// core/css/selector_checker.cc:1472-1504, :581-852, :3576-3648 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFeaturelessHost(t *testing.T) {
	for _, tc := range []struct {
		selector string
		matches  bool
	}{
		{":host", true},
		{":host(div)", true},
		{":host(.a)", true},
		{":host(.a#host)", true},
		{":host(.b)", false},
		{":host-context(section)", true},
		{":host-context(.a)", true},
		{":host-context(article)", false},
		{":is(:host)", true},
		{":is(:host, .b)", true},
		{":is(.a)", false},
		{":where(:host(.a))", true},
		{":not(:host(.b))", true},
		{":not(:host)", false},
		{":not(:not(:host))", true},
		{":not(:not(:host).a)", false},
		{":not(.b)", false},
		{":host:not(.b)", false},
		{":host.a", false},
		{"*:host", false},
		{"div:host", false},
		{"*", false},
		{"div", false},
		{".a", false},
		{"section :host", false},
		{":not(section > :host)", false},
		{":host:has(.in)", true},
		{":host:has(.light)", false},
		{":host:has(> .in)", true},
		{":scope", false},
	} {
		s := styleShadowPage(t, `<section><div id=host class=a><i class=light></i></div></section>`,
			[2]string{"host", `<style>` + tc.selector + ` { color: green }</style><p id=in class=in></p>`})
		want := ""
		if tc.matches {
			want = "green"
		}
		if got, _ := s.styles[s.node("host")].Get("color"); got != want {
			t.Errorf("%s: the host's color is %q, want %q", tc.selector, got, want)
		}
	}
}

// A selector can go through the host to the shadow tree, and only through
// it; outside a shadow tree's sheet :host matches nothing.
func TestHostAsAncestor(t *testing.T) {
	s := styleShadowPage(t, `<style>:host { color: red } :host(#host) p { color: red }</style><div id=host></div>`,
		[2]string{"host", `<style>
			:host > p { color: green } :host(.no) p, .x :host p, #host p { color: red }
			:host { .nested { color: green } }
			@scope { b { color: green } }
			@scope (:host) { :scope > u { color: green } }
			:not(:host) { font-size: 20px }
		</style><p id=in></p><i id=nested class=nested></i><b id=implicit></b><u id=scoped></u>`})
	s.want("host", "color", "")
	s.want("host", "font-size", "")
	s.want("in", "color", "green")
	s.want("in", "font-size", "20px")
	s.want("nested", "color", "green")
	s.want("implicit", "color", "green")
	s.want("scoped", "color", "green")
}

// :host(x) and :host-context(x) add x's specificity to a pseudo-class's
// (CSSSelector::SpecificityForOneSelector, core/css/css_selector.cc:204-215 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestHostSpecificity(t *testing.T) {
	for selector, want := range map[string]int{
		":host": 10, ":host(div)": 11, ":host(.a#b)": 120, ":host-context(.a)": 20,
	} {
		if got := parseSelector(selector).Specificity; got != want {
			t.Errorf("%s: specificity %d, want %d", selector, got, want)
		}
	}
}

// The rules that style a host come from two tree scopes, and the outer one
// wins, except for important declarations. A scope's layers are ordered
// among themselves only (CascadePriority, core/css/resolver/
// cascade_priority.h:33-51, :137-158 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTreeOrderInTheCascade(t *testing.T) {
	for _, tc := range []struct {
		name, document, inline, shadow, want string
	}{
		{"the document wins", `#host { color: green }`, ``, `:host(#host) { color: red }`, "green"},
		{"a document's layer wins", `@layer a { #host { color: green } }`, ``, `:host { color: red }`, "green"},
		{"important: the shadow tree wins", `#host { color: red !important }`, ``, `:host { color: green !important }`, "green"},
		{"important beats normal", `#host { color: red }`, ``, `:host { color: green !important }`, "green"},
		{"inline beats the shadow tree", ``, `color: green`, `:host { color: red }`, "green"},
		{"important: the shadow tree beats inline", ``, `color: red !important`, `:host { color: green !important }`, "green"},
		{"important beats inline normal", ``, `color: red`, `:host { color: green !important }`, "green"},
		{"a layer name of both scopes", `@layer a, b; @layer b { #host { width: 1px } }`, ``,
			`@layer b, a; @layer a { :host { color: green } } @layer b { :host { color: red } }`, "green"},
		{"important layers of the shadow tree", `@layer b, a;`, ``,
			`@layer { :host { color: green !important } } :host { color: red !important }`, "green"},
		{"revert-layer goes to the shadow tree", `#host { color: red; color: revert-layer }`, ``, `:host { color: green }`, "green"},
		{"revert-layer goes through its layers", `#host { color: revert-layer }`, ``,
			`@layer a { :host { color: green } } @layer b { :host { color: revert-layer } }`, "green"},
		{"inline revert-layer", ``, `color: revert-layer`, `:host { color: green }`, "green"},
	} {
		s := styleShadowPage(t, `<style>`+tc.document+`</style><div id=host style="`+tc.inline+`"></div>`,
			[2]string{"host", `<style>` + tc.shadow + `</style>`})
		if got, _ := s.styles[s.node("host")].Get("color"); got != tc.want {
			t.Errorf("%s: color is %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestHostPseudoElement(t *testing.T) {
	s := styleShadowPage(t, `<style>#host::before { color: green }</style><div id=host></div>`,
		[2]string{"host", `<style>:host { &::before { content: "x"; color: red } }</style>`})
	host, sheets := s.node("host"), ActiveDocumentStylesheets(s.doc, 800, 600)
	if !HasPseudoElementRules(host, "before", sheets, 800, 600) {
		t.Error("the :host::before rule is not found")
	}
	style := ComputePseudoElementStyle(host, "before", sheets, 800, 600, s.styles[host])
	if content, _ := style.Get("content"); content != `"x"` {
		t.Errorf("::before content is %s", content)
	}
	if color, _ := style.Get("color"); color != "green" {
		t.Errorf("::before color is %q, want the document's green", color)
	}
}
