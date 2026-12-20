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
// (css_parsing_utils.cc:9812-9839): a <custom-ident> other than `none`,
// ASCII-lowercased when it then names a predefined counter style. uaSheet is
// kUASheetMode, whose names are lower case already.
func counterStyleName(tok string, uaSheet bool) (string, bool) {
	if !isIdentToken(tok) || isCSSWideKeyword(tok) || strings.EqualFold(tok, "none") {
		return "", false
	}
	if !uaSheet {
		tok = predefinedCounterStyleName(tok)
	}
	return tok, true
}

// predefinedCounterStyleName is name in ASCII lower case when that names a
// predefined counter style, else name (ShouldLowerCaseCounterStyleNameOnParse,
// css_parsing_utils.cc:9812-9821).
func predefinedCounterStyleName(name string) string {
	if lower := strings.ToLower(name); uaCounterStyleRules[lower] != "" {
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
	name, ok := counterStyleName(strings.TrimSpace(prelude), false)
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
// at_rule_counter_style_descriptor_parser.cc:42-100 @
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
// (at_rule_counter_style_descriptor_parser.cc:303-361): a declaration that
// does not parse is dropped, leaving any earlier one of its descriptor.
func parseCounterStyleDescriptors(name, body string, uaSheet bool) CounterStyleRule {
	rule := CounterStyleRule{Name: name, System: CounterStyleSystemSymbolic}
	for _, decl := range SplitDeclarations(body) {
		prop, val, found := strings.Cut(decl, ":")
		if !found {
			continue
		}
		s := newComponentStream(val)
		switch strings.ToLower(strings.TrimSpace(prop)) {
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
			if symbols := parseAdditiveSymbols(val); symbols != nil {
				rule.AdditiveSymbols = symbols
			}
		}
	}
	return rule
}

// consumeCounterStyleSystem is ConsumeCounterStyleSystem (:42-100): cyclic |
// numeric | alphabetic | symbolic | additive | [ fixed <integer>? ] |
// [ extends <counter-style-name> ], and in the UA sheet the internal
// keywords of the predefined styles with their own algorithms.
func consumeCounterStyleSystem(s *componentStream, rule *CounterStyleRule, uaSheet bool) {
	keyword := s.peekIdent()
	s.consume()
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

// consumeCounterStyleRange is ConsumeCounterStyleRange (:138-175):
// [ [ <integer> | infinite ]{2} ]# | auto, a lower bound above its upper
// bound making the descriptor invalid. `auto` is no bounds.
func consumeCounterStyleRange(s *componentStream) ([]CounterStyleRange, bool) {
	if s.consumeIdent("auto") != "" {
		return nil, s.atEnd()
	}
	bound := func(infinite int) (int, bool) {
		if s.consumeIdent("infinite") != "" {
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

// consumeCounterStylePad is ConsumeCounterStylePad (:177-208):
// <integer [0,∞]> && <symbol>.
func consumeCounterStylePad(s *componentStream) (*CounterStylePad, bool) {
	length, symbol, ok := consumeIntegerAndSymbol(s)
	return &CounterStylePad{Length: length, Symbol: symbol}, ok && s.atEnd()
}

// consumeIntegerAndSymbol consumes <integer [0,∞]> && <symbol>, in either
// order, as 'pad' and each 'additive-symbols' tuple are written (:183-201,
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
