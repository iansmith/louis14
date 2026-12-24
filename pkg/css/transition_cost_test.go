package css

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"louis14/pkg/html"
)

// transitionCostCases are the style sheets of documents whose root element #t
// gets the class "on". A transition that this starts lasts 100s. animated is
// how many elements have a running transition then.
var transitionCostCases = []struct {
	name, sheet string
	animated    int
}{
	{"nothing declared", `#t { font-size: 10px; } #t.on { font-size: 20px; }`, 0},
	{"all on every element, idle", `* { transition: all 1s; } #t { font-size: 10px; }`, 0},
	{"font-size on the root", `#t { font-size: 10px; transition: font-size 100s linear; } #t.on { font-size: 20px; }`, 1},
	{"color on the root", `#t { color: rgb(0, 0, 0); transition: color 100s linear; } #t.on { color: rgb(200, 0, 0); }`, 1},
	{"five inherited properties on the root",
		`#t { color: rgb(0, 0, 0); font-size: 10px; text-indent: 1px; letter-spacing: 1px; word-spacing: 1px; transition: all 100s linear; }
		#t.on { color: rgb(200, 0, 0); font-size: 20px; text-indent: 9px; letter-spacing: 9px; word-spacing: 9px; }`, 1},
	{"custom property on the root", `#t { --x: 10px; transition: --x 100s linear; } #t.on { --x: 20px; }`, 1},
}

// transitionCostGroup is nine elements, four deep.
const transitionCostGroup = "<div><p><b></b><i></i></p><p><b></b><i></i><u><s></s></u></p></div>"

// transitionCostFixture is the fixture of sheet over n times group in the body,
// half way through the transitions that #t's class "on" starts.
func transitionCostFixture(t testing.TB, sheet, group string, n int) *transitionFixture {
	t.Helper()
	f := newSheetFixture(t, sheet, `<html id="t"><body>`+strings.Repeat(group, n)+"</body></html>")
	f.restyle("on")
	f.nextFrame(50 * time.Second)
	return f
}

// A running transition does not have the elements below it resolved again: a
// style recalc matches the rules of each element once, as Blink's does
// (StyleResolver::ResolveStyle applies the transitions of an element to the
// declarations it collected, core/css/resolver/style_resolver.cc:1367-1406 and
// :2565-2668 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTransitionCost_ElementsStyledOnce(t *testing.T) {
	for _, tc := range transitionCostCases {
		t.Run(tc.name, func(t *testing.T) {
			f := transitionCostFixture(t, tc.sheet, transitionCostGroup, 3)
			styles := f.recalc()
			elements := 0
			for node := range styles {
				if node.Type == html.ElementNode && node.TagName != "document" {
					elements++
				}
			}
			stats := styles[f.target].resolver.stats
			if stats.elementsStyled != elements {
				t.Errorf("%d elements styled, want %d", stats.elementsStyled, elements)
			}
			if stats.stylesAnimated != tc.animated {
				t.Errorf("%d styles animated, want %d", stats.stylesAnimated, tc.animated)
			}
		})
	}
}

// inheritingTransitionsCSS gives every element a transition for the color it
// inherits from the transitioning root: each needs an after-change style of
// its own (CSSAnimations::EnsureAfterChangeStyleIfNecessary,
// core/animation/css/css_animations.cc:3235-3290 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
const inheritingTransitionsCSS = `* { transition: all 100s linear; } #t { color: rgb(0, 0, 0); } #t.on { color: rgb(200, 0, 0); }`

// An ancestor's after-change style is resolved once in a recalc, however many
// elements below it need it. In Blink it is once for each of them. The
// elements that need one are the displayed ones.
func TestTransitionCost_AncestorsEnsuredOnce(t *testing.T) {
	for _, group := range []string{transitionCostGroup, strings.Repeat("<div>", 20) + strings.Repeat("</div>", 20)} {
		f := transitionCostFixture(t, inheritingTransitionsCSS, group, 3)
		styles := f.recalc()
		parents := map[*html.Node]bool{}
		for node := range styles {
			if parent := inheritanceParent(node); parent != nil && node.HasDisplayedStyle {
				parents[parent] = true
			}
		}
		if got := styles[f.target].resolver.stats.ancestorsEnsured; got != len(parents) {
			t.Errorf("%d elements: %d ancestors resolved, want %d", len(styles), got, len(parents))
		}
	}
}

// benchmarkTransitionRecalc measures the style recalc of about 1,800 elements,
// copies of group, while the transitions of sheet run.
func benchmarkTransitionRecalc(b *testing.B, sheet, group string) {
	f := transitionCostFixture(b, sheet, group, 1800/strings.Count(group, "</"))
	for b.Loop() {
		f.recalc()
	}
}

func BenchmarkTransitionRecalc(b *testing.B) {
	for _, tc := range transitionCostCases {
		b.Run(tc.name, func(b *testing.B) {
			benchmarkTransitionRecalc(b, tc.sheet, transitionCostGroup)
		})
	}
}

// The worst case of the after-change style: every element has a transition for
// the color it inherits, in groups that are depth elements deep.
func BenchmarkTransitionRecalc_InheritingTransitions(b *testing.B) {
	for _, depth := range []int{4, 20, 100} {
		b.Run(fmt.Sprintf("depth %d", depth), func(b *testing.B) {
			benchmarkTransitionRecalc(b, inheritingTransitionsCSS, strings.Repeat("<div>", depth)+strings.Repeat("</div>", depth))
		})
	}
}
