package layout

import (
	"slices"
	"testing"
)

// A right-to-left fragment's box has its text in logical order, as
// FragmentItem::Text is (core/layout/inline/fragment_item.h:460 @
// feb46ee808abee961e9321277b70b55697d3f8ad), and the shape result layout
// made, at the offsets of that text and with its glyphs, which paint draws.
func TestRightToLeftFragment_LogicalTextAndItsShapeResult(t *testing.T) {
	fonts := shapeResultFonts(t)
	for _, tc := range []struct {
		name, style, content string
		want                 []string // the texts of the boxes, from left to right
	}{
		{"brackets", "direction:rtl", "(عع]", []string{"(عع]"}},
		{"two fonts", "direction:rtl", "عع אב", []string{"عع אב"}},
		{"in a left-to-right line", "", "ab (عع) cd", []string{"ab (", "عع", ") cd"}},
		{"a word of three items", "direction:rtl", "ع<span>س</span>ل", []string{"ل", "س", "ع"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, texts := layoutTextBoxes(t, fonts, "font-family:"+kufiFamily+","+notoSerifFamily+";"+tc.style, tc.content)
			if got := textsOf(texts); !slices.Equal(got, tc.want) {
				t.Errorf("text boxes %q, want %q", got, tc.want)
			}
			for _, box := range texts {
				checkCoversWithGlyphs(t, box)
			}
		})
	}
}

// checkCoversWithGlyphs reports a text box whose shape result does not cover
// the box's text or has a run without glyphs.
func checkCoversWithGlyphs(t *testing.T, box *Box) {
	t.Helper()
	result := box.TextShapeResult
	if result == nil {
		t.Errorf("%q has no shape result", box.Text)
		return
	}
	if result.StartIndex() != 0 || result.EndIndex() != len(box.Text) {
		t.Errorf("%q has a shape result of [%d, %d), want all %d bytes", box.Text, result.StartIndex(), result.EndIndex(), len(box.Text))
	}
	for _, run := range result.Runs {
		if len(run.Glyphs) == 0 {
			t.Errorf("%q: the run of [%d, %d) has no glyphs", box.Text, run.StartIndex, run.EndIndex())
		}
	}
}

// The glyph of a ligature over a tag is in the fragment of its first
// character, and the other fragment has no width: the alef's fragment is not
// shaped again, on its own, where the line ends (ShapingLineBreaker::
// ShapeToEnd takes the result as it is, platform/fonts/shaping/
// shaping_line_breaker.cc:659-694 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestRightToLeftFragment_LigatureOverATag(t *testing.T) {
	const naskhFamily = "LOU1529Naskh"
	fonts := notoSerifFonts(t)
	registerTestFont(t, fonts, naskhFamily, "../pkg/visualtest/testdata/wpt-css3/fonts/noto/NotoNaskhArabic-regular.woff2")
	style := "direction:rtl;font-family:" + naskhFamily
	_, whole := layoutTextBoxes(t, fonts, style, "لا")
	_, texts := layoutTextBoxes(t, fonts, style, "ل<span>ا</span>")
	if got := textsOf(texts); len(whole) != 1 || !slices.Equal(got, []string{"ا", "ل"}) {
		t.Fatalf("%d text boxes and %q, want one and the alef and the lam", len(whole), got)
	}
	alef, lam := texts[0], texts[1]
	if alef.Width != 0 {
		t.Errorf("the alef's box is %v wide, want 0", alef.Width)
	}
	if lam.Width != whole[0].Width {
		t.Errorf("the lam's box is %v wide, want the ligature's %v", lam.Width, whole[0].Width)
	}
}
