package css

import (
	"math"
	"testing"

	"louis14/pkg/html"
)

// letter-spacing and word-spacing are <length-percentage>s: ParseSpacing
// (core/css/properties/css_parsing_utils.cc:9677-9686 @
// feb46ee808abee961e9321277b70b55697d3f8ad), a percentage being of the
// font size of the element using the value (FontDescription::LetterSpacing,
// platform/fonts/font_description.cc:205-217 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, and WordSpacing, :219-231).

// checkSpacing checks the used letter-spacing and word-spacing of s.
func checkSpacing(t *testing.T, name string, s *Style, letter, word float64) {
	t.Helper()
	if got := s.GetLetterSpacing(); got != letter {
		t.Errorf("%s: GetLetterSpacing = %v, want %v", name, got, letter)
	}
	if got := s.GetWordSpacing(); got != word {
		t.Errorf("%s: GetWordSpacing = %v, want %v", name, got, word)
	}
}

// TestTextSpacingUsedValue checks the used value on an element and on a child
// with half its font size that inherits it: a percentage is inherited as
// such, a length as computed at the declaring element.
func TestTextSpacingUsedValue(t *testing.T) {
	for _, tc := range []struct {
		name, decls            string
		letter, word           float64
		childLetter, childWord float64
	}{
		{"percentage", "letter-spacing: 10%; word-spacing: 50%", 2, 10, 1, 5},
		{"negative percentage", "letter-spacing: -10%; word-spacing: -50%", -2, -10, -1, -5},
		{"em", "letter-spacing: .1em; word-spacing: 1em", 2, 20, 2, 20},
		{"math of lengths", "letter-spacing: calc(.1em + 1px); word-spacing: max(1em, 5px)", 3, 20, 3, 20},
		{"math with percentage", "letter-spacing: calc(.05em + 5%); word-spacing: calc(100% - 1em)", 2, 0, 1.5, -10},
		{"var", "--s: 10%; letter-spacing: var(--s); word-spacing: var(--s)", 2, 2, 1, 1},
		{"normal", "letter-spacing: NORMAL; word-spacing: normal", 0, 0, 0, 0},
		{"invalid keeps the earlier", "letter-spacing: 2px; letter-spacing: wide; word-spacing: 3px; word-spacing: 1px 2px", 2, 3, 2, 3},
		// The unitless quirk is for quirks mode, which louis14 does not track.
		{"unitless", "letter-spacing: 2px; letter-spacing: 5; word-spacing: 3px; word-spacing: 5", 2, 3, 2, 3},
		// Not a percentage of the viewport.
		{"zero font size", "font-size: 0; letter-spacing: calc(100% + 3px); word-spacing: 100%", 3, 0, 3, 0},
		{"invalid var", "--s: wide; letter-spacing: var(--s); word-spacing: var(--s)", 0, 0, 0, 0},
	} {
		styles := cascadeHTML(t, `<style>#p { font-size: 20px; `+tc.decls+` } #c { font-size: 50% }</style>
<div id="p"><div id="c">x</div></div>`, nil)
		checkSpacing(t, tc.name, styleByID(t, styles, "p"), tc.letter, tc.word)
		checkSpacing(t, tc.name+", child", styleByID(t, styles, "c"), tc.childLetter, tc.childWord)
	}
}

// TestTextSpacingPseudoElement checks that a pseudo-element resolves its
// lengths and percentages against its own font size.
func TestTextSpacingPseudoElement(t *testing.T) {
	doc, err := html.Parse(`<style>#d { font-size: 20px }
#d::before, #d::first-line, #d::first-letter { content: "x"; font-size: 10px; letter-spacing: .1em; word-spacing: 50% }</style>
<div id="d">x</div>`)
	if err != nil {
		t.Fatalf("html.Parse: %v", err)
	}
	styles := ApplyStylesToDocument(doc, 800, 600)
	node := doc.Root.ElementByID("d")
	sheets := ParseDocumentStylesheets(doc)
	for _, pseudo := range []string{"before", "first-line", "first-letter"} {
		s := ComputePseudoElementStyle(node, pseudo, sheets, 800, 600, styles[node])
		checkSpacing(t, "::"+pseudo, s, 1, 5)
	}
}

// TestTextSpacingAnimation samples animations half way through (GetPixelsFor
// Keyword, core/animation/length_property_functions.cc:123-128 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, converts normal to zero).
func TestTextSpacingAnimation(t *testing.T) {
	for _, tc := range []struct {
		name, frames, decls string
		letter, word        float64
	}{
		{"normal to length", "from { letter-spacing: normal; word-spacing: normal } to { letter-spacing: 10px; word-spacing: 8px }", "", 5, 4},
		{"from the underlying normal", "to { letter-spacing: 10px; word-spacing: 8px }", "", 5, 4},
		{"length to percentage", "from { letter-spacing: 10px; word-spacing: 10px } to { letter-spacing: 50%; word-spacing: 100% }", "", 10, 15},
		{"percentage to percentage", "from { letter-spacing: 0%; word-spacing: 50% } to { letter-spacing: 100%; word-spacing: 100% }", "", 10, 15},
		{"animating font-size", "from { font-size: 0px } to { font-size: 40px }", "letter-spacing: 10%; word-spacing: 100%", 2, 20},
	} {
		styles := cascadeHTML(t, `<style>@keyframes k { `+tc.frames+` }
#d { font-size: 20px; animation: k 10s -5s linear; `+tc.decls+` }</style><div id="d">x<div id="c">x</div></div>`, nil)
		checkSpacing(t, tc.name, styleByID(t, styles, "d"), tc.letter, tc.word)
		checkSpacing(t, tc.name+", child", styleByID(t, styles, "c"), tc.letter, tc.word)
	}
}

// wantLength checks style's px length property to the precision of a frame
// time.
func wantLength(t *testing.T, name string, style *Style, property string, want float64) {
	t.Helper()
	got, ok := style.GetLength(property)
	if !ok || math.Abs(got-want) > frameTolerance {
		t.Errorf("%s: %s = %q, want %vpx", name, property, style.Properties[property], want)
	}
}

// A transition of font-size is applied before the lengths that depend on the
// font are computed: StyleCascade::LookupAndApplyValue dispatches it from
// ApplyHighPriority, ahead of UpdateFont (core/css/resolver/style_cascade.cc:
// 959-969 and :312-313 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :993-1003
// and :309-310 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTransitionedFontSizeRecomputesLengths(t *testing.T) {
	f := newTransitionFixture(t, `<style>
#t { font-size: 20px; letter-spacing: .1em; word-spacing: calc(.05em + 2px); text-indent: 1em;
  border-spacing: 1em 2px; transition-property: font-size; }
#t.on { font-size: 40px; }
#fixed { font-size: 10px; }
#own { letter-spacing: .5em; }
#explicit { font-size: 10px; text-indent: inherit; }
</style><div id="t"><div id="c">x</div><div id="fixed">x</div><div id="own"><div id="deep">x</div></div><div id="explicit">x</div></div>`)
	check := func(stage string, styles map[*html.Node]*Style, size float64) {
		t.Helper()
		style := func(id string) *Style { return styleByID(t, styles, id) }
		for _, id := range []string{"t", "c"} {
			wantLength(t, stage+" #"+id, style(id), "letter-spacing", .1*size)
			wantLength(t, stage+" #"+id, style(id), "word-spacing", .05*size+2)
			wantLength(t, stage+" #"+id, style(id), "text-indent", size)
		}
		if h, v := style("t").GetBorderSpacing(), style("t").GetBorderSpacingV(); math.Abs(h-size) > frameTolerance || v != 2 {
			t.Errorf("%s: border-spacing = %q, want %vpx 2px", stage, style("t").Properties["border-spacing"], size)
		}
		// The child inherits the parent's computed length, whatever its own
		// font size.
		wantLength(t, stage+" #fixed", style("fixed"), "letter-spacing", .1*size)
		wantLength(t, stage+" #explicit", style("explicit"), "text-indent", size)
		// Its own em follows the font size it inherits.
		wantLength(t, stage+" #own", style("own"), "letter-spacing", .5*size)
		wantLength(t, stage+" #deep", style("deep"), "letter-spacing", .5*size)
	}
	check("before", f.recalc(), 20)
	f.restyle("on")
	f.frames(30) // half of 1s
	styles := f.recalc()
	check("half way", styles, 30)
	// The after-change style keeps the untransitioned font's lengths.
	afterChange := styles[f.target].AfterChangeStyle()
	wantLength(t, "after-change", afterChange, "letter-spacing", 4)
	wantLength(t, "base computed", styles[f.target].baseComputedStyleOrThis(), "letter-spacing", 4)
	f.frames(40)
	check("finished", f.recalc(), 40)
}

// A property with its own transition keeps that transition's value while the
// font transitions.
func TestTransitionedFontSizeKeepsOwnTransition(t *testing.T) {
	f := newTransitionFixture(t, `<style>
#t { font-size: 20px; letter-spacing: .1em; transition-property: font-size, letter-spacing; }
#t.on { font-size: 40px; letter-spacing: 1em; }
</style><div id="t">x</div>`)
	f.restyle("on")
	f.frames(30)
	// Half way from 2px to 40px, not 1em of the 30px font.
	wantLength(t, "half way", f.recalc()[f.target], "letter-spacing", 21)
}

// A transition from or to `normal`, declared or initial, runs from or to zero
// (LengthPropertyFunctions::GetPixelsForKeyword,
// core/animation/length_property_functions.cc:123-128 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the computed value stays
// `normal`.
func TestTransitionSpacingFromAndToNormal(t *testing.T) {
	for _, tc := range []struct{ name, decls string }{
		{"declared", "letter-spacing: normal; word-spacing: normal;"},
		{"initial", ""},
	} {
		f := newTransitionFixture(t, `<style>
#t { transition-property: letter-spacing, word-spacing; `+tc.decls+` }
#t.on { letter-spacing: 10px; word-spacing: 8px; }
#t.flat { letter-spacing: 0px; word-spacing: 0px; }
</style><div id="t">x</div>`)
		f.restyle("flat")
		for _, property := range []string{"letter-spacing", "word-spacing"} {
			if running(f.target, property) != nil {
				t.Errorf("%s: %s: normal to 0px started a transition", tc.name, property)
			}
		}
		// wantHalfWay checks the values half way through the transition
		// that the restyle to class starts.
		wantHalfWay := func(stage, class string) {
			t.Helper()
			f.restyle(class)
			f.frames(30)
			style := f.recalc()[f.target]
			wantLength(t, tc.name+", "+stage, style, "letter-spacing", 5)
			wantLength(t, tc.name+", "+stage, style, "word-spacing", 4)
			f.frames(40)
		}
		f.restyle("")
		wantHalfWay("from normal", "on")
		wantHalfWay("to normal", "")
		style := f.recalc()[f.target]
		if got := style.Properties["letter-spacing"]; got != "normal" && got != "" {
			t.Errorf("%s: finished letter-spacing = %q, want normal", tc.name, got)
		}
	}
}

// Layout gives a style the ::first-line font without running the cascade again
// (pkg/layout's mergeFirstLineStyle): the element's own em spacing is of the
// font the style then has.
func TestSpacingFollowsAReplacedFont(t *testing.T) {
	styles := cascadeHTML(t, `<style>
#t { font-size: 20px; letter-spacing: .1em; word-spacing: calc(.05em + 2px); }
</style><div id="t">x</div>`, nil)
	merged := styleByID(t, styles, "t").Clone()
	merged.Properties["font-size"] = "40px"
	merged.UpdateFont(nil)
	checkSpacing(t, "replaced font", merged, 4, 4)
}

// An animation's em value is computed against the transitioned font too: Blink
// applies the animation's value after the font is built.
func TestTransitionedFontSizeRecomputesAnimatedLength(t *testing.T) {
	f := newTransitionFixture(t, `<style>
@keyframes k { from, to { letter-spacing: 1em; } }
#t { font-size: 20px; animation: k 100s; transition-property: font-size; }
#t.on { font-size: 40px; }
</style><div id="t"><div id="c">x</div></div>`)
	f.restyle("on")
	f.frames(30)
	styles := f.recalc()
	wantLength(t, "half way #t", styles[f.target], "letter-spacing", 30)
	wantLength(t, "half way #c", styleByID(t, styles, "c"), "letter-spacing", 30)
}

// `normal` and 0px are one value to a running transition.
func TestTransitionSpacingKeepsRunningFromZeroToNormal(t *testing.T) {
	f := newTransitionFixture(t, `<style>
#t { letter-spacing: 10px; transition-property: letter-spacing; }
#t.flat { letter-spacing: 0px; }
#t.normal { letter-spacing: normal; }
</style><div id="t">x</div>`)
	f.restyle("flat")
	f.frames(30)
	f.restyle("normal")
	f.frames(15)
	// Three quarters of the way, not restarted from 5px.
	wantLength(t, "after normal", f.recalc()[f.target], "letter-spacing", 2.5)
}
