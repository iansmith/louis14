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

// checkMarkCenters reports marks that are not within a pixel of want: Chrome
// has hinted glyphs, and louis14 has not.
func checkMarkCenters(t *testing.T, got, want []float64) {
	t.Helper()
	if !slices.EqualFunc(got, want, func(g, w float64) bool { return math.Abs(g-w) <= 1 }) {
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
		cjk   = `font-family:"Noto Sans CJK JP";`
		vrl   = "writing-mode:vertical-rl;"
		srl   = "writing-mode:sideways-rl;"
		slr   = "writing-mode:sideways-lr;"
		upr   = vrl + "text-orientation:upright;"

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
		{name: "kerned", css: liber, body: "AVAVATo", want: []float64{32.49, 56.49, 80.49, 104.49, 128.49, 151.49, 172.49}},
		{name: "a ligature", css: noto, body: "office", want: perGlyph},
		{name: "a ligature, beside a float", css: noto, body: `<i style="float:right"></i>office`, want: perGlyph},
		{name: "a ligature, a soft hyphen before it", css: noto, body: "of&shy;fice", want: []float64{31.61, 63.61, 83.61, 93.61, 113.61}},
		{name: "a ligature, with an inline-block", css: noto, body: `office<i style="display:inline-block"></i>`, want: perLetter},
		{name: "a ligature, right-to-left block", css: noto, attr: rtl, body: "office", want: perLetter},
		{name: "a ligature, with another script", css: noto, body: `office<b style="text-emphasis:none">&rarr;</b>`, want: perLetter},
		{name: "a ligature, with right-to-left text", css: noto, body: `office<b style="text-emphasis:none">` + shalom + `</b>`, want: perLetter},
		{name: "a ligature, in a block of its own", css: noto, body: `<p style="margin:0">office</p><p style="margin:0;text-emphasis:none">&rarr;</p>`, want: perGlyph},
		{name: "combining marks, one glyph", css: noto, body: "e\u0301xe\u0301x", want: []float64{30.61, 52.61, 74.61, 96.61}},
		{name: "combining marks", css: liber, body: "e\u0301xe\u0301x", want: []float64{29.49, 48.49, 67.49, 86.49}},
		{name: "joined, right to left", css: kufi, attr: rtl, body: "\u0633\u0644\u0627\u0645 \u0628\u064a\u062a", want: []float64{36.99, 60.99, 74.99, 107.99, 127.99, 141.99, 166.99}},
		{name: "joined, with marks", css: kufi, attr: rtl, body: "\u0645\u062f\u0651 \u0628\u064e\u064a\u062a", want: []float64{36.99, 60.99, 74.99, 106.99, 129.99}},
		{name: "joined, left-to-right block", css: kufi, body: salam, want: []float64{32.99, 52.99, 66.99, 91.99}},
		{name: "joined, a ligature of two letters", css: kufi, body: lala, want: []float64{26.99, 39.99, 52.99, 65.99}},
		{name: "Hebrew", css: liber, attr: rtl, body: shalom, want: []float64{32.49, 50.49, 64.49, 88.49}},
		{name: "a mark with ink left of its middle", css: liber + `text-emphasis-style:"j";`, body: "HHHH", want: evenly(35.6, 29, 4)},
		{name: "a mark with ink before its middle", css: liber + `text-emphasis-style:"L";`, body: "HHHH", want: evenly(33.36, 29, 4)},

		{name: "mixed, a ligature", css: vrl + noto, body: "office", want: []float64{31.66, 49.66, 63.66, 76.66, 93.66, 113.66}},
		{name: "mixed, kerned", css: vrl + liber, body: "AVAVAT", want: []float64{32.58, 56.58, 80.58, 104.58, 128.58, 153.58}},
		{name: "mixed, joined", css: vrl + kufi, attr: rtl, body: salam, want: []float64{32.99, 52.99, 66.99, 91.99}},
		{name: "sideways-rl, a ligature", css: srl + noto, body: "office", want: []float64{31.66, 63.66, 93.66, 113.66}},
		{name: "sideways-rl, kerned", css: srl + liber, body: "AVAVAT", want: []float64{32.58, 56.58, 80.58, 104.58, 128.58, 153.58}},
		{name: "sideways-rl, joined", css: srl + kufi, attr: rtl, body: salam, want: []float64{32.99, 52.99, 66.99, 91.99}},
		{name: "sideways-lr, a ligature", css: slr + noto, body: "office", want: []float64{30.4, 51.4, 81.4, 112.4}},
		{name: "sideways-lr, kerned", css: slr + liber, body: "AVAVAT", want: []float64{32.58, 56.58, 81.58, 105.58, 129.58, 153.58}},
		{name: "sideways-lr, joined", css: slr + kufi, attr: rtl, body: salam, want: []float64{38, 62, 76, 96}},
		{name: "sideways-lr, a mark with ink before its middle", css: slr + liber + `text-emphasis-style:"L";`, body: "HHHH", want: evenly(36.6, 29, 4)},
		{name: "upright", css: upr + noto, body: "office", want: evenly(47.88, 55, 6)},
		{name: "upright, joined", css: upr + kufi, attr: rtl, body: salam, want: evenly(58.5, 76, 4)},
		{name: "upright, CJK", css: upr + cjk, body: "\u56fd\u8a9ea\u56fd", want: evenly(40.24, 40, 4)},
		{name: "upright, CJK, a mark with ink before its middle", css: upr + cjk + `text-emphasis-style:"L";`, body: "\u56fd\u8a9e", want: []float64{42.23, 82.23}},
		{name: "mixed, CJK", css: vrl + cjk, body: "\u56fd\u8a9ea\u56fd", want: []float64{40.5, 80.5, 112.5, 143.5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := render.RenderPage(t, emphasisMarkPage+fmt.Sprintf(`<div id=t%s style='%s'>%s</div>`, tc.attr, tc.css, tc.body), 400, 400)
			vertical := strings.Contains(tc.css, "writing-mode")
			checkMarkCenters(t, markCenters(img, vertical), tc.want)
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
		{"kerned", "L", "", "AVAVATo", 1, 3, []float64{32.49, 56.49, 80.49, 104.49, 128.49, 151.49, 172.49}},
		{"after a ligature", "S", "", "office", 4, 6, []float64{31.61, 63.61, 93.61, 113.61}},
		{"in a ligature", "S", "", "office", 2, 3, []float64{31.61, 63.61, 93.61, 113.61}},
		{"in a ligature, 16 bits a character", "S", "", "office\u2192", 1, 3, []float64{31.61, 49.61, 63.61, 76.61, 93.61, 113.61, 136.61}},
		{"joined", "K", ` dir="rtl"`, salam, 1, 3, []float64{32.99, 52.99, 66.99, 82.99, 99.99}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := render.ParsePage(t, emphasisMarkPage+fmt.Sprintf(`<div id=t%s style="font-family:%s">%s</div>`, tc.attr, tc.family, tc.body))
			highlightRange(doc, "highlight(h)", doc.Root.ElementByID("t").Children[0], tc.start, tc.end)
			img, _ := render.RenderDocument(t, doc, 400, 200, render.WithEditingState())
			checkMarkCenters(t, markCenters(img, false), tc.want)
		})
	}
}
