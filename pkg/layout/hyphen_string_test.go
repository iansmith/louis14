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
// its size (HyphenResult::Shape, core/layout/inline/hyphen_result.cc:13-24,
// same SHA) and the item of its own it is on the line
// (LogicalLineBuilder::HandleItemResults and PlaceHyphen,
// core/layout/inline/logical_line_builder.cc:250-257 and :452,
// same SHA).

// textBoxLines returns the text boxes of m as "text@x+width", with " | "
// between the lines. The boxes of a line, and the characters of each
// (visualText), are from left to right.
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
		fmt.Fprintf(&s, "%s@%g+%g", visualText(b), b.X, b.Width)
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
		// The hyphen takes no letter-spacing or word-spacing, and the text
		// keeps the letter-spacing after its last letter.
		{`hyphenate-character:'/ /';letter-spacing:5px;word-spacing:5px;width:100px`, "abcd&shy;efgh", "abcd@0+60 / /@60+30 | efgh@0+60"},
		{"letter-spacing:5px;width:70px", "abcd&shy;efgh", "abcd@0+60 \u2010@60+10 | efgh@0+60"},
		{"letter-spacing:5px;width:min-content", "abcd&shy;efgh", "abcd@0+60 \u2010@60+10 | efgh@0+60"},
		{"letter-spacing:-2px;width:60px", "abcd&shy;efgh", "abcd@0+32 \u2010@32+10 | efgh@0+32"},
		{"letter-spacing:5px;width:85px;direction:rtl", "abcd&shy;efgh", "abcd@15+60 \u2010@75+10 | efgh@25+60"},
		{"letter-spacing:5px;width:85px;direction:rtl;unicode-bidi:bidi-override", "abcd&shy;efgh", "\u2010@15+10 dcba@25+60 | hgfe@25+60"},
		{"letter-spacing:5px;width:85px;hyphens:auto", "implementation", "imple@0+75 \u2010@75+10 | menta@0+75 \u2010@75+10 | tion@0+60"},
		{"letter-spacing:5px;width:85px;hyphens:auto;direction:rtl", "implementation", "imple@0+75 \u2010@75+10 | menta@0+75 \u2010@75+10 | tion@25+60"},
		// A right-to-left line has its hyphen left of its text.
		{`hyphenate-character:'\2022';width:35px;direction:rtl;unicode-bidi:bidi-override`, "re&shy;al", "\u2022@5+10 er@15+20 | la@15+20"},
		// The hyphen is shaped in the direction of its style, whatever the
		// level of the text (HyphenResult::Shape, core/layout/inline/
		// hyphen_result.cc:13-24 @ feb46ee808abee961e9321277b70b55697d3f8ad).
		{`hyphenate-character:'ab';width:45px;direction:rtl`, "re&shy;alize", "re@5+20 ba@25+20 | alize@-5+50"},
		// What follows the break does not change the spacing before the
		// hyphen: here a character that gets none.
		{`hyphenate-character:'/ /';letter-spacing:5px;width:100px`, "abcd&shy;ef&zwnj;gh", "abcd@0+60 / /@60+30 | ef\u200Cgh@0+60"},
		// The min-content size has the hyphen string in it: here "re/-/", in
		// which "real" fits, and "aliz" does not.
		{`hyphenate-character:'/-/';width:min-content`, "re&shy;al", "real@0+40"},
		{`hyphenate-character:'/-/';width:min-content`, "re&shy;aliz", "re@0+20 /-/@20+30 | aliz@0+40"},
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
// (JustifyResults, core/layout/inline/justification_utils.cc:131-133 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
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
// after text on its side (HyphenVerticalOrientationFix, core/layout/inline/
// hyphen_result.cc:15-21 @ feb46ee808abee961e9321277b70b55697d3f8ad).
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
		{"direction:rtl;unicode-bidi:bidi-override", map[string]lineEnds{"re": {true, true}, "\u2022": {true, false}}},
	} {
		root := layoutRootTestHTML(t, ahemBlockPage(`hyphenate-character:'\2022';width:35px;text-decoration-skip-spaces:start end;`+c.style,
			"re&shy;al"))
		checkTextOnLineEnds(t, c.style, root, c.want)
	}
}

// Every part of a justified, hyphenated line has its place in the decorating
// box, which goes on to the next line, so that one line runs on under all of
// them.
func TestDecorationsOfJustifiedHyphenatedLine(t *testing.T) {
	root := layoutRootTestHTML(t, ahemBlockPage(`width:100px;text-align:justify;text-decoration:underline`,
		"x <b>x</b>&shy;yyyyyyyy"))
	parts := 0
	for _, b := range collectTextBoxes(root, nil) {
		if b.Y != 0 {
			continue
		}
		parts++
		for _, td := range b.AppliedTextDecorations {
			if !td.HasDecoratingBox || b.X+td.DecoratingBoxOffsetX != 0 || td.DecoratingBoxWidth != 100 ||
				td.IsFirstFragment != (b.X == 0) || td.IsLastFragment ||
				td.JoinedAtLeft != (b.X > 0) || td.JoinedAtRight != (b.X+b.Width < 100) {
				t.Errorf("%q at %v: decorating box at %v, %v wide, first %v, last %v, joined %v %v", b.Text, b.X,
					b.X+td.DecoratingBoxOffsetX, td.DecoratingBoxWidth, td.IsFirstFragment, td.IsLastFragment,
					td.JoinedAtLeft, td.JoinedAtRight)
			}
		}
	}
	if parts < 3 {
		t.Fatalf("%d parts on the line: %v", parts, paintedTextRuns(root))
	}
}
