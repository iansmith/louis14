package css

// Mirrors core/css/parser/sizes_math_function_parser.{h,cc} @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b: the min(), max(), clamp() and
// calc() a sizes attribute may give a length in, turned into reverse Polish
// notation by the shunting-yard algorithm and evaluated.

// sizesMathValue is Blink SizesMathValue: a number or length, or an operator.
type sizesMathValue struct {
	value    float64
	isLength bool
	// operation is CSSMathOperatorInvalid for a value.
	operation CSSMathOperator
}

// sizesMathFunctionParser is blink::SizesMathFunctionParser.
type sizesMathFunctionParser struct {
	mediaValues *MediaValues
	stack       []CSSParserToken // the shunting yard's operators
	valueList   []sizesMathValue // its output
	result      float32
}

// parseSizesMathFunction evaluates the math function at the next token of
// stream, a length that is not below zero. It consumes the function and the
// whitespace after it, or nothing when it is not a math function.
func parseSizesMathFunction(stream *CSSParserTokenStream, mediaValues *MediaValues) (float32, bool) {
	p := &sizesMathFunctionParser{mediaValues: mediaValues}
	ok := p.calcToReversePolishNotation(stream) && p.calculate()
	return p.result, ok
}

func isValidSizesMathFunction(token CSSParserToken) bool {
	switch asciiToLower(token.Value()) {
	case "min", "max", "clamp", "calc":
		return true
	}
	return false
}

// calcToReversePolishNotation is CalcToReversePolishNotation and ConsumeCalc:
// exactly one math function. The function's closing parenthesis leaves the
// operator stack empty, so Blink's final popping of it is not needed.
func (p *sizesMathFunctionParser) calcToReversePolishNotation(stream *CSSParserTokenStream) bool {
	if stream.Peek().GetType() != FunctionToken || !isValidSizesMathFunction(stream.Peek()) {
		return false
	}
	savepoint := stream.Save()
	if !p.consumeBlock(stream) {
		stream.Restore(savepoint)
		return false
	}
	stream.ConsumeWhitespace()
	return true
}

// consumeBlock reads the function or parenthesized block at the next token.
func (p *sizesMathFunctionParser) consumeBlock(stream *CSSParserTokenStream) bool {
	p.stack = append(p.stack, stream.Peek())
	guard := NewBlockGuard(stream)
	ok := p.consumeBlockContent(stream)
	guard.Close()
	return ok && p.handleRightParenthesis()
}

// consumeBlockContent is ConsumeBlockContent: the interior of a math function
// or of plain parentheses.
func (p *sizesMathFunctionParser) consumeBlockContent(stream *CSSParserTokenStream) bool {
	for !stream.AtEnd() {
		switch stream.Peek().GetType() {
		case NumberToken:
			p.valueList = append(p.valueList, sizesMathValue{value: stream.Consume().NumericValue(), operation: CSSMathOperatorInvalid})
		case DimensionToken:
			length, ok := p.mediaValues.computeLength(stream.Consume())
			if !ok {
				return false
			}
			p.valueList = append(p.valueList, sizesMathValue{value: length, isLength: true, operation: CSSMathOperatorInvalid})
		case DelimiterToken:
			if !p.handleOperator(stream.Consume()) {
				return false
			}
		case FunctionToken:
			if !isValidSizesMathFunction(stream.Peek()) || !p.consumeBlock(stream) {
				return false
			}
		case LeftParenthesisToken:
			if !p.consumeBlock(stream) {
				return false
			}
		case CommaToken:
			if !p.handleComma(stream.Consume()) {
				return false
			}
		case WhitespaceToken:
			stream.Consume()
		default:
			return false
		}
	}
	return true
}

func (p *sizesMathFunctionParser) top() CSSParserToken { return p.stack[len(p.stack)-1] }

func (p *sizesMathFunctionParser) pop() CSSParserToken {
	token := p.top()
	p.stack = p.stack[:len(p.stack)-1]
	return token
}

func (p *sizesMathFunctionParser) appendOperator(operation CSSMathOperator) {
	p.valueList = append(p.valueList, sizesMathValue{operation: operation})
}

// sizesOperatorPriority is OperatorPriority: whether the operator binds
// tighter, and whether it is an arithmetic operator at all.
func sizesOperatorPriority(operation CSSMathOperator) (high, ok bool) {
	switch operation {
	case CSSMathOperatorAdd, CSSMathOperatorSubtract:
		return false, true
	case CSSMathOperatorMultiply, CSSMathOperatorDivide:
		return true, true
	}
	return false, false
}

// handleOperator is HandleOperator.
func (p *sizesMathFunctionParser) handleOperator(token CSSParserToken) bool {
	incoming, ok := sizesOperatorPriority(parseCSSArithmeticOperator(token))
	if !ok {
		return false
	}
	for len(p.stack) > 0 && p.top().GetType() == DelimiterToken {
		operation := parseCSSArithmeticOperator(p.top())
		stacked, _ := sizesOperatorPriority(operation)
		if incoming && !stacked {
			break
		}
		p.appendOperator(operation)
		p.pop()
	}
	p.stack = append(p.stack, token)
	return true
}

// handleRightParenthesis is HandleRightParenthesis: pop the operators back to
// the block's opening token, counting the commas of a function's arguments.
func (p *sizesMathFunctionParser) handleRightParenthesis() bool {
	commas := 0
	for len(p.stack) > 0 && p.top().GetType() != LeftParenthesisToken && p.top().GetType() != FunctionToken {
		if token := p.pop(); token.GetType() == CommaToken {
			commas++
		} else {
			p.appendOperator(parseCSSArithmeticOperator(token))
		}
	}
	if len(p.stack) == 0 {
		return false
	}
	left := p.pop()
	function := ""
	if left.GetType() == FunctionToken {
		function = asciiToLower(left.Value())
	}
	switch function {
	case "", "calc":
		// Exactly one calculation.
		return commas == 0
	case "clamp":
		if commas != 2 {
			return false
		}
		// clamp(MIN, VAL, MAX) is max(MIN, min(VAL, MAX)).
		p.appendOperator(CSSMathOperatorMin)
		p.appendOperator(CSSMathOperatorMax)
		return true
	}
	// A variadic min() or max() is a chain of binary ones.
	operation := CSSMathOperatorMax
	if function == "min" {
		operation = CSSMathOperatorMin
	}
	for range commas {
		p.appendOperator(operation)
	}
	return true
}

// handleComma is HandleComma: the comma stays on the stack until the
// function's closing parenthesis counts it.
func (p *sizesMathFunctionParser) handleComma(token CSSParserToken) bool {
	for len(p.stack) > 0 && p.top().GetType() != FunctionToken &&
		p.top().GetType() != LeftParenthesisToken && p.top().GetType() != CommaToken {
		p.appendOperator(parseCSSArithmeticOperator(p.pop()))
	}
	// Commas only separate function arguments.
	if len(p.stack) == 0 || p.top().GetType() == LeftParenthesisToken {
		return false
	}
	p.stack = append(p.stack, token)
	return true
}

// operateOnSizesStack is OperateOnStack.
func operateOnSizesStack(stack []sizesMathValue, operation CSSMathOperator) ([]sizesMathValue, bool) {
	if len(stack) < 2 {
		return nil, false
	}
	left, right := stack[len(stack)-2], stack[len(stack)-1]
	isLength := left.isLength
	switch operation {
	case CSSMathOperatorAdd, CSSMathOperatorSubtract, CSSMathOperatorMin, CSSMathOperatorMax:
		if left.isLength != right.isLength {
			return nil, false
		}
	case CSSMathOperatorMultiply:
		if left.isLength && right.isLength {
			return nil, false
		}
		isLength = left.isLength || right.isLength
	case CSSMathOperatorDivide:
		if right.isLength || right.value == 0 {
			return nil, false
		}
	default:
		return nil, false
	}
	result := sizesMathValue{
		value:     evaluateOperator([]float64{left.value, right.value}, operation),
		isLength:  isLength,
		operation: CSSMathOperatorInvalid,
	}
	return append(stack[:len(stack)-2], result), true
}

// calculate is Calculate: the output must be a single length.
func (p *sizesMathFunctionParser) calculate() bool {
	var stack []sizesMathValue
	for _, value := range p.valueList {
		if value.operation == CSSMathOperatorInvalid {
			stack = append(stack, value)
			continue
		}
		var ok bool
		if stack, ok = operateOnSizesStack(stack, value.operation); !ok {
			return false
		}
	}
	if len(stack) != 1 || !stack[0].isLength {
		return false
	}
	p.result = max(float32(stack[0].value), 0)
	return true
}
