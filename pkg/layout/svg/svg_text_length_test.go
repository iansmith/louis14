package svg

import "testing"

// Every Blink reference in this file is under core/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; a bare `:N` is
// layout/svg/svg_text_layout_algorithm.cc. fakeTextMeasurer gives every
// code point an advance of 10.

// wantLengthAdjust checks the inline size and the lengthAdjust scale of the
// fragment at index.
func wantLengthAdjust(t *testing.T, text *SVGText, index int, inlineSize, scale float64) {
	t.Helper()
	got := text.Fragments[index]
	if got.InlineSize != inlineSize || got.LengthAdjustScale != scale {
		t.Errorf("fragment %d %q: inline size %v, scale %v; want %v, %v", index, got.Text, got.InlineSize, got.LengthAdjustScale, inlineSize, scale)
	}
}

// textLength with the initial lengthAdjust, spacing, cuts the text at every
// character (LineBreaker::ShouldCreateNewSvgSegment, layout/inline/
// line_breaker.cc:1581-1601) and spreads the difference between the length
// and the text's own advance over the gaps between them: 40 over two
// (ResolveTextLength, :335-381).
func TestSVGText_TextLengthSpacing(t *testing.T) {
	text := layoutFakeText(t, fakeTextElement(map[string]string{"textLength": "70"}, fakeText("abc")),
		wantFragment{"a", 0, 0}, wantFragment{"b", 30, 0}, wantFragment{"c", 60, 0})
	wantLengthAdjust(t, text, 1, 10, 1)
}

// A textLength smaller than the text's advance pulls the characters
// together.
func TestSVGText_TextLengthSpacingShrinks(t *testing.T) {
	layoutFakeText(t, fakeTextElement(map[string]string{"x": "10", "textLength": "20"}, fakeText("abc")),
		wantFragment{"a", 10, 0}, wantFragment{"b", 15, 0}, wantFragment{"c", 20, 0})
}

// textLength on a <tspan> adjusts its characters only, and the rest of the
// text chunk moves by the shift the loop ends with, one per-character
// adjustment for each character of the range (:354-394).
func TestSVGText_TextLengthOnTSpan(t *testing.T) {
	layoutFakeText(t, fakeTextElement(nil, fakeText("a"), fakeTSpan(map[string]string{"textLength": "40"}, fakeText("bc")), fakeText("d")),
		wantFragment{"a", 0, 0}, wantFragment{"b", 10, 0}, wantFragment{"c", 40, 0}, wantFragment{"d", 70, 0})
}

// A textLength of 0, a negative one and an invalid one are not applied
// (HasValidTextLength, layout/svg/svg_text_layout_attributes_builder.cc:
// 215-230).
func TestSVGText_TextLengthInvalid(t *testing.T) {
	for _, value := range []string{"0", "-5", "wide"} {
		t.Run(value, func(t *testing.T) {
			layoutFakeText(t, fakeTextElement(map[string]string{"textLength": value}, fakeText("abc")),
				wantFragment{"abc", 0, 0})
		})
	}
}

// lengthAdjust="spacingAndGlyphs" does not cut the text: the fragment is
// scaled along the line to the length (:319-342), which is its inline size
// then.
func TestSVGText_TextLengthSpacingAndGlyphs(t *testing.T) {
	text := layoutFakeText(t, fakeTextElement(map[string]string{"textLength": "60", "lengthAdjust": "spacingAndGlyphs"}, fakeText("abc")),
		wantFragment{"abc", 0, 0})
	wantLengthAdjust(t, text, 0, 60, 2)
	if box := text.ObjectBoundingBox(); box.Width() != 60 {
		t.Errorf("object bounding box width = %v, want the textLength, 60", box.Width())
	}
}

// The text after a spacingAndGlyphs <tspan> moves by what the <tspan> grew,
// and an x after it is still where the attribute says (AdjustPositionsXY
// takes the text length shift out, :448-452).
func TestSVGText_TextLengthSpacingAndGlyphsOnTSpan(t *testing.T) {
	tspan := fakeTSpan(map[string]string{"textLength": "60", "lengthAdjust": "spacingAndGlyphs"}, fakeText("abc"))
	text := layoutFakeText(t, fakeTextElement(map[string]string{"x": "10"}, tspan, fakeText("d"), fakeTSpan(map[string]string{"x": "5"}, fakeText("e"))),
		wantFragment{"abc", 10, 0}, wantFragment{"d", 70, 0}, wantFragment{"e", 5, 0})
	wantLengthAdjust(t, text, 0, 60, 2)
	wantLengthAdjust(t, text, 1, 10, 1)
}

// A <text> with textLength around a <tspan> with one: the <tspan> is
// resolved first and counts as one character of the <text>'s, whose
// difference goes to the gaps around it (:354-366, :386-389).
func TestSVGText_TextLengthNested(t *testing.T) {
	tspan := fakeTSpan(map[string]string{"textLength": "30"}, fakeText("bc"))
	// The <tspan>: b stays at 10, c moves by 10 to 30, and d by 20 to 50.
	// The <text>: its extent is 0 to d's end, 60, so delta is 40 over
	// n = 2 (a, d) + 1 (the <tspan>) − 1 = 2: the <tspan> moves by 20 as
	// one, and d by 40.
	layoutFakeText(t, fakeTextElement(map[string]string{"textLength": "100"}, fakeText("a"), tspan, fakeText("d")),
		wantFragment{"a", 0, 0}, wantFragment{"b", 30, 0}, wantFragment{"c", 70, 0}, wantFragment{"d", 90, 0})
}
