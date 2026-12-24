package css

import (
	"testing"

	"louis14/pkg/html"
)

// fragmentDocument returns a document with no <html>, of sheet and the children
// of its synthetic doc.Root.
func fragmentDocument(sheet string, children ...*html.Node) *html.Document {
	doc := html.NewDocument()
	doc.Stylesheets = append(doc.Stylesheets, html.StylesheetSource{Text: sheet})
	for _, child := range children {
		doc.Root.AddChild(child)
	}
	return doc
}

// changeStyleAttribute runs the style recalc in which n's style attribute
// changes from before to after, and returns every element's new style.
func changeStyleAttribute(t *testing.T, doc *html.Document, n *html.Node, before, after string, fonts FontSelector) map[*html.Node]*Style {
	t.Helper()
	f := transitionFixtureOf(t, doc, fonts)
	if n.Attributes == nil {
		n.Attributes = map[string]string{}
	}
	n.Attributes["style"] = before
	f.recalc()
	n.Attributes["style"] = after
	return f.recalc()
}

// LOU-359 Category F — CSS Transitions, the frame a transition starts in. A
// new transition is play-pending at local time 0, so its contribution is its
// value there: during the delay the before-change value shows; with
// steps(N, start) the first jump has already happened (transformed progress
// 1/N); with a continuous easing f(0)=0 the before-change value shows.
// Mirrors Blink CSSAnimations::CalculateTransitionUpdate /
// CalculateTransitionUpdateForPropertyHandle (core/animation/css/
// css_animations.cc:2541-2804, :2954-3064 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a transition starts when the
// before- and after-change computed values differ for a property in
// transition-property with a nonzero combined duration, and the running
// effect samples the timing function at the current time.
//
// WPT: css-pseudo/first-line-inherited-with-transition.html — black -> lime
// under `transition: background-color 1000s steps(2, start)` must paint the
// half-way blend rgb(0, 128, 0) (the reference's `green`).
func TestTransitionsInTheFrameTheyStart(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
		property, want      string
	}{
		{"steps-start paints the mid-transition blend",
			"background-color: black", "background-color: lime; transition: background-color 1000s steps(2, start)",
			"background-color", "rgb(0, 128, 0)"},
		{"continuous easing holds the before-change value at t=0",
			"background-color: black", "background-color: lime; transition: background-color 1000s linear",
			"background-color", "black"},
		{"delay holds the before-change value",
			"background-color: black", "background-color: lime; transition: background-color 1000s steps(2, start) 500s",
			"background-color", "black"},
		{"untransitioned property is untouched",
			"background-color: black", "background-color: lime; transition: color 1000s steps(2, start)",
			"background-color", "lime"},
		{"transition longhands work without the shorthand",
			"opacity: 0", "opacity: 1; transition-property: opacity; transition-duration: 100s; transition-timing-function: steps(4, start)",
			"opacity", "0.25"}, // first of 4 steps
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := newElement("span", nil)
			styles := changeStyleAttribute(t, fragmentDocument("", n), n, tc.before, tc.after, nil)
			wantProperty(t, styles[n], tc.property, tc.want)
		})
	}

	t.Run("no before-change style means no transition", func(t *testing.T) {
		n := newElement("span", map[string]string{
			"style": "background-color: lime; transition: background-color 1000s steps(2, start)"})
		styles := transitionFixtureOf(t, fragmentDocument("", n), nil).recalc()
		wantProperty(t, styles[n], "background-color", "lime")
	})

	// old lime -> new black, steps(2,start) => halfway rgb(0, 128, 0)
	const fromLime, toBlack = "color: lime", "color: black; transition: color 1000s steps(2, start)"

	t.Run("a node that declares nothing neither blocks nor truncates propagation", func(t *testing.T) {
		parent, mid, leaf := newElement("div", nil), newElement("span", nil), newElement("b", nil)
		parent.AddChild(mid)
		mid.AddChild(leaf)
		styles := changeStyleAttribute(t, fragmentDocument("", parent), parent, fromLime, toBlack, nil)
		wantProperty(t, styles[mid], "color", "rgb(0, 128, 0)")
		wantProperty(t, styles[leaf], "color", "rgb(0, 128, 0)")
	})

	t.Run("inherited transitioned value propagates to inheriting children", func(t *testing.T) {
		parent, child := newElement("div", nil), newElement("span", nil)
		parent.AddChild(child)
		styles := changeStyleAttribute(t, fragmentDocument("", parent), parent, fromLime, toBlack, nil)
		wantProperty(t, styles[parent], "color", "rgb(0, 128, 0)")
		wantProperty(t, styles[child], "color", "rgb(0, 128, 0)")
	})
}
