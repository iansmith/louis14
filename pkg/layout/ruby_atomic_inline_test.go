package layout

import (
	"fmt"
	"testing"
)

// rubyAtomicRects lays out body inside a 400px-wide 16px/1 Ahem block at the
// page origin and returns the block's rect and the rects of #a.
func rubyAtomicRects(t *testing.T, body string) (container fragRect, a []fragRect) {
	t.Helper()
	r := rubyPageRects(t, body)
	return r["c"][0], r["a"]
}

// rubyPageRects lays out body as rubyAtomicRects does and returns the rects
// of every element with an id, the block being "c".
func rubyPageRects(t *testing.T, body string) map[string][]fragRect {
	t.Helper()
	r := oofPageRects(t, rubyPage(body))
	if len(r["c"]) == 0 {
		t.Fatal("no box for #c")
	}
	return r
}

// rubyPage is the page the ruby tests lay out: body in #c, a 400px-wide
// block of 16px/1 Ahem at the page origin.
func rubyPage(body string) string {
	return `<!DOCTYPE html><body style="margin:0">` +
		`<div id="c" style="font:16px/1 Ahem;width:400px">` + body + `</div>`
}

// expectRubyRects lays out body as rubyAtomicRects does and checks the rect
// of the first box of each element named in want (a block's own box comes
// before the boxes of its text).
func expectRubyRects(t *testing.T, body string, want map[string]fragRect) {
	t.Helper()
	got := rubyPageRects(t, body)
	for id, w := range want {
		if g := got[id]; len(g) == 0 {
			t.Errorf("#%s: no box", id)
		} else if g[0] != w {
			t.Errorf("#%s: got %+v, want %+v", id, g[0], w)
		}
	}
}

// rubyIB is an empty inline-block of the given size, whose baseline is its
// block-end margin edge.
func rubyIB(id string, w, h float64, style string) string {
	return fmt.Sprintf(`<span id="%s" style="display:inline-block;width:%gpx;height:%gpx;%s"></span>`, id, w, h, style)
}

// TestRubyAnnotationLine_PlacesAtomicInline: an atomic inline in a ruby
// annotation is placed on the annotation line and sizes it. Blink builds the
// annotation line with the ordinary line builder
// (blink::LogicalLineBuilder::PlaceRubyAnnotation → CreateLine →
// HandleItemResults → PlaceAtomicInline,
// third_party/blink/renderer/core/layout/inline/logical_line_builder.cc:637-676,
// :466-528 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the annotation
// line's height is the em height of its items, which for an atomic inline is
// its box around the baseline (ComputeEmHeight, ruby_utils.cc:109-128).
//
// 16px Ahem: strut and base em height are 13 above and 3 below the baseline.
// The annotation is a 160x10 empty inline-block: its baseline is its bottom
// edge, so the annotation line is 10 above and 0 below. The line is
// 13 + 10 = 23 above the baseline and 3 below, and the inline-block is at its
// top. The column starts after "x" (16px), which its annotation overhangs by
// half a ruby-text em (4px, blink::GetOverhang, ruby_utils.cc:259-308 @ same
// SHA).
func TestRubyAnnotationLine_PlacesAtomicInline(t *testing.T) {
	for _, tc := range []struct{ name, rt string }{
		{"inline-block", `<span id="a" style="display:inline-block;width:160px;height:10px"></span>`},
		// A block in ruby-text is inlinified to an inline-block.
		{"inlinified div", `<div id="a" style="width:160px;height:10px"></div>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, a := rubyAtomicRects(t, `x<ruby>ab<rt>`+tc.rt+`</rt></ruby>`)
			if len(a) != 1 {
				t.Fatalf("#a: want 1 box, got %d (%v)", len(a), a)
			}
			if want := (fragRect{12, 0, 160, 10}); a[0] != want {
				t.Errorf("#a: got %+v, want %+v", a[0], want)
			}
			if want := (fragRect{0, 0, 400, 26}); c != want {
				t.Errorf("#c: got %+v, want %+v", c, want)
			}
		})
	}
}

// TestRubyBaseLine_PlacesAtomicInline: an atomic inline in a ruby base is an
// item of the line. Blink handles the base line's item results with the
// line's own HandleItemResults (blink::LogicalLineBuilder::PlaceRubyColumn,
// logical_line_builder.cc:598-600 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so PlaceLayoutResult (:506-528)
// unites the box's baseline metrics into the line and places it on the
// baseline; the over annotation then sits on the base's em height, which for
// an atomic inline is its box (ComputeEmHeight, ruby_utils.cc:109-128).
//
// The base is a 30x40 empty inline-block (40 above the baseline). The
// annotation "x" is 8px Ahem: em height 6 above and 2 below. The line is
// 40 + 8 = 48 above the baseline and 3 below (the strut's descent).
func TestRubyBaseLine_PlacesAtomicInline(t *testing.T) {
	c, a := rubyAtomicRects(t, `x<ruby><span id="a" style="display:inline-block;width:30px;height:40px"></span><rt>x</rt></ruby>`)
	if len(a) != 1 {
		t.Fatalf("#a: want 1 box, got %d (%v)", len(a), a)
	}
	if want := (fragRect{16, 8, 30, 40}); a[0] != want {
		t.Errorf("#a: got %+v, want %+v", a[0], want)
	}
	if want := (fragRect{0, 0, 400, 51}); c != want {
		t.Errorf("#c: got %+v, want %+v", c, want)
	}
}

// TestRubyAnnotationLine_AtomicInlineMargins: the inline margins of an atomic
// inline in a ruby line offset it and the content after it, as on any line
// (PlaceAtomicInline places the result at box->margins.inline_start,
// logical_line_builder.cc:482-484 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestRubyAnnotationLine_AtomicInlineMargins(t *testing.T) {
	_, a := rubyAtomicRects(t, `x<ruby>ab<rt>`+
		`<span style="display:inline-block;width:20px;height:10px;margin:0 3px 0 5px"></span>`+
		`<span id="a" style="display:inline-block;width:20px;height:10px;margin-left:7px"></span>`+
		`</rt></ruby>`)
	if len(a) != 1 {
		t.Fatalf("#a: want 1 box, got %d (%v)", len(a), a)
	}
	// 16 (x) - 4 (the annotation's overhang of x) + 5 + 20 + 3 + 7.
	if want := (fragRect{47, 0, 20, 10}); a[0] != want {
		t.Errorf("#a: got %+v, want %+v", a[0], want)
	}
}

// TestRubyLine_AtomicInlinePropagatesOutOfFlow: an absolutely positioned
// descendant of an atomic inline in a ruby line reaches its containing block,
// as it does from an atomic inline on any line (the line box propagates the
// child result's out-of-flow descendants, FragmentBuilder::
// PropagateOOFPositionedInfo, core/layout/fragment_builder.cc:762 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). With no insets it sits at its
// static position, the inline-block's content box origin.
func TestRubyLine_AtomicInlinePropagatesOutOfFlow(t *testing.T) {
	const abs = `<span id="a" style="position:absolute;width:5px;height:5px"></span>`
	for _, tc := range []struct {
		name, body string
		want       fragRect
	}{
		{"annotation", `x<ruby>ab<rt><span style="display:inline-block;width:160px;height:10px">` + abs + `</span></rt></ruby>`, fragRect{12, 0, 5, 5}},
		{"base", `x<ruby><span style="display:inline-block;width:30px;height:40px">` + abs + `</span><rt>x</rt></ruby>`, fragRect{16, 8, 5, 5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, a := rubyAtomicRects(t, tc.body)
			if len(a) != 1 {
				t.Fatalf("#a: want 1 box, got %d (%v)", len(a), a)
			}
			if a[0] != tc.want {
				t.Errorf("#a: got %+v, want %+v", a[0], tc.want)
			}
		})
	}
}

// TestRubyAnnotationLine_AtomicInlineOverflow: the em height of an atomic
// inline is taken from its scrollable overflow, not its border box
// (ComputeEmHeight, ruby_utils.cc:116-127 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The annotation is a 40x10
// inline-block whose 30px-tall child overflows it by 20px: 10 above its
// baseline (its bottom edge) and 20 below. The annotation line is therefore
// 30 tall above the base's em height (13), so the line is 43 above the
// baseline and 3 below, with the inline-block at its top.
func TestRubyAnnotationLine_AtomicInlineOverflow(t *testing.T) {
	c, a := rubyAtomicRects(t, `x<ruby>ab<rt>`+
		`<span id="a" style="display:inline-block;width:40px;height:10px"><div style="height:30px"></div></span>`+
		`</rt></ruby>`)
	if len(a) != 1 {
		t.Fatalf("#a: want 1 box, got %d (%v)", len(a), a)
	}
	if want := (fragRect{12, 0, 40, 10}); a[0] != want {
		t.Errorf("#a: got %+v, want %+v", a[0], want)
	}
	if want := (fragRect{0, 0, 400, 46}); c != want {
		t.Errorf("#c: got %+v, want %+v", c, want)
	}
}

// TestRubyLine_AnnotationsShareBaseline: the annotations of the ruby columns
// on a line are one ruby line, with one baseline. Blink unites the em heights
// of every column's annotation items into the ruby line's metrics
// (blink::RubyBlockPositionCalculator::RubyLine::UpdateMetrics,
// third_party/blink/renderer/core/layout/inline/ruby_utils.cc:1385-1404 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and moves all of them by one
// offset (PlaceLines, :1143-1153), so a shorter annotation sits on the base
// like a taller one beside it, not at the top of the line.
//
// The annotations are 60 and 10 tall on a 16px Ahem base (13 above the
// baseline, 3 below): the line is 13 + 60 above the baseline, and both
// annotations end 60 from its top. Each is centred on its 32px base.
// Checked in Chrome 157.
func TestRubyLine_AnnotationsShareBaseline(t *testing.T) {
	expectRubyRects(t, `<ruby>ab<rt>`+rubyIB("a", 20, 60, "")+`</rt></ruby>`+
		`<ruby>cd<rt>`+rubyIB("b", 20, 10, "")+`</rt></ruby>`,
		map[string]fragRect{
			"c": {0, 0, 400, 76},
			"a": {6, 0, 20, 60},
			"b": {38, 50, 20, 10},
		})
}

// TestRubyLine_AnnotationsSitOnTallestBase: the over annotations of a line
// sit on one em height, that of the base items of all its ruby columns
// (ComputeLogicalLineEmHeight(base_line_items, BaseIndexList()) in
// blink::RubyBlockPositionCalculator::PlaceLines, ruby_utils.cc:1137-1142 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; BaseIndexList holds every
// column's base items, MaybeRecordBaseIndexes, :1374-1383), not each on its
// own column's base.
//
// The first base is a 40px inline-block, the second 16px Ahem text: both 8px
// annotations are above the 40px one. Checked in Chrome 157.
func TestRubyLine_AnnotationsSitOnTallestBase(t *testing.T) {
	expectRubyRects(t, `<ruby>`+rubyIB("a", 20, 40, "")+`<rt>`+rubyIB("t", 8, 8, "")+`</rt></ruby>`+
		`<ruby>cd<rt>`+rubyIB("b", 8, 8, "")+`</rt></ruby>`,
		map[string]fragRect{
			"c": {0, 0, 400, 51},
			"a": {0, 8, 20, 40},
			"t": {6, 0, 8, 8},
			"b": {32, 0, 8, 8},
		})
}

// TestRubyLine_EmptyBaseUsesLineBoxMetrics: when the base items have no em
// height, annotations sit on the line box instead (`if
// (!em_height.LineHeight()) em_height = line_box_metrics;`,
// blink::RubyBlockPositionCalculator::PlaceLines, ruby_utils.cc:1139-1141 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Checked in Chrome 157.
func TestRubyLine_EmptyBaseUsesLineBoxMetrics(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		// The line box is the strut: 13 above the baseline, 3 below.
		{"line-height 1", `x<ruby><rt>` + rubyIB("t", 8, 8, "") + `</rt></ruby>`,
			map[string]fragRect{"c": {0, 0, 400, 24}, "t": {16, 0, 8, 8}}},
		// With 12px of half-leading the line box is 25 above the baseline.
		{"line-height 40px", `<div id="d" style="line-height:40px">x<ruby><rt>` + rubyIB("t", 8, 8, "") + `</rt></ruby></div>`,
			map[string]fragRect{"d": {0, 0, 400, 48}, "t": {16, 0, 8, 8}}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}

// TestRubyBaseLine_AtomicInlineVerticalAlign: the em height of an atomic
// inline in a ruby base is measured from where the box is in the line, not
// from its baseline: blink::ComputeEmHeight reads the item's block offset
// (ruby_utils.cc:125-127 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// by then holds its vertical-align shift (LogicalLineBuilder::CreateLine runs
// before PlaceLines, inline_layout_algorithm.cc:373-417). The annotation
// overflow then moves the whole line box, so a box aligned to the line's top
// stays under the annotation. Checked in Chrome 157.
//
// A vertical-align length is not tested here: the line's metrics do not yet
// include an atomic inline's own baseline shift on any line (css-ruby
// decision log S19), so the line is the wrong height before ruby is involved.
func TestRubyBaseLine_AtomicInlineVerticalAlign(t *testing.T) {
	tall := rubyIB("", 10, 80, "")
	anno := `<rt>` + rubyIB("t", 8, 8, "") + `</rt></ruby>`
	for _, tc := range []struct {
		name, body string
		want       map[string]fragRect
	}{
		// The line box is 80 above the baseline and 3 below. The base box is
		// at its top, the annotation above that: the line grows by 8.
		{"top", tall + `<ruby>` + rubyIB("a", 30, 20, "vertical-align:top") + anno,
			map[string]fragRect{"c": {0, 0, 400, 91}, "a": {10, 8, 30, 20}, "t": {21, 0, 8, 8}}},
		// The base box is at the line's bottom, 17 above the baseline: the
		// annotation fits in the line.
		{"bottom", tall + `<ruby>` + rubyIB("a", 30, 20, "vertical-align:bottom") + anno,
			map[string]fragRect{"c": {0, 0, 400, 83}, "a": {10, 63, 30, 20}, "t": {21, 55, 8, 8}}},
	} {
		t.Run(tc.name, func(t *testing.T) { expectRubyRects(t, tc.body, tc.want) })
	}
}

// TestRubyAnnotationLine_AtomicInlineBlockOffset: the em height of an atomic
// inline in ruby-text is likewise measured from the box's block offset in the
// annotation line (blink::ComputeEmHeight, ruby_utils.cc:125-127 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the annotation line's
// metrics are united into a zero FontHeight (`metrics_ = FontHeight();` in
// RubyLine::UpdateMetrics, :1387; FontHeight() is zero, not Empty(),
// platform/fonts/font_height.h:18-25), so a side that ends short of the
// baseline counts as zero. Checked in Chrome 157.
func TestRubyAnnotationLine_AtomicInlineBlockOffset(t *testing.T) {
	for _, tc := range []struct {
		name, rt string
		want     map[string]fragRect
	}{
		// The box's baseline is its block-end margin edge, so the box is 17
		// to 7 above the annotation baseline: the annotation line is 17 above
		// its baseline and 0 (not -7) below, and the box ends 7 above the base.
		{"block-end margin", rubyIB("a", 20, 10, "margin-bottom:7px"),
			map[string]fragRect{"c": {0, 0, 400, 33}, "a": {22, 0, 20, 10}}},
		// The block-start margin is above the box and not in its overflow.
		{"block-start margin", rubyIB("a", 20, 10, "margin-top:7px"),
			map[string]fragRect{"c": {0, 0, 400, 26}, "a": {22, 0, 20, 10}}},
		// Raised 5px, the box is 15 to 5 above the annotation baseline.
		{"vertical-align length", rubyIB("a", 20, 10, "vertical-align:5px"),
			map[string]fragRect{"c": {0, 0, 400, 31}, "a": {22, 0, 20, 10}}},
		// A fractional block size is not rounded: the box ends on the base.
		{"fractional block size", rubyIB("a", 20, 10.5, ""),
			map[string]fragRect{"c": {0, 0, 400, 26.5}, "a": {22, 0, 20, 10.5}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			expectRubyRects(t, `x<ruby>ab<rt>`+tc.rt+`</rt></ruby>`, tc.want)
		})
	}
}
