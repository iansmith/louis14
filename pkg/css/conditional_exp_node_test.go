package css

import "testing"

// TestKleeneValue covers KleeneNot, KleeneOr and KleeneAnd (kleene_value.h
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): three-valued logic.
func TestKleeneValue(t *testing.T) {
	T, F, U := KleeneTrue, KleeneFalse, KleeneUnknown
	for _, c := range []struct{ a, want KleeneValue }{{T, F}, {F, T}, {U, U}} {
		if got := KleeneNot(c.a); got != c.want {
			t.Errorf("KleeneNot(%v) = %v, want %v", c.a, got, c.want)
		}
	}
	for _, c := range []struct{ a, b, and, or KleeneValue }{
		{T, T, T, T}, {T, F, F, T}, {T, U, U, T},
		{F, T, F, T}, {F, F, F, F}, {F, U, F, U},
		{U, T, U, T}, {U, F, F, U}, {U, U, U, U},
	} {
		if got := KleeneAnd(c.a, c.b); got != c.and {
			t.Errorf("KleeneAnd(%v, %v) = %v, want %v", c.a, c.b, got, c.and)
		}
		if got := KleeneOr(c.a, c.b); got != c.or {
			t.Errorf("KleeneOr(%v, %v) = %v, want %v", c.a, c.b, got, c.or)
		}
	}
}

// countingVisitor answers every feature with value and counts the features
// it was asked about.
type countingVisitor struct {
	value KleeneValue
	asked int
}

func (v *countingVisitor) EvaluateMediaQueryFeatureExpNode(*MediaQueryFeatureExpNode) KleeneValue {
	v.asked++
	return v.value
}

// TestConditionalExpNode covers the ConditionalExpNode tree
// (conditional_exp_node.cc @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// constructors that propagate a failed operand, short-circuit evaluation
// and serialization.
func TestConditionalExpNode(t *testing.T) {
	leaf := func() ConditionalExpNode {
		return &MediaQueryFeatureExpNode{exp: newMediaQueryExp(colorMediaFeature, MediaQueryExpBounds{})}
	}

	if conditionalExpNodeNot(nil) != nil || conditionalExpNodeNested(nil) != nil ||
		conditionalExpNodeAnd(leaf(), nil) != nil || conditionalExpNodeAnd(nil, leaf()) != nil ||
		conditionalExpNodeOr(leaf(), nil) != nil || conditionalExpNodeOr(nil, leaf()) != nil {
		t.Errorf("a node with a nil operand must be nil")
	}

	and := conditionalExpNodeAnd(leaf(), leaf())
	or := conditionalExpNodeOr(leaf(), leaf())
	cases := []struct {
		name  string
		node  ConditionalExpNode
		value KleeneValue
		want  KleeneValue
		asked int
	}{
		{"and of true", and, KleeneTrue, KleeneTrue, 2},
		{"and stops at false", and, KleeneFalse, KleeneFalse, 1},
		{"and of unknown", and, KleeneUnknown, KleeneUnknown, 2},
		{"or stops at true", or, KleeneTrue, KleeneTrue, 1},
		{"or of false", or, KleeneFalse, KleeneFalse, 2},
		{"or of unknown", or, KleeneUnknown, KleeneUnknown, 2},
		{"not", conditionalExpNodeNot(leaf()), KleeneTrue, KleeneFalse, 1},
		{"not unknown", conditionalExpNodeNot(leaf()), KleeneUnknown, KleeneUnknown, 1},
		{"nested", conditionalExpNodeNested(leaf()), KleeneFalse, KleeneFalse, 1},
		{"general-enclosed", &ConditionalExpNodeUnknown{text: "(x)"}, KleeneTrue, KleeneUnknown, 0},
	}
	for _, c := range cases {
		visitor := &countingVisitor{value: c.value}
		if got := c.node.Evaluate(visitor); got != c.want || visitor.asked != c.asked {
			t.Errorf("%s: value %v after %d features, want %v after %d", c.name, got, visitor.asked, c.want, c.asked)
		}
	}

	tree := conditionalExpNodeNot(conditionalExpNodeNested(conditionalExpNodeOr(
		conditionalExpNodeNested(leaf()), &ConditionalExpNodeUnknown{text: "foo(bar)"})))
	if got, want := serializeConditionalExpNode(tree), "not ((color) or foo(bar))"; got != want {
		t.Errorf("serialization = %q, want %q", got, want)
	}
}
