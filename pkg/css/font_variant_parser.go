package css

import (
	"slices"
	"strings"
)

// fontVariantParseResult is the ParseResult the font-variant parsers return
// for one component: consumed; a second value of a group that takes one
// (the whole declaration is invalid); or not this parser's.
type fontVariantParseResult uint8

const (
	fontVariantConsumedValue fontVariantParseResult = iota
	fontVariantDisallowedValue
	fontVariantUnknownValue
)

// fontVariantKeywordParser parses a value made of keywords, at most one from
// each group. It is Blink's FontVariantLigaturesParser,
// FontVariantNumericParser and FontVariantEastAsianParser
// (core/css/parser/font_variant_ligatures_parser.h:14-81,
// font_variant_numeric_parser.h:14-82, font_variant_east_asian_parser.h:
// 14-82 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which differ only in
// their groups and in the order of the finalized value.
type fontVariantKeywordParser struct {
	groups [][]string
	// values is the keyword consumed for each group, "" for none.
	values []string
	// order lists the groups in the order their keywords were consumed.
	order []int
	// groupOrder finalizes the value in group order (east-asian's form,
	// width, ruby) instead of the order the keywords were written in.
	groupOrder bool
}

var (
	fontVariantLigaturesGroups = [][]string{
		{"common-ligatures", "no-common-ligatures"},
		{"discretionary-ligatures", "no-discretionary-ligatures"},
		{"historical-ligatures", "no-historical-ligatures"},
		{"contextual", "no-contextual"},
	}
	fontVariantNumericGroups = [][]string{
		{"lining-nums", "oldstyle-nums"},
		{"proportional-nums", "tabular-nums"},
		{"diagonal-fractions", "stacked-fractions"},
		{"ordinal"},
		{"slashed-zero"},
	}
	fontVariantEastAsianGroups = [][]string{
		{"jis78", "jis83", "jis90", "jis04", "simplified", "traditional"},
		{"full-width", "proportional-width"},
		{"ruby"},
	}
	// The keywords of the font-variant longhands that take one
	// (FontVariantCaps::ParseSingleValue, core/css/properties/longhands/
	// longhands_custom.cc:4606-4614; font-variant-emoji, core/css/parser/
	// css_parser_fast_paths.cc:1602-1604 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). font-variant-position's are
	// in keywordPropertyValues.
	fontVariantCapsKeywords  = []string{"normal", "small-caps", "all-small-caps", "petite-caps", "all-petite-caps", "unicase", "titling-caps"}
	fontVariantEmojiKeywords = []string{"normal", "text", "emoji", "unicode"}
)

// FontVariantEmoji enumerates the font-variant-emoji values: Blink's
// FontVariantEmoji (platform/fonts/font_variant_emoji.h:11-16 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type FontVariantEmoji uint8

const (
	FontVariantEmojiNormal FontVariantEmoji = iota
	FontVariantEmojiText
	FontVariantEmojiEmoji
	FontVariantEmojiUnicode
)

// GetFontVariantEmoji returns the font-variant-emoji value (CSS Fonts 4
// §6.12; initial: normal).
func (s *Style) GetFontVariantEmoji() FontVariantEmoji {
	switch s.fontVariantKeywords("font-variant-emoji") {
	case "text":
		return FontVariantEmojiText
	case "emoji":
		return FontVariantEmojiEmoji
	case "unicode":
		return FontVariantEmojiUnicode
	}
	return FontVariantEmojiNormal
}

func newFontVariantKeywordParser(groups [][]string) *fontVariantKeywordParser {
	return &fontVariantKeywordParser{groups: groups, values: make([]string, len(groups))}
}

func newFontVariantLigaturesParser() *fontVariantKeywordParser {
	return newFontVariantKeywordParser(fontVariantLigaturesGroups)
}

func newFontVariantNumericParser() *fontVariantKeywordParser {
	return newFontVariantKeywordParser(fontVariantNumericGroups)
}

func newFontVariantEastAsianParser() *fontVariantKeywordParser {
	p := newFontVariantKeywordParser(fontVariantEastAsianGroups)
	p.groupOrder = true
	return p
}

// consume takes tok, a lower-case component, if it is one of the parser's
// keywords: ConsumeLigature, ConsumeNumeric and ConsumeEastAsian.
func (p *fontVariantKeywordParser) consume(tok string) fontVariantParseResult {
	for i, group := range p.groups {
		if !slices.Contains(group, tok) {
			continue
		}
		if p.values[i] != "" {
			return fontVariantDisallowedValue
		}
		p.values[i] = tok
		p.order = append(p.order, i)
		return fontVariantConsumedValue
	}
	return fontVariantUnknownValue
}

// finalizeValue is FinalizeValue: the keywords consumed, or normal.
func (p *fontVariantKeywordParser) finalizeValue() string {
	if len(p.order) == 0 {
		return "normal"
	}
	order := p.order
	if p.groupOrder {
		order = slices.Sorted(slices.Values(order))
	}
	out := make([]string, len(order))
	for i, g := range order {
		out[i] = p.values[g]
	}
	return strings.Join(out, " ")
}

// consumeFontVariantKeywords parses toks, a longhand's lower-case
// components, as one of alone (normal, and none for ligatures) or as p's
// keywords, every component consumed: FontVariantEastAsian/Ligatures/
// Numeric::ParseSingleValue (longhands_custom.cc:4624-4716 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func consumeFontVariantKeywords(p *fontVariantKeywordParser, toks []string, alone ...string) (string, bool) {
	if len(toks) == 1 && slices.Contains(alone, toks[0]) {
		return toks[0], true
	}
	for _, tok := range toks {
		if p.consume(tok) != fontVariantConsumedValue {
			return "", false
		}
	}
	return p.finalizeValue(), len(toks) > 0
}

// isFontVariantKeywordLonghand are the font-variant longhands
// consumeFontVariantLonghand parses.
var isFontVariantKeywordLonghand = map[string]bool{
	"font-variant-caps": true, "font-variant-east-asian": true,
	"font-variant-ligatures": true, "font-variant-numeric": true,
	"font-variant-emoji": true,
}

// consumeFontVariantLonghand parses value as prop, a property in
// isFontVariantKeywordLonghand, and returns the value stored: its keywords
// lower-case, east-asian's in the finalized order.
func consumeFontVariantLonghand(prop, value string) (string, bool) {
	toks := strings.Fields(asciiToLower(value))
	switch prop {
	case "font-variant-caps":
		return consumeFontVariantIdent(toks, fontVariantCapsKeywords)
	case "font-variant-east-asian":
		return consumeFontVariantKeywords(newFontVariantEastAsianParser(), toks, "normal")
	case "font-variant-ligatures":
		return consumeFontVariantKeywords(newFontVariantLigaturesParser(), toks, "normal", "none")
	case "font-variant-numeric":
		return consumeFontVariantKeywords(newFontVariantNumericParser(), toks, "normal")
	case "font-variant-emoji":
		return consumeFontVariantIdent(toks, fontVariantEmojiKeywords)
	}
	return "", false
}

// consumeFontVariantIdent parses toks as one of keywords.
func consumeFontVariantIdent(toks, keywords []string) (string, bool) {
	if len(toks) != 1 || !slices.Contains(keywords, toks[0]) {
		return "", false
	}
	return toks[0], true
}

// fontVariantAlternatesFunctions are the functions of
// font-variant-alternates in FinalizeValue's order, historical-forms taking
// the second place; styleset() and character-variant() take several names.
var fontVariantAlternatesFunctions = []string{"stylistic", "historical-forms", "styleset", "character-variant", "swash", "ornaments", "annotation"}

// fontVariantAlternatesParser parses the font-variant-alternates components
// of the font-variant shorthand: Blink's FontVariantAlternatesParser
// (core/css/parser/font_variant_alternates_parser.cc:14-140 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type fontVariantAlternatesParser struct {
	// values is the component consumed for each of
	// fontVariantAlternatesFunctions, "" for none.
	values [7]string
}

// consumeAlternates takes tok if it is historical-forms or an alternates
// function with valid names. Unlike the keyword parsers it has no
// disallowed result: a second use of a function is unknown, which ends the
// shorthand as invalid all the same.
func (p *fontVariantAlternatesParser) consumeAlternates(tok string) fontVariantParseResult {
	name, args, isFunction := strings.Cut(tok, "(")
	name = asciiToLower(name)
	i := slices.Index(fontVariantAlternatesFunctions, name)
	if i < 0 || p.values[i] != "" {
		return fontVariantUnknownValue
	}
	if name == "historical-forms" {
		if isFunction {
			return fontVariantUnknownValue
		}
		p.values[i] = name
		return fontVariantConsumedValue
	}
	if !isFunction || !strings.HasSuffix(args, ")") {
		return fontVariantUnknownValue
	}
	aliases := strings.Split(strings.TrimSuffix(args, ")"), ",")
	if len(aliases) > 1 && name != "styleset" && name != "character-variant" {
		return fontVariantUnknownValue
	}
	for j, alias := range aliases {
		ident, ok := customIdentValue(strings.Trim(alias, cssWhitespace))
		if !ok {
			return fontVariantUnknownValue
		}
		aliases[j] = ident
	}
	p.values[i] = name + "(" + strings.Join(aliases, ", ") + ")"
	return fontVariantConsumedValue
}

// finalizeValue is FinalizeValue: the components consumed in
// fontVariantAlternatesFunctions' order, or normal.
func (p *fontVariantAlternatesParser) finalizeValue() string {
	var out []string
	for _, v := range p.values {
		if v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return "normal"
	}
	return strings.Join(out, " ")
}

// parseFontVariantShorthand parses a font-variant value into its longhands,
// keyed by name; every longhand of shorthandLonghands["font-variant"] is
// set, the ones the value omits to normal. It returns nil for an invalid
// value. Mirrors Blink's FontVariant::ParseShorthand
// (core/css/properties/shorthands/shorthands_custom.cc:3307-3445 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); that function stops at a
// component it does not know and leaves the caller to reject the rest,
// which here is an invalid value at once.
func parseFontVariantShorthand(value string) map[string]string {
	longhands := make(map[string]string, len(shorthandLonghands["font-variant"]))
	for _, lh := range shorthandLonghands["font-variant"] {
		longhands[lh] = "normal"
	}
	toks := tokenizeShorthand(value)
	if len(toks) == 0 {
		return nil
	}
	// normal and none stand alone; none is font-variant-ligatures' (:3313-3345).
	if first := asciiToLower(toks[0]); first == "normal" || first == "none" {
		if len(toks) != 1 {
			return nil
		}
		longhands["font-variant-ligatures"] = first
		return longhands
	}

	ligatures, numeric, eastAsian := newFontVariantLigaturesParser(), newFontVariantNumericParser(), newFontVariantEastAsianParser()
	var alternates fontVariantAlternatesParser
	// The longhands that take one keyword each, and whether it was seen.
	single := []struct {
		longhand string
		keywords []string
		seen     bool
	}{
		{"font-variant-caps", fontVariantCapsKeywords, false},
		{"font-variant-position", keywordPropertyValues["font-variant-position"], false},
		{"font-variant-emoji", fontVariantEmojiKeywords, false},
	}
tokens:
	for _, tok := range toks {
		lower := asciiToLower(tok)
		for _, r := range []fontVariantParseResult{
			ligatures.consume(lower), numeric.consume(lower), eastAsian.consume(lower), alternates.consumeAlternates(tok),
		} {
			switch r {
			case fontVariantConsumedValue:
				continue tokens
			case fontVariantDisallowedValue:
				return nil
			}
		}
		for i := range single {
			s := &single[i]
			// normal is not a component of the shorthand's list form.
			if lower == "normal" || !slices.Contains(s.keywords, lower) {
				continue
			}
			if s.seen {
				return nil
			}
			s.seen = true
			longhands[s.longhand] = lower
			continue tokens
		}
		return nil
	}
	longhands["font-variant-ligatures"] = ligatures.finalizeValue()
	longhands["font-variant-numeric"] = numeric.finalizeValue()
	longhands["font-variant-east-asian"] = eastAsian.finalizeValue()
	longhands["font-variant-alternates"] = alternates.finalizeValue()
	return longhands
}
