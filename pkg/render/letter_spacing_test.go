package render_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/render"
)

// Where the characters of a letter- or word-spaced text are painted, along its
// line: with the spacing of each after it, as layout has it in the advances of
// the shape result (ShapeResult::ApplySpacing, platform/fonts/shaping/
// shape_result.cc:1171 @ feb46ee808abee961e9321277b70b55697d3f8ad). Some texts
// are not painted from their shape result yet, but as strings: they are at the
// same places. The spans are Chrome 159's.
func TestLetterSpacing_PaintedCharacters(t *testing.T) {
	const (
		// These two make paint draw a string.
		firstLine = "first-line"
		smallCaps = "font-variant-caps: small-caps; "

		collapsing = "white-space: normal; "
		word       = "word-spacing: 5px; "
		rtl        = "direction: rtl; unicode-bidi: bidi-override; "
		verticalRL = "writing-mode: vertical-rl; "
		upright    = verticalRL + "text-orientation: upright; "
		sidewaysLR = "writing-mode: sideways-lr; "
		emphasis   = "line-height: 60px; color: transparent; text-emphasis: 'X' red; "
	)
	abcd := [][2]int{{0, 20}, {30, 50}, {60, 80}, {90, 110}}
	fromBottom := [][2]int{{10, 30}, {40, 60}, {70, 90}, {100, 120}}
	spaced := [][2]int{{0, 20}, {30, 50}, {95, 115}, {125, 145}}
	marks := [][2]int{{5, 15}, {35, 45}, {65, 75}}
	small := [][2]int{{0, 20}, {30, 44}, {54, 68}, {78, 98}}
	for _, tt := range []struct {
		style, class, text string
		want               [][2]int
	}{
		{"", "", "abcd", abcd},
		{rtl, "", "abcd", abcd},
		{verticalRL, "", "abcd", abcd},
		{upright, "", "abcd", abcd},
		{sidewaysLR, "", "abcd", fromBottom},
		{word, "", "ab cd", spaced},
		{verticalRL + word, "", "ab cd", spaced},
		{upright + word, "", "ab cd", spaced},
		// A combining mark has no spacing of its own, nor has a U+200C.
		{"", "", "a&#x301;bcd", abcd},
		{upright, "", "a&#x301;bcd", abcd},

		{"", firstLine, "abcd", abcd},
		{"", firstLine, "a&#x301;bcd", abcd},
		{"", firstLine, "ab&zwnj;cd", abcd},
		{word, firstLine, "ab cd", spaced},
		{rtl + word, firstLine, "ab cd", spaced},
		{verticalRL + word, firstLine, "ab cd", spaced},
		{upright + word, firstLine, "ab cd", spaced},
		{sidewaysLR + word, firstLine, "ab cd", [][2]int{{10, 30}, {40, 60}, {105, 125}, {135, 155}}},
		{smallCaps, "", "AbcD", small},
		{smallCaps + rtl, "", "AbcD", small},
		{smallCaps + verticalRL, "", "AbcD", small},
		// The space that starts the text has word-spacing: the block
		// preserves white space.
		{word, "", " ab cd&#9;e", [][2]int{{35, 55}, {65, 85}, {130, 150}, {160, 180}, {280, 300}}},

		// The block does not, only the span: the space has none.
		{word + collapsing, "", "<span class=pre> AB C</span>", [][2]int{{30, 50}, {60, 80}, {125, 145}}},
		{smallCaps + word + collapsing, "", "<span class=pre> AB C</span>", [][2]int{{30, 50}, {60, 80}, {125, 145}}},

		// An emphasis mark is over its character, without the spacing, but
		// in upright text over both.
		{emphasis, "", "abc", marks},
		{emphasis + rtl, "", "abc", marks},
		{emphasis + word, "", "a&#x301;b c", [][2]int{{5, 15}, {35, 45}, {100, 110}}},
		{emphasis + verticalRL, "", "abc", marks},
		{emphasis + sidewaysLR, "", "abc", [][2]int{{15, 25}, {45, 55}, {75, 85}}},
		{emphasis + upright, "", "abc", [][2]int{{10, 20}, {40, 50}, {70, 80}}},
	} {
		t.Run(fmt.Sprintf("%s%s/%s", tt.style, tt.class, tt.text), func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><meta charset="utf-8"><style>
	body { margin: 0 }
	div { position: absolute; top: 0; left: 0; white-space: pre; font: 20px/20px Ahem; letter-spacing: 10px; color: red; `+tt.style+` }
	.first-line::first-line { text-transform: uppercase }
	.pre { white-space: pre }
</style><div class="`+tt.class+`">`+tt.text+`</div>`, 320, 320)
			if got := colorSpans(img, canvasRed, strings.Contains(tt.style, "writing-mode"), 0, 60); !slices.Equal(got, tt.want) {
				t.Errorf("painted at %v, want %v", got, tt.want)
			}
		})
	}
}

// A highlight covers the letter-spacing of the characters in its range, which
// is part of their advances. The rectangles are Chrome 159's.
func TestLetterSpacing_HighlightedCharacters(t *testing.T) {
	const rtl = "direction: rtl; unicode-bidi: bidi-override; "
	for _, tt := range []struct {
		style      string
		start, end int
		want       [2]int
	}{
		{"", 0, 4, [2]int{0, 120}},
		{"", 1, 2, [2]int{30, 60}},
		{rtl, 0, 4, [2]int{0, 120}},
		{rtl, 1, 2, [2]int{60, 90}},
		{"writing-mode: vertical-rl", 1, 3, [2]int{30, 90}},
		{"writing-mode: vertical-rl; text-orientation: upright", 1, 3, [2]int{30, 90}},
		{"writing-mode: sideways-lr", 1, 3, [2]int{30, 90}},
		{"font-variant-caps: small-caps", 0, 4, [2]int{0, 120}},
	} {
		t.Run(fmt.Sprintf("%s/%d-%d", tt.style, tt.start, tt.end), func(t *testing.T) {
			doc := render.ParsePage(t, `<!DOCTYPE html><style>
	body { margin: 0 }
	div { position: absolute; top: 0; left: 0; font: 20px/20px Ahem; letter-spacing: 10px; `+tt.style+` }
	div::highlight(h) { background-color: lime; color: lime }
</style><div id="d">ABCD</div>`)
			highlightRange(doc, "highlight", doc.Root.ElementByID("d").Children[0], tt.start, tt.end)
			img, _ := render.RenderDocument(t, doc, 200, 200, render.WithEditingState())
			want := [][2]int{tt.want}
			if got := colorSpans(img, inlineLayerLime, strings.Contains(tt.style, "writing-mode"), 0, 20); !slices.Equal(got, want) {
				t.Errorf("the highlight covers %v, want %v", got, want)
			}
		})
	}
}

// Emphasis marks are over the glyphs, which stay kerned when they are spaced:
// a mark is where the shape result has its character. The spans of the marks,
// from the first to the last, are Chrome 159's.
func TestLetterSpacing_EmphasisMarksOfKernedText(t *testing.T) {
	for _, tt := range []struct {
		style string
		want  [2]int
	}{
		{"", [2]int{15, 148}},
		{"letter-spacing: 10px", [2]int{15, 188}},
	} {
		t.Run(tt.style, func(t *testing.T) {
			img := render.RenderPage(t, `<!DOCTYPE html><style>
	body { margin: 0 }
	div { position: absolute; top: 0; left: 0; white-space: pre; font: 54px/120px "Liberation Sans"; color: transparent; text-emphasis: 'I' red; `+tt.style+` }
</style><div>AVAVA</div>`, 320, 200)
			spans := colorSpans(img, canvasRed, false, 0, 60)
			if len(spans) != 5 {
				t.Fatalf("marks at %v, want 5", spans)
			}
			if first, last := spans[0][0], spans[4][1]; abs(first-tt.want[0]) > 1 || abs(last-tt.want[1]) > 1 {
				t.Errorf("marks from %d to %d, want %v", first, last, tt.want)
			}
		})
	}
}

// Which glyphs have letter-spacing after them is the shape result's to say,
// also of a text that is painted as a string: none in a run of a cursive
// script, digits included, and one for a ligature the author keeps. The spans
// are Chrome 159's.
func TestLetterSpacing_IsTheShapeResults(t *testing.T) {
	const (
		arabic   = "font: 40px/100px Kufi, Serif; direction: rtl; letter-spacing: 20px; "
		ligature = "font: 40px/100px Serif; font-feature-settings: 'liga' 1; letter-spacing: 10px; "
		// A first line whose text the transform leaves as it is.
		firstLine = "first-line"
		marks     = "color: transparent; text-emphasis: 'I' red; "
	)
	arabicGlyphs := [][2]int{{5, 14}, {25, 43}, {49, 128}}
	ligatureGlyphs := [][2]int{{3, 20}, {35, 72}, {86, 101}, {116, 132}}
	for _, tt := range []struct {
		style, class, text string
		want               [][2]int
	}{
		{arabic, "", "سس12", arabicGlyphs},
		{ligature, "", "office", ligatureGlyphs},
		{ligature, firstLine, "office", ligatureGlyphs},

		{ligature + marks, "", "officeα", [][2]int{{10, 13}, {35, 38}, {51, 54}, {68, 71}, {92, 95}, {122, 125}, {156, 159}}},
	} {
		t.Run(fmt.Sprintf("%s%s/%s", tt.style, tt.class, tt.text), func(t *testing.T) {
			img := render.RenderPage(t, spacedFacesPage+`<style>div { color: red; `+tt.style+` }</style><div class="`+tt.class+`">`+tt.text+`</div>`, 320, 100)
			assertSpans(t, colorSpans(img, canvasRed, false, 0, 100), tt.want)
		})
	}
}

// A run of a cursive script that is painted as a string has no letter-spacing
// either, not even on its digits.
func TestLetterSpacing_CursiveRunAsString(t *testing.T) {
	spans := func(style string) [][2]int {
		img := render.RenderPage(t, spacedFacesPage+`<style>
	div { font: 40px/100px Kufi, Serif; direction: rtl; color: red; `+style+` }
</style><div class="first-line">سس12</div>`, 320, 100)
		return colorSpans(img, canvasRed, false, 0, 100)
	}
	if got, want := spans("letter-spacing: 20px"), spans(""); len(want) == 0 || !slices.Equal(got, want) {
		t.Errorf("painted at %v, without letter-spacing at %v", got, want)
	}
}

// Every emphasis mark is half the letter-spacing left of its character's middle,
// also in a cursive run, whose characters have none. Those of the letters are
// not where Chrome has them (LOU-1554), so only the digits' are looked at. The
// spans are Chrome 159's.
func TestLetterSpacing_EmphasisMarksOfACursiveRun(t *testing.T) {
	img := render.RenderPage(t, spacedFacesPage+`<style>
	div { font: 40px/100px Kufi, Serif; direction: rtl; letter-spacing: 20px; color: transparent; text-emphasis: 'I' red }
</style><div>سس12</div>`, 320, 100)
	got := colorSpans(img, canvasRed, false, 0, 100)
	assertSpans(t, got[:min(2, len(got))], [][2]int{{0, 3}, {23, 26}})
}

// The marks of the characters after a highlight that ends inside a ligature are
// where they are without it. The spans are Chrome 159's.
func TestLetterSpacing_EmphasisMarksAfterPartOfALigature(t *testing.T) {
	for _, kind := range []string{"highlight", "selection"} {
		t.Run(kind, func(t *testing.T) {
			doc := render.ParsePage(t, spacedFacesPage+`<style>
	div { font: 40px/100px Serif; font-feature-settings: 'liga' 1; letter-spacing: 10px; color: transparent; text-emphasis: 'I' red }
	div::highlight(h), div::selection { color: lime }
</style><div id="d">officeα</div>`)
			highlightRange(doc, kind, doc.Root.ElementByID("d").Children[0], 0, 2)
			img, _ := render.RenderDocument(t, doc, 320, 100, render.WithEditingState())
			got := slices.DeleteFunc(colorSpans(img, canvasRed, false, 0, 100), func(span [2]int) bool { return span[0] < 51 })
			assertSpans(t, got, [][2]int{{51, 54}, {68, 71}, {92, 95}, {122, 125}, {156, 159}})
		})
	}
}

// spacedFacesPage starts a page that has the faces Kufi and Serif.
const spacedFacesPage = `<!DOCTYPE html><meta charset="utf-8"><style>
	@font-face { font-family: Kufi; src: url(NotoKufiArabic-Regular.ttf) }
	@font-face { font-family: Serif; src: url(NotoSerif-Regular.ttf) }
	body { margin: 0 }
	div { position: absolute; top: 0; left: 0; white-space: pre }
	.first-line::first-line { text-transform: lowercase }
</style>`

// assertSpans checks spans (colorSpans) to 2 pixels, and joins those a pixel
// apart: the rasterizer blends the edges of a glyph that starts at a fraction of
// a pixel, where Skia moves the glyph to a whole one.
func assertSpans(t *testing.T, spans, want [][2]int) {
	t.Helper()
	var got [][2]int
	for _, span := range spans {
		if n := len(got); n > 0 && span[0]-got[n-1][1] <= 1 {
			got[n-1][1] = span[1]
			continue
		}
		got = append(got, span)
	}
	same := slices.EqualFunc(got, want, func(a, b [2]int) bool {
		return abs(a[0]-b[0]) <= 2 && abs(a[1]-b[1]) <= 2
	})
	if !same {
		t.Errorf("painted at %v, want %v", got, want)
	}
}
