package layout

import "testing"

// rubyAtomicRects lays out body inside a 400px-wide 16px/1 Ahem block at the
// page origin and returns the block's rect and the rects of #a.
func rubyAtomicRects(t *testing.T, body string) (container fragRect, a []fragRect) {
	t.Helper()
	r := oofPageRects(t, `<!DOCTYPE html><body style="margin:0">`+
		`<div id="c" style="font:16px/1 Ahem;width:400px">`+body+`</div>`)
	if len(r["c"]) == 0 {
		t.Fatal("no box for #c")
	}
	return r["c"][0], r["a"]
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
// top. The column starts after "x" (16px).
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
			if want := (fragRect{16, 0, 160, 10}); a[0] != want {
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
	// 16 (x) + 5 + 20 + 3 + 7.
	if want := (fragRect{51, 0, 20, 10}); a[0] != want {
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
		{"annotation", `x<ruby>ab<rt><span style="display:inline-block;width:160px;height:10px">` + abs + `</span></rt></ruby>`, fragRect{16, 0, 5, 5}},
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
	if want := (fragRect{16, 0, 40, 10}); a[0] != want {
		t.Errorf("#a: got %+v, want %+v", a[0], want)
	}
	if want := (fragRect{0, 0, 400, 46}); c != want {
		t.Errorf("#c: got %+v, want %+v", c, want)
	}
}
