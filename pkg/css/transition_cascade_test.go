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
// feb46ee808abee961e9321277b70b55697d3f8ad). No value was measured in Chrome:
// each was recorded from louis14, or derived from the Blink source where its
// test says so.

// newChildDocument returns the fixture of sheet over an element #t with a child
// #c, whose fonts are rootUnitsFontSelector's, after its first style recalc.
func newChildDocument(t *testing.T, sheet string) *transitionFixture {
	t.Helper()
	return newSheetFixture(t, sheet, `<div id="t"><p id="c"></p></div>`)
}

// newSheetFixture is newChildDocument with another document after the sheet.
func newSheetFixture(t testing.TB, sheet, body string) *transitionFixture {
	t.Helper()
	doc, err := html.Parse("<style>" + sheet + "</style>" + body)
	if err != nil {
		t.Fatal(err)
	}
	f := transitionFixtureOf(t, doc, rootUnitsFontSelector{})
	f.recalc()
	return f
}

// lengthAt is the length of property of the element id in the frame that
// starts the transitions and in the one 500ms later.
type lengthAt struct {
	id, property string
	start, half  float64
}

// wantLengths gives #t the class "on" and checks the lengths of that frame and
// of the one 500ms later.
func (f *transitionFixture) wantLengths(t *testing.T, want ...lengthAt) {
	t.Helper()
	start := f.recalcWithClass("on")
	f.nextFrame(500 * time.Millisecond)
	half := f.recalc()
	for _, w := range want {
		wantLength(t, "start #"+w.id, styleByID(t, start, w.id), w.property, w.start)
		wantLength(t, "half way #"+w.id, styleByID(t, half, w.id), w.property, w.half)
	}
}

// fontTransitionCSS transitions #t's font-size from 10px to 20px.
const fontTransitionCSS = `#t { font-family: rootface; font-size: 10px; transition: font-size 1s linear; } #t.on { font-size: 20px; } `

// Every transition lasts 1s, linear unless it says otherwise.
func TestTransitionInCascade(t *testing.T) {
	for _, tc := range []struct {
		name, sheet string
		want        []lengthAt
	}{
		{"outline-width in em", fontTransitionCSS + `#t { outline: 1em solid; }`,
			[]lengthAt{{"t", "outline-width", 10, 15}}},
		// 4.5px and 6.75px, whole pixels.
		{"outline-offset in ex", fontTransitionCSS + `#t { outline-offset: 1ex; }`,
			[]lengthAt{{"t", "outline-offset", 4, 6}}},
		{"tab-size in em", fontTransitionCSS + `#t { tab-size: 2em; }`,
			[]lengthAt{{"t", "tab-size", 20, 30}, {"c", "tab-size", 20, 30}}},
		{"text-indent in ch", fontTransitionCSS + `#t { text-indent: 1ch; }`,
			[]lengthAt{{"t", "text-indent", 6.5, 9.75}, {"c", "text-indent", 6.5, 9.75}}},
		// The declared value of border-top-width does not change, its
		// computed value does: that side shows its own transition.
		{"border-width with a transition of one side",
			`#t { font-size: 10px; border: 1em solid; transition: font-size 1s linear, border-top-width 1s steps(1, start); }
			#t.on { font-size: 20px; }`,
			[]lengthAt{{"t", "border-top-width", 20, 20}, {"t", "border-left-width", 10, 15}}},
		// The declared values do not change, their computed values do:
		// measured in Chrome 159.
		{"lengths in em when only the font size changes",
			`#t { font-size: 10px; width: 2em; margin-left: calc(1em + 10px); transition: width 1s linear, margin-left 1s linear; }
			#t.on { font-size: 20px; }`,
			[]lengthAt{{"t", "width", 20, 30}, {"t", "margin-left", 20, 25}}},
		{"inherited lengths",
			`#t { text-indent: 10px; tab-size: 10px; transition: text-indent 1s linear, tab-size 1s linear; }
			#t.on { text-indent: 20px; tab-size: 20px; }`,
			[]lengthAt{{"c", "text-indent", 10, 15}, {"c", "tab-size", 10, 15}}},
		{"against !important",
			`#t { margin-left: 10px; transition: margin-left 1s linear; } #t.on { margin-left: 20px !important; }`,
			[]lengthAt{{"t", "margin-left", 10, 15}}},
		{"physical property against a logical !important declaration",
			`#t { margin-inline-start: 10px; transition: margin-left 1s linear; } #t.on { margin-inline-start: 20px !important; }`,
			[]lengthAt{{"t", "margin-left", 10, 15}}},
		{"explicit inheritance",
			`#t { margin-left: 10px; transition: margin-left 1s linear; } #t.on { margin-left: 20px; } #c { margin-left: inherit; }`,
			[]lengthAt{{"t", "margin-left", 10, 15}, {"c", "margin-left", 10, 15}}},
		// #c has no before-change style.
		{"element shown for the first time",
			`#t { display: none; } #t.on { display: block; } #c { width: 10px; transition: width 1s linear; } .on #c { width: 20px; }`,
			[]lengthAt{{"c", "width", 20, 20}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newChildDocument(t, tc.sheet)
			f.wantLengths(t, tc.want...)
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

// The lengths below a transition are of the values it has reached: every
// element is resolved after its parent's transitions have applied, and its
// font is built before its lengths are computed (StyleResolver::
// ApplyAnimatedStyle, core/css/resolver/style_resolver.cc:2565-2668 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and StyleCascade::Apply,
// style_cascade.cc:297-334 @ the same). These values are derived from that
// source, not measured in Chrome.
func TestTransitionInCascade_Descendants(t *testing.T) {
	const (
		child        = `<div id="t"><p id="c"></p></div>`
		containerCSS = `#t { container-type: inline-size; width: 100px; font-size: 10px; transition: font-size 1s linear, width 1s linear; }
			#t.on { font-size: 20px; width: 300px; } `
	)
	for _, tc := range []struct {
		name, sheet, body string
		want              []lengthAt
	}{
		{"units of the root font", fontTransitionCSS + `#c { font-size: 8px; width: 10rex; height: 10rem; }`,
			`<html id="t"><body><p id="c"></p></body></html>`,
			[]lengthAt{{"c", "width", 45, 67.5}, {"c", "height", 100, 150}}},
		{"em font-size of a child", fontTransitionCSS + `#c { font-size: 2em; text-indent: 1em; }`, child,
			[]lengthAt{{"c", "font-size", 20, 30}, {"c", "text-indent", 20, 30}}},
		{"line-height in em", fontTransitionCSS + `#t { line-height: 2em; }`, child,
			[]lengthAt{{"t", "line-height", 20, 30}, {"c", "line-height", 20, 30}}},
		// The container's width is the one its transition has reached: no
		// container query looks at the after-change style.
		{"container query", containerCSS + `#c { text-indent: 1em; height: 1px; }
			@container (min-width: 150px) { #c { text-indent: 3em; height: 3px; } }`, child,
			[]lengthAt{{"c", "text-indent", 10, 45}, {"c", "height", 1, 3}}},
		// So a transition of a value the query sets starts when the query
		// matches, here half way.
		{"transition of a container query's value", containerCSS + `#c { margin-left: 1px; transition: margin-left 1s linear; }
			@container (min-width: 150px) { #c { margin-left: 101px; } }`, child,
			[]lengthAt{{"c", "margin-left", 1, 1}}},
		// The parent's font-size is not the child's, so the child's
		// after-change style is its base style, with 2em of the parent's
		// animated font: each frame starts another transition from the value
		// the child had (CSSAnimations::EnsureAfterChangeStyleIfNecessary,
		// core/animation/css/css_animations.cc:3259-3265 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). This is what the source
		// gives, and was not measured in Chrome.
		{"em font-size of a child with its own transition", fontTransitionCSS + `#c { font-size: 2em; transition: font-size 1s linear; }`, child,
			[]lengthAt{{"c", "font-size", 20, 20}}},
		// A border's width is whole pixels, in a transition too: 2.5px is 2px.
		{"border-width", `#t { border: 1px solid; transition: border-top-width 1s linear; } #t.on { border-width: 4px; }`, child,
			[]lengthAt{{"t", "border-top-width", 1, 2}}},
		// The after-change style of the child inherits from its parent's
		// base style, but the container query is of the container's real
		// width: it does not match in the first frame, and half way a
		// transition to 100px starts from 15px.
		{"after-change style under a container query",
			`#t { container-type: inline-size; width: 100px; text-indent: 10px; transition: width 1s linear, text-indent 1s linear; }
			#t.on { width: 300px; text-indent: 20px; }
			#c { transition: text-indent 1s linear; }
			@container (min-width: 150px) { #c { text-indent: 100px; } }`, child,
			[]lengthAt{{"c", "text-indent", 10, 15}}},
		// The parent's base text-indent is 1rem of the root's animated font,
		// so half way a transition from 10px to 15px starts.
		{"after-change style in units of the root font",
			`#t { font-size: 10px; text-indent: 10px; transition: font-size 1s linear, text-indent 1s linear; }
			#t.on { font-size: 20px; text-indent: 20px; }
			#m { text-indent: 1rem; }
			#c { transition: text-indent 1s linear; }`,
			`<html id="t"><body><div id="m"><p id="c"></p></div></body></html>`,
			[]lengthAt{{"m", "text-indent", 10, 15}, {"c", "text-indent", 10, 10}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSheetFixture(t, tc.sheet, tc.body)
			f.wantLengths(t, tc.want...)
		})
	}
}

// In a document with no <html> the first element is :root, and what is beside
// it takes its units from it as what is in it does. No Blink analog: Blink
// always has a documentElement.
func TestTransitionInCascade_FragmentRootUnits(t *testing.T) {
	root := newElement("div", map[string]string{"id": "t"})
	root.AddChild(newElement("div", map[string]string{"id": "c"}))
	doc := fragmentDocument(fontTransitionCSS+`#c, #s { font-size: 8px; width: 10rex; height: 10rem; }`,
		root, newElement("div", map[string]string{"id": "s"}))
	f := transitionFixtureOf(t, doc, rootUnitsFontSelector{})
	f.recalc()
	f.wantLengths(t,
		lengthAt{"c", "width", 45, 67.5}, lengthAt{"c", "height", 100, 150},
		lengthAt{"s", "width", 45, 67.5}, lengthAt{"s", "height", 100, 150})
}

// The parent's text-indent is animated and the child inherits it, with a
// transition of its own. The child's after-change style inherits from the
// parent's base style, whose text-indent stays 10px as the child's
// before-change style does (CSSAnimations::EnsureAfterChangeStyle,
// core/animation/css/css_animations.cc:3187-3233 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so no transition starts and the
// child shows the animated value. That is derived from the Blink source, not
// measured in Chrome. It holds for the first recalc after the start only: a
// later one compares the child's 15px with the base 10px, so the value depends
// on how many recalcs ran.
func TestTransitionInCascade_InheritsAnimatedValue(t *testing.T) {
	f := newChildDocument(t, `
#t { text-indent: 10px; animation: k 1s linear; }
@keyframes k { from { text-indent: 10px; } to { text-indent: 20px; } }
#c { transition: text-indent 1s linear; }`)
	f.nextFrame(500 * time.Millisecond)
	wantLength(t, "half way", styleByID(t, f.recalc(), "c"), "text-indent", 15)
}

// A ::before below a transitioning element is resolved as a child element is,
// without a transition of its own and with one (derived from the Blink source,
// not measured in Chrome: the pseudo-element is the animating element of the
// same StyleResolver::ApplyAnimatedStyle).
func TestTransitionInCascade_PseudoElement(t *testing.T) {
	for _, tc := range []struct {
		name, before string
		start, half  float64
	}{
		{"em font-size", "", 20, 30},
		{"em font-size with its own transition", "transition: font-size 1s linear;", 20, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSheetFixture(t, fontTransitionCSS+`#t::before { content: "x"; font-size: 2em; text-indent: 1em; `+tc.before+` }`, `<div id="t"></div>`)
			f.recalcBefore(f.target)
			f.restyle("on")
			start := f.recalcBefore(f.target)
			f.nextFrame(500 * time.Millisecond)
			f.recalc()
			half := f.recalcBefore(f.target)
			for _, property := range []string{"font-size", "text-indent"} {
				wantLength(t, "start", start, property, tc.start)
				wantLength(t, "half way", half, property, tc.half)
			}
		})
	}
}

// An animation of the element's own is in neither style that a transition is
// decided from, also when an ancestor's transition has the after-change style
// resolved separately: a length in units of the font it animates starts
// nothing (CSSAnimations::CalculateBeforeChangeStyle
// and EnsureAfterChangeStyle, core/animation/css/css_animations.cc:3057-3145 and
// :3187-3233 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTransitionInCascade_OwnAnimationBelowTransition(t *testing.T) {
	f := newChildDocument(t, `
#t { color: rgb(0, 0, 0); transition: color 1s linear; }
#t.on { color: rgb(200, 0, 0); }
#c { font-size: 10px; letter-spacing: 1em; transition: all 1s linear; animation: k 1s linear paused; }
@keyframes k { from, to { font-size: 20px; } }`)
	c := f.doc.Root.ElementByID("c")
	f.restyle("on")
	for range 3 {
		f.nextFrame(100 * time.Millisecond)
		wantLength(t, "below the transition", styleByID(t, f.recalc(), "c"), "letter-spacing", 20)
		if running(c, "letter-spacing") != nil {
			t.Error("letter-spacing has a transition")
		}
	}
}

// display: contents computes to none on an element that draws itself or is
// replaced. That is its base display (Element::RecalcOwnStyle reads it from the
// adjusted base style, core/dom/element.cc:5542-5544 and :5614-5626 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so it ends the element's
// transitions and CSS animations as display: none does, inherited from a
// parent with display: contents or not.
func TestTransitionInCascade_ContentsComputesToNone(t *testing.T) {
	for _, body := range []string{
		`<div style="display: contents"><input id="t"></div>`,
		`<svg><g style="display: contents"><rect id="t"/></g></svg>`,
		`<div style="display: contents"><math id="t"></math></div>`,
	} {
		for _, display := range []string{"none", "contents", "inherit"} {
			f := newSheetFixture(t, `
#t { opacity: 1; transition: opacity 1s linear; animation: k 1s linear; }
#t.on { opacity: 0; }
#t.off { opacity: 0; display: `+display+`; }
@keyframes k { from { width: 1px; } to { width: 2px; } }`, body)
			f.restyle("on")
			f.wantRunning("opacity")
			f.nextFrame(100 * time.Millisecond)
			f.restyle("off")
			if animations := f.target.ElementAnimations; animations != nil {
				t.Errorf("%s, display: %s: %d transitions and %d animations run", body, display, len(animations.Transitions), len(animations.CSSAnimations))
			}
		}
	}
}
