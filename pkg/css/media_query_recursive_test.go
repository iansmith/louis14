package css

import "testing"

// TestMediaConditionNesting covers nested media conditions (CSS Media
// Queries 4 §3.1), which ConditionalParser::ConsumeCondition parses into a
// ConditionalExpNode tree
// (third_party/blink/renderer/core/css/parser/conditional_parser.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The cases are those of WPT
// mediaqueries/negation-001.html:
//   - @media not (monochrome)       → condition-level not (not type-level)
//   - @media (not (monochrome))     → condition-level not inside parens
//   - @media not (not (color))      → double negation
//   - @media not ((unknown) or (monochrome)) → or + outer not
func TestMediaConditionNesting(t *testing.T) {
	const vw, vh = 800.0, 600.0

	cases := []struct {
		name string
		mq   string
		want KleeneValue
	}{
		// negation-001 .test2: @media not (monochrome)
		// Our renderer is not monochrome → monochrome = False → not False = True.
		{
			name: "not (monochrome) → True (non-monochrome renderer)",
			mq:   "@media not (monochrome)",
			want: KleeneTrue,
		},

		// negation-001 .test3: @media (not (monochrome))
		// Same semantics as above but the not is wrapped in an extra paren level.
		{
			name: "(not (monochrome)) → True",
			mq:   "@media (not (monochrome))",
			want: KleeneTrue,
		},

		// negation-001 .test4: @media not (not (color))
		// Our renderer has color → color = True → not True = False → not False = True.
		{
			name: "not (not (color)) → True (double negation of True)",
			mq:   "@media not (not (color))",
			want: KleeneTrue,
		},

		// negation-001 .test5 gating: @media not ((unknown) or (monochrome))
		// unknown = Unknown; monochrome = False.
		// (unknown) or (monochrome) → Unknown ∨ False = Unknown.
		// not Unknown = Unknown → rule does NOT apply → .test5 stays green.
		// (The CSS sets .test5 green first, then gates red on this query.)
		{
			name: "not ((unknown) or (monochrome)) → Unknown",
			mq:   "@media not ((unknown) or (monochrome))",
			want: KleeneUnknown,
		},

		// Extra: pure or in conditions
		// (min-width:0px) or (color) → True ∨ True = True
		{
			name: "(min-width:0px) or (color) → True",
			mq:   "@media (min-width:0px) or (color)",
			want: KleeneTrue,
		},

		// Extra: not (color) → not True = False
		{
			name: "not (color) → False",
			mq:   "@media not (color)",
			want: KleeneFalse,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := evalMediaQueryText(t, c.mq[len("@media"):], vw, vh); got != c.want {
				t.Fatalf("%s evaluates to %v, want %v", c.mq, got, c.want)
			}
		})
	}
}
