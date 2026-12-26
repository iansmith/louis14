package layout

import (
	"sync"
	"testing"
)

// The wants of hyphens: auto were not measured in Chrome 159, which has no
// dictionaries on the machine that measures the other cases: they are the
// places of Chromium's patterns, which pkg/text tests, at the ends
// shapeLineWithHyphenation and handleTextForFastMinContent choose among them.
// Their comments cite the Blink code they mirror.
const hyphensAuto = "hyphens:auto;"

// The lines of css-text/hyphens/hyphenate-limit-chars-001, 1ch wide: the value
// is the word, before the hyphen and after it, where SetLimits takes before,
// after and word.
func TestHyphenateLimitChars(t *testing.T) {
	const (
		threeParts = "10x30 |0:@0ex~ |10:@0am~ |20:@0ple"
		examPle    = "10x20 |0:@0exam~ |10:@0ple"
		whole      = "10x10 |0:@0example"
	)
	limits := func(value, want string) linePositionCase {
		return linePositionCase{"10px", hyphensAuto + "hyphenate-limit-chars:" + value, "example", want}
	}
	checkLinePositions(t, []linePositionCase{
		limits("auto", threeParts),
		limits("8", whole),
		limits("auto 2 2", threeParts),
		limits("auto 3 2", examPle),
		limits("auto 4 2", examPle),
		limits("auto 5 2", whole),
		limits("auto 2 3", threeParts),
		limits("auto 2 4", "10x20 |0:@0ex~ |10:@0ample"),
		limits("auto 3 4", whole),
		// A "before" with no "after" is both.
		limits("auto 3", examPle),
	})
}

func TestHyphensAutoUsesTheDictionaries(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		// What is left of a word on the next line is a word of its own.
		{"60px", hyphensAuto, "implementation", "60x30 |0:@0imple~ |10:@0menta~ |20:@0tion"},
		{"40px", hyphensAuto, "regulation", "40x30 |0:@0reg~ |10:@0ula~ |20:@0tion"},
		{"90px", hyphensAuto, "XX regulation XX", "90x20 |0:@0XX@30regu~ |10:@0lation@70XX"},
		// A capitalized word is left whole in English.
		{"40px", hyphensAuto, "Regulation", "40x10 |0:@0Regulation"},
		// The places are bytes of the word, behind a character of two.
		{"40px", hyphensAuto, "«example»", "40x30 |0:@0«ex~ |10:@0am~ |20:@0ple»"},
		// An item is broken before its end only, so not at a place there
		// (css-text/hyphens/hyphens-span-002, which Chrome fails).
		{"60px", hyphensAuto, "highway", "60x20 |0:@0high~ |10:@0way"},
		{"60px", hyphensAuto, "high<span>way</span>", "60x10 |0:@0highway"},
		{"60px", hyphensAuto, "<span>highwa</span>y", "60x20 |0:@0high~ |10:@0way"},
	})
	// A capitalized word is hyphenated in German.
	checkLinePositionsInLang(t, "de-DE", []linePositionCase{
		{"70px", hyphensAuto, "Donaudampfschifffahrt", "70x40 |0:@0Donau~ |10:@0dampf~ |20:@0schiff~ |30:@0fahrt"},
		{"50px", hyphensAuto, "Bächlein", "50x20 |0:@0Bäch~ |10:@0lein"},
	})
	// A language with no dictionary.
	checkLinePositionsInLang(t, "ja", []linePositionCase{
		{"40px", hyphensAuto, "regulation", "40x10 |0:@0regulation"},
	})
}

func TestMinContentOfHyphensAuto(t *testing.T) {
	checkLinePositions(t, []linePositionCase{
		{"min-content", hyphensAuto, "example", "30x30 |0:@0ex~ |10:@0am~ |20:@0ple"},
		{"min-content", hyphensAuto + "hyphenate-limit-chars:auto 3 2", "example", "50x20 |0:@0exam~ |10:@0ple"},
		{"min-content", hyphensAuto + "hyphenate-limit-chars:auto 5 2", "example", "70x10 |0:@0example"},
		{"min-content", hyphensAuto, "Example", "70x10 |0:@0Example"},
		// With something on the line already, or an indent, the line ends at
		// the first place.
		{"min-content", hyphensAuto, "X<span>example</span>", "40x30 |0:@0Xex~ |10:@0am~ |20:@0ple"},
		{"min-content", hyphensAuto + "text-indent:10px", "example", "40x30 |0:@10ex~ |10:@0am~ |20:@0ple"},
	})
	checkLinePositionsInLang(t, "de", []linePositionCase{
		{"min-content", hyphensAuto, "Donaudampfschifffahrt", "70x40 |0:@0Donau~ |10:@0dampf~ |20:@0schiff~ |30:@0fahrt"},
	})
}

// Each style of a paragraph has its own limits, and pages that are laid out at
// the same time do not change each other's. Run with -race too.
func TestHyphenationLimitsBelongToTheirStyle(t *testing.T) {
	cases := []linePositionCase{
		{"10px", hyphensAuto, `example <span style="hyphenate-limit-chars:auto 5 2">example</span> example`,
			"10x70 |0:@0ex~ |10:@0am~ |20:@0ple |30:@0example |40:@0ex~ |50:@0am~ |60:@0ple"},
		{"10px", hyphensAuto + "hyphenate-limit-chars:auto 3 2", "example", "10x20 |0:@0exam~ |10:@0ple"},
		{"10px", hyphensAuto, "example", "10x30 |0:@0ex~ |10:@0am~ |20:@0ple"},
	}
	checkLinePositions(t, cases)
	var wg sync.WaitGroup
	for range 4 {
		for _, c := range cases {
			wg.Go(func() { checkLinePositions(t, []linePositionCase{c}) })
		}
	}
	wg.Wait()
}
