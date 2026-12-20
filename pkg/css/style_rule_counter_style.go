package css

import (
	"math"
	"strings"
)

// CounterStyleRule is a parsed @counter-style rule: Blink's
// StyleRuleCounterStyle (core/css/style_rule_counter_style.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), each descriptor held as parsed
// and absent (nil, "", or its Has flag false) when the rule has no valid
// declaration of it. The defaults belong to CounterStyle.
type CounterStyleRule struct {
	Name string

	// System is CounterStyle::ToCounterStyleSystemEnum of the 'system'
	// descriptor: symbolic without one. ExtendsName is the name after
	// `extends`, FirstSymbolValue the integer after `fixed` (1 if omitted).
	System           CounterStyleSystem
	ExtendsName      string
	FirstSymbolValue int

	Symbols         []string
	AdditiveSymbols []AdditiveSymbol
	Negative        *CounterStyleNegative
	Prefix, Suffix  *string
	// Range is the 'range' descriptor's bounds, empty for `auto`; HasRange
	// tells `auto` from no descriptor.
	Range    []CounterStyleRange
	HasRange bool
	Pad      *CounterStylePad
	// Fallback is the 'fallback' descriptor's counter style name.
	Fallback string
}

// CounterStyleNegative is the 'negative' descriptor: the symbols put before
// and after the representation of a negative value.
type CounterStyleNegative struct{ Prefix, Suffix string }

// CounterStyleRange is one `<lower> <upper>` pair of the 'range' descriptor,
// `infinite` being the int32 extremes (BoundsToIntegerPair,
// core/css/counter_style.cc:96-119 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type CounterStyleRange struct{ Lower, Upper int }

// CounterStylePad is the 'pad' descriptor.
type CounterStylePad struct {
	Length int
	Symbol string
}

// hasValidSymbols is StyleRuleCounterStyle::HasValidSymbols
// (core/css/style_rule_counter_style.cc:70-107 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (r *CounterStyleRule) hasValidSymbols() bool {
	switch r.System {
	case CounterStyleSystemCyclic, CounterStyleSystemFixed, CounterStyleSystemSymbolic:
		return len(r.Symbols) > 0
	case CounterStyleSystemAlphabetic, CounterStyleSystemNumeric:
		return len(r.Symbols) > 1
	case CounterStyleSystemAdditive:
		return len(r.AdditiveSymbols) > 0
	case CounterStyleSystemUnresolvedExtends:
		return r.Symbols == nil && r.AdditiveSymbols == nil
	}
	return true
}

// counterStyleName is ConsumeCounterStyleName
// (core/css/properties/css_parsing_utils.cc:9823-9839 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a <custom-ident> other than `none`,
// ASCII-lowercased when it then names a predefined counter style. uaSheet is
// kUASheetMode, whose names are lower case already.
func counterStyleName(tok string, uaSheet bool) (string, bool) {
	name, ok := customIdentValue(tok)
	if !ok || asciiToLower(name) == "none" {
		return "", false
	}
	if !uaSheet {
		name = predefinedCounterStyleName(name)
	}
	return name, true
}

// singleToken tokenizes text, a component of counterStyleComponentStream,
// as one token; ok is false when it is more than one.
func singleToken(text string) (CSSParserToken, bool) {
	tokenizer := NewCSSTokenizer(text)
	token := tokenizer.TokenizeSingle()
	return token, text != "" && tokenizer.Offset() == len(text)
}

// isCustomIdent reports whether an ident token is a <custom-ident>: no
// CSS-wide keyword and not `default` (IsCustomIdent,
// core/css/properties/css_parsing_utils.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). `none` is one unless the
// caller excludes it.
func isCustomIdent(token CSSParserToken) bool {
	name := token.Value()
	return token.GetType() == IdentToken && (asciiToLower(name) == "none" || !isCSSWideKeyword(name))
}

// customIdentValue is the value, escapes resolved, of a <custom-ident>.
func customIdentValue(tok string) (string, bool) {
	token, ok := singleToken(tok)
	if !ok || !isCustomIdent(token) {
		return "", false
	}
	return token.Value(), true
}

// counterStyleComponentStream is the component values of an @counter-style
// prelude or descriptor value, split where the CSS tokenizer ends each
// token: adjacent strings are two values (`"a""b"`), white space after a
// hex escape belongs to its ident (`\2022 \25E6` is one), and a function
// with its arguments is one value.
func counterStyleComponentStream(value string) *componentStream {
	tokenizer := NewCSSTokenizer(value)
	stream := &componentStream{}
	depth, blockStart := 0, 0
	for {
		start := tokenizer.Offset()
		token := tokenizer.TokenizeSingle()
		if token.IsEOF() {
			if depth > 0 {
				stream.toks = append(stream.toks, tokenizer.StringRangeAt(blockStart, start-blockStart))
			}
			return stream
		}
		switch token.GetBlockType() {
		case BlockStart:
			if depth == 0 {
				blockStart = start
			}
			depth++
			continue
		case BlockEnd:
			if depth > 0 {
				if depth--; depth == 0 {
					stream.toks = append(stream.toks, tokenizer.StringRangeAt(blockStart, tokenizer.Offset()-blockStart))
				}
				continue
			}
		}
		if depth > 0 || token.GetType() == WhitespaceToken || token.GetType() == CommentToken {
			continue
		}
		stream.toks = append(stream.toks, tokenizer.StringRangeAt(start, tokenizer.Offset()-start))
	}
}

// counterStyleReference is the counter style name a list-style-type or a
// counter()/counters() style argument spells: its escapes resolved (a
// declaration's value keeps the escapes that are no name code points) and a
// predefined name lower-cased, as counterStyleName reads an @counter-style
// rule's. Anything that is not one ident, the empty string included, is
// returned as is.
func counterStyleReference(value string) string {
	if name, ok := identValue(value); ok {
		return predefinedCounterStyleName(name)
	}
	return value
}

// identValue is the value, escapes resolved, of tok when it is one ident
// token.
func identValue(tok string) (string, bool) {
	token, ok := singleToken(tok)
	return token.Value(), ok && token.GetType() == IdentToken
}

// identKeyword is the ASCII lower case value of tok when it is an ident
// token, else "": how a descriptor keyword is matched (ConsumeIdent).
func identKeyword(tok string) string {
	name, _ := identValue(tok)
	return asciiToLower(name)
}

// predefinedCounterStyleName is name in ASCII lower case when that names a
// predefined counter style, else name (ShouldLowerCaseCounterStyleNameOnParse,
// core/css/properties/css_parsing_utils.cc:9812-9821 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func predefinedCounterStyleName(name string) string {
	if lower := asciiToLower(name); uaCounterStyleRules[lower] != "" {
		return lower
	}
	return name
}

// The bounds that stand for `infinite` in a 'range' descriptor.
const (
	counterStyleRangeMin = math.MinInt32
	counterStyleRangeMax = math.MaxInt32
)

// parseCounterStyleRule parses an author @counter-style rule; the Name of an
// invalid one is empty.
func parseCounterStyleRule(ruleStr string) CounterStyleRule {
	ruleStr = strings.TrimSpace(ruleStr)
	bracePos, innerEnd, ok := blockBounds(ruleStr)
	if !ok {
		return CounterStyleRule{}
	}
	_, prelude := consumeAtKeyword(ruleStr[:bracePos])
	preludeStream := counterStyleComponentStream(prelude)
	name, ok := counterStyleName(preludeStream.consume(), false)
	ok = ok && preludeStream.atEnd()
	// An author rule may not take the name 'decimal' or a predefined symbol
	// marker's (ConsumeCounterStyleNameInPrelude,
	// core/css/properties/css_parsing_utils.cc:9841-9868 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	if !ok || name == counterStyleDecimal || IsPredefinedSymbolMarkerName(name) {
		return CounterStyleRule{}
	}
	return parseCounterStyleDescriptors(name, ruleStr[bracePos+1:innerEnd], false)
}

// counterStyleSystemKeywords are the 'system' keywords that stand alone;
// counterStyleInternalSystemKeywords the ones only the UA sheet may use
// (ConsumeCounterStyleSystem, core/css/parser/
// at_rule_counter_style_descriptor_parser.cc:42-99 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var (
	counterStyleSystemKeywords = map[string]CounterStyleSystem{
		"cyclic":     CounterStyleSystemCyclic,
		"symbolic":   CounterStyleSystemSymbolic,
		"alphabetic": CounterStyleSystemAlphabetic,
		"numeric":    CounterStyleSystemNumeric,
		"additive":   CounterStyleSystemAdditive,
	}
	counterStyleInternalSystemKeywords = map[string]CounterStyleSystem{
		"-internal-hebrew":                CounterStyleSystemHebrew,
		"-internal-simp-chinese-informal": CounterStyleSystemSimpChineseInformal,
		"-internal-simp-chinese-formal":   CounterStyleSystemSimpChineseFormal,
		"-internal-trad-chinese-informal": CounterStyleSystemTradChineseInformal,
		"-internal-trad-chinese-formal":   CounterStyleSystemTradChineseFormal,
		"-internal-korean-hangul-formal":  CounterStyleSystemKoreanHangulFormal,
		"-internal-korean-hanja-informal": CounterStyleSystemKoreanHanjaInformal,
		"-internal-korean-hanja-formal":   CounterStyleSystemKoreanHanjaFormal,
		"-internal-lower-armenian":        CounterStyleSystemLowerArmenian,
		"-internal-upper-armenian":        CounterStyleSystemUpperArmenian,
		"-internal-ethiopic-numeric":      CounterStyleSystemEthiopicNumeric,
	}
)

// parseCounterStyleDescriptors reads the descriptors of an @counter-style
// block as AtRuleDescriptorParser::ParseAtCounterStyleDescriptor does
// (at_rule_counter_style_descriptor_parser.cc:300-359): a declaration that
// does not parse is dropped, leaving any earlier one of its descriptor.
func parseCounterStyleDescriptors(name, body string, uaSheet bool) CounterStyleRule {
	rule := CounterStyleRule{Name: name, System: CounterStyleSystemSymbolic}
	for _, decl := range SplitDeclarations(body) {
		prop, val, found := strings.Cut(decl, ":")
		if !found {
			continue
		}
		s := counterStyleComponentStream(val)
		switch asciiToLower(strings.TrimSpace(prop)) {
		case "system":
			consumeCounterStyleSystem(s, &rule, uaSheet)
		case "negative":
			// <symbol> <symbol>?
			prepend, ok := consumeCounterStyleSymbol(s)
			if !ok {
				continue
			}
			negative := &CounterStyleNegative{Prefix: prepend}
			if !s.atEnd() {
				if negative.Suffix, ok = consumeCounterStyleSymbol(s); !ok || !s.atEnd() {
					continue
				}
			}
			rule.Negative = negative
		case "prefix":
			if symbol, ok := consumeCounterStyleSymbol(s); ok && s.atEnd() {
				rule.Prefix = &symbol
			}
		case "suffix":
			if symbol, ok := consumeCounterStyleSymbol(s); ok && s.atEnd() {
				rule.Suffix = &symbol
			}
		case "range":
			if bounds, ok := consumeCounterStyleRange(s); ok {
				rule.Range, rule.HasRange = bounds, true
			}
		case "pad":
			if pad, ok := consumeCounterStylePad(s); ok {
				rule.Pad = pad
			}
		case "fallback":
			if fallback, ok := counterStyleName(s.consume(), uaSheet); ok && s.atEnd() {
				rule.Fallback = fallback
			}
		case "symbols":
			// <symbol>+
			var symbols []string
			for !s.atEnd() {
				symbol, ok := consumeCounterStyleSymbol(s)
				if !ok {
					symbols = nil
					break
				}
				symbols = append(symbols, symbol)
			}
			if symbols != nil {
				rule.Symbols = symbols
			}
		case "additive-symbols":
			if symbols := consumeCounterStyleAdditiveSymbols(s); symbols != nil {
				rule.AdditiveSymbols = symbols
			}
		}
	}
	return rule
}

// consumeCounterStyleSystem is ConsumeCounterStyleSystem (:42-99): cyclic |
// numeric | alphabetic | symbolic | additive | [ fixed <integer>? ] |
// [ extends <counter-style-name> ], and in the UA sheet the internal
// keywords of the predefined styles with their own algorithms.
func consumeCounterStyleSystem(s *componentStream, rule *CounterStyleRule, uaSheet bool) {
	keyword := identKeyword(s.consume())
	system, extendsName, firstSymbolValue := CounterStyleSystemSymbolic, "", 1
	if known, ok := counterStyleSystemKeywords[keyword]; ok {
		system = known
	} else if internal, ok := counterStyleInternalSystemKeywords[keyword]; ok && uaSheet {
		system = internal
	} else if keyword == "fixed" {
		system = CounterStyleSystemFixed
		if n, ok := consumeInteger(s.peek(), math.Inf(-1)); ok {
			s.consume()
			firstSymbolValue = n
		}
	} else if keyword == "extends" {
		system = CounterStyleSystemUnresolvedExtends
		var ok bool
		if extendsName, ok = counterStyleName(s.consume(), uaSheet); !ok {
			return
		}
	} else {
		return
	}
	if !s.atEnd() {
		return
	}
	rule.System, rule.ExtendsName, rule.FirstSymbolValue = system, extendsName, firstSymbolValue
}

// consumeCounterStyleRange is ConsumeCounterStyleRange (:138-177):
// [ [ <integer> | infinite ]{2} ]# | auto, a lower bound above its upper
// bound making the descriptor invalid. `auto` is no bounds.
func consumeCounterStyleRange(s *componentStream) ([]CounterStyleRange, bool) {
	if identKeyword(s.peek()) == "auto" {
		s.consume()
		return nil, s.atEnd()
	}
	bound := func(infinite int) (int, bool) {
		if identKeyword(s.peek()) == "infinite" {
			s.consume()
			return infinite, true
		}
		n, ok := consumeInteger(s.peek(), math.Inf(-1))
		if ok {
			s.consume()
		}
		return n, ok
	}
	var bounds []CounterStyleRange
	for {
		lower, ok := bound(counterStyleRangeMin)
		if !ok {
			return nil, false
		}
		upper, ok := bound(counterStyleRangeMax)
		if !ok || lower > upper {
			return nil, false
		}
		bounds = append(bounds, CounterStyleRange{lower, upper})
		if !s.consumeComma() {
			return bounds, s.atEnd()
		}
	}
}

// consumeCounterStylePad is ConsumeCounterStylePad (:179-210):
// <integer [0,∞]> && <symbol>.
func consumeCounterStylePad(s *componentStream) (*CounterStylePad, bool) {
	length, symbol, ok := consumeIntegerAndSymbol(s)
	return &CounterStylePad{Length: length, Symbol: symbol}, ok && s.atEnd()
}

// consumeIntegerAndSymbol consumes <integer [0,∞]> && <symbol>, in either
// order, as 'pad' and each 'additive-symbols' tuple are written (:183-203,
// :239-260).
func consumeIntegerAndSymbol(s *componentStream) (integer int, symbol string, ok bool) {
	haveInteger, haveSymbol := false, false
	for !haveInteger || !haveSymbol {
		if !haveInteger {
			if n, ok := consumeInteger(s.peek(), 0); ok {
				s.consume()
				integer, haveInteger = n, true
				continue
			}
		}
		if !haveSymbol {
			if sym, ok := consumeCounterStyleSymbol(s); ok {
				symbol, haveSymbol = sym, true
				continue
			}
		}
		return 0, "", false
	}
	return integer, symbol, true
}
