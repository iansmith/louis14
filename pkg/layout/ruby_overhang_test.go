package layout

import "testing"

// TestRubyOverhang: a ruby annotation wider than its base overhangs the text
// beside the column, so the column takes less of the line than the
// annotation is wide. Blink computes the overhang of each side with
// blink::GetOverhang (third_party/blink/renderer/core/layout/inline/
// ruby_utils.cc:259-435 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), applies
// the start side when the column is added to the line if
// CanApplyStartOverhang allows it (:446-502;
// LineBreaker::AddRubyColumnResult, line_breaker.cc:3612-3636), and the end
// side when the next text is (CommitPendingEndOverhang, ruby_utils.cc:504-627;
// LineBreaker::HandleText, line_breaker.cc:1378-1384).
//
// 16px Ahem: the base X is 16px and the annotation XXXX, at the 8px of
// `ruby > rt { font-size: 50% }`, is 32px, so the column has 16px to spare
// and the base an inset of 8px on each side (ComputeRubyBaseInset). The
// expected positions follow from that code; they were not measured in Chrome.
func TestRubyOverhang(t *testing.T) {
	const column = `<ruby>X<rt id="t">XXXX</rt></ruby>`
	before := func(style string) string { return `<span id="before" style="` + style + `">X</span>` }
	after := func(style string) string { return `<span id="after" style="` + style + `">X</span>` }
	plain := before("") + column + after("")
	styled := func(style, body string) string { return `<span style="` + style + `">` + body + `</span>` }
	for _, tc := range []struct {
		name, body string
		// The inline offsets of the annotation and of the text after the
		// column.
		annotation, after float64
	}{
		// ruby-overhang: auto. Each side overhangs by the base's inset, at
		// most half an annotation em (4px) and half the text beside it
		// (CanApplyStartOverhang, :500; CommitPendingEndOverhang, :563-564).
		{"auto", plain, 12, 40},
		{"auto, narrow text before", before("font-size:4px") + column + after(""), 2, 30},
		{"auto, narrow text after", before("") + column + after("font-size:4px"), 12, 42},
		// Only text is overhung, and only by a column that is not the first
		// item of its line (:455-457, :472-474, :516-524).
		{"auto, at the line start", column + after(""), 0, 28},
		{"auto, atomic inline before", rubyIB("before", 16, 1, "") + column + after(""), 16, 44},
		{"auto, atomic inline after", before("") + column + rubyIB("after", 16, 1, ""), 12, 44},
		{"auto, column before", `<ruby>X<rt>XXXX</rt></ruby>` + column + after(""), 32, 60},
		// Text in a larger font than the ruby's is not overhung (:477-479,
		// :544-546).
		{"auto, larger text before", before("font-size:32px") + column + after(""), 32, 60},
		{"auto, larger text after", before("") + column + after("font-size:32px"), 12, 44},
		// ruby-align: start leaves the whole space at the end, and only that
		// side overhangs (:296-299); space-between never does (:271-272).
		{"auto, ruby-align start", styled("ruby-align:start", plain), 16, 44},
		{"auto, ruby-align space-between", styled("ruby-align:space-between", plain), 16, 48},
		// ruby-overhang: spaces overhangs only white space, by the whole
		// inset (8px) (:310-434, :570-626).
		{"spaces, no white space", styled("ruby-overhang:spaces", plain), 16, 48},
		{"spaces", styled("ruby-overhang:spaces", `<span id="before">X </span>`+column+`<span id="after"> X</span>`), 24, 48},
		{"spaces, at the line start", `<ruby style="ruby-overhang:spaces">X<rt id="t">XXXX</rt></ruby><span id="after"> X</span>`, 0, 24},
		// `none` is a legacy alias of `spaces`
		// (RubyOverhang::ParseSingleValue, core/css/properties/longhands/
		// longhands_custom.cc:11727-11744).
		{"none", styled("ruby-overhang:none", plain), 16, 48},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := rubyPageRects(t, tc.body)
			if len(got["t"]) == 0 || len(got["after"]) == 0 {
				t.Fatalf("no box for the annotation or the text after: %+v", got)
			}
			if x := got["t"][0].x; x != tc.annotation {
				t.Errorf("annotation at x=%v, want %v", x, tc.annotation)
			}
			if x := got["after"][0].x; x != tc.after {
				t.Errorf("text after the column at x=%v, want %v", x, tc.after)
			}
		})
	}
}

// TestRubyOverhang_ColumnEndsLine: a column that overhangs the text before
// it keeps its narrower size when the line removes its trailing collapsible
// space, which looks into a trailing column's base line
// (RemoveTrailingCollapsibleSpace, inline/line_breaker.cc:2592-2610 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The line is 16 + 32 - 4 wide,
// so right-aligned in 80px its annotation ends at the edge.
func TestRubyOverhang_ColumnEndsLine(t *testing.T) {
	got := rubyPageRects(t, `<div style="width:80px;text-align:right">X<ruby>X<rt id="t">XXXX</rt></ruby></div>`)
	if len(got["t"]) == 0 {
		t.Fatal("no box for the annotation")
	}
	if x := got["t"][0].x; x != 48 {
		t.Errorf("annotation at x=%v, want 48", x)
	}
}
