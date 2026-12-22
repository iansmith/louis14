package layout

import (
	"slices"
	"strings"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// Where a run of U+3000 after "XX " goes when it does not fit, with every
// want measured in Chrome 158 (Ahem, a character is 1 wide, I stands for
// U+3000).
//
// Without hyphenation ShapingLineBreaker::ShapeLine ends the text before the
// spaces, LineBreaker::HandleTrailingSpaces skips the one collapsible space
// and the line is done: the run starts the next line. With it, a break
// opportunity is the one Hyphenate returns, which has no
// non_hangable_run_end: the text keeps its space if that fits, and
// HandleTrailingSpaces finds the U+3000, which hangs
// (platform/fonts/shaping/shaping_line_breaker.cc:142-171, :173-209 and
// :385-431; core/layout/inline/line_breaker.cc:2426-2533, both @ a9f50e52).
func TestIdeographicSpacesAfterCollapsibleSpace(t *testing.T) {
	const run = "XX IIIIII XX"
	hangs, ownLine := []string{"XX IIIIII ", "XX"}, []string{"XX ", "IIIIII ", "XX"}
	for _, c := range []struct {
		hyphens, lang, whiteSpace string
		content                   string
		width                     float64
		want                      []string
	}{
		{"auto", "en", "normal", run, 4, hangs},
		{"auto", "en", "normal", run, 3, hangs},
		{"auto", "EN-au", "normal", run, 4, hangs},
		// "XX " with its space does not fit.
		{"auto", "en", "normal", run, 2.5, ownLine},
		{"auto", "en", "normal", run, 2, ownLine},
		{"auto", "en", "normal", "XXXX II XX", 2, []string{"XXXX ", "II ", "XX"}},
		{"auto", "en", "normal", "X XX III XX", 4, []string{"X XX ", "III ", "XX"}},
		{"auto", "en", "normal", "X XX III XX", 5, []string{"X XX III ", "XX"}},
		// One collapsible space after the run ends the line.
		{"auto", "en", "normal", "XX I XX", 4, []string{"XX I ", "XX"}},
		{"auto", "en", "normal", "XX I II XX", 4, []string{"XX I ", "II ", "XX"}},
		{"auto", "en", "normal", "XXI I XX", 3, []string{"XXI ", "I ", "XX"}},
		// The run hangs without the text no break is allowed before.
		{"auto", "en", "normal", "XX II!XX", 4, []string{"XX II", "!XX"}},
		// No dictionary, no hyphenation.
		{"auto", "", "normal", run, 4, ownLine},
		{"auto", "xx", "normal", run, 4, ownLine},
		{"auto", "en", "normal", "mention", 5, []string{"men", "tion"}},
		{"auto", "", "normal", "mention", 5, []string{"mention"}},
		{"manual", "en", "normal", run, 4, ownLine},
		{"none", "en", "normal", run, 4, ownLine},
		{"manual", "en", "normal", "XX II!XX", 4, []string{"XX ", "II!XX"}},
		// Preserved spaces are not skipped: they hang with the run, which
		// needs no hyphenation then.
		{"manual", "en", "pre-wrap", run, 4, hangs},
		{"manual", "en", "pre-wrap", run, 2, hangs},
		{"manual", "en", "pre-wrap", "XX  III  XX", 4, []string{"XX  III  ", "XX"}},
		{"auto", "en", "pre-wrap", "XX I I XX", 2, []string{"XX I I ", "XX"}},
	} {
		div := makeNode("div", makeTextNode(strings.ReplaceAll(c.content, "I", "\u3000")))
		style := makeStyle("display", "block", "font-family", "Ahem", "font-size", "10px",
			"white-space", c.whiteSpace, "hyphens", c.hyphens)
		if c.lang != "" {
			style.Set("-webkit-locale", `"`+c.lang+`"`)
		}
		ends, content := lineEndsForTest(t, div, map[*html.Node]*css.Style{div: style}, c.width*10)
		var got []string
		start := 0
		for _, end := range ends {
			got = append(got, strings.ReplaceAll(content[start:end], "\u3000", "I"))
			start = end
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q, hyphens: %s, lang=%q, white-space: %s, width %v: lines %q, want %q",
				c.content, c.hyphens, c.lang, c.whiteSpace, c.width, got, c.want)
		}
	}
}
