package css

import (
	"fmt"
	"strings"
	"testing"

	"louis14/pkg/html"
)

// animatedVarCase is one rule whose var() reads a custom property that the
// keyframes k animate, at the same value from start to end.
type animatedVarCase struct {
	name string
	// sheet holds rules before the others, parent the declarations of what
	// the target inherits from, decls the target's and frame the keyframe's.
	sheet, parent, decls, frame string
	// want is what each property of the target computes to.
	want map[string]string
}

// animatedVarTargets cascades tc onto a <div> and onto a ::before, each
// under a parent with tc.parent's declarations, and returns their styles by
// name, with the style of a child of the <div> under "child".
func animatedVarTargets(t *testing.T, tc animatedVarCase) map[string]*Style {
	t.Helper()
	css := fmt.Sprintf(`@keyframes k { from, to { %s } }
%s
.p, .b { %s }
.e, .b::before { animation: k 10s -5s linear; %s }
.b::before { content: "x" }`, tc.frame, tc.sheet, tc.parent, tc.decls)
	doc, err := html.Parse(`<style>` + css + `</style><div class="p"><div class="e" id="e"><div id="c"></div></div></div><div class="b" id="b"></div>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	styles := ApplyStylesToDocument(doc, 800, 600)
	originating := doc.Root.ElementByID("b")
	return map[string]*Style{
		"element": styleByID(t, styles, "e"),
		"child":   styleByID(t, styles, "c"),
		"::before": ComputePseudoElementStyle(originating, "before", ParseDocumentStylesheets(doc), 800, 600,
			styles[originating]),
	}
}

// initialValue is what an element no rule sets property on computes it to.
func initialValue(t *testing.T, property string) string {
	t.Helper()
	got, _ := styleByID(t, cascadeHTML(t, `<div id="d"></div>`, nil), "d").Get(property)
	return got
}

// checkAnimatedVar checks tc on an element and a pseudo-element: each
// property of tc.want, that no pending substitution or CSS-wide keyword is
// left in the computed style, that the white-space and text-wrap written
// beside their longhands agree with them, and that a child inherits the
// inherited ones.
func checkAnimatedVar(t *testing.T, tc animatedVarCase) {
	t.Helper()
	styles := animatedVarTargets(t, tc)
	for _, target := range []string{"element", "::before"} {
		s := styles[target]
		for property, want := range tc.want {
			if got, _ := s.Get(property); got != want {
				t.Errorf("%s: %s = %q, want %q", target, property, got, want)
			}
		}
		for property, value := range s.Properties {
			if strings.HasPrefix(property, "--") {
				continue
			}
			_, _, pending := parsePendingSubstitution(value)
			if _, wide := cssWideKeyword(value); wide || pending {
				t.Errorf("%s: %s is left as %q", target, property, value)
			}
		}
		for _, property := range []string{"white-space", "text-wrap"} {
			written, ok := s.Properties[property]
			if computed, _ := s.wrappingShorthandValue(property); ok && written != computed {
				t.Errorf("%s: %s written as %q, its longhands give %q", target, property, written, computed)
			}
		}
	}
	for property := range tc.want {
		if !inheritableProperties[property] {
			continue
		}
		want, _ := styles["element"].Get(property)
		if got, _ := styles["child"].Get(property); got != want {
			t.Errorf("child: %s = %q, want the parent's %q", property, got, want)
		}
	}
}

// A var() shorthand follows a custom property an animation changes: Blink
// keeps a CSSPendingSubstitutionValue on the longhands and resolves it once
// the custom properties' interpolations are in the cascade
// (StyleCascade::ApplyInterpolationMap and ResolvePendingSubstitution,
// core/css/resolver/style_cascade.cc:859-892 and :2067-2160 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestAnimatedCustomPropertyReachesVarShorthand(t *testing.T) {
	for _, tc := range []animatedVarCase{
		{
			name:  "white-space",
			decls: "--x: pre; white-space: var(--x)",
			frame: "--x: nowrap",
			want:  map[string]string{"white-space": "nowrap", "white-space-collapse": "collapse", "text-wrap-mode": "nowrap"},
		},
		{
			name:  "text-wrap",
			decls: "--x: nowrap; text-wrap: var(--x)",
			frame: "--x: balance",
			want:  map[string]string{"text-wrap": "balance", "text-wrap-mode": "wrap", "text-wrap-style": "balance"},
		},
		{
			name:  "margin",
			decls: "--x: 1px; margin: var(--x)",
			frame: "--x: 7px 9px",
			want:  map[string]string{"margin-top": "7px", "margin-left": "9px"},
		},
		{
			name:  "through a second custom property",
			decls: "--a: var(--x); --x: pre; white-space: var(--a)",
			frame: "--x: nowrap",
			want:  map[string]string{"white-space": "nowrap"},
		},
		{
			name:  "a longhand's var()",
			decls: "--x: collapse; white-space-collapse: var(--x)",
			frame: "--x: preserve",
			want:  map[string]string{"white-space-collapse": "preserve", "white-space": "pre-wrap"},
		},
		{
			name:  "no custom property animated",
			decls: "--x: pre; white-space: var(--x)",
			frame: "color: red",
			want:  map[string]string{"white-space": "pre"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) { checkAnimatedVar(t, tc) })
	}
}

// So does a var() that a pass before the animations replaced with a keyword:
// one in a custom property that yielded a CSS-wide keyword, and one that
// yielded a keyword computing to another.
func TestAnimatedCustomPropertyReachesReplacedVar(t *testing.T) {
	for _, tc := range []animatedVarCase{
		{
			name:  "a custom property that was initial",
			decls: "--b: var(--x, initial); margin-left: var(--b, 1px)",
			frame: "--x: 20px",
			want:  map[string]string{"margin-left": "20px"},
		},
		{
			name:   "a custom property that was inherited",
			parent: "--b: pre",
			decls:  "--b: var(--x, inherit); white-space: var(--b)",
			frame:  "--x: nowrap",
			want:   map[string]string{"white-space": "nowrap"},
		},
		{
			name:  "a legacy keyword",
			decls: "--m: tb; writing-mode: var(--m)",
			frame: "--m: lr",
			want:  map[string]string{"writing-mode": "horizontal-tb"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) { checkAnimatedVar(t, tc) })
	}
}

// What outranks the var() declaration still does once the var() is resolved
// from the animated value.
func TestAnimatedCustomPropertyVarShorthandIsOutranked(t *testing.T) {
	for _, tc := range []animatedVarCase{
		{
			name:  "by a later longhand",
			decls: "--x: pre; white-space: var(--x); text-wrap-mode: wrap",
			frame: "--x: nowrap",
			want:  map[string]string{"white-space": "normal", "white-space-collapse": "collapse", "text-wrap-mode": "wrap"},
		},
		{
			name:  "by an !important longhand",
			decls: "--x: 1px; margin-left: 3px !important; margin: var(--x)",
			frame: "--x: 7px",
			want:  map[string]string{"margin-left": "3px", "margin-top": "7px"},
		},
		{
			name:  "by the animation of a longhand",
			decls: "--x: 1px; margin: var(--x)",
			frame: "--x: 7px; margin-left: 2px",
			want:  map[string]string{"margin-left": "2px", "margin-top": "7px"},
		},
		{
			name:  "by the animation of a white-space longhand",
			decls: "--x: normal; white-space: var(--x)",
			frame: "--x: pre; text-wrap-mode: wrap",
			want:  map[string]string{"white-space": "pre-wrap", "white-space-collapse": "preserve", "text-wrap-mode": "wrap"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) { checkAnimatedVar(t, tc) })
	}

	t.Run("by a user-agent !important declaration", func(t *testing.T) {
		styles := cascadeHTML(t, `<style>@keyframes k { from, to { --x: scroll } }
iframe { --x: initial; overflow-x: var(--x, unset); animation: k 10s -5s linear }</style><iframe id="f"></iframe>`, nil)
		if got, _ := styleByID(t, styles, "f").Get("overflow-x"); got != "clip" {
			t.Errorf("overflow-x = %q, want the user agent's clip", got)
		}
	})
}

// The animated value can make the var() declaration invalid at
// computed-value time, or have it yield a CSS-wide keyword: here an empty
// --x leaves the keyword beside the var() alone.
func TestAnimatedCustomPropertyVarYieldsKeyword(t *testing.T) {
	for _, tc := range []animatedVarCase{
		{
			name:   "invalid, inherited property",
			parent: "white-space: pre-wrap",
			decls:  "--x: nowrap; white-space: var(--x)",
			frame:  "--x: bogus",
			want:   map[string]string{"white-space": "pre-wrap", "white-space-collapse": "preserve", "text-wrap-mode": "wrap"},
		},
		{
			name:   "invalid, property that is not inherited",
			parent: "margin: 4px",
			decls:  "--x: 1px; margin: var(--x)",
			frame:  "--x: ;",
			want:   map[string]string{"margin-top": initialValue(t, "margin-top")},
		},
		{
			name:   "invalid, a longhand's var()",
			parent: "white-space: pre-wrap",
			decls:  "--x: preserve-breaks; white-space-collapse: var(--x)",
			frame:  "--x: bogus",
			want:   map[string]string{"white-space-collapse": "preserve"},
		},
		{
			name:   "inherit",
			parent: "margin: 4px",
			decls:  "--x: 1px; margin: var(--x) inherit",
			frame:  "--x: ;",
			want:   map[string]string{"margin-top": "4px"},
		},
		{
			name:   "initial",
			parent: "white-space: pre",
			decls:  "--x: nowrap; white-space: var(--x) initial",
			frame:  "--x: ;",
			want:   map[string]string{"white-space": "normal"},
		},
		{
			name:   "unset",
			parent: "margin: 4px",
			decls:  "--x: 1px; margin: var(--x) unset",
			frame:  "--x: ;",
			want:   map[string]string{"margin-top": initialValue(t, "margin-top")},
		},
		{
			name:  "revert-layer",
			sheet: "@layer a { .e, .b::before { margin-left: 5px } }",
			decls: "--x: 1px; margin: var(--x) revert-layer",
			frame: "--x: ;",
			want:  map[string]string{"margin-left": "5px"},
		},
		{
			name:   "a keyword the cascade got gives way to the value",
			parent: "margin: 4px",
			decls:  "margin: var(--x, inherit)",
			frame:  "--x: 7px",
			want:   map[string]string{"margin-top": "7px"},
		},
		{
			name:   "the same for a longhand's var()",
			parent: "white-space: pre",
			decls:  "white-space-collapse: var(--x, inherit)",
			frame:  "--x: preserve-breaks",
			want:   map[string]string{"white-space-collapse": "preserve-breaks"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) { checkAnimatedVar(t, tc) })
	}
}

// The result does not depend on the order the properties are walked in.
func TestAnimatedCustomPropertyVarOrderIndependent(t *testing.T) {
	tc := animatedVarCase{
		parent: "white-space: pre; padding: 6px",
		decls:  "--x: nowrap; --y: 1px; white-space-collapse: var(--x); margin: var(--y); padding: var(--y) inherit",
		frame:  "--x: preserve; --y: ;",
		want:   map[string]string{"white-space-collapse": "preserve", "margin-top": initialValue(t, "margin-top"), "padding-top": "6px"},
	}
	for range 20 {
		checkAnimatedVar(t, tc)
		if t.Failed() {
			return
		}
	}
}
