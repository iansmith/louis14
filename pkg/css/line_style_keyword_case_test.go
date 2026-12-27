package css

import "testing"

// LOU-1555: a line-style keyword is matched without regard to ASCII case and
// an invalid one is dropped, both when the declaration is parsed
// (CSSParserFastPaths::IsValidKeywordPropertyAndValue,
// core/css/parser/css_parser_fast_paths.cc:1158-1168 and :1277-1280 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Chrome 159 computes every
// value below from the same declarations.

func TestLineStyleKeywords_Border(t *testing.T) {
	for _, tc := range []struct {
		name, declarations string
		want               BorderStyleEdge
	}{
		{"upper case", `border-style:NONE`, BorderStyleEdge{"none", "none", "none", "none"}},
		{"mixed case shorthand", `border-style:Solid DASHED none Double`, BorderStyleEdge{"solid", "dashed", "none", "double"}},
		{"longhands", `border-top-style:HIDDEN;border-left-style:InSeT`, BorderStyleEdge{"hidden", "none", "none", "inset"}},
		{"logical", `border-style:solid;border-block-start-style:NONE;border-inline-start-style:DOTTED;border-inline-end-style:None`, BorderStyleEdge{"none", "none", "solid", "dotted"}},
		{"side shorthand", `border-top:1px SOLID`, BorderStyleEdge{"solid", "none", "none", "none"}},
		{"var()", `--s:NoNe;border-style:solid;border-style:var(--s)`, BorderStyleEdge{"none", "none", "none", "none"}},
		{"var() longhand", `--s:DOTTED;border-top-style:var(--s)`, BorderStyleEdge{"dotted", "none", "none", "none"}},
		// The border getter reads an unknown keyword as solid, so the valid
		// declaration before the invalid one is dotted.
		{"invalid keyword is dropped", `border-style:dotted;border-style:bogus`, allSides("dotted")},
		{"invalid longhand is dropped", `border-style:dotted;border-top-style:wavy`, allSides("dotted")},
		{"CSS-wide keyword", `border-style:solid;border-top-style:INITIAL`, BorderStyleEdge{"none", "solid", "solid", "solid"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := targetStyle(t, `<div id=t style="`+tc.declarations+`">x</div>`).GetBorderStyle()
			if got != tc.want {
				t.Errorf("%s: styles = %+v, want %+v", tc.declarations, got, tc.want)
			}
		})
	}
}

// A sheet's declarations go through the same parser as a style attribute's.
func TestLineStyleKeywords_StyleSheet(t *testing.T) {
	style := targetStyle(t, `<style>div { border-style: DOUBLE; column-rule-style: Ridge; outline-style: GROOVE }</style><div id=t>x</div>`)
	if got := style.GetBorderStyle(); got.Top != "double" {
		t.Errorf("border-top-style = %q, want double", got.Top)
	}
	if got, _ := style.Get("column-rule-style"); got != "ridge" {
		t.Errorf("column-rule-style = %q, want ridge", got)
	}
	if got := style.GetOutlineStyle(); got != "groove" {
		t.Errorf("outline-style = %q, want groove", got)
	}
}

func TestLineStyleKeywords_ColumnRuleAndOutline(t *testing.T) {
	for _, tc := range []struct{ declarations, property, want string }{
		{`column-rule-style:NONE`, "column-rule-style", "none"},
		{`column-rule-style:SOLID`, "column-rule-style", "solid"},
		{`column-rule-style:solid;column-rule-style:wavy`, "column-rule-style", "solid"},
		{`column-rule-style:solid;column-rule-style:dashed solid`, "column-rule-style", "solid"},
		// The list and repeat() syntax of gap decorations is not dropped.
		{`column-rule-style:solid;column-rule-style:dashed, SOLID`, "column-rule-style", "dashed, solid"},
		{`column-rule-style:solid;column-rule-style:REPEAT(2, DaShEd)`, "column-rule-style", "repeat(2, dashed)"},
		{`outline-style:NONE`, "outline-style", "none"},
		{`outline-style:DaShEd`, "outline-style", "dashed"},
		{`outline-style:AUTO`, "outline-style", "auto"},
		// outline-style has auto and no hidden.
		{`outline-style:solid;outline-style:hidden`, "outline-style", "solid"},
	} {
		got, _ := targetStyle(t, `<div id=t style="`+tc.declarations+`">x</div>`).Get(tc.property)
		if got != tc.want {
			t.Errorf("%s: %s = %q, want %q", tc.declarations, tc.property, got, tc.want)
		}
	}
}
