package js

import "github.com/dop251/goja"

// This file ports Blink's CSSStyleValue (core/css/cssom/css_style_value.idl,
// css_style_value.h and .cc), the base of the typed CSS values, and defines
// CSSImageValue (css_image_value.idl), which script cannot construct either.
// louis14 has no CSSNumericValue, CSSTransformValue, CSSPositionValue or
// CSSUnparsedValue: a value of one of those is a CSSStyleValue with the same
// text.

const (
	cssStyleValueInterface = "CSSStyleValue"
	cssImageValueInterface = "CSSImageValue"
)

// styleValueType is CSSStyleValue::StyleValueType, with the types louis14
// has.
type styleValueType uint8

const (
	// unknownStyleValue is a value with only its text:
	// CSSUnsupportedStyleValue (css_unsupported_style_value.h).
	unknownStyleValue styleValueType = iota
	keywordStyleValue
	urlImageStyleValue
)

// cssStyleValue is a CSSStyleValue of one of the types. The fields of the
// subclasses are in one struct because the wrappers of an interface and of
// those that inherit from it wrap one Go type (wrapperTypeInfo.inherit).
type cssStyleValue struct {
	valueType styleValueType
	// cssText is the text of every type but a keyword.
	cssText string
	// keyword is CSSKeywordValue::keyword_value_.
	keyword goja.String
	image   *cssURLImageValue
}

// registerCSSStyleValue defines CSSStyleValue and the interfaces that
// inherit from it.
func registerCSSStyleValue(ctx *domContext) {
	vm := ctx.vm
	ctx.cssStyleValueType = newWrapperTypeInfo[cssStyleValue](vm, cssStyleValueInterface, 0, nil)
	// CSSStyleValue::toString (css_style_value.cc:72 @
	// feb46ee808abee961e9321277b70b55697d3f8ad and
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	ctx.cssStyleValueType.method("toString", 0, func(v *cssStyleValue, _ goja.FunctionCall) goja.Value {
		if v.valueType == keywordStyleValue {
			return serializeIdentifier(v.keyword)
		}
		return vm.ToValue(v.cssText)
	})
	ctx.cssImageValueType = newWrapperTypeInfo[cssStyleValue](vm, cssImageValueInterface, 0, nil)
	ctx.cssImageValueType.inherit(ctx.cssStyleValueType)
	registerCSSKeywordValue(ctx)
}

// wrapCSSStyleValue returns a new wrapper of v, of the interface of its
// type.
func (ctx *domContext) wrapCSSStyleValue(v *cssStyleValue) *goja.Object {
	switch v.valueType {
	case keywordStyleValue:
		return ctx.cssKeywordValueType.wrap(v)
	case urlImageStyleValue:
		return ctx.cssImageValueType.wrap(v)
	}
	return ctx.cssStyleValueType.wrap(v)
}
