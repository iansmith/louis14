package css

import (
	"slices"
	"strings"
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
		s.want("in", "font-size", "16px") // the initial size, computed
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
	s.want("host", "font-size", "16px") // the initial size, computed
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

// ::slotted() styles the nodes assigned to a slot of the sheet's shadow
// tree, directly or through the slots of inner trees (MatchSlottedRules,
// core/css/resolver/style_resolver.cc:773-799; kShadowSlot,
// core/css/selector_checker.cc:1246-1259 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestSlottedSelector(t *testing.T) {
	const page = `<div id=host class=h><p id=a class=x><b id=deep class=x></b></p><p id=b slot=s></p><p id=none slot=missing></p></div>`
	const shadow = `<section><slot id=default></slot></section><slot id=named name=s class=n></slot><p id=own></p>`
	for _, tc := range []struct {
		selector string
		matches  string
	}{
		{`::slotted(*)`, "a b"},
		{`::slotted(p)`, "a b"},
		{`::slotted(.x)`, "a"},
		{`::slotted( .x )`, "a"},
		{`::slotted(p.x#a)`, "a"},
		{`::slotted(:not(.x))`, "b"},
		{`.n::slotted(p)`, "b"},
		{`slot.n::slotted(p)`, "b"},
		{`section ::slotted(p)`, "a"},
		{`section > ::slotted(p)`, "a"},
		{`section + ::slotted(p)`, "b"},
		{`:host ::slotted(p)`, "a b"},
		{"section >\n::slotted(p)", "a"},
		{"section\n::slotted(p)", "a"},
		{`::Slotted(p.x)`, "a"},
		{`::\73 lotted(p.x)`, "a"},
		{`::slotted(undeclared|p), #own`, ""},
		{`slot::before::slotted(p), #own`, ""},
		{`slot:before::slotted(p), #own`, ""},
		{`:host(.h) > slot::slotted(p)`, "b"},
		{`:host([dir]) ::slotted(p)`, ""},
		{`::slotted(slot)`, ""},
		{`::slotted(:host *)`, ""},
		{`::slotted(section p)`, ""},
		{`::slotted(p, b)`, ""},
		{`::slotted()`, ""},
		{`::slotted(p) b`, ""},
		{`::slotted(p).x`, ""},
		{`::slotted(p):hover`, ""},
		{`:is(::slotted(p))`, ""},
	} {
		s := styleShadowPage(t, page, [2]string{"host", `<style>` + tc.selector + ` { color: green }</style>` + shadow})
		var matched []string
		for _, id := range []string{"host", "a", "deep", "b", "none", "default", "named", "own"} {
			// "none" is in no slot, so it is not styled at all, and "deep"
			// may inherit from "a".
			style := s.styles[s.node(id)]
			if style == nil || id == "deep" && slices.Contains(matched, "a") {
				continue
			}
			if color, _ := style.Get("color"); color == "green" {
				matched = append(matched, id)
			}
		}
		if got := strings.Join(matched, " "); got != tc.matches {
			t.Errorf("%s matches %q, want %q", tc.selector, got, tc.matches)
		}
	}
	t.Run("in a document sheet matches nothing", func(t *testing.T) {
		s := styleShadowPage(t, `<style>::slotted(p) { color: red } ::slotted(p)::before { content: "x" }</style>`+page, [2]string{"host", shadow})
		s.want("a", "color", "")
		if HasPseudoElementRules(s.node("a"), "before", ActiveDocumentStylesheets(s.doc, 800, 600), 800, 600) {
			t.Error("a ::slotted()::before rule of the document matches")
		}
	})
	t.Run("specificity", func(t *testing.T) {
		s := styleShadowPage(t, page, [2]string{"host", `<style>::slotted(.x) { color: green } ::slotted(p) { color: red }</style>` + shadow})
		s.want("a", "color", "green")
	})
	t.Run("tree order", func(t *testing.T) {
		s := styleShadowPage(t, `<style>#a { color: green; width: 1px !important }</style>`+page, [2]string{"host", `<style>
			::slotted(#a) { color: red; width: 2px !important }
			::slotted(#b) { height: 1px }</style>` + shadow})
		s.want("a", "color", "green")
		s.want("a", "width", "2px")
		s.want("b", "height", "1px")
	})
	// The inner tree's rules come first, so the outer tree's win.
	t.Run("slot in a slot", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host><p id=a></p></div>`,
			[2]string{"host", `<style>::slotted(p) { color: green }</style><div id=inner><slot></slot></div>`},
			[2]string{"inner", `<style>::slotted(p) { color: red; width: 1px } ::slotted(slot) { height: 1px }</style><slot></slot>`})
		s.want("a", "color", "green")
		s.want("a", "width", "1px")
		s.want("a", "height", "")
	})
	t.Run("pseudo-element", func(t *testing.T) {
		s := styleShadowPage(t, page, [2]string{"host", `<style>section > ::slotted(.x)::before { content: "x" }</style>` + shadow})
		sheets := ActiveDocumentStylesheets(s.doc, 800, 600)
		if got := pseudoContent(s.node("a"), "before", sheets, 800, s.styles[s.node("a")]); got != `"x"` {
			t.Errorf("::before content is %s", got)
		}
		if HasPseudoElementRules(s.node("b"), "before", sheets, 800, 600) || HasPseudoElementRules(s.node("deep"), "before", sheets, 800, 600) {
			t.Error("::slotted(.x)::before matches another element")
		}
	})
	t.Run("a host is slotted too", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host><p id=a></p></div>`,
			[2]string{"host", `<style>::slotted(p) { color: green }</style><slot></slot>`},
			[2]string{"a", `<style>:host { color: red }</style>`})
		s.want("a", "color", "green")
	})
}

// ::part() rules style the parts of the shadow trees whose hosts their scope
// has, and those the hosts in between export (MatchOuterScopeRules and
// MatchHostPartRules, core/css/resolver/style_resolver.cc:857-877, :916-1028;
// kShadowPart, core/css/selector_checker.cc:1261-1289 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestPartSelector(t *testing.T) {
	for _, tc := range []struct{ selector, exportparts, want string }{
		{`#outer::part(a)`, ``, "a ab"},
		{`::part(a)`, ``, "a ab"},
		{`div::part(a)`, ``, "a ab"},
		{`section > ::part(a)`, ``, "a ab"},
		{`::part(a b)`, ``, "ab"},
		{`::part( b  a )`, ``, "ab"},
		{`::Part(a)`, ``, "a ab"},
		{`::part(A)`, ``, ""},
		{`::part(c)`, ``, ""},
		{`#other::part(a)`, ``, ""},
		{`::part(a):not(b)`, ``, ""},
		{`i, ::part(a):not(.b)`, ``, ""},
		{`::part(a):not(:first-child)`, ``, ""},
		{`::part(a):not(:hover)`, ``, "a ab"},
		{`::part(a):not(:hover, :is(:focus))`, ``, "a ab"},
		{`::part(a):is(:first-child, :not(:hover))`, ``, "a ab"},
		{`::part(a):is(:first-child)`, ``, ""},
		{`::part(a):not(:is(:first-child))`, ``, "a ab"},
		{`::part(a):is(:not(:hover) *)`, ``, ""},
		{`::part(a):is(b)`, ``, ""},
		{`::part(a):first-child`, ``, ""},
		{`::part(a).x`, ``, ""},
		{`::part(a) i`, ``, ""},
		{`::part(a):not(x|b)`, ``, ""},
		{`div:not(::part(a))`, ``, ""},
		{`:host(::part(a))`, ``, ""},
		{`::part(a):not(::part(b))`, ``, ""},
		{`i, ::part(a.b)`, ``, ""},
		{`i, ::part(a:b)`, ``, ""},
		{`i, ::part(a):FIRST-CHILD`, ``, ""},
		{`i, ::part(a):-webkit-any(p)`, ``, ""},
		{`::part(\61 b)`, ``, ""},
		{`::part(\61  b)`, ``, "ab"},
		{`::part()`, ``, ""},
		{`::part(a, b)`, ``, ""},
		{`::part(a)::part(b)`, ``, ""},
		{`:is(::part(a))`, ``, ""},
		{`::part(deep)`, ``, ""},
		{`::part(deep)`, `deep`, "deep"},
		{`::part(deep)`, `deep:x`, ""},
		{`::part(x)`, `deep:x`, "deep"},
		{`::part(x y)`, `deep:x, deep:y`, "deep"},
		{`#inner::part(deep)`, `deep`, ""},
	} {
		s := styleShadowPage(t, `<style>`+tc.selector+` { color: green }</style><section><div id=outer></div></section><i id=light part=a></i>`,
			[2]string{"outer", `<p id=a part=a></p><p id=ab part="a b"></p><div id=inner exportparts="` + tc.exportparts + `"></div>`},
			[2]string{"inner", `<p id=deep part=deep></p>`})
		var matched []string
		for _, id := range []string{"outer", "light", "a", "ab", "inner", "deep"} {
			if color, _ := s.styles[s.node(id)].Get("color"); color == "green" {
				matched = append(matched, id)
			}
		}
		if got := strings.Join(matched, " "); got != tc.want {
			t.Errorf("%s with exportparts=%q matches %q, want %q", tc.selector, tc.exportparts, got, tc.want)
		}
	}
	t.Run("in its own tree", func(t *testing.T) {
		s := styleShadowPage(t, `<div id=host class=h></div>`, [2]string{"host", `<style>
			::part(a), #host::part(a) { color: red }
			:host::part(a) { width: 1px } :host(.h)::part(a) { height: 1px } :host(.x)::part(a) { color: red }
			:host { &::part(a) { top: 1px } }
		</style><p id=a part=a></p>`})
		s.want("a", "color", "")
		s.want("a", "width", "1px")
		s.want("a", "height", "1px")
		s.want("a", "top", "1px")
	})
	// The part's style attribute is in the inner tree scope.
	t.Run("cascade", func(t *testing.T) {
		s := styleShadowPage(t, `<style>#host::part(a) { color: green; width: 1px; height: 1px !important; top: 1px !important }</style><div id=host></div>`,
			[2]string{"host", `<style>#a { color: red; height: 2px !important }</style><p id=a part=a style="color: red; width: 2px !important; top: 2px"></p>`})
		s.want("a", "color", "green")
		s.want("a", "width", "2px")
		s.want("a", "height", "2px")
		s.want("a", "top", "1px")
	})
	// The style attribute is one of the layers below an outer scope's.
	t.Run("revert-layer", func(t *testing.T) {
		s := styleShadowPage(t, `<style>#host::part(a) { color: revert-layer; width: 1px !important }
			#host::part(b) { color: revert-layer !important }</style><div id=host></div>`,
			[2]string{"host", `<style>p { color: red }</style><p id=a part=a style="color: green"></p><p id=b part=b style="color: green"></p>`})
		s.want("a", "color", "green")
		s.want("b", "color", "green")
	})
	// So are the !important declarations of the element's own scope below
	// the attribute's (css-cascade/revert-layer-012), and only those.
	t.Run("important revert-layer in the style attribute", func(t *testing.T) {
		s := styleShadowPage(t, `<style>#host::part(b) { color: red !important }</style><div id=host></div>`,
			[2]string{"host", `<style>#a { color: green !important } #b { color: green }</style>
				<p id=a part=a style="color: revert-layer !important"></p><p id=b part=b style="color: revert-layer !important"></p>`})
		s.want("a", "color", "green")
		s.want("b", "color", "green")
	})
	t.Run("default namespace", func(t *testing.T) {
		s := styleShadowPage(t, `<style>@namespace "http://www.w3.org/1999/xhtml"; #host::part(a):not(:hover) { color: green }</style><div id=host></div>`,
			[2]string{"host", `<svg id=a part=a></svg>`})
		s.want("a", "color", "green")
	})
	t.Run("pseudo-element", func(t *testing.T) {
		s := styleShadowPage(t, `<style>#host::part(a)::before { content: "x" }</style><div id=host></div>`,
			[2]string{"host", `<p id=a part=a></p><p id=b part=b></p>`})
		sheets := ActiveDocumentStylesheets(s.doc, 800, 600)
		if got := pseudoContent(s.node("a"), "before", sheets, 800, s.styles[s.node("a")]); got != `"x"` {
			t.Errorf("::before content is %s", got)
		}
		if HasPseudoElementRules(s.node("b"), "before", sheets, 800, 600) || HasPseudoElementRules(s.node("host"), "before", sheets, 800, 600) {
			t.Error("::part(a)::before matches another element")
		}
	})
}

// An animation name is one of the tree scope of its declaration
// (StyleResolver::FindKeyframesRule, core/css/resolver/style_resolver.cc:
// 2687-2716 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAnimationNameTreeScope(t *testing.T) {
	const green, red = `@keyframes k { from, to { color: green } }`, `@keyframes k { from, to { color: red } }`
	for _, tc := range []struct{ name, document, shadow, want string }{
		{"a part's, from outside", green + `#host::part(a) { animation: k 1s }`, ``, "green"},
		{"a part's, defined in both", green + `#host::part(a) { animation: k 1s }`, red, "green"},
		{"the inner tree's own", red, green + `#a { animation: k 1s }`, "green"},
		{"defined outside only", red + `x {}`, `#a { animation: k 1s; color: blue }`, "blue"},
		{"longhand", green + `#host::part(a) { animation: x 1s; animation-name: k }`, red, "green"},
	} {
		s := styleShadowPage(t, `<style>`+tc.document+`</style><div id=host></div>`,
			[2]string{"host", `<style>` + tc.shadow + `</style><p id=a part=a></p>`})
		if got, _ := s.styles[s.node("a")].Get("color"); got != tc.want {
			t.Errorf("%s: color is %q, want %q", tc.name, got, tc.want)
		}
	}
	for _, tc := range []struct{ name, document, style, shadow string }{
		{":host", red, ``, green + `:host { animation: k 1s }`},
		{"the style attribute's", green, `animation: k 1s`, red + `:host { animation: k 1s }`},
		{"reverted to :host", red + `#host { animation-name: revert-layer }`, ``, green + `:host { animation: k 1s }`},
		{"reverted by all", red + `#host { all: revert-layer }`, ``, green + `:host { animation: k 1s }`},
		{"reverted in the style attribute to an important rule", green + `#host { animation: k 1s !important }`, `animation-name: revert-layer !important`, red + `:host { animation: k 1s }`},
		{"reverted in the style attribute", red, `animation: revert-layer`, green + `:host { animation: k 1s }`},
	} {
		s := styleShadowPage(t, `<style>`+tc.document+`</style><div id=host style="`+tc.style+`"></div>`, [2]string{"host", `<style>` + tc.shadow + `</style>`})
		if got, _ := s.styles[s.node("host")].Get("color"); got != "green" {
			t.Errorf("%s: color is %q, want green", tc.name, got)
		}
	}
}
