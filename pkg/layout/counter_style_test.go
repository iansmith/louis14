package layout

import (
	"strconv"
	"strings"
	"testing"
)

// counter() and counters() format through the counter style their last
// argument names, found across the author and UA counter style maps
// (LayoutCounter::NullableCounterStyle, core/layout/layout_counter.cc:103-113
// → StyleEngine::FindCounterStyleAcrossScopes, core/css/style_engine.cc:
// 4749-4771; the predefined styles are core/css/ua_counter_style_map.cc; all
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Mirrors WPT
// css-lists/counter-004 (georgian).
func TestCounterFunctionUsesCounterStyle(t *testing.T) {
	tests := []struct {
		name, style string
		value       int
		want        string
	}{
		{"georgian additive", "georgian", 1, "ა"},
		{"georgian top of range", "georgian", 19999, "ჵჰშჟთ"},
		{"georgian out of range falls back to decimal", "georgian", 20000, "20000"},
		{"predefined symbol", "disc", 1, "•"},
		{"cyclic ignores the value", "square", 7, "■"},
		{"disclosure", "disclosure-open", 1, "▾"},
		{"pad counts the negative sign", "decimal-leading-zero", -5, "-5"},
		{"numeric with non-ASCII digits", "arabic-indic", 42, "٤٢"},
		{"cjk-decimal out of range", "cjk-decimal", -3, "-3"},
		{"roman out of range", "upper-roman", 4000, "4000"},
		{"lower-greek is alphabetic", "lower-greek", 25, "αα"},
		{"upper-armenian algorithm", "armenian", 1984, "ՌՋՁԴ"},
		{"hebrew algorithm", "hebrew", 5, "ה"},
		{"simp-chinese-informal algorithm", "simp-chinese-informal", 110, "一百一十"},
		{"simp-chinese-informal full int range", "simp-chinese-informal", 10000, "一万"},
		{"korean negative", "korean-hangul-formal", -21, "마이너스 이십일"},
		{"ethiopic-numeric algorithm", "ethiopic-numeric", 100, "፻"},
		{"extends a predefined style", "urdu", 12, "۱۲"},
		{"none generates nothing", "none", 3, ""},
		{"unknown name is decimal", "no-such-style", 3, "3"},
		{"predefined names match ASCII case-insensitively", "GEORGIAN", 2, "ბ"},
		{"author style", "stars", 2, "**"},
		{"author style extending a predefined one", "padded-georgian", 2, "__ბ"},
		{"author fallback cycle ends at decimal", "loop-a", 5, "5"},
		{"escaped author name", `a\.b`, 5, "X"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fl := layoutFallbackHTML(t, `<!DOCTYPE html><style>
				@counter-style stars { system: symbolic; symbols: "*"; }
				@counter-style padded-georgian { system: extends georgian; pad: 3 "_"; }
				@counter-style loop-a { system: fixed; symbols: "x"; fallback: loop-b; }
				@counter-style loop-b { system: fixed; symbols: "y"; fallback: loop-a; }
				@counter-style a\.b { system: cyclic; symbols: "X"; }
				div { counter-reset: c `+strconv.Itoa(tt.value)+`; }
				div::before { content: counter(c, `+tt.style+`); }
			</style><body><div></div></body>`, nil)
			if got := strings.Join(pseudoTexts(fl.root, "::before"), "|"); got != tt.want {
				t.Errorf("counter(c, %s) for %d = %q, want %q", tt.style, tt.value, got, tt.want)
			}
		})
	}
}

// list-style-type names a counter style through the same maps, and a name
// that matches no counter style is 'decimal' (ListStyleTypeData::
// GetCounterStyle → StyleEngine::FindCounterStyleAcrossScopes,
// core/css/style_engine.cc:4749-4771 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the marker text carries the
// style's prefix and suffix (ListMarker::MarkerText,
// core/layout/list/list_marker.cc:159-215).
func TestListStyleTypeUsesCounterStyle(t *testing.T) {
	tests := []struct{ listStyleType, want string }{
		{"georgian", "ბ."},
		{"lower-armenian", "բ."},
		{"cjk-decimal", "二、"},
		{"korean-hangul-formal", "이,"},
		{"ethiopic-numeric", "፪/"},
		{"no-such-style", "2."},
		{"disc", "•"},
		{"DISC", "•"},
		{"Lower-Roman", "ii."},
		{`"x"`, "x"},
	}
	for _, tt := range tests {
		t.Run(tt.listStyleType, func(t *testing.T) {
			fl := layoutFallbackHTML(t, `<!DOCTYPE html><style>
				li { list-style-type: `+tt.listStyleType+`; }
			</style><body><ol><li>a</li><li>b</li></ol></body>`, nil)
			got := pseudoTexts(fl.root, "::marker")
			if len(got) != 2 || got[1] != tt.want {
				t.Errorf("list-style-type: %s markers %q, want the second to be %q", tt.listStyleType, got, tt.want)
			}
		})
	}
}

// counters() with the style `none` still joins its (empty) values with the
// separator (LayoutCounter::GenerateCounterText with a null counter style,
// core/layout/layout_counter.cc:50-56, :82-95 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCountersNoneKeepsSeparators(t *testing.T) {
	fl := layoutFallbackHTML(t, `<!DOCTYPE html><style>
		div { counter-reset: c 1; }
		span::before { content: "[" counters(c, ".", none) "]"; }
	</style><body><div><div><div><span></span></div></div></div></body>`, nil)
	if got := strings.Join(pseudoTexts(fl.root, "::before"), "|"); got != "[..]" {
		t.Errorf("counters(c, \".\", none) = %q, want %q", got, "[..]")
	}
}
