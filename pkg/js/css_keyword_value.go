package js

import (
	"fmt"

	"github.com/dop251/goja"
)

// This file ports Blink's CSSKeywordValue (core/css/cssom/
// css_keyword_value.idl and css_keyword_value.cc; the lines cited are the
// same at feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

const cssKeywordValueInterface = "CSSKeywordValue"

// registerCSSKeywordValue defines the CSSKeywordValue interface, which
// inherits from CSSStyleValue.
func registerCSSKeywordValue(ctx *domContext) {
	vm := ctx.vm
	// keyword converts a string argument, which must not be empty
	// (CSSKeywordValue::Create, css_keyword_value.cc:20, and setValue, :81).
	keyword := func(context string, v goja.Value) goja.String {
		s := toDOMString(vm, context, v)
		if s.Length() == 0 {
			throwTypeError(vm, context+"CSSKeywordValue does not support empty strings")
		}
		return s
	}
	info := newWrapperTypeInfo(vm, cssKeywordValueInterface, 1, func(arguments []goja.Value) *cssStyleValue {
		context := failedToConstruct(cssKeywordValueInterface)
		requireArgumentCount(vm, context, arguments, 1)
		return newCSSKeywordValue(keyword(context, arguments[0]))
	})
	info.inherit(ctx.cssStyleValueType)
	info.attribute("value",
		func(v *cssStyleValue) goja.Value { return v.keyword },
		func(v *cssStyleValue, value goja.Value) {
			v.keyword = keyword(failedToSet("value", cssKeywordValueInterface), value)
		})
	ctx.cssKeywordValueType = info
}

// newCSSKeywordValue mirrors CSSKeywordValue::Create
// (css_keyword_value.cc:69).
func newCSSKeywordValue(keyword goja.String) *cssStyleValue {
	return &cssStyleValue{valueType: keywordStyleValue, keyword: keyword}
}

// serializeIdentifier mirrors blink::SerializeIdentifier (core/css/
// css_markup.cc:146 @ feb46ee808abee961e9321277b70b55697d3f8ad, :144 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which leaves a surrogate, lone
// or not, as it is.
func serializeIdentifier(identifier goja.String) goja.String {
	var out []uint16
	write := func(s string) {
		for i := 0; i < len(s); i++ {
			out = append(out, uint16(s[i]))
		}
	}
	length := identifier.Length()
	startsWithHyphen := length > 0 && identifier.CharAt(0) == '-'
	for i := 0; i < length; i++ {
		c := identifier.CharAt(i)
		isDigit := c >= '0' && c <= '9'
		switch {
		case c == 0:
			out = append(out, 0xfffd)
		case c <= 0x1f || c == 0x7f || isDigit && (i == 0 || i == 1 && startsWithHyphen):
			write(fmt.Sprintf(`\%x `, c)) // SerializeCharacterAsCodePoint
		case c == '-' && length == 1:
			write(`\-`)
		case c >= 0x80 || c == '-' || c == '_' || isDigit || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			out = append(out, c)
		default:
			out = append(out, '\\', c) // SerializeCharacter
		}
	}
	return goja.StringFromUTF16(out)
}
