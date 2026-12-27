package layout

import (
	"math"
	"testing"

	"louis14/pkg/geometry/layoutunit"
)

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
// third_party/blink/renderer/core/layout/inline/line_breaker.cc:3593-3598 @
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
	// ApplyJustificationInternal, justification_utils.cc:290-300): the inset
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
		// ruby-align inherited from further up, and reset: `initial` is
		// space-around, not the parent's value; `unset` inherits.
		{"inherited from an ancestor", `<div style="ruby-align:center">` +
			rubyAlignColumn("", "", base, rubyAlignMarks) + `</div>`, at(49, 75, 101)},
		{"unset on rt under center", `<div style="ruby-align:center">` +
			rubyAlignColumn("", "ruby-align:unset", base, rubyAlignMarks) + `</div>`, at(49, 75, 101)},
		{"initial on rt under center", `<div style="ruby-align:center">` +
			rubyAlignColumn("", "ruby-align:initial", base, rubyAlignMarks) + `</div>`, spaceAround},
		{"initial on ruby under center", `<div style="ruby-align:center">` +
			rubyAlignColumn("ruby-align:initial", "", base, rubyAlignMarks) + `</div>`, spaceAround},
		{"all: initial on rt under center", `<div style="ruby-align:center"><ruby>` + base +
			`<rt style="all:initial;display:ruby-text;font:16px/1 Ahem">` + rubyAlignMarks + `</rt></ruby></div>`, spaceAround},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}

// TestRubyAnnotationLine_RubyAlignInset: the inset of a space-around ruby
// text line is capped at two of its ems on each line (`inset = std::min(
// LayoutUnit(2 * line_info.LineStyle().FontSize()), inset)`,
// blink::ApplyJustificationInternal, justification_utils.cc:295-299 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and a line with no
// justification opportunity is centred (`return space / 2`, :282-287).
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
// line_breaker.cc:3583 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Already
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

// TestApplyRubyAlign_LineEdges covers the insets of a ruby line on an edge of a
// justified line (https://drafts.csswg.org/css-ruby/#line-edge) and `start` in a
// right-to-left line. Expected values follow blink::ApplyRubyAlign
// (third_party/blink/renderer/core/layout/inline/ruby_utils.cc:629-718 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) as read; TestJustification_Ruby has
// such lines as Chrome lays them out.
//
// The line is "a b": 60px wide in a 160px column, one opportunity, so a ruby
// base's inset is 100 / 2 and the space takes the other 50.
func TestApplyRubyAlign_LineEdges(t *testing.T) {
	const textContent = "a b"
	fonts := notoSerifFonts(t)
	registerTestFont(t, fonts, "Ahem", "Ahem.ttf")
	line := func(rubyAlign string, dir Direction) *LineInfo {
		style := newFontTestStyle(fonts, map[string]string{"font-family": "Ahem", "font-size": "20px", "ruby-align": rubyAlign})
		l := &LineInfo{
			Results: []InlineItemResult{{Item: &InlineItem{Type: InlineItemText, Style: style}, TextStart: 0, TextEnd: len(textContent),
				InlineSize: 60, shapeResult: textShapeResult(textContent, style, 0, fonts).View()}},
			HasContent:          true,
			Width:               60,
			LineStyle:           style,
			IsRubyBase:          true,
			BaseDirection:       dir,
			endOffsetForJustify: len(textContent),
		}
		l.TextAlign = l.GetTextAlign()
		return l
	}
	for _, tc := range []struct {
		name                 string
		line                 *LineInfo
		onStart, onEnd       bool
		left, right, expands float64
	}{
		{"no edge", line("space-around", DirectionLTR), false, false, 25, 25, 50},
		{"start edge", line("space-around", DirectionLTR), true, false, 0, 50, 50},
		{"end edge", line("space-around", DirectionLTR), false, true, 50, 0, 50},
		// On both edges the line is justified edge to edge, as space-between.
		{"both edges", line("space-around", DirectionLTR), true, true, 0, 0, 100},
		{"start, ltr", line("start", DirectionLTR), false, false, 0, 100, 0},
		{"start, rtl", line("start", DirectionRTL), false, false, 100, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			left, right := ApplyRubyAlign(160, tc.onStart, tc.onEnd, tc.line, textContent)
			expands := tc.line.Results[0].InlineSize - 60
			if left != tc.left || right != tc.right || expands != tc.expands || tc.line.Width != 60+expands {
				t.Errorf("got (%v, %v), widened by %v to %v, want (%v, %v), widened by %v", left, right, expands, tc.line.Width, tc.left, tc.right, tc.expands)
			}
		})
	}
}

// TestRubyBaseLine_RubyAlignReadsOnlyTheRuby: the base line's ruby-align is
// the ruby's, whatever inline boxes the base holds: Blink overrides the base
// line's style with the line breaker's current style where the column opens
// (`base_line.OverrideLineStyle(*current_style_)`,
// blink::LineBreaker::AddRubyColumnResult, third_party/blink/renderer/core/
// layout/inline/line_breaker.cc:3583 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A ruby-align on an <rb> or a
// <span> in the base does nothing; css-ruby/ruby-align-001a.html, which
// expects it to, fails in Chrome.
//
// The base is 36px in a 160px column: space-around insets it 124 / 4 on each
// side and the space takes 62; center puts it at 62. Measured in Chrome 157.
func TestRubyBaseLine_RubyAlignReadsOnlyTheRuby(t *testing.T) {
	base := rubyIB("p", 10, 10, "") + " " + rubyIB("q", 10, 10, "")
	rt := `<rt>` + rubyIB("", 160, 10, "") + `</rt>`
	spaceAround := map[string]fragRect{"p": {31, 13, 10, 10}, "q": {119, 13, 10, 10}}
	center := map[string]fragRect{"p": {62, 13, 10, 10}, "q": {88, 13, 10, 10}}
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		{"start on rb", `<ruby><rb style="ruby-align:start">` + base + `</rb>` + rt + `</ruby>`, spaceAround},
		{"start on a span", `<ruby><span style="ruby-align:start">` + base + `</span>` + rt + `</ruby>`, spaceAround},
		{"start on rb, center inherited by the ruby", `<div style="ruby-align:center"><ruby><rb style="ruby-align:start">` +
			base + `</rb>` + rt + `</ruby></div>`, center},
		{"space-around on rb, center inherited by the ruby", `<div style="ruby-align:center"><ruby><rb style="ruby-align:space-around">` +
			base + `</rb>` + rt + `</ruby></div>`, center},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}

// TestRubyAnnotationLine_JustifiedTextKeepsItsWidth: a justified ruby line
// grows by its expansion only: the text of a justified item takes the width
// the column was sized from, so what follows it stays in place. Blink adds
// the expansion to the item's shape result and inline size (JustifyResults,
// third_party/blink/renderer/core/layout/inline/justification_utils.cc:115-178 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); it does not measure the text
// again. With the initial ruby-align the line is inset equally on both
// sides, so the marks before and after the text are equally far from the
// column's edges, but for the 1/64px that the LayoutUnits of the line's items
// can lack: Chrome 159 has the line with letter-spacing 6.65625px from the start
// and 6.671875px from the end.
func TestRubyAnnotationLine_JustifiedTextKeepsItsWidth(t *testing.T) {
	marks := func(text string) string { return rubyIB("p", 10, 10, "") + text + rubyIB("q", 10, 10, "") }
	for _, tc := range []struct {
		name, body string
		// start and end give a rect's extent in the inline direction.
		start, end func(fragRect) float64
	}{
		// The spacing between a word and the space after it is part of the
		// item's width.
		{"letter-spacing", `<ruby>` + rubyIB("", 160, 20, "") +
			`<rt style="font-size:16px;letter-spacing:4px">` + marks("X X X") + `</rt></ruby>`,
			func(r fragRect) float64 { return r.x }, func(r fragRect) float64 { return r.x + r.w }},
		// Upright text in a vertical line advances by its vertical advances.
		{"upright vertical text", `<div style="writing-mode:vertical-rl;text-orientation:upright;height:300px"><ruby>` +
			rubyIB("", 20, 160, "") + `<rt style="font:16px sans-serif">` + marks("ii ii ii") + `</rt></ruby></div>`,
			func(r fragRect) float64 { return r.y }, func(r fragRect) float64 { return r.y + r.h }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := rubyPageRects(t, tc.body)
			if len(r["p"]) != 1 || len(r["q"]) != 1 {
				t.Fatalf("want one box each for #p and #q, got %v and %v", r["p"], r["q"])
			}
			before, after := tc.start(r["p"][0]), 160-tc.end(r["q"][0])
			if before <= 0 || math.Abs(before-after) > layoutunit.Epsilon {
				t.Errorf("inset before the line %v, after it %v: want them equal and positive", before, after)
			}
		})
	}
}
