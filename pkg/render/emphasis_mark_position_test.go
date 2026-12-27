package render_test

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/render"
)

// emphasisMarkPage is an emphasized 40px text without ink of its own, 20px
// from the line-left edge of the page. Its marks are of 20px.
const emphasisMarkPage = `<!DOCTYPE html><style>
@font-face{font-family:K;src:url(NotoKufiArabic-Regular.ttf)}
@font-face{font-family:S;src:url(NotoSerif-Regular.ttf)}
@font-face{font-family:J;src:url(NotoSansCJKjp-Regular.otf)}
@font-face{font-family:L;src:url(LiberationSerif-Regular.ttf)}
body{margin:0}
#t{position:absolute;left:20px;top:20px;font-size:40px;line-height:1.5;white-space:nowrap;color:transparent;text-emphasis:filled dot #000}
::highlight(h){color:transparent}
</style>`

// markCenters returns the middle of the ink of each mark in img, along its
// lines, which are horizontal or vertical. White space follows each mark.
func markCenters(img *image.RGBA, vertical bool) (centers []float64) {
	along, across := img.Rect.Dx(), img.Rect.Dy()
	if vertical {
		along, across = across, along
	}
	var sum, moment float64
	for i := range along {
		column := 0
		for j := range across {
			x, y := i, j
			if vertical {
				x, y = j, i
			}
			column += 255 - int(img.RGBAAt(x, y).R)
		}
		if column == 0 {
			if sum > 0 {
				centers = append(centers, moment/sum)
			}
			sum, moment = 0, 0
			continue
		}
		sum += float64(column)
		moment += float64(column) * (float64(i) + 0.5)
	}
	return centers
}

// checkMarkCenters reports marks that are not within a pixel of where Chrome has
// them, want. The glyphs of the two are hinted and not, so the middle of their
// ink differs a little, and in horizontal text louis14 draws every glyph at the
// pixel its origin is in, Chrome at the nearest: half a pixel to the left on
// average. The texts are of a size at which both have about the same advances.
func checkMarkCenters(t *testing.T, got, want []float64, vertical bool) {
	t.Helper()
	bias := -0.5
	if vertical {
		bias = 0
	}
	if !slices.EqualFunc(got, want, func(g, w float64) bool { return math.Abs(g-(w+bias)) <= 1 }) {
		t.Errorf("marks at %.2f, want %.2f", got, want)
	}
}

// evenly is n centers from first, step apart.
func evenly(first, step float64, n int) (centers []float64) {
	for i := range n {
		centers = append(centers, first+step*float64(i))
	}
	return centers
}

// Each letter's emphasis mark is over its place in the text as it is drawn:
// kerned, joined, and in a glyph that several letters or marks share, at an
// even share of it for each grapheme. The middle of the mark's ink is there,
// not that of its advance (ShapeResultView::ForEachGraphemeClusters,
// platform/fonts/shaping/shape_result_view.cc:541; ShapeResultBloberizer::
// AddEmphasisMark and AddEmphasisMarkToBloberizer, platform/fonts/shaping/
// shape_result_bloberizer.cc:274 and :391; all @
// feb46ee808abee961e9321277b70b55697d3f8ad). Every want is where Chrome 159
// paints it.
//
// The ffi glyph of "office" takes one mark where Blink keeps the text of the
// block in 8 bits a character, and one for each letter otherwise
// (shape_result_view.cc:601). It is in 16 bits where it was segmented by
// script, orientation or bidi level: InlineNode::SegmentScriptRuns,
// SegmentFontOrientation and SegmentBidiRuns call Ensure16Bit
// (core/layout/inline/inline_node.cc:1260, :1290 and :1335), and the first
// two leave alone a block of Latin-1 characters only (:1246) and one in a
// horizontal typographic mode (:1282).
func TestEmphasisMarks_OverTheGlyphs(t *testing.T) {
	const (
		kufi  = "font-family:K;"
		noto  = "font-family:S;"
		liber = "font-family:L;"
		px48  = "font-size:48px;"
		px54  = "font-size:54px;"
		px56  = "font-size:56px;"
		cjk   = `font-family:"Noto Sans CJK JP";`
		vrl   = "writing-mode:vertical-rl;"
		srl   = "writing-mode:sideways-rl;"
		slr   = "writing-mode:sideways-lr;"
		upr   = vrl + "text-orientation:upright;"
		// The pages' faces have no italic, so the regular one is slanted.
		slanted = "font-style:italic;"

		rtl    = ` dir="rtl"`
		salam  = "\u0633\u0644\u0627\u0645"
		lala   = "\u0644\u0627\u0644\u0627"
		shalom = "\u05e9\u05dc\u05d5\u05dd"
	)
	perLetter := []float64{31.61, 49.61, 63.61, 76.61, 93.61, 113.61}
	perGlyph := []float64{31.61, 63.61, 93.61, 113.61}
	for _, tc := range []struct {
		name, css, attr, body string
		want                  []float64
	}{
		{name: "kerned", css: liber + px54, body: "AVAVATo", want: []float64{36.72, 68.72, 100.72, 132.72, 164.72, 195.72, 223.72}},
		{name: "a ligature", css: noto, body: "office", want: perGlyph},
		{name: "a ligature, beside a float", css: noto, body: `<i style="float:right"></i>office`, want: perGlyph},
		{name: "a ligature, a soft hyphen before it", css: noto, body: "of&shy;fice", want: []float64{31.61, 63.61, 83.61, 93.61, 113.61}},
		{name: "a ligature, with an inline-block", css: noto, body: `office<i style="display:inline-block"></i>`, want: perLetter},
		{name: "a ligature, right-to-left block", css: noto, attr: rtl, body: "office", want: perLetter},
		{name: "a ligature, with another script", css: noto, body: `office<b style="text-emphasis:none">&rarr;</b>`, want: perLetter},
		{name: "a ligature, with right-to-left text", css: noto, body: `office<b style="text-emphasis:none">` + shalom + `</b>`, want: perLetter},
		{name: "a ligature, in a block of its own", css: noto, body: `<p style="margin:0">office</p><p style="margin:0;text-emphasis:none">&rarr;</p>`, want: perGlyph},
		{name: "combining marks, one glyph", css: noto + px54, body: "e\u0301xe\u0301x", want: []float64{34.88, 64.88, 94.88, 124.88}},
		{name: "combining marks", css: liber, body: "e\u0301xe\u0301x", want: []float64{29.49, 48.49, 67.49, 86.49}},
		{name: "joined, right to left", css: kufi + px56, attr: rtl, body: "\u0633\u0644\u0627\u0645 \u0628\u064a\u062a", want: []float64{43.37, 77.37, 96.37, 142.37, 170.37, 190.37, 224.37}},
		{name: "joined, with marks", css: kufi + px56, attr: rtl, body: "\u0645\u062f\u0651 \u0628\u064e\u064a\u062a", want: []float64{43.37, 77.37, 96.37, 140.37, 172.37}},
		{name: "joined, left-to-right block", css: kufi, body: salam, want: []float64{32.99, 52.99, 66.99, 91.99}},
		{name: "joined, a ligature of two letters", css: kufi + px54, body: lala, want: []float64{29.08, 46.08, 63.08, 80.08}},
		{name: "Hebrew", css: liber, attr: rtl, body: shalom, want: []float64{32.49, 50.49, 64.49, 88.49}},
		{name: "a mark with ink left of its middle", css: liber + `text-emphasis-style:"j";`, body: "HHHH", want: evenly(35.6, 29, 4)},
		{name: "a mark of two letters, only the first painted", css: liber + `text-emphasis-style:"xl";`, body: "HHHH", want: evenly(35.05, 29, 4)},
		{name: "a mark with ink right of its middle", css: liber + `text-emphasis-style:"f";`, body: "HHHH", want: evenly(34.43, 29, 4)},
		{name: "italic", css: liber + px54 + slanted, body: "AVAVA", want: []float64{35.97, 67.97, 99.97, 131.97, 167.97}},
		{name: "italic, a wide mark", css: liber + px54 + slanted + "text-emphasis-style:circle;", body: "AVAVA", want: []float64{36.07, 68.07, 100.07, 132.07, 168.07}},

		{name: "mixed, a ligature", css: vrl + noto, body: "office", want: []float64{31.66, 49.66, 63.66, 76.66, 93.66, 113.66}},
		{name: "mixed, kerned", css: vrl + liber + px54, body: "AVAVAT", want: []float64{36.73, 68.73, 100.73, 132.73, 164.73, 197.73}},
		{name: "mixed, joined", css: vrl + kufi, attr: rtl, body: salam, want: []float64{32.99, 52.99, 66.99, 91.99}},
		{name: "sideways-rl, a ligature", css: srl + noto, body: "office", want: []float64{31.66, 63.66, 93.66, 113.66}},
		{name: "sideways-rl, kerned", css: srl + liber + px54, body: "AVAVAT", want: []float64{36.73, 68.73, 100.73, 132.73, 164.73, 197.73}},
		{name: "sideways-rl, joined", css: srl + kufi, attr: rtl, body: salam, want: []float64{32.99, 52.99, 66.99, 91.99}},
		{name: "sideways-lr, a ligature", css: slr + noto, body: "office", want: []float64{30.4, 51.4, 81.4, 112.4}},
		{name: "sideways-lr, kerned", css: slr + liber + px54, body: "AVAVAT", want: []float64{36.26, 69.26, 102.26, 134.26, 166.26, 198.26}},
		{name: "sideways-lr, joined", css: slr + kufi, attr: rtl, body: salam, want: []float64{38, 62, 76, 96}},
		{name: "sideways-lr, a mark with ink before its middle", css: slr + liber + `text-emphasis-style:"j";`, body: "HHHH", want: evenly(33.42, 29, 4)},
		{name: "upright", css: upr + noto, body: "office", want: evenly(47.88, 55, 6)},
		{name: "upright, joined", css: upr + kufi, attr: rtl, body: salam, want: evenly(58.5, 76, 4)},
		{name: "upright, CJK", css: upr + cjk, body: "\u56fd\u8a9ea\u56fd", want: evenly(40.24, 40, 4)},
		{name: "upright, CJK, a mark with ink before its middle", css: upr + cjk + `text-emphasis-style:"^";`, body: "\u56fd\u8a9e", want: []float64{40.61, 80.61}},
		{name: "upright, italic", css: upr + "font-family:J;" + px48 + slanted, body: "\u56fd\u8a9e\u56fd", want: []float64{44, 92, 140}},
		{name: "upright, italic, a mark with ink before its middle", css: upr + "font-family:J;" + px48 + slanted + `text-emphasis-style:"^";`, body: "\u56fd\u8a9e\u56fd", want: []float64{44.56, 92.56, 140.56}},
		{name: "sideways-rl, italic", css: srl + liber + px54 + slanted + "text-emphasis-style:circle;", body: "AVAVA", want: []float64{36.09, 68.09, 100.09, 132.09, 168.09}},
		{name: "mixed, CJK", css: vrl + cjk + px48, body: "\u56fd\u8a9ea\u56fd", want: []float64{44, 92, 129, 167}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := render.RenderPage(t, emphasisMarkPage+fmt.Sprintf(`<div id=t%s style='%s'>%s</div>`, tc.attr, tc.css, tc.body), 400, 400)
			vertical := strings.Contains(tc.css, "writing-mode")
			checkMarkCenters(t, markCenters(img, vertical), tc.want, vertical)
		})
	}
}

// Where a part of the text is highlighted, the marks of every part stay over
// its glyphs. The marks of a glyph of several graphemes are in the part that
// has its first character, and a part that starts after such a glyph counts
// the graphemes before its own first glyph again, as Blink does (the
// cluster_start of a glyph out of range, platform/fonts/shaping/
// shape_result_view.cc:590 @ feb46ee808abee961e9321277b70b55697d3f8ad). Every
// want is where Chrome 159 paints it.
func TestEmphasisMarks_HighlightedPart(t *testing.T) {
	const salam = "\u0633\u0644\u0627\u0645"
	for _, tc := range []struct {
		name, family, attr, body string
		start, end               int // UTF-16
		want                     []float64
	}{
		{"kerned", "L;font-size:54px", "", "AVAVATo", 1, 3, []float64{36.72, 68.72, 100.72, 132.72, 164.72, 195.72, 223.72}},
		{"after a ligature", "S", "", "office", 4, 6, []float64{31.61, 63.61, 93.61, 113.61}},
		{"in a ligature", "S", "", "office", 2, 3, []float64{31.61, 63.61, 93.61, 113.61}},
		{"in a ligature, 16 bits a character", "S", "", "office\u0151", 1, 3, []float64{31.61, 49.61, 63.61, 76.61, 93.61, 113.61, 135.61}},
		{"joined", "K;font-size:34px", ` dir="rtl"`, salam, 1, 3, []float64{31.1, 48.1, 60.1, 74.1, 89.1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := render.ParsePage(t, emphasisMarkPage+fmt.Sprintf(`<div id=t%s style="font-family:%s">%s</div>`, tc.attr, tc.family, tc.body))
			highlightRange(doc, "highlight(h)", doc.Root.ElementByID("t").Children[0], tc.start, tc.end)
			img, _ := render.RenderDocument(t, doc, 400, 200, render.WithEditingState())
			checkMarkCenters(t, markCenters(img, false), tc.want, false)
		})
	}
}
