package css

import (
	"math"
	"testing"
)

// predefinedRepresentation is the representation of value in the
// predefined counter style name.
func predefinedRepresentation(name string, value int) string {
	var uaOnly *CounterStyleMap
	return uaOnly.FindCounterStyleAcrossScopes(name).GenerateRepresentation(value)
}

// The hebrew and korean-hangul-formal predefined styles (LOU-314) run
// Blink's HebrewAlgorithm / HebrewAlgorithmUnder1000 /
// CJKIdeoGraphicAlgorithm (core/css/counter_style.cc:230-371, :431-481 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// hebrew emits BARE letters for 1–999 (no gershayim); geresh (U+05F3) appears
// only between thousands and remainder for n≥1000. korean-hangul-formal is the
// FORMAL variant, which keeps the leading 일 (one) before 십/백/천 (informal
// drops it).

func TestHebrewCounterStyle(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		// 1–10: alphabetical position == numeral value (already correct today).
		{1, "א"}, {9, "ט"}, {10, "י"},
		// 11–22: composed; bounded form returns the WRONG single letter today.
		{11, "יא"}, {15, "טו"}, {16, "טז"}, {17, "יז"}, {18, "יח"},
		{19, "יט"}, {20, "כ"}, {22, "כב"}, {23, "כג"},
		// hundreds + composed tens/ones; decimal fallback today.
		{100, "ק"}, {200, "ר"}, {400, "ת"}, {500, "תק"}, {900, "תתק"},
		{999, "תתקצט"},
		// 15/16 special case composed AFTER a hundreds letter (adversary: the
		// divine-name avoidance must still fire inside a larger numeral).
		{215, "רטו"}, {416, "תטז"},
		// thousands: geresh (U+05F3) between thousands and remainder.
		{1000, "א׳"}, {1500, "א׳תק"},
		// Blink extends the range to 0-999999 (ua_counter_style_map.cc:
		// 121-126, same commit); outside it the style falls back to decimal.
		{0, "אפס"}, {999999, "תתקצט׳תתקצט"}, {1000000, "1000000"}, {-1, "-1"},
	}
	for _, c := range cases {
		if got := predefinedRepresentation("hebrew", c.n); got != c.want {
			t.Errorf("hebrew %d = %q, want %q", c.n, got, c.want)
		}
	}
}

func TestKoreanHangulFormalCounterStyle(t *testing.T) {
	cases := []struct {
		n    int
		want string
	}{
		// 1–9: single digits (already correct today).
		{1, "일"}, {9, "구"},
		// place-value composition; decimal fallback today. Formal keeps 일.
		{10, "일십"}, {11, "일십일"}, {20, "이십"}, {23, "이십삼"},
		{100, "일백"}, {200, "이백"}, {1000, "일천"},
		{1234, "일천이백삼십사"},
		// 만 (10^4) group separator — Blink appends a space after a group marker
		// (만/억/조) when a lower group follows; the final trailing space is
		// trimmed (so 10000 stays "일만", but 12345 gets the space).
		{10000, "일만"}, {12345, "일만 이천삼백사십오"},
		// internal / cross-group zeros (adversary: zero places must be skipped,
		// not emitted as 영).
		{1004, "일천사"}, {1020, "일천이십"}, {10001, "일만 일"},
	}
	for _, c := range cases {
		if got := predefinedRepresentation("korean-hangul-formal", c.n); got != c.want {
			t.Errorf("korean-hangul-formal %d = %q, want %q", c.n, got, c.want)
		}
	}
}

// Every predefined counter style has valid descriptors and resolves its
// 'extends' and 'fallback' names (CreateUACounterStyle's DCHECKs,
// core/css/ua_counter_style_map.cc:508-535 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestPredefinedCounterStylesAreValid(t *testing.T) {
	var uaOnly *CounterStyleMap
	for name := range uaCounterStyleRules {
		cs := uaOnly.FindCounterStyleAcrossScopes(name)
		if cs.Name() != name {
			t.Errorf("%s resolves to %s", name, cs.Name())
			continue
		}
		if cs.system == CounterStyleSystemUnresolvedExtends || cs.fallbackStyle == nil {
			t.Errorf("%s has unresolved references", name)
		}
		if got := cs.GenerateRepresentation(1); got == "" {
			t.Errorf("%s has no representation of 1", name)
		}
	}
}

// Representations of the predefined styles, per system
// (CounterStyle::GenerateRepresentation, core/css/counter_style.cc:915-1004 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestPredefinedCounterStyleRepresentations(t *testing.T) {
	tests := []struct {
		name  string
		value int
		want  string
	}{
		{"decimal", -12, "-12"},
		// A counter value is a 32-bit int in Blink.
		{"decimal", math.MinInt64, "-2147483648"},
		{"lower-alpha", math.MinInt64, "-2147483648"},
		{"korean-hangul-formal", 1000000000000, "이십일억 사천칠백사십팔만 삼천육백사십칠"},
		{"decimal-leading-zero", 7, "07"},
		{"decimal-leading-zero", -7, "-7"},
		{"decimal-leading-zero", 123, "123"},
		{"lower-roman", 3999, "mmmcmxcix"},
		{"upper-roman", 0, "0"},
		{"lower-alpha", 27, "aa"},
		{"upper-latin", 26, "Z"},
		{"lower-alpha", 0, "0"},
		{"georgian", 19999, "ჵჰშჟთ"},
		{"cjk-decimal", 105, "一〇五"},
		{"lower-armenian", 12345, "ա̂սյխե"},
		{"upper-armenian", 7000, "Ւ"},
		{"simp-chinese-informal", 0, "零"},
		{"simp-chinese-informal", 10, "十"},
		{"simp-chinese-informal", 1001, "一千零一"},
		{"simp-chinese-formal", -21, "负贰拾壹"},
		{"trad-chinese-informal", 9999, "九千九百九十九"},
		{"cjk-ideographic", 20, "二十"},
		{"korean-hanja-informal", 11, "十一"},
		{"japanese-informal", 21, "二十一"},
		{"japanese-formal", -3, "マイナス参"},
		{"ethiopic-numeric", 1, "፩"},
		{"ethiopic-numeric", 110, "፻፲"},
		{"ethiopic-numeric", 78010092, "፸፰፻፩፼፺፪"},
		{"ethiopic-numeric", 0, "0"},
		{"disclosure-closed", -4, "▸"},
	}
	for _, tt := range tests {
		if got := predefinedRepresentation(tt.name, tt.value); got != tt.want {
			t.Errorf("%s %d = %q, want %q", tt.name, tt.value, got, tt.want)
		}
	}
}

// An @counter-style rule's descriptors parse as Blink's
// AtRuleDescriptorParser::ParseAtCounterStyleDescriptor
// (core/css/parser/at_rule_counter_style_descriptor_parser.cc:300-359): an
// invalid declaration is dropped, and a rule whose symbols do not suit its
// system defines no counter style (StyleRuleCounterStyle::HasValidSymbols,
// core/css/style_rule_counter_style.cc:70-107), both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestAuthorCounterStyleRules(t *testing.T) {
	ss, err := ParseStylesheet(`
		@counter-style fixed-from-5 { system: fixed 5; symbols: a b; prefix: "("; suffix: ")"; }
		@counter-style bad-pad { system: numeric; symbols: "0" "1"; pad: -1 "x"; negative: "(" ")"; }
		@counter-style ranged { system: cyclic; symbols: \2022; range: 1 2, 9 infinite; fallback: fixed-from-5; }
		@counter-style bad-range { system: cyclic; symbols: x; range: 3 1; }
		@counter-style one-digit { system: numeric; symbols: "0"; }
		@counter-style extends-with-symbols { system: extends decimal; symbols: a; }
		@counter-style cycle-a { system: extends cycle-b; }
		@counter-style cycle-b { system: extends cycle-a; suffix: "!"; }
		@counter-style extends-nothing { system: extends no-such; prefix: "#"; }
		@counter-style UPPER-ROMAN { system: cyclic; symbols: r; }
		@counter-style decimal { system: cyclic; symbols: d; }
		@counter-style none { system: cyclic; symbols: n; }
		@counter-style internal { system: -internal-hebrew; }
		@counter-style minified{system:cyclic;symbols:"a""b"'c';negative:"("")"}
		@counter-style one-escaped-ident { system: cyclic; symbols: \2022 \25E6; }
		@counter-style f\6f o { system: cyclic; symbols: "F"; }
		@counter-style two names { system: cyclic; symbols: "T"; }
		@counter-style escaped-keywords { system: \66ixed 2; symbols: a b; range: \61uto; }
		@counter-style dotless-system { system: numerİc; symbols: "0" "1"; }
		@counter-style wide-symbol { system: cyclic; symbols: inherit; }
		@counter-style none-symbol { system: cyclic; symbols: none; }
		@counter-style \212Ahmer { system: cyclic; symbols: "K"; }
	`, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := NewAuthorCounterStyleMap(ss.CounterStyles)
	tests := []struct {
		name  string
		value int
		want  string
	}{
		{"fixed-from-5", 6, "(b)"},
		{"fixed-from-5", 7, "(7)"},
		{"bad-pad", -2, "(10). "},
		{"ranged", 2, "\u2022. "},
		{"ranged", 5, "a. "},
		{"bad-range", 7, "x. "},
		{"one-digit", 3, "3. "},
		{"extends-with-symbols", 3, "3. "},
		{"cycle-a", 3, "3. "},
		{"cycle-b", 3, "3!"},
		{"extends-nothing", 3, "#3. "},
		{counterStyleReference("UPPER-Roman"), 3, "r. "},
		{"decimal", 3, "3. "},
		{"none", 3, "3. "},
		{"internal", 3, "3. "},
		{"minified", 2, "b. "},
		{"minified", 3, "c. "},
		{"one-escaped-ident", 2, "\u2022\u25e6. "},
		{"foo", 1, "F. "},
		{"two", 1, "1. "},
		{"escaped-keywords", 3, "b. "},
		// U+0130 does not lower-case to "i" in ASCII: the system stays symbolic.
		{"dotless-system", 3, "00. "},
		{"wide-symbol", 1, "1. "},
		{"none-symbol", 1, "none. "},
		// KELVIN SIGN + "hmer" is not 'khmer': names match the predefined
		// ones ASCII case-insensitively (ToAsciiLower).
		{"\u212ahmer", 1, "K. "},
		{"khmer", 1, "\u17e1. "},
	}
	for _, tt := range tests {
		if got := m.FindCounterStyleAcrossScopes(tt.name).GenerateRepresentationWithPrefixAndSuffix(tt.value); got != tt.want {
			t.Errorf("%s %d = %q, want %q", tt.name, tt.value, got, tt.want)
		}
	}
}
