package css

import "strings"

// ConditionalExpNodeVisitor is blink::ConditionalExpNodeVisitor
// (third_party/blink/renderer/core/css/conditional_exp_node.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the evaluation handler for the
// leaves of an expression tree. Blink's default for every leaf is
// kUnknown; here the one leaf a visitor chooses is the media feature, so
// the visitor is that one function. An unknown leaf
// (ConditionalExpNodeUnknown) is always kUnknown: no Blink visitor
// overrides EvaluateUnknown for media queries.
//
// Not ported: EvaluateNavigationExpNode, EvaluateMediaQuerySet and
// EnterFunction, whose nodes (@navigation, if(), container functions)
// louis14 does not parse.
type ConditionalExpNodeVisitor interface {
	EvaluateMediaQueryFeatureExpNode(node *MediaQueryFeatureExpNode) KleeneValue
}

// ConditionalExpNode is blink::ConditionalExpNode
// (conditional_exp_node.h): a node of the expression tree of a
// conditional query such as a media query.
type ConditionalExpNode interface {
	// Evaluate evaluates this expression and its descendants; visitor is
	// invoked on the leaves.
	Evaluate(visitor ConditionalExpNodeVisitor) KleeneValue
	// SerializeTo appends the expression's serialization.
	SerializeTo(builder *strings.Builder)
}

// serializeConditionalExpNode mirrors ConditionalExpNode::Serialize
// (conditional_exp_node.cc:11-15).
func serializeConditionalExpNode(node ConditionalExpNode) string {
	var builder strings.Builder
	node.SerializeTo(&builder)
	return builder.String()
}

// ConditionalExpNodeNot is blink::ConditionalExpNodeNot
// (conditional_exp_node.h).
type ConditionalExpNodeNot struct{ operand ConditionalExpNode }

// ConditionalExpNodeNested is blink::ConditionalExpNodeNested
// (conditional_exp_node.h): a parenthesized expression.
type ConditionalExpNodeNested struct{ operand ConditionalExpNode }

// ConditionalExpNodeAnd is blink::ConditionalExpNodeAnd
// (conditional_exp_node.h).
type ConditionalExpNodeAnd struct{ left, right ConditionalExpNode }

// ConditionalExpNodeOr is blink::ConditionalExpNodeOr
// (conditional_exp_node.h).
type ConditionalExpNodeOr struct{ left, right ConditionalExpNode }

// ConditionalExpNodeUnknown is blink::ConditionalExpNodeUnknown
// (conditional_exp_node.h): a <general-enclosed>, kept as its text.
type ConditionalExpNodeUnknown struct{ text string }

// The constructors below mirror ConditionalExpNode::Not / Nested / And / Or
// (conditional_exp_node.cc): each is nil when an operand is nil, so a
// failed sub-parse makes the whole expression fail.

func conditionalExpNodeNot(operand ConditionalExpNode) ConditionalExpNode {
	if operand == nil {
		return nil
	}
	return &ConditionalExpNodeNot{operand}
}

func conditionalExpNodeNested(operand ConditionalExpNode) ConditionalExpNode {
	if operand == nil {
		return nil
	}
	return &ConditionalExpNodeNested{operand}
}

func conditionalExpNodeAnd(left, right ConditionalExpNode) ConditionalExpNode {
	if left == nil || right == nil {
		return nil
	}
	return &ConditionalExpNodeAnd{left, right}
}

func conditionalExpNodeOr(left, right ConditionalExpNode) ConditionalExpNode {
	if left == nil || right == nil {
		return nil
	}
	return &ConditionalExpNodeOr{left, right}
}

// Evaluate mirrors ConditionalExpNodeNot::Evaluate
// (conditional_exp_node.cc).
func (n *ConditionalExpNodeNot) Evaluate(visitor ConditionalExpNodeVisitor) KleeneValue {
	return KleeneNot(n.operand.Evaluate(visitor))
}

// SerializeTo mirrors ConditionalExpNodeNot::SerializeTo (:111-114).
func (n *ConditionalExpNodeNot) SerializeTo(builder *strings.Builder) {
	builder.WriteString("not ")
	n.operand.SerializeTo(builder)
}

// Evaluate mirrors ConditionalExpNodeUnary::Evaluate (:61-64).
func (n *ConditionalExpNodeNested) Evaluate(visitor ConditionalExpNodeVisitor) KleeneValue {
	return n.operand.Evaluate(visitor)
}

// SerializeTo mirrors ConditionalExpNodeNested::SerializeTo (:116-120).
func (n *ConditionalExpNodeNested) SerializeTo(builder *strings.Builder) {
	builder.WriteString("(")
	n.operand.SerializeTo(builder)
	builder.WriteString(")")
}

// Evaluate mirrors ConditionalExpNodeAnd::Evaluate (:72-80): a false left
// operand short-circuits.
func (n *ConditionalExpNodeAnd) Evaluate(visitor ConditionalExpNodeVisitor) KleeneValue {
	left := n.left.Evaluate(visitor)
	if left == KleeneFalse {
		return left
	}
	return KleeneAnd(left, n.right.Evaluate(visitor))
}

// SerializeTo mirrors ConditionalExpNodeAnd::SerializeTo (:82-86).
func (n *ConditionalExpNodeAnd) SerializeTo(builder *strings.Builder) {
	n.left.SerializeTo(builder)
	builder.WriteString(" and ")
	n.right.SerializeTo(builder)
}

// Evaluate mirrors ConditionalExpNodeOr::Evaluate (:88-96): a true left
// operand short-circuits.
func (n *ConditionalExpNodeOr) Evaluate(visitor ConditionalExpNodeVisitor) KleeneValue {
	left := n.left.Evaluate(visitor)
	if left == KleeneTrue {
		return left
	}
	return KleeneOr(left, n.right.Evaluate(visitor))
}

// SerializeTo mirrors ConditionalExpNodeOr::SerializeTo (:98-102).
func (n *ConditionalExpNodeOr) SerializeTo(builder *strings.Builder) {
	n.left.SerializeTo(builder)
	builder.WriteString(" or ")
	n.right.SerializeTo(builder)
}

// Evaluate mirrors ConditionalExpNodeUnknown::Evaluate (:135-138), with
// the default ConditionalExpNodeVisitor::EvaluateUnknown: kUnknown.
func (n *ConditionalExpNodeUnknown) Evaluate(ConditionalExpNodeVisitor) KleeneValue {
	return KleeneUnknown
}

// SerializeTo mirrors ConditionalExpNodeUnknown::SerializeTo (:140-142).
func (n *ConditionalExpNodeUnknown) SerializeTo(builder *strings.Builder) {
	builder.WriteString(n.text)
}
