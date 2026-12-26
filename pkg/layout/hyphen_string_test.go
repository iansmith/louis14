package layout

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text"
)

// The string of hyphenate-character at the end of a line that breaks at a
// hyphenation point: what it is (ComputedStyle::HyphenString, core/style/
// computed_style.cc:1815-1831 @ feb46ee808abee961e9321277b70b55697d3f8ad),
// its size (HyphenResult, core/layout/inline/hyphen_result.cc) and the item
// of its own it is on the line (LogicalLineBuilder::HandleItemResults and
// PlaceHyphen, core/layout/inline/logical_line_builder.cc:250-257 and :452,
// same SHA).

// textBoxLines returns the text boxes of m as "text@x+width", those of a
// line from left to right and the lines with " | " between.
func textBoxLines(m *Box) string {
	boxes := textBoxesByLine(m)
	var s strings.Builder
	for i, b := range boxes {
		if i > 0 {
			if b.Y != boxes[i-1].Y {
				s.WriteString(" |")
			}
			s.WriteByte(' ')
		}
		fmt.Fprintf(&s, "%s@%g+%g", b.Text, b.X, b.Width)
	}
	return s.String()
}

func TestHyphenStringOnBrokenLines(t *testing.T) {
	for _, c := range []struct {
		style, content, want string
	}{
		{`hyphenate-character:'/-/';width:65px`, "im&shy;ple&shy;men&shy;tation", "im@0+20 /-/@20+30 | ple@0+30 /-/@30+30 | men@0+30 /-/@30+30 | tation@0+60"},
		// The empty string is a value: it takes no room and nothing is drawn.
		{`hyphenate-character:'';width:45px`, "re&shy;al&shy;iza", "real@0+40 | iza@0+30"},
		{`hyphenate-character:'\2022';width:35px`, "re&shy;al", "re@0+20 \u2022@20+10 | al@0+20"},
		// auto: U+2010, which Ahem has.
		{`width:35px`, "re&shy;al", "re@0+20 \u2010@20+10 | al@0+20"},
		// The hyphen takes no letter-spacing or word-spacing.
		{`hyphenate-character:'/ /';letter-spacing:5px;word-spacing:5px;width:100px`, "abcd&shy;efgh", "abcd@0+60 / /@60+30 | efgh@0+60"},
		// A right-to-left line has its hyphen left of its text.
		{`hyphenate-character:'\2022';width:35px;direction:rtl;unicode-bidi:bidi-override`, "re&shy;al", "\u2022@5+10 er@15+20 | la@15+20"},
		// The hyphen is shaped in the direction of its style, whatever the
		// level of the text (HyphenResult::Shape, hyphen_result.cc).
		{`hyphenate-character:'ab';width:45px;direction:rtl`, "re&shy;alize", "re@5+20 ba@25+20 | alize@-5+50"},
		// Its min-content size is in the hyphen's too.
		{`hyphenate-character:'/-/';width:min-content`, "re&shy;al", "re@0+20 /-/@20+30 | al@0+20"},
	} {
		got := describeLayout(t, ahemBlockPage(c.style, c.content), textBoxLines)
		if got != c.want {
			t.Errorf("%q, %s:\n got %s\nwant %s", c.content, c.style, got, c.want)
		}
	}
}

// auto is U+2010 where the primary font has a glyph for it, as Ahem does
// (above), else U+002D.
func TestHyphenStringAutoWithoutHyphenGlyph(t *testing.T) {
	const font = "AtkinsonHyperlegible-Regular.ttf"
	if text.GlyphForCharacter("../../fonts/"+font, 10, '\u2010') != 0 {
		t.Fatalf("%s has a glyph for U+2010", font)
	}
	div, _ := layoutWithFontFace(t, `@font-face { font-family: nohyphen; src: url(`+font+`) }`, "nohyphen",
		`<div id="t" style="font:10px/1 nohyphen;width:min-content">re&shy;al</div><div id="r"></div>`)
	var got []string
	for _, b := range collectTextBoxes(div, nil) {
		got = append(got, b.Text)
	}
	if want := []string{"re", "-", "al"}; !slices.Equal(got, want) {
		t.Errorf("text boxes %q, want %q", got, want)
	}
}

// Justification counts the opportunities in the hyphen string with those of
// the text, and gives the text its share alone: the hyphen is not widened
// (JustifyResults, core/layout/inline/justification_utils.cc @ feb46ee8).
// Measured in Chrome 159.
func TestJustifiedLineWithSpaceInHyphenString(t *testing.T) {
	root := layoutRootTestHTML(t, ahemBlockPage(`hyphenate-character:'A B';width:100px;text-align:justify`,
		"x x&shy;yyyyyyyy"))
	hyphen := findTextBox(root, "A B")
	if hyphen == nil {
		t.Fatalf("no box for the hyphen: %v", paintedTextRuns(root))
	}
	if hyphen.X != 50 || hyphen.Width != 30 {
		t.Errorf("hyphen at %v, %v wide, want 50, 30 wide", hyphen.X, hyphen.Width)
	}
}

// The hyphen is cut into orientation runs as text is, so in vertical-mixed
// "+=" lies on its side after upright text, and an ideograph is upright
// after text on its side (HyphenVerticalOrientationFix).
func TestHyphenStringOrientationInVerticalText(t *testing.T) {
	for _, c := range []struct {
		orientation, hyphen, content string
		want                         css.FontOrientation
	}{
		{"mixed", "+=", "日本&shy;語語語", css.FontOrientationVerticalMixed},
		{"upright", "+=", "日本&shy;語語語", css.FontOrientationVerticalUpright},
		{"mixed", "漢", "XX&shy;YYY", css.FontOrientationVerticalUpright},
	} {
		style := `word-break:keep-all;writing-mode:vertical-rl;height:45px;text-orientation:` + c.orientation +
			`;hyphenate-character:'` + c.hyphen + `'`
		root := layoutRootTestHTML(t, ahemBlockPage(style, c.content))
		if hyphen := findTextBox(root, c.hyphen); hyphen == nil {
			t.Errorf("text-orientation: %s: no box for the hyphen %q: %v", c.orientation, c.hyphen, paintedTextRuns(root))
		} else if got := hyphen.Style.ComputeFontOrientation(); got != c.want {
			t.Errorf("text-orientation: %s: orientation of the hyphen %q %v, want %v", c.orientation, c.hyphen, got, c.want)
		}
	}
}

// The hyphen is no inline leaf, so the walk of text-decoration-skip-spaces
// from the text before it ends the line there, and the hyphen takes its
// own answer from where it is.
func TestTextOnLineEndsWithHyphenString(t *testing.T) {
	for _, c := range []struct {
		style string
		want  map[string]lineEnds
	}{
		{"", map[string]lineEnds{"re": {true, true}, "\u2022": {false, true}}},
		{"direction:rtl;unicode-bidi:bidi-override", map[string]lineEnds{"er": {true, true}, "\u2022": {true, false}}},
	} {
		root := layoutRootTestHTML(t, ahemBlockPage(`hyphenate-character:'\2022';width:35px;text-decoration-skip-spaces:start end;`+c.style,
			"re&shy;al"))
		checkTextOnLineEnds(t, c.style, root, c.want)
	}
}
