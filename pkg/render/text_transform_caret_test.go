package render

import (
	"bytes"
	"image/color"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/wtf"
)

// The caret's DOM offset is mapped to the transformed text the text boxes
// hold (ComputeLocalCaretRectAtTextOffset works in text-content offsets,
// core/layout/inline/caret_rect.cc:180-290 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the offset mapping units of a
// text whose transform changes its length come from TextOffsetMap::
// CreateLengthMap, core/layout/inline/inline_items_builder.cc:625-640 @
// feb46ee808abee961e9321277b70b55697d3f8ad). uppercase makes "pﬀp" "PFFP":
// the caret after the ligature is after three glyphs, not four. A block
// caret covers the glyph after it, or 1ch at the end of the text.
func TestFrameCaret_OffsetMapsThroughTextTransform(t *testing.T) {
	const page = `<!doctype html><style>body{margin:0;background:white}#t{font:50px/1 Ahem;color:transparent;width:300px;outline:none;text-transform:uppercase;caret-shape:block;caret-color:lime;caret-animation:manual}</style><div id=t contenteditable>pﬀp</div>`
	lime := color.RGBA{0, 255, 0, 255}
	white := color.RGBA{255, 255, 255, 255}
	for _, tc := range []struct {
		name   string
		offset int // UTF-16 offset in "pﬀp"
		glyph  int // the 50px cell of "PFFP" the caret covers
	}{
		{"at the start", 0, 0},
		{"before the ligature", 1, 1},
		{"after the ligature", 2, 3},
		{"at the end", 3, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWithCaret(t, page, true,
				func(target *html.Node) (*html.Node, int) { return target.Children[0], tc.offset })
			for cell := range 6 {
				want := white
				if cell == tc.glyph {
					want = lime
				}
				if got := img.RGBAAt(50*cell+25, 25); !approxColor(got, want, 2) {
					t.Errorf("pixel (%d,25) = %v, want %v", 50*cell+25, got, want)
				}
			}
		})
	}
}

// greekUpperSource is a text whose Greek uppercase is a byte shorter:
// U+1F31 (three bytes) becomes U+0399 (two), and ICU's GreekUpper maps the
// letter and the U+0308 after it as one piece, so the offset between the
// two (three bytes in) maps into the middle of U+0308 in "\u0399\u0308X".
const (
	greekUpperSource      = "\u1F31\u0308X"
	greekUpperTransformed = "\u0399\u0308X"
)

// An offset the offset map puts in the middle of a character of the
// transformed text is moved back to the start of that character: the map
// counts bytes of UTF-8 where Blink's counts UTF-16 code units, and a
// fragment is not cut inside a character.
func TestSelection_TransformedOffsetsAreAtCharacterStarts(t *testing.T) {
	var offsetMap wtf.TextOffsetMap
	transformed := wtf.NewCaseMap(wtf.NewCaseMapLocale("el")).ToUpper(greekUpperSource, &offsetMap)
	if transformed != greekUpperTransformed {
		t.Fatalf("ToUpper(%+q) = %+q, want %+q", greekUpperSource, transformed, greekUpperTransformed)
	}
	tn := textNode(greekUpperSource)
	for _, tc := range []struct {
		name                 string
		startUTF16, endUTF16 int
		wantStart, wantEnd   int
	}{
		{"from the mark", 1, 3, 2, 5},
		{"to the mark", 0, 1, 0, 2},
		{"the mark", 1, 2, 2, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rng := &html.Range{StartContainer: tn, StartOffset: tc.startUTF16, EndContainer: tn, EndOffset: tc.endUTF16}
			start, end, ok := selectionOverlapForFragment(rng, tn, &offsetMap, transformed, 0)
			if !ok || start != tc.wantStart || end != tc.wantEnd {
				t.Errorf("selectionOverlapForFragment = [%d,%d) ok=%v, want [%d,%d)", start, end, ok, tc.wantStart, tc.wantEnd)
			}
			spans := targetTextOverlapsForTextNode([]*html.Range{rng}, tn, &offsetMap, transformed, 0)
			if len(spans) != 1 || spans[0].start != tc.wantStart || spans[0].end != tc.wantEnd {
				t.Errorf("targetTextOverlapsForTextNode = %v, want [%d,%d)", spans, tc.wantStart, tc.wantEnd)
			}
		})
	}
}

// The caret between the letter and the mark is where it is in the text
// written as the transform makes it.
func TestFrameCaret_TransformedOffsetIsAtCharacterStart(t *testing.T) {
	const style = `<!doctype html><style>body{margin:0;background:white}#t{font:50px/1 serif;color:transparent;width:300px;outline:none;caret-color:lime;caret-animation:manual}</style>`
	caretAfterLetter := func(target *html.Node) (*html.Node, int) { return target.Children[0], 1 }
	got := renderWithCaret(t, style+`<div id=t contenteditable lang=el style="text-transform:uppercase">`+greekUpperSource+`</div>`, true, caretAfterLetter)
	want := renderWithCaret(t, style+`<div id=t contenteditable lang=el>`+greekUpperTransformed+`</div>`, true, caretAfterLetter)
	if bytes.Equal(want.Pix, renderWithCaret(t, style+`<div id=t contenteditable lang=el>`+greekUpperTransformed+`</div>`, true,
		func(target *html.Node) (*html.Node, int) { return target.Children[0], 0 }).Pix) {
		t.Fatal("the caret after the letter paints where the caret before it does: the test tells nothing")
	}
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Errorf("the caret after the letter of the transformed text is not where it is in the same text untransformed")
	}
}
