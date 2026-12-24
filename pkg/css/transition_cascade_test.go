package css

import (
	"slices"
	"testing"
	"time"

	"louis14/pkg/html"
)

// LOU-449: the values an element and its descendants compute to while a
// transition or an animation runs, which Blink applies inside the cascade
// (StyleResolver::ApplyAnimatedStyle, core/css/resolver/style_resolver.cc:
// 2565-2668 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and
// StyleCascade::Apply, style_cascade.cc:297-334 @ the same and :294-331 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The values were recorded from
// louis14, not measured in Chrome.

// newChildDocument returns the fixture of sheet over an element #t with a child
// #c, whose fonts are rootUnitsFontSelector's, after its first style recalc.
func newChildDocument(t *testing.T, sheet string) *transitionFixture {
	t.Helper()
	doc, err := html.Parse("<style>" + sheet + `</style><div id="t"><p id="c"></p></div>`)
	if err != nil {
		t.Fatal(err)
	}
	f := transitionFixtureOf(t, doc, rootUnitsFontSelector{})
	f.recalc()
	return f
}

// Every transition lasts 1s, linear unless it says otherwise. #t gets the class
// "on"; the lengths are those of that frame and of the one 500ms later.
func TestTransitionInCascade(t *testing.T) {
	type want struct {
		id, property string
		start, half  float64
	}
	const fontCSS = `#t { font-family: rootface; font-size: 10px; transition: font-size 1s linear; } #t.on { font-size: 20px; } `
	for _, tc := range []struct {
		name, sheet string
		want        []want
	}{
		{"outline-width in em", fontCSS + `#t { outline: 1em solid; }`,
			[]want{{"t", "outline-width", 10, 15}}},
		// 4.5px and 6.75px, whole pixels.
		{"outline-offset in ex", fontCSS + `#t { outline-offset: 1ex; }`,
			[]want{{"t", "outline-offset", 4, 6}}},
		{"tab-size in em", fontCSS + `#t { tab-size: 2em; }`,
			[]want{{"t", "tab-size", 20, 30}, {"c", "tab-size", 20, 30}}},
		{"text-indent in ch", fontCSS + `#t { text-indent: 1ch; }`,
			[]want{{"t", "text-indent", 6.5, 9.75}, {"c", "text-indent", 6.5, 9.75}}},
		// The declared value of border-top-width does not change, its
		// computed value does: that side shows its own transition.
		{"border-width with a transition of one side",
			`#t { font-size: 10px; border: 1em solid; transition: font-size 1s linear, border-top-width 1s steps(1, start); }
			#t.on { font-size: 20px; }`,
			[]want{{"t", "border-top-width", 20, 20}, {"t", "border-left-width", 10, 15}}},
		{"inherited lengths",
			`#t { text-indent: 10px; tab-size: 10px; transition: text-indent 1s linear, tab-size 1s linear; }
			#t.on { text-indent: 20px; tab-size: 20px; }`,
			[]want{{"c", "text-indent", 10, 15}, {"c", "tab-size", 10, 15}}},
		{"against !important",
			`#t { margin-left: 10px; transition: margin-left 1s linear; } #t.on { margin-left: 20px !important; }`,
			[]want{{"t", "margin-left", 10, 15}}},
		{"physical property against a logical !important declaration",
			`#t { margin-inline-start: 10px; transition: margin-left 1s linear; } #t.on { margin-inline-start: 20px !important; }`,
			[]want{{"t", "margin-left", 10, 15}}},
		{"explicit inheritance",
			`#t { margin-left: 10px; transition: margin-left 1s linear; } #t.on { margin-left: 20px; } #c { margin-left: inherit; }`,
			[]want{{"t", "margin-left", 10, 15}, {"c", "margin-left", 10, 15}}},
		// #c has no before-change style.
		{"element shown for the first time",
			`#t { display: none; } #t.on { display: block; } #c { width: 10px; transition: width 1s linear; } .on #c { width: 20px; }`,
			[]want{{"c", "width", 20, 20}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newChildDocument(t, tc.sheet)
			start := f.recalcWithClass("on")
			f.nextFrame(500 * time.Millisecond)
			half := f.recalc()
			for _, w := range tc.want {
				wantLength(t, "start #"+w.id, styleByID(t, start, w.id), w.property, w.start)
				wantLength(t, "half way #"+w.id, styleByID(t, half, w.id), w.property, w.half)
			}
		})
	}
}

// A value from a matching @container rule stays when the container's font
// transitions, and is of the font the container then has.
func TestTransitionInCascade_ContainerRuleValue(t *testing.T) {
	f := newChildDocument(t, `
#t { container-type: inline-size; width: 100px; font-size: 10px; transition: font-size 1s linear, width 1s linear; }
#t.on { font-size: 20px; width: 300px; }
#c { text-indent: 1em; height: 1px; }
@container (min-width: 150px) { #c { text-indent: 3em; height: 3px; } }`)
	f.restyle("on")
	f.nextFrame(500 * time.Millisecond)
	child := styleByID(t, f.recalc(), "c")
	wantLength(t, "half way", child, "text-indent", 45)
	wantLength(t, "half way", child, "height", 3)
}

// An animation named by an @container rule starts when the container, whose
// width a custom property's transition changes, reaches the rule's width, not
// when its after-change style does. There is one recalc every 100ms, and the
// animation is pending in the one that starts it.
func TestTransitionInCascade_ContainerRuleAnimation(t *testing.T) {
	f := newChildDocument(t, `
#t { --w: 100px; container-type: inline-size; width: var(--w); transition: --w 1s linear; }
#t.on { --w: 300px; }
@keyframes k { from { text-indent: 0px; } to { text-indent: 100px; } }
@container (min-width: 150px) { #c { animation: k 1s linear; } }`)
	f.restyle("on")
	for i, want := range []float64{0, 0, 0, 10, 20} {
		f.nextFrame(100 * time.Millisecond)
		child := styleByID(t, f.recalc(), "c")
		if got, _ := child.GetTextIndent(); !closeTo(got, want) {
			t.Errorf("%dms: text-indent = %v, want %v", 100*(i+1), got, want)
		}
	}
}

// currentcolor stays a keyword: the border takes the colour the element has.
func TestTransitionInCascade_CurrentColor(t *testing.T) {
	f := newChildDocument(t, `
#t { color: rgb(0, 0, 0); border-top: 1px solid currentcolor; transition: color 1s linear; }
#t.on { color: rgb(200, 0, 0); }`)
	f.restyle("on")
	f.nextFrame(500 * time.Millisecond)
	style := f.recalc()[f.target]
	wantProperty(t, style, "color", "rgb(100, 0, 0)")
	wantProperty(t, style, "border-top-color", "currentcolor")
}

// A second style recalc in a frame gives the same values and leaves the same
// transitions running.
func TestTransitionInCascade_SecondRecalcInAFrame(t *testing.T) {
	f := newChildDocument(t, `
#t { font-size: 10px; text-indent: 1em; color: rgb(0, 0, 0); transition: font-size 1s linear, color 1s linear; }
#t.on { font-size: 20px; color: rgb(200, 0, 0); }
#c { margin-left: 1px; transition: margin-left 1s linear; }
.on #c { margin-left: 101px; }`)
	child := f.doc.Root.ElementByID("c")
	f.restyle("on")
	started := f.doc.GetAnimations()
	if len(started) != 3 {
		t.Fatalf("%d transitions started, want 3", len(started))
	}
	f.nextFrame(500 * time.Millisecond)
	for _, stage := range []string{"first recalc", "second recalc"} {
		styles := f.recalc()
		wantLength(t, stage, styles[f.target], "font-size", 15)
		wantLength(t, stage, styles[f.target], "text-indent", 15)
		wantProperty(t, styles[f.target], "color", "rgb(100, 0, 0)")
		wantLength(t, stage, styles[child], "text-indent", 15)
		wantLength(t, stage, styles[child], "margin-left", 51)
		if got := f.doc.GetAnimations(); !slices.Equal(got, started) {
			t.Errorf("%s: the running transitions are %v, want %v", stage, got, started)
		}
	}
}

// The parent's font is animated, not transitioned. The child's 2em of it is not
// the parent's own font-size, so the child's after-change style has the
// animated value, and a transition to it starts from the value the child had
// (CSSAnimations::EnsureAfterChangeStyleIfNecessary,
// core/animation/css/css_animations.cc:3259-3265 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTransitionInCascade_BelowAnimatedFont(t *testing.T) {
	f := newChildDocument(t, `
#t { animation: k 1s linear; }
@keyframes k { from { font-size: 10px; } to { font-size: 20px; } }
#c { font-size: 2em; transition: font-size 1s linear; }`)
	wantFontSize(t, "start", styleByID(t, f.recalc(), "c"), 20)
	f.nextFrame(500 * time.Millisecond)
	wantFontSize(t, "half way", styleByID(t, f.recalc(), "c"), 20)
	if running(f.doc.Root.ElementByID("c"), "font-size") == nil {
		t.Error("no font-size transition on the child")
	}
}

// In a document with no <html> the first element is :root, a <style> element
// too. Its em font-size is applied once, and its siblings inherit from it and
// take rem from it. No Blink analog: Blink always has a documentElement.
func TestTransitionInCascade_FragmentRootFont(t *testing.T) {
	const sheet = `:root { tab-size: 3px; } #t { font-size: 2em; } #s { width: 1rem; height: 1em; }`
	div := func(id string) *html.Node { return newElement("div", map[string]string{"id": id}) }
	for _, tc := range []struct {
		name     string
		children []*html.Node
		sibling  float64 // the font-size of #s
	}{
		{"#t first", []*html.Node{div("t"), div("s")}, 32},
		{"style element first", []*html.Node{newElement("style", nil), div("t"), div("s")}, 16},
	} {
		styles := transitionFixtureOf(t, fragmentDocument(sheet, tc.children...), nil).recalc()
		wantFontSize(t, tc.name, styleByID(t, styles, "t"), 32)
		sibling := styleByID(t, styles, "s")
		wantLength(t, tc.name, sibling, "width", tc.sibling)
		wantLength(t, tc.name, sibling, "height", tc.sibling)
		wantLength(t, tc.name, sibling, "tab-size", 3)
	}
}
