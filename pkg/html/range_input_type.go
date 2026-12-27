package html

import (
	"math/big"
	"strconv"
	"strings"
)

// The slider of an <input type=range> (RangeInputType, core/html/forms/
// range_input_type.cc, with step_range.cc and slider_thumb_element.cc). Line
// numbers without a SHA are @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// IsRangeInput reports whether n is an <input type=range> (FormControlType::
// kInputRange).
func IsRangeInput(n *Node) bool {
	return n.HasHTMLTagName("input") && InputTypeName(n) == "range"
}

// SliderPart is what an element is in the user-agent shadow tree of a range
// input.
type SliderPart int

const (
	SliderPartNone      SliderPart = iota
	SliderPartContainer            // SliderContainerElement
	SliderPartTrack                // SliderTrackElement
	SliderPartThumb                // SliderThumbElement
)

// SliderPartOf returns which part of a slider n is, and the range input whose
// slider it is. The parts are nested (createSliderShadowSubtree), so it is how
// deep n is in the user-agent shadow tree of a range input.
func SliderPartOf(n *Node) (part SliderPart, input *Node) {
	for part := SliderPartContainer; part <= SliderPartThumb && n.Parent != nil; part++ {
		n = n.Parent
		if root := n.AsShadowRoot(); root != nil {
			if root.IsUserAgent() && IsRangeInput(root.host) {
				return part, root.host
			}
			break
		}
	}
	return SliderPartNone, nil
}

// createSliderShadowSubtree returns the slider that is the user-agent shadow
// tree of a range input: the container, in it the track and in it the thumb.
// Mirrors RangeInputType::CreateShadowSubtree (range_input_type.cc:273-291);
// the ids are those of core/html/shadow/shadow_element_names.json5:69-75.
func createSliderShadowSubtree() *Node {
	thumb := &Node{Type: ElementNode, TagName: "div", Attributes: map[string]string{"id": "thumb"}}
	track := &Node{Type: ElementNode, TagName: "div", Attributes: map[string]string{"id": "track"}}
	track.AddChild(thumb)
	container := &Node{Type: ElementNode, TagName: "div"}
	container.AddChild(track)
	return container
}

// DataList returns the <datalist> that the list attribute of input names, or
// nil. Mirrors HTMLInputElement::DataList (core/html/forms/
// html_input_element.cc:1982-1993); whether the type has a list is the
// caller's to know.
func DataList(input *Node) *Node {
	id, ok := input.GetAttribute("list")
	if !ok {
		return nil
	}
	if scope := input.TreeScope(); scope != nil {
		if list := scope.GetElementByID(id); list.HasHTMLTagName("datalist") {
			return list
		}
	}
	return nil
}

// RatioValue returns where the value of a range input is between its minimum,
// 0, and its maximum, 1. Mirrors HTMLInputElement::RatioValue (core/html/
// forms/html_input_element.cc:1500-1506) and StepRange::ProportionFromValue
// (step_range.h:108-113). The value is that of the attribute: html.Node keeps
// no other.
func RatioValue(input *Node) float64 {
	steps := newRangeInputStepRange(input)
	if steps.minimum.Cmp(steps.maximum) == 0 {
		return 0
	}
	value := steps.clampValue(parseToDecimalForNumberType(input, "value", steps.defaultValue()))
	length := new(big.Rat).Sub(steps.maximum, steps.minimum)
	ratio, _ := value.Quo(value.Sub(value, steps.minimum), length).Float64()
	return ratio
}

// stepRange is the values a range input can have: from minimum to maximum, in
// steps from stepBase, or any value when step is nil. Mirrors StepRange
// (core/html/forms/step_range.h) over exact numbers, as Blink's Decimal is.
type stepRange struct {
	minimum, maximum, stepBase, step *big.Rat
}

// newRangeInputStepRange mirrors RangeInputType::CreateStepRange
// (range_input_type.cc:149-174) with its defaults (:71-75), StepRange::
// ParseStep (step_range.cc:104-146) and InputType::FindStepBase
// (core/html/forms/input_type.cc:1274-1282).
func newRangeInputStepRange(input *Node) stepRange {
	zero := new(big.Rat)
	steps := stepRange{
		minimum:  parseToDecimalForNumberType(input, "min", zero),
		maximum:  parseToDecimalForNumberType(input, "max", big.NewRat(100, 1)),
		stepBase: parseToDecimalForNumberType(input, "min", parseToDecimalForNumberType(input, "value", zero)),
	}
	if steps.maximum.Cmp(steps.minimum) < 0 {
		steps.maximum = steps.minimum
	}
	if step, _ := input.GetAttribute("step"); !strings.EqualFold(step, "any") {
		defaultStep := big.NewRat(1, 1)
		steps.step = parseToDecimalForNumberType(input, "step", defaultStep)
		if steps.step.Sign() <= 0 {
			steps.step = defaultStep
		}
	}
	return steps
}

// defaultValue is the middle of the range (StepRange::DefaultValue,
// step_range.h:105).
func (r stepRange) defaultValue() *big.Rat {
	sum := new(big.Rat).Add(r.minimum, r.maximum)
	return r.clampValue(sum.Mul(sum, big.NewRat(1, 2)))
}

// clampValue returns the value of the range nearest to value. Mirrors
// StepRange::ClampValue (step_range.cc:88-102).
func (r stepRange) clampValue(value *big.Rat) *big.Rat {
	inRange := new(big.Rat).Set(value)
	if inRange.Cmp(r.maximum) > 0 {
		inRange.Set(r.maximum)
	}
	if inRange.Cmp(r.minimum) < 0 {
		inRange.Set(r.minimum)
	}
	if r.step == nil {
		return inRange
	}
	clamped := r.roundByStep(inRange)
	if clamped.Cmp(r.maximum) > 0 {
		clamped.Sub(clamped, r.step)
	} else if clamped.Cmp(r.minimum) < 0 {
		clamped.Add(clamped, r.step)
	}
	// A huge step can lead out of the range.
	if clamped.Cmp(r.minimum) < 0 || clamped.Cmp(r.maximum) > 0 {
		return inRange
	}
	return clamped
}

// roundByStep returns the step nearest to value, of two the one farther from
// the base. Mirrors StepRange::RoundByStep (step_range.cc:148-151) with
// Decimal::Round.
func (r stepRange) roundByStep(value *big.Rat) *big.Rat {
	steps := new(big.Rat).Sub(value, r.stepBase)
	steps.Quo(steps, r.step)
	half := big.NewRat(int64(steps.Sign()), 2)
	steps.Add(steps, half)
	steps.SetInt(new(big.Int).Quo(steps.Num(), steps.Denom()))
	return steps.Add(r.stepBase, steps.Mul(steps, r.step))
}

// parseToDecimalForNumberType returns the number in an attribute of input, or
// fallback without a valid one that a double can hold. Mirrors
// ParseToDecimalForNumberType (core/html/parser/html_parser_idioms.cc:73-97).
func parseToDecimalForNumberType(input *Node, attribute string, fallback *big.Rat) *big.Rat {
	text, _ := input.GetAttribute(attribute)
	if !validFloatingPointNumber.MatchString(text) {
		return fallback
	}
	double, err := strconv.ParseFloat(text, 64)
	if err != nil { // out of range
		return fallback
	}
	if double == 0 { // the exact number may take a huge denominator
		return new(big.Rat)
	}
	value, _ := new(big.Rat).SetString(text)
	return value
}
