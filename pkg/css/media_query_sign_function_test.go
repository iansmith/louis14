package css

import "testing"

// TestMediaQuerySignFunction covers WPT
// mediaqueries/mq-calc-sign-function-001..005 (LOU-227). Each wraps a
// calc() containing sign() inside a media feature, through the range syntax
// (`width > calc(...)`, `aspect-ratio > <ratio>`) or the colon form
// (`grid: calc(...)`), at the WPT default 800x600 viewport with the initial
// 16px font size (1rem = 16px in a media query, Media Queries 4 §1.3).
// The value is a math function MediaQueryExpValue::Consume takes by its
// type (third_party/blink/renderer/core/css/media_query_exp.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// sign(0)=0, sign(>0)=+1, sign(<0)=-1 (CSS Values 4 §10.7.3 sign()).
func TestMediaQuerySignFunction(t *testing.T) {
	const vw, vh = 800.0, 600.0

	cases := []struct {
		name string
		mq   string
		want KleeneValue
	}{
		// 001: width > calc(1px * (1 + sign(16px - 1rem)))
		// sign(16-16)=0 → 1px*(1+0)=1px → 800 > 1 → True.
		{
			name: "001 width > calc with sign(0) → True",
			mq:   "@media (width > calc(1px * (1 + sign(16px - 1rem))))",
			want: KleeneTrue,
		},
		// 002: width > calc(-1px * sign(15px - 1rem))
		// sign(15-16)=-1 → -1px*-1=1px → 800 > 1 → True.
		{
			name: "002 width > calc with sign(<0) → True",
			mq:   "@media (width > calc(-1px * sign(15px - 1rem)))",
			want: KleeneTrue,
		},
		// 003: screen and (aspect-ratio > calc(sign(17px-1rem)*59) / calc(79*sign(17px-1rem)))
		// sign(17-16)=+1 → 59/79. 800/600 = 4/3 ≈ 1.333 > 0.747 → True.
		{
			name: "003 aspect-ratio > calc-ratio with sign(>0) → True",
			mq:   "@media screen and (aspect-ratio > calc(sign(17px - 1rem) * 59) / calc(79 * sign(17px - 1rem)))",
			want: KleeneTrue,
		},
		// 004: resolution > calc(-1dppx * sign(17px - 1rem))
		// sign(17-16)=+1 → -1dppx*1 = -1dppx. Our resolution (96dpi = 1dppx)
		// > -1dppx → True.
		{
			name: "004 resolution > calc(negative dppx) → True",
			mq:   "@media (resolution > calc(-1dppx * sign(17px - 1rem)))",
			want: KleeneTrue,
		},
		// 005: grid: calc(2 * sign(16px - 1rem))
		// sign(16-16)=0 → 2*0=0 → grid: 0 → True (bitmap display has 0 grid bits).
		{
			name: "005 grid: calc evaluating to 0 → True",
			mq:   "@media (grid: calc(2 * sign(16px - 1rem)))",
			want: KleeneTrue,
		},
		// 006 (already passing — regression guard): grid: calc(2 * sign(17px-1rem))
		// sign(17-16)=+1 → 2*1=2 → grid: 2 → False (must NOT match; test wants
		// the green default preserved).
		{
			name: "006 grid: calc evaluating to non-zero → False",
			mq:   "@media (grid: calc(2 * sign(17px - 1rem)))",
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

// TestEvalMathFunctionSign is the Phase-0 RED unit spec for the sign() and
// abs() math primitives that LOU-227 adds to the calc() atom evaluator.
// Mirrors Blink's CSSMathExpressionNode::ParseMathFunction kSign/kAbs arms
// and CSSMathExpressionOperation::Evaluate in
// third_party/blink/renderer/core/css/css_math_expression_node.cc @
// 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
func TestEvalMathFunctionSign(t *testing.T) {
	ctx := calcContext{fontSize: 16, chScale: 0.5}

	cases := []struct {
		expr string
		want float64
	}{
		{"calc(sign(5px))", 1},
		{"calc(sign(-5px))", -1},
		{"calc(sign(0px))", 0},
		{"calc(sign(16px - 1rem))", 0},  // 16 - 16 = 0
		{"calc(sign(17px - 1rem))", 1},  // 17 - 16 > 0
		{"calc(sign(15px - 1rem))", -1}, // 15 - 16 < 0
		{"calc(abs(-5px))", 5},
		{"calc(abs(5px))", 5},
		{"calc(2 * sign(16px - 1rem))", 0},
		{"calc(-1px * sign(15px - 1rem))", 1},
		{"calc(1px * (1 + sign(16px - 1rem)))", 1},
	}

	for _, c := range cases {
		t.Run(c.expr, func(t *testing.T) {
			got, ok := EvalMathFunction(c.expr, ctx)
			if !ok {
				t.Fatalf("EvalMathFunction(%q) returned ok=false, want %v", c.expr, c.want)
			}
			if got != c.want {
				t.Fatalf("EvalMathFunction(%q) = %v, want %v", c.expr, got, c.want)
			}
		})
	}
}
