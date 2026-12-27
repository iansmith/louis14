package render

import (
	"math"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/layout"
)

// Tests capturing the rect-top contract for underline and overline paint
// geometry. Mirrors Blink's `TextDecorationInfo::ComputeLineData`
// (text_decoration_info.cc @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f),
// which builds the line as `gfx::RectF(start_point, SizeF(width, thickness))`
// — i.e. rect TOP at `start_point.y` and rect grows DOWN by `thickness`.
//
// Verifies the regression in css-text-decor/text-decoration-thickness-* where
// a centered-stroke implementation paints OUTSIDE the visible decorating box
// when the thickness greatly exceeds the box height (see
// text-decoration-thickness-underline-001: thickness=4em on a 1em box,
// `bottom: 3em` lifts the underline center above the box entirely).

// ahemDecorationInfo is the info of an 80px run in box, in Ahem at 20px, whose
// decorations are in the run's own font.
func ahemDecorationInfo(box *layout.Box) textDecorationInfo {
	info := newTextDecorationInfo(box, 80, 20, 16, 4)
	info.usedFont = usedFont{size: 20, ascent: 16, typoDescent: 4, scalingFactor: 1}
	return info
}

func TestUnderlineRectTop_GrowsDownFromLineY(t *testing.T) {
	// Ahem-like metrics at font-size 20px: ascent=16, descent=4.
	box := &layout.Box{Y: 0}
	info := ahemDecorationInfo(box)
	td := css.AppliedTextDecoration{
		Lines: css.TextDecorationLineUnderline,
		Style: "solid",
		Thickness: css.TextDecorationThickness{
			Kind: css.TextDecorationThicknessLength, Value: 80,
		},
	}

	rectTop := info.computeUnderlineLineY(td)
	thickness := info.computeThickness(td)

	// Blink-faithful: rect-top is the SAME value as computeUnderlineLineY
	// (which is Blink's `paint_underline_offset`); the rect extends DOWN
	// by `thickness` to cover [rectTop, rectTop + thickness].
	rectBottom := rectTop + thickness
	// text-underline-offset:0 with text-underline-position:auto sits exactly at
	// the alphabetic baseline (box.Y+ascent), with NO descent gap — per CSS Text
	// Decor 4 §line-offset-zero and the Blink-passing WPT reftest
	// text-underline-offset-zero-position.html (which fails if the underline is
	// pushed even descent*0.25 below the baseline, leaking red past the glyph).
	// See LOU-333: the earlier ascent+descent*0.25 expectation was wrong.
	if rectTop != box.Y+16 { // ascent + offset(=0)
		t.Errorf("underline rect-top = %v; want %v", rectTop, box.Y+16.0)
	}
	if rectBottom != rectTop+80 {
		t.Errorf("underline rect-bottom = %v; want %v", rectBottom, rectTop+80)
	}
}

// The underline is placed from its decorating box: a fragment 10px below
// the decorating box's baseline paints its underline 10px above its own.
// Blink adds offset_from_decorating_box to the underline alone
// (TextDecorationInfo::ComputeUnderlineLineData,
// core/paint/text_decoration_info.cc:337-355; ResolveDecorationAt,
// :246-249 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestUnderlineMovesByTheOffsetFromTheDecoratingBox(t *testing.T) {
	box := &layout.Box{Y: 30}
	info := ahemDecorationInfo(box)
	td := css.AppliedTextDecoration{
		Lines:                   css.TextDecorationLineUnderline,
		Style:                   "solid",
		OffsetFromDecoratingBox: -10,
	}
	for _, pos := range []css.TextUnderlinePosition{css.TextUnderlinePositionAuto, css.TextUnderlinePositionUnder} {
		td.UnderlinePosition = pos
		atBox := td
		atBox.OffsetFromDecoratingBox = 0
		if got, want := info.underlineRectTop(td), info.underlineRectTop(atBox)-10; got != want {
			t.Errorf("position %v: underline rect top %v, want %v", pos, got, want)
		}
	}
}

func TestOverlineRectTop_GrowsUpFromBoxTop(t *testing.T) {
	// Overline must cover the top edge of the text fragment. Blink computes
	// `paint_overline_offset = TextTop - floorf(thickness)`, then rect =
	// [paint_overline_offset, paint_overline_offset + thickness], which
	// places the rect's BOTTOM at TextTop. louis14's computeOverlineLineY
	// returns the TextTop position (box.Y); the rect TOP for the SOLID paint
	// is therefore `box.Y - floor(thickness)` (overlineRectTop).
	box := &layout.Box{Y: 60} // text fragment shifted by `top: 3em` on a 20px font
	info := ahemDecorationInfo(box)
	td := css.AppliedTextDecoration{
		Lines: css.TextDecorationLineOverline,
		Style: "solid",
		Thickness: css.TextDecorationThickness{
			Kind: css.TextDecorationThicknessLength, Value: 80,
		},
	}

	textTop := info.computeOverlineLineY()
	thickness := info.computeThickness(td)
	rectTop := info.overlineRectTop(thickness)
	rectBottom := rectTop + thickness

	if textTop != box.Y {
		t.Errorf("computeOverlineLineY = %v; want %v (box.Y)", textTop, box.Y)
	}
	if rectTop != box.Y-thickness {
		t.Errorf("overline rect-top = %v; want %v", rectTop, box.Y-thickness)
	}
	if rectBottom != box.Y {
		t.Errorf("overline rect-bottom = %v; want %v (text-top edge)", rectBottom, box.Y)
	}
}

func TestUnderlineRectCoversBoxBelowAfterRelativeBottomShift(t *testing.T) {
	// Regression case from text-decoration-thickness-underline-001:
	//   #box   { font: 20px/1 Ahem; height: 1em (=20px); }  // visible at y=0..20
	//   #text  { position: relative; bottom: 3em; text-decoration: underline;
	//            text-decoration-thickness: 4em; }
	// The text fragment is shifted UP by 3em (=60px) from its natural top,
	// so its box.Y = -60. With a 4em (=80px) thick underline, a centered
	// stroke at lineY = box.Y + ascent = -44 would paint
	// [-84, -4] — entirely above the visible #box (0..20). The Blink-faithful
	// rect-top semantics paints [-44, +36], covering 0..20 as required.
	box := &layout.Box{Y: -60}
	info := ahemDecorationInfo(box)
	td := css.AppliedTextDecoration{
		Lines: css.TextDecorationLineUnderline,
		Style: "solid",
		Thickness: css.TextDecorationThickness{
			Kind: css.TextDecorationThicknessLength, Value: 80,
		},
	}
	rectTop := info.computeUnderlineLineY(td)
	thickness := info.computeThickness(td)
	rectBottom := rectTop + thickness

	const visibleTop, visibleBottom = 0.0, 20.0
	overlap := math.Min(rectBottom, visibleBottom) - math.Max(rectTop, visibleTop)
	if overlap <= 0 {
		t.Fatalf("underline rect [%v, %v] does NOT overlap visible box [%v, %v]",
			rectTop, rectBottom, visibleTop, visibleBottom)
	}
	if overlap != visibleBottom-visibleTop {
		t.Errorf("underline rect [%v, %v] overlap = %v; want full coverage = %v",
			rectTop, rectBottom, overlap, visibleBottom-visibleTop)
	}
}

func TestOverlineRectCoversBoxAboveAfterRelativeTopShift(t *testing.T) {
	// Mirror of the underline regression for text-decoration-thickness-overline-001:
	//   #box has visible region 0..20; #text shifted by `top: 3em` (+60).
	// Overline grows UP from text-top to cover the box.
	box := &layout.Box{Y: 60}
	info := ahemDecorationInfo(box)
	td := css.AppliedTextDecoration{
		Lines: css.TextDecorationLineOverline,
		Style: "solid",
		Thickness: css.TextDecorationThickness{
			Kind: css.TextDecorationThicknessLength, Value: 80,
		},
	}
	thickness := info.computeThickness(td)
	rectTop := info.computeOverlineLineY() - thickness
	rectBottom := rectTop + thickness

	const visibleTop, visibleBottom = 0.0, 20.0
	overlap := math.Min(rectBottom, visibleBottom) - math.Max(rectTop, visibleTop)
	if overlap <= 0 {
		t.Fatalf("overline rect [%v, %v] does NOT overlap visible box [%v, %v]",
			rectTop, rectBottom, visibleTop, visibleBottom)
	}
	if overlap != visibleBottom-visibleTop {
		t.Errorf("overline rect [%v, %v] overlap = %v; want full coverage = %v",
			rectTop, rectBottom, overlap, visibleBottom-visibleTop)
	}
}

// isKanaOrHangulLocale mirrors the script check in Blink's
// ResolveUnderlinePosition (core/paint/text_decoration_info.cc:41-47 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): only the Katakana/Hiragana
// (ja) and Hangul (ko) scripts flip, not Han (zh) or Mongolian (mn), as
// Chrome keeps a lang=zh upright underline on the under side
// (TestDecorationLine_UprightUnderlinePosition). Locks in
// case-insensitivity and BCP47-subtag tolerance.
func TestIsKanaOrHangulLocale(t *testing.T) {
	cases := []struct {
		lang string
		want bool
	}{
		{"", false},
		{"en", false},
		{"en-US", false},
		{"ja", true},
		{"JA", true},
		{"ja-JP", true},
		{"zh", false},
		{"zh-Hant", false},
		{"ko", true},
		{"ko-KR", true},
		{"mn", false},
		{"mn-Mong", false},
		{"de", false},
		{"jp", false}, // ISO-639 for Japanese is "ja", not "jp"
	}
	for _, c := range cases {
		if got := isKanaOrHangulLocale(c.lang); got != c.want {
			t.Errorf("isKanaOrHangulLocale(%q) = %v, want %v", c.lang, got, c.want)
		}
	}
}

// Adjacent fragments of one decorating box meet at a single pixel edge: a
// fragment's interior end and the next fragment's interior start both snap
// up to the pixel boundary at or after their shared fractional joint, so
// the joint pixel is painted by exactly one fragment, fully, as Chrome's
// whole-pixel joints are (glyph advances rounded without subpixel
// positioning, platform/fonts/skia/skia_text_metrics.cc:32-33, 57-71 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An interior edge with a gap
// beside it (padding, margin, border, an atomic inline) is no joint and
// stays where the fragment ends. No Blink analog for the snap itself: it
// stands in for the rounded advances, which louis14 has only without subpixel
// positioning (text.SetSubpixelPositioning).
func TestDecorationFragmentsMeetAtOnePixelEdge(t *testing.T) {
	td := css.AppliedTextDecoration{HasDecoratingBox: true}
	first := &layout.Box{X: 10}
	second := &layout.Box{X: 15.4}
	td.IsFirstFragment, td.IsLastFragment, td.JoinedAtRight = true, false, true
	_, firstEnd := clampDecorationBounds(10, 30, td, first, 5.4)
	td.IsFirstFragment, td.IsLastFragment, td.JoinedAtRight, td.JoinedAtLeft = false, true, false, true
	secondStart, _ := clampDecorationBounds(10, 30, td, second, 14.6)
	if firstEnd != 16 || secondStart != 16 {
		t.Errorf("joint at 15.4: first fragment ends at %v, second starts at %v; want both 16", firstEnd, secondStart)
	}

	// The same fragments with 10px of padding between them: no joint.
	gapped := &layout.Box{X: 25.4}
	td.IsFirstFragment, td.IsLastFragment, td.JoinedAtRight, td.JoinedAtLeft = true, false, false, false
	_, firstEnd = clampDecorationBounds(10, 40, td, first, 5.4)
	td.IsFirstFragment, td.IsLastFragment = false, true
	gappedStart, _ := clampDecorationBounds(10, 40, td, gapped, 14.6)
	if firstEnd != 15.4 || gappedStart != 25.4 {
		t.Errorf("gap 15.4-25.4: first fragment ends at %v, second starts at %v; want 15.4 and 25.4", firstEnd, gappedStart)
	}
}

// A highlight that cuts a decorated fragment paints each part as its own
// range, and a cut inside the fragment is a joint: the parts on both sides of
// it snap to the same pixel edge, as whole fragments that touch do, so the
// decoration neither seams nor double-paints at the cut. The fragment's own
// edges keep the joints layout stamped.
func TestFragmentRangeCutsAreJoints(t *testing.T) {
	layer := &PaintLayer{
		Box: &layout.Box{X: 10, Text: "aabbcc"},
		AppliedTextDecorations: []css.AppliedTextDecoration{{
			HasDecoratingBox: true, DecoratingBoxWidth: 60,
		}},
	}
	segs := []selectionSegment{{start: 0, end: 2}, {start: 2, end: 4}, {start: 4, end: 6}}
	p := &highlightPainter{layer: layer, edgesInfo: []highlightEdgeInfo{
		{offset: 0, x: 0}, {offset: 2, x: 20.4}, {offset: 4, x: 40.4}, {offset: 6, x: 60},
	}}
	for _, tc := range []struct {
		first, last int
		left, right bool
	}{
		{0, 0, false, true},  // the fragment's own left edge, cut on the right
		{1, 1, true, true},   // cut on both sides
		{2, 2, true, false},  // cut on the left, the fragment's own right edge
		{0, 2, false, false}, // the whole fragment
	} {
		td := p.rangeLayer(p.partEdges(segs[tc.first].start, segs[tc.last].end)).AppliedTextDecorations[0]
		if td.JoinedAtLeft != tc.left || td.JoinedAtRight != tc.right {
			t.Errorf("segments %d..%d: joined left=%v right=%v, want %v %v", tc.first, tc.last, td.JoinedAtLeft, td.JoinedAtRight, tc.left, tc.right)
		}
	}
}
