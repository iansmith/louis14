package text

import (
	"slices"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/geometry"

	"github.com/go-text/typesetting/language"
)

// The edges of Blink's ranges (character_property_data.h @
// feb46ee808abee961e9321277b70b55697d3f8ad), and characters that are in none.
func TestIsCjkIdeographOrSymbol(t *testing.T) {
	for _, tc := range []struct {
		c    rune
		want bool
	}{
		{'a', false}, {'\u00D7', false}, {'\u02C6', false}, {'\u02C7', true},
		{'\u23BD', false}, {'\u23CD', false}, {'\u3042', true}, {'\u3130', false},
		{'\u318F', false}, {'\u31FF', false}, {'\u4E00', true}, {'\uAC00', false},
		{'\uFF0D', false}, {'\U0001F100', true}, {'\U0001F600', true}, {'\U00020000', true},
	} {
		if got := IsCjkIdeographOrSymbol(tc.c); got != tc.want {
			t.Errorf("IsCjkIdeographOrSymbol(%U) = %v, want %v", tc.c, got, tc.want)
		}
	}
}

// opportunity is what JustificationContext.CheckOpportunity returns.
type opportunity struct{ before, after bool }

// justificationCases are the opportunities of texts at the start of a line, by
// the rules of JustificationContext::CheckOpportunity
// (platform/text/justification_opportunity.cc:34-124 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
var justificationCases = []struct {
	name   string
	method css.TextJustify
	text   string
	want   []opportunity
}{
	{"none", css.TextJustifyNone, "a \u65E5", []opportunity{{}, {}, {}}},
	{"auto, spaces", css.TextJustifyAuto, "a b\u00A0c", []opportunity{{}, {false, true}, {}, {false, true}, {}}},
	{"auto, ideographs", css.TextJustifyAuto, "\u65E5\u672C", []opportunity{{false, true}, {false, true}}},
	{"auto, ideograph after a letter", css.TextJustifyAuto, "a\u65E5b\u672C", []opportunity{{}, {true, true}, {}, {true, true}}},
	{"auto, ideograph after a space", css.TextJustifyAuto, "a \u65E5", []opportunity{{}, {false, true}, {false, true}}},
	{"auto, atomic inline", css.TextJustifyAuto, "\uFFFC\u65E5", []opportunity{{}, {true, true}}},
	{"inter-word", css.TextJustifyInterWord, "a \u65E5\u672C", []opportunity{{}, {false, true}, {}, {}}},
	{"inter-character", css.TextJustifyInterCharacter, "ab c", []opportunity{{false, true}, {false, true}, {false, true}, {false, true}}},
	{"inter-character, atomic inlines", css.TextJustifyInterCharacter, "a\uFFFC\uFFFCb", []opportunity{{false, true}, {}, {}, {true, true}}},
	{"inter-character, cursive letters", css.TextJustifyInterCharacter, "\u0628\u0628a", []opportunity{{}, {}, {true, true}}},
	{"inter-character, cursive letter after an atomic inline", css.TextJustifyInterCharacter, "a\uFFFC\u0628", []opportunity{{false, true}, {}, {true, false}}},
	// A default-ignorable character changes nothing.
	{"default-ignorable", css.TextJustifyAuto, "a\u200B\u65E5\u200B\u672C", []opportunity{{}, {}, {true, true}, {}, {false, true}}},
}

func TestJustificationContext(t *testing.T) {
	for _, tc := range justificationCases {
		t.Run(tc.name, func(t *testing.T) {
			context := NewJustificationContext()
			var got []opportunity
			for _, c := range tc.text {
				before, after := context.CheckOpportunity(tc.method, c)
				got = append(got, opportunity{before, after})
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// expansionOf returns the spacing that divides expansion among the opportunities
// of text.
func expansionOf(text string, method css.TextJustify, expansion float64, direction geometry.Direction) *ShapeResultSpacing {
	spacing := NewShapeResultSpacing(text, false)
	setup := NewExpansionSetup(expansion, spacing)
	setup.CountText(method, text, direction)
	setup.Finish()
	return spacing
}

// ShapeResult::ApplyExpansion: the expansion after each cluster, that before it,
// and how far that moves its last glyph. oneRunResult's glyphs advance 10.
func TestApplyExpansion(t *testing.T) {
	for _, tc := range []struct {
		name          string
		text          string
		method        css.TextJustify
		rtl           bool
		expansion     float64
		before, after []float64 // of each character
		last          float64   // after the rightmost one
	}{
		{name: "spaces", text: "a b c", expansion: 12, before: []float64{0, 0, 0, 0, 0}, after: []float64{0, 6, 0, 6, 0}},
		{name: "space at the end", text: "a b ", expansion: 12, before: []float64{0, 0, 0, 0}, after: []float64{0, 12, 0, 0}},
		{name: "before an ideograph", text: "a\u65E5b", expansion: 12, before: []float64{0, 6, 0}, after: []float64{0, 6, 0}},
		{name: "nothing to expand", text: "ab", expansion: 12, before: []float64{0, 0}, after: []float64{0, 0}},
		// The last opportunity gets what the division leaves.
		{name: "remainder", text: "abcd", method: css.TextJustifyInterCharacter, expansion: 1,
			before: []float64{0, 0, 0, 0}, after: []float64{21845.0 / 65536, 21845.0 / 65536, 21846.0 / 65536, 0}},
		// Before is on the left and after on the right whatever the direction.
		{name: "right to left", text: "a\u65E5b", rtl: true, expansion: 12, before: []float64{0, 6, 0}, after: []float64{0, 6, 0}},
		{name: "right to left, no opportunity at the right", text: "\u65E5b", rtl: true, expansion: 12, before: []float64{12, 0}, after: []float64{0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			direction := geometry.DirectionLTR
			if tc.rtl {
				direction = geometry.DirectionRTL
			}
			spacing := expansionOf(tc.text, tc.method, tc.expansion, direction)
			result := oneRunResult(tc.text, tc.rtl, language.Latin)
			if last := result.ApplyExpansion(tc.method, spacing, 0); last != tc.last {
				t.Errorf("after the last cluster %v, want %v", last, tc.last)
			}
			if spacing.HasExpansion() {
				t.Errorf("%d opportunities left", spacing.ExpansionOpportunityCount())
			}
			var before, after, offsets []float64
			total := 0.0
			for _, c := range result.Clusters() {
				before, after = append(before, c.SpacingBefore), append(after, c.Spacing)
				if c.Advance != 10+c.SpacingBefore+c.Spacing {
					t.Errorf("advance %v of %+v", c.Advance, c)
				}
				total += c.Advance
			}
			for _, g := range result.Runs[0].Glyphs {
				offsets = append(offsets, g.OffsetX)
			}
			if tc.rtl {
				slices.Reverse(offsets)
			}
			if !slices.Equal(before, tc.before) || !slices.Equal(after, tc.after) || !slices.Equal(offsets, tc.before) {
				t.Errorf("before %v, after %v, offsets %v; want %v, %v and offsets as before", before, after, offsets, tc.before, tc.after)
			}
			if result.Width != total || result.Runs[0].Width != total {
				t.Errorf("width %v, run %v, want %v", result.Width, result.Runs[0].Width, total)
			}
			checkConsistency(t, result)
		})
	}
}

// ShapeResult::ApplyLeadingExpansion and ApplyTrailingExpansion add to what is
// there, at the left and the right whatever the direction.
func TestApplyLeadingAndTrailingExpansion(t *testing.T) {
	for _, rtl := range []bool{false, true} {
		result := oneRunResult("abc", rtl, language.Latin)
		result.ApplyLeadingExpansion(4)
		result.ApplyLeadingExpansion(1)
		result.ApplyLeadingExpansion(-1)
		result.ApplyTrailingExpansion(7)
		glyphs := result.Runs[0].Glyphs
		if glyphs[0].Advance != 15 || glyphs[0].OffsetX != 5 || glyphs[1].Advance != 10 || glyphs[2].Advance != 17 || glyphs[2].OffsetX != 0 {
			t.Errorf("rtl %v: got %+v", rtl, glyphs)
		}
		if result.Width != 42 || result.Runs[0].Width != 42 {
			t.Errorf("rtl %v: width %v, run %v, want 42", rtl, result.Width, result.Runs[0].Width)
		}
	}
}

// ShapeResult::CreateForTabulationCharacters: the leftmost tab goes to its stop.
func TestCreateForTabulationCharacters(t *testing.T) {
	space := oneRunResult(" ", false, language.Common)
	for _, tc := range []struct {
		direction geometry.Direction
		want      []float64 // of each tab
	}{
		{geometry.DirectionLTR, []float64{30, 80, 80}},
		{geometry.DirectionRTL, []float64{80, 80, 30}},
	} {
		result := CreateForTabulationCharacters(space, tc.direction, 30, 80, 5, 3)
		checkConsistency(t, result)
		var got []float64
		for i, c := range result.Clusters() {
			if c.Start != 5+i || c.End != 6+i {
				t.Errorf("cluster %+v, want the tab at %d", c, 5+i)
			}
			got = append(got, c.Advance)
		}
		if !slices.Equal(got, tc.want) || result.Width != 190 || result.StartIndex() != 5 || result.EndIndex() != 8 {
			t.Errorf("direction %v: advances %v of %v, text %d to %d; want %v of 190, 5 to 8", tc.direction, got, result.Width, result.StartIndex(), result.EndIndex(), tc.want)
		}
	}
}
