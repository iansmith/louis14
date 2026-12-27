package css

import (
	"cmp"
	"strings"

	"louis14/pkg/cc/input"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
)

// The scroll snap properties (CSS Scroll Snap 1): their parsers, as
// longhandValueParsers has them, and the values ComputedStyle has for them.

// parseScrollMargin mirrors ScrollMarginTop::ParseSingleValue and its seven
// siblings (core/css/properties/longhands/longhands_custom.cc:9218-9313 @
// feb46ee808abee961e9321277b70b55697d3f8ad): `<length>`.
func parseScrollMargin(stream *CSSParserTokenStream) (string, bool) {
	value := ConsumeLength(stream, ValueRangeAll)
	if value == nil {
		return "", false
	}
	return value.CssText(), true
}

// parseScrollPadding mirrors css_parsing_utils::ConsumeScrollPadding
// (core/css/properties/css_parsing_utils.cc:8926 @
// feb46ee808abee961e9321277b70b55697d3f8ad):
// `auto | <length-percentage [0,∞]>`.
func parseScrollPadding(stream *CSSParserTokenStream) (string, bool) {
	if ConsumeIfIdent(stream, "auto") {
		return "auto", true
	}
	value := ConsumeLengthOrPercent(stream, ValueRangeNonNegative)
	if value == nil {
		return "", false
	}
	return value.CssText(), true
}

// computeScrollLength is the computed value of a scroll-margin or a
// scroll-padding longhand: its lengths in px
// (StyleBuilderConverter::ConvertComputedLength, core/css/resolver/
// style_builder_converter.h:478, and ConvertLengthOrAuto,
// style_builder_converter.cc:2123 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func computeScrollLength(style *Style, value string) string {
	computed, _ := computeLengthComponents(style, value, nil)
	return computed
}

var snapAlignments = map[string]input.SnapAlignment{
	"none": input.SnapAlignmentNone, "start": input.SnapAlignmentStart,
	"end": input.SnapAlignmentEnd, "center": input.SnapAlignmentCenter,
}

// parseScrollSnapAlign mirrors ScrollSnapAlign::ParseSingleValue (:9358 @
// feb46ee808abee961e9321277b70b55697d3f8ad):
// `[ none | start | end | center ]{1,2}`, the block axis first, and one value
// for two that are the same.
func parseScrollSnapAlign(stream *CSSParserTokenStream) (string, bool) {
	consumeAlignment := func() (string, bool) {
		keyword := asciiToLower(stream.Peek().Value())
		if _, ok := snapAlignments[keyword]; !ok {
			return "", false
		}
		return ConsumeIdent(stream)
	}
	block, ok := consumeAlignment()
	if !ok {
		return "", false
	}
	inline, ok := consumeAlignment()
	if !ok {
		inline = block
	}
	return get2Values([]string{block, inline}), true
}

var snapAxes = map[string]input.SnapAxis{
	"x": input.SnapAxisX, "y": input.SnapAxisY, "block": input.SnapAxisBlock,
	"inline": input.SnapAxisInline, "both": input.SnapAxisBoth, "pair": input.SnapAxisPair,
}

// parseScrollSnapType mirrors ScrollSnapType::ParseSingleValue (:9399 @
// feb46ee808abee961e9321277b70b55697d3f8ad): `none | [ x | y | block | inline
// | both | pair ] [ mandatory | proximity ]?`, without a proximity, the
// default.
func parseScrollSnapType(stream *CSSParserTokenStream) (string, bool) {
	axis, ok := ConsumeIdent(stream)
	if axis == "none" {
		return axis, true
	}
	if _, isAxis := snapAxes[axis]; !ok || !isAxis {
		return "", false
	}
	if ConsumeIfIdent(stream, "mandatory") {
		return axis + " mandatory", true
	}
	ConsumeIfIdent(stream, "proximity")
	return axis, true
}

// GetScrollSnapType returns the computed scroll-snap-type
// (StyleBuilderConverter::ConvertSnapType,
// core/css/resolver/style_builder_converter.cc:3299 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *Style) GetScrollSnapType() input.ScrollSnapType {
	value, _ := s.longhandValue("scroll-snap-type")
	name, strictness, _ := strings.Cut(value, " ")
	axis, snaps := snapAxes[name]
	if !snaps {
		return input.ScrollSnapType{}
	}
	snapType := input.ScrollSnapType{Snaps: true, Axis: axis, Strictness: input.SnapStrictnessProximity}
	if strictness == "mandatory" {
		snapType.Strictness = input.SnapStrictnessMandatory
	}
	return snapType
}

// GetScrollSnapAlign returns the computed scroll-snap-align
// (StyleBuilderConverter::ConvertSnapAlign, :3323 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (s *Style) GetScrollSnapAlign() input.ScrollSnapAlign {
	value, _ := s.longhandValue("scroll-snap-align")
	block, inline, _ := strings.Cut(value, " ")
	return input.ScrollSnapAlign{Block: snapAlignments[block], Inline: snapAlignments[cmp.Or(inline, block)]}
}

// ScrollSnapStop returns the computed scroll-snap-stop.
func (s *Style) ScrollSnapStop() input.SnapStop {
	if value, _ := s.longhandValue("scroll-snap-stop"); value == "always" {
		return input.SnapStopAlways
	}
	return input.SnapStopNormal
}

// ScrollMarginStrut returns the computed scroll-margin
// (ComputedStyle::ScrollMarginStrut, core/style/computed_style.h:2594 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) ScrollMarginStrut() geometry.PhysicalBoxStrut {
	side := func(side string) layoutunit.LayoutUnit {
		return layoutunit.FromFloat64Trunc(s.scrollLength("scroll-margin-" + side).Fixed)
	}
	return geometry.PhysicalBoxStrut{Top: side("top"), Right: side("right"), Bottom: side("bottom"), Left: side("left")}
}

// ScrollPadding returns the computed scroll-padding, with a zero length for
// auto, as MinimumValueForLength reads it.
func (s *Style) ScrollPadding() LengthBox {
	side := func(side string) Length {
		return s.scrollLength("scroll-padding-" + side)
	}
	return LengthBox{Top: side("top"), Right: side("right"), Bottom: side("bottom"), Left: side("left")}
}

// scrollLength is the <length-percentage> of a scroll-margin or a
// scroll-padding longhand, zero for auto or an unset one.
func (s *Style) scrollLength(property string) Length {
	value, ok := s.longhandValue(property)
	if !ok || value == "auto" {
		return Length{}
	}
	length, _ := convertLength(value, s.cssToLengthConversionData())
	return length
}

// PhysicalLonghand returns the physical longhand that the logical longhand
// property is for the element's writing-mode and direction.
func (s *Style) PhysicalLonghand(property string) string {
	return s.resolveDirectionAwareProperty(property)
}

// IsScrollSnapProperty reports whether property is one of CSS Scroll Snap 1.
func IsScrollSnapProperty(property string) bool {
	return strings.HasPrefix(property, "scroll-snap-") ||
		strings.HasPrefix(property, "scroll-margin") || strings.HasPrefix(property, "scroll-padding")
}

// hasOnlyValidLonghands reports whether validateDeclaredLonghand takes every
// property of style, what a shorthand set to value expanded to. A CSS-wide
// keyword is valid as the whole value only.
func hasOnlyValidLonghands(style *Style, value string) bool {
	_, wholeWide := cssWideKeyword(value)
	for property, part := range style.Properties {
		_, wide := cssWideKeyword(part)
		if _, ok := validateDeclaredLonghand(property, part); !ok || wide != wholeWide {
			return false
		}
	}
	return true
}
