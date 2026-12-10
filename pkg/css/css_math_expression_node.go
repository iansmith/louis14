package css

import "math"

// CalculationResultCategory is blink::CalculationResultCategory
// (third_party/blink/renderer/core/css/css_math_expression_node.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the type of a math
// expression. The order is Blink's: the values index kAddSubtractResult.
type CalculationResultCategory int

const (
	CalcNumber CalculationResultCategory = iota
	CalcLength
	CalcPercent
	CalcLengthFunction
	CalcIntermediate
	CalcAngle
	CalcTime
	CalcFrequency
	CalcResolution
	CalcIdent
	CalcPercentAngle
	CalcOther
)

// addSubtractResult is blink::kAddSubtractResult
// (css_math_expression_node.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the category of the sum or
// difference of two categories.
var addSubtractResult = [CalcOther][CalcOther]CalculationResultCategory{
	CalcNumber:         {CalcNumber, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcLength:         {CalcOther, CalcLength, CalcLengthFunction, CalcLengthFunction, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcPercent:        {CalcOther, CalcLengthFunction, CalcPercent, CalcLengthFunction, CalcOther, CalcPercentAngle, CalcOther, CalcOther, CalcOther, CalcOther, CalcPercentAngle},
	CalcLengthFunction: {CalcOther, CalcLengthFunction, CalcLengthFunction, CalcLengthFunction, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcIntermediate:   {CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcAngle:          {CalcOther, CalcOther, CalcPercentAngle, CalcOther, CalcOther, CalcAngle, CalcOther, CalcOther, CalcOther, CalcOther, CalcPercentAngle},
	CalcTime:           {CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcTime, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcFrequency:      {CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcFrequency, CalcOther, CalcOther, CalcOther},
	CalcResolution:     {CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcResolution, CalcOther, CalcOther},
	CalcIdent:          {CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther, CalcOther},
	CalcPercentAngle:   {CalcOther, CalcOther, CalcPercentAngle, CalcOther, CalcOther, CalcPercentAngle, CalcOther, CalcOther, CalcOther, CalcOther, CalcPercentAngle},
}

// addSubtractCategory is kAddSubtractResult[left][right], with CalcOther
// for a CalcOther operand, which the table has no row for.
func addSubtractCategory(left, right CalculationResultCategory) CalculationResultCategory {
	if left == CalcOther || right == CalcOther {
		return CalcOther
	}
	return addSubtractResult[left][right]
}

// kMaxExpressionDepth is blink::kMaxExpressionDepth
// (css_math_expression_node.h:61): how deep a math expression may nest.
const kMaxExpressionDepth = 100

// CSSMathExpressionNode is blink::CSSMathExpressionNode
// (css_math_expression_node.h:182 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a node of a math function's
// expression tree. louis14 has two of Blink's node classes, the numeric
// literal and the operation.
type CSSMathExpressionNode interface {
	// Category mirrors CSSMathExpressionNode::Category.
	Category() CalculationResultCategory
	// GetValueIfKnown mirrors CSSMathExpressionNode::GetValueIfKnown, which
	// both node classes define as ComputeValueInCanonicalUnit() with no
	// length resolver: the value in its canonical unit, when no operand is
	// a relative length.
	GetValueIfKnown() (float64, bool)
	// ComputeValueInCanonicalUnit mirrors
	// CSSMathExpressionNode::ComputeValueInCanonicalUnit(const
	// CSSLengthResolver&): the value in its canonical unit, with relative
	// lengths resolved by lengthResolver. It has no value for an expression
	// with no canonical unit, such as a mix of a length and a percentage.
	ComputeValueInCanonicalUnit(lengthResolver calcContext) (float64, bool)
}

// CSSMathExpressionNumericLiteral is blink::CSSMathExpressionNumericLiteral
// (css_math_expression_node.h:382): a number, percentage or dimension.
type CSSMathExpressionNumericLiteral struct {
	value    *CSSNumericLiteralValue
	category CalculationResultCategory
}

// unitCategory mirrors blink::UnitCategory
// (css_math_expression_node.cc:75-160) for a lower-cased unit name: the
// calculation category of a literal with that unit. A unit louis14 does
// not know (unitTypeToUnitCategory) is CalcOther.
func unitCategory(unit string) CalculationResultCategory {
	switch {
	case unit == "":
		return CalcNumber
	case unit == "%":
		return CalcPercent
	}
	switch unitTypeToUnitCategory(unit) {
	case UnitCategoryLength:
		return CalcLength
	case UnitCategoryResolution:
		return CalcResolution
	}
	return CalcOther
}

// newCSSMathExpressionNumericLiteral mirrors
// CSSMathExpressionNumericLiteral::Create(double, UnitType).
func newCSSMathExpressionNumericLiteral(value float64, unit string) *CSSMathExpressionNumericLiteral {
	return &CSSMathExpressionNumericLiteral{
		value:    newCSSNumericLiteralValue(value, unit, false),
		category: unitCategory(unit),
	}
}

// Category mirrors CSSMathExpressionNode::Category.
func (n *CSSMathExpressionNumericLiteral) Category() CalculationResultCategory { return n.category }

// DoubleValue mirrors CSSMathExpressionNumericLiteral::DoubleValue
// (css_math_expression_node.cc:1396-1402): the number, in the literal's own
// unit.
func (n *CSSMathExpressionNumericLiteral) DoubleValue() float64 { return n.value.num }

// GetValueIfKnown mirrors
// CSSMathExpressionNumericLiteral::ComputeValueInCanonicalUnit()
// (css_math_expression_node.cc:1405-1425).
func (n *CSSMathExpressionNumericLiteral) GetValueIfKnown() (float64, bool) {
	switch n.category {
	case CalcNumber, CalcPercent:
		return n.value.num, true
	case CalcLength:
		if relativeLengthUnits[n.value.unit] {
			return 0, false
		}
		return n.value.GetValueIfKnown()
	case CalcResolution:
		return n.value.GetValueIfKnown()
	}
	return 0, false
}

// ComputeValueInCanonicalUnit mirrors
// CSSMathExpressionNumericLiteral::ComputeValueInCanonicalUnit(const
// CSSLengthResolver&) (css_math_expression_node.cc:1428-1431).
func (n *CSSMathExpressionNumericLiteral) ComputeValueInCanonicalUnit(lengthResolver calcContext) (float64, bool) {
	return n.value.ComputeValueInCanonicalUnit(lengthResolver), true
}

// CSSMathExpressionOperation is blink::CSSMathExpressionOperation
// (css_math_expression_node.h:643): an operator and its operands.
type CSSMathExpressionOperation struct {
	category CalculationResultCategory
	operands []CSSMathExpressionNode
	operator CSSMathOperator
}

// Category mirrors CSSMathExpressionNode::Category.
func (n *CSSMathExpressionOperation) Category() CalculationResultCategory { return n.category }

// hasCanonicalUnit mirrors blink::HasCanonicalUnit
// (css_math_expression_node.cc:3196-3201).
func hasCanonicalUnit(category CalculationResultCategory) bool {
	switch category {
	case CalcNumber, CalcLength, CalcPercent, CalcAngle, CalcTime, CalcFrequency, CalcResolution:
		return true
	}
	return false
}

// computeValueInCanonicalUnit is the body the two
// CSSMathExpressionOperation::ComputeValueInCanonicalUnit overloads share
// (css_math_expression_node.cc:3203-3219, :3221-3243): no value for a
// category with no canonical unit or when an operand has none, otherwise
// the operator applied to the operands' values.
func (n *CSSMathExpressionOperation) computeValueInCanonicalUnit(operandValue func(CSSMathExpressionNode) (float64, bool)) (float64, bool) {
	if n.category != CalcIntermediate && !hasCanonicalUnit(n.category) {
		return 0, false
	}
	doubleValues := make([]float64, 0, len(n.operands))
	for _, operand := range n.operands {
		value, ok := operandValue(operand)
		if !ok {
			return 0, false
		}
		doubleValues = append(doubleValues, value)
	}
	return evaluateOperator(doubleValues, n.operator), true
}

// GetValueIfKnown mirrors
// CSSMathExpressionOperation::ComputeValueInCanonicalUnit()
// (css_math_expression_node.cc:3203-3219).
func (n *CSSMathExpressionOperation) GetValueIfKnown() (float64, bool) {
	return n.computeValueInCanonicalUnit(CSSMathExpressionNode.GetValueIfKnown)
}

// ComputeValueInCanonicalUnit mirrors
// CSSMathExpressionOperation::ComputeValueInCanonicalUnit(const
// CSSLengthResolver&) (css_math_expression_node.cc:3221-3243).
func (n *CSSMathExpressionOperation) ComputeValueInCanonicalUnit(lengthResolver calcContext) (float64, bool) {
	return n.computeValueInCanonicalUnit(func(operand CSSMathExpressionNode) (float64, bool) {
		return operand.ComputeValueInCanonicalUnit(lengthResolver)
	})
}

// evaluateOperator mirrors CSSMathExpressionOperation::EvaluateOperator
// (css_math_expression_node.cc:3675-3844) for louis14's operators.
func evaluateOperator(operands []float64, op CSSMathOperator) float64 {
	// Any operation with at least one NaN argument produces NaN.
	for _, operand := range operands {
		if math.IsNaN(operand) {
			return operand
		}
	}
	switch op {
	case CSSMathOperatorAdd:
		return operands[0] + operands[1]
	case CSSMathOperatorSubtract:
		return operands[0] - operands[1]
	case CSSMathOperatorMultiply:
		return operands[0] * operands[1]
	case CSSMathOperatorDivide:
		return operands[0] / operands[1]
	case CSSMathOperatorInvert:
		return 1.0 / operands[0]
	case CSSMathOperatorMin:
		// Go's math.Min and math.Max order -0 below +0, which Blink's
		// std::min and std::max need signbit checks for.
		minimum := operands[0]
		for _, operand := range operands[1:] {
			minimum = math.Min(minimum, operand)
		}
		return minimum
	case CSSMathOperatorMax:
		maximum := operands[0]
		for _, operand := range operands[1:] {
			maximum = math.Max(maximum, operand)
		}
		return maximum
	case CSSMathOperatorClamp:
		// clamp(MIN, VAL, MAX) is max(MIN, min(VAL, MAX)).
		return math.Max(operands[0], math.Min(operands[1], operands[2]))
	case CSSMathOperatorAbs:
		return math.Abs(operands[0])
	case CSSMathOperatorSign:
		return evaluateSignFunction(operands[0])
	}
	return math.NaN()
}

// evaluateSignFunction mirrors blink::EvaluateSignFunction
// (third_party/blink/renderer/platform/geometry/math_functions.h:281-283).
func evaluateSignFunction(v float64) float64 {
	switch {
	case v == 0 || math.IsNaN(v):
		return v
	case v > 0:
		return 1
	}
	return -1
}

// determineCategory mirrors blink::DetermineCategory
// (css_math_expression_node.cc:1570-1604).
func determineCategory(leftSide, rightSide CSSMathExpressionNode, op CSSMathOperator) CalculationResultCategory {
	leftCategory, rightCategory := leftSide.Category(), rightSide.Category()
	if leftCategory == CalcOther || rightCategory == CalcOther {
		return CalcOther
	}

	switch op {
	case CSSMathOperatorAdd, CSSMathOperatorSubtract:
		return addSubtractCategory(leftCategory, rightCategory)
	case CSSMathOperatorMultiply:
		if leftCategory != CalcNumber && rightCategory != CalcNumber {
			return CalcOther
		}
		if leftCategory == CalcNumber {
			return rightCategory
		}
		return leftCategory
	case CSSMathOperatorDivide:
		if rightCategory != CalcNumber {
			return CalcOther
		}
		return leftCategory
	}
	return CalcOther
}

// determineComparisonCategory mirrors blink::DetermineComparisonCategory
// (css_math_expression_node.cc:1606-1629).
func determineComparisonCategory(operands []CSSMathExpressionNode) CalculationResultCategory {
	category := CalcOther
	for i, operand := range operands {
		if i == 0 {
			category = operand.Category()
		} else {
			category = addSubtractCategory(category, operand.Category())
		}
		if category == CalcOther {
			break
		}
	}
	return category
}

// createArithmeticOperation mirrors
// CSSMathExpressionOperation::CreateArithmeticOperation
// (css_math_expression_node.cc:1838-1875): nil for operands whose types do
// not combine, and a division written as a multiplication by the inverse.
//
// Not ported: CSSMathType, Blink's typed arithmetic (CSSTypedArithmetic is
// stable at this SHA), which also allows intermediate types such as
// `1px * 1px / 1px`. The category rule here is DetermineCategory's.
func createArithmeticOperation(leftSide, rightSide CSSMathExpressionNode, op CSSMathOperator) CSSMathExpressionNode {
	newCategory := determineCategory(leftSide, rightSide, op)
	if newCategory == CalcOther {
		return nil
	}
	// Convert (a / b) to (a * b') (where b' is an Invert node, i.e., 1/b),
	// except (1 / b) which becomes b'.
	if op == CSSMathOperatorDivide {
		invertedRightSide := createInvertFunction(rightSide)
		if literal, ok := leftSide.(*CSSMathExpressionNumericLiteral); ok && literal.category == CalcNumber && literal.DoubleValue() == 1.0 {
			return invertedRightSide
		}
		op, rightSide = CSSMathOperatorMultiply, invertedRightSide
	}
	return &CSSMathExpressionOperation{
		category: newCategory,
		operands: []CSSMathExpressionNode{leftSide, rightSide},
		operator: op,
	}
}

// createInvertFunction mirrors
// CSSMathExpressionOperation::CreateInvertFunction
// (css_math_expression_node.cc:2267-2296). The operand is a number:
// determineCategory has refused any other divisor.
func createInvertFunction(operand CSSMathExpressionNode) CSSMathExpressionNode {
	// If root's child is a number (not a percentage or dimension) return
	// the reciprocal of the child's value.
	if literal, ok := operand.(*CSSMathExpressionNumericLiteral); ok {
		if value := literal.DoubleValue(); value != 0 {
			return newCSSMathExpressionNumericLiteral(1.0/value, "")
		}
	}
	// If root's child is an Invert node, return the child's child.
	if operation, ok := operand.(*CSSMathExpressionOperation); ok && operation.operator == CSSMathOperatorInvert {
		return operation.operands[0]
	}
	return &CSSMathExpressionOperation{
		category: CalcNumber,
		operands: []CSSMathExpressionNode{operand},
		operator: CSSMathOperatorInvert,
	}
}

// createArithmeticOperationSimplified mirrors
// CSSMathExpressionOperation::CreateArithmeticOperationSimplified
// (css_math_expression_node.cc:2357-2458): an arithmetic operation, with
// two literals folded into one where Blink folds them.
//
// Not ported: MaybeDistributeArithmeticOperation and
// MaybeSimplifySumOrProductNode, which rearrange sums and products for
// serialization, and the clamp() `none` keyword.
func createArithmeticOperationSimplified(leftSide, rightSide CSSMathExpressionNode, op CSSMathOperator) CSSMathExpressionNode {
	left, leftIsLiteral := leftSide.(*CSSMathExpressionNumericLiteral)
	right, rightIsLiteral := rightSide.(*CSSMathExpressionNumericLiteral)
	isMultiplyOrDivide := op == CSSMathOperatorMultiply || op == CSSMathOperatorDivide
	// CanArithmeticOperationBeSimplified (css_math_expression_node.cc:
	// 2323-2345), without the checks typed arithmetic adds.
	if !leftIsLiteral || !rightIsLiteral ||
		(isMultiplyOrDivide && left.category != CalcNumber && right.category != CalcNumber) {
		return createArithmeticOperation(leftSide, rightSide, op)
	}

	// Simplify numbers.
	if left.category == CalcNumber && right.category == CalcNumber {
		return newCSSMathExpressionNumericLiteral(
			evaluateOperator([]float64{left.DoubleValue(), right.DoubleValue()}, op), "")
	}

	if !isMultiplyOrDivide {
		// Simplify addition and subtraction between same types.
		if left.category == right.category {
			leftType, rightType := left.value.unit, right.value.unit
			if leftType == rightType {
				return newCSSMathExpressionNumericLiteral(
					evaluateOperator([]float64{left.DoubleValue(), right.DoubleValue()}, op), leftType)
			}
			// Two units of one CSSPrimitiveValue::UnitCategory that has a
			// canonical unit: absolute lengths (px) and resolutions (dppx).
			// A relative length's category is kUOther.
			leftFactor, canonicalType, leftOK := conversionToCanonicalUnitsScaleFactor(leftType)
			rightFactor, rightCanonicalType, rightOK := conversionToCanonicalUnitsScaleFactor(rightType)
			if leftOK && rightOK && canonicalType == rightCanonicalType {
				return newCSSMathExpressionNumericLiteral(
					evaluateOperator([]float64{left.DoubleValue() * leftFactor, right.DoubleValue() * rightFactor}, op),
					canonicalType)
			}
		}
		return createArithmeticOperation(leftSide, rightSide, op)
	}

	// Simplify multiplying or dividing by a number.
	if right.category != CalcNumber && op == CSSMathOperatorDivide {
		return nil
	}
	// CSSMathExpressionOperation::GetNumericLiteralSide: the side that is a
	// number.
	numberSide, otherSide := left, right
	if left.category != CalcNumber {
		numberSide, otherSide = right, left
	}
	return newCSSMathExpressionNumericLiteral(
		evaluateOperator([]float64{otherSide.DoubleValue(), numberSide.DoubleValue()}, op),
		otherSide.value.unit)
}

// conversionToCanonicalUnitsScaleFactor is
// CSSPrimitiveValue::ConversionToCanonicalUnitsScaleFactor
// (css_primitive_value.cc:492-548) with
// CSSPrimitiveValue::CanonicalUnitTypeForCategory (:566-589) for a unit
// whose CSSPrimitiveValue::UnitCategory has a canonical unit: how many of
// the canonical unit one of unit is, and that canonical unit's name. ok is
// false for any other unit, a relative length among them.
func conversionToCanonicalUnitsScaleFactor(unit string) (factor float64, canonicalUnit string, ok bool) {
	if px, isAbsoluteLength := absoluteLengthUnitPx(unit); isAbsoluteLength {
		return px, "px", true
	}
	if dppx, isResolution := resolutionUnits[unit]; isResolution {
		return dppx, "dppx", true
	}
	return 0, "", false
}

// createComparisonFunction mirrors
// CSSMathExpressionOperation::CreateComparisonFunction
// (css_math_expression_node.cc:1896-1940): min(), max() or clamp() of
// operands, or nil when their types do not agree.
//
// Not ported: the eager evaluation of operands that are all known, which
// changes how the function serializes and not its value.
func createComparisonFunction(operands []CSSMathExpressionNode, op CSSMathOperator) CSSMathExpressionNode {
	category := determineComparisonCategory(operands)
	if category == CalcOther {
		return nil
	}
	if len(operands) == 1 {
		return operands[0]
	}
	return &CSSMathExpressionOperation{category: category, operands: operands, operator: op}
}

// createSignRelatedFunction mirrors
// CSSMathExpressionOperation::CreateSignRelatedFunction
// (css_math_expression_node.cc:2227-2265): abs() has its operand's type,
// sign() is a number. Not ported: the eager evaluation of a known operand,
// as in createComparisonFunction.
func createSignRelatedFunction(operand CSSMathExpressionNode, op CSSMathOperator) CSSMathExpressionNode {
	category := CalcNumber
	if op == CSSMathOperatorAbs {
		category = operand.Category()
	}
	return &CSSMathExpressionOperation{
		category: category,
		operands: []CSSMathExpressionNode{operand},
		operator: op,
	}
}

// cssMathExpressionNodeParserState is CSSMathExpressionNodeParser::State
// (css_math_expression_node.cc): how deep the expression being parsed is.
type cssMathExpressionNodeParserState struct {
	depth int
}

// CSSMathExpressionNodeParser is blink::CSSMathExpressionNodeParser
// (css_math_expression_node.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the parser of a math
// function's arguments, for calc(), min(), max(), clamp(), abs() and
// sign().
//
// Not ported: every other math function (round, mod, rem, the
// trigonometric and exponential functions, progress, calc-size, anchor
// queries, random, sibling-index, ...), and dimensions that are not lengths
// or resolutions (angles, times, frequencies). An expression that uses one
// does not parse, so the value it is in is invalid.
type CSSMathExpressionNodeParser struct {
	// allowPercent is CSSMathExpressionNode::Flag::AllowPercent: whether a
	// percentage is a value.
	allowPercent bool
}

// parseMathFunction mirrors the static CSSMathExpressionNode::ParseMathFunction
// (css_math_expression_node.cc:5543-5559): the expression of the math
// function named functionID (lower-case), from a stream inside the
// function's block.
func parseMathFunction(functionID string, stream *CSSParserTokenStream, allowPercent bool) CSSMathExpressionNode {
	parser := CSSMathExpressionNodeParser{allowPercent: allowPercent}
	return parser.ParseMathFunction(functionID, stream, cssMathExpressionNodeParserState{})
}

// isSupportedMathFunction mirrors
// CSSMathExpressionNodeParser::IsSupportedMathFunction for the functions
// louis14 parses. functionID is lower-case.
func isSupportedMathFunction(functionID string) bool {
	switch functionID {
	case "calc", "-webkit-calc", "min", "max", "clamp", "sign", "abs":
		return true
	}
	return false
}

// ParseMathFunction mirrors CSSMathExpressionNodeParser::ParseMathFunction
// (css_math_expression_node.cc:4683-4942).
func (p *CSSMathExpressionNodeParser) ParseMathFunction(functionID string, stream *CSSParserTokenStream, state cssMathExpressionNodeParserState) CSSMathExpressionNode {
	if !isSupportedMathFunction(functionID) {
		return nil
	}

	// "arguments" refers to comma separated ones.
	minArgumentCount, maxArgumentCount := 1, math.MaxInt
	switch functionID {
	case "calc", "-webkit-calc", "abs", "sign":
		maxArgumentCount = 1
	case "clamp":
		minArgumentCount, maxArgumentCount = 3, 3
	}

	var nodes []CSSMathExpressionNode
	for !stream.AtEnd() && len(nodes) < maxArgumentCount {
		if len(nodes) > 0 && !ConsumeCommaIncludingWhitespace(stream) {
			return nil
		}
		stream.ConsumeWhitespace()
		node := p.ParseValueExpression(stream, state)
		if node == nil {
			return nil
		}
		nodes = append(nodes, node)
	}
	if !stream.AtEnd() || len(nodes) < minArgumentCount {
		return nil
	}

	switch functionID {
	case "calc", "-webkit-calc":
		return nodes[0]
	case "min":
		return createComparisonFunction(nodes, CSSMathOperatorMin)
	case "max":
		return createComparisonFunction(nodes, CSSMathOperatorMax)
	case "clamp":
		return createComparisonFunction(nodes, CSSMathOperatorClamp)
	case "abs":
		return createSignRelatedFunction(nodes[0], CSSMathOperatorAbs)
	case "sign":
		return createSignRelatedFunction(nodes[0], CSSMathOperatorSign)
	}
	return nil
}

// ParseValue mirrors CSSMathExpressionNodeParser::ParseValue
// (css_math_expression_node.cc:4945-5020): a calc keyword, a number, a
// percentage or a dimension. whitespaceAfterToken reports whether
// whitespace followed it; the whitespace is consumed.
func (p *CSSMathExpressionNodeParser) ParseValue(stream *CSSParserTokenStream, whitespaceAfterToken *bool) CSSMathExpressionNode {
	token := stream.Consume()
	*whitespaceAfterToken = stream.Peek().GetType() == WhitespaceToken
	stream.ConsumeWhitespace()
	switch token.GetType() {
	case IdentToken:
		switch asciiToLower(token.Value()) {
		case "infinity":
			return newCSSMathExpressionNumericLiteral(math.Inf(1), "")
		case "-infinity":
			return newCSSMathExpressionNumericLiteral(math.Inf(-1), "")
		case "nan":
			return newCSSMathExpressionNumericLiteral(math.NaN(), "")
		case "pi":
			return newCSSMathExpressionNumericLiteral(math.Pi, "")
		case "e":
			return newCSSMathExpressionNumericLiteral(math.E, "")
		}
		return nil
	case NumberToken:
		return newCSSMathExpressionNumericLiteral(token.NumericValue(), "")
	case PercentageToken:
		if !p.allowPercent {
			return nil
		}
		return newCSSMathExpressionNumericLiteral(token.NumericValue(), "%")
	case DimensionToken:
		unit := token.Unit()
		if unitCategory(unit) == CalcOther {
			return nil
		}
		return newCSSMathExpressionNumericLiteral(token.NumericValue(), unit)
	}
	return nil
}

// ParseValueTerm mirrors CSSMathExpressionNodeParser::ParseValueTerm
// (css_math_expression_node.cc:5045-5089): a parenthesized expression, a
// nested calc(), another math function, or a value.
func (p *CSSMathExpressionNodeParser) ParseValueTerm(stream *CSSParserTokenStream, state cssMathExpressionNodeParserState, whitespaceAfterToken *bool) CSSMathExpressionNode {
	if stream.AtEnd() {
		return nil
	}

	functionID := ""
	if stream.Peek().GetType() == FunctionToken {
		functionID = asciiToLower(stream.Peek().Value())
	}
	if stream.Peek().GetType() == LeftParenthesisToken || functionID == "calc" {
		var result CSSMathExpressionNode
		func() {
			guard := NewBlockGuard(stream)
			defer guard.Close()
			stream.ConsumeWhitespace()
			result = p.ParseValueExpression(stream, state)
			if !stream.AtEnd() {
				result = nil
			}
		}()
		if result == nil {
			return nil
		}
		*whitespaceAfterToken = stream.Peek().GetType() == WhitespaceToken
		stream.ConsumeWhitespace()
		return result
	}

	if stream.Peek().GetType() == FunctionToken {
		var result CSSMathExpressionNode
		func() {
			guard := NewBlockGuard(stream)
			defer guard.Close()
			stream.ConsumeWhitespace()
			result = p.ParseMathFunction(functionID, stream, state)
		}()
		*whitespaceAfterToken = stream.Peek().GetType() == WhitespaceToken
		stream.ConsumeWhitespace()
		return result
	}

	if stream.Peek().GetBlockType() != NotBlock {
		return nil
	}
	return p.ParseValue(stream, whitespaceAfterToken)
}

// ParseValueMultiplicativeExpression mirrors
// CSSMathExpressionNodeParser::ParseValueMultiplicativeExpression
// (css_math_expression_node.cc:5091-5154):
// `<calc-value> [ [ '*' | '/' ] <calc-value> ]*`.
func (p *CSSMathExpressionNodeParser) ParseValueMultiplicativeExpression(stream *CSSParserTokenStream, state cssMathExpressionNodeParserState, whitespaceAfterLast *bool) CSSMathExpressionNode {
	return p.parseOperatorChain(stream, state, CSSMathOperatorMultiply, CSSMathOperatorDivide,
		func() CSSMathExpressionNode { return p.ParseValueTerm(stream, state, whitespaceAfterLast) },
		func() bool {
			stream.ConsumeIncludingWhitespace()
			return true
		})
}

// ParseAdditiveValueExpression mirrors
// CSSMathExpressionNodeParser::ParseAdditiveValueExpression
// (css_math_expression_node.cc:5156-5226):
// `<calc-product> [ [ '+' | '-' ] <calc-product> ]*`, with whitespace
// required on both sides of the operator.
func (p *CSSMathExpressionNodeParser) ParseAdditiveValueExpression(stream *CSSParserTokenStream, state cssMathExpressionNodeParserState) CSSMathExpressionNode {
	whitespaceAfterExpr := false
	return p.parseOperatorChain(stream, state, CSSMathOperatorAdd, CSSMathOperatorSubtract,
		func() CSSMathExpressionNode {
			return p.ParseValueMultiplicativeExpression(stream, state, &whitespaceAfterExpr)
		},
		func() bool {
			if !whitespaceAfterExpr {
				return false // calc(1px+ 2px) is invalid
			}
			stream.Consume()
			if stream.Peek().GetType() != WhitespaceToken {
				return false // calc(1px +2px) is invalid
			}
			stream.ConsumeIncludingWhitespace()
			return true
		})
}

// parseOperatorChain is the loop ParseValueMultiplicativeExpression and
// ParseAdditiveValueExpression share in Blink by repetition: operands from
// parseOperand joined left to right by either of two operators, each
// consumed by consumeOperator (false: the expression is invalid), with the
// tree no deeper than kMaxExpressionDepth.
func (p *CSSMathExpressionNodeParser) parseOperatorChain(stream *CSSParserTokenStream, state cssMathExpressionNodeParserState, first, second CSSMathOperator, parseOperand func() CSSMathExpressionNode, consumeOperator func() bool) CSSMathExpressionNode {
	if stream.AtEnd() {
		return nil
	}
	result := parseOperand()
	if result == nil {
		return nil
	}
	// A flat sequence of operations (a * b * c * d) makes a deep tree; the
	// depth is tracked to bound it.
	resultDepth := state.depth + 1
	for !stream.AtEnd() {
		mathOperator := parseCSSArithmeticOperator(stream.Peek())
		if mathOperator != first && mathOperator != second {
			break
		}
		if !consumeOperator() {
			return nil
		}
		rhs := parseOperand()
		if rhs == nil {
			return nil
		}
		result = createArithmeticOperationSimplified(result, rhs, mathOperator)
		if result == nil {
			return nil
		}
		if _, isOperation := result.(*CSSMathExpressionOperation); isOperation {
			// Each new operation adds a level to the expression tree.
			resultDepth++
			if resultDepth > kMaxExpressionDepth {
				return nil
			}
		} else {
			// Folded into a literal: back to the current term's level.
			resultDepth = state.depth + 1
		}
	}
	return result
}

// ParseValueExpression mirrors
// CSSMathExpressionNodeParser::ParseValueExpression
// (css_math_expression_node.cc:5239-5245).
func (p *CSSMathExpressionNodeParser) ParseValueExpression(stream *CSSParserTokenStream, state cssMathExpressionNodeParserState) CSSMathExpressionNode {
	state.depth++
	if state.depth > kMaxExpressionDepth {
		return nil
	}
	return p.ParseAdditiveValueExpression(stream, state)
}
