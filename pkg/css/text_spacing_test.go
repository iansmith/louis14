package css

import (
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
