package css

import "testing"

// TestMediaQueryKleene covers the three-valued (true / false / unknown)
// value of a media query: MediaQueryEvaluator::Eval(const MediaQuery&) with
// ApplyRestrictor (third_party/blink/renderer/core/css/media_query_evaluator.cc
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// These cases drive the WPT at-media-001 / 002 / 003 reftests in
// pkg/visualtest/testdata/wpt-css3/css-conditional/.
func TestMediaQueryKleene(t *testing.T) {
	cases := []struct {
		name string
		mq   string
		want KleeneValue
	}{
		// at-media-001 cases
		{"@media all", "@media all", KleeneTrue},
		{"@media not unknown", "@media not unknown", KleeneTrue},

		// at-media-002 cases
		{"@media not all", "@media not all", KleeneFalse},
		{"@media unknown", "@media unknown", KleeneFalse},
		{"@media (unknown)", "@media (unknown)", KleeneUnknown},
		{"@media not (unknown)", "@media not (unknown)", KleeneUnknown},

		// at-media-003 sanity: empty @media (just `@media { ... }`) matches.
		{"@media (empty)", "@media", KleeneTrue},

		// Misc supported types
		{"@media screen", "@media screen", KleeneTrue},
		{"@media print", "@media print", KleeneFalse},
		{"@media not print", "@media not print", KleeneTrue},
		{"@media not screen", "@media not screen", KleeneFalse},
		{"@media only screen", "@media only screen", KleeneTrue},
	}

	const vw, vh = 800.0, 600.0
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := evalMediaQueryText(t, c.mq[len("@media"):], vw, vh); got != c.want {
				t.Fatalf("%s evaluates to %v, want %v", c.mq, got, c.want)
			}
		})
	}
}

// TestMediaQueryFeatureKleene covers the Kleene combination of feature
// conditions with `and` plus a media type prefix.
func TestMediaQueryFeatureKleene(t *testing.T) {
	cases := []struct {
		name string
		mq   string
		want KleeneValue
	}{
		// True ∧ Unknown = Unknown
		{"screen and (min-width:1px) and (unknown)", "@media screen and (min-width:1px) and (unknown)", KleeneUnknown},
		// False ∧ Unknown = False (False absorbs)
		{"screen and (min-width:99999px) and (unknown)", "@media screen and (min-width:99999px) and (unknown)", KleeneFalse},
		// True ∧ True = True
		{"screen and (min-width:1px)", "@media screen and (min-width:1px)", KleeneTrue},
		// not (True ∧ Unknown) = not Unknown = Unknown
		{"not screen and (min-width:1px) and (unknown)", "@media not screen and (min-width:1px) and (unknown)", KleeneUnknown},
	}

	const vw, vh = 800.0, 600.0
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := evalMediaQueryText(t, c.mq[len("@media"):], vw, vh); got != c.want {
				t.Fatalf("%s evaluates to %v, want %v", c.mq, got, c.want)
			}
		})
	}
}
