package layout

import "testing"

// rubyAlignMarks is an annotation of three 10px inline-blocks separated by
// spaces. In 16px Ahem a space is 16px, so it is 62px wide with two
// justification opportunities.
var rubyAlignMarks = rubyIB("p", 10, 10, "") + " " + rubyIB("q", 10, 10, "") + " " + rubyIB("r", 10, 10, "")

// rubyAlignColumn is a ruby whose base is base and whose 16px ruby text is
// annotation, with the given styles on the ruby and the rt.
func rubyAlignColumn(rubyStyle, rtStyle, base, annotation string) string {
	return `<ruby style="` + rubyStyle + `">` + base +
		`<rt style="font-size:16px;` + rtStyle + `">` + annotation + `</rt></ruby>`
}

// TestRubyAnnotationLine_RubyAlign: a ruby annotation narrower than its
// column is aligned by the ruby-align and text-align of the ruby-text box's
// own style. Blink makes that the annotation line's style
// (`annotation_line_list[i].OverrideLineStyle(*annotation_object.Style())`,
// blink::LineBreaker::AddRubyColumnResult,
// third_party/blink/renderer/core/layout/inline/line_breaker.cc:3594-3597 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and aligns the line with
// blink::ApplyRubyAlign (ruby_utils.cc:629-718, called by
// LogicalLineBuilder::PlaceRubyAnnotation, logical_line_builder.cc:643-649),
// whose text-align is blink::LineInfo::GetTextAlign (line_info.cc:109-125).
//
// The base is 160px and the annotation 62px, so there are 98px to share.
// Expected positions measured in Chrome 157.
func TestRubyAnnotationLine_RubyAlign(t *testing.T) {
	base := rubyIB("", 160, 20, "")
	// The three marks at these inline offsets, 3px from the line's top.
	at := func(p, q, r float64) map[string]fragRect {
		return map[string]fragRect{"p": {p, 3, 10, 10}, "q": {q, 3, 10, 10}, "r": {r, 3, 10, 10}}
	}
	// ruby-align: space-around on ruby text (JustificationTarget::kRubyText,
	// ApplyJustificationInternal, justification_utils.cc:283-297): the inset
	// is 98 / 3 capped at two ruby-text ems (32), half of it on each side,
	// and each space takes (98 - 32) / 2.
	spaceAround := at(16, 75, 134)
	// space-between: no inset, each space takes 98 / 2.
	spaceBetween := at(0, 75, 150)
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		{"start on rt", rubyAlignColumn("", "ruby-align:start", base, rubyAlignMarks), at(0, 26, 52)},
		{"center on rt", rubyAlignColumn("", "ruby-align:center", base, rubyAlignMarks), at(49, 75, 101)},
		{"space-between on rt", rubyAlignColumn("", "ruby-align:space-between", base, rubyAlignMarks), spaceBetween},
		{"space-around on rt", rubyAlignColumn("", "ruby-align:space-around", base, rubyAlignMarks), spaceAround},
		{"initial", rubyAlignColumn("", "", base, rubyAlignMarks), spaceAround},
		// ruby-align is inherited, so the ruby's value reaches the rt.
		{"start on ruby", rubyAlignColumn("ruby-align:start", "", base, rubyAlignMarks), at(0, 26, 52)},
		{"space-between on ruby", rubyAlignColumn("ruby-align:space-between", "", base, rubyAlignMarks), spaceBetween},
		// With the initial ruby-align, a text-align other than start or
		// justify is respected (line_info.cc:113-121).
		{"text-align center", rubyAlignColumn("", "text-align:center", base, rubyAlignMarks), at(49, 75, 101)},
		{"text-align right", rubyAlignColumn("", "text-align:right", base, rubyAlignMarks), at(98, 124, 150)},
		{"text-align end", rubyAlignColumn("", "text-align:end", base, rubyAlignMarks), at(98, 124, 150)},
		{"text-align justify", rubyAlignColumn("", "text-align:justify", base, rubyAlignMarks), spaceAround},
		// Any other ruby-align wins over text-align.
		{"text-align center, space-between", rubyAlignColumn("", "text-align:center;ruby-align:space-between", base, rubyAlignMarks), spaceBetween},
		{"text-align center, start", rubyAlignColumn("", "text-align:center;ruby-align:start", base, rubyAlignMarks), at(0, 26, 52)},
		// `ruby > rt { text-align: start }` in the UA sheet (html.css:1748-1752)
		// stops an inherited text-align reaching the annotation.
		{"inherited text-align center", `<div style="text-align:center;width:160px">` +
			rubyAlignColumn("", "", base, rubyAlignMarks) + `</div>`, spaceAround},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}

// TestRubyAnnotationLine_RubyAlignInset: the inset of a space-around ruby
// text line is capped at two of its ems on each line (`inset = std::min(
// LayoutUnit(2 * line_info.LineStyle().FontSize()), inset)`,
// blink::ApplyJustificationInternal, justification_utils.cc:291-293 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a line with no
// justification opportunity is centred (`return space / 2`, :276-281).
// Measured in Chrome 157.
func TestRubyAnnotationLine_RubyAlignInset(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		// 300px base, 36px annotation with one space: 264px to share. The
		// inset is 264 / 2 capped at 32, so 16 on each side, and the space
		// takes the other 232.
		{"capped", rubyAlignColumn("", "", rubyIB("", 300, 20, ""),
			rubyIB("p", 10, 10, "")+" "+rubyIB("q", 10, 10, "")),
			map[string]fragRect{"p": {16, 3, 10, 10}, "q": {274, 3, 10, 10}}},
		{"no opportunity", rubyAlignColumn("", "", rubyIB("", 160, 20, ""), rubyIB("p", 10, 10, "")),
			map[string]fragRect{"p": {75, 0, 10, 10}}},
		{"no opportunity, space-between", rubyAlignColumn("", "ruby-align:space-between", rubyIB("", 160, 20, ""), rubyIB("p", 10, 10, "")),
			map[string]fragRect{"p": {75, 0, 10, 10}}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}

// TestRubyBaseLine_RubyAlignIgnoresRubyText: the base line is aligned by the
// ruby's style, not the ruby text's (`base_line.OverrideLineStyle(
// *current_style_)`, blink::LineBreaker::AddRubyColumnResult,
// line_breaker.cc:3581 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Already
// so before annotation lines were aligned; pinned here. The base is 36px in a
// 160px column: space-around on a ruby base has no cap, so the inset is
// 124 / 2, half on each side. Measured in Chrome 157.
func TestRubyBaseLine_RubyAlignIgnoresRubyText(t *testing.T) {
	base := rubyIB("p", 10, 10, "") + " " + rubyIB("q", 10, 10, "")
	rt := rubyIB("", 160, 10, "")
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		{"start on rt", `<ruby>` + base + `<rt style="ruby-align:start">` + rt + `</rt></ruby>`,
			map[string]fragRect{"p": {31, 13, 10, 10}, "q": {119, 13, 10, 10}}},
		{"start on ruby", `<ruby style="ruby-align:start">` + base + `<rt>` + rt + `</rt></ruby>`,
			map[string]fragRect{"p": {0, 13, 10, 10}, "q": {26, 13, 10, 10}}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}
